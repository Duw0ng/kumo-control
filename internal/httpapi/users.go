package httpapi

import (
	"context"
	"encoding/hex"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/security"
	"github.com/Duw0ng/kumo-control/internal/store"
)

const (
	minPassword   = 12
	recoveryCodes = 10
	maxUsers      = 100
)

// identity is what the browser needs to know about its own account.
func identity(u model.User) map[string]any {
	role := "user"
	if u.Admin {
		role = "admin"
	}
	return map[string]any{"id": u.ID, "name": u.Name, "role": role, "owner": u.Owner(), "mustChange": u.MustChange, "totp": u.TOTP, "recovery": u.Recovery}
}

func (a *API) session(w http.ResponseWriter, r *http.Request) {
	respond(w, 200, identity(who(r.Context())))
}

func userError(w http.ResponseWriter, e error) {
	switch {
	case errors.Is(e, store.ErrNotFound):
		failCode(w, 404, "user_not_found", "That user or server no longer exists")
	case errors.Is(e, store.ErrNameTaken):
		failCode(w, 409, "user_exists", "There is already a user with that name")
	case errors.Is(e, store.ErrLeaseLost):
		failCode(w, 503, "controller_inactive", "Another controller owns this database")
	default:
		failCode(w, 503, "database_unavailable", "Could not save the change")
	}
}

// record audits a change of an account around it.
func (a *API) record(w http.ResponseWriter, r *http.Request, action, target string, change func(context.Context) error, answer any) {
	if !a.begin(w, r, action, "", target) {
		return
	}
	e := change(r.Context())
	result := "ok"
	if e != nil {
		result = "failed"
	}
	if !a.finish(w, r, action, "", target, result) {
		return
	}
	if e != nil {
		userError(w, e)
		return
	}
	respond(w, 200, answer)
}

// ---- the own account

func (a *API) changePassword(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Password string `json:"password"`
		New      string `json:"new"`
	}
	if !decode(w, r, &b) {
		return
	}
	u := who(r.Context())
	if u.Owner() {
		failCode(w, 409, "owner_password", "The owner's password is set in the configuration")
		return
	}
	if len(b.New) < minPassword || len(b.New) > 1024 || b.New == b.Password || strings.Contains(strings.ToLower(b.New), u.Name) {
		failCode(w, 400, "weak_password", "Use at least 12 characters, different from before and without your name")
		return
	}
	if !a.auth.reauthenticate(w, r, b.Password) {
		return
	}
	hash, e := security.HashPassword(b.New)
	if e != nil {
		failCode(w, 500, "internal_error", "Could not protect the password")
		return
	}
	var keep []byte
	if c, e := r.Cookie(sessionCookie); e == nil {
		keep = tokenHash(c.Value)
	}
	a.record(w, r, "account.password", u.Name, func(ctx context.Context) error { return a.db.SetPassword(ctx, u.ID, hash, false, keep) }, map[string]bool{"ok": true})
}

// startTOTP proposes a secret. Nothing changes until a code proves that the
// application has it.
func (a *API) startTOTP(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Password string `json:"password"`
	}
	if !decode(w, r, &b) || !a.auth.reauthenticate(w, r, b.Password) {
		return
	}
	u := who(r.Context())
	if u.TOTP {
		failCode(w, 409, "totp_active", "The second factor is already on")
		return
	}
	secret, e := security.NewTOTP()
	if e != nil {
		failCode(w, 500, "internal_error", "Could not create the secret")
		return
	}
	defer clear(secret)
	sealed, e := a.vault.Seal(secretLabel+u.ID, secret)
	if e == nil {
		e = a.db.SetPendingTOTP(r.Context(), u.ID, sealed)
	}
	if e != nil {
		userError(w, e)
		return
	}
	text := security.TOTPText(secret)
	address := url.URL{Scheme: "otpauth", Host: "totp", Path: "/Kumo Control:" + u.Name, RawQuery: "secret=" + text + "&issuer=Kumo%20Control"}
	respond(w, 200, map[string]string{"secret": text, "address": address.String()})
}

