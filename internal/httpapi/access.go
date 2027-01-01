package httpapi

import (
	"context"
	"errors"
	"net/http"

	"github.com/Duw0ng/kumo-control/internal/model"
)

type accountKey struct{}
type levelKey struct{}

// who is the account of a request. Without one it is an account that may do
// nothing.
func who(ctx context.Context) model.User {
	u, _ := ctx.Value(accountKey{}).(model.User)
	return u
}

// actor is the name written in the audit.
func actor(ctx context.Context) string {
	if u := who(ctx); u.Name != "" {
		return u.Name
	}
	return "system"
}

// required is the level that the route of this request asks for.
func required(r *http.Request) model.Level {
	l, _ := r.Context().Value(levelKey{}).(model.Level)
	return l
}

var levels = map[need]model.Level{viewer: model.LevelView, operator: model.LevelOperate, manager: model.LevelManage}

// require is the only door to every handler.
func (a *API) require(x route) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, e := a.auth.identify(r)
		switch {
		case errors.Is(e, errNoSession):
			failCode(w, 401, "session_expired", "Authentication required")
			return
		case e != nil: // not 401: the session may be perfectly good
			failCode(w, 503, "database_unavailable", "Database unavailable")
			return
		case u.MustChange && !x.temporary:
			failCode(w, 403, "password_change_required", "Choose your own password first")
			return
		}
		level := levels[x.need]
		r = r.WithContext(context.WithValue(context.WithValue(r.Context(), accountKey{}, u), levelKey{}, level))
		server := r.PathValue("id")
		switch {
		case x.need == signedIn:
		case x.need == adminOnly:
			if !u.Admin {
				a.denied(r, server)
				failCode(w, 403, "admin_only", "Only an administrator can do this")
				return
			}
		case server == "" || level == model.LevelNone:
			failCode(w, 403, "admin_only", "Only an administrator can do this") // a route declared wrongly stays closed
			return
		case u.Admin:
		case u.Level(server) == model.LevelNone: // the same answer as for a server that does not exist
			failCode(w, 404, "server_not_found", "Server not found")
			return
		case u.Level(server) < level:
			a.denied(r, server)
			failCode(w, 403, "level_required", "Your account may not do this on this server")
			return
		}
		if a.onTrial() && x.method != http.MethodGet {
			failCode(w, 503, "maintenance", errMaintenance.Error())
			return
		}
		if changes(x) {
			if !a.barrier.enter() {
				failCode(w, 503, "maintenance", errMaintenance.Error())
				return
			}
			defer a.barrier.leave()
		}
		x.run(w, r)
	}
}

// denied leaves a trace of attempts to change something without permission,
// within the budget that keeps anybody from flooding the audit.
func (a *API) denied(r *http.Request, server string) {
	if r.Method == http.MethodGet {
		return
	}
	a.auth.mu.Lock()
	allowed, _ := a.auth.budget.take(a.auth.now())
	a.auth.mu.Unlock()
	if allowed {
		_ = a.audit(r.Context(), "access.denied", server, r.Method+" "+shorten(r.URL.Path, 200), "denied")
	}
}

// gate checks again, during a long connection, what allowed opening it. A short
// failure of the database does not end the connection.
func (a *API) gate(r *http.Request) func() error {
	server, level, misses := r.PathValue("id"), required(r), 0
	return func() error {
		u, e := a.auth.identify(r)
		switch {
		case errors.Is(e, errNoSession):
			return errTermSession
		case e != nil:
			if misses++; misses >= 3 {
				return errTermSession
			}
			return nil
		case u.Level(server) < level:
			return errTermRevoked
		}
		misses = 0
		return nil
	}
}

// visible leaves only the servers of an account, with the permissions of each
// one reduced to what the account may use.
func visible(u model.User, list []model.Server) []model.Server {
	out := []model.Server{}
	for _, s := range list {
		level := u.Level(s.ID)
		if level == model.LevelNone {
			continue
		}
		s.Level = level.String()
		s.Control = s.Control && level >= model.LevelOperate
		s.Terminal = s.Terminal && level >= model.LevelManage
		s.Backup = s.Backup && level >= model.LevelManage
		out = append(out, s)
	}
	return out
}
