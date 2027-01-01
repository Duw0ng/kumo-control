package remote

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/pkg/sftp"
)

const (
	MaxTextFile = 1 << 20 // 1 MiB
	MaxEntries  = 2000
	MaxUpload   = 2 << 30 // 2 GiB
)

var (
	ErrFileMissing    = errors.New("file not found")
	ErrFilePermission = errors.New("permission denied")
	ErrFileExists     = errors.New("file exists")
	ErrFileChanged    = errors.New("file changed")
	ErrFileTooLarge   = errors.New("file too large")
	ErrFileNotText    = errors.New("not a text file")
	ErrFileKind       = errors.New("not a regular file")
	ErrFolderNotEmpty = errors.New("folder not empty")
	ErrFilePath       = errors.New("invalid path")
	ErrFileIncomplete = errors.New("write not completed; a backup was kept")
)

// Files works on one server as the SSH user, with that user's permissions.
type Files struct {
	client *sftp.Client
	close  func()
}

func NewFiles(client *sftp.Client, close func()) *Files { return &Files{client, close} }
func (f *Files) Close()                                 { f.client.Close(); f.close() }

// OpenFiles connects for one operation. ctx bounds all of it.
func (SSH) OpenFiles(ctx context.Context, s model.Server, key []byte) (*Files, error) {
	if !s.Terminal {
		return nil, errors.New("terminal and files disabled")
	}
	c, e := connect(ctx, s, key)
	if e != nil {
		return nil, e
	}
	client, e := sftp.NewClient(c.client)
	if e != nil {
		c.Close()
		return nil, ErrRemote
	}
	return NewFiles(client, func() { c.Close() }), nil
}

func fileError(e error) error {
	var status *sftp.StatusError
	switch {
	case e == nil:
		return nil
	case errors.Is(e, os.ErrNotExist):
		return ErrFileMissing
	case errors.Is(e, os.ErrPermission):
		return ErrFilePermission
	case errors.Is(e, os.ErrExist):
		return ErrFileExists
	case errors.As(e, &status):
		return ErrRemote
	}
	for _, own := range []error{ErrFileMissing, ErrFilePermission, ErrFileExists, ErrFileChanged, ErrFileTooLarge, ErrFileNotText, ErrFileKind, ErrFolderNotEmpty, ErrFilePath, ErrFileIncomplete} {
		if errors.Is(e, own) {
			return own
		}
	}
	return ErrRemote
}

// CleanPath accepts absolute paths only and resolves "." and "..".
func CleanPath(p string) (string, error) {
	if !strings.HasPrefix(p, "/") || len(p) > 4096 || strings.ContainsRune(p, 0) {
		return "", ErrFilePath
	}
	return path.Clean(p), nil
}

// Sensitive recognizes usual places of keys and passwords by name. It exists to
// prevent opening them by accident; it does not find every secret.
func Sensitive(p string) bool {
	name := strings.ToLower(path.Base(p))
	if strings.Contains(p+"/", "/.ssh/") && !strings.HasSuffix(name, ".pub") && name != "known_hosts" && name != ".ssh" {
		return true
	}
	if name == ".env" || strings.HasPrefix(name, ".env.") && name != ".env.example" || strings.HasSuffix(name, ".env") {
		return true
	}
	for _, end := range []string{".pem", ".key", ".p12", ".pfx", ".kdbx", ".ppk"} {
		if strings.HasSuffix(name, end) {
			return true
		}
	}
	switch name {
	case "id_rsa", "id_ed25519", "id_ecdsa", "id_dsa", "shadow", "gshadow", ".pgpass", ".netrc", ".git-credentials", "credentials", "credentials.json":
		return true
	}
	return false
}

func (f *Files) entry(dir string, i fs.FileInfo) model.FileEntry {
	full := path.Join(dir, i.Name())
	out := model.FileEntry{Name: i.Name(), Size: i.Size(), Mode: i.Mode().String(), ChangedAt: i.ModTime().UTC(), Type: "other", Sensitive: Sensitive(full)}
	switch {
	case i.Mode().IsRegular():
		out.Type = "file"
	case i.IsDir():
		out.Type, out.Folder, out.Sensitive = "dir", true, false
	case i.Mode()&fs.ModeSymlink != 0:
		out.Type = "link"
		out.Target, _ = f.client.ReadLink(full)
		if real, e := f.client.Stat(full); e == nil {
			out.Folder = real.IsDir()
			out.Size = real.Size()
		}
	}
	return out
}

// List reads a folder. An empty path means the user's home.
func (f *Files) List(p string) (model.FileList, error) {
	out := model.FileList{Entries: []model.FileEntry{}}
	var e error
	if p == "" {
		if p, e = f.client.RealPath("."); e != nil {
			return out, fileError(e)
		}
	}
	if out.Path, e = CleanPath(p); e != nil {
		return out, e
	}
	list, e := f.client.ReadDir(out.Path)
	if e != nil {
		return out, fileError(e)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].IsDir() != list[j].IsDir() {
			return list[i].IsDir()
		}
		return strings.ToLower(list[i].Name()) < strings.ToLower(list[j].Name())
	})
	if len(list) > MaxEntries {
		list, out.Truncated = list[:MaxEntries], true
	}
	for _, i := range list {
		out.Entries = append(out.Entries, f.entry(out.Path, i))
	}
	return out, nil
}

