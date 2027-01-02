package httpapi

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/remote"
	"github.com/Duw0ng/kumo-control/internal/store"
)

func (f *fakeStore) SetGitHook(_ context.Context, server, project, hook string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i, w := range f.git.watches {
		if w.ServerID == server && w.Project == project {
			f.git.watches[i].Hook = hook
			return nil
		}
	}
	return store.ErrNotFound
}
func (f *fakeStore) WakeGitWatch(_ context.Context, hook string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.woken = append(f.woken, hook)
	return nil
}
func (f *fakeRemote) Firewall(context.Context, model.Server, []byte) (model.Firewall, error) {
	return model.Firewall{Kind: "ufw"}, nil
}
func (f *fakeRemote) ChangeFirewall(_ context.Context, _ model.Server, _ []byte, open *model.FirewallRule, text string, _ bool) (model.Firewall, error) {
	if open != nil {
		return model.Firewall{}, remote.ValidOpening(*open)
	}
	if text == "ssh" {
		return model.Firewall{}, remote.ErrFirewallSSH
	}
	return model.Firewall{}, nil
}
func (f *fakeRemote) CopyProject(_ context.Context, _ model.Server, _ []byte, project, name, _ string) (model.ProjectCopy, error) {
	if project == name {
		return model.ProjectCopy{}, remote.ErrImportName
	}
	return model.ProjectCopy{Name: name}, nil
}

