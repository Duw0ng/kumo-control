package httpapi

import (
	"context"
	"errors"
	"log"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/Duw0ng/kumo-control/internal/market"
	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/security"
	"github.com/Duw0ng/kumo-control/internal/store"
)

const maxAssets = 500

func assetError(w http.ResponseWriter, e error) {
	switch {
	case errors.Is(e, store.ErrNotFound):
		failCode(w, 404, "asset_not_found", "It is no longer in the list")
	case errors.Is(e, store.ErrNameTaken):
		failCode(w, 409, "asset_exists", "There is already one with that name")
	default:
		failCode(w, 503, "database_unavailable", "Could not save the change")
	}
}

func (a *API) assets(w http.ResponseWriter, r *http.Request) {
	list, e := a.db.Assets(r.Context())
	if e != nil {
		assetError(w, e)
		return
	}
	checks, e := a.db.Checks(r.Context())
	if e != nil {
		assetError(w, e)
		return
	}
	type certificate struct {
		URL     string    `json:"url"`
		Expires time.Time `json:"expires"`
	}
	certificates := []certificate{}
	for _, c := range checks {
		if c.CertExpires != nil {
			certificates = append(certificates, certificate{c.URL, *c.CertExpires})
		}
	}
	respond(w, 200, map[string]any{"assets": list, "certificates": certificates})
}

func (a *API) findAsset(w http.ResponseWriter, r *http.Request) (model.Asset, bool) {
	list, e := a.db.Assets(r.Context())
	i := slices.IndexFunc(list, func(x model.Asset) bool { return x.ID == r.PathValue("asset") })
	if e == nil && i < 0 {
		e = store.ErrNotFound
	}
	if e != nil {
		assetError(w, e)
		return model.Asset{}, false
	}
	return list[i], true
}

// saveAsset adds one, or replaces the one of the address.
func (a *API) saveAsset(w http.ResponseWriter, r *http.Request) {
	var b model.Asset
	if !decode(w, r, &b) {
		return
	}
	b.CheckedAt = nil // only the registry says so
	if !b.Valid() {
		failCode(w, 400, "invalid_asset", "Check the name, the date and the cost")
		return
	}
	action := "asset.add"
	if r.PathValue("asset") == "" {
		list, e := a.db.Assets(r.Context())
		if e != nil || len(list) >= maxAssets {
			failCode(w, 409, "asset_limit", "Too many entries")
			return
		}
		if b.ID, e = security.RandomID(); e != nil {
			failCode(w, 500, "internal_error", "Could not generate ID")
			return
		}
	} else {
		old, ok := a.findAsset(w, r)
		if !ok {
			return
		}
		action, b.ID = "asset.update", old.ID
		if old.Kind == b.Kind && old.Name == b.Name && old.RenewsOn == b.RenewsOn {
			b.CheckedAt, b.TriedAt, b.Anchor = old.CheckedAt, old.TriedAt, old.Anchor
		}
	}
	if b.ServerID != "" {
		if _, e := a.db.Get(r.Context(), b.ServerID); e != nil {
			b.ServerID = ""
		}
	}
	a.keepAsset(w, r, action, b)
}

func (a *API) keepAsset(w http.ResponseWriter, r *http.Request, action string, x model.Asset) {
	if !a.begin(w, r, action, "", x.Name) {
		return
	}
	e := a.db.SaveAsset(r.Context(), x)
	result := "ok"
	if e != nil {
		result = "failed"
	}
	if !a.finish(w, r, action, "", x.Name, result) {
		return
	}
	if e != nil {
		assetError(w, e)
		return
	}
	a.renewalAlert(r.Context(), x)
	respond(w, 200, x)
}

func (a *API) deleteAsset(w http.ResponseWriter, r *http.Request) {
	x, ok := a.findAsset(w, r)
	if !ok || !a.begin(w, r, "asset.delete", "", x.Name) {
		return
	}
	e := a.db.DeleteAsset(r.Context(), x.ID)
	result := "ok"
	if e != nil {
		result = "failed"
	}
	if !a.finish(w, r, "asset.delete", "", x.Name, result) {
		return
	}
	if e != nil {
		assetError(w, e)
		return
	}
	respond(w, 200, map[string]bool{"deleted": true})
}

// renewAsset is what the administrator presses after paying.
func (a *API) renewAsset(w http.ResponseWriter, r *http.Request) {
	x, ok := a.findAsset(w, r)
	if !ok {
		return
	}
	if x.Months == 0 || x.RenewsOn == "" {
		failCode(w, 409, "asset_once", "It has no next date")
		return
	}
	x.RenewsOn, x.CheckedAt, x.TriedAt = x.Next(), nil, nil
	a.keepAsset(w, r, "asset.renew", x)
}

