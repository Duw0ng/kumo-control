package backup

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/remote"
	"github.com/Duw0ng/kumo-control/internal/security"
	"github.com/Duw0ng/kumo-control/internal/store"
)

type memory struct {
	store.BackupStore
	store.MonitorStore
	mu      sync.Mutex
	server  model.Server
	list    []model.Backup
	plans   []model.BackupPlan
	alerts  []model.Alert
	audits  []model.Audit
	setting []byte
}

func (m *memory) Ping(context.Context) error { return nil }
func (m *memory) Get(context.Context, string) (model.Server, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.server, nil
}
func (m *memory) Audit(_ context.Context, a model.Audit) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.audits = append(m.audits, a)
	return nil
}
func (m *memory) Backups(context.Context) ([]model.Backup, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.list), nil
}
func (m *memory) AddBackup(_ context.Context, b model.Backup) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.list = append([]model.Backup{b}, m.list...)
	return nil
}
func (m *memory) FinishBackup(_ context.Context, b model.Backup) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.list {
		if m.list[i].ID == b.ID {
			m.list[i] = b
		}
	}
	return nil
}
func (m *memory) DeleteBackup(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.list = slices.DeleteFunc(m.list, func(b model.Backup) bool { return b.ID == id })
	return nil
}
func (m *memory) SetTested(_ context.Context, id string, t model.Tested) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.list {
		if m.list[i].ID == id {
			m.list[i].Tested = &t
		}
	}
	return nil
}
func (m *memory) InterruptBackups(context.Context) error { return nil }
func (m *memory) BackupPlans(context.Context) ([]model.BackupPlan, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.plans), nil
}
func (m *memory) SetBackupPlan(_ context.Context, p model.BackupPlan) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.plans = []model.BackupPlan{p}
	return nil
}
func (m *memory) OpenAlerts(context.Context) ([]model.Alert, error) { return m.alerts, nil }
func (m *memory) OpenAlert(_ context.Context, a model.Alert) (bool, error) {
	m.alerts = append(m.alerts, a)
	return true, nil
}
func (m *memory) CloseAlert(context.Context, int64) error { m.alerts = nil; return nil }

type host struct {
	mu   sync.Mutex
	dump string
	err  error
	id   string
	hold chan struct{}

	paths    []string
	restored []byte
	try      error
	tried    string
	aside    string
}

