package backup

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"log"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/security"
)

// Copies of Kumo itself: its whole database, encrypted with the master key.
const (
	SelfOwn  = "kumo"      // of this Kumo
	SelfHome = "servidor"  // of the one that lives in a server, kept here too
	selfMark = "kumo-self" // label inside the file
	selfKeep = 7
	selfExt  = ".kumoself"
)

// SealSelf encrypts what export writes.
func SealSelf(v *security.Vault, w io.Writer, export func(io.Writer) error) error {
	sealed, e := v.SealWriter(selfMark, w)
	if e == nil {
		e = export(sealed)
	}
	if e == nil {
		e = sealed.Close()
	}
	return e
}

// OpenSelf gives back what SealSelf was given.
func OpenSelf(v *security.Vault, r io.Reader) (io.Reader, error) {
	plain, label, e := v.SealedReader(bufio.NewReader(r))
	if e == nil && label != selfMark {
		e = ErrVerify
	}
	return plain, e
}

// SelfCopies lists the files of one kind, newest first.
func SelfCopies(dir, kind string) []string {
	if dir == "" {
		return nil
	}
	files, _ := filepath.Glob(filepath.Join(dir, kind+"_*"+selfExt))
	slices.Sort(files)
	slices.Reverse(files)
	return files
}

// KeepSelf writes a copy of Kumo in the folder of copies, reads it back whole
// and removes the old ones. write gives an already encrypted file.
func (s *Service) KeepSelf(kind string, now time.Time, write func(io.Writer) error) (string, error) {
	if s.Dir == "" {
		return "", ErrDisabled
	}
	if os.MkdirAll(s.Dir, 0o700) != nil {
		return "", ErrDisk
	}
	if free, ok := s.space(s.Dir); ok && free < reserved {
		return "", ErrSpace
	}
	target := filepath.Join(s.Dir, kind+"_"+now.UTC().Format("2006-01-02_150405")+selfExt)
	part := target + ".part"
	defer os.Remove(part)
	file, e := os.OpenFile(part, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0o600)
	if e != nil {
		return "", ErrDisk
	}
	defer file.Close()
	if e = write(file); e != nil {
		return "", e
	}
	if _, e = file.Seek(0, io.SeekStart); e != nil || file.Sync() != nil {
		return "", ErrDisk
	}
	plain, e := OpenSelf(s.Vault, file)
	if e != nil {
		return "", ErrVerify
	}
	end := &counter{}
	if _, e = io.Copy(end, plain); e != nil || !bytes.HasSuffix(bytes.TrimSpace(end.tail), []byte(`"end":true}`)) {
		return "", ErrVerify
	}
	file.Close()
	if os.Rename(part, target) != nil {
		return "", ErrDisk
	}
	return target, nil
}

// trimSelf forgets the old copies, here and in the second destination.
func (s *Service) trimSelf(ctx context.Context, kind string, far depot) {
	for i, old := range SelfCopies(s.Dir, kind) {
		if i >= selfKeep && os.Remove(old) == nil && far != nil {
			far.Delete(ctx, filepath.Base(old))
		}
	}
}

// TrimHome forgets the old copies of the Kumo of a server.
func (s *Service) TrimHome(ctx context.Context) { s.trimSelf(ctx, SelfHome, nil) }

func (s *Service) selfDue(now time.Time) {
	s.mu.Lock()
	early := now.Before(s.selfAfter)
	s.mu.Unlock()
	if s.Export == nil || early {
		return
	}
	if last := SelfCopies(s.Dir, SelfOwn); len(last) > 0 {
		if i, e := os.Stat(last[0]); e == nil && now.Sub(i.ModTime()) < every {
			s.sendSelf(last[0], now)
			return
		}
	}
	if !s.reserve() {
		return
	}
	go func() {
		defer s.release()
		ctx, cancel := context.WithTimeout(s.root, 10*time.Minute)
		defer cancel()
		_, e := s.KeepSelf(SelfOwn, now, func(w io.Writer) error {
			return SealSelf(s.Vault, w, func(w io.Writer) error { return s.Export(ctx, w) })
		})
		if e != nil && s.root.Err() == nil {
			log.Print("the copy of Kumo itself failed: ", Code(e))
			s.mu.Lock()
			s.selfAfter = now.Add(retry)
			s.mu.Unlock()
			return
		}
		if d, e := s.Destination(ctx); e == nil && d == nil { // otherwise, after sending
			s.trimSelf(ctx, SelfOwn, nil)
		}
	}()
}

