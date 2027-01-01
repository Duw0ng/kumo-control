package remote

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Duw0ng/kumo-control/internal/model"
)

const caddyExample = `{
	email a@example.com
}
(common) {
	encode gzip
}
example.com, www.example.com {
	root * /srv
	reverse_proxy {
		to app:3000
	}
	redir https://other.example.net{uri}
}
http://plain.example.com:8080 {
	respond "hi"
}
`

func TestSiteBlocks(t *testing.T) {
	if got := strings.Join(caddyHosts(caddyExample), " "); got != "example.com www.example.com plain.example.com" {
		t.Fatal(got)
	}
	conf := "server { listen 80; server_name One.example.com two.example.com; }\n  # server_name old.example.com;\nserver {\n\tserver_name\n\t  three.example.com;\n}\n" + nginxBlock("mine.example.com", "x", "127.0.0.1:1", false)
	if got := strings.Join(nginxHosts(conf), " "); got != "one.example.com two.example.com three.example.com" {
		t.Fatal(got)
	}
	a := addSite(caddyExample, caddyBlock("a.example.com", "app:80", "app:80", false))
	b := addSite(a, caddyBlock("b.example.com", "crafty:8443", "127.0.0.1:8443", true))
	if s := kumoSites(b); len(s) != 2 || s[0].Host != "a.example.com" || s[1].Target != "crafty:8443" {
		t.Fatal(s)
	}
	if got, ok := withoutSite(b, "b.example.com"); !ok || strings.TrimSpace(got) != strings.TrimSpace(a) {
		t.Fatal(got)
	}
	got, ok := withoutSite(a, "a.example.com")
	if !ok || strings.TrimSpace(got) != strings.TrimSpace(caddyExample) {
		t.Fatal(got)
	}
	if _, ok = withoutSite(a, "example.com"); ok {
		t.Fatal("removed somebody else's site")
	}
	if got, ok = withoutSite(strings.ReplaceAll(a, "\n", "\r\n"), "a.example.com"); !ok || strings.Contains(got, "a.example.com") {
		t.Fatal(got)
	}
	for _, h := range []string{"", "localhost", "a b.com", "a.com {", "-a.com", "a..com", "A.com", "a.com\nb.com", "*.a.com", "192.0.2.1"} {
		if ValidSiteHost(h) {
			t.Error(h)
		}
	}
	if !ValidSiteHost("a.xn--p1ai") || !ValidSiteHost("mi-app.example.com") {
		t.Error("valid name refused")
	}
}

func TestRedirects(t *testing.T) {
	for _, kind := range []string{model.ProxyCaddy, model.ProxyNginx} {
		text := addSite(addSite("", caddyBlock("example.com", "app:80", "app:80", false)), redirectBlock(kind, "www.example.com", "example.com"))
		s := kumoSites(text)
		if len(s) != 2 || s[0].Redirect != "" || s[1].Host != "www.example.com" || s[1].Redirect != "example.com" {
			t.Fatal(kind, s)
		}
		if rest, ok := withoutSite(text, "www.example.com"); !ok || strings.Contains(rest, "www") {
			t.Fatal(rest)
		}
	}
}

func TestUpstream(t *testing.T) {
	net := func(c *proxyContainer, name, gateway string) {
		if c.NetworkSettings.Networks == nil {
			c.NetworkSettings.Networks = map[string]struct{ Gateway string }{}
		}
		c.NetworkSettings.Networks[name] = struct{ Gateway string }{gateway}
	}
	host := proxyContainer{ID: "p", Names: []string{"/proxy"}, State: "running"}
	host.HostConfig.NetworkMode = "host"
	inside := proxyContainer{ID: "p", Names: []string{"/proxy"}, State: "running"}
	net(&inside, "web", "172.20.0.1")
	make := func(name, ip string, public int, network string) proxyContainer {
		c := proxyContainer{ID: name, Names: []string{"/" + name}, State: "running"}
		c.Ports = []rawPort{{ip, 80, public, "tcp"}}
		net(&c, network, "172.21.0.1")
		return c
	}
	all := []proxyContainer{make("local", "127.0.0.1", 8001, "x"), make("open", "0.0.0.0", 8002, "x"), make("shared", "", 0, "web"), make("hidden", "", 0, "x"), make("default", "", 0, "bridge")}
	stopped := make("stopped", "0.0.0.0", 8003, "x")
	stopped.State = "exited"
	all = append(all, stopped)
	for _, c := range []struct {
		unit   *proxyContainer
		name   string
		port   int
		want   string
		reason error
	}{
		{nil, "local", 80, "127.0.0.1:8001", nil}, {&host, "local", 80, "127.0.0.1:8001", nil}, {&host, "open", 80, "127.0.0.1:8002", nil},
		{&host, "shared", 80, "", ErrSiteClosed}, {&host, "", 9000, "127.0.0.1:9000", nil},
		{&inside, "shared", 80, "shared:80", nil}, {&inside, "open", 80, "172.20.0.1:8002", nil},
		{&inside, "local", 80, "", ErrSiteClosed}, {&inside, "hidden", 80, "", ErrSiteClosed}, {&inside, "", 9000, "172.20.0.1:9000", nil},
		{&inside, "stopped", 80, "", ErrSiteTarget}, {&inside, "none", 80, "", ErrSiteTarget}, {nil, "", 0, "", ErrSiteTarget}, {nil, "open", 81, "", ErrSiteClosed},
	} {
		p := proxy{unit: c.unit, all: all}
		got, _, e := p.upstream(model.SiteRequest{Container: c.name, Port: c.port})
		if got != c.want || !errors.Is(e, c.reason) {
			t.Errorf("%+v: %s %v", c, got, e)
		}
	}
}

