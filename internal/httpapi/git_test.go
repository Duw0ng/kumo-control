package httpapi

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/remote"
)

type fakeGit struct {
	watches []model.GitWatch
	alerts  []model.Alert
	status  model.GitStatus
	err     error
	code    int
}

func (f *fakeRemote) GitKey(context.Context, model.Server, []byte, string) (string, error) {
	return "ssh-ed25519 AAAA kumo-app", nil
}
func (f *fakeRemote) GitStatus(context.Context, model.Server, []byte, string) (model.GitStatus, error) {
	return f.git.status, f.git.err
}
func (f *fakeRemote) GitMove(context.Context, model.Server, []byte, model.ComposeTarget, io.Writer) (model.GitMove, error) {
	return model.GitMove{Code: f.git.code}, nil
}
func (f *fakeStore) AddDeployment(context.Context, model.Deployment) error { return nil }
func (f *fakeStore) Deployments(context.Context, string, string) ([]model.Deployment, error) {
	return []model.Deployment{}, nil
}
func (f *fakeStore) GitWatches(context.Context) ([]model.GitWatch, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]model.GitWatch{}, f.git.watches...), nil
}
func (f *fakeStore) AddGitWatch(_ context.Context, server, project string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.git.watches = []model.GitWatch{{ServerID: server, Project: project}}
	return nil
}
func (f *fakeStore) SaveGitWatch(_ context.Context, w model.GitWatch) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.git.watches) > 0 {
		f.git.watches[0] = w
	}
	return nil
}
func (f *fakeStore) DeleteGitWatch(context.Context, string, string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.git.watches = nil
	return nil
}
func (f *fakeStore) OpenAlert(_ context.Context, a model.Alert) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.git.alerts) > 0 {
		return false, nil
	}
	f.git.alerts = []model.Alert{a}
	return true, nil
}
func (f *fakeStore) OpenAlerts(context.Context) ([]model.Alert, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]model.Alert{}, f.git.alerts...), nil
}
func (f *fakeStore) CloseAlert(context.Context, int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.git.alerts = nil
	return nil
}

func TestAutomaticUpdates(t *testing.T) {
	const url = "/servers/srv/projects/app/git"
	a, b := strings.Repeat("a", 40), strings.Repeat("b", 40)
	f := newTermFixture(t, true)
	f.remote.git.status = model.GitStatus{Head: model.GitCommit{ID: a}, Latest: a}
	f.call("PUT", url+"/auto", `{"enabled":true,"confirmName":"app"}`, 403) // needs control too
	s := f.db.servers["srv"]
	s.Control = true
	f.db.servers["srv"] = s
	f.call("PUT", url+"/auto", `{"enabled":true,"confirmName":"ap"}`, 400)
	f.call("PUT", url+"/auto", `{"enabled":true,"confirmName":"app"}`, 200)
	if raw := string(f.call("GET", url, "", 200)); !strings.Contains(raw, `"auto":{`) || !strings.Contains(raw, `"latest":"`+a) {
		t.Fatal(raw)
	}
	f.remote.compose = model.ComposePlan{Project: "app", Revision: "r1", Git: true}
	watch := func() model.GitWatch {
		t.Helper()
		if len(f.db.git.watches) != 1 {
			t.Fatal("no watch")
		}
		return f.db.git.watches[0]
	}
	check := func() model.GitWatch {
		t.Helper()
		f.api.checkGit(context.Background(), watch())
		for range 500 {
			if _, busy := f.api.updating.Load("srv/app"); !busy {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		f.db.mu.Lock()
		defer f.db.mu.Unlock()
		return watch()
	}
	jobs := func() (n int) {
		f.db.mu.Lock()
		defer f.db.mu.Unlock()
		for _, j := range f.db.jobs {
			if !j.Auto || j.Action != model.JobUpdate {
				t.Fatalf("%+v", j)
			}
			n++
		}
		return
	}
	if w := check(); jobs() != 0 || w.CheckedAt == nil || w.NextAt.Before(time.Now()) {
		t.Fatal("updated without news", w)
	}
	f.remote.git.status.Latest = b
	if w := check(); jobs() != 0 || w.Error != "paused" {
		t.Fatal("started a stopped project", w)
	}
	f.remote.project = []model.ProjectContainer{{ID: "x", State: model.ContainerState{Name: "app", Running: true, Status: "running"}}}
	f.remote.git.code = 1
	if w := check(); jobs() != 1 || w.Failed != b || w.Error != "git_failed" || len(f.db.git.alerts) != 1 {
		t.Fatalf("%+v %v", w, f.db.git.alerts)
	}
	if w := check(); jobs() != 1 || w.Error != "git_failed" {
		t.Fatal("tried a failed version again", w)
	}
	f.remote.git.status.Head.ID = b // updated by hand
	if w := check(); w.Failed != "" || w.Error != "" || len(f.db.git.alerts) != 0 {
		t.Fatal(w, f.db.git.alerts)
	}
	f.remote.git.err = errors.New("offline")
	for i := range gitPatience {
		if w := check(); w.Failures != i+1 || (len(f.db.git.alerts) == 1) != (i+1 == gitPatience) {
			t.Fatal(i, w, f.db.git.alerts)
		}
	}
	f.remote.git.err = nil
	if check(); len(f.db.git.alerts) != 0 {
		t.Fatal("alert left open")
	}
	// Going back to an earlier version by hand turns this off.
	post := func(body string, want int) {
		t.Helper()
		f.call("POST", "/servers/srv/projects/app/compose", `{"confirm":true,"revision":"r1",`+body+`}`, want)
	}
	post(`"action":"release"`, 400)
	post(`"action":"release","commit":"HEAD; id"`, 400)
	post(`"action":"apply","commit":"`+a+`"`, 400)
	post(`"action":"rebuild","branch":"x"`, 400)
	if len(f.db.git.watches) != 1 {
		t.Fatal("turned off too early")
	}
	post(`"action":"release","commit":"`+a+`"`, 202)
	f.db.mu.Lock()
	defer f.db.mu.Unlock()
	if len(f.db.git.watches) != 0 {
		t.Fatal("still on")
	}
}

func (f *fakeRemote) ChangeResource(_ context.Context, _ model.Server, _ []byte, c model.ResourceChange, confirm string) (string, error) {
	if confirm != c.ID {
		return c.ID, remote.ErrNameMismatch
	}
	return c.ID, nil
}

func TestChangeResourceRules(t *testing.T) {
	const url = "/servers/srv/resources"
	f := newTermFixture(t, true)
	remove := `{"kind":"volume","action":"remove","id":"datos","confirm":true,"confirmName":"datos"}`
	f.call("POST", url, remove, 403)
	s := f.db.servers["srv"]
	s.Control = true
	f.db.servers["srv"] = s
	f.call("POST", url, strings.Replace(remove, `"confirm":true,`, "", 1), 400)
	f.call("POST", url, strings.Replace(remove, `"id":"datos"`, `"id":"../x"`, 1), 400)
	f.call("POST", url, strings.Replace(remove, `"confirmName":"datos"`, `"confirmName":"x"`, 1), 400)
	f.call("POST", url, remove, 200)
	results := ""
	for _, a := range f.db.audits {
		if a.Action == "volume.remove" {
			results += a.Result + " "
		}
	}
	if results != "denied requested failed requested ok " {
		t.Fatal(results)
	}
}
