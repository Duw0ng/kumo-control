package httpapi

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Duw0ng/kumo-control/internal/dns"
	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/remote"
)

func (f *fakeRemote) ComposeVersions(context.Context, model.Server, []byte, string) ([]model.ComposeVersion, error) {
	return []model.ComposeVersion{}, nil
}
func (f *fakeRemote) ComposeVersion(context.Context, model.Server, []byte, string, string) ([]model.VersionFile, error) {
	return []model.VersionFile{}, nil
}
func (f *fakeRemote) RestoreVersion(context.Context, model.Server, []byte, string, string) error {
	return remote.ErrVersionFiles
}
func (f *fakeRemote) Proxy(context.Context, model.Server, []byte) (model.Proxy, error) {
	return model.Proxy{Kind: model.ProxyNone}, nil
}
func (f *fakeRemote) Publish(_ context.Context, _ model.Server, _ []byte, site model.SiteRequest) (model.SiteResult, error) {
	if site.Host == "taken.example.com" {
		return model.SiteResult{}, remote.ErrSiteTaken
	}
	return model.SiteResult{HTTPS: "automatic"}, nil
}
func (f *fakeRemote) JoinProxy(context.Context, model.Server, []byte, string) (string, error) {
	return "app", nil
}
func (f *fakeRemote) Unpublish(context.Context, model.Server, []byte, string) error { return nil }

func TestDomains(t *testing.T) {
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+strings.Repeat("s", 40) {
			w.WriteHeader(403)
			return
		}
		io.WriteString(w, `{"success":true,"result":[{"id":"00000000000000000000000000000001","name":"example.com","status":"active"}]}`)
	}))
	defer provider.Close()
	f := newTermFixture(t, true)
	f.api.dnsBase = provider.URL
	token := strings.Repeat("s", 40)
	add := func(token, password string, want int) string {
		return string(f.call("POST", "/dns", `{"name":"","token":"`+token+`","password":"`+password+`"}`, want))
	}
	add("short", "a-long-test-password", 400)
	add(token, "wrong", 403)
	add(strings.Repeat("x", 40), "a-long-test-password", 409)
	if got := add(token, "a-long-test-password", 200); strings.Contains(got, token) || !strings.Contains(got, "example.com") {
		t.Fatal(got)
	}
	got := string(f.call("GET", "/dns", "", 200))
	if strings.Contains(got, token) || !strings.Contains(got, `"id"`) {
		t.Fatal(got)
	}
	stored, _ := f.db.Setting(context.Background(), dnsKey)
	if len(stored) == 0 || strings.Contains(string(stored), token) {
		t.Fatal("the token is not encrypted")
	}
	list, _ := f.api.loadDNS(context.Background())
	base := "/dns/" + list[0].ID
	f.call("GET", base+"/zones", "", 200)
	f.call("GET", "/dns/none/zones", "", 404)
	f.call("POST", base+"/zones/00000000000000000000000000000001/records", `{"record":{"type":"A","name":"a","content":"192.0.2.1","ttl":1}}`, 400)
	f.call("POST", base+"/zones/00000000000000000000000000000001/records", `{"confirm":true,"record":{"type":"A","name":"a","content":"no","ttl":1}}`, 400)
	f.call("DELETE", base, `{}`, 200)
	if got = string(f.call("GET", "/dns", "", 200)); strings.TrimSpace(got) != "[]" {
		t.Fatal(got)
	}
}

func TestSites(t *testing.T) {
	f := newTermFixture(t, false)
	f.call("GET", "/servers/srv/proxy", "", 403)
	f = newTermFixture(t, true)
	f.call("GET", "/servers/srv/proxy", "", 200)
	body := func(host string) string {
		return `{"host":"` + host + `","container":"web","port":80,"confirm":true}`
	}
	s := f.db.servers["srv"]
	s.Control = false
	f.db.servers["srv"] = s
	f.call("POST", "/servers/srv/sites", body("a.example.com"), 403) // also needs container control
	s.Control = true
	f.db.servers["srv"] = s
	f.call("POST", "/servers/srv/sites", `{"host":"a.example.com","port":80}`, 400)
	f.call("POST", "/servers/srv/sites", body("a b"), 400)
	f.call("POST", "/servers/srv/sites", body("taken.example.com"), 409)
	f.call("POST", "/servers/srv/sites", body("a.example.com"), 200)
	f.call("DELETE", "/servers/srv/sites/a.example.com", `{"confirm":true}`, 200)
	f.call("POST", "/servers/srv/sites/join", `{"container":"web"}`, 400)
	f.call("POST", "/servers/srv/sites/join", `{"container":"web","confirm":true}`, 200)
	f.call("POST", "/servers/srv/proxy", `{"confirm":true}`, 200)
	const versions = "/servers/srv/projects/app/versions"
	f.call("GET", versions, "", 200)
	f.call("POST", versions+"/..%2Fx", `{"confirm":true}`, 404)
	f.call("POST", versions+"/20260101T000000Z-0000000000000000", `{"confirm":true}`, 409)
}

func TestSiteCheck(t *testing.T) {
	answer := ""
	resolver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("type") == "A" {
			io.WriteString(w, answer)
			return
		}
		io.WriteString(w, `{"Status":0}`)
	}))
	defer resolver.Close()
	f := newTermFixture(t, true)
	f.api.resolver = dns.Resolver{URLs: []string{"http://127.0.0.1:1", resolver.URL}}
	answer = `{"Status":3}`
	if got := string(f.call("GET", "/site-check?host=a.example.com", "", 200)); !strings.Contains(got, `"error":"dns"`) {
		t.Fatal(got)
	}
	answer = `{"Status":0,"Answer":[{"data":"127.0.0.1"}]}`
	if got := string(f.call("GET", "/site-check?host=a.example.com", "", 200)); !strings.Contains(got, `127.0.0.1`) || !strings.Contains(got, `"ok":false`) {
		t.Fatal(got)
	}
	f.call("GET", "/site-check?host=localhost", "", 400)
}
