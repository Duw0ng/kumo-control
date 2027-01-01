package httpapi

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/security"
	"github.com/Duw0ng/kumo-control/internal/store"
)

func abuseFixture(t *testing.T) (*fakeStore, *API, func(ip, path, body string, c *http.Cookie) *httptest.ResponseRecorder) {
	t.Helper()
	v, e := security.NewVault(base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if e != nil {
		t.Fatal(e)
	}
	db := &fakeStore{servers: map[string]model.Server{}}
	h := New(db, &fakeRemote{}, v, "a-long-test-password", "http://localhost:8080", false)
	return db, h, func(ip, path, body string, c *http.Cookie) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "http://localhost:8080/api/v1"+path, strings.NewReader(body))
		r.RemoteAddr = ip
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "http://localhost:8080")
		if c != nil {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
}

func TestAnonymousLogoutIsNotAudited(t *testing.T) {
	db, _, post := abuseFixture(t)
	for i := 0; i < 20; i++ {
		if w := post("192.0.2.1:1", "/logout", "{}", &http.Cookie{Name: sessionCookie, Value: "forged"}); w.Code != 200 {
			t.Fatal(w.Code)
		}
	}
	if got, _ := db.Audits(context.Background(), 0); len(got) != 0 {
		t.Fatalf("anonymous caller wrote %d audit rows", len(got))
	}
	c := post("192.0.2.1:1", "/login", `{"password":"a-long-test-password"}`, nil).Result().Cookies()[0]
	post("192.0.2.1:1", "/logout", "{}", c)
	post("192.0.2.1:1", "/logout", "{}", c) // replayed cookie
	logouts := 0
	got, _ := db.Audits(context.Background(), 0)
	for _, a := range got {
		if a.Action == "auth.logout" {
			logouts++
		}
	}
	if logouts != 1 {
		t.Fatalf("logouts=%d", logouts)
	}
}

func TestAnonymousAuditIsBounded(t *testing.T) {
	db, h, post := abuseFixture(t)
	now := time.Now()
	h.auth.now = func() time.Time { return now }
	for i := 0; i < 300; i++ { // many addresses, so the per-IP limiter cannot help
		post(fmt.Sprintf("10.0.%d.%d:1", i/250, i%250+1), "/login", `{"password":"x"}`, nil)
		post("192.0.2.9:1", "/login", `{`, nil)
	}
	if got, _ := db.Audits(context.Background(), 0); len(got) != anonymousAuditPerMinute {
		t.Fatalf("rows=%d", len(got))
	}
	now = now.Add(time.Minute)
	post("192.0.2.1:1", "/login", `{"password":"x"}`, nil)
	got, _ := db.Audits(context.Background(), 0)
	found := false
	for _, a := range got {
		found = found || a.Result == "suppressed" && a.Target == "240"
	}
	if !found {
		t.Fatal("suppressed attempts were not summarized")
	}
}

func TestLimiterGroupsIPv6Prefix(t *testing.T) {
	_, h, post := abuseFixture(t)
	now := time.Now()
	h.auth.now = func() time.Time { return now }
	for i := 1; i <= 5; i++ {
		post(fmt.Sprintf("[2001:db8:1:2::%d]:1", i), "/login", `{"password":"x"}`, nil)
	}
	if w := post("[2001:db8:1:2::99]:1", "/login", `{"password":"a-long-test-password"}`, nil); w.Code != 429 {
		t.Fatal(w.Code)
	}
	if w := post("[2001:db8:1:3::1]:1", "/login", `{"password":"a-long-test-password"}`, nil); w.Code != 200 {
		t.Fatal(w.Code)
	}
}

func TestLeaseLossIsNotReady(t *testing.T) {
	db, h, _ := abuseFixture(t)
	db.pingErr = store.ErrLeaseLost
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "http://localhost:8080/api/v1/health/ready", nil))
	if w.Code != 503 || !strings.Contains(w.Body.String(), "controller_inactive") {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestIndexStyleNonce(t *testing.T) {
	root := t.TempDir()
	if e := os.WriteFile(filepath.Join(root, "index.html"), []byte("<head></head>"), 0o644); e != nil {
		t.Fatal(e)
	}
	seen := map[string]bool{}
	for i := 0; i < 2; i++ {
		w := httptest.NewRecorder()
		Static(root).ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
		_, rest, _ := strings.Cut(w.Body.String(), `content="`)
		nonce, _, _ := strings.Cut(rest, `"`)
		policy := w.Header().Get("Content-Security-Policy")
		if len(nonce) < 32 || seen[nonce] || !strings.Contains(policy, "style-src 'self' 'nonce-"+nonce+"'") || strings.Contains(policy, "unsafe") || !strings.Contains(policy, "script-src 'self';") {
			t.Fatal(nonce, policy)
		}
		seen[nonce] = true
	}
}

func TestStaticFiles(t *testing.T) {
	root := t.TempDir()
	if e := os.Mkdir(filepath.Join(root, "assets"), 0o755); e != nil {
		t.Fatal(e)
	}
	for name, body := range map[string]string{"index.html": "<head></head><p>kumo</p>", "assets/app-abc.js": "1"} {
		if e := os.WriteFile(filepath.Join(root, name), []byte(body), 0o644); e != nil {
			t.Fatal(e)
		}
	}
	h := Static(root)
	for _, tt := range []struct {
		path  string
		code  int
		cache string
	}{
		{"/", 200, "no-store"}, {"/assets/app-abc.js", 200, "public, max-age=31536000, immutable"},
		{"/assets/", 404, ""}, {"/assets", 404, ""}, {"/../secret", 404, ""}, {"/missing", 404, ""},
	} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "/", nil)
		r.URL.Path = tt.path
		h.ServeHTTP(w, r)
		if w.Code != tt.code || tt.cache != "" && w.Header().Get("Cache-Control") != tt.cache {
			t.Fatalf("%s: %d %q", tt.path, w.Code, w.Header().Get("Cache-Control"))
		}
	}
}
