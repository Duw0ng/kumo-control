package jobs

import (
	"context"
	"errors"
	"io"
	"log"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/remote"
)

const settle = 4 * time.Second // time for a broken container to fail

// RunCompose applies the files of a project, or downloads its images. revision
// is the plan the administrator accepted: anything different is not applied.
func (r Runner) RunCompose(j model.Job, target model.ComposeTarget, revision string, out io.Writer) model.Job {
	finish := r.finisher(&j)
	ctx, cancel := dbContext()
	defer cancel()
	if e := r.Store.TransitionJob(ctx, j.ID, model.JobQueued, model.JobRunning); e != nil {
		return finish(model.JobFailed, "dispatch_not_started", nil)
	}
	s, e := r.Store.Get(ctx, j.ServerID)
	if e != nil || !s.Control || !s.Terminal {
		return finish(model.JobFailed, "permission_or_server_unavailable", nil)
	}
	choices, e := r.Store.Protections(ctx, j.ServerID)
	if e != nil {
		return finish(model.JobFailed, "dispatch_not_started", nil)
	}
	key, e := r.Vault.Open(s.ID, s.EncryptedKey)
	if e != nil {
		return finish(model.JobFailed, "credential_unavailable", nil)
	}
	defer clear(key)
	look := func() (model.ComposePlan, error) {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		return r.Remote.ComposePlan(ctx, s, key, target, choices)
	}
	plan, e := look()
	if e != nil {
		return finish(model.JobFailed, "preflight_failed", e)
	}
	if model.ComposeSets(j.Action) && plan.Problem != "" || j.Action != model.JobPull && plan.Revision != revision {
		return finish(model.JobFailed, "plan_changed", nil)
	}
	change := composeChange{r: r, j: &j, s: s, key: key, target: target, look: look, out: out, before: map[string]bool{}}
	if model.ComposeSets(j.Action) {
		containers, e := change.containers()
		if e != nil {
			return finish(model.JobFailed, "preflight_failed", e)
		}
		for _, c := range containers {
			change.before[c.ID] = true
		}
	}
	if j.Action == model.JobUpdate || j.Action == model.JobRelease {
		return finish(change.deploy(plan))
	}
	return finish(change.run(j.Action))
}

// composeChange is one action on a project while it runs.
type composeChange struct {
	r      Runner
	j      *model.Job
	s      model.Server
	key    []byte
	target model.ComposeTarget
	look   func() (model.ComposePlan, error)
	out    io.Writer
	before map[string]bool // containers that existed
	fault  bool            // a container made by this action does not work
}

func (c *composeChange) containers() ([]model.ProjectContainer, error) {
	ctx, stop := inspectContext()
	defer stop()
	return c.r.Remote.Project(ctx, c.s, c.key, c.j.Project)
}

// run executes Compose and checks what is left running.
func (c *composeChange) run(action string) (status, detail string, failure error) {
	work, stop := context.WithTimeout(context.Background(), OperationLimit)
	code, e := c.r.Remote.RunCompose(work, c.s, c.key, c.target, action, c.out)
	stop()
	if e != nil {
		if errors.Is(e, remote.ErrInterrupted) {
			return model.JobUnknown, "action_uncertain", nil
		}
		return model.JobFailed, "dispatch_not_started", e
	}
	if code != 0 {
		return model.JobFailed, "compose_failed", nil
	}
	if action == model.JobPull {
		return model.JobSucceeded, "confirmed", nil
	}
	if action == model.JobDown {
		left, e := c.containers()
		switch {
		case e != nil:
			return model.JobUnknown, "verification_failed", e
		case len(left) > 0:
			return model.JobUnknown, "state_unconfirmed", nil
		}
		return model.JobSucceeded, "confirmed", nil
	}
	if c.j.Status != model.JobVerifying {
		check, stop := dbContext()
		if c.r.Store.TransitionJob(check, c.j.ID, model.JobRunning, model.JobVerifying) != nil {
			log.Printf("job %s verifying transition not persisted", c.j.ID)
		}
		stop()
		c.j.Status = model.JobVerifying
	}
	return c.verify()
}

