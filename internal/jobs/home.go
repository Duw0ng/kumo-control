package jobs

import (
	"context"
	"errors"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/remote"
)

const homeLimit = 90 * time.Minute

// RunHome installs or updates Kumo in the server of the job.
func (r Runner) RunHome(j model.Job, work func(context.Context, model.Server, []byte) (string, error)) model.Job {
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
	key, e := r.Vault.Open(s.ID, s.EncryptedKey)
	if e != nil {
		return finish(model.JobFailed, "credential_unavailable", nil)
	}
	defer clear(key)
	run, stop := context.WithTimeout(context.Background(), homeLimit)
	defer stop()
	detail, e := work(run, s, key)
	switch {
	case e == nil:
		return finish(model.JobSucceeded, detail, nil)
	case errors.Is(e, remote.ErrInterrupted):
		return finish(model.JobUnknown, "home_unknown", e)
	}
	return finish(model.JobFailed, detail, e)
}
