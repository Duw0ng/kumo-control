package store

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/security"
)

func TestGitRecords(t *testing.T) {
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
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	server, _ := security.RandomID()
	must(db.Add(ctx, model.Server{ID: server, Name: "g", Host: server[:20], Port: 22, Username: "u", Fingerprint: "f", EncryptedKey: []byte("x"), Control: true}))
	for i := range deploymentsKept + 3 {
		must(db.AddDeployment(ctx, model.Deployment{ID: fmt.Sprint(server, i), ServerID: server, Project: "app", To: "b", Result: model.DeployOK, Auto: i%2 == 0}))
	}
	if list, e := db.Deployments(ctx, server, "app"); e != nil || len(list) != deploymentsKept || list[0].ID != fmt.Sprint(server, deploymentsKept+2) {
		t.Fatal(len(list), e)
	}
	watch := func() *model.GitWatch {
		list, e := db.GitWatches(ctx)
		must(e)
		for _, w := range list {
			if w.ServerID == server {
				return &w
			}
		}
		return nil
	}
	must(db.SaveGitWatch(ctx, model.GitWatch{ServerID: server, Project: "app"}))
	if watch() != nil {
		t.Fatal("saving turned it on")
	}
	must(db.AddGitWatch(ctx, server, "app"))
	now := time.Now()
	must(db.SaveGitWatch(ctx, model.GitWatch{ServerID: server, Project: "app", NextAt: now, CheckedAt: &now, Failed: "c", Error: "git_failed", Failures: 2}))
	must(db.AddGitWatch(ctx, server, "app")) // already on: keeps what it knows
	if w := watch(); w == nil || w.Failed != "c" || w.Failures != 2 || w.CheckedAt == nil {
		t.Fatalf("%+v", w)
	}
	j := model.Job{ID: server, ServerID: server, ContainerID: "app", Project: "app", Action: model.JobUpdate, Auto: true, CreatedAt: now}
	must(db.EnqueueJob(ctx, j))
	if got, e := db.GetJob(ctx, j.ID); e != nil || !got.Auto {
		t.Fatal(got, e)
	}
	must(db.RecoverJobs(ctx))
	audits, e := db.Audits(ctx, 0)
	must(e)
	seen := 0
	for _, a := range audits {
		if a.ServerID == server && a.Actor == "kumo" && a.Action == "project.update" {
			seen++
		}
	}
	if seen != 2 {
		t.Fatal(seen)
	}
	_, e = db.OpenAlert(ctx, model.Alert{ServerID: server, Kind: model.AlertDeploy, Target: "app"})
	must(e)
	must(db.SetGitHook(ctx, server, "app", "h1"))
	must(db.SaveGitWatch(ctx, model.GitWatch{ServerID: server, Project: "app", NextAt: now.Add(time.Hour)}))
	must(db.WakeGitWatch(ctx, ""))
	must(db.WakeGitWatch(ctx, "other"))
	if w := watch(); w.Hook != "h1" || !w.Hooked || !w.NextAt.After(now.Add(time.Minute)) {
		t.Fatal("saving a check lost the webhook, or another one woke it", w)
	}
	must(db.WakeGitWatch(ctx, "h1"))
	if w := watch(); w.NextAt.After(time.Now().Add(time.Minute)) {
		t.Fatal("not woken", w)
	}
	if e := db.SetGitHook(ctx, server, "none", "h"); !errors.Is(e, ErrNotFound) {
		t.Fatal(e)
	}
	must(db.DeleteGitWatch(ctx, server, "app"))
	open, _ := db.OpenAlerts(ctx)
	for _, a := range open {
		if a.ServerID == server {
			t.Fatal("alert left open")
		}
	}
	must(db.Delete(ctx, server))
}
