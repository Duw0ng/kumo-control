package jobs

import (
	"context"
	"io"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
)

// MoveLimit covers big folders over a home connection.
const MoveLimit = 8 * time.Hour

// RunMove carries a project to another server. The job belongs to the first.
func (r Runner) RunMove(j model.Job, to string, keep bool, out io.Writer) model.Job {
	finish := r.finisher(&j)
	ctx, cancel := dbContext()
	defer cancel()
	if e := r.Store.TransitionJob(ctx, j.ID, model.JobQueued, model.JobRunning); e != nil {
		return finish(model.JobFailed, "dispatch_not_started", nil)
	}
	servers, keys := [2]model.Server{}, [2][]byte{}
	for i, id := range []string{j.ServerID, to} {
		s, e := r.Store.Get(ctx, id)
		if e != nil || !s.Control || !s.Terminal {
			return finish(model.JobFailed, "permission_or_server_unavailable", nil)
		}
		key, e := r.Vault.Open(s.ID, s.EncryptedKey)
		if e != nil {
			return finish(model.JobFailed, "credential_unavailable", nil)
		}
		defer clear(key)
		servers[i], keys[i] = s, key
	}
	work, stop := context.WithTimeout(context.Background(), MoveLimit)
	defer stop()
	result, e := r.Remote.MoveProject(work, servers[0], servers[1], keys[0], keys[1], j.Project, keep, out)
	switch result {
	case model.MoveDone, model.MoveCopied:
		return finish(model.JobSucceeded, result, nil)
	case model.MoveBoth:
		return finish(model.JobUnknown, result, nil)
	}
	return finish(model.JobFailed, result, e)
}
