package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"
)

// gate keeps changes out while Kumo is replaced or moved. Entering and closing
// share one lock: a change is either counted before the gate closes, and waited
// for, or refused.
type gate struct {
	mu     sync.Mutex
	closed bool
	inside int
}

var errMaintenance = errors.New("Kumo is being updated or moved; try again in a minute")

func (g *gate) enter() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.closed {
		return false
	}
	g.inside++
	return true
}
func (g *gate) leave() {
	g.mu.Lock()
	g.inside--
	g.mu.Unlock()
}
func (g *gate) open() {
	g.mu.Lock()
	g.closed = false
	g.mu.Unlock()
}

// close refuses what comes from now on and waits for what is inside.
func (g *gate) close(ctx context.Context, wait time.Duration) bool {
	g.mu.Lock()
	if g.closed {
		g.mu.Unlock()
		return false
	}
	g.closed = true
	g.mu.Unlock()
	for end := time.Now().Add(wait); ; {
		g.mu.Lock()
		left := g.inside
		g.mu.Unlock()
		if left == 0 {
			return true
		}
		if ctx.Err() != nil || time.Now().After(end) {
			g.open()
			return false
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// changes tells whether a route alters something or holds a server. The ones
// that close the gate do not count themselves.
func changes(x route) bool {
	if strings.HasSuffix(x.path, "/terminal") {
		return true
	}
	return x.method != http.MethodGet && !strings.HasPrefix(x.path, "/update") && !strings.HasPrefix(x.path, "/home") && x.path != "/servers/{id}/home"
}
