package httpapi

import (
	"bytes"
	"context"
	"encoding/base32"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/security"
	"github.com/Duw0ng/kumo-control/internal/store"
)

// fakeUsers keeps accounts in memory with the same rules as the database.
type fakeUsers struct {
	umu      sync.Mutex
	people   map[string]*fakeUser
	sessions map[string]model.Session
	broken   bool
}
type fakeUser struct {
	model.User
	step     int64
	recovery [][]byte
}

func (f *fakeUsers) table() map[string]*fakeUser {
	if f.people == nil {
		f.people = map[string]*fakeUser{model.OwnerID: {User: model.User{ID: model.OwnerID, Name: model.OwnerName, Admin: true}}}
		f.sessions = map[string]model.Session{}
	}
	return f.people
}
func (f *fakeUsers) edit(id string, run func(*fakeUser)) error {
	f.umu.Lock()
	defer f.umu.Unlock()
	u := f.table()[id]
	if u == nil {
		return store.ErrNotFound
	}
	run(u)
	u.TOTP, u.Recovery = u.Secret != nil, len(u.recovery)
	return nil
}
func (f *fakeUsers) end(id string, keep []byte) {
	for k, s := range f.sessions {
		if s.UserID == id && !bytes.Equal(s.Hash, keep) {
			delete(f.sessions, k)
		}
	}
}
func (f *fakeUsers) Users(context.Context) ([]model.User, error) {
	f.umu.Lock()
	defer f.umu.Unlock()
	out := []model.User{}
	for _, u := range f.table() {
		out = append(out, u.User)
	}
	return out, nil
}
func (f *fakeUsers) User(_ context.Context, id string) (u model.User, e error) {
	e = f.edit(id, func(x *fakeUser) { u = x.User })
	return
}
func (f *fakeUsers) UserByName(_ context.Context, name string) (model.User, error) {
	f.umu.Lock()
	defer f.umu.Unlock()
	for _, u := range f.table() {
		if u.Name == name {
			return u.User, nil
		}
	}
	return model.User{}, store.ErrNotFound
}
func (f *fakeUsers) AddUser(_ context.Context, u model.User) error {
	f.umu.Lock()
	defer f.umu.Unlock()
	f.table()[u.ID] = &fakeUser{User: u}
	return nil
}
func (f *fakeUsers) UpdateUser(_ context.Context, u model.User) error {
	return f.edit(u.ID, func(x *fakeUser) {
		x.Admin, x.Disabled, x.Grants = u.Admin, u.Disabled, u.Grants
		if u.Disabled {
			f.end(u.ID, nil)
		}
	})
}
func (f *fakeUsers) DeleteUser(_ context.Context, id string) error {
	return f.edit(id, func(*fakeUser) { delete(f.people, id); f.end(id, nil) })
}
func (f *fakeUsers) SetPassword(_ context.Context, id string, hash []byte, temporary bool, keep []byte) error {
	return f.edit(id, func(x *fakeUser) { x.PasswordHash, x.MustChange = hash, temporary; f.end(id, keep) })
}
func (f *fakeUsers) SetPendingTOTP(_ context.Context, id string, secret []byte) error {
	return f.edit(id, func(x *fakeUser) { x.Pending = secret })
}
func (f *fakeUsers) EnableTOTP(_ context.Context, id string, secret []byte, step int64, recovery [][]byte) error {
	return f.edit(id, func(x *fakeUser) { x.Secret, x.Pending, x.step, x.recovery = secret, nil, step, recovery })
}
func (f *fakeUsers) DisableTOTP(_ context.Context, id string) error {
	return f.edit(id, func(x *fakeUser) { x.Secret, x.Pending, x.recovery = nil, nil, nil })
}
func (f *fakeUsers) UseTOTP(_ context.Context, id string, step int64) (ok bool, e error) {
	e = f.edit(id, func(x *fakeUser) {
		if ok = x.step < step; ok {
			x.step = step
		}
	})
	return
}
func (f *fakeUsers) UseRecovery(_ context.Context, id string, hash []byte) (ok bool, e error) {
	e = f.edit(id, func(x *fakeUser) {
		n := len(x.recovery)
		x.recovery = slices.DeleteFunc(x.recovery, func(h []byte) bool { return bytes.Equal(h, hash) })
		ok = len(x.recovery) < n
	})
	return
}
func (f *fakeUsers) AddSession(_ context.Context, s model.Session) error {
	f.umu.Lock()
	defer f.umu.Unlock()
	f.table()
	s.SeenAt = s.CreatedAt
	f.sessions[string(s.Hash)] = s
	return nil
}
func (f *fakeUsers) Session(_ context.Context, hash []byte) (model.Session, model.User, error) {
	f.umu.Lock()
	defer f.umu.Unlock()
	if f.broken {
		return model.Session{}, model.User{}, context.DeadlineExceeded
	}
	s, ok := f.sessions[string(hash)]
	if !ok {
		return s, model.User{}, store.ErrNotFound
	}
	return s, f.people[s.UserID].User, nil
}
func (f *fakeUsers) Sessions(_ context.Context, user string) ([]model.Session, error) {
	f.umu.Lock()
	defer f.umu.Unlock()
	out := []model.Session{}
	for _, s := range f.sessions {
		if s.UserID == user {
			out = append(out, s)
		}
	}
	return out, nil
}
func (f *fakeUsers) TouchSession(_ context.Context, hash []byte, at time.Time) error {
	f.umu.Lock()
	defer f.umu.Unlock()
	if s, ok := f.sessions[string(hash)]; ok {
		s.SeenAt = at
		f.sessions[string(hash)] = s
	}
	return nil
}
func (f *fakeUsers) DeleteSession(_ context.Context, hash []byte) error {
	f.umu.Lock()
	defer f.umu.Unlock()
	delete(f.sessions, string(hash))
	return nil
}
func (f *fakeUsers) PruneSessions(context.Context, time.Time) error { return nil }

