package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/remote"
	"github.com/coder/websocket"
)

// A terminal can do anything the SSH account can, so it bypasses every
// per-container safeguard. It has its own permission, off by default, and
// these limits.
const (
	maxTerminals      = 4
	terminalIdle      = 30 * time.Minute
	terminalMaxAge    = 4 * time.Hour
	terminalPing      = 30 * time.Second
	terminalFrameSize = 32 * 1024
)

// Reasons are stable codes shown to the user and stored in the audit log.
var (
	errTermExit     = errors.New("exited")
	errTermGone     = errors.New("disconnected")
	errTermIdle     = errors.New("idle_timeout")
	errTermAge      = errors.New("time_limit")
	errTermSession  = errors.New("session_ended")
	errTermRevoked  = errors.New("permission_revoked")
	errTermShutdown = errors.New("controller_stopping")
)

// terminalRegistry tracks long-lived connections, so that they can be counted
// and closed. Terminals and read-only live views have one each.
type terminalRegistry struct {
	mu      sync.Mutex
	next    int
	open    map[int]terminalEntry
	limit   int
	closing bool
	wg      sync.WaitGroup
	check   time.Duration // how often the session is re-validated
	idle    time.Duration
}
type terminalEntry struct {
	server string
	user   string
	level  model.Level
	cancel context.CancelCauseFunc
}

func newTerminalRegistry(limit int) *terminalRegistry {
	return &terminalRegistry{limit: limit, open: map[int]terminalEntry{}, check: 5 * time.Second, idle: terminalIdle}
}
func (t *terminalRegistry) add(r *http.Request, server string, level model.Level, cancel context.CancelCauseFunc) (int, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closing || len(t.open) >= t.limit {
		return 0, false
	}
	t.next++
	t.open[t.next] = terminalEntry{server, who(r.Context()).ID, level, cancel}
	t.wg.Add(1)
	return t.next, true
}
func (t *terminalRegistry) remove(id int) {
	t.mu.Lock()
	delete(t.open, id)
	t.mu.Unlock()
	t.wg.Done()
}

// close ends the terminals of one server, or all of them when server is empty.
func (t *terminalRegistry) close(server string, reason error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if server == "" {
		t.closing = true
	}
	for _, e := range t.open {
		if server == "" || e.server == server {
			e.cancel(reason)
		}
	}
}

// closeUser ends what an account may no longer do.
func (t *terminalRegistry) closeUser(u model.User) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, e := range t.open {
		if e.user == u.ID && u.Level(e.server) < e.level {
			e.cancel(errTermRevoked)
		}
	}
}

// setTerminal changes the permission. Granting it requires the password again:
// a stolen or forgotten browser session is not enough.
func (a *API) setTerminal(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Enabled  *bool  `json:"enabled"`
		Confirm  bool   `json:"confirm"`
		Password string `json:"password"`
	}
	if !decode(w, r, &b) {
		return
	}
	if b.Enabled == nil || !b.Confirm {
		failCode(w, 400, "confirmation_required", "Explicit confirmation required")
		return
	}
	s, ok := a.get(w, r)
	if !ok {
		return
	}
	action := "server.terminal.disable"
	if *b.Enabled {
		action = "server.terminal.enable"
		if !a.auth.reauthenticate(w, r, b.Password) {
			return
		}
	}
	if !a.begin(w, r, action, s.ID, "") {
		return
	}
	e := a.db.SetTerminal(r.Context(), s.ID, *b.Enabled)
	if !*b.Enabled {
		a.terminals.close(s.ID, errTermRevoked)
		a.transfers.close(s.ID, errTermRevoked)
	}
	result := "ok"
	if e != nil {
		result = "unknown"
	}
	if a.finish(w, r, action, s.ID, "", result) {
		if e != nil {
			failCode(w, 500, "control_failed", "Could not update permissions")
			return
		}
		respond(w, 200, map[string]bool{"terminal": *b.Enabled})
	}
}

func clampSize(raw string, fallback int) int {
	n, e := strconv.Atoi(raw)
	if e != nil {
		return fallback
	}
	return min(max(n, 2), 500)
}

type terminalMessage struct {
	Type    string `json:"type"`
	Cols    int    `json:"cols,omitempty"`
	Rows    int    `json:"rows,omitempty"`
	Reason  string `json:"reason,omitempty"`
	Code    string `json:"code,omitempty"`
	Message string `json:"message,omitempty"`
}

