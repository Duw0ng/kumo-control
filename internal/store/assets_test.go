package store

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/security"
)

func TestAssetRecords(t *testing.T) {
	url := os.Getenv("KUMO_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("KUMO_TEST_DATABASE_URL not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, e := Open(ctx, url)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	id, _ := security.RandomID()
	get := func() *model.Asset {
		list, e := db.Assets(ctx)
		must(e)
		for _, a := range list {
			if a.ID == id {
				return &a
			}
		}
		return nil
	}
	a := model.Asset{ID: id, Kind: "server", Name: "n" + id[:20], Cost: 4.99, Currency: "EUR", Months: 1, RenewsOn: "2027-01-31", Notice: 7, Anchor: 31}
	must(db.SaveAsset(ctx, a))
	if got := get(); got == nil || *got != a {
		t.Fatalf("%+v", got)
	}
	if e = db.SaveAsset(ctx, model.Asset{ID: "z" + id, Kind: "other", Name: a.Name}); !errors.Is(e, ErrNameTaken) {
		t.Fatal(e)
	}
	alerts := func() (n int) {
		list, _ := db.OpenAlerts(ctx)
		for _, x := range list {
			if x.Target == a.Name {
				n++
			}
		}
		return
	}
	_, e = db.OpenAlert(ctx, model.Alert{Kind: model.AlertRenewal, Target: a.Name})
	must(e)
	stale := a
	b := a
	b.Name, b.RenewsOn = "m"+id[:20], ""
	must(db.SaveAsset(ctx, b))
	if alerts() != 0 {
		t.Fatal("the alert of the old name stayed open")
	}
	stale.RenewsOn = "2030-01-01" // an answer about the old name arrives late
	must(db.SetAssetDate(ctx, stale))
	if got := get(); got.RenewsOn != "" || got.Name != b.Name {
		t.Fatalf("%+v", got)
	}
	must(db.DeleteAsset(ctx, id))
	if e = db.DeleteAsset(ctx, id); !errors.Is(e, ErrNotFound) || get() != nil {
		t.Fatal(e)
	}
}
