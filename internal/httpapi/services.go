package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/remote"
)

func serviceFailure(w http.ResponseWriter, e error) {
	code, message := remote.ErrorInfo(e)
	if status := map[string]int{"service_core": 409, "service_missing": 404, "service_tool": 409, "service_sudo": 409, "service_action": 400}[code]; status != 0 {
		failCode(w, status, code, message)
		return
	}
	remoteError(w, e)
}

func (a *API) serviceDetail(w http.ResponseWriter, r *http.Request) {
	if !a.acquire(w) {
		return
	}
	defer a.release()
	s, key, ok := a.getKey(w, r)
	if !ok {
		return
	}
	defer clear(key)
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	d, e := a.remote.Service(ctx, s, key, r.PathValue("service"))
	if e != nil {
		serviceFailure(w, e)
		return
	}
	respond(w, 200, d)
}

func (a *API) changeService(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Action  string `json:"action"`
		Confirm bool   `json:"confirm"`
	}
	if !decode(w, r, &b) {
		return
	}
	if !b.Confirm {
		failCode(w, 400, "confirmation_required", "Explicit confirmation required")
		return
	}
	name := r.PathValue("service")
	if e := remote.ServiceGuard(name, b.Action); e != nil {
		serviceFailure(w, e)
		return
	}
	s, key, ok := a.getKey(w, r)
	if !ok {
		return
	}
	defer clear(key)
	action := "service." + b.Action
	if !s.Control {
		a.audit(r.Context(), action, s.ID, name, "denied")
		failCode(w, 403, "control_disabled", "Container control is disabled for this server")
		return
	}
	if !a.acquire(w) {
		return
	}
	defer a.release()
	if !a.begin(w, r, action, s.ID, name) {
		return
	}
	// Closing the browser does not interrupt it halfway.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 30*time.Second)
	defer cancel()
	var d model.ServiceDetail
	d, e := a.remote.ChangeService(ctx, s, key, name, b.Action)
	result := "ok"
	if e != nil || !d.Done && !d.Slow {
		result = "failed"
	} else if d.Slow {
		result = "unknown"
	}
	if !a.finish(w, r, action, s.ID, name, result) {
		return
	}
	if e != nil {
		serviceFailure(w, e)
		return
	}
	respond(w, 200, d)
}
