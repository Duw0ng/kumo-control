package store

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/jackc/pgx/v5"
)

// A database restart drops the advisory lock. The controller must notice,
// refuse new jobs while someone else owns the database, and recover after.
func TestLeaseSurvivesSessionLoss(t *testing.T) {
	url := os.Getenv("KUMO_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("requires dedicated PostgreSQL test database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	db, e := Open(ctx, url)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	if other, e := Open(ctx, url); e == nil {
		other.Close()
		t.Fatal("two controllers opened the same database")
	}
	admin, e := pgx.Connect(ctx, url)
	if e != nil {
		t.Fatal(e)
	}
	defer admin.Close(ctx)
	const kill = "SELECT count(pg_terminate_backend(pid)) FROM pg_locks WHERE locktype='advisory' AND objid=772104 AND database=(SELECT oid FROM pg_database WHERE datname=current_database()) AND pid<>pg_backend_pid()"
	var n int
	// Hold the internal mutex so the watcher cannot win the race below.
	db.lease.mu.Lock()
	if e = admin.QueryRow(ctx, kill).Scan(&n); e != nil || n != 1 {
		db.lease.mu.Unlock()
		t.Fatal(n, e)
	}
	var taken bool
	for i := 0; i < 50 && !taken; i++ {
		if e = admin.QueryRow(ctx, "SELECT pg_try_advisory_lock(772104)").Scan(&taken); e != nil {
			t.Fatal(e)
		}
		time.Sleep(20 * time.Millisecond)
	}
	db.lease.mu.Unlock()
	if !taken {
		t.Fatal("rival could not take the released lock")
	}
	if e = db.Ping(ctx); !errors.Is(e, ErrLeaseLost) {
		t.Fatalf("ready while another controller owns the database: %v", e)
	}
	if e = db.EnqueueJob(ctx, model.Job{ID: "x", ServerID: "x"}); !errors.Is(e, ErrLeaseLost) {
		t.Fatalf("job admitted without lease: %v", e)
	}
	if _, e = admin.Exec(ctx, "SELECT pg_advisory_unlock(772104)"); e != nil {
		t.Fatal(e)
	}
	if e = db.Ping(ctx); e != nil {
		t.Fatalf("lease not regained: %v", e)
	}
}
