package httpapi

import (
	"context"
	"net/http"
	"time"
)

func (a *API) system(w http.ResponseWriter, r *http.Request) {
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
	out, e := a.remote.System(ctx, s, key)
	if e != nil {
		remoteError(w, e)
		return
	}
	respond(w, 200, out)
}
