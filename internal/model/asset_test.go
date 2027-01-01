package model

import (
	"testing"
	"time"
)

func TestAssets(t *testing.T) {
	at := func(s string) time.Time { v, _ := time.Parse(day, s); return v.Add(23 * time.Hour) }
	a := Asset{Kind: "server", Name: " VPS ", Cost: 5, Currency: "usd", Months: 1, RenewsOn: "2026-01-31", Notice: 7}
	if !a.Valid() || a.Name != "VPS" || a.Currency != "USD" || a.Anchor != 31 {
		t.Fatalf("%+v", a)
	}
	for _, want := range []string{"2026-02-28", "2026-03-31", "2026-04-30", "2026-05-31"} { // the day comes back
		if a.RenewsOn = a.Next(); a.RenewsOn != want {
			t.Fatal(a.RenewsOn, want)
		}
	}
	a.RenewsOn = "2026-12-31"
	a.Months = 14
	if a.Next() != "2028-02-29" {
		t.Fatal(a.Next())
	}
	for now, due := range map[string]bool{"2026-12-23": false, "2026-12-24": true, "2027-01-05": true} {
		if a.Due(at(now)) != due {
			t.Error(now)
		}
	}
	a.Auto = true
	if a.Due(at("2027-01-05")) {
		t.Error("renews by itself")
	}
	seen := at("2026-12-30")
	a.CheckedAt = &seen
	if !a.Due(at("2026-12-29")) || a.Due(at("2026-12-20")) {
		t.Error("the registry still says it expires")
	}
	for _, bad := range []Asset{{Kind: "domain", Name: "sin punto", Notice: 1}, {Kind: "domain", Name: "a..com", Notice: 1}, {Kind: "x", Name: "a", Notice: 1}, {Kind: "other", Name: "a", Notice: 0}, {Kind: "other", Name: "a", Notice: 1, URL: "javascript:x"}, {Kind: "other", Name: "a", Notice: 1, Cost: 1}, {Kind: "other", Name: "a", Notice: 1, RenewsOn: "31/12/2026"}} {
		if bad.Valid() {
			t.Errorf("accepted %+v", bad)
		}
	}
}
