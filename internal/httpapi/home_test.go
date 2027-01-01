package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Duw0ng/kumo-control/internal/dns"
	"github.com/Duw0ng/kumo-control/internal/model"
)

type homeData struct{}

func (homeData) Export(_ context.Context, w io.Writer) error {
	_, e := io.WriteString(w, "{\"end\":true}\n")
	return e
}
func (homeData) Import(context.Context, io.Reader, bool) error { return nil }

func TestHome(t *testing.T) {
	f := newTermFixture(t, true)
	ctx := context.Background()
	if f.api.UseHome(ctx, HomeConfig{Bundle: t.TempDir(), Web: t.TempDir(), Data: homeData{}}) != nil || f.api.awake(ctx) != nil {
		t.Fatal("asleep without reason")
	}
	const url, good = "/servers/srv/home", `{"mode":"private","host":"","password":"a-long-test-password","confirm":true}`
	f.call("POST", url, good, 403) // needs container control
	s := f.db.servers["srv"]
	s.Control = true
	f.db.servers["srv"] = s
	if out := string(f.call("GET", url, "", 200)); !strings.Contains(out, `"factor"`) {
		t.Fatal("nobody says that the second factor is missing", out)
	}
	f.call("POST", url, strings.Replace(good, `"confirm":true`, `"confirm":false`, 1), 400)
	f.call("POST", url, strings.Replace(good, "a-long", "another-long", 1), 403)
	f.call("POST", url, strings.Replace(good, "private", "open", 1), 400)
	domain := strings.Replace(good, `"private","host":""`, `"domain","host":"kumo.example.com"`, 1)
	f.call("POST", url, domain, 409)
	f.call("POST", url, strings.Replace(domain, "kumo.example.com", "not a name", 1), 400)
	f.call("POST", "/home/open", `{}`, 404)
	f.call("POST", "/home/return", `{"password":"a-long-test-password","confirm":true}`, 409)

	var j model.Job
	if json.Unmarshal(f.call("POST", url, good, 202), &j) != nil {
		t.Fatal("no job")
	}
	for range 100 {
		if now, _ := f.db.GetJob(ctx, j.ID); !now.Active() {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if h := f.api.homeState(); h == nil || !h.Away || h.Server != "srv" {
		t.Fatal(h)
	}
	if f.api.awake(ctx) == nil {
		t.Fatal("two Kumos do the same work")
	}
	f.call("POST", "/home/return", `{"password":"wrong","confirm":true}`, 403)
	f.call("POST", "/home/return", `{"password":"a-long-test-password","confirm":true}`, 409) // no folder or no data: nothing changes
	if f.api.awake(ctx) == nil {
		t.Fatal("came back without the data")
	}
	f.call("POST", "/home/return", `{"password":"a-long-test-password","confirm":true,"without":true}`, 200)
	if f.api.awake(ctx) != nil {
		t.Fatal("still asleep")
	}
}

func TestHomeRecord(t *testing.T) {
	created, existing := "", ""
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == "POST":
			b, _ := io.ReadAll(r.Body)
			created = string(b)
			io.WriteString(w, `{"success":true,"result":{"id":"r","type":"A","name":"kumo.example.com","content":"192.0.2.7","ttl":1}}`)
		case strings.HasSuffix(r.URL.Path, "/dns_records"):
			io.WriteString(w, `{"success":true,"result":[`+existing+`]}`)
		default:
			io.WriteString(w, `{"success":true,"result":[{"id":"00000000000000000000000000000001","name":"example.com","status":"active"}]}`)
		}
	}))
	defer provider.Close()
	nobody := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, `{"Status":3}`) }))
	defer nobody.Close()
	f := newTermFixture(t, true)
	f.api.dnsBase, f.api.resolver = provider.URL, dns.Resolver{URLs: []string{nobody.URL}, HTTP: nobody.Client()}
	if e := f.api.saveDNS(context.Background(), []dnsAccount{{ID: "a", Token: strings.Repeat("s", 40)}}); e != nil {
		t.Fatal(e)
	}
	var out bytes.Buffer
	existing = `{"id":"r0","type":"A","name":"kumo.example.com","content":"192.0.2.9","ttl":1}`
	f.api.pointHome(context.Background(), model.Server{ID: "srv", Host: "192.0.2.7"}, "kumo.example.com", &out)
	if created != "" || !strings.Contains(out.String(), "192.0.2.9") {
		t.Fatal("touched a record of someone", created, out.String())
	}
	existing = ""
	f.api.pointHome(context.Background(), model.Server{ID: "srv", Host: "192.0.2.7"}, "kumo.example.com", &out)
	if !strings.Contains(created, "192.0.2.7") || !strings.Contains(created, "kumo.example.com") {
		t.Fatal(created, out.String())
	}
}
