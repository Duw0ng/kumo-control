package remote

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/Duw0ng/kumo-control/internal/model"
)

func TestUploads(t *testing.T) {
	home := t.TempDir()
	run := func(script string) string {
		t.Helper()
		c := exec.Command("sh", "-c", script)
		c.Env = []string{"HOME=" + home, "PATH=" + os.Getenv("PATH")}
		out, e := c.Output()
		if e != nil {
			t.Fatal(script, e, string(out))
		}
		return string(out)
	}
	dir := home + "/kumo/app"
	source := model.ComposeSource{Dir: dir, Files: []string{dir + "/compose.yaml"}}
	stage := func(files string) (model.Upload, string) {
		t.Helper()
		run(`rm -rf ~/v; mkdir ~/v; cd ~/v; ` + files + `; touch .kumo-complete; tar -czf ~/v.tgz *  .[a-z]*`)
		out := run(`(` + stageScript("app", source) + `) < ~/v.tgz`)
		u, _ := parseUpload(out)
		return u, out
	}
	apply := func(id, want string) string {
		t.Helper()
		out := run(applyScript(model.ComposeTarget{Project: "app", Upload: id, Name: "v's.zip"}, source))
		if !strings.Contains(out, "@exit "+want+"\n") {
			t.Fatal(out)
		}
		return out
	}
	back := func(id, want string) {
		t.Helper()
		if out := run(backScript(model.ComposeTarget{Project: "app", Back: id}, source)); !strings.Contains(out, "@exit "+want+"\n") {
			t.Fatal(out)
		}
	}
	all := func() string {
		return run(`cd ~/kumo/app; find . -type f | sort | while read -r f; do printf '%s=%s ' "$f" "$(cat "$f")"; done; [ -x run ] && echo x; exit 0`)
	}
	run(`mkdir -p ~/kumo/app/data; cd ~/kumo/app; echo a >compose.yaml; echo 1 >'a b.js'; echo viejo >viejo.js; echo mio >.env; echo vivo >data/app.db; echo r >run; chmod +x run; printf '# kumo:network x y\n' >compose.override.yaml`)
	first := all()
	v2 := `mkdir -p src data; echo a >compose.yaml; echo 2 >'a b.js'; echo n >src/n.js; echo no >.env; echo ej >.env.example; echo no >data/app.db; echo r2 >run; echo no >compose.override.yaml`
	u, out := stage(v2)
	if u.Added.Total != 2 || u.Changed.Total != 2 || u.Kept.Total != 3 || u.Removed.Total != 0 || u.Same != 1 || u.Changed.Files[0] != "a b.js" {
		t.Fatalf("%+v %s", u, out)
	}
	if all() != first {
		t.Fatal("looking changed the project")
	}
	apply(u.ID, "0")
	second := all()
	for _, x := range []string{"./a b.js=2 ", "./.env=mio ", "./data/app.db=vivo ", "./src/n.js=n ", "./viejo.js=viejo ", "./run=r2 ", "./compose.override.yaml=# kumo"} {
		if !strings.Contains(second, x) {
			t.Fatal(x, second)
		}
	}
	if !strings.HasSuffix(second, "x\n") {
		t.Fatal("no longer a program")
	}
	apply(u.ID, "1") // not twice

	// The third one drops a file of the second, and one that was edited by hand.
	run(`echo m >~/kumo/app/.env.example; echo mano >'` + dir + `/a b.js'`)
	w, out := stage(`echo a >compose.yaml; echo 3 >'a b.js'; echo r2 >run`)
	if w.Removed.Total != 1 || w.Removed.Files[0] != "src/n.js" || w.Edited.Total != 1 || w.Changed.Total != 1 {
		t.Fatalf("%+v %s", w, out)
	}
	apply(w.ID, "0")
	if now := all(); strings.Contains(now, "src/n.js") || !strings.Contains(now, ".env.example=m ") || !strings.Contains(now, "a b.js=3") {
		t.Fatal(now)
	}
	back(u.ID, "1") // only the last one
	back(w.ID, "0")
	if now := all(); !strings.Contains(now, "src/n.js=n") || !strings.Contains(now, "a b.js=mano") {
		t.Fatal(now)
	}
	back(u.ID, "0")
	if now := strings.Replace(all(), "./.env.example=m ", "", 1); now != first {
		t.Fatal(first, now)
	}

	// Another name for the Compose file would leave the old one in charge.
	if _, out := stage(`echo b >docker-compose.yml`); !strings.Contains(out, "@compose\n") || !strings.Contains(out, "@exit 3") {
		t.Fatal(out)
	}
	// A cut upload, a link that leads outside, a folder in the place of a file.
	run(`cd; echo nada >x; gzip -c x >v.tgz`)
	if out := run(`(` + stageScript("app", source) + `) < ~/v.tgz 2>/dev/null`); strings.Contains(out, "@exit 0") || strings.Contains(out, "@id") {
		t.Fatal(out)
	}
	run(`mkdir ~/fuera; ln -s ~/fuera ~/kumo/app/enlace; mkdir ~/kumo/app/carpeta`)
	before := all()
	for _, files := range []string{`mkdir enlace; echo x >enlace/f`, `echo x >carpeta`} {
		u, _ := stage(files + `; echo 9 >'a b.js'`)
		apply(u.ID, "1")
		if all() != before || run("ls ~/fuera") != "" {
			t.Fatal(all())
		}
	}
	// A write that fails in the middle puts everything back.
	u, _ = stage(`mkdir nuevo; echo x >nuevo/f; echo 9 >'a b.js'`)
	script := strings.Replace(applyScript(model.ComposeTarget{Project: "app", Upload: u.ID}, source), `rm -f --) &&`, `rm -f --) && false &&`, 1)
	if out := run(script); !strings.Contains(out, "@exit 1") || all() != before || run(`cat ~/.kumo/uploads/app/stack`) != "" {
		t.Fatal(out, all())
	}
	if out := run(`(` + stageScript("app", model.ComposeSource{Files: []string{"/srv/app/compose.yaml"}}) + `) < ~/v.tgz`); !strings.Contains(out, "@outside") {
		t.Fatal(out)
	}
}