// checkAsset asks the registry of a domain for its date.
func (a *API) checkAsset(w http.ResponseWriter, r *http.Request) {
	x, ok := a.findAsset(w, r)
	if !ok {
		return
	}
	if x.Kind != "domain" {
		failCode(w, 400, "invalid_asset", "Only domains have a public registry")
		return
	}
	found, e := a.registryDate(r.Context(), &x)
	if e != nil {
		assetError(w, e)
		return
	}
	if !found {
		failCode(w, 502, "registry_silent", "The registry does not publish the date, or did not answer")
		return
	}
	a.renewalAlert(r.Context(), x)
	respond(w, 200, x)
}

// registryDate stores the date the registry publishes, if it does.
func (a *API) registryDate(ctx context.Context, x *model.Asset) (bool, error) {
	name, tld, _ := strings.Cut(x.Name, ".")
	now := time.Now().UTC()
	x.TriedAt = &now
	found := false
	if list, e := a.market.Lookup(ctx, name, []string{tld}); e == nil && len(list) == 1 && list[0].State == market.Taken && list[0].Expires != "" {
		x.RenewsOn, x.CheckedAt, found = list[0].Expires, &now, true
		if at, e := time.Parse("2006-01-02", x.RenewsOn); e == nil {
			x.Anchor = at.Day()
		}
	}
	return found, a.db.SetAssetDate(ctx, *x)
}

// assetHints are domains and servers that Kumo already knows.
func (a *API) assetHints(w http.ResponseWriter, r *http.Request) {
	list, e := a.db.Assets(r.Context())
	if e != nil {
		assetError(w, e)
		return
	}
	known := map[string]bool{}
	for _, x := range list {
		known[x.Name], known[x.ServerID] = true, true
	}
	out := []model.Asset{}
	servers, _ := a.db.List(r.Context())
	for _, s := range servers {
		if !known[s.ID] && !known[s.Name] {
			out = append(out, model.Asset{Kind: "server", Name: s.Name, ServerID: s.ID, Months: 1, Notice: 7})
		}
	}
	accounts, _ := a.loadDNS(r.Context())
	for _, c := range accounts {
		zones, e := a.cloudflare(c.Token).Zones(r.Context())
		if e != nil {
			continue // the page still works without its suggestions
		}
		for _, z := range zones {
			if !known[z.Name] {
				known[z.Name] = true
				out = append(out, model.Asset{Kind: "domain", Name: z.Name, Months: 12, Notice: 30})
			}
		}
	}
	respond(w, 200, out)
}

// WatchAssets keeps dates and alerts up to date until ctx ends.
func (a *API) WatchAssets(ctx context.Context) {
	timer := time.NewTimer(time.Minute)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		a.reviewAssets(ctx, time.Now())
		timer.Reset(time.Hour)
	}
}

func (a *API) reviewAssets(ctx context.Context, now time.Time) {
	work, cancel := context.WithTimeout(ctx, 10*time.Second)
	e := a.awake(work)
	var list []model.Asset
	if e == nil {
		list, e = a.db.Assets(work)
	}
	cancel()
	if e != nil {
		return
	}
	for _, x := range list {
		if ctx.Err() != nil {
			return
		}
		work, cancel := context.WithTimeout(ctx, 30*time.Second)
		if x.Kind == "domain" && (x.TriedAt == nil || now.Sub(*x.TriedAt) > 24*time.Hour) {
			if _, e := a.registryDate(work, &x); e != nil {
				log.Print("a renewal date could not be stored")
			}
		}
		// The provider charged it: move on to the next date.
		moved := false
		for x.Auto && x.CheckedAt == nil && x.Months > 0 {
			if days, ok := x.Days(now); !ok || days >= 0 {
				break
			}
			x.RenewsOn, moved = x.Next(), true
		}
		if moved && a.db.SetAssetDate(work, x) != nil {
			log.Print("a renewal date could not be stored")
		}
		a.renewalAlert(work, x)
		cancel()
	}
}

func (a *API) renewalAlert(ctx context.Context, x model.Asset) {
	alert := model.Alert{Kind: model.AlertRenewal, Target: x.Name, Value: x.RenewsOn}
	if x.Due(time.Now()) {
		if added, e := a.db.OpenAlert(ctx, alert); e == nil && added {
			a.notifier.Send(x.Name, alert, true)
		}
		return
	}
	open, e := a.db.OpenAlerts(ctx)
	if e != nil {
		return
	}
	for _, o := range open {
		if o.Kind == alert.Kind && o.Target == x.Name && a.db.CloseAlert(ctx, o.ID) == nil {
			a.notifier.Send(x.Name, alert, false)
		}
	}
}

// silence stops messages for some hours. Alerts are still recorded.
func (a *API) silence(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Hours int `json:"hours"` // 0 ends it
	}
	if !decode(w, r, &b) {
		return
	}
	if b.Hours < 0 || b.Hours > 168 {
		failCode(w, 400, "invalid_request", "Between 0 and 168 hours")
		return
	}
	var until *time.Time
	if b.Hours > 0 {
		at := time.Now().UTC().Add(time.Duration(b.Hours) * time.Hour)
		until = &at
	}
	a.audited(w, r, "notifications.silence", "", "", func(ctx context.Context) error { return a.notifier.Silence(ctx, until) }, map[string]any{"silentUntil": until})
}
