// Package jobs executes durable, explicitly authorized Docker operations.
package jobs

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/remote"
	"github.com/Duw0ng/kumo-control/internal/security"
	"github.com/Duw0ng/kumo-control/internal/store"
)

// Limit is an observation deadline, not a Docker kill timeout. On reaching it
// Kumo does not send kill, change StopTimeout or retry the mutation.
const OperationLimit = 30 * time.Minute

type Runner struct {
	Store  store.Store
	Remote remote.Manager
	Vault  *security.Vault
	wait   func(time.Duration) // test hook for persistence retries
}

func dbContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 5*time.Second)
}
func inspectContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 20*time.Second)
}

func allowed(action string, s model.ContainerState) bool {
	switch action {
	case "start":
		return s.Status == "created" || s.Status == "exited"
	case "stop":
		return s.Status == "running" || s.Status == "restarting"
	case "restart":
		return s.Status == "running" && !s.Paused && !s.Restarting
	case "pause":
		return s.Status == "running" && !s.Paused && !s.Restarting
	case "unpause":
		return s.Status == "paused" || s.Paused
	}
	return false
}

func confirmed(action string, before, after model.ContainerState) bool {
	running := after.Status == "running" && after.Running && !after.Paused && !after.Restarting
	switch action {
	case "stop":
		return after.Status == "exited" && !after.Running && !after.Paused && !after.Restarting
	case "pause":
		return after.Status == "paused" || after.Paused
	case "start", "unpause":
		return running
	case "restart":
		// A running container alone does not prove a restart: its start time
		// must actually have changed since the preflight inspection.
		return running && before.StartedAt != "" && after.StartedAt != "" && before.StartedAt != after.StartedAt
	}
	return false
}

// rejected distinguishes a definite refusal from an uncertain outcome. A 4xx
// means Docker did not perform the action. A 5xx on start is also definite
// when the container is observed not running (for example, a port in use).
func rejected(action string, actionErr error, after model.ContainerState, observed bool) bool {
	var refusal *remote.DockerError
	if !errors.As(actionErr, &refusal) {
		return false
	}
	if refusal.Status >= 400 && refusal.Status < 500 {
		return true
	}
	return action == "start" && observed && (after.Status == "created" || after.Status == "exited")
}

// outcomeDetail tells a clean stop from one where the process was killed.
// Restart cannot be classified: Docker discards the previous exit code.
func outcomeDetail(action string, after model.ContainerState) string {
	switch {
	case action == "stop" && after.OOMKilled:
		return model.DetailOOM
	case action == "stop" && after.ExitCode == 137:
		return model.DetailForced
	case action == "restart":
		return "restart_confirmed"
	}
	return "confirmed"
}

