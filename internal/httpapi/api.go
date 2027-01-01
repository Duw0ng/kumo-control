package httpapi

import (
	"context"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/Duw0ng/kumo-control/internal/backup"
	"github.com/Duw0ng/kumo-control/internal/dns"
	"github.com/Duw0ng/kumo-control/internal/jobs"
	"github.com/Duw0ng/kumo-control/internal/market"
	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/monitor"
	"github.com/Duw0ng/kumo-control/internal/remote"
	"github.com/Duw0ng/kumo-control/internal/security"
	"github.com/Duw0ng/kumo-control/internal/store"
	"golang.org/x/crypto/ssh"
)

type API struct {
	db       store.Store
	remote   remote.Manager
	vault    *security.Vault
	auth     *auth
	origin   string
	slots    chan struct{}
	jobSlots chan struct{}
	jobGate  sync.Mutex
	jobWG    sync.WaitGroup
	stopping bool
	handler  http.Handler

	terminals *terminalRegistry
	streams   *terminalRegistry
	transfers *terminalRegistry
	notifier  *monitor.Notifier
	backups   *backup.Service
	outputs   outputs
	home      home
	barrier   gate
	update    updater
	updating  sync.Map      // projects with an automatic update in progress
	wake      chan struct{} // a webhook arrived
	hooks     chan struct{} // limits the ones being checked
	market    *market.Service
	resolver  dns.Resolver
	dnsBase   string         // tests only
	siteTLS   *x509.CertPool // tests only
}

func New(db store.Store, manager remote.Manager, vault *security.Vault, password, origin string, secure bool, trusted ...netip.Prefix) *API {
	a := &API{wake: make(chan struct{}, 1), hooks: make(chan struct{}, 4), db: db, remote: manager, vault: vault, auth: newAuth(password, vault, secure, db, trusted), origin: origin, slots: make(chan struct{}, 8), jobSlots: make(chan struct{}, 4), terminals: newTerminalRegistry(maxTerminals), streams: newTerminalRegistry(maxStreams), transfers: newTerminalRegistry(maxTransfers), notifier: monitor.NewNotifier(db, vault)}
	a.backups = backup.New(db, manager, vault, "")
	a.backups.Alert = a.notifier.Send
	a.market = market.New()
	m := http.NewServeMux()
	m.HandleFunc("GET /api/v1/health/live", a.live)
	m.HandleFunc("GET /api/v1/health/ready", a.ready)
	m.HandleFunc("GET /api/v1/health", a.ready) // legacy health endpoint is now truthful
	m.HandleFunc("POST /api/v1/login", a.auth.login)
	m.HandleFunc("POST /api/v1/logout", a.auth.logout)
	m.HandleFunc("POST /api/v1/hooks/{hook}", a.hook)
	for _, x := range a.routes() {
		m.HandleFunc(x.method+" /api/v1"+x.path, a.require(x))
	}
	a.handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != "GET" && r.Method != "HEAD" {
			// A webhook has no session to protect: its signature is what counts.
			if r.Header.Get("Origin") != a.origin && !strings.HasPrefix(r.URL.Path, "/api/v1/hooks/") {
				failCode(w, 403, "origin_forbidden", "Request origin is not allowed")
				return
			}
		}
		if isStream(r) || isTransfer(r) || siteRequest(r) { // long-lived; owns its limits
			m.ServeHTTP(w, r)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
		defer cancel()
		m.ServeHTTP(w, r.WithContext(ctx))
	})
	return a
}
func (a *API) ServeHTTP(w http.ResponseWriter, r *http.Request) { a.handler.ServeHTTP(w, r) }
func respond(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
func failCode(w http.ResponseWriter, status int, code, message string) {
	respond(w, status, map[string]string{"code": code, "error": message})
}
func fail(w http.ResponseWriter, status int, message string) {
	codes := map[int]string{400: "invalid_request", 401: "session_expired", 403: "forbidden", 404: "not_found", 409: "conflict", 415: "unsupported_media", 422: "invalid_request", 429: "busy", 500: "internal_error", 502: "remote_failed", 503: "unavailable"}
	code := codes[status]
	if code == "" {
		code = "internal_error"
	}
	failCode(w, status, code, message)
}
func (a *API) live(w http.ResponseWriter, r *http.Request) {
	respond(w, 200, map[string]string{"status": "ok", "version": model.Version})
}
func (a *API) ready(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if e := a.db.Ping(ctx); errors.Is(e, store.ErrLeaseLost) {
		failCode(w, 503, "controller_inactive", "Another controller owns this database")
		return
	} else if e != nil {
		failCode(w, 503, "database_unavailable", "Database unavailable")
		return
	}
	respond(w, 200, map[string]string{"status": "ok", "version": model.Version})
}
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	return decodeLimit(w, r, v, 64*1024)
}
func decodeLimit(w http.ResponseWriter, r *http.Request, v any, limit int64) bool {
	media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if media != "application/json" {
		failCode(w, 415, "unsupported_media", "Use application/json")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if e := d.Decode(v); e != nil {
		failCode(w, 400, "invalid_json", "Invalid JSON body")
		return false
	}
	if e := d.Decode(new(any)); e != io.EOF {
		failCode(w, 400, "invalid_json", "Unexpected trailing data")
		return false
	}
	return true
}
func (a *API) acquire(w http.ResponseWriter) bool {
	select {
	case a.slots <- struct{}{}:
		return true
	default:
		failCode(w, 429, "remote_busy", "Too many remote operations; retry shortly")
		return false
	}
}
func (a *API) release() { <-a.slots }
func (a *API) list(w http.ResponseWriter, r *http.Request) {
	s, e := a.db.List(r.Context())
	if e != nil {
		failCode(w, 500, "server_list_failed", "Could not list servers")
		return
	}
	respond(w, 200, visible(who(r.Context()), s))
}

var hostPattern = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9.-]{0,251}[A-Za-z0-9])?$`)
var usernamePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]{0,63}$`)

