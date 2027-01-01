package store

import (
	"context"
	"errors"
	"log"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrLeaseLost means this process can no longer prove that it is the only
// controller of the database, so it must not start new mutations.
var ErrLeaseLost = errors.New("controller lease lost")

const leaseKey = 772104
const leaseInterval = 5 * time.Second

// lease holds a session-level advisory lock. PostgreSQL drops the lock when the
// session ends (restart, failover, network loss), so owning it once at startup
// is not enough: it is re-checked periodically and before each admission.
type lease struct {
	mu   sync.Mutex
	pool *pgxpool.Pool
	conn *pgxpool.Conn
	held bool
	stop context.CancelFunc
	done chan struct{}
}

// check verifies the current session or tries to regain the lock.
func (l *lease) check(ctx context.Context) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.conn != nil {
		if e := l.conn.Ping(ctx); e == nil {
			return nil
		}
		l.drop()
	}
	conn, e := l.pool.Acquire(ctx)
	if e != nil {
		return ErrLeaseLost
	}
	var locked bool
	if e = conn.QueryRow(ctx, "SELECT pg_try_advisory_lock($1)", leaseKey).Scan(&locked); e != nil || !locked {
		conn.Release()
		return ErrLeaseLost
	}
	l.conn = conn
	if !l.held {
		log.Print("controller lease acquired")
	}
	l.held = true
	return nil
}

// drop closes the session instead of returning it to the pool, so a
// half-broken connection can never keep the lock under another user.
func (l *lease) drop() {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	// Closing alone frees the lock a moment later, too late for a quick restart.
	_, _ = l.conn.Exec(ctx, "SELECT pg_advisory_unlock_all()")
	_ = l.conn.Conn().Close(ctx)
	l.conn.Release()
	l.conn = nil
	if l.held {
		log.Print("controller lease lost; new container actions are blocked")
	}
	l.held = false
}

// first waits a little for a previous Kumo that is still closing.
func (l *lease) first(ctx context.Context) error {
	for try := 0; ; try++ {
		e := l.check(ctx)
		if e == nil || try == 6 {
			return e
		}
		select {
		case <-ctx.Done():
			return e
		case <-time.After(500 * time.Millisecond):
		}
	}
}

func (l *lease) watch(ctx context.Context) {
	defer close(l.done)
	tick := time.NewTicker(leaseInterval)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			probe, cancel := context.WithTimeout(ctx, 3*time.Second)
			_ = l.check(probe)
			cancel()
		}
	}
}

func (l *lease) close() {
	l.stop()
	<-l.done
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.conn != nil {
		l.held = false
		l.drop()
	}
}
