package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/Duw0ng/kumo-control/internal/market"
	"github.com/Duw0ng/kumo-control/internal/store"
)

const (
	marketKey  = "market"
	plansKey   = "market_plans"
	plansLimit = 256 * 1024
)

func (a *API) marketData(ctx context.Context) (market.Data, error) {
	d := a.market.Empty()
	raw, e := a.db.Setting(ctx, marketKey)
	if errors.Is(e, store.ErrNotFound) || e == nil && len(raw) == 0 {
		return d, nil
	}
	if e != nil {
		return d, e
	}
	var saved market.Data
	if json.Unmarshal(raw, &saved) == nil && saved.Sources != nil && len(saved.TLDs) > 0 {
		d = saved
	}
	return d, nil
}

func (a *API) getMarket(w http.ResponseWriter, r *http.Request) {
	d, e := a.marketData(r.Context())
	a.answer(w, d, e)
}

func (a *API) refreshMarket(w http.ResponseWriter, r *http.Request) {
	var b struct{}
	if !decode(w, r, &b) {
		return
	}
	old, e := a.marketData(r.Context())
	if e != nil {
		a.answer(w, nil, e)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 28*time.Second)
	defer cancel()
	d := a.market.Refresh(ctx, old)
	raw, e := json.Marshal(d)
	if e == nil {
		save, stop := context.WithTimeout(context.Background(), 5*time.Second)
		e = a.db.SetSetting(save, marketKey, raw)
		stop()
	}
	a.answer(w, d, e)
}

func (a *API) lookupDomain(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	list, e := a.market.Lookup(ctx, strings.ToLower(q.Get("name")), strings.Split(strings.ToLower(q.Get("tlds")), ","))
	if e != nil {
		failCode(w, 400, "invalid_domain", "Invalid domain name")
		return
	}
	respond(w, 200, list)
}

// Plans are the administrator's own notes: Kumo stores them as they are and
// the panel gives them meaning.
func (a *API) getMarketPlans(w http.ResponseWriter, r *http.Request) {
	raw, e := a.db.Setting(r.Context(), plansKey)
	if errors.Is(e, store.ErrNotFound) || e == nil && len(raw) == 0 {
		raw, e = []byte("{}"), nil
	}
	a.answer(w, json.RawMessage(raw), e)
}

func (a *API) setMarketPlans(w http.ResponseWriter, r *http.Request) {
	var b json.RawMessage
	if !decodeLimit(w, r, &b, plansLimit) {
		return
	}
	if !bytes.HasPrefix(bytes.TrimSpace(b), []byte("{")) {
		failCode(w, 400, "invalid_json", "Invalid JSON body")
		return
	}
	a.answer(w, map[string]bool{"saved": true}, a.db.SetSetting(r.Context(), plansKey, b))
}
