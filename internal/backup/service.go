// Package backup copies databases that run in containers to the machine where
// Kumo runs: compressed, encrypted, and read back before they count as good.
package backup

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/remote"
	"github.com/Duw0ng/kumo-control/internal/security"
	"github.com/Duw0ng/kumo-control/internal/store"
)

const (
	limit = 8 * time.Hour
	every = 24 * time.Hour
	retry = time.Hour // after a scheduled copy failed

	reserved = 1 << 30 // disk that copies never use
)

var (
	ErrBusy     = errors.New("another backup is running")
	ErrDisabled = errors.New("no backup folder configured")
	ErrDisk     = errors.New("could not write the backup file")
	ErrVerify   = errors.New("the backup could not be verified")
	ErrMissing  = errors.New("container not found")
	ErrEngine   = errors.New("unsupported database")
	ErrSpace    = errors.New("not enough free disk")
	ErrStopped  = errors.New("cancelled")
	ErrIdle     = errors.New("nothing is running")
	validID     = regexp.MustCompile("^[a-f0-9]{64}$")
)

type Store interface {
	store.BackupStore
	store.MonitorStore
	Get(context.Context, string) (model.Server, error)
	Audit(context.Context, model.Audit) error
	Ping(context.Context) error
}
type Remote interface {
	Snapshot(ctx context.Context, s model.Server, key []byte) (model.Snapshot, error)
	CopyFolders(ctx context.Context, s model.Server, key []byte, id string, paths []string, out io.Writer) error
	RestoreFolders(ctx context.Context, s model.Server, key []byte, id string, roots []string, aside string, in io.Reader) error
	DumpDatabase(ctx context.Context, s model.Server, key []byte, id, engine string, out io.Writer) error
	TryRestore(ctx context.Context, s model.Server, key []byte, id, engine, name string, size int64, in io.Reader) (model.Tested, error)
}

type Service struct {
	testing string // copy being tested
	working string // server of the copy in progress
	Store   Store
	Remote  Remote
	Vault   *security.Vault
	Dir     string
	Alert   func(name string, a model.Alert, open bool) // notification, optional

	mu      sync.Mutex
	busy    bool
	cancel  context.CancelCauseFunc // of the current work
	bytes   atomic.Int64
	restore *model.Restore // last one, kept until the next

	sendingID   string // copy on its way to the second destination
	sent        atomic.Int64
	sendAfter   time.Time
	sendError   string
	stopSending func()

	// Copies of Kumo itself; optional. Asleep: another Kumo does the work.
	Export func(context.Context, io.Writer) error
	Asleep func() bool
	// Enter counts a work so that Kumo is not replaced in the middle, or says
	// that it may not start; Leave, that its last writing is done. Optional.
	Enter     func() bool
	Leave     func()
	selfAfter time.Time
	selfSent  string

	space func(string) (uint64, bool) // tests
	wg    sync.WaitGroup
	root  context.Context
	stop  context.CancelFunc
}

func New(db Store, r Remote, v *security.Vault, dir string) *Service {
	s := &Service{Store: db, Remote: r, Vault: v, Dir: dir, space: freeSpace}
	s.root, s.stop = context.WithCancel(context.Background())
	return s
}

func short() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 10*time.Second)
}

func (s *Service) path(id string) (string, error) {
	if s.Dir == "" {
		return "", ErrDisabled
	}
	if !validID.MatchString(id) {
		return "", ErrMissing
	}
	return filepath.Join(s.Dir, id+".kumobak"), nil
}

