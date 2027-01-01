package httpapi

import (
	"context"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/Duw0ng/kumo-control/internal/jobs"
	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/remote"
	"github.com/Duw0ng/kumo-control/internal/store"
)

const (
	gitEvery    = 5 * time.Minute
	gitPatience = 6 // checks without an answer before an alert
)

func (a *API) gitStatus(w http.ResponseWriter, r *http.Request) {
	project := r.PathValue("project")
	a.withProjects(w, r, 32*time.Second, func(ctx context.Context, s model.Server, key []byte) (any, error) {
		g, e := a.remote.GitStatus(ctx, s, key, project)
		if e != nil {
			return nil, e
		}
		list, e := a.db.Deployments(ctx, s.ID, project)
		if e != nil {
			return nil, e
		}
		watch, e := a.watchOf(ctx, s.ID, project)
		return struct {
			model.GitStatus
			Deployments []model.Deployment `json:"deployments"`
			Auto        *model.GitWatch    `json:"auto"`
		}{g, list, watch}, e
	})
}

func (a *API) watchOf(ctx context.Context, server, project string) (*model.GitWatch, error) {
	list, e := a.db.GitWatches(ctx)
	for _, w := range list {
		if w.ServerID == server && w.Project == project {
			return &w, e
		}
	}
	return nil, e
}

func (a *API) gitKey(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Name string `json:"name"`
	}
	if !decode(w, r, &b) {
		return
	}
	if !remote.ValidImportName(b.Name) {
		importError(w, remote.ErrImportName)
		return
	}
	a.withProjects(w, r, 20*time.Second, func(ctx context.Context, s model.Server, key []byte) (any, error) {
		if a.audit(ctx, "project.key", s.ID, b.Name, "requested") != nil {
			return nil, errAudit
		}
		public, e := a.remote.GitKey(ctx, s, key, b.Name)
		return map[string]string{"key": public}, e
	})
}

// gitAuto turns automatic updates on or off. Turning them on lets whoever can
// write to that branch run code on the server, so the name must be typed.
func (a *API) gitAuto(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Enabled     bool   `json:"enabled"`
		ConfirmName string `json:"confirmName"`
	}
	if !decode(w, r, &b) {
		return
	}
	project := r.PathValue("project")
	if b.Enabled && b.ConfirmName != project {
		failCode(w, 400, "name_confirmation_required", "Type the exact project name")
		return
	}
	a.withProjects(w, r, 32*time.Second, func(ctx context.Context, s model.Server, key []byte) (any, error) {
		action := "project.auto_off"
		if b.Enabled {
			action = "project.auto_on"
			if !s.Control {
				return nil, errControl
			}
			if _, e := a.remote.GitStatus(ctx, s, key, project); e != nil {
				return nil, e
			}
		}
		if a.audit(ctx, action, s.ID, project, "ok") != nil {
			return nil, errAudit
		}
		if !b.Enabled {
			return nil, a.db.DeleteGitWatch(ctx, s.ID, project)
		}
		return nil, a.db.AddGitWatch(ctx, s.ID, project)
	})
}

// WatchGit applies new commits of the projects that asked for it, until ctx ends.
func (a *API) WatchGit(ctx context.Context) {
	tick := time.NewTicker(20 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		case <-a.wake:
		}
		work, cancel := context.WithTimeout(ctx, 10*time.Second)
		var list []model.GitWatch
		e := a.awake(work)
		if e == nil {
			list, e = a.db.GitWatches(work)
		}
		cancel()
		if e != nil {
			continue
		}
		for _, w := range list {
			if _, busy := a.updating.Load(w.ServerID + "/" + w.Project); busy || ctx.Err() != nil || w.NextAt.After(time.Now()) {
				continue
			}
			// Read again: an update may have ended after the list was read.
			work, cancel := context.WithTimeout(ctx, 10*time.Second)
			now, e := a.watchOf(work, w.ServerID, w.Project)
			cancel()
			if e == nil && now != nil && !now.NextAt.After(time.Now()) && a.barrier.enter() {
				a.checkGit(ctx, *now)
				a.barrier.leave()
			}
		}
	}
}

var (
	errSkip  = errors.New("not running")
	errTried = errors.New("this version already failed")
)

