package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
)

func (a *API) certificates(w http.ResponseWriter, r *http.Request) {
	a.withProjects(w, r, 27*time.Second, func(ctx context.Context, s model.Server, key []byte) (any, error) {
		return a.remote.Certificates(ctx, s, key)
	})
}

func (a *API) linuxUsers(w http.ResponseWriter, r *http.Request) {
	a.withProjects(w, r, 20*time.Second, func(ctx context.Context, s model.Server, key []byte) (any, error) {
		return a.remote.LinuxUsers(ctx, s, key)
	})
}

func (a *API) changeLinuxUser(w http.ResponseWriter, r *http.Request) {
	var b struct {
		model.LinuxChange
		Confirm bool `json:"confirm"`
	}
	if !decode(w, r, &b) {
		return
	}
	if !b.Confirm || len(b.Name) > 40 || len(b.Key) > 10000 {
		failCode(w, 400, "confirmation_required", "Explicit confirmation required")
		return
	}
	switch b.Action {
	case "create", "delete", "lock", "unlock", "key", "unkey":
	default:
		failCode(w, 400, "invalid_request", "Unknown action")
		return
	}
	target := b.Name
	if b.Action == "unkey" && len(b.Key) < 100 {
		target += " " + b.Key
	}
	if b.Action == "create" && b.Admin {
		target += " (admin)"
	}
	a.withProjects(w, r, 27*time.Second, func(ctx context.Context, s model.Server, key []byte) (any, error) {
		if !s.Control {
			return nil, errControl
		}
		var out []model.LinuxUser
		e := a.noted(ctx, "linux."+b.Action, s.ID, target, func(ctx context.Context) (e error) {
			out, e = a.remote.ChangeLinuxUser(ctx, s, key, b.LinuxChange)
			return e
		})
		return out, e
	})
}

func (a *API) enableFirewall(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Ports []struct {
			Port  string `json:"port"`
			Proto string `json:"proto"`
		} `json:"ports"`
		Confirm bool `json:"confirm"`
	}
	if !decode(w, r, &b) {
		return
	}
	if !b.Confirm {
		failCode(w, 400, "confirmation_required", "Explicit confirmation required")
		return
	}
	ports, target := []model.FirewallRule{}, "ssh"
	for _, p := range b.Ports {
		ports = append(ports, model.FirewallRule{Port: p.Port, Proto: p.Proto})
		if len(target) < 250 {
			target += " " + p.Port + "/" + p.Proto
		}
	}
	http.NewResponseController(w).SetWriteDeadline(time.Now().Add(100 * time.Second))
	a.withProjects(w, r, 90*time.Second, func(ctx context.Context, s model.Server, key []byte) (any, error) {
		if !s.Control {
			return nil, errControl
		}
		var out model.Firewall
		e := a.noted(ctx, "firewall.enable", s.ID, target, func(ctx context.Context) (e error) {
			out, e = a.remote.EnableFirewall(ctx, s, key, ports)
			return e
		})
		return out, e
	})
}