const ownPassword = "a-long-test-password"

// people is a Kumo with accounts, called directly.
type people struct {
	*termFixture
	t      *testing.T
	peer   string
	owner  *http.Cookie
	offset time.Duration
}

func newPeople(t *testing.T) *people {
	p := &people{termFixture: newTermFixture(t, true), t: t, peer: "192.0.2.1"}
	s := p.db.servers["srv"]
	s.Control, s.Backup, s.Name = true, true, "uno"
	p.db.servers["srv"] = s
	other := s
	other.ID, other.Name = "other", "dos"
	other.EncryptedKey, _ = p.api.vault.Seal("other", []byte("k"))
	p.db.servers["other"] = other
	p.api.auth.now = func() time.Time { return time.Now().Add(p.offset) }
	p.owner = p.termFixture.cookie
	return p
}
func (p *people) do(c *http.Cookie, method, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "http://localhost:8080/api/v1"+path, strings.NewReader(body))
	r.RemoteAddr = p.peer + ":1"
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "http://localhost:8080")
	if c != nil {
		r.AddCookie(c)
	}
	w := httptest.NewRecorder()
	p.api.ServeHTTP(w, r)
	return w
}
func (p *people) want(c *http.Cookie, method, path, body string, status int, code string) map[string]any {
	p.t.Helper()
	w := p.do(c, method, path, body)
	var out map[string]any
	json.Unmarshal(w.Body.Bytes(), &out)
	if got, _ := out["code"].(string); w.Code != status || got != code && status >= 400 {
		p.t.Fatalf("%s %s: %d %s, want %d %s", method, path, w.Code, w.Body, status, code)
	}
	return out
}
func (p *people) login(name, password, code string) *http.Cookie {
	p.t.Helper()
	raw, _ := json.Marshal(map[string]string{"username": name, "password": password, "code": code})
	w := p.do(nil, "POST", "/login", string(raw))
	if w.Code != 200 {
		p.t.Fatal(name, w.Code, w.Body)
	}
	return w.Result().Cookies()[0]
}

