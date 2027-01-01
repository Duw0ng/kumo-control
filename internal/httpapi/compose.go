package httpapi

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/Duw0ng/kumo-control/internal/jobs"
	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/remote"
	"github.com/Duw0ng/kumo-control/internal/security"
)

const (
	outputLimit = 64 * 1024
	outputsKept = 20
)

// outputs keeps what recent Compose jobs printed, only in memory: programs can
// print secrets, and Kumo does not store remote output.
type outputs struct {
	mu    sync.Mutex
	order []string
	text  map[string][]byte
}

type outputWriter struct {
	o  *outputs
	id string
}

func (o *outputs) open(id string) outputWriter {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.text == nil {
		o.text = map[string][]byte{}
	}
	o.text[id] = []byte{}
	if o.order = append(o.order, id); len(o.order) > outputsKept {
		delete(o.text, o.order[0])
		o.order = o.order[1:]
	}
	return outputWriter{o, id}
}
func (w outputWriter) Write(p []byte) (int, error) {
	w.o.mu.Lock()
	defer w.o.mu.Unlock()
	if old, ok := w.o.text[w.id]; ok {
		b := append(old, p...)
		w.o.text[w.id] = append([]byte{}, b[max(0, len(b)-outputLimit):]...)
	}
	return len(p), nil
}
func (o *outputs) get(id string) (string, bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	b, ok := o.text[id]
	return string(b), ok
}

// composeFor simulates the project. Compose files can start any container, so
// they need the same permission as the terminal, besides container control.
func (a *API) composeFor(w http.ResponseWriter, r *http.Request, file string) (model.Server, model.ComposePlan, bool) {
	var none model.ComposePlan
	if !a.acquire(w) {
		return model.Server{}, none, false
	}
	defer a.release()
	s, key, ok := a.getKey(w, r)
	if !ok {
		return s, none, false
	}
	defer clear(key)
	if !s.Terminal {
		failCode(w, 403, "terminal_disabled", "Terminal and files are disabled for this server")
		return s, none, false
	}
	choices, ok := a.protections(w, r, s.ID)
	if !ok {
		return s, none, false
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	plan, e := a.remote.ComposePlan(ctx, s, key, model.ComposeTarget{Project: r.PathValue("project"), File: file}, choices)
	if e != nil {
		remoteError(w, e)
		return s, none, false
	}
	return s, plan, true
}

func (a *API) composePlan(w http.ResponseWriter, r *http.Request) {
	if _, plan, ok := a.composeFor(w, r, r.URL.Query().Get("file")); ok {
		respond(w, 200, plan)
	}
}

func (a *API) composeRun(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Action                     string `json:"action"`
		Confirm                    bool   `json:"confirm"`
		Revision                   string `json:"revision"`
		File                       string `json:"file"`
		DefaultTimeoutAcknowledged bool   `json:"defaultTimeoutAcknowledged"`
		ConfirmName                string `json:"confirmName"`
		Branch                     string `json:"branch"`
		Commit                     string `json:"commit"`
		From                       string `json:"from"` // test copy that has the commit
		Upload                     string `json:"upload"`
		Back                       string `json:"back"` // the upload to take back
		Name                       string `json:"name"` // of the archive
	}
	if !decode(w, r, &b) {
		return
	}
	if !b.Confirm || !model.ComposeJob(b.Action) || b.Action == model.JobClone || b.Action == model.JobMove || b.Action == model.JobHome {
		failCode(w, 400, "confirmation_required", "Explicit confirmation required")
		return
	}
	if b.Branch != "" && b.Action != model.JobUpdate || b.Back == "" && (b.Action == model.JobRelease) != model.ValidCommit(b.Commit) || b.From != "" && (b.Action != model.JobRelease || !remote.ValidImportName(b.From)) {
		failCode(w, 400, "git_target", "Choose a branch or a commit of the project")
		return
	}
	archive := b.Upload != "" || b.Back != ""
	if b.Upload != "" && (b.Action != model.JobUpdate || !remote.ValidUpload(b.Upload) || b.Back != "") || b.Back != "" && (b.Action != model.JobRelease || !remote.ValidUpload(b.Back)) || archive && b.Branch+b.Commit+b.From != "" || len(b.Name) > 200 {
		failCode(w, 400, "git_target", "Choose one version of the project")
		return
	}
	s, plan, ok := a.composeFor(w, r, b.File)
	if !ok {
		return
	}
	if archive && !uploadable(plan) {
		failCode(w, 409, "not_imported", "Only available for projects imported with Kumo")
		return
	}
	if b.Action != model.JobPull {
		if model.ComposeSets(b.Action) && plan.Problem != "" || plan.Revision != b.Revision {
			failCode(w, 409, "plan_changed", "The project changed; review the plan again")
			return
		}
		if (b.Action == model.JobUpdate || b.Action == model.JobRelease) && !plan.Git && !archive || b.Action == model.JobDown && !plan.Imported {
			failCode(w, 409, "not_imported", "Only available for projects imported with Kumo")
			return
		}
		if b.Action == model.JobDown && b.ConfirmName != plan.Project {
			failCode(w, 400, "name_confirmation_required", "Type the exact project name")
			return
		}
		for _, c := range plan.Changes {
			// Building decides later what is recreated, and down removes all.
			if b.Action == model.JobApply && c.Change != model.ComposeRecreate || c.State == "" {
				continue
			}
			if c.Protected && b.ConfirmName != plan.Project {
				failCode(w, 400, "name_confirmation_required", "Type the exact project name")
				return
			}
			if c.StopTimeout == nil && c.State == "running" && !b.DefaultTimeoutAcknowledged {
				failCode(w, 400, "default_timeout_ack_required", "Default stop timeout requires explicit acknowledgement")
				return
			}
		}
	}
	if b.Action == model.JobRelease && !archive {
		// Otherwise the next check would bring the newer version back.
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		e := a.db.DeleteGitWatch(ctx, s.ID, plan.Project)
		cancel()
		if e != nil {
			failCode(w, 503, "database_unavailable", "Could not turn automatic updates off")
			return
		}
	}
	target := model.ComposeTarget{Project: plan.Project, File: b.File, Branch: b.Branch, Commit: b.Commit, From: b.From, Upload: b.Upload, Back: b.Back, Name: b.Name}
	a.projectJob(w, r, model.Job{ServerID: s.ID, Project: plan.Project, Action: b.Action, DefaultTimeoutAcknowledged: b.DefaultTimeoutAcknowledged}, func(run jobs.Runner, j model.Job, out outputWriter) {
		run.RunCompose(j, target, plan.Revision, out)
	})
}

