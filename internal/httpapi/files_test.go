package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/remote"
	"github.com/pkg/sftp"
)

type duplex struct {
	io.Reader
	io.WriteCloser
}

// OpenFiles serves the machine running the tests; they stay in a temporary folder.
func (f *fakeRemote) OpenFiles(context.Context, model.Server, []byte) (*remote.Files, error) {
	cr, sw := io.Pipe()
	sr, cw := io.Pipe()
	server, e := sftp.NewServer(duplex{sr, sw})
	if e != nil {
		return nil, e
	}
	go func() { server.Serve(); server.Close() }()
	client, e := sftp.NewClientPipe(cr, cw)
	if e != nil {
		return nil, e
	}
	return remote.NewFiles(client, func() { server.Close() }), nil
}

func (f *termFixture) upload(path, kind, body, origin string) int {
	r, _ := http.NewRequest("POST", f.url+path, strings.NewReader(body))
	r.Header.Set("Origin", origin)
	r.Header.Set("Content-Type", kind)
	r.AddCookie(f.cookie)
	res, e := http.DefaultClient.Do(r)
	if e != nil {
		f.t.Fatal(e)
	}
	res.Body.Close()
	return res.StatusCode
}

func TestFilesNeedPermission(t *testing.T) {
	f := newTermFixture(t, false)
	f.call("GET", "/servers/srv/files", "", 403)
	f.call("PUT", "/servers/srv/files/text", `{"path":"/tmp/x","text":"","revision":""}`, 403)
	f.call("GET", "/servers/srv/files/download?path=/etc/hostname", "", 403)
	if code := f.upload("/servers/srv/files/upload?path=/tmp/x", "application/octet-stream", "x", testOrigin); code != 403 {
		t.Fatal(code)
	}
	f.cookie = &http.Cookie{Name: f.cookie.Name, Value: "bad"}
	f.call("GET", "/servers/srv/files", "", 401)
}

func TestFilesAPI(t *testing.T) {
	f, dir := newTermFixture(t, true), t.TempDir()
	q := func(p string) string { return url.QueryEscape(filepath.Join(dir, p)) }
	base := "/servers/srv/files"
	body := func(v any) string { b, _ := json.Marshal(v); return string(b) }

	var saved model.FileText
	json.Unmarshal(f.call("PUT", base+"/text", body(map[string]string{"path": dir + "/a.txt", "text": "PRIVATE", "revision": ""}), 200), &saved)
	if saved.Revision == "" || saved.Text != "" {
		t.Fatalf("%+v", saved)
	}
	f.call("PUT", base+"/text", body(map[string]string{"path": dir + "/a.txt", "text": "x", "revision": "old"}), 409)
	if raw := f.call("GET", base+"/text?path="+q("a.txt"), "", 200); !strings.Contains(string(raw), "PRIVATE") {
		t.Fatal(string(raw))
	}
	f.call("GET", base+"/text?path=a.txt", "", 400)

	os.WriteFile(dir+"/.env", []byte("SECRET=1"), 0o600)
	for _, kind := range []string{"/text", "/download"} {
		if raw := f.call("GET", base+kind+"?path="+q(".env"), "", 409); strings.Contains(string(raw), "SECRET=1") {
			t.Fatal("secret shown without confirmation")
		}
		f.call("GET", base+kind+"?sensitive=1&path="+q(".env"), "", 200)
	}

	if code := f.upload(base+"/upload?path="+q("page.html"), "application/octet-stream", "<script>", testOrigin); code != 200 {
		t.Fatal(code)
	}
	if code := f.upload(base+"/upload?path="+q("page.html"), "application/octet-stream", "again", testOrigin); code != 409 {
		t.Fatal("replaced without asking", code)
	}
	if code := f.upload(base+"/upload?replace=1&path="+q("page.html"), "application/octet-stream", "again", "http://evil.test"); code != 403 {
		t.Fatal(code)
	}
	if code := f.upload(base+"/upload?path="+q("form"), "text/plain", "x", testOrigin); code != 415 {
		t.Fatal(code)
	}
	r, _ := http.NewRequest("GET", f.url+base+"/download?path="+q("page.html"), nil)
	r.AddCookie(f.cookie)
	res, e := http.DefaultClient.Do(r)
	if e != nil {
		t.Fatal(e)
	}
	got, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if string(got) != "<script>" || res.Header.Get("Content-Type") != "application/octet-stream" || !strings.HasPrefix(res.Header.Get("Content-Disposition"), "attachment") {
		t.Fatal("a stored page could run in Kumo", string(got), res.Header)
	}

	change := func(want int, v map[string]any) { f.call("POST", base+"/change", body(v), want) }
	change(400, map[string]any{"action": "delete", "path": dir + "/a.txt"})
	change(400, map[string]any{"action": "chmod", "path": dir + "/a.txt", "confirm": true})
	change(200, map[string]any{"action": "mkdir", "path": dir + "/new", "confirm": true})
	change(409, map[string]any{"action": "rename", "path": dir + "/a.txt", "to": dir + "/page.html", "confirm": true})
	change(200, map[string]any{"action": "rename", "path": dir + "/a.txt", "to": dir + "/new/b", "confirm": true})
	change(409, map[string]any{"action": "delete", "path": dir + "/new", "confirm": true})
	change(200, map[string]any{"action": "delete", "path": dir + "/new/b", "confirm": true})
	change(404, map[string]any{"action": "delete", "path": dir + "/new/b", "confirm": true})

	for _, want := range [][2]string{{"file.read", "requested"}, {"file.save", "ok"}, {"file.save", "failed"}, {"file.download", "ok"}, {"file.upload", "ok"}, {"file.delete", "ok"}, {"file.rename", "failed"}} {
		if !f.audited(want[0], want[1]) {
			t.Error("not audited:", want)
		}
	}
	for _, a := range f.db.audits {
		if strings.Contains(a.Target+a.Result, "PRIVATE") || strings.Contains(a.Target+a.Result, "SECRET") {
			t.Fatal("content audited")
		}
	}
}