// terminal bridges a WebSocket and an SSH PTY. Binary frames carry terminal
// bytes; text frames carry JSON control messages. Nothing typed or printed is
// logged: only the opening and closing are audited.
func (a *API) terminal(w http.ResponseWriter, r *http.Request) {
	// WebSocket handshakes are GET requests exempt from CORS, so the Origin
	// check is the CSRF defence here and must not be optional.
	if r.Header.Get("Origin") != a.origin {
		failCode(w, 403, "origin_forbidden", "Request origin is not allowed")
		return
	}
	id := r.PathValue("id")
	container := r.URL.Query().Get("container")
	if container != "" && !remote.ValidContainerID(container) {
		failCode(w, 400, "invalid_container", "Invalid container ID")
		return
	}
	life, stopLife := context.WithTimeoutCause(context.WithoutCancel(r.Context()), terminalMaxAge, errTermAge)
	defer stopLife()
	ctx, cancel := context.WithCancelCause(life)
	defer cancel(nil)
	// Register before reading the permission: a concurrent revocation either is
	// seen by the read below or finds this entry and cancels it.
	entry, ok := a.terminals.add(r, id, model.LevelManage, cancel)
	if !ok {
		failCode(w, 429, "terminal_limit", "Too many open terminals")
		return
	}
	defer a.terminals.remove(entry)
	lookup, stopLookup := context.WithTimeout(ctx, 5*time.Second)
	defer stopLookup()
	short := r.WithContext(lookup)
	s, key, ok := a.getKey(w, short)
	if !ok {
		return
	}
	defer clear(key)
	if !s.Terminal {
		failCode(w, 403, "terminal_disabled", "Terminal access is disabled for this server")
		return
	}
	if !a.begin(w, short, "terminal.open", s.ID, container) {
		return
	}
	reason := errTermGone
	// Recorded as soon as access ends, before the closing handshake, which a
	// silent browser can delay.
	record := sync.OnceFunc(func() {
		done, stop := context.WithTimeout(context.WithoutCancel(r.Context()), 3*time.Second)
		defer stop()
		a.audit(done, "terminal.close", s.ID, container, reason.Error())
	})
	defer record()

	host := ""
	if u, e := url.Parse(a.origin); e == nil {
		host = u.Host
	}
	ws, e := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: []string{host}, CompressionMode: websocket.CompressionDisabled})
	if e != nil {
		return
	}
	defer ws.CloseNow()
	ws.SetReadLimit(terminalFrameSize * 2)
	send := func(m terminalMessage) {
		raw, _ := json.Marshal(m)
		out, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		_ = ws.Write(out, websocket.MessageText, raw)
	}
	term, e := a.remote.OpenTerminal(ctx, s, key, container, clampSize(r.URL.Query().Get("cols"), 80), clampSize(r.URL.Query().Get("rows"), 24))
	if e != nil {
		code, message := remote.ErrorInfo(e)
		reason = errors.New("failed")
		send(terminalMessage{Type: "error", Code: code, Message: message})
		ws.Close(websocket.StatusNormalClosure, "")
		return
	}
	defer term.Close()
	send(terminalMessage{Type: "ready"})

	// The library drops the connection when the context of a read or write is
	// cancelled. Keep transport on its own context so the browser can still be
	// told why the session ended.
	transport, stopTransport := context.WithCancel(context.Background())
	defer stopTransport()
	var lastInput atomic.Int64
	lastInput.Store(time.Now().UnixNano())
	go func() { // browser to host
		for {
			kind, data, e := ws.Read(transport)
			if e != nil {
				cancel(errTermGone)
				return
			}
			if kind == websocket.MessageBinary {
				lastInput.Store(time.Now().UnixNano())
				if _, e = term.Write(data); e != nil {
					cancel(errTermExit)
					return
				}
				continue
			}
			var m terminalMessage
			if json.Unmarshal(data, &m) == nil && m.Type == "resize" {
				_ = term.Resize(min(max(m.Cols, 2), 500), min(max(m.Rows, 2), 500))
			}
		}
	}()
	go func() { // host to browser; a slow browser throttles the host through SSH windows
		buffer := make([]byte, terminalFrameSize)
		for {
			n, e := term.Read(buffer)
			if n > 0 {
				out, stop := context.WithTimeout(transport, 30*time.Second)
				we := ws.Write(out, websocket.MessageBinary, buffer[:n])
				stop()
				if we != nil {
					cancel(errTermGone)
					return
				}
			}
			if e != nil {
				cancel(errTermExit)
				return
			}
		}
	}()
	gate := a.gate(r)
	check := time.NewTicker(a.terminals.check)
	defer check.Stop()
	ping := time.NewTicker(terminalPing)
	defer ping.Stop()
	for ctx.Err() == nil {
		select {
		case <-ctx.Done():
		case <-check.C:
			if e := gate(); e != nil {
				cancel(e)
			} else if time.Since(time.Unix(0, lastInput.Load())) > a.terminals.idle {
				cancel(errTermIdle)
			}
		case <-ping.C:
			out, stop := context.WithTimeout(transport, 15*time.Second)
			if ws.Ping(out) != nil {
				cancel(errTermGone)
			}
			stop()
		}
	}
	reason = context.Cause(ctx)
	term.Close()
	record()
	if reason != errTermGone {
		send(terminalMessage{Type: "closed", Reason: reason.Error()})
		ws.Close(websocket.StatusNormalClosure, "")
	}
}