// Run starts scheduled copies until ctx ends, and then waits for the current
// one to stop. A copy that came due while Kumo was closed runs soon after.
func (s *Service) Run(ctx context.Context) {
	defer func() { s.stop(); s.wg.Wait() }()
	if s.Dir == "" {
		return
	}
	if e := os.MkdirAll(s.Dir, 0o700); e != nil {
		log.Print("backup folder is not writable")
	}
	work, cancel := short()
	if e := s.Store.InterruptBackups(work); e != nil {
		log.Print("unfinished backups could not be reconciled")
	}
	cancel()
	if parts, e := filepath.Glob(filepath.Join(s.Dir, "*.kumo*.part")); e == nil {
		for _, p := range parts {
			os.Remove(p)
		}
	}
	s.wg.Add(1)
	go s.sendLoop()
	tick := time.NewTicker(10 * time.Second)
	defer tick.Stop()
	for {
		s.due(time.Now())
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// due starts at most one scheduled copy; the others wait for their turn.
func (s *Service) due(now time.Time) {
	ctx, cancel := short()
	defer cancel()
	if s.asleep() || s.Store.Ping(ctx) != nil {
		return
	}
	plans, e := s.Store.BackupPlans(ctx)
	if e != nil {
		return
	}
	for _, p := range plans {
		if p.NextAt.After(now) {
			continue
		}
		if !s.reserve() {
			return
		}
		go func() { defer s.release(); s.scheduled(p) }()
		return
	}
	s.selfDue(now)
	s.testDue(ctx, now, plans)
}

func (s *Service) asleep() bool { return s.Asleep != nil && s.Asleep() }

// Busy tells whether a copy or a restore is in progress.
func (s *Service) Busy() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.busy || s.sendingID != ""
}

func (s *Service) reserve() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	// Asked under the lock: whoever puts Kumo to sleep asks Busy after.
	if s.busy || s.root.Err() != nil || s.asleep() || !s.enter() {
		return false
	}
	s.busy = true
	s.bytes.Store(0)
	s.wg.Add(1)
	return true
}
func (s *Service) release() {
	s.mu.Lock()
	s.busy, s.cancel, s.working = false, nil, ""
	s.mu.Unlock()
	s.leave()
	s.wg.Done()
}
func (s *Service) enter() bool { return s.Enter == nil || s.Enter() }
func (s *Service) leave() {
	if s.Leave != nil {
		s.Leave()
	}
}

func (s *Service) scheduled(p model.BackupPlan) {
	b, e := s.prepare(p.ServerID, p.Container, p.Files, p.Paths, "schedule", true)
	if e == nil {
		e = s.copy(b)
	}
	if s.root.Err() != nil {
		return // closing: try again at the next start
	}
	ctx, cancel := short()
	defer cancel()
	// Keep the hour of the day, whatever the copy lasted.
	next := p.NextAt
	for !next.After(time.Now()) {
		next = next.Add(every)
	}
	if errors.Is(e, ErrStopped) {
		e = nil // the administrator chose to skip this one
	} else if e != nil {
		next = time.Now().Add(retry)
	}
	// The plan may have been removed or changed while the copy ran.
	if plans, pe := s.Store.BackupPlans(ctx); pe == nil {
		for _, now := range plans {
			if now.ServerID == p.ServerID && now.Container == p.Container && now.Files == p.Files {
				now.NextAt = next
				s.Store.SetBackupPlan(ctx, now)
				if e == nil {
					s.trim(ctx, now)
				}
			}
		}
	}
	s.report(ctx, p, e)
}

// report opens one alert for a plan that fails and closes it when it works.
func (s *Service) report(ctx context.Context, p model.BackupPlan, failure error) {
	s.tell(ctx, model.Alert{ServerID: p.ServerID, Kind: model.AlertBackup, Target: model.BackupTarget(p.Container, p.Files)}, failure)
}

func (s *Service) tell(ctx context.Context, a model.Alert, failure error) {
	name := a.ServerID
	if server, e := s.Store.Get(ctx, a.ServerID); e == nil {
		name = server.Name
	}
	if failure != nil {
		a.Value = Code(failure)
		if added, e := s.Store.OpenAlert(ctx, a); e == nil && added && s.Alert != nil {
			s.Alert(name, a, true)
		}
		return
	}
	open, e := s.Store.OpenAlerts(ctx)
	if e != nil {
		return
	}
	for _, o := range open {
		if o.ServerID == a.ServerID && o.Kind == a.Kind && o.Target == a.Target && s.Store.CloseAlert(ctx, o.ID) == nil && s.Alert != nil {
			s.Alert(name, a, false)
		}
	}
}

