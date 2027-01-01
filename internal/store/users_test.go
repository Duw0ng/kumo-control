package store

import (
	"bytes"
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/security"
)

func TestUserRecords(t *testing.T) {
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
	owner, e := db.UserByName(ctx, "admin")
	if must(e); !owner.Owner() || !owner.Admin || owner.TOTP {
		t.Fatalf("%+v", owner)
	}
	server, _ := security.RandomID()
	id, _ := security.RandomID()
	must(db.Add(ctx, model.Server{ID: server, Name: "u", Host: server[:20], Port: 22, Username: "u", Fingerprint: "f", EncryptedKey: []byte("x"), Control: true}))
	u := model.User{ID: id, Name: "u" + id[:20], MustChange: true, PasswordHash: []byte("h"), Grants: map[string]string{server: "view"}}
	must(db.AddUser(ctx, u))
	if e = db.AddUser(ctx, model.User{ID: "z" + id, Name: u.Name}); !errors.Is(e, ErrNameTaken) {
		t.Fatal(e)
	}
	got, e := db.User(ctx, id)
	if must(e); got.Level(server) != model.LevelView || !got.MustChange || got.TOTP || got.LastLogin != nil {
		t.Fatalf("%+v", got)
	}
	u.Grants = map[string]string{"gone": "view"}
	if e = db.UpdateUser(ctx, u); !errors.Is(e, ErrNotFound) {
		t.Fatal(e)
	}
	if got, _ = db.User(ctx, id); got.Level(server) != model.LevelView {
		t.Fatal("a refused change left something behind")
	}
	now := time.Now().UTC().Truncate(time.Millisecond)
	for _, hash := range []string{"one", "two"} {
		must(db.AddSession(ctx, model.Session{Hash: []byte(id + hash), UserID: id, IP: "1", Agent: "a", CreatedAt: now, ExpiresAt: now.Add(time.Hour)}))
	}
	s, got, e := db.Session(ctx, []byte(id+"one"))
	if must(e); got.ID != id || got.LastLogin == nil || !s.ExpiresAt.Equal(now.Add(time.Hour)) || got.Level(server) != model.LevelView {
		t.Fatalf("%+v %+v", s, got)
	}
	must(db.TouchSession(ctx, s.Hash, now.Add(time.Minute)))
	must(db.SetPassword(ctx, id, []byte("new"), false, s.Hash))
	list, e := db.Sessions(ctx, id)
	if must(e); len(list) != 1 || !bytes.Equal(list[0].Hash, s.Hash) || !list[0].SeenAt.Equal(now.Add(time.Minute)) {
		t.Fatalf("%+v", list)
	}
	must(db.SetPendingTOTP(ctx, id, []byte("p")))
	must(db.EnableTOTP(ctx, id, []byte("s"), 100, [][]byte{[]byte("a"), []byte("b")}))
	for _, c := range []struct {
		step int64
		ok   bool
	}{{100, false}, {99, false}, {101, true}, {101, false}} {
		if ok, e := db.UseTOTP(ctx, id, c.step); e != nil || ok != c.ok {
			t.Fatal(c, ok, e)
		}
	}
	for i, want := range []bool{true, false} {
		if ok, e := db.UseRecovery(ctx, id, []byte("a")); e != nil || ok != want {
			t.Fatal(i, ok, e)
		}
	}
	if got, _ = db.User(ctx, id); !got.TOTP || got.Recovery != 1 || got.Pending != nil {
		t.Fatalf("%+v", got)
	}
	must(db.DisableTOTP(ctx, id))
	// Jobs carry the name of who asked for them.
	must(db.EnqueueJob(ctx, model.Job{ID: id, ServerID: server, ContainerID: "c", Action: "stop", Actor: u.Name, CreatedAt: now}))
	must(db.RecoverJobs(ctx))
	seen := 0
	audits, _ := db.Audits(ctx, 0)
	for _, a := range audits {
		if a.ServerID == server && a.Actor == u.Name {
			seen++
		}
	}
	if seen != 2 {
		t.Fatal(seen)
	}
	u.Disabled, u.Grants = true, nil
	must(db.UpdateUser(ctx, u))
	if _, _, e = db.Session(ctx, s.Hash); !errors.Is(e, ErrNotFound) {
		t.Fatal("session of a disabled account", e)
	}
	for _, e := range []error{db.DeleteUser(ctx, model.OwnerID), db.UpdateUser(ctx, model.User{ID: model.OwnerID, Disabled: true}), db.SetPassword(ctx, model.OwnerID, nil, true, nil)} {
		if !errors.Is(e, ErrNotFound) {
			t.Fatal("the owner was changed", e)
		}
	}
	u.Disabled, u.Grants = false, map[string]string{server: "manage"}
	must(db.UpdateUser(ctx, u))
	must(db.Delete(ctx, server))
	if got, _ = db.User(ctx, id); len(got.Grants) != 0 {
		t.Fatal("permission on a server that is gone")
	}
	must(db.DeleteUser(ctx, id))
	if _, e = db.User(ctx, id); !errors.Is(e, ErrNotFound) {
		t.Fatal(e)
	}
}