// Open returns a regular file for reading and its size.
func (f *Files) Open(p string) (io.ReadCloser, int64, error) {
	i, e := f.client.Stat(p)
	if e != nil {
		return nil, 0, fileError(e)
	}
	if !i.Mode().IsRegular() {
		return nil, 0, ErrFileKind
	}
	r, e := f.client.Open(p)
	return r, i.Size(), fileError(e)
}

func revision(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func (f *Files) content(p string) ([]byte, error) {
	r, _, e := f.Open(p)
	if e != nil {
		return nil, e
	}
	defer r.Close()
	b, e := io.ReadAll(io.LimitReader(r, MaxTextFile+1))
	if e != nil {
		return nil, fileError(e)
	}
	if len(b) > MaxTextFile {
		return nil, ErrFileTooLarge
	}
	return b, nil
}

func (f *Files) ReadText(p string) (model.FileText, error) {
	out := model.FileText{Path: p}
	b, e := f.content(p)
	if e != nil {
		return out, e
	}
	if !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 {
		return out, ErrFileNotText
	}
	if i, e := f.client.Stat(p); e == nil {
		out.ChangedAt = i.ModTime().UTC()
	}
	out.Text, out.Revision, out.Size = string(b), revision(b), int64(len(b))
	return out, nil
}

func beside(p, kind string) string {
	b := make([]byte, 6)
	rand.Read(b)
	return path.Join(path.Dir(p), "."+path.Base(p)+".kumo-"+kind+"-"+hex.EncodeToString(b))
}

func (f *Files) create(p string, b []byte) error {
	w, e := f.client.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL)
	if e != nil {
		if _, exists := f.client.Lstat(p); exists == nil {
			return ErrFileExists
		}
		return fileError(e)
	}
	w.Chmod(0o600)
	_, e = w.Write(b)
	if ce := w.Close(); e == nil {
		e = ce
	}
	if e != nil {
		f.client.Remove(p)
	}
	return fileError(e)
}

// SaveText replaces the content of a text file, or creates it when expected is
// empty. An existing file is written in place: replacing it would change its
// owner and would not reach a container that mounts that single file. A copy is
// kept next to it until the new content has been read back.
func (f *Files) SaveText(p, text, expected string) (model.FileText, error) {
	b := []byte(text)
	if len(b) > MaxTextFile {
		return model.FileText{}, ErrFileTooLarge
	}
	if expected == "" {
		if e := f.create(p, b); e != nil {
			return model.FileText{}, e
		}
		f.client.Chmod(p, 0o644)
		return f.ReadText(p)
	}
	old, e := f.content(p)
	if e != nil {
		return model.FileText{}, e
	}
	if revision(old) != expected {
		return model.FileText{}, ErrFileChanged
	}
	backup := beside(p, "backup")
	if e = f.create(backup, old); e != nil {
		return model.FileText{}, e
	}
	w, e := f.client.OpenFile(p, os.O_WRONLY)
	if e != nil {
		f.client.Remove(backup) // nothing was touched
		return model.FileText{}, fileError(e)
	}
	_, e = w.Write(b)
	if e == nil {
		e = w.Truncate(int64(len(b)))
	}
	if ce := w.Close(); e == nil {
		e = ce
	}
	saved, re := f.ReadText(p)
	if e != nil || re != nil || saved.Revision != revision(b) {
		return model.FileText{}, ErrFileIncomplete
	}
	f.client.Remove(backup)
	return saved, nil
}

// Upload stores a new file and shows it only once it is complete.
func (f *Files) Upload(p string, r io.Reader, size int64, replace bool) error {
	old, e := f.client.Stat(p)
	if e == nil && !old.Mode().IsRegular() {
		return ErrFileKind
	}
	if e == nil && !replace {
		return ErrFileExists
	}
	part := beside(p, "part")
	w, e2 := f.client.OpenFile(part, os.O_WRONLY|os.O_CREATE|os.O_EXCL)
	if e2 != nil {
		return fileError(e2)
	}
	n, e2 := io.Copy(w, io.LimitReader(r, size+1))
	if ce := w.Close(); e2 == nil {
		e2 = ce
	}
	if e2 == nil && n != size {
		e2 = io.ErrUnexpectedEOF
	}
	if e2 == nil {
		mode := fs.FileMode(0o644)
		if e == nil {
			mode = old.Mode().Perm()
		}
		f.client.Chmod(part, mode)
		if replace {
			e2 = f.client.PosixRename(part, p)
		} else {
			e2 = f.rename(part, p)
		}
	}
	if e2 != nil {
		f.client.Remove(part)
	}
	return fileError(e2)
}

func (f *Files) Mkdir(p string) error {
	if _, e := f.client.Lstat(p); e == nil {
		return ErrFileExists
	}
	return fileError(f.client.Mkdir(p))
}

// rename never replaces what is already there.
func (f *Files) rename(from, to string) error {
	if _, e := f.client.Lstat(to); e == nil {
		return ErrFileExists
	}
	return f.client.Rename(from, to)
}
func (f *Files) Rename(from, to string) error { return fileError(f.rename(from, to)) }

// Delete removes one file, one link (not what it points to) or an empty folder.
func (f *Files) Delete(p string) error {
	if p == "/" {
		return ErrFilePath
	}
	i, e := f.client.Lstat(p)
	if e != nil {
		return fileError(e)
	}
	if !i.IsDir() {
		return fileError(f.client.Remove(p))
	}
	list, e := f.client.ReadDir(p)
	if e != nil {
		return fileError(e)
	}
	if len(list) > 0 {
		return ErrFolderNotEmpty
	}
	return fileError(f.client.RemoveDirectory(p))
}
