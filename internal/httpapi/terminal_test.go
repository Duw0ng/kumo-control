package httpapi

import (
	"context"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/remote"
	"github.com/Duw0ng/kumo-control/internal/security"
	"github.com/coder/websocket"
)

// echoTerminal answers every write with the same bytes, or exits on "exit".
type echoTerminal struct {
	r       *io.PipeReader
	w       *io.PipeWriter
	resized chan [2]int
}

func newEcho() *echoTerminal {
	r, w := io.Pipe()
	return &echoTerminal{r, w, make(chan [2]int, 4)}
}
func (e *echoTerminal) Read(p []byte) (int, error) { return e.r.Read(p) }
func (e *echoTerminal) Write(p []byte) (int, error) {
	if string(p) == "exit" {
		e.w.Close()
		return len(p), nil
	}
	return e.w.Write(p)
}
func (e *echoTerminal) Resize(c, r int) error { e.resized <- [2]int{c, r}; return nil }
func (e *echoTerminal) Close() error          { e.r.Close(); return e.w.Close() }

type termFixture struct {
	t      *testing.T
	db     *fakeStore
	api    *API
	url    string
	cookie *http.Cookie
	echo   *echoTerminal
	opened []string
	remote *fakeRemote
}

func newTermFixture(t *testing.T, allowed bool) *termFixture {
	v, e := security.NewVault(base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if e != nil {
		t.Fatal(e)
	}
	key, e := v.Seal("srv", []byte("k"))
	if e != nil {
		t.Fatal(e)
	}
	f := &termFixture{t: t, db: &fakeStore{servers: map[string]model.Server{"srv": {ID: "srv", EncryptedKey: key, Terminal: allowed}}}, echo: newEcho()}
	rem := &fakeRemote{terminal: func(container string, _, _ int) remote.Terminal {
		f.opened = append(f.opened, container)
		return f.echo
	}}
	f.remote = rem
	f.api = New(f.db, rem, v, "a-long-test-password", "http://localhost:8080", false)
	f.api.terminals.check = 10 * time.Millisecond
	f.api.streams.check = 10 * time.Millisecond
	s := httptest.NewServer(f.api)
	t.Cleanup(s.Close)
	f.url = s.URL + "/api/v1"
	res := f.post("POST", "/login", `{"password":"a-long-test-password"}`)
	f.cookie = res.Cookies()[0]
	return f
}
func (f *termFixture) post(method, path, body string) *http.Response {
	r, _ := http.NewRequest(method, f.url+path, strings.NewReader(body))
	r.Header.Set("Origin", "http://localhost:8080")
	r.Header.Set("Content-Type", "application/json")
	if f.cookie != nil {
		r.AddCookie(f.cookie)
	}
	res, e := http.DefaultClient.Do(r)
	if e != nil {
		f.t.Fatal(e)
	}
	res.Body.Close()
	return res
}
func (f *termFixture) dial(origin, query string, cookie *http.Cookie) (*websocket.Conn, int) {
	return f.connect(origin, "/servers/srv/terminal", query, cookie)
}
func (f *termFixture) connect(origin, path, query string, cookie *http.Cookie) (*websocket.Conn, int) {
	h := http.Header{"Origin": {origin}}
	if cookie != nil {
		h.Set("Cookie", cookie.Name+"="+cookie.Value)
	}
	ctx, stop := context.WithTimeout(context.Background(), 5*time.Second)
	defer stop()
	c, res, e := websocket.Dial(ctx, f.url+path+query, &websocket.DialOptions{HTTPHeader: h})
	if e != nil {
		if res == nil {
			f.t.Fatal(e)
		}
		return nil, res.StatusCode
	}
	f.t.Cleanup(func() { c.CloseNow() })
	return c, res.StatusCode
}
func (f *termFixture) read(c *websocket.Conn) (websocket.MessageType, string) {
	f.t.Helper()
	ctx, stop := context.WithTimeout(context.Background(), 5*time.Second)
	defer stop()
	kind, data, e := c.Read(ctx)
	if e != nil {
		f.t.Fatal(e)
	}
	return kind, string(data)
}
func (f *termFixture) ready(query string) *websocket.Conn {
	f.t.Helper()
	c, code := f.dial("http://localhost:8080", query, f.cookie)
	if c == nil {
		f.t.Fatal(code)
	}
	if _, m := f.read(c); !strings.Contains(m, `"ready"`) {
		f.t.Fatal(m)
	}
	return c
}
func (f *termFixture) audited(action, result string) bool {
	for i := 0; i < 100; i++ {
		got, _ := f.db.Audits(context.Background(), 0)
		for _, a := range got {
			if a.Action == action && a.Result == result {
				return true
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	return false
}

const testOrigin = "http://localhost:8080"

func TestTerminalAccessControl(t *testing.T) {
	f := newTermFixture(t, false)
	id := strings.Repeat("a", 64)
	for _, tt := range []struct {
		name, origin, query string
		cookie              *http.Cookie
		code                int
	}{
		{"foreign origin", "http://evil.example", "", f.cookie, 403},
		{"missing origin", "", "", f.cookie, 403},
		{"no session", testOrigin, "", nil, 401},
		{"permission off", testOrigin, "", f.cookie, 403},
		{"injected container", testOrigin, "?container=" + id[:60] + "%3Bid", f.cookie, 400},
	} {
		if c, code := f.dial(tt.origin, tt.query, tt.cookie); c != nil || code != tt.code {
			t.Fatalf("%s: %d", tt.name, code)
		}
	}
	if len(f.opened) != 0 {
		t.Fatal("a rejected request reached the host")
	}
}

func TestGrantingTerminalNeedsPassword(t *testing.T) {
	f := newTermFixture(t, false)
	if r := f.post("PATCH", "/servers/srv/terminal", `{"enabled":true,"confirm":true}`); r.StatusCode != 403 {
		t.Fatal(r.StatusCode)
	}
	if r := f.post("PATCH", "/servers/srv/terminal", `{"enabled":true,"confirm":true,"password":"wrong"}`); r.StatusCode != 403 {
		t.Fatal(r.StatusCode)
	}
	if s, _ := f.db.Get(context.Background(), "srv"); s.Terminal {
		t.Fatal("granted without password")
	}
	if !f.audited("auth.reauth", "failed") {
		t.Fatal("failure not audited")
	}
	if r := f.post("PATCH", "/servers/srv/terminal", `{"enabled":true,"confirm":true,"password":"a-long-test-password"}`); r.StatusCode != 200 {
		t.Fatal(r.StatusCode)
	}
	for i := 0; i < 5; i++ {
		f.post("PATCH", "/servers/srv/terminal", `{"enabled":true,"confirm":true,"password":"wrong"}`)
	}
	if r := f.post("PATCH", "/servers/srv/terminal", `{"enabled":true,"confirm":true,"password":"a-long-test-password"}`); r.StatusCode != 429 {
		t.Fatal("password can be guessed here:", r.StatusCode)
	}
	if r := f.post("PATCH", "/servers/srv/terminal", `{"enabled":false,"confirm":true}`); r.StatusCode != 200 {
		t.Fatal("revoking must never need the password:", r.StatusCode)
	}
}

func TestTerminalCarriesBytesAndIsNotLogged(t *testing.T) {
	f := newTermFixture(t, true)
	id := strings.Repeat("a", 64)
	c := f.ready("?cols=100&rows=30&container=" + id)
	ctx := context.Background()
	if e := c.Write(ctx, websocket.MessageBinary, []byte("s3cret-typed\xff")); e != nil {
		t.Fatal(e)
	}
	if kind, m := f.read(c); kind != websocket.MessageBinary || m != "s3cret-typed\xff" {
		t.Fatal(kind, m)
	}
	c.Write(ctx, websocket.MessageText, []byte(`{"type":"resize","cols":99999,"rows":0}`))
	if got := <-f.echo.resized; got != [2]int{500, 2} {
		t.Fatal(got)
	}
	c.Write(ctx, websocket.MessageBinary, []byte("exit"))
	if _, m := f.read(c); !strings.Contains(m, "exited") {
		t.Fatal(m)
	}
	if !f.audited("terminal.open", "requested") || !f.audited("terminal.close", "exited") {
		t.Fatal("open/close not audited")
	}
	got, _ := f.db.Audits(ctx, 0)
	for _, a := range got {
		if strings.Contains(a.Target+a.Result+a.Action, "s3cret") {
			t.Fatal("terminal content reached the audit log")
		}
	}
	if len(f.opened) != 1 || f.opened[0] != id {
		t.Fatal(f.opened)
	}
}

func TestTerminalEndsWhenAccessEnds(t *testing.T) {
	for _, tt := range []struct {
		reason string
		act    func(*termFixture)
	}{
		{"permission_revoked", func(f *termFixture) { f.post("PATCH", "/servers/srv/terminal", `{"enabled":false,"confirm":true}`) }},
		{"session_ended", func(f *termFixture) { f.post("POST", "/logout", "{}") }},
		{"controller_stopping", func(f *termFixture) { f.api.StopAcceptingJobs() }},
	} {
		t.Run(tt.reason, func(t *testing.T) {
			f := newTermFixture(t, true)
			c := f.ready("")
			tt.act(f)
			if _, m := f.read(c); !strings.Contains(m, tt.reason) {
				t.Fatal(m)
			}
			if !f.audited("terminal.close", tt.reason) {
				t.Fatal("not audited")
			}
		})
	}
	t.Run("idle", func(t *testing.T) {
		f := newTermFixture(t, true)
		f.api.terminals.idle = 30 * time.Millisecond
		if _, m := f.read(f.ready("")); !strings.Contains(m, "idle_timeout") {
			t.Fatal(m)
		}
	})
	t.Run("browser closed", func(t *testing.T) {
		f := newTermFixture(t, true)
		f.ready("").CloseNow()
		if !f.audited("terminal.close", "disconnected") {
			t.Fatal("not audited")
		}
	})
}

func TestTerminalLimitAndConnectionError(t *testing.T) {
	f := newTermFixture(t, true)
	for i := 0; i < maxTerminals; i++ {
		f.ready("")
	}
	if c, code := f.dial(testOrigin, "", f.cookie); c != nil || code != 429 {
		t.Fatal(code)
	}
	g := newTermFixture(t, true)
	g.api.remote.(*fakeRemote).terminal = nil
	c, _ := g.dial(testOrigin, "", g.cookie)
	if _, m := g.read(c); !strings.Contains(m, "ssh_auth_failed") {
		t.Fatal(m)
	}
}
