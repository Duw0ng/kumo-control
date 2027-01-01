package httpapi

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
)

func (f *fakeRemote) ComposePlan(context.Context, model.Server, []byte, model.ComposeTarget, map[string]bool) (model.ComposePlan, error) {
	return f.compose, nil
}
func (f *fakeRemote) RunCompose(_ context.Context, _ model.Server, _ []byte, _ model.ComposeTarget, _ string, out io.Writer) (int, error) {
	io.WriteString(out, strings.Repeat("x", outputLimit)+"SECRET END")
	return 1, nil
}

func TestComposeConsent(t *testing.T) {
	const url = "/servers/srv/projects/app/compose"
	f := newTermFixture(t, false)
	f.call("GET", url, "", 403) // needs the terminal permission

	f = newTermFixture(t, true)
	s := f.db.servers["srv"]
	s.Control = true
	f.db.servers["srv"] = s
	f.remote.compose = model.ComposePlan{Project: "app", Revision: "r1", Changes: []model.ComposeChange{{Name: "db", Change: model.ComposeRecreate, State: "running", Protected: true}}}
	f.call("GET", url, "", 200)
	send := func(extra string, want int) []byte {
		return f.call("POST", url, `{"action":"apply","confirm":true`+extra+`}`, want)
	}
	f.call("POST", url, `{"action":"destroy","confirm":true}`, 400)
	send(`,"revision":"old"`, 409)
	for action, code := range map[string]int{"down": 409, "update": 409, "clone": 400} {
		f.call("POST", url, `{"action":"`+action+`","confirm":true,"revision":"r1","confirmName":"app"}`, code)
	}
	f.remote.compose.Imported = true
	f.call("POST", url, `{"action":"down","confirm":true,"revision":"r1"}`, 400)
	f.call("POST", url, `{"action":"rebuild","confirm":true,"revision":"r1"}`, 400)
	send(`,"revision":"r1"`, 400)
	send(`,"revision":"r1","confirmName":"db"`, 400)
	send(`,"revision":"r1","confirmName":"app"`, 400) // default stop time not accepted
	var j model.Job
	json.Unmarshal(send(`,"revision":"r1","confirmName":"app","defaultTimeoutAcknowledged":true`, 202), &j)
	for range 100 {
		if stored, _ := f.db.GetJob(context.Background(), j.ID); !stored.Active() {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	var out struct{ Text string }
	json.Unmarshal(f.call("GET", "/jobs/"+j.ID+"/output", "", 200), &out)
	if len(out.Text) != outputLimit || !strings.HasSuffix(out.Text, "SECRET END") {
		t.Fatal(len(out.Text))
	}
	if raw := string(f.call("GET", "/jobs/"+j.ID, "", 200)); strings.Contains(raw, "SECRET") || !strings.Contains(raw, "compose_failed") {
		t.Fatal(raw)
	}
	f.call("GET", "/jobs/none/output", "", 404)
}

func (f *fakeRemote) RunClone(context.Context, model.Server, []byte, string, string, string, io.Writer) (int, error) {
	return 0, nil
}
func (f *fakeRemote) StageUpload(_ context.Context, _ model.Server, _ []byte, _ model.ComposeTarget, write func(*tar.Writer) error) (model.Upload, error) {
	return model.Upload{ID: "abcdef"}, write(tar.NewWriter(io.Discard))
}
func (f *fakeRemote) UploadMove(context.Context, model.Server, []byte, model.ComposeTarget, io.Writer) (model.GitMove, error) {
	return model.GitMove{Code: 1}, nil
}
func (f *fakeRemote) Uploads(context.Context, model.Server, []byte, string) ([]model.UploadedVersion, error) {
	return []model.UploadedVersion{}, nil
}
func (f *fakeRemote) CreateProject(_ context.Context, _ model.Server, _ []byte, name string, write func(*tar.Writer) error) error {
	f.created = &bytes.Buffer{}
	w := tar.NewWriter(f.created)
	if e := write(w); e != nil {
		return e
	}
	return w.Close()
}
func (f *fakeRemote) InspectProject(context.Context, model.Server, []byte, string) (model.Imported, error) {
	return model.Imported{Kind: "compose"}, nil
}
func (f *fakeRemote) ListProjects(context.Context, model.Server, []byte) ([]string, error) {
	return []string{"a"}, nil
}

func TestImports(t *testing.T) {
	const url = "/servers/srv/imports"
	f := newTermFixture(t, false)
	f.call("GET", url, "", 403)
	f.call("POST", url, `{"name":"a","compose":"x","confirm":true}`, 403)
	f.call("POST", url, `{"name":"a","url":"https://github.com/a/b","confirm":true}`, 403)

	f = newTermFixture(t, true)
	f.call("GET", url, "", 200)
	for body, want := range map[string]int{
		`{"name":"a","compose":"x"}`:                                            400,
		`{"name":"../a","compose":"x","confirm":true}`:                          400,
		`{"name":"a","compose":" ","confirm":true}`:                             400,
		`{"name":"a","url":"https://user:token@github.com/a/b","confirm":true}`: 400,
		`{"name":"a","url":"file:///etc","confirm":true}`:                       400,
		`{"name":"a","url":"https://github.com/a/b","confirm":true}`:            403, // no container control
	} {
		f.call("POST", url, body, want)
	}
	f.call("POST", url, `{"name":"a","compose":"services: {}\r\n#\n  - ./media:/media\n  - ./a.conf:/x\n  - ../out:/y\n","env":"PASSWORD=SECRET","confirm":true}`, 200)
	r := tar.NewReader(f.remote.created)
	h, _ := r.Next()
	if h.Name != "media/" || h.Typeflag != tar.TypeDir {
		t.Fatal("the folder to upload files to would belong to root", h)
	}
	h, _ = r.Next()
	if h.Name != ".env" || h.Mode != 0o600 {
		t.Fatal(h)
	}
	if h, _ = r.Next(); h.Name != "compose.yaml" {
		t.Fatal(h)
	}
	if b, _ := io.ReadAll(r); !strings.HasPrefix(string(b), "services: {}\n") {
		t.Fatalf("%q", b)
	}
	for _, a := range f.db.audits {
		if strings.Contains(a.Target+a.Action+a.Result, "SECRET") {
			t.Fatal("secret audited")
		}
	}
	s := f.db.servers["srv"]
	s.Control = true
	f.db.servers["srv"] = s
	f.call("POST", url, `{"name":"a","url":"https://github.com/a/b","confirm":true}`, 202)
}