func (a *API) confirmTOTP(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Code string `json:"code"`
	}
	if !decode(w, r, &b) {
		return
	}
	u := who(r.Context())
	if u.TOTP || len(u.Pending) == 0 {
		failCode(w, 409, "totp_not_started", "Start again")
		return
	}
	key := limiterKey(clientIP(r, a.auth.trusted))
	if _, yes := a.auth.blocked(w, key); yes {
		return
	}
	secret, e := a.vault.Open(secretLabel+u.ID, u.Pending)
	if e != nil {
		failCode(w, 500, "internal_error", "Could not read the secret")
		return
	}
	defer clear(secret)
	step, ok := security.CheckTOTP(secret, b.Code, a.auth.now())
	if !ok {
		a.auth.failed(key)
		failCode(w, 400, "invalid_code", "Wrong or already used code")
		return
	}
	codes, hashes := []string{}, [][]byte{}
	for range recoveryCodes {
		code, e := security.ReadableSecret(4)
		if e != nil {
			failCode(w, 500, "internal_error", "Could not create the codes")
			return
		}
		codes, hashes = append(codes, code), append(hashes, a.auth.recoveryHash(u.ID, code))
	}
	a.record(w, r, "account.totp_on", u.Name, func(ctx context.Context) error { return a.db.EnableTOTP(ctx, u.ID, u.Pending, step, hashes) }, map[string]any{"codes": codes})
}

func (a *API) stopTOTP(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Password string `json:"password"`
		Code     string `json:"code"`
	}
	if !decode(w, r, &b) || !a.auth.reauthenticate(w, r, b.Password) {
		return
	}
	u := who(r.Context())
	if !u.TOTP {
		failCode(w, 409, "totp_not_started", "The second factor is off")
		return
	}
	ok, e := a.auth.second(r.Context(), u, b.Code)
	if e != nil {
		userError(w, e)
		return
	}
	if !ok {
		a.auth.failed(limiterKey(clientIP(r, a.auth.trusted)))
		failCode(w, 400, "invalid_code", "Wrong or already used code")
		return
	}
	a.record(w, r, "account.totp_off", u.Name, func(ctx context.Context) error { return a.db.DisableTOTP(ctx, u.ID) }, map[string]bool{"ok": true})
}

func (a *API) sessions(w http.ResponseWriter, r *http.Request) {
	list, e := a.db.Sessions(r.Context(), who(r.Context()).ID)
	if e != nil {
		userError(w, e)
		return
	}
	out := []model.Session{}
	for _, s := range list {
		if !a.auth.now().Before(s.ExpiresAt) {
			continue
		}
		s.ID = sessionID(s.Hash)
		if c, e := r.Cookie(sessionCookie); e == nil {
			s.Current = string(tokenHash(c.Value)) == string(s.Hash)
		}
		out = append(out, s)
	}
	respond(w, 200, out)
}

// sessionID names a session without helping to impersonate it.
func sessionID(hash []byte) string { return hex.EncodeToString(hash)[:16] }

func (a *API) endSession(w http.ResponseWriter, r *http.Request) {
	u, id := who(r.Context()), r.PathValue("session")
	list, e := a.db.Sessions(r.Context(), u.ID)
	if e != nil {
		userError(w, e)
		return
	}
	for _, s := range list {
		if sessionID(s.Hash) == id {
			a.record(w, r, "account.session_end", u.Name, func(ctx context.Context) error { return a.db.DeleteSession(ctx, s.Hash) }, map[string]bool{"ok": true})
			return
		}
	}
	failCode(w, 404, "session_not_found", "That session already ended")
}

// ---- the other accounts

func (a *API) users(w http.ResponseWriter, r *http.Request) {
	list, e := a.db.Users(r.Context())
	if e != nil {
		userError(w, e)
		return
	}
	respond(w, 200, list)
}

type userForm struct {
	Name     string            `json:"name"`
	Admin    bool              `json:"admin"`
	Disabled bool              `json:"disabled"`
	Grants   map[string]string `json:"grants"`
	Password string            `json:"password"` // of who asks
}

// readUser checks the form. Only the owner decides who is an administrator:
// otherwise one of them could remove the others.
func (a *API) readUser(w http.ResponseWriter, r *http.Request, b *userForm, before model.User) bool {
	if !decode(w, r, b) {
		return false
	}
	for server, level := range b.Grants {
		if model.ParseLevel(level) == model.LevelNone || server == "" {
			failCode(w, 400, "invalid_grant", "Unknown permission")
			return false
		}
	}
	// Who manages that server can read the keys of Kumo itself, and with them
	// reach all the others: it would be an administrator without saying so.
	if home := a.homeID(); home != "" && !b.Admin && model.ParseLevel(b.Grants[home]) == model.LevelManage {
		failCode(w, 400, "home_grant", "Kumo lives in that server: managing it gives access to every server")
		return false
	}
	if b.Admin {
		b.Grants = nil // already reaches everything
	}
	return a.mayChange(w, r, before, b.Admin)
}
func (a *API) mayChange(w http.ResponseWriter, r *http.Request, target model.User, admin bool) bool {
	u := who(r.Context())
	if target.Owner() || !u.Owner() && (target.Admin || admin) {
		a.denied(r, "")
		failCode(w, 403, "owner_only", "Only the owner can change administrators")
		return false
	}
	return true
}

