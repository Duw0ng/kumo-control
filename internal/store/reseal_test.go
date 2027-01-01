package store

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/security"
)

func TestResealIsAllOrNothing(t *testing.T) {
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
	a, _ := security.RandomID()
	for _, id := range []string{"a" + a[1:], "b" + a[1:]} {
		if e = db.Add(ctx, model.Server{ID: id, Name: "r", Host: id[:20], Port: 22, Username: "u", Fingerprint: "f", EncryptedKey: []byte("old " + id[:1])}); e != nil {
			t.Fatal(e)
		}
		defer db.Delete(context.Background(), id)
	}
	mine := func(fail bool) func(string, []byte) ([]byte, bool, error) {
		return func(label string, sealed []byte) ([]byte, bool, error) {
			if !strings.HasSuffix(label, a[1:]) || strings.HasPrefix(string(sealed), "new") {
				return sealed, false, nil
			}
			if fail && label[0] == 'b' {
				return nil, false, errors.New("wrong key")
			}
			return append([]byte("new "), label[0]), true, nil
		}
	}
	read := func() string {
		x, _ := db.Get(ctx, "a"+a[1:])
		y, _ := db.Get(ctx, "b"+a[1:])
		return string(x.EncryptedKey) + string(y.EncryptedKey)
	}
	if _, e = db.Reseal(ctx, mine(true)); e == nil || read() != "old aold b" {
		t.Fatal("half changed", e, read())
	}
	if n, e := db.Reseal(ctx, mine(false)); e != nil || n != 2 || read() != "new anew b" {
		t.Fatal(n, e, read())
	}
	if n, e := db.Reseal(ctx, mine(false)); e != nil || n != 0 {
		t.Fatal("not stable", n, e)
	}
}
