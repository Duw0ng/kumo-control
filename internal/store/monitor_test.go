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

func TestMonitoring(t *testing.T) {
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
	must(db.Add(ctx, model.Server{ID: server, Name: "m", Host: server[:20], Port: 22, Username: "u", Fingerprint: "f", EncryptedKey: []byte("x"), Control: true}))
	must(db.SetMonitor(ctx, server, true))
	if s, e := db.Get(ctx, server); e != nil || !s.Monitor || s.Terminal {
		t.Fatal(s, e)
	}
	now := time.Now().UTC().Truncate(time.Hour).Add(-time.Hour)
	for i, cpu := range []float64{10, 30} {
		must(db.AddSample(ctx, server, model.LiveSample{
			Metrics:    model.Metrics{SampledAt: now.Add(time.Duration(i) * time.Minute), CPU: &cpu, Memory: &model.Usage{Used: 5, Total: 10}},
			Containers: []model.ContainerUsage{{ID: "1", Memory: uint64(100 * (i + 1))}, {ID: "unknown", Memory: 9}},
			States:     []model.ContainerBrief{{ID: "1", Name: "app"}},
		}))
	}
	h, e := db.History(ctx, server, "", 24*time.Hour, 600)
	must(e)
	if len(h.Points) != 1 || *h.Points[0].CPU != 20 || *h.Points[0].CPUMax != 30 || h.Points[0].Disk != nil || len(h.Containers) != 1 {
		t.Fatalf("%+v", h)
	}
	h, e = db.History(ctx, server, "app", 24*time.Hour, 600)
	must(e)
	if len(h.Points) != 1 || *h.Points[0].Memory != 150 || h.Points[0].CPU != nil {
		t.Fatalf("%+v", h)
	}

	a := model.Alert{ServerID: server, Kind: model.AlertDown, Target: "app", Value: "v"}
	for i, want := range []bool{true, false} {
		if added, e := db.OpenAlert(ctx, a); e != nil || added != want {
			t.Fatal("alert", i, added, e)
		}
	}
	mine := func() (out []model.Alert) {
		list, e := db.OpenAlerts(ctx)
		must(e)
		for _, a := range list {
			if a.ServerID == server {
				out = append(out, a)
			}
		}
		return out
	}
	must(db.CloseAlert(ctx, mine()[0].ID))
	if added, e := db.OpenAlert(ctx, a); e != nil || !added {
		t.Fatal("a closed alert must be able to open again", e)
	}
	must(db.SetMonitor(ctx, server, false))
	if len(mine()) != 0 {
		t.Fatal("alerts stay open without monitoring")
	}

	job := model.Job{ID: server + "j", ServerID: server, ContainerID: "1", Action: "stop", CreatedAt: now}
	if stopped, e := db.StoppedByKumo(ctx, server, "app"); e != nil || stopped {
		t.Fatal(stopped, e)
	}
	must(db.EnqueueJob(ctx, job))
	job.Status, job.ContainerName, job.Detail = model.JobSucceeded, "app", "confirmed"
	must(db.FinishJob(ctx, job))
	if stopped, e := db.StoppedByKumo(ctx, server, "app"); e != nil || !stopped {
		t.Fatal(stopped, e)
	}

	c := model.WebCheck{ID: server, URL: "https://" + server}
	must(db.AddCheck(ctx, c))
	if e = db.AddCheck(ctx, model.WebCheck{ID: server + "2", URL: c.URL}); !errors.Is(e, ErrLimit) {
		t.Fatal("duplicate accepted", e)
	}
	c.CheckedAt, c.Error, c.Failures = &now, "dns", 2
	must(db.SaveCheck(ctx, c))
	if added, e := db.OpenAlert(ctx, model.Alert{CheckID: c.ID, Kind: model.AlertWeb}); e != nil || !added {
		t.Fatal(e)
	}
	must(db.DeleteCheck(ctx, c.ID))
	if e = db.DeleteCheck(ctx, c.ID); !errors.Is(e, ErrNotFound) {
		t.Fatal(e)
	}
	must(db.SetSetting(ctx, server, []byte("v")))
	if v, e := db.Setting(ctx, server); e != nil || string(v) != "v" {
		t.Fatal(v, e)
	}
	must(db.SetSetting(ctx, server, nil))
	if v, e := db.Setting(ctx, server); e != nil || v != nil {
		t.Fatal(v, e)
	}
	must(db.PruneMonitor(ctx, time.Now(), time.Now()))
	must(db.Delete(ctx, server))
}
