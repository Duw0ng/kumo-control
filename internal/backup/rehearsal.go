package backup

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"log"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/remote"
)

const (
	settingTests = "backup.tests"
	testEvery    = 7 * 24 * time.Hour
	testRetry    = 24 * time.Hour
	testLimit    = 1 << 30 // larger dumps are tested only when asked
)

// AutoTests tells whether one copy of each plan is tested every week.
func (s *Service) AutoTests(ctx context.Context) (bool, error) {
	raw, e := s.Store.Setting(ctx, settingTests)
	return string(raw) == "weekly", e
}
func (s *Service) SetAutoTests(ctx context.Context, on bool) error {
	if !on {
		return s.Store.SetSetting(ctx, settingTests, nil)
	}
	return s.Store.SetSetting(ctx, settingTests, []byte("weekly"))
}

// Testing is the copy being tested now.
func (s *Service) Testing() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.testing
}

// toTest picks the newest copy of a plan that had no test in the last week.
func toTest(now time.Time, plans []model.BackupPlan, list []model.Backup) (model.Backup, bool) {
	for _, p := range plans {
		var newest *model.Backup
		recent := false
		for i, b := range list {
			if b.Status != model.BackupOK || b.ServerID != p.ServerID || b.Container != p.Container || (b.Engine == model.EngineFiles) != p.Files {
				continue
			}
			if newest == nil || b.StartedAt.After(newest.StartedAt) {
				newest = &list[i]
			}
			if b.Tested != nil {
				wait := testEvery
				if b.Tested.Error != "" {
					wait = testRetry
				}
				recent = recent || now.Sub(b.Tested.At) < wait
			}
		}
		if newest != nil && !recent && (p.Files || newest.DumpSize <= testLimit) {
			return *newest, true
		}
	}
	return model.Backup{}, false
}

// testDue runs when there is nothing to copy.
func (s *Service) testDue(ctx context.Context, now time.Time, plans []model.BackupPlan) {
	if on, e := s.AutoTests(ctx); e != nil || !on {
		return
	}
	list, e := s.Store.Backups(ctx)
	if e != nil {
		return
	}
	b, ok := toTest(now, plans, list)
	if !ok || !s.reserve() {
		return
	}
	go func() { defer s.release(); s.test("schedule", b) }()
}

// Test restores one copy apart from everything, and returns at once.
func (s *Service) Test(by, id string) error {
	if s.Dir == "" {
		return ErrDisabled
	}
	ctx, cancel := short()
	defer cancel()
	list, e := s.Store.Backups(ctx)
	if e != nil {
		return e
	}
	for _, b := range list {
		if b.ID != id || b.Status != model.BackupOK {
			continue
		}
		if !s.reserve() {
			return ErrBusy
		}
		go func() { defer s.release(); s.test(by, b) }()
		return nil
	}
	return ErrMissing
}

func (s *Service) test(by string, b model.Backup) {
	s.mu.Lock()
	s.testing = b.ID
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.testing = ""
		s.mu.Unlock()
	}()
	s.workOn(b.ServerID)
	note := func(result string) {
		ctx, cancel := short()
		defer cancel()
		if s.Store.Audit(ctx, model.Audit{Actor: by, Action: "backup.test", ServerID: b.ServerID, Target: model.BackupTarget(b.Container, b.Engine == model.EngineFiles), Result: result}) != nil {
			log.Print("the test of a backup could not be audited")
		}
	}
	note("requested")
	found, e := s.rehearse(b)
	if s.root.Err() != nil || errors.Is(e, ErrStopped) {
		note("failed")
		return // nothing was learned
	}
	found.At = time.Now().UTC()
	if e != nil {
		found.Error = Code(e)
	}
	ctx, cancel := short()
	defer cancel()
	if s.Store.SetTested(ctx, b.ID, found) != nil {
		log.Printf("backup %s: the test could not be stored", b.ID)
	}
	if e != nil {
		note("failed")
	} else {
		note("ok")
	}
	// Only what says something about the copy is worth an alert.
	if e == nil || errors.Is(e, remote.ErrTestBroken) || errors.Is(e, ErrVerify) {
		s.tell(ctx, model.Alert{ServerID: b.ServerID, Kind: model.AlertRestore, Target: model.BackupTarget(b.Container, b.Engine == model.EngineFiles)}, e)
	}
}

func (s *Service) rehearse(b model.Backup) (model.Tested, error) {
	ctx, cancel := s.work()
	defer cancel()
	_, in, e := s.Open(ctx, b.ID)
	if e != nil {
		return model.Tested{}, e
	}
	defer in.Close()
	stopped := func(e error) error {
		if errors.Is(context.Cause(ctx), ErrStopped) {
			return ErrStopped
		}
		return e
	}
	if b.Engine == model.EngineFiles {
		n, e := countFiles(ctx, io.TeeReader(in, live{s}))
		return model.Tested{Files: n}, stopped(e)
	}
	server, e := s.Store.Get(ctx, b.ServerID)
	if e != nil {
		return model.Tested{}, e
	}
	if !server.Backup || !server.Control {
		return model.Tested{}, ErrPermission
	}
	key, e := s.key(server)
	if e != nil {
		return model.Tested{}, e
	}
	defer clear(key)
	snapshot, e := s.Remote.Snapshot(ctx, server, key)
	if e != nil {
		return model.Tested{}, stopped(e)
	}
	for _, c := range snapshot.Containers {
		if c.Name == b.Container && model.DatabaseEngine(c.Image) == b.Engine {
			found, e := s.Remote.TryRestore(ctx, server, key, c.ID, b.Engine, "kumo-test-"+b.ID[:12], b.DumpSize, io.TeeReader(in, live{s}))
			return found, stopped(e)
		}
	}
	return model.Tested{}, ErrMissing
}

// countFiles reads a copy of folders to its end, as a restore would. It is not
// sent to the server: these copies can be very large.
func countFiles(ctx context.Context, in io.Reader) (n int64, e error) {
	z, e := gzip.NewReader(in)
	if e != nil {
		return 0, ErrVerify
	}
	r := tar.NewReader(z)
	for {
		h, e := r.Next()
		if e == io.EOF {
			break
		}
		if ctx.Err() != nil {
			return n, ctx.Err()
		}
		if e != nil {
			return n, ErrVerify
		}
		if h.Typeflag == tar.TypeReg {
			if _, e = io.Copy(io.Discard, r); e != nil {
				return n, ErrVerify
			}
			n++
		}
	}
	if _, e = io.Copy(io.Discard, z); e != nil {
		return n, ErrVerify
	}
	return n, nil
}