// add creates an account that already chose its password.
func (p *people) add(name, grants string, admin bool) (id string, c *http.Cookie) {
	p.t.Helper()
	flag := "false"
	if admin {
		flag = "true"
	}
	out := p.want(p.owner, "POST", "/users", `{"name":"`+name+`","admin":`+flag+`,"grants":`+grants+`,"password":"`+ownPassword+`"}`, 200, "")
	c = p.login(name, out["temporary"].(string), "")
	p.want(c, "GET", "/servers", "", 403, "password_change_required")
	p.want(c, "POST", "/account/password", `{"password":"`+out["temporary"].(string)+`","new":"corta"}`, 400, "weak_password")
	p.want(c, "POST", "/account/password", `{"password":"`+out["temporary"].(string)+`","new":"frase larga de prueba"}`, 200, "")
	return out["id"].(string), c
}

// Every route is tried with every kind of account. A new route without a rule
// does not compile, and one with the wrong rule fails here.
func TestEveryRouteDeniesByDefault(t *testing.T) {
	p := newPeople(t)
	_, none := p.add("nadie", `{}`, false)
	_, view := p.add("mira", `{"srv":"view"}`, false)
	_, operate := p.add("opera", `{"srv":"operate"}`, false)
	_, manage := p.add("maneja", `{"srv":"manage"}`, false)
	accounts := []struct {
		name  string
		c     *http.Cookie
		level model.Level
	}{{"none", none, model.LevelNone}, {"view", view, model.LevelView}, {"operate", operate, model.LevelOperate}, {"manage", manage, model.LevelManage}}
	hole := regexp.MustCompile(`\{\w+\}`)
	seen := map[need]int{}
	for _, x := range p.api.routes() {
		seen[x.need]++
		if server := strings.Contains(x.path, "/servers/{id}"); server && x.need == signedIn || !server && levels[x.need] != model.LevelNone {
			t.Errorf("%s %s: only the routes of a server can ask for a level on it, and they must", x.method, x.path)
		}
		run := x
		ran := false
		run.run = func(http.ResponseWriter, *http.Request) { ran = true }
		mux := http.NewServeMux()
		mux.HandleFunc(x.method+" /api/v1"+x.path, p.api.require(run))
		call := func(c *http.Cookie, server string) (bool, int, string) {
			ran = false
			path := strings.Replace(x.path, "{id}", server, 1)
			r := httptest.NewRequest(x.method, "http://localhost:8080/api/v1"+hole.ReplaceAllString(path, "x"), strings.NewReader("{}"))
			if c != nil {
				r.AddCookie(c)
			}
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, r)
			return ran, w.Code, w.Body.String()
		}
		if ok, code, _ := call(nil, "srv"); ok || code != 401 {
			t.Errorf("%s %s without a session: %d", x.method, x.path, code)
		}
		if ok, _, _ := call(p.owner, "srv"); !ok {
			t.Errorf("%s %s refused to the owner", x.method, x.path)
		}
		for _, a := range accounts {
			allowed := x.need == signedIn || x.need != adminOnly && a.level >= levels[x.need]
			if ok, code, body := call(a.c, "srv"); ok != allowed || !ok && code != 403 && code != 404 {
				t.Errorf("%s %s for %s: ran %v, %d %s", x.method, x.path, a.name, ok, code, body)
			}
			// Nobody reaches the other server, and cannot tell that it exists.
			if strings.Contains(x.path, "{id}") && x.need != adminOnly {
				ok, code, body := call(a.c, "other")
				_, _, missing := call(a.c, "missing")
				if ok || code != 404 || body != missing {
					t.Errorf("%s %s on the other server for %s: ran %v, %d %s", x.method, x.path, a.name, ok, code, body)
				}
			}
		}
	}
	for _, n := range []need{adminOnly, signedIn, viewer, operator, manager} {
		if seen[n] == 0 {
			t.Error("no routes for", n)
		}
	}
}

