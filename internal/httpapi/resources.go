package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/remote"
)

// changeResource creates or removes images, volumes, networks and stopped
// containers. It needs the container permission.
func (a *API) changeResource(w http.ResponseWriter, r *http.Request) {
	var b struct {
		model.ResourceChange
		Confirm     bool   `json:"confirm"`
		ConfirmName string `json:"confirmName"`
	}
	if !decode(w, r, &b) {
		return
	}
	if !b.Confirm || !b.Valid() {
		failCode(w, 400, "invalid_change", "An allowed, explicitly confirmed change is required")
		return
	}
	s, key, ok := a.getKey(w, r)
	if !ok {
		return
	}
	defer clear(key)
	action, target := b.Kind+"."+b.Action, b.ID
	if target == "" {
		target = b.Name
	}
	if !s.Control {
		a.audit(r.Context(), action, s.ID, target, "denied")
		failCode(w, 403, "control_disabled", "Container control is disabled for this server")
		return
	}
	if !a.acquire(w) {
		return
	}
	defer a.release()
	if !a.begin(w, r, action, s.ID, target) {
		return
	}
	// Closing the browser does not interrupt it halfway.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 30*time.Second)
	defer cancel()
	name, e := a.remote.ChangeResource(ctx, s, key, b.ResourceChange, b.ConfirmName)
	if name != "" {
		target = name
	}
	result := "ok"
	if e != nil {
		result = "failed"
	}
	if !a.finish(w, r, action, s.ID, target, result) {
		return
	}
	if e != nil {
		code, message := remote.ErrorInfo(e)
		if status := map[string]int{"resource_in_use": 409, "container_running": 409, "network_builtin": 409, "name_confirmation_required": 400, "resource_gone": 404}[code]; status != 0 {
			failCode(w, status, code, message)
			return
		}
		remoteError(w, e)
		return
	}
	respond(w, 200, map[string]string{"name": name})
}
