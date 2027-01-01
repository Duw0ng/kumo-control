package httpapi

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"log"
	"math"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/security"
	"github.com/Duw0ng/kumo-control/internal/store"
)

const sessionCookie = "kumo_session"
const maxLoginPeers = 4096

type loginAttempt struct {
	failures           int
	last, blockedUntil time.Time
	denialAudited      bool // one audit row per blocked window, not per request
	trying             int  // being checked now
}
type auth struct {
	mu       sync.Mutex
	password [32]byte
	vault    *security.Vault
	secure   bool
	attempts map[string]loginAttempt
	db       store.Store
	trusted  []netip.Prefix
	now      func() time.Time
	budget   auditBudget
}

// Unauthenticated callers must not be able to flood the audit trail. Rows they
// can trigger share a small budget; the excess is counted and summarized.
const anonymousAuditPerMinute = 60

type auditBudget struct {
	window           time.Time
	used, suppressed int
}

// take reports whether one more anonymous row may be written, and how many
// were suppressed in the window that just ended.
func (b *auditBudget) take(now time.Time) (allowed bool, suppressed int) {
	if now.Sub(b.window) >= time.Minute {
		suppressed = b.suppressed
		*b = auditBudget{window: now}
	}
	if b.used >= anonymousAuditPerMinute {
		b.suppressed++
		return false, suppressed
	}
	b.used++
	return true, suppressed
}

// limiterKey groups IPv6 clients by /64: rotating addresses inside one
// customer prefix is trivial and must not reset the limiter.
func limiterKey(ip string) string {
	addr, e := netip.ParseAddr(ip)
	if e != nil || addr.Is4() {
		return ip
	}
	prefix, e := addr.Prefix(64)
	if e != nil {
		return ip
	}
	return prefix.String()
}

func newAuth(password string, vault *security.Vault, secure bool, db store.Store, trusted []netip.Prefix) *auth {
	return &auth{password: sha256.Sum256([]byte(password)), vault: vault, secure: secure, attempts: map[string]loginAttempt{}, db: db, trusted: trusted, now: time.Now}
}
func trustedIP(ip netip.Addr, prefixes []netip.Prefix) bool {
	for _, p := range prefixes {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}

// X-Forwarded-For is ignored by default. If the direct peer is explicitly
// trusted, walk the chain from right to left until the first untrusted hop.
// Invalid chains fall back to the direct peer; never trust X-Real-IP.
func clientIP(r *http.Request, trusted []netip.Prefix) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	peer, err := netip.ParseAddr(host)
	if err != nil {
		return "unknown"
	}
	peer = peer.Unmap()
	if !trustedIP(peer, trusted) {
		return peer.String()
	}
	raw := strings.Join(r.Header.Values("X-Forwarded-For"), ",")
	if len(raw) > 2048 || strings.TrimSpace(raw) == "" {
		return peer.String()
	}
	parts := strings.Split(raw, ",")
	if len(parts) > 32 {
		return peer.String()
	}
	ips := make([]netip.Addr, 0, len(parts))
	for _, part := range parts {
		v, e := netip.ParseAddr(strings.TrimSpace(part))
		if e != nil {
			return peer.String()
		}
		ips = append(ips, v.Unmap())
	}
	for i := len(ips) - 1; i >= 0; i-- {
		if !trustedIP(ips[i], trusted) {
			return ips[i].String()
		}
	}
	return ips[0].String()
}
func (a *auth) access(r *http.Request, actor, ip, action, result string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 2*time.Second)
	defer cancel()
	e := a.db.Audit(ctx, model.Audit{Actor: actor, Action: action, SourceIP: ip, Result: result})
	if e != nil {
		log.Print("access audit unavailable")
	}
	return e
}

// accessAnonymous audits an event caused by an unauthenticated caller.
func (a *auth) accessAnonymous(r *http.Request, ip, result string) {
	a.mu.Lock()
	allowed, suppressed := a.budget.take(a.now())
	a.mu.Unlock()
	if suppressed > 0 {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 2*time.Second)
		_ = a.db.Audit(ctx, model.Audit{Actor: "system", Action: "auth.login", Target: strconv.Itoa(suppressed), Result: "suppressed"})
		cancel()
	}
	if allowed {
		_ = a.access(r, "anonymous", ip, "auth.login", result)
	}
}
func (a *auth) prune(now time.Time) {
	for ip, entry := range a.attempts {
		if now.Sub(entry.last) > 10*time.Minute {
			delete(a.attempts, ip)
		}
	}
}
func (a *auth) rememberFailure(ip string, now time.Time) {
	entry, exists := a.attempts[ip]
	if !exists && len(a.attempts) >= maxLoginPeers {
		var oldest string
		var seen time.Time
		for key, e := range a.attempts {
			if oldest == "" || e.last.Before(seen) {
				oldest = key
				seen = e.last
			}
		}
		delete(a.attempts, oldest)
	}
	entry.failures++
	if entry.failures > 10 {
		entry.failures = 10
	}
	entry.last = now
	if entry.failures >= 5 {
		delay := time.Duration(1<<uint(entry.failures-4)) * time.Second
		if delay > time.Minute {
			delay = time.Minute
		}
		entry.blockedUntil = now.Add(delay)
		entry.denialAudited = false
	}
	a.attempts[ip] = entry
}