// trim removes old scheduled copies of the plan. Manual ones are never touched.
func (s *Service) trim(ctx context.Context, p model.BackupPlan) {
	list, e := s.Store.Backups(ctx)
	if e != nil {
		return
	}
	kept := 0
	for _, b := range list { // newest first
		if !b.Scheduled || b.Status != model.BackupOK || b.ServerID != p.ServerID || b.Container != p.Container || (b.Engine == model.EngineFiles) != p.Files {
			continue
		}
		if kept++; kept > p.Keep {
			if e := s.Delete(ctx, b.ID); e != nil {
				log.Print("an old backup could not be removed")
			}
		}
	}
}

// Start begins a manual copy and returns at once: of the database or, with
// paths, of those folders.
func (s *Service) Start(by, server, container string, paths []string) (model.Backup, error) {
	if s.Dir == "" {
		return model.Backup{}, ErrDisabled
	}
	if !s.reserve() {
		return model.Backup{}, ErrBusy
	}
	b, e := s.prepare(server, container, len(paths) > 0, paths, by, false)
	if e != nil {
		s.release()
		return b.Backup, e
	}
	go func() { defer s.release(); s.copy(b) }()
	return b.Backup, nil
}

type job struct {
	model.Backup
	server    model.Server
	container string // current ID
}

func (s *Service) key(server model.Server) ([]byte, error) {
	return s.Vault.Open(server.ID, server.EncryptedKey)
}

// prepare finds the container by name, because its ID changes when Compose
// recreates it, and records the copy before anything is read.
func (s *Service) prepare(server, name string, files bool, paths []string, by string, scheduled bool) (job, error) {
	b := job{Backup: model.Backup{By: by}}
	if files {
		clean, e := remote.CleanFolders(paths)
		if e != nil {
			return b, e
		}
		b.Paths = clean
	}
	ctx, cancel := context.WithTimeout(s.root, 25*time.Second)
	defer cancel()
	s.workOn(server)
	full, e := s.Store.Get(ctx, server)
	if e != nil {
		return b, e
	}
	if !full.Backup {
		return b, ErrPermission
	}
	key, e := s.key(full)
	if e != nil {
		return b, e
	}
	defer clear(key)
	snapshot, e := s.Remote.Snapshot(ctx, full, key)
	if e != nil {
		return b, e
	}
	if !snapshot.DockerAvailable {
		return b, remote.ErrDocker
	}
	for _, c := range snapshot.Containers {
		if c.Name == name && (files || c.State == "running") { // folders can be read while it is stopped
			if b.container, b.Engine = c.ID, model.DatabaseEngine(c.Image); files {
				b.Engine = model.EngineFiles
			}
		}
	}
	if b.container == "" {
		return b, ErrMissing
	}
	if b.Engine == "" {
		return b, ErrEngine
	}
	if b.ID, e = security.RandomID(); e != nil {
		return b, e
	}
	b.server = full
	b.ServerID, b.ServerName, b.Container, b.Scheduled, b.Status, b.StartedAt = full.ID, full.Name, name, scheduled, model.BackupRunning, time.Now().UTC()
	if e = s.Store.AddBackup(ctx, b.Backup); e != nil {
		return b, e
	}
	s.audit(ctx, b.Backup, "requested")
	return b, nil
}

var ErrPermission = errors.New("backups are disabled for this server")

func (s *Service) audit(ctx context.Context, b model.Backup, result string) {
	if e := s.Store.Audit(ctx, model.Audit{Actor: b.By, Action: "backup.create", ServerID: b.ServerID, Target: model.BackupTarget(b.Container, b.Engine == model.EngineFiles), Result: result}); e != nil {
		log.Print("backup audit could not be stored")
	}
}

