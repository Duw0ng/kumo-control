package store

import (
	"context"
	"errors"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/security"
)

func TestBackupRecords(t *testing.T) {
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
	must(db.Add(ctx, model.Server{ID: server, Name: "b", Host: server[:20], Port: 22, Username: "u", Fingerprint: "f", EncryptedKey: []byte("x")}))
	must(db.SetBackup(ctx, server, true))
	if s, e := db.Get(ctx, server); e != nil || !s.Backup || s.Monitor || s.Terminal {
		t.Fatal(s, e)
	}
	b := model.Backup{ID: server, ServerID: server, ServerName: "b", Container: "db", Engine: "postgres", Paths: []string{"/x"}, StartedAt: time.Now().UTC()}
	must(db.AddBackup(ctx, b))
	if e = db.DeleteBackup(ctx, b.ID); !errors.Is(e, ErrNotFound) {
		t.Fatal("deleted while running", e)
	}
	must(db.InterruptBackups(ctx))
	find := func() *model.Backup {
		list, e := db.Backups(ctx)
		must(e)
		for _, x := range list {
			if x.ID == b.ID {
				return &x
			}
		}
		return nil
	}
	if x := find(); x.Status != model.BackupFailed || !slices.Equal(x.Paths, []string{"/x"}) || x.Error != "interrupted" || x.FinishedAt == nil {
		t.Fatalf("%+v", x)
	}
	b.Status, b.Size, b.DumpSize = model.BackupOK, 5, 1<<33
	must(db.FinishBackup(ctx, b))
	must(db.SetBackupPlan(ctx, model.BackupPlan{ServerID: server, Container: "db", Keep: 7}))
	must(db.SetBackupPlan(ctx, model.BackupPlan{ServerID: server, Container: "db", Keep: 3}))
	plans, e := db.BackupPlans(ctx)
	must(e)
	found := 0
	for _, p := range plans {
		if p.ServerID == server {
			found++
			if p.Keep != 3 {
				t.Fatal(p)
			}
		}
	}
	files := model.BackupPlan{ServerID: server, Container: "db", Keep: 5, Files: true, Paths: []string{"/a", "/b"}}
	must(db.SetBackupPlan(ctx, files)) // next to the one of the database
	plans, _ = db.BackupPlans(ctx)
	if i := slices.IndexFunc(plans, func(p model.BackupPlan) bool { return p.ServerID == server && p.Files }); i < 0 || !slices.Equal(plans[i].Paths, files.Paths) || plans[i].Keep != 5 {
		t.Fatal(plans)
	}
	must(db.DeleteBackupPlan(ctx, server, "db", true))
	if found != 1 {
		t.Fatal(found)
	}
	alert := func() bool {
		_, e := db.OpenAlert(ctx, model.Alert{ServerID: server, Kind: model.AlertBackup, Target: "db"})
		must(e)
		must(db.SetMonitor(ctx, server, false))
		list, e := db.OpenAlerts(ctx)
		must(e)
		return slices.ContainsFunc(list, func(a model.Alert) bool { return a.ServerID == server })
	}
	if !alert() {
		t.Fatal("turning monitoring off closed a backup alert")
	}
	must(db.DeleteBackupPlan(ctx, server, "db", false))
	if list, _ := db.OpenAlerts(ctx); slices.ContainsFunc(list, func(a model.Alert) bool { return a.ServerID == server }) {
		t.Fatal("alert without a plan")
	}
	must(db.SetBackupPlan(ctx, model.BackupPlan{ServerID: server, Container: "db", Keep: 3}))
	must(db.SetBackup(ctx, server, false))
	if e = db.DeleteBackupPlan(ctx, server, "db", false); !errors.Is(e, ErrNotFound) {
		t.Fatal("plan without permission", e)
	}
	must(db.SetBackupPlan(ctx, model.BackupPlan{ServerID: server, Container: "db", Keep: 3}))
	for i := range 12 {
		x := b
		x.ID, _ = security.RandomID()
		x.StartedAt = b.StartedAt.Add(time.Duration(i+1) * time.Second)
		must(db.AddBackup(ctx, x))
		x.Status = model.BackupFailed
		must(db.FinishBackup(ctx, x))
	}
	list, e := db.Backups(ctx)
	must(e)
	failed := 0
	for _, x := range list {
		if x.ServerID == server && x.Status == model.BackupFailed {
			failed++
		}
	}
	if failed != 10 || find() == nil {
		t.Fatal("failed copies kept", failed)
	}
	must(db.Delete(ctx, server))
	if e = db.DeleteBackupPlan(ctx, server, "db", false); !errors.Is(e, ErrNotFound) {
		t.Fatal("the plan outlived its server", e)
	}
	if x := find(); x == nil || x.DumpSize != 1<<33 {
		t.Fatal("the copy must outlive its server", x)
	}
	must(db.DeleteBackup(ctx, b.ID))
}
