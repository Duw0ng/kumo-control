package backup

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
)

var (
	ErrDestination  = errors.New("invalid second destination")
	ErrOffsite      = errors.New("the second destination did not answer")
	ErrOffsiteLogin = errors.New("the second destination refused the credentials")
	ErrOffsiteGone  = errors.New("the second destination is not there")
	ErrSameFolder   = errors.New("choose a folder other than the one of the copies")

	bucketName = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$`)
	prefixText = regexp.MustCompile(`^([A-Za-z0-9_-][A-Za-z0-9._-]{0,60}/){0,5}$`)
	regionText = regexp.MustCompile(`^[a-z0-9-]{1,40}$`)
	keyText    = regexp.MustCompile(`^[!-~]{3,300}$`)
)

const (
	settingDestination = "backup.destination"
	DestinationFolder  = "folder"
	DestinationS3      = "s3"
	// marker tells the real folder from the empty one that is left when a disk
	// is not connected.
	marker = ".kumo-copies"
)

// Destination is another place that keeps the same encrypted files.
type Destination struct {
	Kind      string `json:"kind"`
	Folder    string `json:"folder,omitempty"`
	Endpoint  string `json:"endpoint,omitempty"`
	Region    string `json:"region,omitempty"`
	Bucket    string `json:"bucket,omitempty"`
	Prefix    string `json:"prefix,omitempty"`
	AccessKey string `json:"accessKey,omitempty"`
	SecretKey string `json:"secretKey,omitempty"`
}

// Label identifies the place, not the credentials: changing a key keeps what
// was already sent.
func (d Destination) Label() string {
	return digest([]byte(strings.Join([]string{d.Kind, d.Folder, d.Endpoint, d.Bucket, d.Prefix}, "\n")))[:24]
}
func (d Destination) Same(o Destination) bool {
	return d.Kind == o.Kind && d.Endpoint == o.Endpoint && d.AccessKey == o.AccessKey
}

func (d Destination) clean() (Destination, error) {
	switch d.Kind {
	case DestinationFolder:
		if !filepath.IsAbs(d.Folder) || len(d.Folder) > 1000 || strings.ContainsAny(d.Folder, "\r\n\x00") {
			return d, ErrDestination
		}
		return Destination{Kind: d.Kind, Folder: filepath.Clean(d.Folder)}, nil
	case DestinationS3:
		d.Folder, d.Endpoint = "", strings.TrimRight(strings.TrimSpace(d.Endpoint), "/")
		if d.Prefix = strings.Trim(d.Prefix, "/"); d.Prefix != "" {
			d.Prefix += "/"
		}
		if d.Region == "" {
			d.Region = "auto"
		}
		u, e := url.Parse(d.Endpoint)
		if e != nil || u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || !(u.Scheme == "https" || u.Scheme == "http" && private(u.Hostname())) ||
			!bucketName.MatchString(d.Bucket) || !prefixText.MatchString(d.Prefix) || !regionText.MatchString(d.Region) || !keyText.MatchString(d.AccessKey) || strings.ContainsAny(d.AccessKey, "/,=") || !keyText.MatchString(d.SecretKey) {
			return d, ErrDestination
		}
		return d, nil
	}
	return d, ErrDestination
}

// private allows plain HTTP only inside the own network. The copies are
// encrypted and the secret never travels in either case.
func private(host string) bool {
	ip, e := netip.ParseAddr(host)
	return host == "localhost" || e == nil && (ip.IsLoopback() || ip.IsPrivate())
}

type depot interface {
	Put(ctx context.Context, name string, in io.ReaderAt, size int64, sent func(int64)) error
	Get(ctx context.Context, name string) (io.ReadCloser, error)
	Delete(ctx context.Context, name string) error
}

func (s *Service) open(d Destination) depot {
	if d.Kind == DestinationS3 {
		return newBucket(d)
	}
	return folder{d.Folder, s.space}
}

type folder struct {
	dir   string
	space func(string) (uint64, bool)
}

func (f folder) there() error {
	if _, e := os.Stat(filepath.Join(f.dir, marker)); e != nil {
		return ErrOffsiteGone
	}
	return nil
}
func (f folder) Put(ctx context.Context, name string, in io.ReaderAt, size int64, sent func(int64)) error {
	if e := f.there(); e != nil {
		return e
	}
	if free, ok := f.space(f.dir); ok && free < uint64(size)+reserved {
		return ErrSpace
	}
	target := filepath.Join(f.dir, name)
	part := target + ".part"
	defer os.Remove(part)
	file, e := os.OpenFile(part, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if e != nil {
		return ErrOffsite
	}
	defer file.Close()
	wrote := sha256.New()
	source := &progress{contextual{ctx, io.NewSectionReader(in, 0, size)}, sent}
	if _, e = io.Copy(io.MultiWriter(file, wrote), source); e != nil || file.Sync() != nil || file.Close() != nil {
		return ErrOffsite
	}
	back, e := os.Open(part)
	if e != nil {
		return ErrOffsite
	}
	defer back.Close()
	read := sha256.New()
	if _, e = io.Copy(read, contextual{ctx, back}); e != nil || !bytes.Equal(read.Sum(nil), wrote.Sum(nil)) {
		return ErrVerify
	}
	back.Close()
	if os.Rename(part, target) != nil {
		return ErrOffsite
	}
	return nil
}
func (f folder) Get(_ context.Context, name string) (io.ReadCloser, error) {
	file, e := os.Open(filepath.Join(f.dir, name))
	if e != nil {
		return nil, ErrOffsiteGone
	}
	return file, nil
}
func (f folder) Delete(_ context.Context, name string) error {
	if e := f.there(); e != nil {
		return e
	}
	if e := os.Remove(filepath.Join(f.dir, name)); e != nil && !errors.Is(e, os.ErrNotExist) {
		return ErrOffsite
	}
	return nil
}

type contextual struct {
	ctx context.Context
	io.Reader
}

func (c contextual) Read(p []byte) (int, error) {
	if e := c.ctx.Err(); e != nil {
		return 0, e
	}
	return c.Reader.Read(p)
}

// Destination returns the present one, or nil.
func (s *Service) Destination(ctx context.Context) (*Destination, error) {
	raw, e := s.Store.Setting(ctx, settingDestination)
	if e != nil || len(raw) == 0 {
		return nil, e
	}
	plain, e := s.Vault.Open(settingDestination, raw)
	if e != nil {
		return nil, e
	}
	defer clear(plain)
	var d Destination
	if e = json.Unmarshal(plain, &d); e != nil {
		return nil, e
	}
	return &d, nil
}

// SetDestination tries the new place before keeping it. What is already there
// stays, and the good copies are sent to the new one.
func (s *Service) SetDestination(ctx context.Context, d *Destination) error {
	if s.Dir == "" {
		return ErrDisabled
	}
	var raw []byte
	if d != nil {
		old, e := s.Destination(ctx)
		if e != nil {
			return e
		}
		if d.SecretKey == "" && old != nil && old.Same(*d) {
			d.SecretKey = old.SecretKey
		}
		c, e := d.clean()
		if e != nil {
			return e
		}
		if e = s.try(ctx, c); e != nil {
			return e
		}
		plain, e := json.Marshal(c)
		if e != nil {
			return e
		}
		if raw, e = s.Vault.Seal(settingDestination, plain); e != nil {
			return e
		}
	}
	if e := s.Store.SetSetting(ctx, settingDestination, raw); e != nil {
		return e
	}
	s.mu.Lock()
	if s.stopSending != nil {
		s.stopSending()
	}
	s.sendAfter, s.sendError = time.Time{}, ""
	s.mu.Unlock()
	s.offsiteAlert(ctx, nil)
	return nil
}

// try writes a small file, reads it back and removes it.
func (s *Service) try(ctx context.Context, d Destination) error {
	if d.Kind == DestinationFolder {
		i, e := os.Stat(d.Folder)
		if e != nil || !i.IsDir() {
			return ErrOffsiteGone
		}
		if own, e := os.Stat(s.Dir); e == nil && os.SameFile(own, i) {
			return ErrSameFolder
		}
		if os.WriteFile(filepath.Join(d.Folder, marker), []byte("Kumo Control\n"), 0o600) != nil {
			return ErrOffsite
		}
	}
	place := s.open(d)
	if b, ok := place.(*bucket); ok {
		b.wait = 200 * time.Millisecond
	}
	text := []byte("Kumo Control " + time.Now().UTC().Format(time.RFC3339))
	const name = "kumo-test"
	if e := place.Put(ctx, name, bytes.NewReader(text), int64(len(text)), func(int64) {}); e != nil {
		return e
	}
	in, e := place.Get(ctx, name)
	if e != nil {
		return e
	}
	read, e := io.ReadAll(io.LimitReader(in, 1000))
	in.Close()
	if e != nil || !bytes.Equal(read, text) {
		return ErrVerify
	}
	return place.Delete(ctx, name)
}

// Sending is what goes to the second destination now, and why the last one
// failed.
type Sending struct {
	Backup string `json:"backup,omitempty"`
	Sent   int64  `json:"sent"`
	Error  string `json:"error,omitempty"`
}

func (s *Service) Sending() Sending {
	s.mu.Lock()
	defer s.mu.Unlock()
	return Sending{s.sendingID, s.sent.Load(), s.sendError}
}

// sendLoop is apart from the copies: a slow connection must not delay them.
func (s *Service) sendLoop() {
	defer s.wg.Done()
	tick := time.NewTicker(10 * time.Second)
	defer tick.Stop()
	for {
		for s.sendNext(time.Now()) {
		}
		select {
		case <-s.root.Done():
			return
		case <-tick.C:
		}
	}
}

// sendNext sends the newest good copy that is not there yet, and tells whether
// it worked.
func (s *Service) sendNext(now time.Time) bool {
	s.mu.Lock()
	early := now.Before(s.sendAfter)
	s.mu.Unlock()
	if early || s.root.Err() != nil || s.asleep() || !s.enter() {
		return false
	}
	defer s.leave() // after what is written at the end
	ctx, cancel := short()
	defer cancel()
	d, e := s.Destination(ctx)
	if e != nil || d == nil {
		return false
	}
	list, e := s.Store.Backups(ctx)
	if e != nil {
		return false
	}
	label := d.Label()
	for _, b := range list { // newest first
		if b.Status != model.BackupOK || b.OffsiteDest == label {
			continue
		}
		path, e := s.path(b.ID)
		if e != nil {
			return false
		}
		file, e := os.Open(path)
		if e != nil {
			continue // its file is gone: there is nothing to send
		}
		e = s.send(*d, b, file)
		file.Close()
		if s.root.Err() != nil || errors.Is(e, ErrStopped) {
			return false
		}
		done, stop := short()
		defer stop()
		if e == nil {
			e = s.Store.SetOffsite(done, b.ID, label, offsiteName(b))
		}
		s.mu.Lock()
		s.sendError, s.sendAfter = "", time.Time{}
		if e != nil {
			s.sendError, s.sendAfter = Code(e), now.Add(15*time.Minute)
		}
		s.mu.Unlock()
		s.offsiteAlert(done, e)
		return e == nil
	}
	return false
}

func (s *Service) send(d Destination, b model.Backup, file *os.File) error {
	i, e := file.Stat()
	if e != nil {
		return ErrDisk
	}
	ctx, cancel := context.WithTimeout(s.root, 24*time.Hour)
	ctx, stop := context.WithCancelCause(ctx)
	defer cancel()
	defer stop(nil)
	s.mu.Lock()
	s.sendingID, s.stopSending = b.ID, func() { stop(ErrStopped) }
	s.mu.Unlock()
	s.sent.Store(0)
	defer func() {
		s.mu.Lock()
		s.sendingID, s.stopSending = "", nil
		s.mu.Unlock()
	}()
	e = s.open(d).Put(ctx, offsiteName(b), file, i.Size(), func(n int64) { s.sent.Add(n) })
	if errors.Is(context.Cause(ctx), ErrStopped) {
		return ErrStopped
	}
	return e
}

// offsiteName can be understood without Kumo; the file itself says its ID.
func offsiteName(b model.Backup) string {
	safe := strings.Map(func(c rune) rune {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_' {
			return c
		}
		return '_'
	}, b.Container)
	return safe[:min(len(safe), 100)] + "_" + b.StartedAt.UTC().Format("2006-01-02_1504") + "_" + b.ID[:12] + ".kumobak"
}

// offsiteAlert opens one alert while nothing can be sent.
func (s *Service) offsiteAlert(ctx context.Context, failure error) {
	a := model.Alert{Kind: model.AlertOffsite}
	if failure != nil {
		a.Value = Code(failure)
		if added, e := s.Store.OpenAlert(ctx, a); e == nil && added && s.Alert != nil {
			s.Alert("Kumo", a, true)
		}
		return
	}
	open, e := s.Store.OpenAlerts(ctx)
	if e != nil {
		return
	}
	for _, o := range open {
		if o.Kind == a.Kind && s.Store.CloseAlert(ctx, o.ID) == nil && s.Alert != nil {
			s.Alert("Kumo", a, false)
		}
	}
}

// Mark tells which copies are in the present destination.
func (s *Service) Mark(ctx context.Context, list []model.Backup) (*Destination, error) {
	d, e := s.Destination(ctx)
	if e != nil || d == nil {
		return nil, e
	}
	label := d.Label()
	for i := range list {
		list[i].Offsite = list[i].OffsiteDest == label
	}
	return d, nil
}

// elsewhere removes the other file of a copy. A place that is no longer the
// present one keeps what it has.
func (s *Service) elsewhere(ctx context.Context, b model.Backup) error {
	s.mu.Lock()
	sending := s.sendingID == b.ID
	s.mu.Unlock()
	if sending {
		return ErrBusy
	}
	if b.OffsiteName == "" {
		return nil
	}
	d, e := s.Destination(ctx)
	if e != nil || d == nil || d.Label() != b.OffsiteDest {
		return e
	}
	if e = s.open(*d).Delete(ctx, b.OffsiteName); e != nil {
		log.Print("a copy could not be removed from the second destination")
	}
	return e
}

func (s *Service) fetch(ctx context.Context, b model.Backup) (io.ReadCloser, error) {
	d, e := s.Destination(ctx)
	if e != nil || d == nil || b.OffsiteName == "" || d.Label() != b.OffsiteDest {
		return nil, ErrMissing
	}
	// It is read long after the question that asked for it has ended.
	return s.open(*d).Get(s.root, b.OffsiteName)
}