func (h *host) TryRestore(_ context.Context, _ model.Server, _ []byte, id, engine, name string, size int64, in io.Reader) (model.Tested, error) {
	z, e := gzip.NewReader(in)
	if e != nil {
		return model.Tested{}, e
	}
	b, _ := io.ReadAll(z)
	h.tried = id + " " + engine + " " + string(b)
	return model.Tested{Tables: 3}, h.try
}
func (h *host) Snapshot(context.Context, model.Server, []byte) (model.Snapshot, error) {
	return model.Snapshot{DockerAvailable: true, Containers: []model.Container{{ID: "id-now", Name: "shop-db", Image: "postgres:16", State: "running"}, {ID: "x", Name: "web", Image: "caddy", State: "running"}, {ID: "y", Name: "old-db", Image: "postgres:16", State: "exited"}}}, nil
}
func (h *host) DumpDatabase(ctx context.Context, _ model.Server, _ []byte, id, _ string, out io.Writer) error {
	if h.hold != nil {
		select {
		case <-h.hold:
		case <-ctx.Done():
			return remote.ErrTimeout
		}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.id = id
	io.WriteString(out, h.dump)
	return h.err
}

const complete = "SECRET ROW\n--\n-- PostgreSQL database cluster dump complete\n--\n"

func fixture(t *testing.T) (*Service, *memory, *host) {
	v, e := security.NewVault(base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if e != nil {
		t.Fatal(e)
	}
	key, _ := v.Seal("srv", []byte("k"))
	db := &memory{server: model.Server{ID: "srv", Name: "VM", Backup: true, EncryptedKey: key}}
	h := &host{dump: strings.Repeat("filler\n", 50000) + complete}
	return New(db, h, v, filepath.Join(t.TempDir(), "copies")), db, h
}
func files(t *testing.T, s *Service) int {
	list, _ := os.ReadDir(s.Dir)
	return len(list)
}

func TestManualBackupRoundTrip(t *testing.T) {
	s, db, h := fixture(t)
	b, e := s.Start("ana", "srv", "shop-db", nil)
	if e != nil {
		t.Fatal(e)
	}
	s.wg.Wait()
	done := db.list[0]
	if done.Status != model.BackupOK || done.DumpSize != int64(len(h.dump)) || done.Size == 0 || h.id != "id-now" {
		t.Fatalf("%+v", done)
	}
	raw, _ := os.ReadFile(filepath.Join(s.Dir, b.ID+".kumobak"))
	if bytes.Contains(raw, []byte("SECRET")) {
		t.Fatal("not encrypted")
	}
	_, r, e := s.Open(context.Background(), b.ID)
	if e != nil {
		t.Fatal(e)
	}
	defer r.Close()
	zip, e := gzip.NewReader(r)
	if e != nil {
		t.Fatal(e)
	}
	if sql, e := io.ReadAll(zip); e != nil || string(sql) != h.dump {
		t.Fatal(len(sql), e)
	}
	var recovered bytes.Buffer
	if e = Decrypt(s.Vault, bytes.NewReader(raw), &recovered); e != nil || recovered.Len() == 0 {
		t.Fatal(e)
	}
	if len(db.audits) != 2 || db.audits[1].Result != "ok" {
		t.Fatal(db.audits)
	}
	if e = s.Delete(context.Background(), b.ID); e != nil || files(t, s) != 0 || len(db.list) != 0 {
		t.Fatal(e)
	}
}

func TestIncompleteDumpIsNeverGood(t *testing.T) {
	for want, set := range map[string]func(*host){
		"backup_unverified": func(h *host) { h.dump = "CREATE TABLE a();\n" }, // tool ended without its last line
		"backup_dump":       func(h *host) { h.err = remote.ErrDump },         // last line present, exit code not zero
	} {
		s, db, h := fixture(t)
		set(h)
		if _, e := s.Start("ana", "srv", "shop-db", nil); e != nil {
			t.Fatal(e)
		}
		s.wg.Wait()
		if b := db.list[0]; b.Status != model.BackupFailed || b.Error != want || files(t, s) != 0 {
			t.Fatalf("%s: %+v, %d files", want, b, files(t, s))
		}
	}
}

func TestStartRefusals(t *testing.T) {
	s, db, h := fixture(t)
	for name, want := range map[string]error{"none": ErrMissing, "web": ErrEngine, "old-db": ErrMissing} {
		if _, e := s.Start("ana", "srv", name, nil); !errors.Is(e, want) {
			t.Error(name, e)
		}
	}
	h.hold = make(chan struct{})
	if _, e := s.Start("ana", "srv", "shop-db", nil); e != nil {
		t.Fatal(e)
	}
	if _, e := s.Start("ana", "srv", "shop-db", nil); !errors.Is(e, ErrBusy) {
		t.Fatal(e)
	}
	close(h.hold)
	s.wg.Wait()
	db.server.Backup = false
	if _, e := s.Start("ana", "srv", "shop-db", nil); !errors.Is(e, ErrPermission) {
		t.Fatal(e)
	}
	s.Dir = ""
	if _, e := s.Start("ana", "srv", "shop-db", nil); !errors.Is(e, ErrDisabled) {
		t.Fatal(e)
	}
}

func TestScheduleKeepsNewestAndAlertsOnce(t *testing.T) {
	s, db, h := fixture(t)
	told := []bool{}
	s.Alert = func(_ string, _ model.Alert, open bool) { told = append(told, open) }
	if _, e := s.Start("ana", "srv", "shop-db", nil); e != nil {
		t.Fatal(e)
	}
	s.wg.Wait()
	manual := db.list[0].ID
	start := time.Now().Add(-50 * time.Hour).Truncate(time.Minute)
	plan := func(at time.Time) {
		db.plans = []model.BackupPlan{{ServerID: "srv", Container: "shop-db", Keep: 2, NextAt: at}}
	}
	run := func() { t.Helper(); s.due(time.Now()); s.wg.Wait() }
	for range 4 {
		plan(start)
		run()
	}
	next := db.plans[0].NextAt
	if !next.After(time.Now()) || next.Sub(start)%every != 0 {
		t.Fatal("the hour moved", next)
	}
	if len(db.list) != 3 || db.list[2].ID != manual || files(t, s) != 3 {
		t.Fatal("wrong copies kept", len(db.list), files(t, s))
	}
	before := len(db.list)
	run() // not due
	if len(db.list) != before {
		t.Fatal("ran before its time")
	}
	h.err = remote.ErrDump
	for range 2 {
		plan(start)
		run()
		if len(db.alerts) > 1 && len(told) > 1 {
			break
		}
	}
	if db.plans[0].NextAt.Sub(time.Now()) > retry || !told[0] {
		t.Fatal("no early retry or alert", told)
	}
	ok := 0
	for _, b := range db.list {
		if b.Status == model.BackupOK {
			ok++
		}
	}
	if ok != 3 {
		t.Fatal("a failure removed good copies", ok)
	}
	h.err = nil
	plan(start)
	run()
	if told[len(told)-1] || len(db.alerts) != 0 {
		t.Fatal("alert not closed", told)
	}
}

func TestClosingStopsTheCopy(t *testing.T) {
	s, db, h := fixture(t)
	h.hold = make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	os.MkdirAll(s.Dir, 0o700)
	os.WriteFile(filepath.Join(s.Dir, "x.kumobak.part"), nil, 0o600)
	go func() { s.Run(ctx); close(done) }()
	for files(t, s) != 0 {
		time.Sleep(time.Millisecond)
	}
	if _, e := s.Start("ana", "srv", "shop-db", nil); e != nil {
		t.Fatal(e)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("did not stop")
	}
	if b := db.list[0]; b.Error != "interrupted" || files(t, s) != 0 {
		t.Fatalf("%+v", b)
	}
	if _, e := s.Start("ana", "srv", "shop-db", nil); !errors.Is(e, ErrBusy) {
		t.Fatal("accepted while closing", e)
	}
}

func (h *host) CopyFolders(ctx context.Context, s model.Server, key []byte, id string, paths []string, out io.Writer) error {
	h.paths = paths
	return h.DumpDatabase(ctx, s, key, id, "", out)
}
func (h *host) RestoreFolders(_ context.Context, _ model.Server, _ []byte, _ string, _ []string, aside string, in io.Reader) error {
	h.aside = aside
	h.restored, _ = io.ReadAll(in)
	return h.err
}

func TestFoldersRoundTrip(t *testing.T) {
	s, db, h := fixture(t)
	db.server.Control = true
	b, e := s.Start("ana", "srv", "old-db", []string{"/data/x", "/data"}) // stopped, on purpose
	if e != nil {
		t.Fatal(e)
	}
	s.wg.Wait()
	if x := db.list[0]; x.Status != model.BackupOK || x.Engine != model.EngineFiles || !slices.Equal(h.paths, []string{"/data"}) {
		t.Fatalf("%+v %v", x, h.paths)
	}
	if _, e = s.Start("ana", "srv", "web", []string{"/"}); !errors.Is(e, remote.ErrFolders) {
		t.Fatal(e)
	}
	if _, e = s.Restore("ana", b.ID, false); e != nil {
		t.Fatal(e)
	}
	s.wg.Wait()
	n, r := s.Status()
	if r == nil || r.Status != model.BackupOK || r.Aside == "" || h.aside != r.Aside || string(h.restored) != h.dump || n != int64(len(h.dump)) {
		t.Fatalf("%+v %d", r, n)
	}
	if _, e = s.Restore("ana", b.ID, true); e != nil {
		t.Fatal(e)
	}
	s.wg.Wait()
	if h.aside != "" {
		t.Fatal("replacing went aside")
	}
	db.server.Control = false
	if _, e = s.Restore("ana", b.ID, false); !errors.Is(e, ErrPermission) {
		t.Fatal(e)
	}
}

func TestFullDiskAndCancel(t *testing.T) {
	s, db, h := fixture(t)
	s.space = func(string) (uint64, bool) { return reserved - 1, true }
	s.Start("ana", "srv", "web", []string{"/data"})
	s.wg.Wait()
	if b := db.list[0]; b.Error != "backup_space" || files(t, s) != 0 {
		t.Fatalf("%+v", b)
	}
	s.space = freeSpace
	if e := s.Cancel(); !errors.Is(e, ErrIdle) {
		t.Fatal(e)
	}
	h.hold = make(chan struct{})
	s.Start("ana", "srv", "web", []string{"/data"})
	for s.Cancel() != nil {
		time.Sleep(time.Millisecond)
	}
	s.wg.Wait()
	if b := db.list[0]; b.Error != "backup_cancelled" || files(t, s) != 0 {
		t.Fatalf("%+v", b)
	}
}
