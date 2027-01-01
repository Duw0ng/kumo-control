package jobs

import (
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/remote"
	"github.com/Duw0ng/kumo-control/internal/security"
)

type composeHost struct {
	remote.Manager
	moves []model.ComposeTarget
	move  model.GitMove
	after []model.ContainerState // one for each look at the containers
	seen  int
	codes []int
	plans []model.ComposePlan // one for each look
	looks int
	code  int
	err   error
	state model.ContainerState
	ran   int
}

func (h *composeHost) ComposePlan(context.Context, model.Server, []byte, model.ComposeTarget, map[string]bool) (model.ComposePlan, error) {
	h.looks++
	return h.plans[min(h.looks, len(h.plans))-1], nil
}
func (h *composeHost) RunCompose(context.Context, model.Server, []byte, model.ComposeTarget, string, io.Writer) (int, error) {
	h.ran++
	if len(h.codes) >= h.ran {
		return h.codes[h.ran-1], h.err
	}
	return h.code, h.err
}
func (h *composeHost) GitMove(_ context.Context, _ model.Server, _ []byte, target model.ComposeTarget, _ io.Writer) (model.GitMove, error) {
	h.moves = append(h.moves, target)
	return h.move, nil
}
func (h *composeHost) UploadMove(_ context.Context, _ model.Server, _ []byte, target model.ComposeTarget, _ io.Writer) (model.GitMove, error) {
	h.moves = append(h.moves, target)
	return h.move, nil
}
func (h *composeHost) Project(context.Context, model.Server, []byte, string) ([]model.ProjectContainer, error) {
	if h.after != nil {
		h.seen++
		n := min(h.seen, len(h.after)) - 1
		return []model.ProjectContainer{{ID: fmt.Sprint(n), State: h.after[n]}}, nil
	}
	return []model.ProjectContainer{{State: h.state}}, nil
}

