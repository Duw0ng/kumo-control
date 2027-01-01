package store

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/security"
)

func TestBatchesAndRetention(t *testing.T) {
	url := os.Getenv("KUMO_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("KUMO_TEST_DATABASE_URL not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, e := Open(ctx, url)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	id := func() string { s, _ := security.RandomID(); return s }
	server := id()
	if e = db.Add(ctx, model.Server{ID: server, Name: "b", Host: server[:20], Port: 22, Username: "u", Fingerprint: "f", EncryptedKey: []byte("x"), Control: true}); e != nil {
		t.Fatal(e)
	}
	now := time.Now().UTC()
	batch := func() (string, []model.Job) {
		b, list := id(), []model.Job{}
		for i := range 3 {
			list = append(list, model.Job{ID: id(), ServerID: server, ContainerID: "c", ContainerName: "n", Action: "stop", CreatedAt: now, Batch: b, Project: "shop", Step: i + 1, Steps: 3})
		}
		return b, list
	}
	single := model.Job{ID: id(), ServerID: server, ContainerID: "c", Action: "stop", CreatedAt: now}
	name, list := batch()
	if e = db.EnqueueBatch(ctx, list); e != nil {
		t.Fatal(e)
	}
	// Between two steps nothing else may start, and access cannot change.
	run := func(j model.Job) {
		t.Helper()
		for _, e := range []error{db.PromoteJob(ctx, j.ID), db.TransitionJob(ctx, j.ID, model.JobQueued, model.JobRunning)} {
			if e != nil {
				t.Fatal(e)
			}
		}
		j.Status, j.Detail = model.JobSucceeded, "confirmed"
		if e := db.FinishJob(ctx, j); e != nil {
			t.Fatal(e)
		}
	}
	run(list[0])
	_, other := batch()
	for what, e := range map[string]error{"job": db.EnqueueJob(ctx, single), "batch": db.EnqueueBatch(ctx, other), "unlink": db.Delete(ctx, server), "control": db.SetControl(ctx, server, false), "repeated step": db.PromoteJob(ctx, list[0].ID)} {
		if !errors.Is(e, ErrJobConflict) {
			t.Fatal(what, "slipped in between steps:", e)
		}
	}
	if j, e := db.CancelBatch(ctx, name, "batch_cancelled"); e != nil || j.ID != list[1].ID || j.Project != "shop" || j.Steps != 3 {
		t.Fatal(j, e)
	}
	if _, e = db.CancelBatch(ctx, name, "batch_cancelled"); !errors.Is(e, ErrNotFound) {
		t.Fatal(e)
	}
	if e = db.PromoteJob(ctx, list[1].ID); !errors.Is(e, ErrJobConflict) {
		t.Fatal("cancelled step sent", e)
	}
	// A crash in the middle: nothing is replayed.
	_, list = batch()
	if e = db.EnqueueBatch(ctx, list); e != nil {
		t.Fatal(e)
	}
	if e = db.PromoteJob(ctx, list[0].ID); e != nil {
		t.Fatal(e)
	}
	if e = db.TransitionJob(ctx, list[0].ID, model.JobQueued, model.JobRunning); e != nil {
		t.Fatal(e)
	}
	if e = db.RecoverJobs(ctx); e != nil {
		t.Fatal(e)
	}
	first, _ := db.GetJob(ctx, list[0].ID)
	second, _ := db.GetJob(ctx, list[1].ID)
	if first.Status != model.JobUnknown || second.Status != model.JobFailed || second.Detail != "batch_interrupted" {
		t.Fatal(first, second)
	}
	// Retention removes only what is old, and never an active job.
	if e = db.EnqueueJob(ctx, single); e != nil {
		t.Fatal(e)
	}
	for _, q := range []string{"UPDATE container_jobs SET updated_at=now()-interval '400 days' WHERE id='" + first.ID + "' OR id='" + single.ID + "'",
		"INSERT INTO audit_events(at,actor,action,server_id,target,result) VALUES(now()-interval '400 days','x','x','" + server + "','','ok')"} {
		if _, e = db.pool.Exec(ctx, q); e != nil {
			t.Fatal(e)
		}
	}
	if n, e := db.Prune(ctx, now.AddDate(-1, 0, 0)); e != nil || n != 2 {
		t.Fatal(n, e)
	}
	if _, e = db.GetJob(ctx, single.ID); e != nil {
		t.Fatal("active job removed", e)
	}
	if _, e = db.GetJob(ctx, second.ID); e != nil {
		t.Fatal("recent job removed", e)
	}
	single.Status, single.Detail = model.JobFailed, "dispatch_not_started"
	if e = db.FinishJob(ctx, single); e != nil {
		t.Fatal(e)
	}
}