func validate(v model.Registration) error {
	if strings.TrimSpace(v.Name) == "" || utf8.RuneCountInString(v.Name) > 80 || v.Port < 1 || v.Port > 65535 || !usernamePattern.MatchString(v.Username) {
		return errors.New("Invalid server name, SSH port or username")
	}
	if net.ParseIP(v.Host) == nil && !hostPattern.MatchString(v.Host) {
		return errors.New("Enter a bare IP address or hostname")
	}
	if !strings.HasPrefix(v.Fingerprint, "SHA256:") {
		return errors.New("Expected SHA256 SSH host fingerprint")
	}
	raw, e := base64.RawStdEncoding.DecodeString(strings.TrimPrefix(v.Fingerprint, "SHA256:"))
	if e != nil || len(raw) != 32 {
		return errors.New("Invalid SHA256 fingerprint")
	}
	if len(v.PrivateKey) > 32768 {
		return errors.New("Private key too large")
	}
	if _, e = ssh.ParsePrivateKey([]byte(v.PrivateKey)); e != nil {
		return errors.New("Provide a valid dedicated SSH private key without passphrase")
	}
	return nil
}
func validationCode(e error) string {
	switch e.Error() {
	case "Invalid server name, SSH port or username":
		return "invalid_server_fields"
	case "Enter a bare IP address or hostname":
		return "invalid_host"
	case "Expected SHA256 SSH host fingerprint", "Invalid SHA256 fingerprint":
		return "invalid_fingerprint"
	case "Private key too large", "Provide a valid dedicated SSH private key without passphrase":
		return "invalid_key"
	default:
		return "invalid_request"
	}
}
func (a *API) audit(ctx context.Context, action, id, target, result string) error {
	return a.db.Audit(ctx, model.Audit{Actor: actor(ctx), Action: action, ServerID: id, Target: target, Result: result})
}
func (a *API) begin(w http.ResponseWriter, r *http.Request, action, id, target string) bool {
	if e := a.audit(r.Context(), action, id, target, "requested"); e != nil {
		failCode(w, 503, "audit_unavailable", "Audit unavailable; operation blocked")
		return false
	}
	return true
}
func (a *API) finish(w http.ResponseWriter, r *http.Request, action, id, target, result string) bool {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 3*time.Second)
	defer cancel()
	if e := a.audit(ctx, action, id, target, result); e != nil {
		log.Print("audit outcome write failed")
		failCode(w, 503, "audit_outcome_unknown", "Outcome may have changed; refresh before retrying (audit write failed)")
		return false
	}
	return true
}
func remoteError(w http.ResponseWriter, e error) {
	code, message := remote.ErrorInfo(e)
	status := 502
	if errors.Is(e, remote.ErrIdentity) || strings.HasPrefix(code, "compose_") {
		status = 409
	}
	if errors.Is(e, remote.ErrLinux) {
		status = 422
	}
	failCode(w, status, code, message)
}
func (a *API) add(w http.ResponseWriter, r *http.Request) {
	var v model.Registration
	if !decode(w, r, &v) {
		return
	}
	if e := validate(v); e != nil {
		failCode(w, 400, validationCode(e), e.Error())
		return
	}
	if !a.acquire(w) {
		return
	}
	defer a.release()
	id, e := security.RandomID()
	if e != nil {
		failCode(w, 500, "internal_error", "Could not generate ID")
		return
	}
	key := []byte(v.PrivateKey)
	defer clear(key)
	encrypted, e := a.vault.Seal(id, key)
	if e != nil {
		failCode(w, 500, "credential_failed", "Could not encrypt key")
		return
	}
	s := model.Server{ID: id, Name: strings.TrimSpace(v.Name), Host: v.Host, Port: v.Port, Username: v.Username, Fingerprint: v.Fingerprint, Control: v.Control, CreatedAt: time.Now().UTC(), EncryptedKey: encrypted}
	if !a.begin(w, r, "server.register", id, s.Host) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	if e = a.remote.Verify(ctx, s, key); e != nil {
		if a.finish(w, r, "server.register", id, s.Host, "failed") {
			remoteError(w, e)
		}
		return
	}
	if e = a.db.Add(ctx, s); e != nil {
		if a.finish(w, r, "server.register", id, s.Host, "unknown") {
			failCode(w, 409, "register_failed", "Registration could not be saved; check for duplicates and refresh")
		}
		return
	}
	if a.finish(w, r, "server.register", id, s.Host, "ok") {
		respond(w, 201, s)
	}
}
func (a *API) get(w http.ResponseWriter, r *http.Request) (model.Server, bool) {
	s, e := a.db.Get(r.Context(), r.PathValue("id"))
	if e != nil {
		if errors.Is(e, store.ErrNotFound) {
			failCode(w, 404, "server_not_found", "Server not found")
		} else {
			failCode(w, 500, "server_read_failed", "Could not read server")
		}
		return s, false
	}
	return s, true
}
func (a *API) getKey(w http.ResponseWriter, r *http.Request) (model.Server, []byte, bool) {
	s, ok := a.get(w, r)
	if !ok {
		return s, nil, false
	}
	key, e := a.vault.Open(s.ID, s.EncryptedKey)
	if e != nil {
		failCode(w, 500, "credential_failed", "Credential decryption failed; check the master key")
		return s, nil, false
	}
	return s, key, true
}
func (a *API) snapshot(w http.ResponseWriter, r *http.Request) {
	if !a.acquire(w) {
		return
	}
	defer a.release()
	s, key, ok := a.getKey(w, r)
	if !ok {
		return
	}
	defer clear(key)
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	snap, e := a.remote.Snapshot(ctx, s, key)
	if e != nil {
		remoteError(w, e)
		return
	}
	choices, ok := a.protections(w, r, s.ID)
	if !ok {
		return
	}
	for i := range snap.Containers {
		c := &snap.Containers[i]
		c.Kind, c.Protected = model.ContainerKind(c.Image), model.IsProtected(choices, c.Name, c.Image)
		c.Engine = model.DatabaseEngine(c.Image)
	}
	respond(w, 200, snap)
}
func (a *API) setControl(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Control *bool `json:"control"`
		Confirm bool  `json:"confirm"`
	}
	if !decode(w, r, &b) {
		return
	}
	if b.Control == nil || !b.Confirm {
		failCode(w, 400, "confirmation_required", "Explicit confirmation required")
		return
	}
	s, ok := a.get(w, r)
	if !ok {
		return
	}
	action := "server.control.disable"
	if *b.Control {
		action = "server.control.enable"
	}
	if !a.begin(w, r, action, s.ID, "") {
		return
	}
	e := a.db.SetControl(r.Context(), s.ID, *b.Control)
	result := "ok"
	if e != nil {
		result = "unknown"
	}
	if errors.Is(e, store.ErrJobConflict) {
		result = "denied"
	}
	if a.finish(w, r, action, s.ID, "", result) {
		if errors.Is(e, store.ErrJobConflict) {
			failCode(w, 409, "server_job_active", "A container action is active on this server")
			return
		}
		if e != nil {
			failCode(w, 500, "control_failed", "Could not update permissions")
			return
		}
		respond(w, 200, map[string]bool{"control": *b.Control})
	}
}
func (a *API) remove(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Confirm bool `json:"confirm"`
	}
	if !decode(w, r, &b) {
		return
	}
	if !b.Confirm {
		failCode(w, 400, "confirmation_required", "Explicit confirmation required")
		return
	}
	s, ok := a.get(w, r)
	if !ok {
		return
	}
	if !a.begin(w, r, "server.unlink", s.ID, "") {
		return
	}
	e := a.db.Delete(r.Context(), s.ID)
	if e == nil {
		a.terminals.close(s.ID, errTermRevoked)
		a.streams.close(s.ID, errTermRevoked)
		a.transfers.close(s.ID, errTermRevoked)
	}
	result := "ok"
	if e != nil {
		result = "unknown"
	}
	if errors.Is(e, store.ErrJobConflict) {
		result = "denied"
	}
	if a.finish(w, r, "server.unlink", s.ID, "", result) {
		if errors.Is(e, store.ErrJobConflict) {
			failCode(w, 409, "server_job_active", "A container action is active on this server")
			return
		}
		if e != nil {
			failCode(w, 500, "unlink_failed", "Could not unlink server")
			return
		}
		respond(w, 200, map[string]bool{"ok": true})
	}
}

