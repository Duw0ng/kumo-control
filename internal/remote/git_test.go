package remote

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Duw0ng/kumo-control/internal/model"
)

func TestGitAddress(t *testing.T) {
	for raw, want := range map[string]string{
		"https://github.com/a/b":               "git@github.com:a/b",
		"https://github.com/a/b.git/":          "git@github.com:a/b.git",
		"git@github.com:a/b.git":               "git@github.com:a/b.git",
		"ssh://git@git.example.com:2222/a/b":   "ssh://git@git.example.com:2222/a/b",
		"https://gitlab.com/grupo/sub/app.git": "git@gitlab.com:grupo/sub/app.git",
	} {
		if got, e := GitAddress(raw, true); e != nil || got != want {
			t.Error(raw, got, e)
		}
	}
	for _, bad := range []string{"git@-oProxyCommand=x:a", "-u@h:a", "git@h:-x", "git@h:a b", "git@h:../../x", "ssh://git@h/a;id", "git@h:a'b", "ssh://-x/a", "https://h:8443/a/b", "https://u:p@h/a", "ext::sh -c id", "file:///etc", "git@h:"} {
		if got, e := GitAddress(bad, true); e == nil {
			t.Error("accepted", bad, got)
		}
	}
	if got, _ := GitAddress("https://github.com/a/b", false); got != "https://github.com/a/b" {
		t.Error(got)
	}
}

// project makes a repository and its clone in ~/kumo/app.
func gitProject(t *testing.T) (home, dir string, run func(string) string) {
	t.Helper()
	for _, tool := range []string{"git", "ssh-keygen", "tee"} {
		if _, e := exec.LookPath(tool); e != nil {
			t.Skip(tool)
		}
	}
	home, _ = filepath.EvalSymlinks(t.TempDir())
	run = func(script string) string {
		c := exec.Command("sh", "-c", script)
		c.Env = append(os.Environ(), "HOME="+home, "GIT_CONFIG_NOSYSTEM=1", "GIT_AUTHOR_NAME=a", "GIT_AUTHOR_EMAIL=a@a", "GIT_COMMITTER_NAME=a", "GIT_COMMITTER_EMAIL=a@a")
		out, _ := c.CombinedOutput()
		return string(out)
	}
	run(`cd; git init -q -b main origen; cd origen; echo 1 > f; echo x > otro; git add .; git commit -qm uno; git branch prueba
cd; mkdir kumo; git clone -q --depth 1 "file://$HOME/origen" kumo/app`)
	return home, filepath.Join(home, "kumo/app"), run
}

func TestGitMoves(t *testing.T) {
	_, dir, run := gitProject(t)
	// The tests' repository is a local folder; real ones never are.
	local := func(script string) string {
		return run(strings.ReplaceAll(script, "GIT_ALLOW_PROTOCOL=https:ssh", "GIT_ALLOW_PROTOCOL=file"))
	}
	status := func() model.GitStatus {
		t.Helper()
		g, e := parseGitStatus("app", local(statusScript("app", dir)))
		if e != nil {
			t.Fatal(e)
		}
		return g
	}
	g := status()
	first := g.Head.ID
	if g.Branch != "main" || g.Latest != first || len(g.Branches) != 2 || g.Head.Subject != "uno" || g.Problem != "" || g.URL != "" {
		t.Fatalf("%+v", g)
	}
	run(`cd ~/origen; echo 2 > f; git commit -qam dos; echo 3 > f; git commit -qam tres; git checkout -q prueba; echo p > f; git commit -qam rama; git checkout -q main`)
	if g = status(); g.Latest == first {
		t.Fatal("news not seen")
	}
	move := func(target model.ComposeTarget, want string) {
		t.Helper()
		target.Project = "app"
		if out := local(moveScript(target, dir)); !strings.Contains(out, "@exit "+want+"\n") {
			t.Fatal(out)
		}
	}
	// Files made or changed on the server survive.
	run(`echo mio > ` + dir + `/.env; echo y > ` + dir + `/otro`)
	move(model.ComposeTarget{}, "0")
	if g = status(); g.Head.ID != g.Latest || len(g.Log) != 3 || len(g.Edited) != 1 || g.Edited[0] != "otro" {
		t.Fatalf("%+v", g)
	}
	last := g.Head.ID
	move(model.ComposeTarget{Commit: first}, "0")
	if g = status(); g.Head.ID != first || run("cat "+dir+"/f "+dir+"/.env "+dir+"/otro") != "1\nmio\ny\n" {
		t.Fatalf("%+v", g)
	}
	move(model.ComposeTarget{Branch: "prueba"}, "0")
	if g = status(); g.Branch != "prueba" || g.Head.Subject != "rama" || g.Latest != g.Head.ID {
		t.Fatalf("%+v", g)
	}
	move(model.ComposeTarget{Branch: "no-existe"}, "128")
	// A change by hand in a file that the update also changes is not lost.
	run(`echo a-mano > ` + dir + `/f`)
	move(model.ComposeTarget{Branch: "main"}, "1")
	if run("cat "+dir+"/f") != "a-mano\n" || status().Branch != "prueba" {
		t.Fatal("local change lost")
	}
	run(`git -C ` + dir + ` checkout -q -- f`)
	move(model.ComposeTarget{Branch: "main"}, "0")
	if g = status(); g.Head.ID != last {
		t.Fatalf("%+v", g)
	}
}

