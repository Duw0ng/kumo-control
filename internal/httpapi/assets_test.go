package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/store"
)

func (f *fakeStore) Assets(context.Context) ([]model.Asset, error) {
	return append([]model.Asset{}, f.assetList...), nil
}
func (f *fakeStore) SaveAsset(_ context.Context, a model.Asset) error {
	for i, x := range f.assetList {
		if x.Name == a.Name && x.ID != a.ID {
			return store.ErrNameTaken
		}
		if x.ID == a.ID {
			f.assetList[i] = a
			return nil
		}
	}
	f.assetList = append(f.assetList, a)
	return nil
}
func (f *fakeStore) SetAssetDate(ctx context.Context, a model.Asset) error {
	return f.SaveAsset(ctx, a)
}
func (f *fakeStore) DeleteAsset(_ context.Context, id string) error {
	for i, x := range f.assetList {
		if x.ID == id {
			f.assetList = append(f.assetList[:i], f.assetList[i+1:]...)
			return nil
		}
	}
	return store.ErrNotFound
}

type registry func(*http.Request) string

func (f registry) RoundTrip(r *http.Request) (*http.Response, error) {
	body := f(r)
	status := 200
	if body == "" {
		status, body = 503, "{}"
	}
	return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
}

func TestRenewals(t *testing.T) {
	p := newPeople(t)
	date := func(days int) string { return time.Now().UTC().AddDate(0, 0, days).Format("2006-01-02") }
	expires := date(10)
	p.api.market.Client = &http.Client{Transport: registry(func(r *http.Request) string {
		if r.URL.Host == "data.iana.org" {
			return `{"services":[[["com"],["https://rdap.example/"]]]}`
		}
		if expires == "" {
			return ""
		}
		return `{"objectClassName":"domain","events":[{"eventAction":"expiration","eventDate":"` + expires + `T00:00:00Z"}]}`
	})}
	add := func(body string, status int, code string) string {
		t.Helper()
		id, _ := p.want(p.owner, "POST", "/assets", body, status, code)["id"].(string)
		return id
	}
	add(`{"kind":"domain","name":"no valido","notice":30}`, 400, "invalid_asset")
	domain := add(`{"kind":"domain","name":"Ejemplo.com","notice":30,"months":12}`, 200, "")
	add(`{"kind":"domain","name":"ejemplo.com","notice":30}`, 409, "asset_exists")
	open := func() (names []string) {
		for _, a := range p.db.git.alerts {
			names = append(names, a.Target+" "+a.Value)
		}
		return
	}
	if len(open()) != 0 {
		t.Fatal("an unknown date is not a warning")
	}
	p.api.reviewAssets(context.Background(), time.Now())
	if got := open(); len(got) != 1 || got[0] != "ejemplo.com "+expires {
		t.Fatal(got)
	}
	// Renewed at the registrar: the registry says so and the alert closes.
	expires = date(375)
	out := p.want(p.owner, "POST", "/assets/"+domain+"/check", `{}`, 200, "")
	if out["renewsOn"] != expires || out["checkedAt"] == nil || len(open()) != 0 {
		t.Fatal(out, open())
	}
	expires = ""
	p.want(p.owner, "POST", "/assets/"+domain+"/check", `{}`, 502, "registry_silent")
	if p.db.assetList[0].RenewsOn != date(375) {
		t.Fatal("a silent registry erased the date")
	}
	p.want(p.owner, "DELETE", "/assets/"+domain, `{}`, 200, "")

	vps := add(`{"kind":"server","name":"vps","cost":5,"currency":"usd","months":1,"renewsOn":"`+date(2)+`","notice":7}`, 200, "")
	if len(open()) != 1 {
		t.Fatal("no warning")
	}
	p.want(p.owner, "POST", "/assets/"+vps+"/renew", `{}`, 200, "")
	if len(open()) != 0 {
		t.Fatal(open())
	}
	// Renews by itself: old dates move on without bothering anybody.
	p.want(p.owner, "PUT", "/assets/"+vps, `{"kind":"server","name":"vps","months":1,"renewsOn":"`+date(-70)+`","notice":7,"auto":true}`, 200, "")
	p.api.reviewAssets(context.Background(), time.Now())
	if days, _ := p.db.assetList[0].Days(time.Now()); days < 0 || days > 31 || len(open()) != 0 {
		t.Fatal(days, open())
	}
	once := add(`{"kind":"other","name":"licencia","notice":7}`, 200, "")
	p.want(p.owner, "POST", "/assets/"+once+"/renew", `{}`, 409, "asset_once")

	var hints []model.Asset
	json.Unmarshal(p.do(p.owner, "GET", "/assets/hints", "").Body.Bytes(), &hints)
	if len(hints) != 2 || hints[0].ServerID == "" {
		t.Fatal(hints)
	}
	p.want(p.owner, "PUT", "/notifications/silence", `{"hours":200}`, 400, "invalid_request")
	p.want(p.owner, "PUT", "/notifications/silence", `{"hours":8}`, 200, "")
	if !bytes.HasPrefix(p.db.settings["notify.silence"], []byte("20")) {
		t.Fatal(string(p.db.settings["notify.silence"]))
	}
}