// blocked answers the request when this address failed too many times.
func (a *auth) blocked(w http.ResponseWriter, key string) (first, yes bool) {
	now := a.now()
	a.mu.Lock()
	a.prune(now)
	entry := a.attempts[key]
	if yes = now.Before(entry.blockedUntil); yes {
		first = !entry.denialAudited
		entry.denialAudited = true
		a.attempts[key] = entry
	}
	a.mu.Unlock()
	if yes {
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(entry.blockedUntil.Sub(now).Seconds()))))
		failCode(w, 429, "login_rate_limited", "Too many login attempts from this address")
	}
	return
}

// maxTrying keeps anybody from sending many guesses at once, before the first
// one is counted.
const maxTrying = 4

func (a *auth) start(w http.ResponseWriter, key string) (done func(), ok bool) {
	a.mu.Lock()
	entry := a.attempts[key]
	if ok = entry.trying < maxTrying; ok {
		entry.trying++
		entry.last = a.now()
		a.attempts[key] = entry
	}
	a.mu.Unlock()
	if !ok {
		w.Header().Set("Retry-After", "1")
		failCode(w, 429, "login_rate_limited", "Too many login attempts from this address")
		return nil, false
	}
	return func() {
		a.mu.Lock()
		if entry, exists := a.attempts[key]; exists && entry.trying > 0 {
			if entry.trying--; entry.trying == 0 && entry.failures == 0 {
				delete(a.attempts, key)
			} else {
				a.attempts[key] = entry
			}
		}
		a.mu.Unlock()
	}, true
}
func (a *auth) failed(key string) {
	a.mu.Lock()
	a.rememberFailure(key, a.now())
	a.mu.Unlock()
}
func (a *auth) forgive(key string) {
	a.mu.Lock()
	if trying := a.attempts[key].trying; trying > 0 {
		a.attempts[key] = loginAttempt{last: a.now(), trying: trying}
	} else {
		delete(a.attempts, key)
	}
	a.mu.Unlock()
}

// matches checks a password. The owner's lives in the configuration.
func (a *auth) matches(u model.User, password string) bool {
	if u.Owner() {
		got := sha256.Sum256([]byte(password))
		return subtle.ConstantTimeCompare(got[:], a.password[:]) == 1
	}
	return security.CheckPassword(password, u.PasswordHash) && !u.Disabled
}

// stamp makes the owner's sessions end when the configured password changes.
func (a *auth) stamp(u model.User) []byte {
	if !u.Owner() {
		return nil
	}
	return a.vault.MAC("owner session", string(a.password[:]))
}

const secretLabel = "totp:"

// second checks a code of the authenticator application, or a recovery code.
// Each one works only once.
func (a *auth) second(ctx context.Context, u model.User, code string) (bool, error) {
	secret, e := a.vault.Open(secretLabel+u.ID, u.Secret)
	if e != nil {
		return false, e
	}
	defer clear(secret)
	if step, ok := security.CheckTOTP(secret, code, a.now()); ok {
		return a.db.UseTOTP(ctx, u.ID, step)
	}
	return a.db.UseRecovery(ctx, u.ID, a.recoveryHash(u.ID, code))
}
func (a *auth) recoveryHash(id, code string) []byte {
	return a.vault.MAC("recovery "+id, strings.ToLower(strings.TrimSpace(code)))
}

const (
	sessionTime  = 8 * time.Hour
	rememberTime = 30 * 24 * time.Hour
	rememberIdle = 7 * 24 * time.Hour
)