// sendSelf takes the newest one to the second destination, once.
func (s *Service) sendSelf(name string, now time.Time) {
	ctx, cancel := context.WithTimeout(s.root, 30*time.Minute)
	d, e := s.Destination(ctx)
	if e != nil || d == nil || s.selfSent == d.Label()+name || !s.reserve() {
		cancel()
		return
	}
	go func() {
		defer cancel()
		defer s.release()
		file, e := os.Open(name)
		if e != nil {
			return
		}
		defer file.Close()
		i, e := file.Stat()
		if e != nil {
			return
		}
		far := s.open(*d)
		if e = far.Put(ctx, filepath.Base(name), file, i.Size(), func(int64) {}); e != nil {
			s.mu.Lock()
			s.selfAfter = now.Add(retry)
			s.mu.Unlock()
			return
		}
		s.mu.Lock()
		s.selfSent = d.Label() + name
		s.mu.Unlock()
		s.trimSelf(ctx, SelfOwn, far)
	}()
}

// Local is what a database says about files of this machine, which another
// database knows nothing about.
type Local struct {
	copies      []model.Backup
	destination []byte // when it is a folder
}

func (s *Service) Local(ctx context.Context) (out Local, e error) {
	if out.copies, e = s.Store.Backups(ctx); e != nil {
		return out, e
	}
	d, e := s.Destination(ctx)
	if e == nil && d != nil && d.Kind == DestinationFolder {
		out.destination, e = s.Store.Setting(ctx, settingDestination)
	}
	return out, e
}

// Adopt settles the list of copies after the database came from another
// machine: it forgets the files that stayed there and keeps the ones of here.
func (s *Service) Adopt(ctx context.Context, here Local) error {
	d, e := s.Destination(ctx)
	if e != nil {
		return e
	}
	if d != nil && d.Kind == DestinationFolder && (folder{d.Folder, s.space}).there() != nil {
		if e = s.Store.SetSetting(ctx, settingDestination, nil); e != nil {
			return e
		}
		d = nil
	}
	if d == nil && here.destination != nil {
		if e = s.Store.SetSetting(ctx, settingDestination, here.destination); e != nil {
			return e
		}
		if d, e = s.Destination(ctx); e != nil {
			return e
		}
	}
	label := ""
	if d != nil {
		label = d.Label()
	}
	exists := func(b model.Backup) bool {
		p, e := s.path(b.ID)
		if e == nil {
			_, e = os.Stat(p)
		}
		return e == nil || b.OffsiteDest != "" && b.OffsiteDest == label
	}
	list, e := s.Store.Backups(ctx)
	if e != nil {
		return e
	}
	known := map[string]bool{}
	for _, b := range list {
		if known[b.ID] = true; b.Status == model.BackupOK && !exists(b) {
			if e = s.Store.DeleteBackup(ctx, b.ID); e != nil {
				return e
			}
		}
	}
	for _, b := range here.copies {
		if known[b.ID] || b.Status != model.BackupOK || !exists(b) {
			continue
		}
		e = errors.Join(s.Store.AddBackup(ctx, b), s.Store.FinishBackup(ctx, b), s.Store.SetOffsite(ctx, b.ID, b.OffsiteDest, b.OffsiteName))
		if e == nil && b.Tested != nil {
			e = s.Store.SetTested(ctx, b.ID, *b.Tested)
		}
		if e != nil {
			return e
		}
	}
	return nil
}
