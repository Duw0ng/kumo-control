package store

import (
	"context"
	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/security"
	"os"
	"testing"
	"time"
)

func TestPostgresIntegration(t *testing.T) {
	url := os.Getenv("KUMO_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("requires dedicated PostgreSQL test database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	db, e := Open(ctx, url)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	if e = db.Ping(ctx); e != nil {
		t.Fatal(e)
	}
	id, e := security.RandomID()
	if e != nil {
		t.Fatal(e)
	}
	s := model.Server{ID: id, Name: "test", Host: id + ".test", Port: 22, Username: "test", Fingerprint: "test", EncryptedKey: []byte{1, 2}, CreatedAt: time.Now()}
	if e = db.Add(ctx, s); e != nil {
		t.Fatal(e)
	}
	defer db.Delete(context.Background(), id)
	got, e := db.Get(ctx, id)
	if e != nil || got.Control || len(got.EncryptedKey) != 2 {
		t.Fatal("get failed", e)
	}
	if e = db.SetControl(ctx, id, true); e != nil {
		t.Fatal(e)
	}
	got, e = db.Get(ctx, id)
	if e != nil || !got.Control {
		t.Fatal("control failed", e)
	}
	for _, want := range []bool{true, false} { // the second write updates the first
		if e = db.SetProtection(ctx, id, "shop-db", want); e != nil {
			t.Fatal(e)
		}
		choices, e := db.Protections(ctx, id)
		if got, stored := choices["shop-db"]; e != nil || !stored || got != want || len(choices) != 1 {
			t.Fatal("protection failed", choices, e)
		}
	}
	if choices, e := db.Protections(ctx, "another"); e != nil || len(choices) != 0 {
		t.Fatal("protection leaked between servers", choices, e)
	}
	if e = db.Audit(ctx, model.Audit{Actor: "test", Action: "test", ServerID: id, Result: "ok", SourceIP: "192.0.2.10"}); e != nil {
		t.Fatal(e)
	}
	events, e := db.Audits(ctx, 0)
	if e != nil {
		t.Fatal(e)
	}
	found := false
	for _, event := range events {
		if event.ServerID == id && event.SourceIP == "192.0.2.10" {
			found = true
		}
	}
	if !found {
		t.Fatal("audit source IP missing")
	}
}

func TestPostgresJobs(t *testing.T) {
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
	id, e := security.RandomID()
	if e != nil {
		t.Fatal(e)
	}
	s := model.Server{ID: id, Name: "job-test", Host: id + ".test", Port: 22, Username: "test", Fingerprint: "test", EncryptedKey: []byte{1}, Control: true, CreatedAt: time.Now()}
	if e = db.Add(ctx, s); e != nil {
		t.Fatal(e)
	}
	defer db.Delete(context.Background(), id)
	newJob := func() model.Job {
		j, e := security.RandomID()
		if e != nil {
			t.Fatal(e)
		}
		return model.Job{ID: j, ServerID: id, ContainerID: "fixture", Action: "stop", Status: model.JobQueued, CreatedAt: time.Now()}
	}
	j := newJob()
	if e = db.EnqueueJob(ctx, j); e != nil {
		t.Fatal(e)
	}
	if e = db.EnqueueJob(ctx, newJob()); e != ErrJobConflict {
		t.Fatalf("expected conflict: %v", e)
	}
	if e = db.SetControl(ctx, id, false); e != ErrJobConflict {
		t.Fatalf("permission changed during action: %v", e)
	}
	if e = db.Delete(ctx, id); e != ErrJobConflict {
		t.Fatalf("server unlinked during action: %v", e)
	}
	if e = db.TransitionJob(ctx, j.ID, model.JobQueued, model.JobRunning); e != nil {
		t.Fatal(e)
	}
	if e = db.SetJobName(ctx, j.ID, "fixture-name"); e != nil {
		t.Fatal(e)
	}
	j.ContainerName = "fixture-name"
	if e = db.TransitionJob(ctx, j.ID, model.JobRunning, model.JobVerifying); e != nil {
		t.Fatal(e)
	}
	j.Status = model.JobSucceeded
	j.Detail = "confirmed"
	j.ObservedState = "exited"
	if e = db.FinishJob(ctx, j); e != nil {
		t.Fatal(e)
	}
	if e = db.FinishJob(ctx, j); e != nil {
		t.Fatal("idempotent outcome retry:", e)
	}
	got, e := db.GetJob(ctx, j.ID)
	if e != nil || got.Status != model.JobSucceeded || got.ObservedState != "exited" || got.ContainerName != "fixture-name" {
		t.Fatal(got, e)
	}
	var events int
	if e = db.pool.QueryRow(ctx, "SELECT count(*) FROM audit_events WHERE server_id=$1 AND result='ok' AND action='container.stop'", id).Scan(&events); e != nil || events != 1 {
		t.Fatalf("outcome count: %d, %v", events, e)
	}
	interrupted := newJob()
	if e = db.EnqueueJob(ctx, interrupted); e != nil {
		t.Fatal(e)
	}
	if e = db.TransitionJob(ctx, interrupted.ID, model.JobQueued, model.JobRunning); e != nil {
		t.Fatal(e)
	}
	if e = db.RecoverJobs(ctx); e != nil {
		t.Fatal(e)
	}
	got, e = db.GetJob(ctx, interrupted.ID)
	if e != nil || got.Status != model.JobUnknown || got.Detail != "interrupted" {
		t.Fatal(got, e)
	}
	if e = db.SetControl(ctx, id, false); e != nil {
		t.Fatal(e)
	}
	if e = db.EnqueueJob(ctx, newJob()); e != ErrControlDisabled {
		t.Fatalf("expected permission denial: %v", e)
	}
}