func (a *API) checkGit(ctx context.Context, w model.GitWatch) {
	started, e := a.tryUpdate(ctx, w)
	if started {
		return // the job stores the outcome
	}
	now := time.Now()
	w.NextAt = now.Add(gitEvery)
	switch {
	case ctx.Err() != nil:
		return
	case errors.Is(e, store.ErrJobConflict) || errors.Is(e, errBusy):
		w.NextAt = now.Add(time.Minute) // the server is doing something else
	case errors.Is(e, errSkip):
		w.CheckedAt, w.Error, w.Failures = &now, "paused", 0
	case errors.Is(e, errTried):
		w.CheckedAt, w.Failures = &now, 0 // keeps the reason
	case e != nil:
		w.Failures++
		w.Error, _ = remote.ErrorInfo(e)
		if errors.Is(e, errRepository) {
			w.Error = "git_unreachable"
		}
		if w.Failures == gitPatience {
			a.deployAlert(w, w.Error)
		}
	default:
		if w.Failures >= gitPatience || w.Failed != "" {
			a.deployAlert(w, "") // someone fixed it by hand
		}
		w.CheckedAt, w.Error, w.Failures, w.Failed = &now, "", 0, ""
	}
	a.saveWatch(w)
}

func (a *API) saveWatch(w model.GitWatch) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if a.db.SaveGitWatch(ctx, w) != nil {
		log.Print("the state of an automatic update could not be stored")
	}
}

var errRepository = errors.New("the repository did not answer")

// tryUpdate starts a job when the branch has a commit that was not tried yet.
func (a *API) tryUpdate(ctx context.Context, w model.GitWatch) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	s, e := a.db.Get(ctx, w.ServerID)
	if e != nil {
		return false, e
	}
	if !s.Terminal || !s.Control {
		return false, errSkip
	}
	key, e := a.vault.Open(s.ID, s.EncryptedKey)
	if e != nil {
		return false, e
	}
	defer clear(key)
	g, e := a.remote.GitStatus(ctx, s, key, w.Project)
	if e != nil {
		return false, e
	}
	if g.Latest == "" {
		return false, errRepository
	}
	if g.Latest == g.Head.ID {
		return false, nil
	}
	if g.Latest == w.Failed {
		return false, errTried
	}
	containers, e := a.remote.Project(ctx, s, key, w.Project)
	if e != nil {
		return false, e
	}
	running := false
	for _, c := range containers {
		running = running || c.State.Running
	}
	if !running {
		return false, errSkip // stopped on purpose: an update would start it
	}
	choices, e := a.db.Protections(ctx, s.ID)
	if e != nil {
		return false, e
	}
	target := model.ComposeTarget{Project: w.Project, Auto: true}
	plan, e := a.remote.ComposePlan(ctx, s, key, target, choices)
	if e != nil {
		return false, e
	}
	id := w.ServerID + "/" + w.Project
	a.updating.Store(id, true)
	_, e = a.startJob(model.Job{ServerID: s.ID, Project: w.Project, Action: model.JobUpdate, DefaultTimeoutAcknowledged: true, Auto: true}, func(run jobs.Runner, j model.Job, out outputWriter) {
		defer a.updating.Delete(id)
		j = run.RunCompose(j, target, plan.Revision, out)
		now := time.Now()
		w.NextAt, w.CheckedAt, w.Error, w.Failures, w.Failed = now.Add(gitEvery), &now, "", 0, ""
		if j.Status != model.JobSucceeded {
			w.Error = j.Detail
			if j.Detail != "plan_changed" && j.Detail != "preflight_failed" && j.Detail != "dispatch_not_started" {
				w.Failed = g.Latest // those three changed nothing: try again
				a.deployAlert(w, j.Detail)
			}
		} else {
			a.deployAlert(w, "")
		}
		a.saveWatch(w)
	})
	if e != nil {
		a.updating.Delete(id)
	}
	return e == nil, e
}

// deployAlert opens one alert for a project that does not update, and closes it
// when it does.
func (a *API) deployAlert(w model.GitWatch, failure string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	name := w.ServerID
	if s, e := a.db.Get(ctx, w.ServerID); e == nil {
		name = s.Name
	}
	alert := model.Alert{ServerID: w.ServerID, Kind: model.AlertDeploy, Target: w.Project, Value: failure}
	if failure != "" {
		if added, e := a.db.OpenAlert(ctx, alert); e == nil && added {
			a.notifier.Send(name, alert, true)
		}
		return
	}
	open, e := a.db.OpenAlerts(ctx)
	if e != nil {
		return
	}
	for _, o := range open {
		if o.ServerID == w.ServerID && o.Kind == alert.Kind && o.Target == w.Project && a.db.CloseAlert(ctx, o.ID) == nil {
			a.notifier.Send(name, alert, false)
		}
	}
}
