package store

import (
	"bytes"
	"context"
	"errors"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/security"
	"github.com/jackc/pgx/v5/pgxpool"
)

// spare opens a database of its own: importing replaces everything.
func spare(t *testing.T, ctx context.Context) *Postgres {
	raw := os.Getenv("KUMO_TEST_DATABASE_URL")
	if raw == "" {
		t.Skip("KUMO_TEST_DATABASE_URL not set")
	}
	id, _ := security.RandomID()
	name := "kumo_export_" + id[:12]
	admin, e := pgxpool.New(ctx, raw)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = admin.Exec(ctx, "CREATE DATABASE "+name); e != nil {
		admin.Close()
		t.Skip("cannot create a database here:", e)
	}
	u, _ := url.Parse(raw)
	u.Path = "/" + name
	db, e := Open(ctx, u.String())
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		db.Close()
		admin.Exec(context.Background(), "DROP DATABASE "+name+" WITH (FORCE)")
		admin.Close()
	})
	return db
}

func TestExportAndImport(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	a, b := spare(t, ctx), spare(t, ctx)
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	now := time.Now().UTC()
	// Tabs, line ends and backslashes are what the text of COPY escapes.
	must(a.Add(ctx, model.Server{ID: "s1", Name: "casa\t\\N\nñ", Host: "10.0.0.1", Port: 22, Username: "u", Fingerprint: "f", EncryptedKey: []byte{0, 1, '\n', 255}}))
	must(a.SetControl(ctx, "s1", true))
	must(a.SetProtection(ctx, "s1", "db", false))
	must(a.AddUser(ctx, model.User{ID: "u2", Name: "ana", PasswordHash: []byte("h"), Grants: map[string]string{"s1": "view"}}))
	must(a.AddSession(ctx, model.Session{Hash: []byte("x"), UserID: "u2", CreatedAt: now, SeenAt: now, ExpiresAt: now.Add(time.Hour)}))
	must(a.SetSetting(ctx, "notify.discord", []byte("sealed")))
	must(a.SetSetting(ctx, "home.server", []byte("{}")))
	for range 3 {
		must(a.Audit(ctx, model.Audit{Actor: "admin", Action: "x", ServerID: "s1", Result: "ok"}))
	}
	must(a.EnqueueJob(ctx, model.Job{ID: "j1", ServerID: "s1", ContainerID: "c", Action: "stop", Status: model.JobQueued, CreatedAt: now, UpdatedAt: now}))
	var file bytes.Buffer
	must(a.Export(ctx, &file))

	must(b.Audit(ctx, model.Audit{Actor: "before", Action: "x", Result: "ok"}))
	for _, cut := range []int{0, 10, file.Len() / 2, file.Len() - 1} {
		if e := b.Import(ctx, bytes.NewReader(file.Bytes()[:cut]), false); e == nil {
			t.Fatal("accepted half a copy", cut)
		}
	}
	if list, e := b.Audits(ctx, 0); e != nil || len(list) != 1 || list[0].Actor != "before" {
		t.Fatal("a failed copy changed something", list, e)
	}
	must(b.Import(ctx, bytes.NewReader(file.Bytes()), false))
	s, e := b.Get(ctx, "s1")
	if e != nil || s.Name != "casa\t\\N\nñ" || !bytes.Equal(s.EncryptedKey, []byte{0, 1, '\n', 255}) {
		t.Fatal(s, e)
	}
	if u, e := b.User(ctx, "u2"); e != nil || u.Grants["s1"] != "view" {
		t.Fatal(u, e)
	}
	if list, _ := b.Sessions(ctx, "u2"); len(list) != 0 {
		t.Fatal("the sessions travelled")
	}
	if v, _ := b.Setting(ctx, "home.server"); len(v) != 0 {
		t.Fatal("the new one believes that it lives elsewhere")
	}
	if v, _ := b.Setting(ctx, "notify.discord"); string(v) != "sealed" {
		t.Fatal("setting lost")
	}
	if list, _ := b.ListJobs(ctx); len(list) != 0 {
		t.Fatal("a job in progress travelled", list)
	}
	must(b.Audit(ctx, model.Audit{Actor: "after", Action: "x", Result: "ok"})) // the counter goes on
	if list, _ := b.Audits(ctx, 0); list[0].Actor != "after" {
		t.Fatal(list)
	}
	if e = b.Import(ctx, bytes.NewReader(file.Bytes()), false); !errors.Is(e, ErrNotEmpty) {
		t.Fatal("replaced a Kumo in use", e)
	}
	must(b.Import(ctx, bytes.NewReader(file.Bytes()), true))
	old := bytes.Replace(file.Bytes(), []byte(`"schema":`), []byte(`"schema":9`), 1)
	if e = b.Import(ctx, bytes.NewReader(old), true); !errors.Is(e, ErrExportVersion) {
		t.Fatal(e)
	}
}

// A table that others point to has to be read before them.
func TestExportOrder(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	db := spare(t, ctx)
	rows, e := db.pool.Query(ctx, "SELECT DISTINCT confrelid::regclass::text FROM pg_constraint WHERE contype='f'")
	if e != nil {
		t.Fatal(e)
	}
	defer rows.Close()
	for rows.Next() {
		name, known := "", false
		if e = rows.Scan(&name); e != nil {
			t.Fatal(e)
		}
		for _, x := range firstTables {
			known = known || x == name
		}
		if !known {
			t.Error("add to firstTables:", name)
		}
	}
}