// The lists that are not about one server only show what the account may see.
func TestListsAreFiltered(t *testing.T) {
	p := newPeople(t)
	_, view := p.add("mira", `{"srv":"view"}`, false)
	_, manage := p.add("maneja", `{"srv":"manage"}`, false)
	p.db.jobs = map[string]model.Job{"a": {ID: "a", ServerID: "srv", Batch: "ba", Status: model.JobPending}, "b": {ID: "b", ServerID: "other", Batch: "bb", Status: model.JobPending}}
	p.api.outputs.open("a").Write([]byte("salida"))
	p.api.outputs.open("b").Write([]byte("secreto"))
	p.db.git.alerts = []model.Alert{}
	list := func(c *http.Cookie, path string) string { return p.do(c, "GET", path, "").Body.String() }
	if s := list(view, "/servers"); strings.Contains(s, "dos") || !strings.Contains(s, `"level":"view"`) || strings.Contains(s, `"control":true`) || strings.Contains(s, `"terminal":true`) {
		t.Error(s)
	}
	if s := list(manage, "/servers"); strings.Contains(s, "dos") || !strings.Contains(s, `"terminal":true`) {
		t.Error(s)
	}
	if s := list(view, "/jobs"); strings.Contains(s, `"id":"b"`) || !strings.Contains(s, `"id":"a"`) {
		t.Error(s)
	}
	p.want(view, "GET", "/jobs/b", "", 404, "job_not_found")
	p.want(view, "GET", "/jobs/a/output", "", 404, "output_not_kept") // can print secrets
	p.want(manage, "GET", "/jobs/a/output", "", 200, "")
	p.want(manage, "GET", "/jobs/b/output", "", 404, "output_not_kept")
	p.want(view, "POST", "/batches/ba/cancel", `{"confirm":true}`, 409, "nothing_to_cancel")
	p.want(manage, "POST", "/batches/bb/cancel", `{"confirm":true}`, 409, "nothing_to_cancel")
	p.want(manage, "POST", "/batches/ba/cancel", `{"confirm":true}`, 200, "")
	p.want(view, "GET", "/site-check?host=example.com", "", 403, "level_required")
	if s := list(manage, "/dns"); strings.TrimSpace(s) != "[]" {
		t.Error(s)
	}
}

// Managing the server where Kumo lives is the same as being an administrator.
func TestServerOfKumoIsNotManagedByOthers(t *testing.T) {
	p := newPeople(t)
	id, _ := p.add("ana", `{"srv":"operate"}`, false)
	p.api.home.state = &model.Home{Server: "srv"}
	body := `{"password":"` + ownPassword + `","grants":{"srv":"`
	p.want(p.owner, "PUT", "/users/"+id, body+`manage"}}`, 400, "home_grant")
	p.want(p.owner, "PUT", "/users/"+id, body+`operate"}}`, 200, "")
}

