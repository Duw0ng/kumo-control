package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/Duw0ng/kumo-control/internal/backup"
	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/remote"
)

// databaseStatus enters the container with the credentials of the database,
// like the copies, so it needs the same permission.
func (a *API) databaseStatus(w http.ResponseWriter, r *http.Request) {
	a.inDatabase(w, r, func(ctx context.Context, s model.Server, key []byte, c model.Container, engine string) (any, error) {
		return a.remote.DatabaseStatus(ctx, s, key, c.ID, engine)
	})
}

// makeDatabase creates a database with its user or, without a database, changes
// the password of a user. Only this answer holds the password.
func (a *API) makeDatabase(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Database string `json:"database"`
		User     string `json:"user"`
		Confirm  bool   `json:"confirm"`
	}
	if !decode(w, r, &b) {
		return
	}
	if !b.Confirm {
		failCode(w, 400, "confirmation_required", "Explicit confirmation required")
		return
	}
	a.inDatabase(w, r, func(ctx context.Context, s model.Server, key []byte, c model.Container, engine string) (any, error) {
		if !s.Control {
			return nil, errControl
		}
		if engine == model.EngineRedis || len(b.Database)+len(b.User) > 100 {
			return nil, remote.ErrDatabaseName
		}
		action, target := "database.create", c.Name+": "+b.Database+" "+b.User
		if b.Database == "" {
			action, target = "database.password", c.Name+": "+b.User
		}
		var out model.NewDatabase
		e := a.noted(ctx, action, s.ID, target, func(ctx context.Context) (e error) {
			out, e = a.remote.MakeDatabase(ctx, s, key, c.ID, engine, b.Database, b.User)
			return e
		})
		return out, e
	})
}

// dropDatabase deletes a database or a user. Its name has to be typed again.
func (a *API) dropDatabase(w http.ResponseWriter, r *http.Request) {
	var b struct {
		model.DropDatabase
		ConfirmName string `json:"confirmName"`
	}
	if !decode(w, r, &b) {
		return
	}
	name := b.Database + b.User
	if (b.Database == "") == (b.User == "") || len(name)+len(b.Host) > 400 {
		failCode(w, 400, "invalid_request", "One database or one user")
		return
	}
	if b.ConfirmName != name {
		failCode(w, 400, "database_confirm", "Type its exact name")
		return
	}
	a.inDatabase(w, r, func(ctx context.Context, s model.Server, key []byte, c model.Container, engine string) (any, error) {
		if !s.Control {
			return nil, errControl
		}
		if engine == model.EngineRedis {
			return nil, remote.ErrDatabaseCore
		}
		action := "database.drop"
		if b.User != "" {
			action = "database.user.drop"
		}
		e := a.noted(ctx, action, s.ID, c.Name+": "+name, func(ctx context.Context) error {
			return a.remote.DropDatabase(ctx, s, key, c.ID, engine, b.DropDatabase)
		})
		return map[string]bool{"deleted": e == nil}, e
	})
}

// noted audits a change before and after, and finishes it even if the browser
// goes away.
func (a *API) noted(ctx context.Context, action, server, target string, work func(context.Context) error) error {
	if a.audit(ctx, action, server, target, "requested") != nil {
		return errAudit
	}
	limit := 24 * time.Second
	if at, ok := ctx.Deadline(); ok {
		limit = time.Until(at) - time.Second
	}
	run, cancel := context.WithTimeout(context.WithoutCancel(ctx), limit)
	defer cancel()
	e := work(run)
	result := "ok"
	if e != nil {
		result = "failed"
	}
	done, stop := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer stop()
	a.audit(done, action, server, target, result)
	return e
}

func (a *API) inDatabase(w http.ResponseWriter, r *http.Request, work func(context.Context, model.Server, []byte, model.Container, string) (any, error)) {
	id := r.PathValue("container")
	if !remote.ValidContainerID(id) {
		failCode(w, 400, "invalid_container", "Invalid container ID")
		return
	}
	if !a.acquire(w) {
		return
	}
	defer a.release()
	s, key, ok := a.getKey(w, r)
	if !ok {
		return
	}
	defer clear(key)
	if !s.Backup {
		backupFailure(w, backup.ErrPermission)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 28*time.Second)
	defer cancel()
	snapshot, e := a.remote.Snapshot(ctx, s, key)
	if e != nil {
		remoteError(w, e)
		return
	}
	for _, c := range snapshot.Containers {
		if c.ID != id || c.State != "running" {
			continue
		}
		engine := model.DatabaseEngine(c.Image)
		if engine == "" {
			backupFailure(w, backup.ErrEngine)
			return
		}
		d, e := work(ctx, s, key, c, engine)
		if e != nil {
			importError(w, e)
			return
		}
		respond(w, 200, d)
		return
	}
	backupFailure(w, backup.ErrMissing)
}

// setVariables writes in the project's own file. The names reach the audit
// through the project only; the values never do.
func (a *API) setVariables(w http.ResponseWriter, r *http.Request) {
	var b struct {
		File     string            `json:"file"`
		Values   map[string]string `json:"values"`
		Profiles []string          `json:"profiles"` // null: leave them
		Confirm  bool              `json:"confirm"`
	}
	if !decode(w, r, &b) {
		return
	}
	if !b.Confirm {
		failCode(w, 400, "confirmation_required", "Explicit confirmation required")
		return
	}
	if e := remote.ValidVariables(b.Values, b.Profiles); e != nil {
		failCode(w, 400, "invalid_variables", e.Error())
		return
	}
	project := r.PathValue("project")
	s, key, ok := a.getKey(w, r)
	if !ok {
		return
	}
	defer clear(key)
	if !s.Terminal {
		failCode(w, 403, "terminal_disabled", "Terminal and files are disabled for this server")
		return
	}
	if !a.acquire(w) {
		return
	}
	defer a.release()
	if !a.begin(w, r, "project.variables", s.ID, project) {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 28*time.Second)
	defer cancel()
	e := a.remote.SetVariables(ctx, s, key, model.ComposeTarget{Project: project, File: b.File}, b.Values, b.Profiles)
	result := "ok"
	if e != nil {
		result = "failed"
	}
	if !a.finish(w, r, "project.variables", s.ID, project, result) {
		return
	}
	if e != nil {
		importError(w, e)
		return
	}
	respond(w, 200, map[string]bool{"saved": true})
}
