package jobs

import (
	"errors"
	"log"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/store"
)

// Details of steps that were never sent.
const (
	BatchStopped     = "batch_stopped"     // an earlier step did not succeed
	BatchCancelled   = "batch_cancelled"   // the administrator asked to stop
	BatchInterrupted = "batch_interrupted" // Kumo is closing or was closed
	BatchNotReady    = "dependency_not_ready"
)

const (
	healthLimit = 3 * time.Minute
	healthPoll  = 2 * time.Second
)

// Step is one container of a project action.
type Step struct {
	Job         model.Job
	WaitHealthy bool
}

// RunBatch sends the steps one at a time. Each is an ordinary job with every
// check of a single action. The first one that does not clearly succeed ends
// the batch: continuing could stop a database while its application still runs.
func (r Runner) RunBatch(steps []Step, stopping func() bool) string {
	for i, step := range steps {
		if stopping() {
			r.cancelRest(step.Job.Batch, BatchInterrupted)
			return "interrupted"
		}
		ctx, cancel := dbContext()
		e := r.Store.PromoteJob(ctx, step.Job.ID)
		cancel()
		if errors.Is(e, store.ErrJobConflict) {
			return "cancelled" // no longer pending: cancelled while waiting
		}
		if e != nil {
			r.cancelRest(step.Job.Batch, BatchStopped)
			return "failed"
		}
		if done := r.Run(step.Job); done.Status != model.JobSucceeded {
			r.cancelRest(step.Job.Batch, BatchStopped)
			return "failed"
		}
		if step.WaitHealthy && i < len(steps)-1 && !r.healthy(step.Job, stopping) {
			r.cancelRest(step.Job.Batch, BatchNotReady)
			return "failed"
		}
	}
	return "ok"
}

func (r Runner) cancelRest(batch, detail string) {
	for i := range 3 {
		ctx, cancel := dbContext()
		_, e := r.Store.CancelBatch(ctx, batch, detail)
		cancel()
		if e == nil || errors.Is(e, store.ErrNotFound) {
			return
		}
		r.pause(time.Duration(i+1) * 500 * time.Millisecond)
	}
	// The pending rows keep the server busy until the next start reconciles them.
	log.Printf("batch %s could not be closed; restart Kumo to reconcile it", batch)
}

func (r Runner) pause(d time.Duration) {
	if r.wait != nil {
		r.wait(d)
		return
	}
	time.Sleep(d)
}

// healthy waits for the container's own health check. Without one there is
// nothing to wait for.
func (r Runner) healthy(j model.Job, stopping func() bool) bool {
	ctx, cancel := dbContext()
	s, e := r.Store.Get(ctx, j.ServerID)
	cancel()
	if e != nil {
		return false
	}
	key, e := r.Vault.Open(s.ID, s.EncryptedKey)
	if e != nil {
		return false
	}
	defer clear(key)
	for waited := time.Duration(0); waited < healthLimit && !stopping(); waited += healthPoll {
		ctx, cancel = inspectContext()
		state, e := r.Remote.Inspect(ctx, s, key, j.ContainerID)
		cancel()
		if e == nil {
			switch {
			case !state.Running || state.Health == "unhealthy":
				return false
			case state.Health == "" || state.Health == "healthy":
				return true
			}
		}
		r.pause(healthPoll)
	}
	return false
}