func (a *auth) login(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r, a.trusted)
	var body struct {
		Username string `json:"username"` // empty: the owner
		Password string `json:"password"`
		Code     string `json:"code"`
		Remember bool   `json:"remember"`
	}
	if !decode(w, r, &body) {
		return // malformed request: no credential was attempted
	}
	key := limiterKey(ip)
	if first, yes := a.blocked(w, key); yes {
		if first {
			a.accessAnonymous(r, ip, "denied")
		}
		return
	}
	done, ok := a.start(w, key)
	if !ok {
		return
	}
	defer done()
	name := strings.ToLower(strings.TrimSpace(body.Username))
	if name == "" {
		name = model.OwnerName
	}
	u, e := a.db.UserByName(r.Context(), name)
	if e != nil && !errors.Is(e, store.ErrNotFound) {
		failCode(w, 503, "database_unavailable", "Database unavailable")
		return
	}
	reject := func(code, message string) {
		a.failed(key)
		a.accessAnonymous(r, ip, "failed")
		failCode(w, 401, code, message)
	}
	if !a.matches(u, body.Password) {
		reject("invalid_credentials", "Invalid user or password")
		return
	}
	if u.TOTP {
		if strings.TrimSpace(body.Code) == "" {
			failCode(w, 401, "second_factor_required", "Enter the code of your authenticator application")
			return
		}
		// Also by account: whoever has the password could guess from many
		// addresses. Without the password nobody gets here to lock it.
		account := "code " + u.ID
		if _, yes := a.blocked(w, account); yes {
			return
		}
		ok, e := a.second(r.Context(), u, body.Code)
		if e != nil {
			failCode(w, 503, "database_unavailable", "Could not check the code")
			return
		}
		if !ok {
			a.failed(account)
			reject("invalid_code", "Wrong or already used code")
			return
		}
		a.forgive(account)
	}
	a.forgive(key)
	token, e := security.RandomID()
	if e != nil {
		failCode(w, 500, "internal_error", "Could not create session")
		return
	}
	if c, e := r.Cookie(sessionCookie); e == nil { // never two sessions in one browser
		_ = a.db.DeleteSession(r.Context(), tokenHash(c.Value))
	}
	now := a.now().UTC()
	length := sessionTime
	if body.Remember {
		length = rememberTime
	}
	_ = a.db.PruneSessions(r.Context(), now)
	session := model.Session{Hash: tokenHash(token), UserID: u.ID, Stamp: a.stamp(u), IP: ip, Agent: shorten(r.UserAgent(), 200), Remember: body.Remember, CreatedAt: now, ExpiresAt: now.Add(length)}
	// Successful login is fail-closed if its access audit cannot be committed.
	if e = a.access(r, u.Name, ip, "auth.login", "ok"); e != nil {
		failCode(w, 503, "audit_unavailable", "Audit unavailable; login blocked")
		return
	}
	if e = a.db.AddSession(r.Context(), session); e != nil {
		failCode(w, 503, "database_unavailable", "Could not create session")
		return
	}
	cookie := &http.Cookie{Name: sessionCookie, Value: token, Path: "/", HttpOnly: true, Secure: a.secure, SameSite: http.SameSiteStrictMode, Expires: session.ExpiresAt, MaxAge: int(length.Seconds())}
	http.SetCookie(w, cookie)
	respond(w, 200, identity(u))
}

func tokenHash(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}
func shorten(s string, n int) string {
	s = strings.ToValidUTF8(strings.Map(func(c rune) rune {
		if c < 32 {
			return -1
		}
		return c
	}, s), "")
	if len(s) > n {
		s = strings.ToValidUTF8(s[:n], "")
	}
	return s
}

// reauthenticate asks for the password again before granting a dangerous
// permission. It shares the login limiter, so it cannot be used to guess.
func (a *auth) reauthenticate(w http.ResponseWriter, r *http.Request, password string) bool {
	ip := clientIP(r, a.trusted)
	key := limiterKey(ip)
	if _, yes := a.blocked(w, key); yes {
		return false
	}
	done, ok := a.start(w, key)
	if !ok {
		return false
	}
	defer done()
	u := who(r.Context())
	if !a.matches(u, password) {
		a.failed(key)
		_ = a.access(r, u.Name, ip, "auth.reauth", "failed")
		// 403, not 401: the session itself is still valid.
		failCode(w, 403, "invalid_credentials", "Invalid password")
		return false
	}
	a.forgive(key)
	return true
}

var errNoSession = errors.New("no valid session")

// identify reads the session from the database every time, so that ending one or
// changing a permission takes effect at once.
func (a *auth) identify(r *http.Request) (model.User, error) {
	var none model.User
	c, e := r.Cookie(sessionCookie)
	if e != nil {
		return none, errNoSession
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Second)
	defer cancel()
	hash := tokenHash(c.Value)
	s, u, e := a.db.Session(ctx, hash)
	if errors.Is(e, store.ErrNotFound) {
		return none, errNoSession
	}
	if e != nil {
		return none, e
	}
	now := a.now()
	if u.Disabled || !now.Before(s.ExpiresAt) || s.Remember && now.Sub(s.SeenAt) > rememberIdle || u.Owner() && !hmac.Equal(s.Stamp, a.stamp(u)) {
		_ = a.db.DeleteSession(ctx, hash)
		return none, errNoSession
	}
	if now.Sub(s.SeenAt) > time.Minute {
		_ = a.db.TouchSession(ctx, hash, now.UTC())
	}
	return u, nil
}

func (a *auth) logout(w http.ResponseWriter, r *http.Request) {
	u, e := a.identify(r)
	if c, e := r.Cookie(sessionCookie); e == nil {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 3*time.Second)
		if a.db.DeleteSession(ctx, tokenHash(c.Value)) != nil {
			log.Print("a session could not be deleted; it expires by itself")
		}
		cancel()
	}
	// Logout is deliberately idempotent and never blocked by absent/expired
	// sessions or failed audit persistence. Always expire the browser's cookie.
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", HttpOnly: true, Secure: a.secure, SameSite: http.SameSiteStrictMode, MaxAge: -1})
	// Only a real session may be recorded as somebody logging out.
	if e == nil {
		_ = a.access(r, u.Name, clientIP(r, a.trusted), "auth.logout", "ok")
	}
	respond(w, 200, map[string]bool{"ok": true})
}