func (s *Service) copy(b job) error {
	e := s.write(&b)
	b.Status = model.BackupOK
	result := "ok"
	if e != nil {
		b.Status, b.Error, result = model.BackupFailed, Code(e), "failed"
		if s.root.Err() != nil {
			b.Error = "interrupted"
		}
		b.DumpSize = 0
	}
	ctx, cancel := short()
	defer cancel()
	if fe := s.Store.FinishBackup(ctx, b.Backup); fe != nil {
		log.Printf("backup %s: outcome not stored", b.ID)
		return fe
	}
	s.audit(ctx, b.Backup, result)
	return e
}

type counter struct {
	n    int64
	tail []byte
}

func (c *counter) Write(p []byte) (int, error) {
	c.n += int64(len(p))
	c.tail = append(c.tail, p[max(0, len(p)-4096):]...)
	c.tail = c.tail[max(0, len(c.tail)-4096):]
	return len(p), nil
}

// disk marks errors of the local file, to tell them from the server's, and
// stops before the disk is full: the rest of the computer needs it too.
type disk struct {
	w     io.Writer
	bad   bool
	full  bool
	since int
	free  func() (uint64, bool)
}

func (d *disk) Write(p []byte) (int, error) {
	if d.since -= len(p); d.since <= 0 && d.free != nil {
		d.since = 64 << 20
		if n, ok := d.free(); ok && n < reserved {
			d.full = true
			return 0, ErrSpace
		}
	}
	n, e := d.w.Write(p)
	d.bad = d.bad || e != nil
	return n, e
}

func (s *Service) write(b *job) error {
	ctx, cancel := s.work()
	defer cancel()
	target, e := s.path(b.ID)
	if e != nil {
		return e
	}
	if e = os.MkdirAll(s.Dir, 0o700); e != nil {
		return ErrDisk
	}
	part := target + ".part"
	file, e := os.OpenFile(part, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if e != nil {
		return ErrDisk
	}
	defer os.Remove(part) // does nothing once renamed
	defer file.Close()
	out := &disk{w: file, free: func() (uint64, bool) { return s.space(s.Dir) }}
	sealed, e := s.Vault.SealWriter(b.ID, out)
	if out.full {
		return ErrSpace
	}
	if e != nil {
		return ErrDisk
	}
	zip := gzip.NewWriter(sealed)
	seen := &counter{}
	key, e := s.key(b.server)
	if e != nil {
		return e
	}
	rdb := &remote.RDB{}
	sink := io.MultiWriter(zip, seen, live{s})
	if b.Engine == model.EngineRedis {
		sink = io.MultiWriter(sink, rdb)
	}
	if b.Engine == model.EngineFiles {
		e = s.Remote.CopyFolders(ctx, b.server, key, b.container, b.Paths, sink)
	} else {
		e = s.Remote.DumpDatabase(ctx, b.server, key, b.container, b.Engine, sink)
	}
	clear(key)
	if errors.Is(context.Cause(ctx), ErrStopped) {
		return ErrStopped
	}
	if out.full {
		return ErrSpace
	}
	if e != nil && out.bad {
		return ErrDisk
	}
	if e != nil {
		return e
	}
	if b.Engine != model.EngineFiles && !remote.DumpComplete(b.Engine, seen.tail) || b.Engine == model.EngineRedis && !rdb.Complete() {
		return ErrVerify
	}
	if zip.Close() != nil || sealed.Close() != nil || file.Sync() != nil || file.Close() != nil {
		return ErrDisk
	}
	b.DumpSize = seen.n
	if e = s.verify(part, *b, seen); e != nil {
		return e
	}
	if i, e := os.Stat(part); e == nil {
		b.Size = i.Size()
	}
	if os.Rename(part, target) != nil {
		return ErrDisk
	}
	return nil
}

// work is the context of the one copy or restore that runs.
func (s *Service) work() (context.Context, context.CancelFunc) {
	ctx, stop := context.WithTimeout(s.root, limit)
	ctx, cancel := context.WithCancelCause(ctx)
	s.mu.Lock()
	s.cancel = cancel
	s.mu.Unlock()
	return ctx, func() { cancel(nil); stop() }
}

// Cancel stops the current copy or restore.
// Working is the server of the copy or restore in progress.
func (s *Service) Working() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.working
}
func (s *Service) workOn(server string) {
	s.mu.Lock()
	s.working = server
	s.mu.Unlock()
}

