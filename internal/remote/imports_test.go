package remote

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Duw0ng/kumo-control/internal/model"
)

func zipOf(names ...string) []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, n := range names {
		w, _ := z.Create(n)
		io.WriteString(w, "text of "+n)
	}
	z.Close()
	return b.Bytes()
}

func unpacked(t *testing.T, raw []byte) (map[string]string, map[string]int64, error) {
	t.Helper()
	write, e := PackArchive(bytes.NewReader(raw), int64(len(raw)))
	if e != nil {
		return nil, nil, e
	}
	var b bytes.Buffer
	w := tar.NewWriter(&b)
	if e = write(w); e != nil {
		return nil, nil, e
	}
	w.Close()
	files, modes := map[string]string{}, map[string]int64{}
	for r := tar.NewReader(&b); ; {
		h, e := r.Next()
		if e != nil {
			return files, modes, nil
		}
		text, _ := io.ReadAll(r)
		files[h.Name], modes[h.Name] = string(text), h.Mode
	}
}

func TestArchives(t *testing.T) {
	got, modes, e := unpacked(t, zipOf("app-main/compose.yaml", "app-main/.env", "app-main/run.sh", `app-main\src\a.js`))
	if e != nil || len(got) != 4 || got["compose.yaml"] != "text of app-main/compose.yaml" || modes[".env"] != 0o600 || modes["run.sh"] != 0o755 || got["src/a.js"] == "" {
		t.Fatal(got, modes, e)
	}
	if got, _, _ = unpacked(t, zipOf("a/x", "b/y")); got["a/x"] == "" || got["b/y"] == "" {
		t.Fatal("folders dropped", got)
	}
	for _, bad := range [][]byte{zipOf("../../.ssh/authorized_keys"), zipOf("/etc/passwd"), zipOf(`C:\x`), zipOf(`a\..\..\x`), []byte("hello, not an archive"), {}, zipOf()} {
		if _, _, e := unpacked(t, bad); !errors.Is(e, ErrImportArchive) {
			t.Error("accepted", e)
		}
	}
	whole := zipOf("a", "b")
	if _, _, e := unpacked(t, whole[:len(whole)-9]); e == nil {
		t.Error("cut archive accepted")
	}

	var b bytes.Buffer
	g := gzip.NewWriter(&b)
	w := tar.NewWriter(g)
	w.WriteHeader(&tar.Header{Name: "p/", Typeflag: tar.TypeDir, Mode: 0o755})
	w.WriteHeader(&tar.Header{Name: "p/link", Typeflag: tar.TypeSymlink, Linkname: "/etc/passwd"})
	w.WriteHeader(&tar.Header{Name: "p/Dockerfile", Typeflag: tar.TypeReg, Mode: 0o4755, Size: 2})
	w.Write([]byte("ok"))
	w.Close()
	g.Close()
	got, modes, e = unpacked(t, b.Bytes())
	if e != nil || !reflect.DeepEqual(got, map[string]string{"Dockerfile": "ok"}) || modes["Dockerfile"] != 0o755 {
		t.Fatal(got, modes, e)
	}
}

func TestGitURL(t *testing.T) {
	if u, e := GitURL(" https://github.com/a/b.git "); e != nil || u != "https://github.com/a/b.git" {
		t.Fatal(u, e)
	}
	for _, bad := range []string{"http://a/b", "git@github.com:a/b", "https://t:x@github.com/a/b", "ext::sh -c id", "file:///etc", "https://github.com/", "https://a/b?token=1", "--upload-pack=x"} {
		if _, e := GitURL(bad); e == nil {
			t.Error(bad)
		}
	}
}

