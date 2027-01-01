package httpapi

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/security"
)

const hookLimit = 5 << 20

var hookID = regexp.MustCompile(`^[a-f0-9]{64}$`)

func (a *API) hookSecret(id string) string { return hex.EncodeToString(a.vault.MAC("git-hook", id)) }

// hook is the only address open to anybody besides the login. It takes nothing
// from the message: a valid one only makes Kumo look at the repository now
// instead of in a few minutes.
func (a *API) hook(w http.ResponseWriter, r *http.Request) {
	unknown := func() { failCode(w, 404, "not_found", "Not found") }
	id := r.PathValue("hook")
	if !hookID.MatchString(id) {
		unknown()
		return
	}
	select {
	case a.hooks <- struct{}{}:
		defer func() { <-a.hooks }()
	default:
		failCode(w, 429, "busy", "Retry shortly")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	list, e := a.db.GitWatches(ctx)
	if e != nil {
		failCode(w, 503, "database_unavailable", "Database unavailable")
		return
	}
	found := false
	for _, x := range list {
		found = found || hmac.Equal([]byte(x.Hook), []byte(id))
	}
	if !found {
		unknown()
		return
	}
	secret := a.hookSecret(id)
	sum := hmac.New(sha256.New, []byte(secret))
	n, e := io.Copy(sum, http.MaxBytesReader(w, r.Body, hookLimit))
	if e != nil {
		failCode(w, 413, "too_large", "Message too large")
		return
	}
	given := strings.TrimPrefix(r.Header.Get("X-Hub-Signature-256"), "sha256=") // GitHub, Gitea, Forgejo
	if given == "" {
		given = r.Header.Get("X-Gitea-Signature")
	}
	good := n > 0 && hmac.Equal([]byte(given), []byte(hex.EncodeToString(sum.Sum(nil))))
	if token := r.Header.Get("X-Gitlab-Token"); given == "" && token != "" {
		good = hmac.Equal([]byte(token), []byte(secret))
	}
	if !good {
		unknown()
		return
	}
	if e = a.db.WakeGitWatch(ctx, id); e != nil {
		failCode(w, 503, "database_unavailable", "Database unavailable")
		return
	}
	select {
	case a.wake <- struct{}{}:
	default:
	}
	respond(w, 202, map[string]bool{"accepted": true})
}

// setHook creates a new address and secret, or removes them. The secret is
// shown only now; asking again makes another one.
func (a *API) setHook(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Enabled bool `json:"enabled"`
	}
	if !decode(w, r, &b) {
		return
	}
	project := r.PathValue("project")
	a.withProjects(w, r, 10*time.Second, func(ctx context.Context, s model.Server, _ []byte) (any, error) {
		action, id := "project.hook_off", ""
		if b.Enabled {
			var e error
			action = "project.hook_on"
			if id, e = security.RandomID(); e != nil {
				return nil, e
			}
		}
		if a.audit(ctx, action, s.ID, project, "ok") != nil {
			return nil, errAudit
		}
		if e := a.db.SetGitHook(ctx, s.ID, project, id); e != nil {
			return nil, e
		}
		if id == "" {
			return map[string]string{}, nil
		}
		return map[string]string{"path": "/api/v1/hooks/" + id, "secret": a.hookSecret(id)}, nil
	})
}

// copyProject makes a test copy of a project from Git.
func (a *API) copyProject(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Name    string `json:"name"`
		Branch  string `json:"branch"`
		Confirm bool   `json:"confirm"`
	}
	if !decode(w, r, &b) {
		return
	}
	if !b.Confirm {
		failCode(w, 400, "confirmation_required", "Explicit confirmation required")
		return
	}
	http.NewResponseController(w).SetWriteDeadline(time.Now().Add(2*time.Minute + 10*time.Second))
	a.withProjects(w, r, 2*time.Minute, func(ctx context.Context, s model.Server, key []byte) (any, error) {
		if a.audit(ctx, "project.copy", s.ID, b.Name, "requested") != nil {
			return nil, errAudit
		}
		out, e := a.remote.CopyProject(ctx, s, key, r.PathValue("project"), b.Name, b.Branch)
		result := "ok"
		if e != nil {
			result = "failed"
		}
		done, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
		a.audit(done, "project.copy", s.ID, b.Name, result)
		return out, e
	})
}

func (a *API) firewall(w http.ResponseWriter, r *http.Request) {
	a.withProjects(w, r, 20*time.Second, func(ctx context.Context, s model.Server, key []byte) (any, error) {
		return a.remote.Firewall(ctx, s, key)
	})
}

func (a *API) changeFirewall(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Open *struct {
			Port  string `json:"port"`
			Proto string `json:"proto"`
			From  string `json:"from"`
		} `json:"open"`
		Close   string `json:"close"` // text of the rule
		V6      bool   `json:"v6"`
		Confirm bool   `json:"confirm"`
	}
	if !decode(w, r, &b) {
		return
	}
	if !b.Confirm || (b.Open == nil) == (b.Close == "") {
		failCode(w, 400, "confirmation_required", "Explicit confirmation required")
		return
	}
	action, target := "firewall.close", b.Close
	var open *model.FirewallRule
	if b.Open != nil {
		open = &model.FirewallRule{Port: b.Open.Port, Proto: b.Open.Proto, From: b.Open.From}
		action, target = "firewall.open", b.Open.Port+"/"+b.Open.Proto+" "+b.Open.From
	}
	a.withProjects(w, r, 25*time.Second, func(ctx context.Context, s model.Server, key []byte) (any, error) {
		if !s.Control {
			return nil, errControl
		}
		if len(target) > 300 {
			target = target[:300]
		}
		if a.audit(ctx, action, s.ID, target, "requested") != nil {
			return nil, errAudit
		}
		// Closing the browser does not interrupt it halfway.
		work, cancel := context.WithTimeout(context.WithoutCancel(ctx), 24*time.Second)
		defer cancel()
		f, e := a.remote.ChangeFirewall(work, s, key, open, b.Close, b.V6)
		result := "ok"
		if e != nil {
			result = "failed"
		}
		done, stop := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer stop()
		a.audit(done, action, s.ID, target, result)
		return f, e
	})
}
