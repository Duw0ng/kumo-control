package httpapi

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/Duw0ng/kumo-control/internal/jobs"
	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/security"
	"github.com/Duw0ng/kumo-control/internal/store"
)

func validProjectAction(a string) bool { return a == "start" || a == "stop" || a == "restart" }

// planFor reads the project now. Both the preview and the action use it, so
// what is sent always comes from the current state and not from the browser.
func (a *API) planFor(w http.ResponseWriter, r *http.Request, action string) (model.Server, model.ProjectPlan, bool) {
	var none model.ProjectPlan
	project := r.PathValue("project")
	if !validProjectAction(action) || project == "" || len(project) > 200 {
		failCode(w, 400, "invalid_action", "An allowed project action is required")
		return model.Server{}, none, false
	}
	if !a.acquire(w) {
		return model.Server{}, none, false
	}
	defer a.release()
	s, key, ok := a.getKey(w, r)
	if !ok {
		return s, none, false
	}
	defer clear(key)
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	containers, e := a.remote.Project(ctx, s, key, project)
	if e != nil {
		remoteError(w, e)
		return s, none, false
	}
	if len(containers) == 0 {
		failCode(w, 404, "project_not_found", "Project not found")
		return s, none, false
	}
	choices, ok := a.protections(w, r, s.ID)
	if !ok {
		return s, none, false
	}
	return s, jobs.Plan(project, action, containers, choices), true
}

func (a *API) projectPlan(w http.ResponseWriter, r *http.Request) {
	if _, plan, ok := a.planFor(w, r, r.URL.Query().Get("action")); ok {
		respond(w, 200, plan)
	}
}

func (a *API) projectAction(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Action                     string   `json:"action"`
		Confirm                    bool     `json:"confirm"`
		Containers                 []string `json:"containers"` // chosen from the plan
		DefaultTimeoutAcknowledged bool     `json:"defaultTimeoutAcknowledged"`
		ConfirmName                string   `json:"confirmName"`
	}
	if !decode(w, r, &b) {
		return
	}
	if !b.Confirm || len(b.Containers) == 0 {
		failCode(w, 400, "confirmation_required", "Explicit confirmation required")
		return
	}
	s, plan, ok := a.planFor(w, r, b.Action)
	if !ok {
		return
	}
	chosen := map[string]bool{}
	for _, id := range b.Containers {
		chosen[id] = true
	}
	steps := []model.ProjectStep{}
	for _, step := range plan.Steps {
		if chosen[step.ID] {
			steps = append(steps, step)
			delete(chosen, step.ID)
		}
	}
	if len(chosen) != 0 {
		failCode(w, 409, "plan_changed", "The project changed; review the plan again")
		return
	}
	if b.Action != "start" {
		for _, step := range steps {
			if step.Protected && b.ConfirmName != plan.Project {
				failCode(w, 400, "name_confirmation_required", "Type the exact project name")
				return
			}
			if step.StopTimeout == nil && !b.DefaultTimeoutAcknowledged {
				failCode(w, 400, "default_timeout_ack_required", "Default stop timeout requires explicit acknowledgement")
				return
			}
		}
	}
	batch, e := security.RandomID()
	if e != nil {
		failCode(w, 500, "internal_error", "Could not generate job ID")
		return
	}
	now := time.Now().UTC()
	queue, records := []jobs.Step{}, []model.Job{}
	for i, step := range steps {
		id, e := security.RandomID()
		if e != nil {
			failCode(w, 500, "internal_error", "Could not generate job ID")
			return
		}
		j := model.Job{ID: id, ServerID: s.ID, ContainerID: step.ID, ContainerName: step.Name, Action: b.Action, Status: model.JobPending, CreatedAt: now, UpdatedAt: now, Actor: actor(r.Context()), Batch: batch, Project: plan.Project, Step: i + 1, Steps: len(steps)}
		if b.Action != "start" {
			// Consent covers exactly what the plan showed. If a container became
			// protected or lost its stop time since, the runner refuses it.
			j.DefaultTimeoutAcknowledged = step.StopTimeout == nil
			if step.Protected {
				j.ConfirmName = step.Name
			}
		}
		records = append(records, j)
		queue = append(queue, jobs.Step{Job: j, WaitHealthy: step.WaitHealthy})
	}
	if !a.reserveJob() {
		failCode(w, 429, "worker_busy", "All action workers are busy or stopping; retry after checking jobs")
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	e = a.db.EnqueueBatch(ctx, records)
	cancel()
	if e != nil {
		a.releaseJob()
		a.enqueueError(w, r, e, "project."+b.Action, s.ID, plan.Project)
		return
	}
	go func() {
		defer a.releaseJob()
		result := jobs.Runner{Store: a.db, Remote: a.remote, Vault: a.vault}.RunBatch(queue, a.isStopping)
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Second)
		defer cancel()
		a.audit(ctx, "project."+b.Action, s.ID, plan.Project, result)
	}()
	respond(w, http.StatusAccepted, records)
}