// Reserve worker capacity before admission; read-only SSH operations keep
// their own separate slots so slow stops do not block metrics or logs.
func (a *API) reserveJob() bool {
	a.jobGate.Lock()
	defer a.jobGate.Unlock()
	if a.stopping {
		return false
	}
	select {
	case a.jobSlots <- struct{}{}:
		a.jobWG.Add(1)
		return true
	default:
		return false
	}
}
func (a *API) releaseJob() { <-a.jobSlots; a.jobWG.Done() }

// StopAcceptingJobs blocks new work and ends interactive terminals. Hijacked
// connections are invisible to http.Server.Shutdown.
func (a *API) StopAcceptingJobs() {
	a.jobGate.Lock()
	a.stopping = true
	a.jobGate.Unlock()
	a.terminals.close("", errTermShutdown)
	a.streams.close("", errTermShutdown)
	a.transfers.close("", errTermShutdown)
}
func (a *API) WaitJobs(ctx context.Context) bool {
	done := make(chan struct{})
	go func() { a.jobWG.Wait(); a.terminals.wg.Wait(); a.streams.wg.Wait(); a.transfers.wg.Wait(); close(done) }()
	select {
	case <-done:
		return true
	case <-ctx.Done():
		return false
	}
}
func (a *API) action(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Action                     string `json:"action"`
		Confirm                    bool   `json:"confirm"`
		DefaultTimeoutAcknowledged bool   `json:"defaultTimeoutAcknowledged"`
		ConfirmName                string `json:"confirmName"`
	}
	if !decode(w, r, &b) {
		return
	}
	id := r.PathValue("container")
	if !b.Confirm || !remote.ValidContainerID(id) || !(b.Action == "start" || b.Action == "stop" || b.Action == "restart" || b.Action == "pause" || b.Action == "unpause") {
		failCode(w, 400, "invalid_action", "An allowed, explicitly confirmed container action is required")
		return
	}
	if !a.reserveJob() {
		failCode(w, 429, "worker_busy", "All action workers are busy or stopping; retry after checking jobs")
		return
	}
	launched := false
	defer func() {
		if !launched {
			a.releaseJob()
		}
	}()
	jobID, e := security.RandomID()
	if e != nil {
		failCode(w, 500, "internal_error", "Could not generate job ID")
		return
	}
	now := time.Now().UTC()
	j := model.Job{ID: jobID, Actor: actor(r.Context()), ServerID: r.PathValue("id"), ContainerID: id, Action: b.Action, ConfirmName: b.ConfirmName, DefaultTimeoutAcknowledged: b.DefaultTimeoutAcknowledged, Status: model.JobQueued, CreatedAt: now, UpdatedAt: now}
	// Once explicitly confirmed and validated, persist the request using a
	// short independent context. Closing the browser cannot cancel it.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	e = a.db.EnqueueJob(ctx, j)
	cancel()
	if e != nil {
		a.enqueueError(w, r, e, "container."+b.Action, j.ServerID, id)
		return
	}
	launched = true
	go func() { defer a.releaseJob(); jobs.Runner{Store: a.db, Remote: a.remote, Vault: a.vault}.Run(j) }()
	w.Header().Set("Location", "/api/v1/jobs/"+j.ID)
	respond(w, http.StatusAccepted, j)
}
func (a *API) listJobs(w http.ResponseWriter, r *http.Request) {
	records, e := a.db.ListJobs(r.Context())
	if e != nil {
		failCode(w, 500, "jobs_read_failed", "Could not load container jobs")
		return
	}
	u := who(r.Context())
	respond(w, 200, slices.DeleteFunc(records, func(j model.Job) bool { return u.Level(j.ServerID) < model.LevelView }))
}
func (a *API) getJob(w http.ResponseWriter, r *http.Request) {
	j, e := a.db.GetJob(r.Context(), r.PathValue("job"))
	if errors.Is(e, store.ErrNotFound) {
		failCode(w, 404, "job_not_found", "Job not found")
		return
	}
	if e != nil {
		failCode(w, 500, "jobs_read_failed", "Could not read job")
		return
	}
	if who(r.Context()).Level(j.ServerID) < model.LevelView {
		failCode(w, 404, "job_not_found", "Job not found")
		return
	}
	respond(w, 200, j)
}
func (a *API) inspect(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("container")
	if !remote.ValidContainerID(id) {
		failCode(w, 400, "invalid_container", "Invalid container ID")
		return
	}
	if !a.acquire(w) {
		return
	}
	defer a.release()
	s, key, ok := a.getKey(w, r)
	if !ok {
		return
	}
	defer clear(key)
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	state, e := a.remote.Inspect(ctx, s, key, id)
	if e != nil {
		remoteError(w, e)
		return
	}
	choices, ok := a.protections(w, r, s.ID)
	if !ok {
		return
	}
	state.Kind, state.Protected = model.ContainerKind(state.Image), model.IsProtected(choices, state.Name, state.Image)
	respond(w, 200, state)
}
func (a *API) details(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("container")
	if !remote.ValidContainerID(id) {
		failCode(w, 400, "invalid_container", "Invalid container ID")
		return
	}
	if !a.acquire(w) {
		return
	}
	defer a.release()
	s, key, ok := a.getKey(w, r)
	if !ok {
		return
	}
	defer clear(key)
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	details, e := a.remote.Details(ctx, s, key, id)
	if e != nil {
		remoteError(w, e)
		return
	}
	choices, ok := a.protections(w, r, s.ID)
	if !ok {
		return
	}
	details.Kind, details.Protected = model.ContainerKind(details.Image), model.IsProtected(choices, details.Name, details.Image)
	respond(w, 200, details)
}
func (a *API) logs(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("container")
	if !remote.ValidContainerID(id) {
		failCode(w, 400, "invalid_container", "Invalid container ID")
		return
	}
	if !a.acquire(w) {
		return
	}
	defer a.release()
	s, key, ok := a.getKey(w, r)
	if !ok {
		return
	}
	defer clear(key)
	if !a.begin(w, r, "container.logs", s.ID, id) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	logs, e := a.remote.Logs(ctx, s, key, id)
	result := "ok"
	if e != nil {
		result = "failed"
	}
	if a.finish(w, r, "container.logs", s.ID, id, result) {
		if e != nil {
			remoteError(w, e)
			return
		}
		respond(w, 200, map[string]string{"logs": logs})
	}
}
func (a *API) audits(w http.ResponseWriter, r *http.Request) {
	var before int64
	if raw := r.URL.Query().Get("before"); raw != "" {
		v, e := strconv.ParseInt(raw, 10, 64)
		if e != nil || v < 1 {
			failCode(w, 400, "invalid_request", "Invalid audit cursor")
			return
		}
		before = v
	}
	items, e := a.db.Audits(r.Context(), before)
	if e != nil {
		failCode(w, 500, "audit_read_failed", "Could not load audit events")
		return
	}
	respond(w, 200, items)
}
