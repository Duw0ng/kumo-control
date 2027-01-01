package remote

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Duw0ng/kumo-control/internal/model"
)

// The settled configuration comes from the real Docker Compose, and what Kumo
// writes is read back by it.
func TestSeparate(t *testing.T) {
	if exec.Command("docker", "compose", "version").Run() != nil {
		t.Skip("docker compose not installed")
	}
	dir := t.TempDir()
	config := func(project string, files ...string) copyConfig {
		t.Helper()
		args := []string{"compose", "-p", project, "--project-directory", dir}
		for _, f := range files {
			args = append(args, "-f", filepath.Join(dir, f))
		}
		out, e := exec.Command("docker", append(args, "config", "--format", "json")...).Output()
		if e != nil {
			var exit *exec.ExitError
			errors.As(e, &exit)
			t.Fatal(string(exit.Stderr))
		}
		var c copyConfig
		if e = json.Unmarshal(out, &c); e != nil {
			t.Fatal(e)
		}
		return c
	}
	write := func(name, text string) {
		if e := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); e != nil {
			t.Fatal(e)
		}
	}
	write("compose.yaml", `services:
  web:
    build: .
    image: tienda:latest
    container_name: tienda-web
    ports: ["80:80", "127.0.0.1:8443:443", "53:53/udp", "9000"]
    labels: {traefik.enable: "true", nota: "a$$b"}
    networks: [default, proxy]
    volumes: ["./codigo:/codigo", "/etc/localtime:/etc/localtime:ro", "datos:/datos", "fuera:/fuera", "propio:/p"]
  db:
    image: postgres:17
    volumes: ["datos:/var/lib/postgresql/data"]
volumes:
  datos: {name: tienda_datos_fijos}
  fuera: {external: true}
  propio: {}
networks:
  proxy: {external: true, name: caddy_red}
`)
	original := config("tienda", "compose.yaml")
	text, ports, e := separate("tienda-prueba", "tienda", dir, config("tienda-prueba", "compose.yaml"), map[int]bool{18080: true, 18098: true})
	if e != nil {
		t.Fatal(e)
	}
	write("compose.override.yaml", text)
	last := config("tienda-prueba", "compose.yaml", "compose.override.yaml")
	if !apart("tienda-prueba", last, original) {
		t.Fatalf("still shared:\n%s\n%+v", text, last)
	}
	if apart("tienda-prueba", config("tienda-prueba", "compose.yaml"), original) {
		t.Fatal("without the override it is shared, and it was not noticed")
	}
	want := map[int]int{80: 18081, 8443: 18443, 53: 18053}
	for _, p := range ports {
		if want[p.From] == 0 && p.From != 53 || p.From == 8443 && p.To != 18443 {
			t.Error(p)
		}
	}
	web := last.Services["web"]
	if len(ports) != 3 || len(web.Ports) != 4 || web.Labels["nota"] != original.Services["web"].Labels["nota"] || len(web.Labels) != 1 || web.Image == original.Services["web"].Image {
		t.Errorf("%+v %+v", ports, web)
	}
	if last.Volumes["datos"].Name != "tienda-prueba_datos" || last.Volumes["fuera"].External || last.Networks["proxy"].Name != "tienda-prueba_proxy" {
		t.Errorf("%+v %+v", last.Volumes, last.Networks)
	}
	if !copyMark.MatchString(strings.Split(text, "\n")[0]) {
		t.Error("mark")
	}

	for name, service := range map[string]string{
		"host network": `network_mode: host`, "other container": `network_mode: "container:x"`, "host pid": `pid: host`,
		"folder outside": `volumes: ["/srv/fotos:/fotos"]`, "docker socket": `volumes: ["/var/run/docker.sock:/var/run/docker.sock"]`,
		"fixed address": `networks: {default: {ipv4_address: 172.30.0.5}}`,
	} {
		write("compose.yaml", "services:\n  a:\n    image: x\n    "+service+"\n")
		if _, _, e := separate("b", "a", dir, config("b", "compose.yaml"), map[int]bool{}); !errors.Is(e, ErrCopyShared) {
			t.Error(name, e)
		}
	}
}

func TestParseCopies(t *testing.T) {
	id := strings.Repeat("a", 40)
	out := "x\n@copies\napp\t# kumo:copy-of otra\t" + id + "\t2026\tuno\napp-prueba\t# kumo:copy-of app\t" + id + "\t2026\tdos\najena\t# kumo:copy-of zeta\t" + id + "\t2026\ttres\nrota\t# kumo:copy-of app\t\n@end\n"
	var g model.GitStatus
	parseCopies("app", out, &g)
	if g.CopyOf != "otra" || len(g.Copies) != 1 || g.Copies[0].Name != "app-prueba" || g.Copies[0].Head.Subject != "dos" {
		t.Fatalf("%+v", g)
	}
}
