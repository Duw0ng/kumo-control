package remote

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
)

func shell(t *testing.T, home, script string) string {
	t.Helper()
	c := exec.Command("sh", "-c", script)
	c.Env = append(os.Environ(), "HOME="+home)
	out, e := c.CombinedOutput()
	if e != nil {
		t.Fatalf("%v: %s\n%s", e, out, script)
	}
	return string(out)
}

func TestVersions(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, "it's here")
	os.Mkdir(dir, 0o755)
	file, env := filepath.Join(dir, "compose.yaml"), filepath.Join(dir, ".env")
	put := func(p, s string) { os.WriteFile(p, []byte(s), 0o644) }
	read := func(p string) string { b, _ := os.ReadFile(p); return string(b) }
	source := model.ComposeSource{Dir: dir, Files: []string{file}, EnvFiles: []string{}} // .env is read by Compose itself
	keep := func() { shell(t, home, keepScript("app", source)+"; exit 0") }
	list := func() []model.ComposeVersion { return parseVersions(source, shell(t, home, listScript("app", source))) }
	if len(list()) != 0 {
		t.Fatal("versions before any")
	}
	put(file, "one\n")
	put(env, "PASSWORD=1\n")
	keep()
	keep() // equal: not repeated
	time.Sleep(1100 * time.Millisecond)
	put(file, "two\n")
	keep()
	l := list()
	if len(l) != 2 || !l[0].Current || l[1].Current || len(l[1].Changed) != 1 || l[1].Changed[0] != file {
		t.Fatalf("%+v", l)
	}
	info, _ := os.Stat(filepath.Join(home, ".kumo/versions/app", l[1].ID, "1"))
	if info == nil || info.Mode().Perm() != 0o600 {
		t.Fatal("the copy of .env is not private", info)
	}
	put(file, "three, never applied\n")
	before, _ := os.Stat(file)
	if out := shell(t, home, restoreScript("app", l[1].ID, source)); !strings.Contains(out, "@restored") {
		t.Fatal(out)
	}
	after, _ := os.Stat(file)
	if read(file) != "one\n" || read(env) != "PASSWORD=1\n" || !os.SameFile(before, after) {
		t.Fatal(read(file))
	}
	if l = list(); len(l) != 3 || !l[2].Current {
		t.Fatalf("the replaced files were not kept: %+v", l)
	}
	// The project moved: old files would land in the wrong place.
	os.Remove(env)
	if l = list(); l[2].Current || l[2].Changed[0] != env {
		t.Fatalf("%+v", l)
	}
	if out := shell(t, home, restoreScript("app", l[2].ID, source)); !strings.Contains(out, "@restored") || read(env) != "PASSWORD=1\n" {
		t.Fatal(out)
	}
	other := source
	other.Files = []string{filepath.Join(dir, "other.yaml")}
	if out := shell(t, home, restoreScript("app", l[1].ID, other)); !strings.Contains(out, "@files") {
		t.Fatal(out)
	}
	if out := shell(t, home, restoreScript("app", "20200101T000000Z-0000000000000000", source)); !strings.Contains(out, "@missing") {
		t.Fatal(out)
	}
	for i := range 25 {
		os.MkdirAll(filepath.Join(home, ".kumo/versions/app", time.Unix(int64(i), 0).UTC().Format("20060102T150405Z")+"-0000000000000000"), 0o700)
	}
	put(file, "four\n")
	keep()
	if n, _ := os.ReadDir(filepath.Join(home, ".kumo/versions/app")); len(n) != 20 {
		t.Fatal(len(n))
	}
}

// Keeping a copy never changes how the operation ended.
func TestRunScriptKeepsAppliedFiles(t *testing.T) {
	home := t.TempDir()
	file := filepath.Join(home, "c.yaml")
	os.WriteFile(file, []byte("x"), 0o644)
	s := model.ComposeSource{Dir: home, Files: []string{file}}
	for body, want := range map[string]int{"exit 3\n": 0, "exit 0\n": 1} {
		dir, _ := fakeDocker(t, body)
		out := shell(t, home, "PATH="+quote(dir)+":$PATH; "+runScript("docker compose", model.JobApply, s, "app"))
		n, _ := os.ReadDir(filepath.Join(home, ".kumo/versions/app"))
		if !strings.Contains(out, "@exit "+body[5:6]) || len(n) < want {
			t.Fatal(out, len(n))
		}
	}
}