// Run is intentionally detached from the incoming HTTP request. No remote
// mutation is sent until the durable intent and running transition are saved.
// It returns the job with its outcome.
func (r Runner) Run(j model.Job) model.Job {
	finish := func(status, detail, observed string) {
		j.Status = status
		j.Detail = detail
		j.ObservedState = observed
		wait := r.wait
		if wait == nil {
			wait = time.Sleep
		}
		for i := 0; i < 3; i++ {
			ctx, cancel := dbContext()
			err := r.Store.FinishJob(ctx, j)
			cancel()
			if err == nil {
				return
			}
			if i < 2 {
				wait(time.Duration(i+1) * 500 * time.Millisecond)
			}
		}
		// Leave the durable active record in place if persistence is unavailable.
		// This blocks a potentially conflicting action instead of claiming success.
		log.Printf("job %s outcome could not be persisted; reconcile before retry", j.ID)
	}
	ctx, cancel := dbContext()
	err := r.Store.TransitionJob(ctx, j.ID, model.JobQueued, model.JobRunning)
	cancel()
	if err != nil {
		finish(model.JobFailed, "dispatch_not_started", "")
		return j
	}

	ctx, cancel = dbContext()
	s, err := r.Store.Get(ctx, j.ServerID)
	cancel()
	if err != nil || !s.Control {
		finish(model.JobFailed, "permission_or_server_unavailable", "")
		return j
	}

	key, err := r.Vault.Open(s.ID, s.EncryptedKey)
	if err != nil {
		finish(model.JobFailed, "credential_unavailable", "")
		return j
	}
	defer clear(key)

	ctx, cancel = inspectContext()
	before, err := r.Remote.Inspect(ctx, s, key, j.ContainerID)
	cancel()
	if err != nil {
		j.ErrorCode, j.ErrorMessage = remote.ErrorInfo(err)
		finish(model.JobFailed, "preflight_failed", "")
		return j
	}
	j.ContainerName = before.Name
	if before.Name != "" {
		ctx, cancel = dbContext()
		err = r.Store.SetJobName(ctx, j.ID, before.Name)
		cancel()
		if err != nil {
			finish(model.JobFailed, "dispatch_not_started", before.Status)
			return j
		}
	}
	// A protected container needs its own name typed. Checked here, against the
	// name Docker reports now, so no client can skip it.
	if j.Action == "stop" || j.Action == "restart" || j.Action == "pause" {
		ctx, cancel = dbContext()
		choices, err := r.Store.Protections(ctx, j.ServerID)
		cancel()
		if err != nil {
			finish(model.JobFailed, "dispatch_not_started", before.Status)
			return j
		}
		if model.IsProtected(choices, before.Name, before.Image) && (before.Name == "" || j.ConfirmName != before.Name) {
			finish(model.JobFailed, "name_confirmation_required", before.Status)
			return j
		}
	}
	// The browser's prior inspection is not authoritative: re-check immediately
	// before dispatch. If the default changed, require a new explicit consent.
	if (j.Action == "stop" || j.Action == "restart") && before.StopTimeout == nil && !j.DefaultTimeoutAcknowledged {
		finish(model.JobFailed, "default_timeout_ack_required", before.Status)
		return j
	}
	if !allowed(j.Action, before) {
		finish(model.JobFailed, "state_changed", before.Status)
		return j
	}

	// No request context, no 17-second HTTP client timeout, no 8-second Docker
	// override. Docker uses its own StopTimeout. Do not repeat an uncertain call.
	ctx, cancel = context.WithTimeout(context.Background(), OperationLimit)
	actionErr := r.Remote.Action(ctx, s, key, j.ContainerID, j.Action)
	cancel()

	ctx, cancel = dbContext()
	err = r.Store.TransitionJob(ctx, j.ID, model.JobRunning, model.JobVerifying)
	cancel()
	if err != nil {
		log.Printf("job %s verifying transition not persisted", j.ID)
	}

	// Use a fresh short connection even after an action timeout or transport
	// failure. A matching state without an acknowledged action is still
	// uncertain because another operator could have changed the container.
	ctx, cancel = inspectContext()
	after, inspectErr := r.Remote.Inspect(ctx, s, key, j.ContainerID)
	cancel()
	if rejected(j.Action, actionErr, after, inspectErr == nil) {
		j.ErrorCode, j.ErrorMessage = remote.ErrorInfo(actionErr)
		finish(model.JobFailed, "action_rejected", after.Status)
		return j
	}
	if inspectErr != nil {
		if actionErr != nil {
			j.ErrorCode, j.ErrorMessage = remote.ErrorInfo(actionErr)
		} else {
			j.ErrorCode, j.ErrorMessage = remote.ErrorInfo(inspectErr)
		}
		finish(model.JobUnknown, "verification_failed", "")
		return j
	}
	if actionErr != nil {
		j.ErrorCode, j.ErrorMessage = remote.ErrorInfo(actionErr)
		finish(model.JobUnknown, "action_uncertain", after.Status)
		return j
	}
	if !confirmed(j.Action, before, after) {
		finish(model.JobUnknown, "state_unconfirmed", after.Status)
		return j
	}
	finish(model.JobSucceeded, outcomeDetail(j.Action, after), after.Status)
	return j
}