// The clone script runs in a real shell with a fake git.
func TestCloneScript(t *testing.T) {
	home := t.TempDir()
	bin := t.TempDir()
	run := func(git string) (string, int) {
		os.WriteFile(filepath.Join(bin, "git"), []byte("#!/bin/sh\nfor last; do :; done\n"+git), 0o755)
		c := exec.Command("sh", "-c", cloneScript("app", "https://h/a'b", "main"))
		c.Env = []string{"PATH=" + bin + ":" + os.Getenv("PATH"), "HOME=" + home}
		var text bytes.Buffer
		r := &exitReader{out: &text}
		c.Stdout = r
		if e := c.Run(); e != nil {
			t.Fatal(e)
		}
		n, _ := r.code()
		return text.String(), n
	}
	if _, n := run("mkdir \"$last\"; exit 128\n"); n != 128 {
		t.Fatal(n)
	}
	if list, _ := os.ReadDir(filepath.Join(home, "kumo")); len(list) != 0 {
		t.Fatal("a failed clone left files", list)
	}
	if text, n := run("mkdir \"$last\"; echo \"$*\"\n"); n != 0 || !strings.Contains(text, "--depth 1 --branch main -- https://h/a'b") {
		t.Fatal(text, n)
	}
	if _, n := run("exit 0\n"); n != 17 {
		t.Fatal("existing folder replaced", n)
	}
	if list, _ := os.ReadDir(filepath.Join(home, "kumo")); len(list) != 1 || list[0].Name() != "app" {
		t.Fatal(list)
	}
}

func TestInspect(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, "kumo", "app")
	os.MkdirAll(filepath.Join(dir, "node_modules", "x"), 0o755)
	os.WriteFile(filepath.Join(dir, "node_modules", "x", "compose.yaml"), nil, 0o644)
	look := func() model.Imported {
		t.Helper()
		c := exec.Command("sh", "-c", strings.Replace(strings.ReplaceAll(inspectScript, "%%", "%"), "%s", quote("app"), 1))
		c.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + home}
		out, e := c.Output()
		if e != nil {
			t.Fatal(e)
		}
		p, e := parseImported("app", string(out))
		if e != nil || p.Dir != dir {
			t.Fatal(p, e)
		}
		return p
	}
	put := func(name, text string) { os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644) }
	if p := look(); p.Kind != "unknown" || len(p.Propose) != 0 {
		t.Fatalf("%+v", p)
	}
	put("package.json", `{"scripts":{"build":"vite build"},"devDependencies":{"vite":"7"}}`)
	put("package-lock.json", "{}")
	p := look()
	if p.Kind != "node" || len(p.Propose) != 3 || !strings.Contains(p.Propose[0].Text, "npm ci") || !strings.Contains(p.Propose[0].Text, "/app/dist") || !strings.Contains(p.Propose[2].Text, `:80"`) {
		t.Fatalf("%+v", p)
	}
	put("Dockerfile", "FROM x\nexpose 5000\n")
	if p = look(); p.Kind != "dockerfile" || len(p.Propose) != 1 || !strings.Contains(p.Propose[0].Text, `:5000"`) {
		t.Fatalf("%+v", p)
	}
	os.MkdirAll(filepath.Join(dir, "deploy"), 0o755)
	put("deploy/docker-compose.yml", "")
	put(".env.example", "")
	if p = look(); p.Kind != "compose" || !reflect.DeepEqual(p.Compose, []string{"deploy/docker-compose.yml"}) || len(p.Env) != 1 {
		t.Fatalf("%+v", p)
	}
}

func TestRecipes(t *testing.T) {
	for files, want := range map[string]string{"requirements.txt main.py": "uvicorn", "index.html": "nginx", "index.php": "php", "go.mod": "golang", "requirements.txt manage.py": "manage.py"} {
		_, out, _ := proposal("x", strings.Fields(files), map[string]string{"requirements.txt": "fastapi\n"}, []string{"8080", "8000"})
		if len(out) != 3 || strings.Contains(out[2].Text, ":8080:") || strings.Contains(out[2].Text, ":8000:8000") || !strings.Contains(out[0].Text, want) {
			t.Error(files, out)
		}
	}
}

func TestComposeRisks(t *testing.T) {
	list, ok := composeRisks(`{"services":{"a":{"privileged":true,"environment":{"P":"SECRET"},"restart":"always","volumes":[{"type":"bind","source":"/var/run/docker.sock"},{"type":"bind","source":"/"},{"type":"bind","source":"/srv/x"},{"type":"volume","source":"/etc"}],"ports":[{"published":"80","protocol":"tcp"},{"host_ip":"127.0.0.1","published":"81"}],"cap_add":["CAP_SYS_ADMIN","NET_ADMIN"]}}}`)
	got := ""
	for _, r := range list {
		got += r.Code + ":" + r.Detail + " "
	}
	if !ok || got != "privileged: capability:SYS_ADMIN docker_socket: host_folder:/ public_port:80/tcp " {
		t.Fatal(got)
	}
	if _, ok = composeRisks("{"); ok {
		t.Fatal("unreadable configuration shown as safe")
	}
}
