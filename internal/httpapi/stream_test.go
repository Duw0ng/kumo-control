package httpapi

import (
	"context"
	"strings"
	"testing"

	"github.com/Duw0ng/kumo-control/internal/remote"
	"github.com/coder/websocket"
)

const usagePath = "/servers/srv/usage/stream"

var logPath = "/servers/srv/containers/" + strings.Repeat("a", 64) + "/logs/stream"

func TestStreamAccessControl(t *testing.T) {
	f := newTermFixture(t, false) // the terminal permission is not needed to read
	for _, path := range []string{usagePath, logPath} {
		if _, code := f.connect("http://evil.test", path, "", f.cookie); code != 403 {
			t.Fatal("foreign origin:", code)
		}
		if _, code := f.connect("", path, "", f.cookie); code != 403 {
			t.Fatal("missing origin:", code)
		}
		if _, code := f.connect(testOrigin, path, "", nil); code != 401 {
			t.Fatal("no session:", code)
		}
	}
	if _, code := f.connect(testOrigin, "/servers/srv/containers/bad/logs/stream", "", f.cookie); code != 400 {
		t.Fatal("bad container:", code)
	}
	if _, code := f.connect(testOrigin, "/servers/none/usage/stream", "", f.cookie); code != 404 {
		t.Fatal("unknown server:", code)
	}
}

func TestUsageStreamEndsWithSession(t *testing.T) {
	f := newTermFixture(t, false)
	c, _ := f.connect(testOrigin, usagePath, "", f.cookie)
	if _, m := f.read(c); !strings.Contains(m, `"cpu":12.5`) {
		t.Fatal(m)
	}
	f.post("POST", "/logout", "{}")
	if _, m := f.read(c); !strings.Contains(m, "session_ended") {
		t.Fatal(m)
	}
}

func TestLogStream(t *testing.T) {
	f := newTermFixture(t, false)
	f.remote.follow = func(ctx context.Context, out func([]byte) error, state func(string) error) error {
		out([]byte("private line"))
		state(remote.LogsWaiting)
		return remote.ErrGone
	}
	c, _ := f.connect(testOrigin, logPath, "", f.cookie)
	if kind, m := f.read(c); kind != websocket.MessageBinary || m != "private line" {
		t.Fatal(kind, m)
	}
	if _, m := f.read(c); m != `{"type":"waiting"}` {
		t.Fatal(m)
	}
	if _, m := f.read(c); !strings.Contains(m, "container_removed") {
		t.Fatal(m)
	}
	if !f.audited("container.logs", "requested") || !f.audited("container.logs", "container_removed") {
		t.Fatal("log access not audited")
	}
	for _, a := range f.db.audits {
		if strings.Contains(a.Target+a.Result, "private") {
			t.Fatal("log content audited")
		}
	}
	f.remote.follow = func(context.Context, func([]byte) error, func(string) error) error { return remote.ErrAuth }
	c, _ = f.connect(testOrigin, logPath, "", f.cookie)
	if _, m := f.read(c); !strings.Contains(m, "ssh_auth_failed") {
		t.Fatal(m)
	}
}

func TestStreamLimitAndShutdown(t *testing.T) {
	f := newTermFixture(t, false)
	open := []*websocket.Conn{}
	for range maxStreams {
		c, code := f.connect(testOrigin, usagePath, "", f.cookie)
		if c == nil {
			t.Fatal(code)
		}
		f.read(c)
		open = append(open, c)
	}
	if _, code := f.connect(testOrigin, usagePath, "", f.cookie); code != 429 {
		t.Fatal("limit not enforced:", code)
	}
	f.api.StopAcceptingJobs()
	if _, m := f.read(open[0]); !strings.Contains(m, "controller_stopping") {
		t.Fatal(m)
	}
	if !f.api.WaitJobs(t.Context()) {
		t.Fatal("streams still open")
	}
}