func composeStore(t *testing.T, terminal bool) (*runnerStore, *security.Vault) {
	vault, e := security.NewVault(base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if e != nil {
		t.Fatal(e)
	}
	key, _ := vault.Seal("srv", []byte("k"))
	return &runnerStore{server: model.Server{ID: "srv", Control: true, Terminal: terminal, EncryptedKey: key}}, vault
}

func plan(change string) model.ComposePlan {
	return model.ComposePlan{Revision: "r1", Changes: []model.ComposeChange{{Name: "web", Change: change}}}
}

func TestComposeOutcomes(t *testing.T) {
	up := model.ContainerState{Name: "web", Status: "running", Running: true}
	before, after := plan(model.ComposeRecreate), plan(model.ComposeSame)
	other := before
	other.Revision = "r2"
	for name, c := range map[string]struct {
		h              composeHost
		status, detail string
		ran            int
	}{
		"applied":         {composeHost{plans: []model.ComposePlan{before, after}, state: up}, model.JobSucceeded, "confirmed", 1},
		"changed":         {composeHost{plans: []model.ComposePlan{other}}, model.JobFailed, "plan_changed", 0},
		"compose error":   {composeHost{plans: []model.ComposePlan{before}, code: 1}, model.JobFailed, "compose_failed", 1},
		"connection lost": {composeHost{plans: []model.ComposePlan{before}, err: remote.ErrInterrupted}, model.JobUnknown, "action_uncertain", 1},
		"not sent":        {composeHost{plans: []model.ComposePlan{before}, err: remote.ErrUnreachable}, model.JobFailed, "dispatch_not_started", 1},
		"still pending":   {composeHost{plans: []model.ComposePlan{before}, state: up}, model.JobUnknown, "state_unconfirmed", 1},
		"crash loop":      {composeHost{plans: []model.ComposePlan{before, after}, state: model.ContainerState{Name: "web", Status: "restarting", Restarting: true}}, model.JobFailed, "compose_not_running", 1},
		"setup task ends": {composeHost{plans: []model.ComposePlan{before, plan(model.ComposeStart)}, state: model.ContainerState{Name: "web", Status: "exited"}}, model.JobSucceeded, "confirmed", 1},
	} {
		db, vault := composeStore(t, true)
		j := Runner{Store: db, Remote: &c.h, Vault: vault, wait: func(time.Duration) {}}.RunCompose(model.Job{ID: "j", ServerID: "srv", Project: "app", Action: model.JobApply, Status: model.JobQueued}, model.ComposeTarget{Project: "app"}, "r1", io.Discard)
		if j.Status != c.status || j.Detail != c.detail || c.h.ran != c.ran {
			t.Errorf("%s: %s %s ran %d", name, j.Status, j.Detail, c.h.ran)
		}
	}
	db, vault := composeStore(t, false)
	h := &composeHost{plans: []model.ComposePlan{before}}
	if j := (Runner{Store: db, Remote: h, Vault: vault}).RunCompose(model.Job{ID: "j", ServerID: "srv", Action: model.JobApply}, model.ComposeTarget{Project: "app"}, "r1", io.Discard); h.ran != 0 || j.Detail != "permission_or_server_unavailable" {
		t.Fatal("ran without the terminal permission", j)
	}
}

func TestDeploy(t *testing.T) {
	from, to := strings.Repeat("a", 40), strings.Repeat("b", 40)
	moved := model.GitMove{From: model.GitCommit{ID: from}, To: model.GitCommit{ID: to, Subject: "new"}}
	same, invalid, risky := plan(model.ComposeSame), plan(model.ComposeSame), plan(model.ComposeSame)
	same.Reviewed, risky.Reviewed = true, true
	invalid.Problem = "bad file"
	risky.Risks = []model.ComposeRisk{{Service: "web", Code: "privileged"}}
	good := model.ContainerState{Name: "web", Status: "running", Running: true}
	loop := model.ContainerState{Name: "web", Status: "restarting", Restarting: true}
	starting, sick := good, good
	starting.Health, sick.Health = "starting", "unhealthy"
	refused := moved
	refused.Code = 1
	plans := func(p ...model.ComposePlan) []model.ComposePlan { return p }
	for name, c := range map[string]struct {
		h                      composeHost
		auto                   bool
		status, detail, result string
		ran, moves             int
	}{
		"works":            {composeHost{plans: plans(same), move: moved, state: good}, false, model.JobSucceeded, "confirmed", model.DeployOK, 1, 1},
		"becomes healthy":  {composeHost{plans: plans(same), move: moved, after: []model.ContainerState{good, starting, starting, good}}, false, model.JobSucceeded, "confirmed", model.DeployOK, 1, 1},
		"git refuses":      {composeHost{plans: plans(same), move: refused}, false, model.JobFailed, "git_failed", "", 0, 1},
		"invalid files":    {composeHost{plans: plans(same, invalid), move: moved}, false, model.JobFailed, "new_files_invalid", model.DeployRolledBack, 0, 2},
		"new risk, auto":   {composeHost{plans: plans(same, risky), move: moved}, true, model.JobFailed, "new_risks", model.DeployRolledBack, 0, 2},
		"new risk, manual": {composeHost{plans: plans(same, risky), move: moved}, false, model.JobFailed, "review_needed", model.DeployReview, 0, 1},
		"build fails":      {composeHost{plans: plans(same), move: moved, codes: []int{1, 0}, state: good}, false, model.JobFailed, "rolled_back_compose_failed", model.DeployRolledBack, 2, 2},
		"build and back":   {composeHost{plans: plans(same), move: moved, codes: []int{1, 1}, state: good}, false, model.JobFailed, "rollback_failed", model.DeployStuck, 2, 2},
		"crash loop":       {composeHost{plans: plans(same), move: moved, after: []model.ContainerState{good, loop, good}}, true, model.JobFailed, "rolled_back_compose_not_running", model.DeployRolledBack, 2, 2},
		"unhealthy":        {composeHost{plans: plans(same), move: moved, after: []model.ContainerState{good, starting, sick, good}}, true, model.JobFailed, "rolled_back_compose_unhealthy", model.DeployRolledBack, 2, 2},
		"broken before":    {composeHost{plans: plans(same), move: moved, after: []model.ContainerState{loop}}, true, model.JobFailed, "compose_not_running", model.DeployFailed, 1, 1},
		"same commit":      {composeHost{plans: plans(same), move: model.GitMove{From: moved.From, To: moved.From}, codes: []int{1}}, false, model.JobFailed, "compose_failed", model.DeployFailed, 1, 1},
	} {
		db, vault := composeStore(t, true)
		j := Runner{Store: db, Remote: &c.h, Vault: vault, wait: func(time.Duration) {}}.RunCompose(model.Job{ID: "j", ServerID: "srv", Project: "app", Action: model.JobUpdate, Status: model.JobQueued}, model.ComposeTarget{Project: "app", Auto: c.auto}, "r1", io.Discard)
		result := ""
		if len(db.deployed) == 1 {
			result = db.deployed[0].Result
		}
		if j.Status != c.status || j.Detail != c.detail || result != c.result || c.h.ran != c.ran || len(c.h.moves) != c.moves {
			t.Errorf("%s: %s %s %q ran %d moves %v", name, j.Status, j.Detail, result, c.h.ran, c.h.moves)
		}
		if c.moves == 2 && c.h.moves[1].Commit != from {
			t.Errorf("%s: went back to %q", name, c.h.moves[1].Commit)
		}
	}
}

func TestUploadedVersionThatFailsGoesBack(t *testing.T) {
	id := strings.Repeat("a", 40)
	store, vault := composeStore(t, true)
	// The same files: the identity does not change, but it has to go back anyway.
	h := &composeHost{plans: []model.ComposePlan{plan(model.ComposeSame)}, move: model.GitMove{From: model.GitCommit{ID: id}, To: model.GitCommit{ID: id}}, codes: []int{1, 0}, state: model.ContainerState{Name: "web", Status: "running", Running: true}}
	r := Runner{Store: store, Remote: h, Vault: vault, wait: func(time.Duration) {}}
	j := r.RunCompose(model.Job{ID: "j", ServerID: "srv", Project: "app", Action: model.JobUpdate, Status: model.JobQueued}, model.ComposeTarget{Project: "app", Upload: "abcdef"}, "r1", io.Discard)
	if j.Detail != "rolled_back_compose_failed" || len(h.moves) != 2 || h.moves[1].Back != "abcdef" || h.ran != 2 {
		t.Fatalf("%+v %+v", j, h.moves)
	}
}