func (c *composeChange) verify() (status, detail string, failure error) {
	c.r.pause(settle)
	after, e := c.look()
	if e != nil {
		return model.JobUnknown, "verification_failed", e
	}
	orphan := map[string]bool{}
	for _, x := range after.Changes {
		orphan[x.Name] = x.Change == model.ComposeOrphan
	}
	// Compose succeeds as soon as containers start; one that ends at once with
	// an error, keeps restarting or fails its health check is not a success.
	for waited := time.Duration(0); ; waited += settle {
		containers, e := c.containers()
		if e != nil {
			return model.JobUnknown, "verification_failed", e
		}
		starting := false
		for _, x := range containers {
			known, listed := orphan[x.State.Name]
			if known || !listed {
				continue
			}
			fresh := !c.before[x.ID]
			starting = starting || fresh && x.State.Running && x.State.Health == "starting"
			down := x.State.Restarting || x.State.Status == "exited" && x.State.ExitCode != 0 || x.State.Status == "created"
			if down || fresh && x.State.Health == "unhealthy" {
				c.j.ContainerName, c.j.ObservedState, c.fault = x.State.Name, x.State.Status, fresh
				if down {
					return model.JobFailed, "compose_not_running", nil
				}
				return model.JobFailed, "compose_unhealthy", nil
			}
		}
		if !starting || waited >= healthLimit {
			break
		}
		c.r.pause(settle)
	}
	for _, x := range after.Changes {
		if x.Change == model.ComposeCreate || x.Change == model.ComposeRecreate {
			return model.JobUnknown, "state_unconfirmed", nil
		}
	}
	return model.JobSucceeded, "confirmed", nil
}

// deploy moves the project folder to another commit and applies it. When the
// new version does not work, the previous one comes back.
func (c *composeChange) deploy(plan model.ComposePlan) (status, detail string, failure error) {
	move, e := c.move(c.target)
	d := model.Deployment{ID: c.j.ID, ServerID: c.j.ServerID, Project: c.j.Project, From: move.From.ID, To: move.To.ID, Subject: move.To.Subject, Auto: c.target.Auto}
	switch {
	case errors.Is(e, remote.ErrInterrupted):
		return model.JobUnknown, "action_uncertain", nil
	case e != nil:
		return model.JobFailed, "dispatch_not_started", e
	case move.Code != 0:
		if c.target.Upload != "" || c.target.Back != "" {
			return model.JobFailed, "upload_failed", nil
		}
		return model.JobFailed, "git_failed", nil // nothing changed
	}
	back := model.ComposeTarget{Project: c.target.Project, File: c.target.File, Commit: move.From.ID}
	moved := move.From.ID != move.To.ID
	if c.target.Upload != "" {
		back, moved = model.ComposeTarget{Project: c.target.Project, File: c.target.File, Back: c.target.Upload}, true
	} else if c.target.Back != "" {
		moved = false // the files of the newer one are gone
	}
	record := func(result string) {
		d.Result, d.Detail = result, detail
		ctx, cancel := dbContext()
		defer cancel()
		if c.r.Store.AddDeployment(ctx, d) != nil {
			log.Printf("job %s deployment not recorded", c.j.ID)
		}
	}
	next, e := c.look()
	if e != nil {
		record(model.DeployUnknown)
		return model.JobUnknown, "verification_failed", e
	}
	if next.Problem != "" || c.target.Auto && moreRisks(plan, next) {
		detail = "new_files_invalid"
		if next.Problem == "" {
			detail = "new_risks"
		}
		// The containers were not touched yet, so only the files go back.
		if moved {
			if undone, e := c.move(back); e != nil || undone.Code != 0 {
				record(model.DeployStuck)
				return model.JobFailed, "rollback_failed", nil
			}
		}
		record(model.DeployRolledBack)
		return model.JobFailed, detail, nil
	}
	if moreRisks(plan, next) {
		detail = "review_needed"
		record(model.DeployReview)
		return model.JobFailed, detail, nil
	}
	status, detail, failure = c.run(c.j.Action)
	switch {
	case status == model.JobSucceeded:
		record(model.DeployOK)
		return
	case status == model.JobUnknown:
		record(model.DeployUnknown)
		return
	case !moved || detail == "dispatch_not_started" || detail == "compose_not_running" && !c.fault:
		record(model.DeployFailed)
		return
	}
	reason, name, state := detail, c.j.ContainerName, c.j.ObservedState
	io.WriteString(c.out, "\n--- Kumo: "+move.To.ID[:7]+" -> "+move.From.ID[:7]+" ---\n")
	undone, e := c.move(back)
	if e == nil && undone.Code == 0 {
		status, _, _ = c.run(model.JobRelease)
	}
	c.j.ContainerName, c.j.ObservedState = name, state
	if e != nil || undone.Code != 0 || status != model.JobSucceeded {
		record(model.DeployStuck)
		return model.JobFailed, "rollback_failed", nil
	}
	record(model.DeployRolledBack)
	return model.JobFailed, "rolled_back_" + reason, nil
}