func TestRevocationIsImmediate(t *testing.T) {
	p := newPeople(t)
	id, c := p.add("ana", `{"srv":"manage"}`, false)
	p.api.terminals.check = time.Hour // only the explicit cut may close it
	ws, _ := p.connect(testOrigin, "/servers/srv/terminal", "", c)
	p.read(ws) // ready
	put := func(body string) {
		t.Helper()
		p.want(p.owner, "PUT", "/users/"+id, `{"password":"`+ownPassword+`",`+body+`}`, 200, "")
	}
	put(`"grants":{"srv":"operate"}`)
	if _, m := p.read(ws); !strings.Contains(m, "permission_revoked") {
		t.Fatal(m)
	}
	p.want(c, "GET", "/servers/srv/files", "", 403, "level_required")
	put(`"grants":{}`)
	p.want(c, "GET", "/servers/srv/snapshot", "", 404, "server_not_found")
	put(`"disabled":true,"grants":{"srv":"manage"}`)
	p.want(c, "GET", "/session", "", 401, "session_expired")
	raw := `{"username":"ana","password":"frase larga de prueba"}`
	p.want(nil, "POST", "/login", raw, 401, "invalid_credentials")
	put(`"disabled":false`)
	c = p.login("ana", "frase larga de prueba", "")
	out := p.want(p.owner, "POST", "/users/"+id+"/reset", `{"what":"password","password":"`+ownPassword+`"}`, 200, "")
	p.want(c, "GET", "/session", "", 401, "session_expired")
	c = p.login("ana", out["temporary"].(string), "")
	p.want(p.owner, "DELETE", "/users/"+id, `{"password":"no"}`, 403, "invalid_credentials")
	p.want(p.owner, "DELETE", "/users/"+id, `{"password":"`+ownPassword+`"}`, 200, "")
	p.want(c, "GET", "/session", "", 401, "session_expired")
}

func TestAdministratorsCannotRemoveEachOther(t *testing.T) {
	p := newPeople(t)
	first, a := p.add("jefa", `{}`, true)
	second, _ := p.add("jefe", `{}`, true)
	mine := `"password":"frase larga de prueba"`
	p.want(a, "GET", "/servers/other/files", "", 200, "")
	p.want(a, "POST", "/users", `{"name":"otro","admin":true,"grants":{},`+mine+`}`, 403, "owner_only")
	p.want(a, "PUT", "/users/"+second, `{"admin":false,"grants":{},`+mine+`}`, 403, "owner_only")
	p.want(a, "PUT", "/users/"+first, `{"admin":false,"grants":{},`+mine+`}`, 403, "owner_only")
	p.want(a, "DELETE", "/users/"+second, `{`+mine+`}`, 403, "owner_only")
	for _, who := range []*http.Cookie{a, p.owner} {
		p.want(who, "PUT", "/users/owner", `{"disabled":true,"grants":{},`+mine+`}`, 403, "owner_only")
		p.want(who, "POST", "/users/owner/reset", `{"what":"totp",`+mine+`}`, 403, "owner_only")
		p.want(who, "DELETE", "/users/owner", `{`+mine+`}`, 403, "owner_only")
	}
	p.want(a, "POST", "/users", `{"name":"normal","grants":{"srv":"view"},`+mine+`}`, 200, "")
	for _, bad := range []string{"admin", "kumo", "a", "Con Espacio", "../x"} {
		p.want(a, "POST", "/users", `{"name":"`+bad+`","grants":{},`+mine+`}`, 400, "user_name")
	}
	p.want(a, "POST", "/users", `{"name":"mal","grants":{"srv":"todo"},`+mine+`}`, 400, "invalid_grant")
	// The audit says who did it.
	found := false
	for _, x := range p.db.audits {
		found = found || x.Actor == "jefa" && x.Action == "user.add" && x.Target == "normal" && x.Result == "ok"
	}
	if !found {
		t.Error("the audit does not name the administrator")
	}
}

