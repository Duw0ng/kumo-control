package remote

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
)

func TestDotenv(t *testing.T) {
	for in, want := range map[string]string{"a$b #c": "'a$b #c'", `it's "$x" \n`: `"it's \"\$x\" \\n"`, "": "''"} {
		if got := dotenv(in); got != want {
			t.Error(got, want)
		}
	}
}

func TestParseAliases(t *testing.T) {
	m, e := ParseAliases(" 1.2.3.4=host.docker.internal, 2001:db8::1=near ,")
	if e != nil || m["1.2.3.4"] != "host.docker.internal" || m["2001:db8::1"] != "near" || len(m) != 2 {
		t.Fatal(m, e)
	}
	for _, bad := range []string{"x", "=y", "x=", "x=a:b", "x=a b"} {
		if _, e := ParseAliases(bad); e == nil {
			t.Error("accepted", bad)
		}
	}
}

func TestHomeScript(t *testing.T) {
	h := model.Home{Version: "1.0.0", Mode: model.HomeDomain, Host: "kumo.example.com", Port: 8090, At: time.Unix(0, 0).UTC()}
	for _, previous := range []string{"", "0.9.0"} {
		text := homeScript(h, previous, "/etc/ssl/certs/ca-certificates.crt", "1.2.3.4", 22, ".kumo-in-x")
		if out, e := exec.Command("sh", "-n", "-c", text).CombinedOutput(); e != nil {
			t.Fatal(string(out), e)
		}
	}
	if out, e := exec.Command("sh", "-n", "-c", homeLook).CombinedOutput(); e != nil {
		t.Fatal(string(out), e)
	}
	s := homeSettings(h, []string{"1.2.3.4"})
	if s["KUMO_PUBLIC_ORIGIN"] != "https://kumo.example.com" || s["KUMO_TRUSTED_PROXY_CIDRS"] == "" || s["KUMO_HOST_ALIASES"] != "1.2.3.4=host.docker.internal" {
		t.Fatal(s)
	}
	h.Mode = model.HomePrivate
	// Without a proxy in front nobody may say who the visitor is.
	if s = homeSettings(h, nil); s["KUMO_TRUSTED_PROXY_CIDRS"] != "" || s["KUMO_PUBLIC_ORIGIN"] != "http://127.0.0.1:8090" {
		t.Fatal(s)
	}
	if !strings.Contains(homeCompose, `"127.0.0.1:${KUMO_PORT:?}:8080"`) {
		t.Fatal("the panel must not be open to the network")
	}
}

func TestPackHome(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "web", "assets"), 0o755)
	os.WriteFile(filepath.Join(dir, "web", "assets", "a.js"), []byte("x"), 0o600)
	os.WriteFile(filepath.Join(dir, "kumo"), []byte("program"), 0o600)
	var out bytes.Buffer
	if e := packHome(&out, model.HomeFiles{Binary: filepath.Join(dir, "kumo"), Web: filepath.Join(dir, "web")}, "A='b'\n", ""); e != nil {
		t.Fatal(e)
	}
	to := t.TempDir()
	c := exec.Command("tar", "-xzf", "-", "-C", to)
	c.Stdin = &out
	if text, e := c.CombinedOutput(); e != nil {
		t.Fatal(string(text))
	}
	if i, e := os.Stat(filepath.Join(to, "next", "kumo")); e != nil || i.Mode().Perm()&0o100 == 0 {
		t.Fatal("the program cannot be executed", e)
	}
	if b, _ := os.ReadFile(filepath.Join(to, "next", "web", "assets", "a.js")); string(b) != "x" {
		t.Fatal("the panel is not whole")
	}
	if e := packHome(&bytes.Buffer{}, model.HomeFiles{Binary: filepath.Join(dir, "missing"), Web: dir}, "", ""); e == nil {
		t.Fatal("packed without the program")
	}
}

func TestOccupied(t *testing.T) {
	p := model.Proxy{Sites: []model.Site{{Host: "example.com", Target: "web:80"}, {Host: "kumo.example.com", Target: ":8090"}, {Host: "panel.example.com", Target: "kumo-control-kumo-1:8080"}}, Others: []string{"blog.example.com"}}
	for host, want := range map[string]bool{"example.com": true, "blog.example.com": true, "kumo.example.com": false, "panel.example.com": false, "new.example.com": false} {
		if occupied(p, host, 8090) != want {
			t.Error(host)
		}
	}
}
