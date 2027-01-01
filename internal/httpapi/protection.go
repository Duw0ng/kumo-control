package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/Duw0ng/kumo-control/internal/remote"
)

func (a *API) protections(w http.ResponseWriter, r *http.Request, server string) (map[string]bool, bool) {
	choices, e := a.db.Protections(r.Context(), server)
	if e != nil {
		failCode(w, 500, "protection_failed", "Could not read or update container protection")
		return nil, false
	}
	return choices, true
}

// setProtection stores the choice under the name Docker reports, not one sent
// by the browser. Removing protection needs the name typed, like the actions
// it guards; adding it does not.
func (a *API) setProtection(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Protected   *bool  `json:"protected"`
		Confirm     bool   `json:"confirm"`
		ConfirmName string `json:"confirmName"`
	}
	if !decode(w, r, &b) {
		return
	}
	if b.Protected == nil || !b.Confirm {
		failCode(w, 400, "confirmation_required", "Explicit confirmation required")
		return
	}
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
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	state, e := a.remote.Inspect(ctx, s, key, id)
	if e != nil {
		remoteError(w, e)
		return
	}
	if state.Name == "" || (!*b.Protected && b.ConfirmName != state.Name) {
		failCode(w, 400, "name_confirmation_required", "Type the exact container name")
		return
	}
	action := "container.unprotect"
	if *b.Protected {
		action = "container.protect"
	}
	if !a.begin(w, r, action, s.ID, id) {
		return
	}
	e = a.db.SetProtection(r.Context(), s.ID, state.Name, *b.Protected)
	result := "ok"
	if e != nil {
		result = "unknown"
	}
	if a.finish(w, r, action, s.ID, id, result) {
		if e != nil {
			failCode(w, 500, "protection_failed", "Could not read or update container protection")
			return
		}
		respond(w, 200, map[string]bool{"protected": *b.Protected})
	}
}
