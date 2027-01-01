package httpapi

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/security"
)

func TestSessionRestoreExpiryLogoutAndHealth(t *testing.T) {
	v, e := security.NewVault(base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if e != nil {
		t.Fatal(e)
	}
	db := &fakeStore{servers: map[string]model.Server{}}
	h := New(db, &fakeRemote{}, v, "a-long-test-password", "http://localhost:8080", false)
	now := time.Now()
	h.auth.now = func() time.Time { return now }
	req := func(method, path, body string, cookie *http.Cookie, status int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, "http://localhost:8080/api/v1"+path, strings.NewReader(body))
		r.RemoteAddr = "192.0.2.10:12345"
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "http://localhost:8080")
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s: %d != %d %s", path, w.Code, status, w.Body.String())
		}
		return w
	}
	req("GET", "/health/live", "", nil, 200)
	req("GET", "/health/ready", "", nil, 200)
	db.mu.Lock()
	db.unavailable = true
	db.mu.Unlock()
	req("GET", "/health/live", "", nil, 200)
	w := req("GET", "/health/ready", "", nil, 503)
	if !strings.Contains(w.Body.String(), "database_unavailable") {
		t.Fatal(w.Body.String())
	}
	req("GET", "/health", "", nil, 503)
	db.mu.Lock()
	db.unavailable = false
	db.mu.Unlock()
	w = req("POST", "/login", `{"password":"a-long-test-password"}`, nil, 200)
	cookie := w.Result().Cookies()[0]
	req("GET", "/session", "", cookie, 200)
	now = now.Add(9 * time.Hour)
	w = req("GET", "/servers", "", cookie, 401)
	if !strings.Contains(w.Body.String(), "session_expired") {
		t.Fatal(w.Body.String())
	}
	w = req("POST", "/logout", "{}", cookie, 200)
	if c := w.Result().Cookies()[0]; c.MaxAge != -1 {
		t.Fatal("cookie not expired")
	}
	req("POST", "/logout", "{}", nil, 200)
	db.mu.Lock()
	db.unavailable = true
	db.mu.Unlock()
	req("POST", "/logout", "{}", cookie, 200) // fail-open logout even without audit DB
	db.mu.Lock()
	db.unavailable = false
	db.mu.Unlock()
	audits, e := db.Audits(context.Background(), 0)
	if e != nil {
		t.Fatal(e)
	}
	found := false
	for _, a := range audits {
		if a.Action == "auth.login" && a.Result == "ok" && a.SourceIP == "192.0.2.10" {
			found = true
		}
	}
	if !found {
		t.Fatal("successful login/source IP not audited")
	}
}
func TestIPScopedProgressiveLimiter(t *testing.T) {
	v, e := security.NewVault(base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if e != nil {
		t.Fatal(e)
	}
	db := &fakeStore{servers: map[string]model.Server{}}
	h := New(db, &fakeRemote{}, v, "a-long-test-password", "http://localhost:8080", false)
	now := time.Now()
	h.auth.now = func() time.Time { return now }
	req := func(ip, password, xff string, status int) *httptest.ResponseRecorder {
		t.Helper()
		raw, _ := json.Marshal(map[string]string{"password": password})
		r := httptest.NewRequest("POST", "http://localhost:8080/api/v1/login", strings.NewReader(string(raw)))
		r.RemoteAddr = ip + ":1234"
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "http://localhost:8080")
		r.Header.Set("X-Forwarded-For", xff)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("got %d want %d: %s", w.Code, status, w.Body.String())
		}
		return w
	}
	for i := 0; i < 5; i++ {
		req("192.0.2.1", "wrong", "198.51.100.25", 401)
	}
	w := req("192.0.2.1", "a-long-test-password", "198.51.100.26", 429)
	if w.Header().Get("Retry-After") != "2" {
		t.Fatal(w.Header())
	}
	// Attacker on one address neither locks the other address nor spoofs XFF.
	req("192.0.2.2", "a-long-test-password", "192.0.2.1", 200)
	now = now.Add(3 * time.Second)
	req("192.0.2.1", "wrong", "", 401)
	w = req("192.0.2.1", "wrong", "", 429)
	if w.Header().Get("Retry-After") != "4" {
		t.Fatal(w.Header())
	}
	now = now.Add(5 * time.Second)
	req("192.0.2.1", "a-long-test-password", "", 200)
	audits, _ := db.Audits(context.Background(), 0)
	failed, denied, success := 0, 0, 0
	for _, a := range audits {
		if a.Action != "auth.login" {
			continue
		}
		if a.SourceIP != "192.0.2.1" && a.SourceIP != "192.0.2.2" {
			t.Fatal("spoofed audit IP")
		}
		switch a.Result {
		case "failed":
			failed++
		case "denied":
			denied++
		case "ok":
			success++
		}
	}
	if failed != 6 || denied != 2 || success != 2 {
		t.Fatalf("failed=%d denied=%d success=%d", failed, denied, success)
	}
}
func TestTrustedProxyIP(t *testing.T) {
	r := httptest.NewRequest("GET", "http://localhost/", nil)
	r.RemoteAddr = "10.0.0.2:1000"
	r.Header.Set("X-Forwarded-For", "198.51.100.1, 192.0.2.88, 10.0.0.3")
	if got := clientIP(r, nil); got != "10.0.0.2" {
		t.Fatal(got)
	}
	trust := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/24")}
	if got := clientIP(r, trust); got != "192.0.2.88" {
		t.Fatal(got)
	}
	r.Header.Set("X-Forwarded-For", "bad, 192.0.2.88")
	if got := clientIP(r, trust); got != "10.0.0.2" {
		t.Fatal(got)
	}
}

// Whoever has the password cannot guess the code from many addresses, and many
// guesses at once do not pass before the first one is counted.
func TestGuessesAreCounted(t *testing.T) {
	a := &auth{attempts: map[string]loginAttempt{}, now: time.Now}
	w := httptest.NewRecorder
	done := []func(){}
	for range maxTrying {
		d, ok := a.start(w(), "ip")
		if !ok {
			t.Fatal("refused too early")
		}
		done = append(done, d)
	}
	if _, ok := a.start(w(), "ip"); ok {
		t.Fatal("any number of guesses at once")
	}
	a.failed("ip")
	a.forgive("ip") // one of them was right: the others are still being checked
	for _, d := range done {
		d()
	}
	if _, ok := a.start(w(), "ip"); !ok || len(a.attempts) != 1 {
		t.Fatal("somebody never left")
	}
	for range 5 {
		a.failed("code user")
	}
	if _, yes := a.blocked(w(), "code user"); !yes {
		t.Fatal("the account is not protected")
	}
}

func TestOutside(t *testing.T) {
	for ip, want := range map[string]bool{"1.1.1.1": true, "2606:4700::1111": true, "127.0.0.1": false, "10.0.0.1": false, "192.168.1.1": false, "169.254.169.254": false, "100.64.0.1": false, "::1": false, "fd00::1": false, "::ffff:127.0.0.1": false, "0.0.0.0": false} {
		if outside(netip.MustParseAddr(ip)) != want {
			t.Error(ip)
		}
	}
}

func TestSafePage(t *testing.T) {
	for text, want := range map[string]bool{"https://github.com/a/b/releases/tag/v1": true, "javascript:alert(1)": false, "https://github.com.example.com/": false, "http://github.com/": false} {
		if (safePage(text) != "") != want {
			t.Error(text)
		}
	}
}