func TestGitFolderScope(t *testing.T) {
	home, dir, run := gitProject(t)
	run("mkdir -p " + dir + "/docker ~/otros/web")
	run("cd; git init -q")
	for d, want := range map[string]bool{dir: true, dir + "/docker": true, home: true, home + "/otros/web": false, home + "/nada": false} {
		if got := run(gitFolder(d)+" && echo si") == "si\n"; got != want {
			t.Error(d, got)
		}
	}
}

func TestGitKeyScript(t *testing.T) {
	home, _, run := gitProject(t)
	one := run(keyScript("app"))
	if !strings.HasPrefix(one, "ssh-ed25519 ") || strings.Contains(one, "PRIVATE") || run(keyScript("app")) != one || run(keyScript("otra")) == one {
		t.Fatal(one)
	}
	if i, e := os.Stat(home + "/.kumo/keys/app"); e != nil || i.Mode().Perm() != 0o600 {
		t.Fatal(i, e)
	}
	if n := run("grep -c . ~/.kumo/keys/known_hosts"); n != "2\n" {
		t.Fatal(n)
	}
	if out := run(gitAccess("app") + `echo "$GIT_SSH_COMMAND"`); !strings.Contains(out, "-i '"+home+"/.kumo/keys/app' -o IdentitiesOnly=yes") {
		t.Fatal(out)
	}
}

func TestGitStatusProblem(t *testing.T) {
	id := strings.Repeat("a", 40)
	g, e := parseGitStatus("app", "@private\n@url https://user:token@h/a\n@branch main\n@edited\n@copies\n@end\n@log\n"+id+"\t2026-01-01T00:00:00Z\tuno\t@heads\n@heads\ngit@github.com: Permission denied (publickey).\n")
	if e != nil || g.URL != "" || g.Latest != "" || !g.Private || !strings.Contains(g.Problem, "Permission denied") {
		t.Fatalf("%+v %v", g, e)
	}
	if _, e = parseGitStatus("app", "@none\n"); !errors.Is(e, ErrGitRepo) {
		t.Fatal(e)
	}
}

// A version passes from a test copy before the branch has it.
func TestPromotion(t *testing.T) {
	_, dir, run := gitProject(t)
	local := func(script string) string {
		return run(strings.ReplaceAll(script, "GIT_ALLOW_PROTOCOL=https:ssh", "GIT_ALLOW_PROTOCOL=file"))
	}
	status := func(name string) model.GitStatus {
		t.Helper()
		g, e := parseGitStatus(name, local(statusScript(name, filepath.Join(filepath.Dir(dir), name))))
		if e != nil {
			t.Fatal(e)
		}
		return g
	}
	run(`cd ~/origen; git checkout -q prueba; echo nuevo > f; git commit -qam candidata; git checkout -q main
git clone -q --depth 1 --branch prueba "file://$HOME/origen" ~/kumo/copia; echo '# kumo:copy-of app' > ~/kumo/copia/compose.override.yaml`)
	g := status("app")
	if len(g.Copies) != 1 || g.Copies[0].Name != "copia" || g.Copies[0].Head.Subject != "candidata" || status("copia").CopyOf != "app" {
		t.Fatalf("%+v", g)
	}
	want := g.Copies[0].Head.ID
	move := func(target model.ComposeTarget, code string) {
		t.Helper()
		target.Project = "app"
		if out := local(moveScript(target, dir)); !strings.Contains(out, "@exit "+code+"\n") {
			t.Fatal(out)
		}
	}
	move(model.ComposeTarget{Commit: strings.Repeat("a", 40), From: "copia"}, "1") // the copy has another one
	run(`echo '# kumo:copy-of otro' > ~/kumo/copia/compose.override.yaml`)
	move(model.ComposeTarget{Commit: want, From: "copia"}, "1") // not a copy of this one
	if g = status("app"); g.Head.Subject != "uno" {
		t.Fatal("moved anyway")
	}
	run(`echo '# kumo:copy-of app' > ~/kumo/copia/compose.override.yaml`)
	move(model.ComposeTarget{Commit: want, From: "copia"}, "0")
	if g = status("app"); g.Head.ID != want || g.Latest != want || g.Branch != "main" {
		t.Fatalf("the old commit of the branch is not news: %+v", g)
	}
	run(`cd ~/origen; git merge -q --squash prueba; git commit -qm fusion`) // another history, same work
	if g = status("app"); g.Latest == want {
		t.Fatal("news not seen")
	}
	move(model.ComposeTarget{}, "0")
	if g = status("app"); g.Head.Subject != "fusion" || g.Head.ID != g.Latest {
		t.Fatalf("%+v", g)
	}
}