func (c *composeChange) move(target model.ComposeTarget) (model.GitMove, error) {
	work, stop := context.WithTimeout(context.Background(), OperationLimit)
	defer stop()
	if target.Upload != "" || target.Back != "" {
		return c.r.Remote.UploadMove(work, c.s, c.key, target, c.out)
	}
	return c.r.Remote.GitMove(work, c.s, c.key, target, c.out)
}

// moreRisks tells whether the new files ask for something the ones running did
// not have. Files that cannot be read count as asking for it.
func moreRisks(old, next model.ComposePlan) bool {
	if !next.Reviewed {
		return old.Reviewed
	}
	known := map[model.ComposeRisk]bool{}
	for _, x := range old.Risks {
		known[x] = true
	}
	for _, x := range next.Risks {
		if !known[x] && x.Code != "no_restart" {
			return true
		}
	}
	return false
}

// RunClone downloads a repository into a new project folder. It starts nothing.
func (r Runner) RunClone(j model.Job, address, branch string, out io.Writer) model.Job {
	finish := r.finisher(&j)
	ctx, cancel := dbContext()
	defer cancel()
	if e := r.Store.TransitionJob(ctx, j.ID, model.JobQueued, model.JobRunning); e != nil {
		return finish(model.JobFailed, "dispatch_not_started", nil)
	}
	s, e := r.Store.Get(ctx, j.ServerID)
	if e != nil || !s.Terminal {
		return finish(model.JobFailed, "permission_or_server_unavailable", nil)
	}
	key, e := r.Vault.Open(s.ID, s.EncryptedKey)
	if e != nil {
		return finish(model.JobFailed, "credential_unavailable", nil)
	}
	defer clear(key)
	work, stop := context.WithTimeout(context.Background(), OperationLimit)
	defer stop()
	code, e := r.Remote.RunClone(work, s, key, j.Project, address, branch, out)
	switch {
	case errors.Is(e, remote.ErrInterrupted):
		return finish(model.JobUnknown, "action_uncertain", nil)
	case e != nil:
		return finish(model.JobFailed, "dispatch_not_started", e)
	case code == 17:
		return finish(model.JobFailed, "import_exists", nil)
	case code != 0:
		return finish(model.JobFailed, "clone_failed", nil)
	}
	return finish(model.JobSucceeded, "cloned", nil)
}

// finisher stores the outcome, trying a few times.
func (r Runner) finisher(j *model.Job) func(status, detail string, e error) model.Job {
	return func(status, detail string, e error) model.Job {
		j.Status, j.Detail = status, detail
		if e != nil {
			j.ErrorCode, j.ErrorMessage = remote.ErrorInfo(e)
		}
		for i := range 3 {
			ctx, cancel := dbContext()
			e := r.Store.FinishJob(ctx, *j)
			cancel()
			if e == nil {
				return *j
			}
			r.pause(time.Duration(i+1) * 500 * time.Millisecond)
		}
		log.Printf("job %s outcome could not be persisted; reconcile before retry", j.ID)
		return *j
	}
}