func (s *Service) Cancel() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel == nil {
		return ErrIdle
	}
	s.cancel(ErrStopped)
	return nil
}

type live struct{ s *Service }

func (l live) Write(p []byte) (int, error) {
	l.s.bytes.Add(int64(len(p)))
	return len(p), nil
}

// Status is how much the current work has read, and the last restore.
func (s *Service) Status() (int64, *model.Restore) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.restore == nil {
		return s.bytes.Load(), nil
	}
	r := *s.restore
	if r.Status == model.BackupRunning {
		r.Bytes = s.bytes.Load()
	}
	return s.bytes.Load(), &r
}

// Restore puts a copy of folders back into the container it came from, in a
// new folder or, with replace, over the present files.
func (s *Service) Restore(by, id string, replace bool) (model.Restore, error) {
	var none model.Restore
	if s.Dir == "" {
		return none, ErrDisabled
	}
	if !s.reserve() {
		return none, ErrBusy
	}
	b, in, container, e := s.source(by, id)
	if e != nil {
		s.release()
		return none, e
	}
	r := model.Restore{Backup: id, Status: model.BackupRunning}
	if !replace {
		r.Aside = remote.Aside(time.Now())
	}
	s.mu.Lock()
	s.restore = &r
	s.mu.Unlock()
	go func() {
		defer s.release()
		defer in.Close()
		e := s.putBack(b, in, container, r.Aside)
		done := r
		done.Status, done.Bytes = model.BackupOK, s.bytes.Load()
		result := "ok"
		if e != nil {
			done.Status, done.Error, result = model.BackupFailed, Code(e), "failed"
		}
		s.mu.Lock()
		s.restore = &done
		s.mu.Unlock()
		ctx, cancel := short()
		defer cancel()
		if s.Store.Audit(ctx, model.Audit{Actor: by, Action: "backup.restore", ServerID: b.ServerID, Target: b.Container, Result: result}) != nil {
			log.Print("restore audit could not be stored")
		}
	}()
	return r, nil
}

func (s *Service) source(by, id string) (model.Backup, io.ReadCloser, string, error) {
	ctx, cancel := context.WithTimeout(s.root, 25*time.Second)
	defer cancel()
	b, in, e := s.Open(ctx, id)
	if e != nil {
		return b, nil, "", e
	}
	s.workOn(b.ServerID)
	container, e := s.find(ctx, b)
	if e == nil {
		e = s.Store.Audit(ctx, model.Audit{Actor: by, Action: "backup.restore", ServerID: b.ServerID, Target: b.Container, Result: "requested"})
	}
	if e != nil {
		in.Close()
	}
	return b, in, container, e
}

func (s *Service) find(ctx context.Context, b model.Backup) (string, error) {
	if b.Engine != model.EngineFiles {
		return "", ErrEngine
	}
	server, e := s.Store.Get(ctx, b.ServerID)
	if e != nil {
		return "", e
	}
	if !server.Backup || !server.Control {
		return "", ErrPermission
	}
	key, e := s.key(server)
	if e != nil {
		return "", e
	}
	defer clear(key)
	snapshot, e := s.Remote.Snapshot(ctx, server, key)
	if e != nil {
		return "", e
	}
	for _, c := range snapshot.Containers {
		if c.Name == b.Container {
			return c.ID, nil
		}
	}
	return "", ErrMissing
}