func TestHostFile(t *testing.T) {
	c := proxyContainer{}
	add := func(kind, from, to string) {
		c.Mounts = append(c.Mounts, struct{ Type, Source, Destination string }{kind, from, to})
	}
	add("bind", "/srv/caddy", "/etc/caddy")
	add("volume", "/var/lib/docker/x", "/data")
	if got := c.hostFile("/etc/caddy/Caddyfile"); got != "/srv/caddy/Caddyfile" {
		t.Fatal(got)
	}
	add("bind", "/home/u/Caddyfile", "/etc/caddy/Caddyfile")
	if got := c.hostFile("/etc/caddy/Caddyfile"); got != "/home/u/Caddyfile" {
		t.Fatal(got)
	}
	if c.hostFile("/data/Caddyfile")+c.hostFile("/etc/caddyfile") != "" {
		t.Fatal("not a file of the server")
	}
}

// The proxy decides. If it refuses, the file must end exactly as it was.
func TestChangeScript(t *testing.T) {
	home := t.TempDir()
	file := filepath.Join(home, "Caddy file")
	read := func() string { b, _ := os.ReadFile(file); return string(b) }
	run := func(old, next, check, reload string) string {
		return shell(t, home, changeScript("", file, old, next, check, reload))
	}
	reload := `echo reload >> "$HOME/log"`
	os.WriteFile(file, []byte("old 'text'\n"), 0o644)
	before, _ := os.Stat(file)
	if out := run("other", "new", "true", reload); !strings.Contains(out, "@exit 90") || read() != "old 'text'\n" {
		t.Fatal(out)
	}
	if out := run("old 'text'\n", "new", "echo Error: line 3; false", reload); !strings.Contains(out, "@exit 92") || !strings.Contains(out, "Error: line 3") || read() != "old 'text'\n" {
		t.Fatal(out, read())
	}
	if out := run("old 'text'\n", "new", "true", "false"); !strings.Contains(out, "@exit 92") || read() != "old 'text'\n" {
		t.Fatal(out, read())
	}
	if out := run("old 'text'\n", "new $HOME `x`\n", "true", reload); !strings.Contains(out, "@exit 0") || read() != "new $HOME `x`\n" {
		t.Fatal(out, read())
	}
	after, _ := os.Stat(file)
	if !os.SameFile(before, after) {
		t.Fatal("a mounted file must keep its identity")
	}
	if n, _ := os.ReadDir(filepath.Join(home, ".kumo/proxy")); len(n) == 0 {
		t.Fatal("no copy")
	}
	file = filepath.Join(home, "new.conf") // nginx: one file for each site
	if out := run("", "x", "false", reload); !strings.Contains(out, "@exit 92") {
		t.Fatal(out)
	}
	if _, e := os.Stat(file); e == nil {
		t.Fatal("the refused file stayed")
	}
	run("", "x", "true", reload)
	run("x", "", "true", reload)
	if _, e := os.Stat(file); e == nil {
		t.Fatal("the file was not removed")
	}
}

func TestRefusal(t *testing.T) {
	got := refusal(`{"level":"info","msg":"using adjacent Caddyfile"}` + "\n2026/12/31 INFO\tx\nError: adapting config using caddyfile: ambiguous site definition: a.example.com\nexit\n")
	if !strings.Contains(got, "ambiguous") {
		t.Fatal(got)
	}
}
