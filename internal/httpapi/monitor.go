package httpapi

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/monitor"
	"github.com/Duw0ng/kumo-control/internal/security"
	"github.com/Duw0ng/kumo-control/internal/store"
)

func (a *API) setMonitor(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Enabled *bool `json:"enabled"`
		Confirm bool  `json:"confirm"`
	}
	if !decode(w, r, &b) {
		return
	}
	if b.Enabled == nil || !b.Confirm {
		failCode(w, 400, "confirmation_required", "Explicit confirmation required")
		return
	}
	s, ok := a.get(w, r)
	if !ok {
		return
	}
	action := "server.monitor.disable"
	if *b.Enabled {
		action = "server.monitor.enable"
	}
	a.audited(w, r, action, s.ID, "", func(ctx context.Context) error { return a.db.SetMonitor(ctx, s.ID, *b.Enabled) }, map[string]bool{"monitor": *b.Enabled})
}

// audited records the intent, performs a local change and records its result.
func (a *API) audited(w http.ResponseWriter, r *http.Request, action, server, target string, change func(context.Context) error, answer any) {
	if !a.begin(w, r, action, server, target) {
		return
	}
	e := change(r.Context())
	result := "ok"
	if e != nil {
		result = "failed"
	}
	if !a.finish(w, r, action, server, target, result) {
		return
	}
	switch {
	case errors.Is(e, store.ErrLimit):
		failCode(w, 409, "check_limit", "Already added, or the limit was reached")
	case errors.Is(e, store.ErrNotFound):
		failCode(w, 404, "not_found", "Not found")
	case e != nil:
		failCode(w, 500, "monitor_failed", "Could not save the change")
	default:
		respond(w, 200, answer)
	}
}

var ranges = map[string]struct {
	span     time.Duration
	interval int
}{"1h": {time.Hour, 60}, "24h": {24 * time.Hour, 600}, "7d": {7 * 24 * time.Hour, 3600}}

func (a *API) history(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	chosen, ok := ranges[q.Get("range")]
	if !ok || len(q.Get("container")) > 300 {
		failCode(w, 400, "invalid_range", "Unknown range")
		return
	}
	s, ok := a.get(w, r)
	if !ok {
		return
	}
	h, e := a.db.History(r.Context(), s.ID, q.Get("container"), chosen.span, chosen.interval)
	a.answer(w, h, e)
}
func (a *API) answer(w http.ResponseWriter, v any, e error) {
	if e != nil {
		failCode(w, 500, "monitor_failed", "Could not read monitoring data")
		return
	}
	respond(w, 200, v)
}
func (a *API) alerts(w http.ResponseWriter, r *http.Request) {
	list, e := a.db.Alerts(r.Context())
	if u := who(r.Context()); !u.Admin {
		list = slices.DeleteFunc(list, func(x model.Alert) bool { return u.Level(x.ServerID) < model.LevelView })
	}
	a.answer(w, list, e)
}
func (a *API) checks(w http.ResponseWriter, r *http.Request) {
	if !who(r.Context()).Admin {
		respond(w, 200, []model.WebCheck{})
		return
	}
	list, e := a.db.Checks(r.Context())
	a.answer(w, list, e)
}
func (a *API) addCheck(w http.ResponseWriter, r *http.Request) {
	var b struct {
		URL string `json:"url"`
	}
	if !decode(w, r, &b) {
		return
	}
	if !monitor.ValidURL(b.URL) {
		failCode(w, 400, "invalid_url", "Use a complete http or https address without credentials")
		return
	}
	id, e := security.RandomID()
	if e != nil {
		failCode(w, 500, "internal_error", "Could not generate ID")
		return
	}
	c := model.WebCheck{ID: id, URL: b.URL}
	a.audited(w, r, "check.add", "", b.URL, func(ctx context.Context) error { return a.db.AddCheck(ctx, c) }, c)
}
func (a *API) deleteCheck(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("check")
	a.audited(w, r, "check.delete", "", id, func(ctx context.Context) error { return a.db.DeleteCheck(ctx, id) }, map[string]bool{"deleted": true})
}

// notifications never returns the address, only whether there is one.
func (a *API) notifications(w http.ResponseWriter, r *http.Request) {
	if !who(r.Context()).Admin {
		respond(w, 200, map[string]any{"discord": false, "telegram": "", "mail": ""})
		return
	}
	c, e := a.notifier.Load(r.Context())
	bot, be := a.notifier.LoadTelegram(r.Context())
	name := ""
	if bot != nil {
		name = bot.Name
	}
	if e == nil {
		e = be
	}
	post, pe := a.notifier.LoadMail(r.Context())
	to := ""
	if post != nil {
		to = strings.Join(post.To, ", ")
	}
	if e == nil {
		e = pe
	}
	until, se := a.notifier.Silent(r.Context())
	if e == nil {
		e = se
	}
	a.answer(w, map[string]any{"discord": c != nil, "telegram": name, "mail": to, "silentUntil": until}, e)
}
func (a *API) setNotifications(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Discord string `json:"discord"` // empty removes it
		Lang    string `json:"lang"`
	}
	if !decode(w, r, &b) {
		return
	}
	b.Lang = monitor.Language(b.Lang)
	if b.Discord == "" {
		a.audited(w, r, "notifications.disable", "", "discord", func(ctx context.Context) error { return a.notifier.Save(ctx, nil) }, map[string]bool{"discord": false})
		return
	}
	if !monitor.ValidDiscord(b.Discord) {
		failCode(w, 400, "invalid_webhook", "Not a Discord webhook address")
		return
	}
	a.audited(w, r, "notifications.enable", "", "discord", func(ctx context.Context) error {
		return a.notifier.Save(ctx, &monitor.Discord{URL: b.Discord, Lang: b.Lang})
	}, map[string]bool{"discord": true})
}
func (a *API) testNotification(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("channel") == "telegram" {
		a.testTelegram(w, r)
		return
	}
	if r.URL.Query().Get("channel") == "mail" {
		a.testMail(w, r)
		return
	}
	c, e := a.notifier.Load(r.Context())
	if e != nil || c == nil {
		failCode(w, 409, "webhook_missing", "Save a webhook first")
		return
	}
	if e = a.notifier.Post(r.Context(), *c, monitor.Hello(c.Lang)); e != nil {
		failCode(w, 502, "webhook_failed", "Discord did not accept the message")
		return
	}
	respond(w, 200, map[string]bool{"sent": true})
}

// Monitor returns the background service; the caller decides when it runs.
func (a *API) Monitor(db monitor.Store) *monitor.Service {
	return &monitor.Service{Store: restingStore{db, a.awake}, Remote: a.remote, Vault: a.vault, Notifier: a.notifier}
}
