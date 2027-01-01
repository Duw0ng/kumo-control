package market

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Shapes and values copied from the real services on 30 and 31 December 2026.
var answers = map[string]string{
	"/vultr":   `{"plans":[{"id":"vc2-1c-0.5gb-free","vcpu_count":1,"ram":512,"disk":10,"disk_count":1,"bandwidth":0,"monthly_cost":0,"type":"vc2","locations":["sea"]},{"id":"vc2-1c-0.5gb-v6","vcpu_count":1,"ram":512,"disk":10,"disk_count":1,"bandwidth":512,"monthly_cost":2.5,"type":"vc2","locations":["ewr","atl"]},{"id":"vcg-x","vcpu_count":1,"ram":512,"monthly_cost":90,"type":"vcg"}],"meta":{"total":3}}`,
	"/linode":  `{"data":[{"id":"g6-nanode-1","label":"Nanode 1GB","class":"nanode","price":{"hourly":0.0075,"monthly":5.0},"memory":1024,"disk":25600,"transfer":1000,"vcpus":1,"gpus":0},{"label":"GPU","class":"gpu","price":{"monthly":900},"gpus":1}],"page":1,"pages":1,"results":2}`,
	"/ovh":     `{"catalogId":9816,"locale":{"currencyCode":"EUR","subsidiary":"FR","taxRate":20},"plans":[{"planCode":"vps-2027-model1","invoiceName":"VPS-1 2027","pricings":[{"capacities":["installation"],"commitment":0,"interval":0,"intervalUnit":"none","mode":"default","price":0},{"capacities":["renew"],"commitment":12,"interval":1,"intervalUnit":"month","mode":"degressivity12","price":381000000},{"capacities":["renew"],"commitment":0,"interval":1,"intervalUnit":"month","mode":"default","phase":1,"price":449000000,"tax":89800000}],"blobs":{"commercial":{"brick":"VPS Model 1"}}},{"planCode":"vps-2025-model1","invoiceName":"VPS-1 2026","pricings":[{"capacities":["renew"],"commitment":0,"interval":1,"intervalUnit":"month","mode":"default","price":649000000}]}]}`,
	"/porkbun": `{"status":"SUCCESS","pricing":{"de":{"registration":"2.90","renewal":"4.07","transfer":"5.10","coupons":{}},"cars":{"registration":"2,060.12","renewal":"2,060.12","transfer":"2,060.12"},"bad":{"registration":"x","renewal":"1"}}}`,
	"/rates":   `{"result":"success","base_code":"USD","rates":{"USD":1,"ARS":1629.9718,"EUR":0.938888,"JPY":162.679489}}`,
	"/iana":    "# Version 2026123100, Last Updated\nAR\nXN--P1AI\n" + strings.ToUpper(knownTLDs),
}

func service(t *testing.T, handler http.HandlerFunc) *Service {
	server := httptest.NewTLSServer(handler)
	t.Cleanup(server.Close)
	s := New()
	s.Client.Transport = server.Client().Transport
	s.fetchers = nil
	for _, f := range fetchers {
		s.fetchers = append(s.fetchers, fetcher{f.name, server.URL + "/" + f.name, f.read})
	}
	s.rdapURL = server.URL + "/dns.json"
	return s
}

func TestRefresh(t *testing.T) {
	broken := ""
	s := service(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == broken {
			w.Write([]byte("<html>maintenance"))
			return
		}
		w.Write([]byte(answers[r.URL.Path]))
	})
	d := s.Refresh(context.Background(), s.Empty())
	for name, x := range d.Sources {
		if x.Error != "" || x.FetchedAt == nil {
			t.Error(name, x)
		}
	}
	got := map[string]Plan{}
	for _, p := range d.Plans {
		got[p.Name] = p
	}
	if len(got) != 3 || got["vc2-1c-0.5gb-v6"].Amount != 2.5 || got["vc2-1c-0.5gb-v6"].Memory != 0.5 || got["Nanode 1GB"].Disk != 25 || got["VPS-1 2027"].Amount != 4.49 || got["VPS-1 2027"].CPU != 0 {
		t.Fatalf("%+v", got)
	}
	if len(d.Domains) != 2 || d.Domains["cars"].Renewal != 2060.12 || d.Domains["de"].Registration != 2.9 || d.Rates["ARS"] < 1600 || len(d.TLDs) < 1400 {
		t.Fatal(d.Domains, len(d.TLDs))
	}
	// A source that fails keeps its data and its old date.
	broken = "/vultr"
	next := s.Refresh(context.Background(), d)
	if next.Sources["vultr"].Error != "format" || !next.Sources["vultr"].FetchedAt.Equal(*d.Sources["vultr"].FetchedAt) || len(next.Plans) != 3 || next.Sources["linode"].Error != "" {
		t.Fatalf("%+v", next.Sources)
	}
}

func TestLookup(t *testing.T) {
	var base string
	s := service(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/dns.json":
			w.Write([]byte(`{"services":[[["com","ar"],["http://insecure/","` + base + `/r/"]],[["dev"],["http://only-insecure/"]],[["io"],["` + base + `/broken"]]]}`))
		case "/r/domain/kumo.com":
			w.Write([]byte(`{"objectClassName":"domain","events":[{"eventAction":"expiration","eventDate":"2027-05-01T10:00:00Z"}]}`))
		case "/broken/domain/kumo.io":
			w.WriteHeader(500)
		default:
			w.WriteHeader(404)
		}
	})
	base = strings.TrimSuffix(s.rdapURL, "/dns.json")
	list, e := s.Lookup(context.Background(), "kumo", []string{"com", "com.ar", "dev", "io", "pl"})
	got := ""
	for _, x := range list {
		got += x.Domain + "=" + x.State + x.Expires + " "
	}
	if e != nil || got != "kumo.com=taken2027-05-01 kumo.com.ar=free kumo.dev=unknown kumo.io=unknown kumo.pl=unknown " {
		t.Fatal(got, e)
	}
	for _, bad := range []string{"", "-a", "a.b", "a/b", "ñ", strings.Repeat("a", 64)} {
		if _, e := s.Lookup(context.Background(), bad, []string{"com"}); e == nil {
			t.Error(bad)
		}
	}
	if _, e := s.Lookup(context.Background(), "a", []string{"com/../x"}); e == nil {
		t.Error("path accepted")
	}
}
