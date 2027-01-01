package remote

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pkg/sftp"
)

type duplex struct {
	io.Reader
	io.WriteCloser
}

// localFiles serves the test's own temporary folder through a real SFTP
// client and server connected in memory.
func localFiles(t *testing.T) *Files {
	cr, sw := io.Pipe()
	sr, cw := io.Pipe()
	server, e := sftp.NewServer(duplex{sr, sw})
	if e != nil {
		t.Fatal(e)
	}
	go func() { server.Serve(); server.Close() }()
	client, e := sftp.NewClientPipe(cr, cw)
	if e != nil {
		t.Fatal(e)
	}
	f := NewFiles(client, func() { server.Close() })
	t.Cleanup(f.Close)
	return f
}

func names(t *testing.T, dir string) string {
	list, e := os.ReadDir(dir)
	if e != nil {
		t.Fatal(e)
	}
	out := []string{}
	for _, i := range list {
		out = append(out, i.Name())
	}
	return strings.Join(out, " ")
}

func TestFilesTextLifecycle(t *testing.T) {
	f, dir := localFiles(t), t.TempDir()
	p := filepath.Join(dir, "ñandú.txt")
	first, e := f.SaveText(p, "uno\n", "")
	if e != nil || first.Text != "uno\n" {
		t.Fatal(first, e)
	}
	if _, e = f.SaveText(p, "otro", ""); !errors.Is(e, ErrFileExists) {
		t.Fatal("creating overwrote a file", e)
	}
	os.Chmod(p, 0o640)
	link := filepath.Join(dir, "link")
	os.Link(p, link) // same inode: proves the file is written in place
	second, e := f.SaveText(p, "dos", first.Revision)
	if e != nil {
		t.Fatal(e)
	}
	b, _ := os.ReadFile(link)
	i, _ := os.Stat(p)
	if string(b) != "dos" || i.Mode().Perm() != 0o640 {
		t.Fatal("not written in place", string(b), i.Mode())
	}
	if _, e = f.SaveText(p, "tres", first.Revision); !errors.Is(e, ErrFileChanged) {
		t.Fatal("lost update", e)
	}
	if got := names(t, dir); got != "link ñandú.txt" {
		t.Fatal("leftovers:", got)
	}
	if got, e := f.ReadText(p); e != nil || got.Revision != second.Revision {
		t.Fatal(got, e)
	}
	os.WriteFile(p, []byte{1, 0, 2}, 0o600)
	if _, e = f.ReadText(p); !errors.Is(e, ErrFileNotText) {
		t.Fatal(e)
	}
	os.WriteFile(p, make([]byte, MaxTextFile+1), 0o600)
	if _, e = f.ReadText(p); !errors.Is(e, ErrFileTooLarge) {
		t.Fatal(e)
	}
	if _, e = f.ReadText(dir); !errors.Is(e, ErrFileKind) {
		t.Fatal(e)
	}
	if _, e = f.ReadText(dir + "/none"); !errors.Is(e, ErrFileMissing) {
		t.Fatal(e)
	}
}

func TestFilesUpload(t *testing.T) {
	f, dir := localFiles(t), t.TempDir()
	p := filepath.Join(dir, "a.bin")
	if e := f.Upload(p, strings.NewReader("12345"), 5, false); e != nil {
		t.Fatal(e)
	}
	if e := f.Upload(p, strings.NewReader("x"), 1, false); !errors.Is(e, ErrFileExists) {
		t.Fatal(e)
	}
	for name, size := range map[string]int64{"cut short": 9, "longer than announced": 2} {
		if e := f.Upload(p, strings.NewReader("12345"), size, true); e == nil {
			t.Fatal(name, "accepted")
		}
	}
	if b, _ := os.ReadFile(p); string(b) != "12345" || names(t, dir) != "a.bin" {
		t.Fatal("a failed upload changed something", string(b), names(t, dir))
	}
	os.Chmod(p, 0o600)
	if e := f.Upload(p, strings.NewReader("new"), 3, true); e != nil {
		t.Fatal(e)
	}
	if i, _ := os.Stat(p); i.Size() != 3 || i.Mode().Perm() != 0o600 {
		t.Fatal(i.Size(), i.Mode())
	}
}

func TestFilesListMoveDelete(t *testing.T) {
	f, dir := localFiles(t), t.TempDir()
	sub := filepath.Join(dir, "sub")
	if e := f.Mkdir(sub); e != nil {
		t.Fatal(e)
	}
	if e := f.Mkdir(sub); !errors.Is(e, ErrFileExists) {
		t.Fatal(e)
	}
	os.WriteFile(sub+"/b", nil, 0o600)
	os.WriteFile(dir+"/.env", nil, 0o600)
	os.Symlink(sub, dir+"/zlink")
	l, e := f.List(dir + "/sub/..")
	if e != nil || l.Path != dir || len(l.Entries) != 3 {
		t.Fatal(l, e)
	}
	if x := l.Entries; x[0].Type != "dir" || !x[1].Sensitive || x[2].Type != "link" || !x[2].Folder || x[2].Target != sub {
		t.Fatalf("%+v", x)
	}
	if e = f.Rename(sub+"/b", dir+"/.env"); !errors.Is(e, ErrFileExists) {
		t.Fatal("rename replaced a file", e)
	}
	if e = f.Delete(sub); !errors.Is(e, ErrFolderNotEmpty) {
		t.Fatal(e)
	}
	if e = f.Delete(dir + "/zlink"); e != nil {
		t.Fatal(e)
	}
	if _, e = os.Stat(sub + "/b"); e != nil {
		t.Fatal("deleting a link touched its target")
	}
	if e = f.Rename(sub+"/b", dir+"/b"); e != nil {
		t.Fatal(e)
	}
	if e = f.Delete(sub); e != nil || names(t, dir) != ".env b" {
		t.Fatal(e, names(t, dir))
	}
	if f.Delete("/") == nil {
		t.Fatal("root")
	}
}

func TestPathsAndSensitive(t *testing.T) {
	for in, want := range map[string]string{"/a/../b/": "/b", "/../..": "/", "a": "", "": "", "/a\x00b": ""} {
		if got, _ := CleanPath(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
	for p, want := range map[string]bool{"/x/.env": true, "/x/.env.local": true, "/x/.env.example": false, "/x/prod.env": true, "/h/.ssh/config": true, "/h/.ssh/id.pub": false, "/h/.ssh": false, "/x/a.key": true, "/etc/shadow": true, "/x/docker-compose.yml": false, "/x/monkey": false} {
		if Sensitive(p) != want {
			t.Error(p)
		}
	}
}