var errBusy = errors.New("all workers are busy or stopping")

// startJob stores the intent and runs the work apart from the request.
func (a *API) startJob(j model.Job, work func(jobs.Runner, model.Job, outputWriter)) (model.Job, error) {
	id, e := security.RandomID()
	if e != nil {
		return j, e
	}
	// What Kumo starts by itself does not come through a route.
	if !a.barrier.enter() {
		return j, errBusy
	}
	defer a.barrier.leave()
	if !a.reserveJob() {
		return j, errBusy
	}
	now := time.Now().UTC()
	j.ID, j.ContainerID, j.Status, j.CreatedAt, j.UpdatedAt = id, j.Project, model.JobQueued, now, now
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	e = a.db.EnqueueJob(ctx, j)
	cancel()
	if e != nil {
		a.releaseJob()
		return j, e
	}
	out := a.outputs.open(id)
	go func() {
		defer a.releaseJob()
		work(jobs.Runner{Store: a.db, Remote: a.remote, Vault: a.vault}, j, out)
	}()
	return j, nil
}

func (a *API) projectJob(w http.ResponseWriter, r *http.Request, j model.Job, work func(jobs.Runner, model.Job, outputWriter)) {
	j.Actor = actor(r.Context())
	started, e := a.startJob(j, work)
	switch {
	case errors.Is(e, errBusy):
		failCode(w, 429, "worker_busy", "All action workers are busy or stopping; retry after checking jobs")
	case e != nil:
		a.enqueueError(w, r, e, "project."+j.Action, j.ServerID, j.Project)
	default:
		respond(w, http.StatusAccepted, started)
	}
}

func (a *API) jobOutput(w http.ResponseWriter, r *http.Request) {
	// Programs can print secrets, so reading needs what running needed.
	j, e := a.db.GetJob(r.Context(), r.PathValue("job"))
	if e != nil || who(r.Context()).Level(j.ServerID) < model.LevelManage {
		failCode(w, 404, "output_not_kept", "The output is no longer kept")
		return
	}
	text, ok := a.outputs.get(j.ID)
	if !ok {
		failCode(w, 404, "output_not_kept", "The output is no longer kept")
		return
	}
	respond(w, 200, map[string]string{"text": text})
}
