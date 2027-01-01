package remote

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
)

func existing(names ...string) (out []model.ProjectContainer) {
	for _, n := range names {
		out = append(out, model.ProjectContainer{ID: "id-" + n, Service: n, State: model.ContainerState{Name: n, Image: "x", Status: "running"}})
	}
	return
}

// Real output of Docker Compose 5.8.1.
const dryRun = `time="2026-12-31T03:36:30-03:00" level=warning msg="Found orphan containers (gone) for this project. Use --remove-orphans"
time="2026-12-31T03:36:30-03:00" level=warning msg="The \"TOKEN\" variable is not set. Defaulting to a blank string."
Volume "app_datos" exists but doesn't match configuration in compose file. Recreate (data will be lost)? Container app-db Running 
 Container app-new-1 Creating 
 Container app-web-1 Recreate 
 Container app-new-1 Created 
 Container app-web-1 Recreated 
 Container app-web-1 Starting 
 Container app-web-1 Started 
 Container app-new-1 Starting 
@exit 0
@files
abc  -
`

func TestParsePlan(t *testing.T) {
	list := existing("app-db", "app-web-1", "gone")
	choices := map[string]bool{"app-web-1": true}
	p, e := parsePlan("app", dryRun, list, choices)
	if e != nil {
		t.Fatal(e)
	}
	got := []string{}
	for _, c := range p.Changes {
		got = append(got, c.Name+"="+c.Change)
	}
	if strings.Join(got, " ") != "app-web-1=recreate app-new-1=create app-db=same gone=orphan" || !p.Changes[0].Protected || !p.Pending() {
		t.Fatal(got)
	}
	if len(p.Warnings) != 2 || !strings.Contains(p.Warnings[0], `"TOKEN" variable`) || p.Warnings[1] != "kept:app_datos" {
		t.Fatalf("%q", p.Warnings)
	}
	same, _ := parsePlan("app", dryRun, list, choices)
	edited, _ := parsePlan("app", strings.Replace(dryRun, "abc", "abd", 1), list, choices)
	list[0].ID = "other"
	replaced, _ := parsePlan("app", dryRun, list, choices)
	if p.Revision != same.Revision || p.Revision == edited.Revision || p.Revision == replaced.Revision {
		t.Fatal("revision does not follow the files and containers")
	}
}

func TestParsePlanProblems(t *testing.T) {
	p, e := parsePlan("app", "yaml: line 18: did not find expected key\n@exit 1\n@files\nabc\n", existing("a"), nil)
	if e != nil || p.Problem != "yaml: line 18: did not find expected key" || len(p.Changes) != 0 {
		t.Fatalf("%+v %v", p, e)
	}
	for out, want := range map[string]error{
		"@tool\n": ErrComposeTool, "@missing\n": ErrComposeMissing, "": ErrComposeOutput,
		"something new\n@exit 0\n@files\nx": ErrComposeOutput, // never "nothing to do"
	} {
		if _, e := parsePlan("app", out, existing("a"), nil); !errors.Is(e, want) {
			t.Errorf("%q: %v", out, e)
		}
	}
	old, e := parsePlan("app", " DRY-RUN MODE -  Container a  Recreate\n@exit 0\n@files\nx", existing("a"), nil)
	if e != nil || old.Changes[0].Change != model.ComposeRecreate {
		t.Fatal(old, e)
	}
}

func TestComposeCommandTrustsNoLabel(t *testing.T) {
	good := model.ComposeSource{Dir: "/srv/it's $(id)", Files: []string{"/srv/a.yml"}}
	c, e := composeCommand("app", good)
	if e != nil || c != `docker compose -p 'app' --project-directory '/srv/it'\''s $(id)' -f '/srv/a.yml'` {
		t.Fatal(c, e)
	}
	for _, bad := range []struct {
		name string
		s    model.ComposeSource
	}{
		{"app; id", good}, {"-x", good}, {"app", model.ComposeSource{Dir: "/a"}},
		{"app", model.ComposeSource{Dir: "a", Files: []string{"/b"}}}, {"app", model.ComposeSource{Dir: "/a", Files: []string{"-"}}},
		{"app", model.ComposeSource{Dir: "/a", Files: []string{"/b\nid"}}},
	} {
		if _, e := composeCommand(bad.name, bad.s); e == nil {
			t.Errorf("%+v accepted", bad)
		}
	}
}

// fakeDocker writes a "docker" that prints, waits and leaves a mark at the end.
func fakeDocker(t *testing.T, body string) (dir string, env []string) {
	dir = t.TempDir()
	if e := os.WriteFile(filepath.Join(dir, "docker"), []byte("#!/bin/sh\n"+body), 0o755); e != nil {
		t.Fatal(e)
	}
	return dir, []string{"PATH=" + dir + ":" + os.Getenv("PATH"), "D=" + dir}
}

func TestRunScriptReportsTheCode(t *testing.T) {
	_, env := fakeDocker(t, "echo working; echo problem >&2; exit 7\n")
	c := exec.Command("sh", "-c", runScript("docker compose", model.JobApply, model.ComposeSource{Dir: "/x"}, "app"))
	c.Env = env
	var text bytes.Buffer
	r := &exitReader{out: &text}
	c.Stdout = r
	if e := c.Run(); e != nil {
		t.Fatal(e)
	}
	if n, ok := r.code(); !ok || n != 7 || text.String() != "working\nproblem\n" {
		t.Fatal(n, ok, text.String())
	}
	if _, ok := (&exitReader{out: &text}).code(); ok {
		t.Fatal("a missing end counted as success")
	}
}

// Losing the connection must not stop Compose between two containers.
func TestRunScriptSurvivesADroppedReader(t *testing.T) {
	dir, env := fakeDocker(t, "for i in 1 2 3 4 5 6; do echo $i; sleep 0.1; done; touch \"$D/done\"\n")
	c := exec.Command("sh", "-c", runScript("docker compose", model.JobApply, model.ComposeSource{Dir: "/x"}, "app"))
	c.Env = env
	out, _ := c.StdoutPipe()
	if e := c.Start(); e != nil {
		t.Fatal(e)
	}
	out.Read(make([]byte, 1))
	out.Close()
	c.Wait()
	for range 30 {
		if _, e := os.Stat(filepath.Join(dir, "done")); e == nil {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("stopped halfway")
}
