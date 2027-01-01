package httpapi

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"encoding/pem"
	"io"
	"strings"
	"testing"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/store"
	"golang.org/x/crypto/ssh"
)

func (f *fakeRemote) DumpDatabase(context.Context, model.Server, []byte, string, string, io.Writer) error {
	return nil
}
func (f *fakeStore) SetBackup(_ context.Context, id string, on bool) error {
	s := f.servers[id]
	s.Backup = on
	f.servers[id] = s
	return nil
}
func (f *fakeStore) Backups(context.Context) ([]model.Backup, error)         { return []model.Backup{}, nil }
func (f *fakeStore) BackupPlans(context.Context) ([]model.BackupPlan, error) { return f.plans, nil }
func (f *fakeStore) SetBackupPlan(_ context.Context, p model.BackupPlan) error {
	f.plans = []model.BackupPlan{p}
	return nil
}
func (f *fakeStore) Checks(context.Context) ([]model.WebCheck, error) {
	return []model.WebCheck{{URL: "https://a.com"}}, nil
}
func (f *fakeStore) AddCheck(context.Context, model.WebCheck) error { return store.ErrLimit }

const adminPassword = `"password":"a-long-test-password"`

func TestBackupPermission(t *testing.T) {
	f := newTermFixture(t, true)
	f.api.Backups(t.TempDir())
	base := "/servers/srv"
	f.call("PUT", base+"/backup-plan", `{"container":"db","keep":7}`, 403)
	f.call("POST", base+"/backups", `{"container":"db","confirm":true}`, 403)
	f.call("PATCH", base+"/backup", `{"enabled":true,"confirm":true,"password":"wrong"}`, 403)
	if f.db.servers["srv"].Backup {
		t.Fatal("granted without the password")
	}
	f.call("PATCH", base+"/backup", `{"enabled":true,"confirm":true,`+adminPassword+`}`, 200)
	f.call("PUT", base+"/backup-plan", `{"container":"db","keep":91}`, 400)
	f.call("PUT", base+"/backup-plan", `{"container":"db","keep":7}`, 200)
	at := f.db.plans[0].NextAt
	f.call("PUT", base+"/backup-plan", `{"container":"db","keep":9}`, 200)
	if p := f.db.plans[0]; p.Keep != 9 || !p.NextAt.Equal(at) {
		t.Fatal("changing the number moved the schedule", p)
	}
	f.call("POST", base+"/backups", `{"container":"db","confirm":true}`, 404)
	f.call("GET", "/backups/../../etc/passwd/download", "", 404)
	f.call("GET", "/backups/"+strings.Repeat("a", 64)+"/download", "", 404)
}

func TestExportAndImport(t *testing.T) {
	f := newTermFixture(t, true)
	_, private, _ := ed25519.GenerateKey(rand.Reader)
	block, _ := ssh.MarshalPrivateKey(private, "")
	key := pem.EncodeToMemory(block)
	sealed, _ := f.api.vault.Seal("srv", key)
	f.db.servers["srv"] = model.Server{ID: "srv", Name: "VM", Host: "10.0.0.1", Port: 22, Username: "ubuntu", Fingerprint: "SHA256:" + strings.Repeat("A", 43), Control: true, Terminal: true, Backup: true, EncryptedKey: sealed}
	f.db.protections = map[string]map[string]bool{"srv": {"db": false}}

	const phrase = `"passphrase":"twelve or more"`
	f.call("POST", "/config/export", `{`+adminPassword+`,"passphrase":"short"}`, 400)
	f.call("POST", "/config/export", `{"password":"wrong",`+phrase+`}`, 403)
	file := f.call("POST", "/config/export", `{`+adminPassword+`,`+phrase+`}`, 200)
	if strings.Contains(string(file), "10.0.0.1") || strings.Contains(string(file), "PRIVATE KEY") {
		t.Fatal("export not encrypted")
	}
	send := func(want int, phrase string) string {
		raw, _ := json.Marshal(map[string]any{"password": "a-long-test-password", "passphrase": phrase, "file": file})
		return string(f.call("POST", "/config/import", string(raw), want))
	}
	send(400, "twelve or morE")
	if got := send(200, "twelve or more"); !strings.Contains(got, `"skipped":1`) || len(f.db.servers) != 1 {
		t.Fatal("existing server touched", got)
	}
	delete(f.db.servers, "srv")
	if got := send(200, "twelve or more"); !strings.Contains(got, `"added":1`) {
		t.Fatal(got)
	}
	for id, s := range f.db.servers {
		plain, e := f.api.vault.Open(id, s.EncryptedKey)
		if e != nil || string(plain) != string(key) || s.Host != "10.0.0.1" || id == "srv" {
			t.Fatal("key lost", e)
		}
		if s.Control || s.Terminal || s.Backup || s.Monitor {
			t.Fatal("permissions imported")
		}
		if v, ok := f.db.protections[id]["db"]; !ok || v {
			t.Fatal("protection lost")
		}
	}
	for _, a := range f.db.audits {
		if strings.Contains(a.Target+a.Result, "twelve") {
			t.Fatal("passphrase audited")
		}
	}
}
func (f *fakeRemote) System(context.Context, model.Server, []byte) (model.System, error) {
	return model.System{}, nil
}

func (f *fakeRemote) Folders(context.Context, model.Server, []byte, string) ([]model.Folder, error) {
	return []model.Folder{}, nil
}
func (f *fakeRemote) CopyFolders(context.Context, model.Server, []byte, string, []string, io.Writer) error {
	return nil
}
func (f *fakeRemote) RestoreFolders(context.Context, model.Server, []byte, string, []string, string, io.Reader) error {
	return nil
}

func TestFolderBackups(t *testing.T) {
	f := newTermFixture(t, true)
	f.api.Backups(t.TempDir())
	const base = "/servers/srv"
	f.call("GET", base+"/containers/x/folders", "", 403)
	f.call("PATCH", base+"/backup", `{"enabled":true,"confirm":true,`+adminPassword+`}`, 200)
	f.call("GET", base+"/containers/x/folders", "", 200)
	for _, paths := range []string{`[]`, `["/"]`, `["data"]`, `["/a/../../"]`, `["/proc/1"]`} {
		f.call("PUT", base+"/backup-plan", `{"container":"mc","keep":3,"files":true,"paths":`+paths+`}`, 400)
	}
	f.call("PUT", base+"/backup-plan", `{"container":"mc","keep":3,"files":true,"paths":["/a/b","/a"]}`, 200)
	if p := f.db.plans[0]; !p.Files || len(p.Paths) != 1 || p.Paths[0] != "/a" {
		t.Fatal(p)
	}
	f.call("POST", "/backups/cancel", `{"confirm":true}`, 409)
	f.call("POST", "/backups/"+strings.Repeat("a", 64)+"/restore", `{"confirm":true,`+adminPassword+`}`, 404)
}