func (s *Service) putBack(b model.Backup, in io.Reader, container, aside string) error {
	ctx, cancel := s.work()
	defer cancel()
	server, e := s.Store.Get(ctx, b.ServerID)
	if e != nil {
		return e
	}
	key, e := s.key(server)
	if e != nil {
		return e
	}
	defer clear(key)
	zip, e := gzip.NewReader(in)
	if e != nil {
		return ErrVerify
	}
	e = s.Remote.RestoreFolders(ctx, server, key, container, b.Paths, aside, io.TeeReader(zip, live{s}))
	if errors.Is(context.Cause(ctx), ErrStopped) {
		return ErrStopped
	}
	return e
}

// verify reads the file from disk as a recovery would, down to the SQL.
func (s *Service) verify(path string, b job, written *counter) error {
	file, e := os.Open(path)
	if e != nil {
		return ErrVerify
	}
	defer file.Close()
	plain, id, e := s.Vault.SealedReader(file)
	if e != nil || id != b.ID {
		return ErrVerify
	}
	zip, e := gzip.NewReader(plain)
	if e != nil {
		return ErrVerify
	}
	read := &counter{}
	if _, e = io.Copy(read, zip); e != nil || read.n != written.n || !bytes.Equal(read.tail, written.tail) {
		return ErrVerify
	}
	return nil
}

// Open returns the compressed SQL of a finished copy, from the second
// destination when the first file is missing.
func (s *Service) Open(ctx context.Context, id string) (model.Backup, io.ReadCloser, error) {
	list, e := s.Store.Backups(ctx)
	if e != nil {
		return model.Backup{}, nil, e
	}
	for _, b := range list {
		if b.ID != id || b.Status != model.BackupOK {
			continue
		}
		path, e := s.path(id)
		if e != nil {
			return b, nil, e
		}
		var file io.ReadCloser
		if file, e = os.Open(path); e != nil {
			if file, e = s.fetch(ctx, b); e != nil {
				return b, nil, e
			}
		}
		plain, found, e := s.Vault.SealedReader(file)
		if e != nil || found != id {
			file.Close()
			return b, nil, ErrVerify
		}
		return b, struct {
			io.Reader
			io.Closer
		}{plain, file}, nil
	}
	return model.Backup{}, nil, ErrMissing
}

// Delete removes the file first: a record without a file is harmless and can
// be deleted again, a file without a record would be forgotten on the disk.
func (s *Service) Delete(ctx context.Context, id string) error {
	path, e := s.path(id)
	if e != nil {
		return e
	}
	list, e := s.Store.Backups(ctx)
	if e != nil {
		return e
	}
	for _, b := range list {
		if b.ID == id && b.Status != model.BackupRunning {
			if e = s.elsewhere(ctx, b); e != nil {
				return e
			}
			if e = os.Remove(path); e != nil && !errors.Is(e, os.ErrNotExist) {
				return ErrDisk
			}
			return s.Store.DeleteBackup(ctx, id)
		}
	}
	return store.ErrNotFound
}

// Code is a stable name for each failure, translated by the panel.
func Code(e error) string {
	for known, code := range map[error]string{
		ErrBusy: "backup_busy", ErrDisabled: "backup_unavailable", ErrDisk: "backup_disk", ErrVerify: "backup_unverified",
		ErrMissing: "backup_container_missing", ErrEngine: "backup_engine", ErrPermission: "backup_disabled", ErrSpace: "backup_space", ErrStopped: "backup_cancelled", ErrIdle: "backup_idle", ErrDestination: "offsite_invalid", ErrOffsite: "offsite_failed", ErrOffsiteLogin: "offsite_login", ErrOffsiteGone: "offsite_gone", ErrSameFolder: "offsite_same", remote.ErrDump: "backup_dump",
		store.ErrNotFound: "server_not_found",
	} {
		if errors.Is(e, known) {
			return code
		}
	}
	code, _ := remote.ErrorInfo(e)
	return code
}

// Decrypt turns a copied file back into compressed SQL with only the master
// key. It is for recovering when Kumo's own database is lost.
func Decrypt(v *security.Vault, in io.Reader, out io.Writer) error {
	r, _, e := v.SealedReader(in)
	if e != nil {
		return e
	}
	_, e = io.Copy(out, r)
	return e
}