func TestWebhook(t *testing.T) {
	f := newTermFixture(t, true)
	const url = "/servers/srv/projects/app/git/hook"
	f.call("PUT", url, `{"enabled":true}`, 409) // without automatic updates
	f.db.git.watches = []model.GitWatch{{ServerID: "srv", Project: "app"}}
	var made struct{ Path, Secret string }
	if e := json.Unmarshal([]byte(f.call("PUT", url, `{"enabled":true}`, 200)), &made); e != nil || len(made.Secret) != 64 {
		t.Fatal(e, made)
	}
	send := func(path, body string, headers map[string]string) int {
		r := httptest.NewRequest("POST", path, strings.NewReader(body)) // no session and no Origin
		for k, v := range headers {
			r.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		f.api.ServeHTTP(w, r)
		return w.Code
	}
	sign := func(body string) string {
		m := hmac.New(sha256.New, []byte(made.Secret))
		m.Write([]byte(body))
		return hex.EncodeToString(m.Sum(nil))
	}
	body := `{"ref":"refs/heads/main"}`
	for name, x := range map[string]struct {
		path, body string
		headers    map[string]string
		want       int
	}{
		"github":         {made.Path, body, map[string]string{"X-Hub-Signature-256": "sha256=" + sign(body)}, 202},
		"gitea":          {made.Path, body, map[string]string{"X-Gitea-Signature": sign(body)}, 202},
		"gitlab":         {made.Path, body, map[string]string{"X-Gitlab-Token": made.Secret}, 202},
		"nothing":        {made.Path, body, nil, 404},
		"wrong":          {made.Path, body, map[string]string{"X-Hub-Signature-256": "sha256=" + sign("other")}, 404},
		"wrong token":    {made.Path, body, map[string]string{"X-Gitlab-Token": "x"}, 404},
		"both":           {made.Path, body, map[string]string{"X-Gitlab-Token": made.Secret, "X-Hub-Signature-256": "x"}, 404},
		"empty":          {made.Path, "", map[string]string{"X-Hub-Signature-256": "sha256=" + sign("")}, 404},
		"another":        {"/api/v1/hooks/" + strings.Repeat("a", 64), body, map[string]string{"X-Gitlab-Token": made.Secret}, 404},
		"not an address": {"/api/v1/hooks/x", body, nil, 404},
		"too large":      {made.Path, strings.Repeat("x", hookLimit+1), map[string]string{"X-Gitlab-Token": made.Secret}, 413},
	} {
		if got := send(x.path, x.body, x.headers); got != x.want {
			t.Errorf("%s: %d", name, got)
		}
	}
	if len(f.db.woken) != 3 {
		t.Fatal(f.db.woken)
	}
	// Nothing else opens without a session or from another origin.
	if got := send("/api/v1/hooks/../login", "{}", nil); got == 200 || got == 202 {
		t.Fatal(got)
	}
	r := httptest.NewRequest("GET", made.Path, nil)
	w := httptest.NewRecorder()
	f.api.ServeHTTP(w, r)
	if w.Code == http.StatusOK {
		t.Fatal("GET answered")
	}
	f.call("PUT", url, `{"enabled":false}`, 200)
	if got := send(made.Path, body, map[string]string{"X-Gitlab-Token": made.Secret}); got != 404 {
		t.Fatal("still works", got)
	}
}

func TestFirewallAndCopyRules(t *testing.T) {
	f := newTermFixture(t, true)
	const url = "/servers/srv/firewall"
	f.call("GET", url, "", 200)
	open := `{"open":{"port":"80","proto":"tcp","from":""},"confirm":true}`
	f.call("POST", url, open, 403) // needs container control
	s := f.db.servers["srv"]
	s.Control = true
	f.db.servers["srv"] = s
	f.call("POST", url, open, 200)
	f.call("POST", url, `{"open":{"port":"0","proto":"tcp","from":""},"confirm":true}`, 400)
	f.call("POST", url, `{"open":{"port":"80","proto":"tcp","from":""},"close":"x","confirm":true}`, 400)
	f.call("POST", url, `{"close":"ssh","confirm":true}`, 409)
	f.call("POST", url, `{"close":"x"}`, 400)
	f.call("POST", "/servers/srv/projects/app/copy", `{"name":"app-prueba","branch":"","confirm":true}`, 200)
	f.call("POST", "/servers/srv/projects/app/copy", `{"name":"app","branch":"","confirm":true}`, 400)
	f.call("POST", "/servers/srv/projects/app/compose", `{"action":"update","confirm":true,"revision":"x","from":"otra"}`, 400)
}

func TestCloudRules(t *testing.T) {
	f := newTermFixture(t, true)
	if out := string(f.call("GET", "/servers/srv/cloud", "", 200)); !strings.Contains(out, `"provider":""`) {
		t.Fatal(out)
	}
	f.call("POST", "/servers/srv/cloud", `{"close":"x","confirm":true}`, 403) // needs container control
	s := f.db.servers["srv"]
	s.Control = true
	f.db.servers["srv"] = s
	f.call("POST", "/servers/srv/cloud", `{"close":"x","confirm":true}`, 409) // no account
	f.call("POST", "/servers/srv/cloud", `{"open":{"port":"x","proto":"tcp","from":""},"confirm":true}`, 400)
	f.call("PUT", "/cloud/oracle", `{"config":"x","key":"y","password":"z","confirm":true}`, 400)
	f.call("PUT", "/cloud/oracle", `{"config":"","key":"","password":"","confirm":true}`, 200)
}

func (f *fakeRemote) Tasks(context.Context, model.Server, []byte) (model.Tasks, error) {
	return model.Tasks{}, nil
}
func (f *fakeRemote) TaskOutput(context.Context, model.Server, []byte, string) (string, error) {
	return "out", nil
}
func (f *fakeRemote) ChangeTask(_ context.Context, _ model.Server, _ []byte, id string, _ model.TaskChange) (model.Tasks, error) {
	if len(id) != 12 {
		return model.Tasks{}, remote.ErrTaskInvalid
	}
	return model.Tasks{}, nil
}
func (f *fakeRemote) PlanMove(context.Context, model.Server, model.Server, []byte, []byte, string) (model.MovePlan, error) {
	return model.MovePlan{Project: "shop"}, nil
}
func (f *fakeRemote) MoveProject(context.Context, model.Server, model.Server, []byte, []byte, string, bool, io.Writer) (string, error) {
	return model.MoveDone, nil
}

func TestTasks(t *testing.T) {
	f := newTermFixture(t, true)
	f.call("GET", "/servers/srv/tasks", "", 200)
	for body, want := range map[string]int{
		`{"action":"save","name":"a","schedule":"0 3 * * *","command":"ls"}`:                   400, // without confirming
		`{"action":"save","name":"a","schedule":"0 3 * *","command":"ls","confirm":true}`:      400,
		`{"action":"save","name":"a","schedule":"0 3 * * *","command":"ls","confirm":true}`:    200,
		`{"id":"0123456789ab","action":"explode","confirm":true}`:                              400,
		`{"id":"0123456789ab","action":"delete","confirm":true}`:                               200,
		`{"action":"save","name":"a","schedule":"0 3 * * *","command":"","confirm":true}`:      400,
		`{"action":"save","name":"","schedule":"0 3 * * *","command":"secret","confirm":true}`: 400,
	} {
		f.call("POST", "/servers/srv/tasks", body, want)
	}
	newTermFixture(t, false).call("GET", "/servers/srv/tasks", "", 403)
}

func TestMovePermissions(t *testing.T) {
	f := newTermFixture(t, true)
	set := func(id string, control, terminal bool) {
		s := f.db.servers["srv"]
		s.ID, s.Control, s.Terminal = id, control, terminal
		if id != "srv" {
			s.EncryptedKey, _ = f.api.vault.Seal(id, []byte("k"))
		}
		f.db.servers[id] = s
	}
	set("srv", true, true)
	set("two", true, true)
	set("closed", true, false)
	f.call("GET", "/servers/srv/projects/shop/move?to=two", "", 200)
	f.call("GET", "/servers/srv/projects/shop/move?to=srv", "", 400)
	f.call("GET", "/servers/srv/projects/shop/move?to=nope", "", 404)
	f.call("GET", "/servers/srv/projects/shop/move?to=closed", "", 403)
	f.call("POST", "/servers/srv/projects/shop/move", `{"to":"two","confirmName":"other"}`, 400)
	f.call("POST", "/servers/srv/projects/shop/move", `{"to":"closed","confirmName":"shop"}`, 403)
	set("srv", false, true)
	f.call("POST", "/servers/srv/projects/shop/move", `{"to":"two","confirmName":"shop"}`, 403)
	set("srv", true, true)
	f.call("POST", "/servers/srv/projects/shop/move", `{"to":"two","confirmName":"shop"}`, 202) // last: the job goes on apart
}

func (f *fakeRemote) TryRestore(context.Context, model.Server, []byte, string, string, string, int64, io.Reader) (model.Tested, error) {
	return model.Tested{Tables: 1}, nil
}

func TestTelegramAndCopyTests(t *testing.T) {
	f := newTermFixture(t, true)
	f.call("POST", "/notifications/telegram/chats", `{"token":"x"}`, 400)
	f.call("PUT", "/notifications/telegram", `{"token":"x","chat":"1"}`, 400)
	f.call("POST", "/notifications/test?channel=telegram", `{}`, 409)
	f.call("POST", "/notifications/test?channel=mail", `{}`, 409)
	f.call("PUT", "/notifications/mail", `{"host":"mail.example.com","port":80,"from":"a@example.com","to":["b@example.com"]}`, 400)
	db := "/servers/srv/containers/" + strings.Repeat("a", 64) + "/database/drop"
	f.call("POST", db, `{"database":"shop","confirmName":"shap"}`, 400)
	f.call("POST", db, `{"database":"shop","user":"shop","confirmName":"shopshop"}`, 400)
	f.call("POST", "/backups/none/test", `{}`, 400)
	f.call("POST", "/backups/none/test", `{"confirm":true}`, 404)
}

func (f *fakeRemote) EnableFirewall(context.Context, model.Server, []byte, []model.FirewallRule) (model.Firewall, error) {
	return model.Firewall{Kind: "ufw"}, nil
}
func (f *fakeRemote) LinuxUsers(context.Context, model.Server, []byte) ([]model.LinuxUser, error) {
	return []model.LinuxUser{}, nil
}
func (f *fakeRemote) ChangeLinuxUser(context.Context, model.Server, []byte, model.LinuxChange) ([]model.LinuxUser, error) {
	return []model.LinuxUser{}, nil
}
func (f *fakeRemote) DropDatabase(context.Context, model.Server, []byte, string, string, model.DropDatabase) error {
	return nil
}
func (f *fakeRemote) MakeDatabase(_ context.Context, _ model.Server, _ []byte, _, _, database, user string) (model.NewDatabase, error) {
	return model.NewDatabase{Database: database, User: user, Password: "once"}, nil
}
func (f *fakeRemote) Certificates(context.Context, model.Server, []byte) ([]model.SiteCertificate, error) {
	return []model.SiteCertificate{}, nil
}

func TestAccountsAndFirewallOn(t *testing.T) {
	f := newTermFixture(t, true)
	control := func(on bool) {
		s := f.db.servers["srv"]
		s.Control = on
		f.db.servers["srv"] = s
	}
	f.call("GET", "/servers/srv/users", "", 200)
	f.call("GET", "/servers/srv/certificates", "", 200)
	control(false)
	f.call("POST", "/servers/srv/users", `{"action":"lock","name":"ana","confirm":true}`, 403)
	f.call("POST", "/servers/srv/firewall/enable", `{"ports":[],"confirm":true}`, 403)
	control(true)
	f.call("POST", "/servers/srv/users", `{"action":"lock","name":"ana"}`, 400)
	f.call("POST", "/servers/srv/users", `{"action":"explode","name":"ana","confirm":true}`, 400)
	f.call("POST", "/servers/srv/users", `{"action":"lock","name":"ana","confirm":true}`, 200)
	f.call("POST", "/servers/srv/firewall/enable", `{"ports":[{"port":"80","proto":"tcp"}]}`, 400)
	f.call("POST", "/servers/srv/firewall/enable", `{"ports":[{"port":"80","proto":"tcp"}],"confirm":true}`, 200)
	newTermFixture(t, false).call("GET", "/servers/srv/users", "", 403)
}
func (f *fakeRemote) PlanHome(context.Context, model.Server, []byte) (model.HomePlan, error) {
	return model.HomePlan{Arch: "amd64", Port: 8090, Proxy: true, Problems: []model.MoveNote{}, Notes: []model.MoveNote{}}, nil
}
func (f *fakeRemote) InstallHome(_ context.Context, _ model.Server, _ []byte, want model.Home, _ bool, _ func(string) (model.HomeFiles, error), data func(io.Writer) error, _ io.Writer) (model.Home, bool, error) {
	want.Port = 8090
	return want, true, data(io.Discard)
}
func (f *fakeRemote) SwitchHome(context.Context, model.Server, []byte, bool) error { return nil }
func (f *fakeRemote) CopyHome(context.Context, model.Server, []byte, io.Writer) error {
	return remote.ErrHomeData
}
func (f *fakeRemote) OpenTunnel(context.Context, model.Server, []byte, int) (*remote.Tunnel, error) {
	return nil, remote.ErrUnreachable
}
