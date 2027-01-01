package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/remote"
	"github.com/coder/websocket"
)

// Live views only read. They need a session, like the views they extend, but
// each one holds an SSH connection, so their number is limited.
const (
	maxStreams = 8
	usageEvery = 5 * time.Second
)

var (
	errStreamGone = errors.New("container_removed")
	errStreamDone = errors.New("done")
)

// isStream recognizes long-lived requests, which own their time limits.
func isStream(r *http.Request) bool {
	return r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/api/v1/servers/") &&
		(strings.HasSuffix(r.URL.Path, "/terminal") || strings.HasSuffix(r.URL.Path, "/stream"))
}

type streamMessage struct {
	Type       string                 `json:"type"`
	Metrics    *model.Metrics         `json:"metrics,omitempty"`
	Sizes      map[string]int64       `json:"sizes,omitempty"`
	Containers []model.ContainerUsage `json:"containers,omitempty"`
	Reason     string                 `json:"reason,omitempty"`
	Code       string                 `json:"code,omitempty"`
	Message    string                 `json:"message,omitempty"`
}

// streamSink writes to one browser. A slow browser slows the host down through
// the SSH window; one that stops reading is dropped.
type streamSink struct {
	ctx context.Context
	ws  *websocket.Conn
}

func (s streamSink) write(kind websocket.MessageType, data []byte) error {
	ctx, stop := context.WithTimeout(s.ctx, 30*time.Second)
	defer stop()
	return s.ws.Write(ctx, kind, data)
}
func (s streamSink) send(m streamMessage) error {
	raw, e := json.Marshal(m)
	if e != nil {
		return e
	}
	return s.write(websocket.MessageText, raw)
}

func (a *API) usageStream(w http.ResponseWriter, r *http.Request) {
	a.stream(w, r, "", "", func(ctx context.Context, s model.Server, key []byte, out streamSink) error {
		return a.remote.WatchUsage(ctx, s, key, usageEvery, func(u model.LiveSample) error {
			return out.send(streamMessage{Type: "usage", Metrics: &u.Metrics, Containers: u.Containers})
		})
	})
}

func (a *API) logStream(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("container")
	if !remote.ValidContainerID(id) {
		failCode(w, 400, "invalid_container", "Invalid container ID")
		return
	}
	a.stream(w, r, "container.logs", id, func(ctx context.Context, s model.Server, key []byte, out streamSink) error {
		return a.remote.FollowLogs(ctx, s, key, id,
			func(b []byte) error { return out.write(websocket.MessageBinary, b) },
			func(state string) error { return out.send(streamMessage{Type: state}) })
	})
}

// stream runs a read-only watch over a WebSocket until the browser leaves, the
// session ends, the server is unlinked or Kumo stops.
func (a *API) stream(w http.ResponseWriter, r *http.Request, action, target string, run func(context.Context, model.Server, []byte, streamSink) error) {
	if r.Header.Get("Origin") != a.origin {
		failCode(w, 403, "origin_forbidden", "Request origin is not allowed")
		return
	}
	life, stopLife := context.WithTimeoutCause(context.WithoutCancel(r.Context()), terminalMaxAge, errTermAge)
	defer stopLife()
	ctx, cancel := context.WithCancelCause(life)
	defer cancel(nil)
	entry, ok := a.streams.add(r, r.PathValue("id"), required(r), cancel)
	if !ok {
		failCode(w, 429, "stream_limit", "Too many live views")
		return
	}
	defer a.streams.remove(entry)
	lookup, stopLookup := context.WithTimeout(ctx, 5*time.Second)
	defer stopLookup()
	short := r.WithContext(lookup)
	s, key, ok := a.getKey(w, short)
	if !ok {
		return
	}
	defer clear(key)
	if action != "" {
		if !a.begin(w, short, action, s.ID, target) {
			return
		}
	}
	reason := errTermGone
	// Recorded before the closing handshake, which a silent browser can delay.
	record := sync.OnceFunc(func() {
		if action == "" {
			return
		}
		result := reason.Error()
		if reason == errTermGone { // the viewer simply left
			result = "ok"
		}
		done, stop := context.WithTimeout(context.WithoutCancel(r.Context()), 3*time.Second)
		defer stop()
		a.audit(done, action, s.ID, target, result)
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
	// Separate from ctx: cancelling a write drops the connection before the
	// browser learns why the view ended. The browser never sends data.
	transport, stopTransport := context.WithCancel(context.Background())
	defer stopTransport()
	browser := ws.CloseRead(transport)
	gate := a.gate(r)
	go func() {
		check, ping := time.NewTicker(a.streams.check), time.NewTicker(terminalPing)
		defer check.Stop()
		defer ping.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-browser.Done():
				cancel(errTermGone)
				return
			case <-check.C:
				if e := gate(); e != nil {
					cancel(e)
				}
			case <-ping.C:
				wait, stop := context.WithTimeout(transport, 15*time.Second)
				if ws.Ping(wait) != nil {
					cancel(errTermGone)
				}
				stop()
			}
		}
	}()
	sink := streamSink{transport, ws}
	e = run(ctx, s, key, sink)
	switch {
	case ctx.Err() != nil:
		reason = context.Cause(ctx)
	case e == nil:
		reason = errStreamDone
	case errors.Is(e, remote.ErrGone):
		reason = errStreamGone
	default:
		reason = errors.New("failed")
		record()
		code, message := remote.ErrorInfo(e)
		sink.send(streamMessage{Type: "error", Code: code, Message: message})
		ws.Close(websocket.StatusNormalClosure, "")
		return
	}
	record()
	if reason != errTermGone {
		sink.send(streamMessage{Type: "closed", Reason: reason.Error()})
		ws.Close(websocket.StatusNormalClosure, "")
	}
}
