package backup

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/remote"
)

func TestTestOfACopy(t *testing.T) {
	s, db, h := fixture(t)
	b, _ := s.Start("ana", "srv", "shop-db", nil)
	s.wg.Wait()
	run := func(want string, alerts int) {
		t.Helper()
		if e := s.Test("ana", b.ID); e != nil {
			t.Fatal(e)
		}
		s.wg.Wait()
		got := db.list[0].Tested
		if got == nil || got.Error != want || got.At.IsZero() || len(db.alerts) != alerts || s.Testing() != "" {
			t.Fatalf("%+v %v", got, db.alerts)
		}
	}
	run("backup_disabled", 0) // it runs a container: that is container control
	db.server.Control = true
	run("", 0)
	if h.tried != "id-now postgres "+h.dump {
		t.Fatal("other data was tested")
	}
	h.try = remote.ErrTestRoom
	run("test_room", 0) // says nothing about the copy
	h.try = remote.ErrTestBroken
	run("test_broken", 1)
	h.try = nil
	run("", 0)
	if e := s.Test("ana", strings.Repeat("0", 64)); e != ErrMissing {
		t.Fatal(e)
	}
}

func TestWhichCopyIsTested(t *testing.T) {
	now := time.Now()
	ago := func(days int) time.Time { return now.Add(-time.Duration(days) * 24 * time.Hour) }
	tested := func(days int, failure string) *model.Tested { return &model.Tested{At: ago(days), Error: failure} }
	plans := []model.BackupPlan{{ServerID: "s", Container: "db"}, {ServerID: "s", Container: "db", Files: true}}
	copied := func(id string, days int, files bool, x *model.Tested) model.Backup {
		b := model.Backup{ID: id, ServerID: "s", Container: "db", Status: model.BackupOK, StartedAt: ago(days), Tested: x}
		if files {
			b.Engine = model.EngineFiles
		}
		return b
	}
	for want, list := range map[string][]model.Backup{
		"new":    {copied("new", 0, false, nil), copied("old", 1, false, tested(8, ""))},
		"":       {copied("new", 0, false, nil), copied("old", 1, false, tested(6, "")), copied("other", 3, false, nil)},
		"again":  {copied("again", 1, false, tested(2, "test_room"))},
		"folder": {copied("new", 0, false, tested(0, "")), copied("folder", 0, true, nil)},
	} {
		if b, ok := toTest(now, plans, list); b.ID != want || ok != (want != "") {
			t.Errorf("%q: %q", want, b.ID)
		}
	}
	big := copied("big", 0, false, nil)
	big.DumpSize = 2 << 30
	if _, ok := toTest(now, plans, []model.Backup{big}); ok {
		t.Error("a very large one by itself")
	}
}

func TestCountFiles(t *testing.T) {
	pack := &bytes.Buffer{}
	z := gzip.NewWriter(pack)
	w := tar.NewWriter(z)
	w.WriteHeader(&tar.Header{Name: "d/", Typeflag: tar.TypeDir, Mode: 0o755})
	for _, n := range []string{"d/a", "d/b"} {
		w.WriteHeader(&tar.Header{Name: n, Size: 3, Mode: 0o644})
		w.Write([]byte("abc"))
	}
	w.Close()
	z.Close()
	if n, e := countFiles(context.Background(), bytes.NewReader(pack.Bytes())); n != 2 || e != nil {
		t.Error(n, e)
	}
	if _, e := countFiles(context.Background(), bytes.NewReader(pack.Bytes()[:pack.Len()-12])); e != ErrVerify {
		t.Error(e)
	}
}
