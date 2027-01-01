package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/Duw0ng/kumo-control/internal/jobs"
	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/remote"
)

// destination is the other server of a move. Whoever asks needs there the same
// as here; otherwise the server is not even named.
func (a *API) destination(w http.ResponseWriter, r *http.Request, id string) (model.Server, []byte, bool) {
	var none model.Server
	if id == r.PathValue("id") {
		importError(w, remote.ErrMoveSame)
		return none, nil, false
	}
	s, e := a.db.Get(r.Context(), id)
	if e != nil || who(r.Context()).Level(id) < model.LevelManage {
		failCode(w, 404, "server_not_found", "Server not found")
		return none, nil, false
	}
	if !s.Terminal || !s.Control {
		failCode(w, 403, "move_permission", "The other server needs container control and the terminal")
		return none, nil, false
	}
	key, e := a.vault.Open(s.ID, s.EncryptedKey)
	if e != nil {
		failCode(w, 500, "credential_failed", "Credential decryption failed; check the master key")
		return none, nil, false
	}
	return s, key, true
}

func (a *API) movePlan(w http.ResponseWriter, r *http.Request) {
	to, toKey, ok := a.destination(w, r, r.URL.Query().Get("to"))
	if !ok {
		return
	}
	defer clear(toKey)
	http.NewResponseController(w).SetWriteDeadline(time.Now().Add(100 * time.Second))
	a.withProjects(w, r, 90*time.Second, func(ctx context.Context, s model.Server, key []byte) (any, error) {
		return a.remote.PlanMove(ctx, s, to, key, toKey, r.PathValue("project"))
	})
}

func (a *API) moveProject(w http.ResponseWriter, r *http.Request) {
	var b struct {
		To          string `json:"to"`
		Keep        bool   `json:"keep"`
		ConfirmName string `json:"confirmName"`
	}
	if !decode(w, r, &b) {
		return
	}
	project := r.PathValue("project")
	if b.ConfirmName != project {
		failCode(w, 400, "name_confirmation_required", "Type the exact project name")
		return
	}
	s, ok := a.get(w, r)
	if !ok {
		return
	}
	if !s.Terminal || !s.Control {
		a.audit(r.Context(), "project.move", s.ID, project, "denied")
		failCode(w, 403, "move_permission", "Both servers need container control and the terminal")
		return
	}
	to, key, ok := a.destination(w, r, b.To)
	if !ok {
		return
	}
	clear(key)
	if a.audit(r.Context(), "project.move_to", to.ID, project, "requested") != nil {
		failCode(w, 503, "audit_unavailable", "Audit unavailable; operation blocked")
		return
	}
	a.projectJob(w, r, model.Job{ServerID: s.ID, Project: project, Action: model.JobMove}, func(run jobs.Runner, j model.Job, out outputWriter) {
		run.RunMove(j, to.ID, b.Keep, out)
	})
}