func (a *API) isStopping() bool {
	a.jobGate.Lock()
	defer a.jobGate.Unlock()
	return a.stopping
}

// cancelBatch leaves the step in progress alone: Docker already has it.
func (a *API) cancelBatch(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Confirm bool `json:"confirm"`
	}
	if !decode(w, r, &b) {
		return
	}
	if !b.Confirm {
		failCode(w, 400, "confirmation_required", "Explicit confirmation required")
		return
	}
	// The batch does not say its server: find it among the current jobs.
	list, e := a.db.ListJobs(r.Context())
	i := slices.IndexFunc(list, func(j model.Job) bool { return j.Batch == r.PathValue("batch") })
	if e == nil && (i < 0 || who(r.Context()).Level(list[i].ServerID) < model.LevelOperate) {
		failCode(w, 409, "nothing_to_cancel", "No steps are waiting")
		return
	}
	j, e := a.db.CancelBatch(r.Context(), r.PathValue("batch"), jobs.BatchCancelled)
	if errors.Is(e, store.ErrNotFound) {
		failCode(w, 409, "nothing_to_cancel", "No steps are waiting")
		return
	}
	if e != nil {
		failCode(w, 500, "jobs_read_failed", "Could not cancel the remaining steps")
		return
	}
	if a.finish(w, r, "project.cancel", j.ServerID, j.Project, "ok") {
		respond(w, 200, map[string]bool{"cancelled": true})
	}
}

func (a *API) enqueueError(w http.ResponseWriter, r *http.Request, e error, action, server, target string) {
	switch {
	case errors.Is(e, store.ErrNotFound):
		failCode(w, 404, "server_not_found", "Server not found")
	case errors.Is(e, store.ErrControlDisabled):
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 3*time.Second)
		a.audit(ctx, action, server, target, "denied")
		cancel()
		failCode(w, 403, "control_disabled", "Container control is disabled for this server")
	case errors.Is(e, store.ErrJobConflict):
		failCode(w, 409, "server_job_active", "A container action is active on this server")
	case errors.Is(e, store.ErrLeaseLost):
		failCode(w, 503, "controller_inactive", "Another controller owns this database")
	default:
		failCode(w, 503, "job_persist_failed", "Could not persist job and audit; check jobs before retrying")
	}
}

func (a *API) inventory(w http.ResponseWriter, r *http.Request) {
	if !a.acquire(w) {
		return
	}
	defer a.release()
	s, key, ok := a.getKey(w, r)
	if !ok {
		return
	}
	defer clear(key)
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	list, e := a.remote.Inventory(ctx, s, key)
	if e != nil {
		remoteError(w, e)
		return
	}
	respond(w, 200, list)
}

// volumeSizes uses a live connection because measuring can take minutes, far
// longer than an ordinary request may last.
func (a *API) volumeSizes(w http.ResponseWriter, r *http.Request) {
	a.stream(w, r, "", "", func(ctx context.Context, s model.Server, key []byte, out streamSink) error {
		sizes, e := a.remote.VolumeSizes(ctx, s, key)
		if e != nil {
			return e
		}
		return out.send(streamMessage{Type: "sizes", Sizes: sizes})
	})
}
