package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/remote"
	"github.com/Duw0ng/kumo-control/internal/security"
)

// A scheduled task runs any command as the SSH user, so it takes the same
// permission as the terminal, also to read: commands often hold passwords.

func (a *API) tasks(w http.ResponseWriter, r *http.Request) {
	a.withProjects(w, r, 20*time.Second, func(ctx context.Context, s model.Server, key []byte) (any, error) {
		return a.remote.Tasks(ctx, s, key)
	})
}

func (a *API) taskOutput(w http.ResponseWriter, r *http.Request) {
	a.withProjects(w, r, 20*time.Second, func(ctx context.Context, s model.Server, key []byte) (any, error) {
		text, e := a.remote.TaskOutput(ctx, s, key, r.PathValue("task"))
		return map[string]string{"text": text}, e
	})
}

func (a *API) changeTask(w http.ResponseWriter, r *http.Request) {
	var b struct {
		model.TaskChange
		Confirm bool `json:"confirm"`
	}
	if !decode(w, r, &b) {
		return
	}
	if !b.Confirm {
		failCode(w, 400, "confirmation_required", "Explicit confirmation required")
		return
	}
	id, e := security.RandomID()
	if e != nil {
		failCode(w, 500, "internal_error", "Could not prepare the task")
		return
	}
	id = id[:12]
	if b.Action == "save" {
		if e := remote.ValidTask(&b.TaskChange); e != nil {
			importError(w, e)
			return
		}
	}
	target := b.ID
	if target == "" {
		target = id
	}
	if b.Name != "" && len(b.Name) <= 240 {
		target += " " + b.Name // the command stays out: it may hold a password
	}
	a.withProjects(w, r, 30*time.Second, func(ctx context.Context, s model.Server, key []byte) (any, error) {
		switch b.Action {
		case "save", "pause", "resume", "run", "delete":
		default:
			return nil, remote.ErrTaskInvalid
		}
		action := "task." + b.Action
		if a.audit(ctx, action, s.ID, target, "requested") != nil {
			return nil, errAudit
		}
		list, e := a.remote.ChangeTask(ctx, s, key, id, b.TaskChange)
		result := "ok"
		if e != nil {
			result = "failed"
		}
		done, stop := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer stop()
		a.audit(done, action, s.ID, target, result)
		return list, e
	})
}