func TestSecondFactor(t *testing.T) {
	p := newPeople(t)
	for _, name := range []string{"admin", "ana"} {
		p.offset += 5 * time.Minute
		password, c := ownPassword, p.owner
		if name == "ana" {
			_, c = p.add("ana", `{}`, false)
			password = "frase larga de prueba"
		}
		p.want(c, "POST", "/account/totp", `{"password":"mala"}`, 403, "invalid_credentials")
		out := p.want(c, "POST", "/account/totp", `{"password":"`+password+`"}`, 200, "")
		secret, _ := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(out["secret"].(string))
		if !strings.Contains(out["address"].(string), "secret="+out["secret"].(string)) {
			t.Fatal(out)
		}
		code := func() string { return security.TOTPCode(secret, p.api.auth.now().Unix()/30) }
		p.login(name, password, "") // not confirmed: still off
		p.want(c, "POST", "/account/totp/confirm", `{"code":"000000"}`, 400, "invalid_code")
		used := code()
		out = p.want(c, "POST", "/account/totp/confirm", `{"code":"`+used+`"}`, 200, "")
		recovery := out["codes"].([]any)
		if len(recovery) != recoveryCodes {
			t.Fatal(recovery)
		}
		login := func(second string) string {
			return `{"username":"` + name + `","password":"` + password + `","code":"` + second + `"}`
		}
		p.want(nil, "POST", "/login", login(""), 401, "second_factor_required")
		p.want(nil, "POST", "/login", strings.Replace(login(""), password, "otra", 1), 401, "invalid_credentials")
		p.want(nil, "POST", "/login", login(used), 401, "invalid_code") // each code works once
		p.offset += time.Minute
		used = code() // kept: another one could start meanwhile
		p.login(name, password, used)
		p.want(nil, "POST", "/login", login(used), 401, "invalid_code")
		p.login(name, password, strings.ToUpper(recovery[0].(string)))
		p.want(nil, "POST", "/login", login(recovery[0].(string)), 401, "invalid_code")
		p.offset += time.Minute
		p.want(c, "DELETE", "/account/totp", `{"password":"`+password+`","code":"1"}`, 400, "invalid_code")
		p.want(c, "DELETE", "/account/totp", `{"password":"`+password+`","code":"`+code()+`"}`, 200, "")
		p.login(name, password, "")
	}
}

func TestSessionsLastAndEnd(t *testing.T) {
	p := newPeople(t)
	keep := p.do(nil, "POST", "/login", `{"password":"`+ownPassword+`","remember":true}`).Result().Cookies()[0]
	if keep.MaxAge != int(rememberTime.Seconds()) {
		t.Fatal(keep.MaxAge)
	}
	var list []model.Session
	json.Unmarshal(p.do(keep, "GET", "/account/sessions", "").Body.Bytes(), &list)
	if len(list) != 2 {
		t.Fatal(list)
	}
	// Another Kumo with the same database keeps them: they survive a restart.
	again := func(password string) *API {
		return New(p.db, p.remote, p.api.vault, password, "http://localhost:8080", false)
	}
	before := p.api
	p.api = again(ownPassword)
	p.api.auth.now = before.auth.now
	p.want(keep, "GET", "/session", "", 200, "")
	p.offset = 9 * time.Hour
	p.want(p.owner, "GET", "/session", "", 401, "session_expired")
	p.want(keep, "GET", "/session", "", 200, "")
	p.offset += 6 * 24 * time.Hour
	p.want(keep, "GET", "/session", "", 200, "") // used: the idle limit starts again
	p.db.broken = true
	p.want(keep, "GET", "/session", "", 503, "database_unavailable") // not a logout
	p.db.broken = false
	// Changing the configured password ends every session of the owner.
	p.api = again("another-long-password")
	p.api.auth.now = before.auth.now
	p.want(keep, "GET", "/session", "", 401, "session_expired")
	p.api = before
	keep = p.do(nil, "POST", "/login", `{"password":"`+ownPassword+`","remember":true}`).Result().Cookies()[0]
	p.offset += 8 * 24 * time.Hour
	p.want(keep, "GET", "/session", "", 401, "session_expired") // unused for a week

	one, two := p.login("", ownPassword, ""), p.login("admin", ownPassword, "")
	list = nil
	json.Unmarshal(p.do(one, "GET", "/account/sessions", "").Body.Bytes(), &list)
	for _, s := range list {
		if !s.Current {
			p.want(one, "DELETE", "/account/sessions/"+s.ID, `{}`, 200, "")
		}
	}
	p.want(two, "GET", "/session", "", 401, "session_expired")
	p.want(one, "GET", "/session", "", 200, "")
	p.want(one, "POST", "/account/password", `{"password":"`+ownPassword+`","new":"una frase muy larga"}`, 409, "owner_password")
}