func (a *API) temporary() (string, []byte, error) {
	password, e := security.ReadableSecret(5)
	if e != nil {
		return "", nil, e
	}
	hash, e := security.HashPassword(password)
	return password, hash, e
}

func (a *API) addUser(w http.ResponseWriter, r *http.Request) {
	var b userForm
	if !a.readUser(w, r, &b, model.User{}) {
		return
	}
	b.Name = strings.ToLower(strings.TrimSpace(b.Name))
	if !model.ValidUserName(b.Name) {
		failCode(w, 400, "user_name", "Use 2 to 32 lowercase letters, numbers, dots or hyphens")
		return
	}
	if !a.auth.reauthenticate(w, r, b.Password) {
		return
	}
	if list, e := a.db.Users(r.Context()); e != nil || len(list) >= maxUsers {
		failCode(w, 409, "user_limit", "Too many users")
		return
	}
	id, e := security.RandomID()
	password, hash, he := a.temporary()
	if e != nil || he != nil {
		failCode(w, 500, "internal_error", "Could not create the account")
		return
	}
	u := model.User{ID: id, Name: b.Name, Admin: b.Admin, MustChange: true, PasswordHash: hash, Grants: b.Grants}
	a.record(w, r, "user.add", b.Name, func(ctx context.Context) error { return a.db.AddUser(ctx, u) }, map[string]string{"id": id, "temporary": password})
}

func (a *API) target(w http.ResponseWriter, r *http.Request) (model.User, bool) {
	u, e := a.db.User(r.Context(), r.PathValue("user"))
	if e != nil {
		userError(w, e)
	}
	return u, e == nil
}

func (a *API) updateUser(w http.ResponseWriter, r *http.Request) {
	u, ok := a.target(w, r)
	var b userForm
	if !ok || !a.readUser(w, r, &b, u) || !a.auth.reauthenticate(w, r, b.Password) {
		return
	}
	u.Admin, u.Disabled, u.Grants = b.Admin, b.Disabled, b.Grants
	a.record(w, r, "user.update", u.Name, func(ctx context.Context) error {
		e := a.db.UpdateUser(ctx, u)
		if e == nil {
			a.cut(u)
		}
		return e
	}, map[string]bool{"ok": true})
}

// cut ends at once what the account has open and may no longer use.
func (a *API) cut(u model.User) {
	for _, t := range []*terminalRegistry{a.terminals, a.streams, a.transfers} {
		t.closeUser(u)
	}
}

func (a *API) resetUser(w http.ResponseWriter, r *http.Request) {
	var b struct {
		What     string `json:"what"` // password, totp
		Password string `json:"password"`
	}
	u, ok := a.target(w, r)
	if !ok || !decode(w, r, &b) || !a.mayChange(w, r, u, false) {
		return
	}
	if b.What != "password" && b.What != "totp" {
		failCode(w, 400, "invalid_request", "Unknown reset")
		return
	}
	if !a.auth.reauthenticate(w, r, b.Password) {
		return
	}
	if b.What == "totp" {
		a.record(w, r, "user.totp_off", u.Name, func(ctx context.Context) error { return a.db.DisableTOTP(ctx, u.ID) }, map[string]bool{"ok": true})
		return
	}
	password, hash, e := a.temporary()
	if e != nil {
		failCode(w, 500, "internal_error", "Could not create the password")
		return
	}
	a.record(w, r, "user.password", u.Name, func(ctx context.Context) error {
		e := a.db.SetPassword(ctx, u.ID, hash, true, nil)
		if e == nil {
			a.cut(model.User{ID: u.ID})
		}
		return e
	}, map[string]string{"temporary": password})
}

func (a *API) deleteUser(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Password string `json:"password"`
	}
	u, ok := a.target(w, r)
	if !ok || !decode(w, r, &b) || !a.mayChange(w, r, u, false) || !a.auth.reauthenticate(w, r, b.Password) {
		return
	}
	a.record(w, r, "user.delete", u.Name, func(ctx context.Context) error {
		e := a.db.DeleteUser(ctx, u.ID)
		if e == nil {
			a.cut(model.User{ID: u.ID})
		}
		return e
	}, map[string]bool{"ok": true})
}
