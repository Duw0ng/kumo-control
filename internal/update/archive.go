package update

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const maxPanel = 100 << 20

// Unpack opens the panel in a new folder. The file is signed, but a mistake
// while making it must not write outside either.
func Unpack(file, to string) error {
	in, e := os.Open(file)
	if e != nil {
		return ErrDisk
	}
	defer in.Close()
	zip, e := gzip.NewReader(in)
	if e != nil {
		return ErrFile
	}
	part := to + ".part"
	if os.RemoveAll(part) != nil || os.MkdirAll(part, 0o755) != nil {
		return ErrDisk
	}
	defer os.RemoveAll(part)
	r, left := tar.NewReader(zip), int64(maxPanel)
	for {
		h, e := r.Next()
		if errors.Is(e, io.EOF) {
			break
		}
		name := ""
		if e == nil {
			name = path.Clean(h.Name)
		}
		if e != nil || name == ".." || strings.HasPrefix(name, "../") || path.IsAbs(name) || strings.ContainsAny(name, `\:`) {
			return ErrFile
		}
		target := filepath.Join(part, filepath.FromSlash(name))
		switch h.Typeflag {
		case tar.TypeDir:
			e = os.MkdirAll(target, 0o755)
		case tar.TypeReg:
			if left -= h.Size; left < 0 {
				return ErrFile
			}
			if e = os.MkdirAll(filepath.Dir(target), 0o755); e == nil {
				e = write(target, r)
			}
		default:
			return ErrFile
		}
		if e != nil {
			return ErrDisk
		}
	}
	if _, e = os.Stat(filepath.Join(part, "index.html")); e != nil {
		return ErrFile
	}
	if os.RemoveAll(to) != nil || os.Rename(part, to) != nil {
		return ErrDisk
	}
	return nil
}

func write(name string, r io.Reader) error {
	f, e := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if e != nil {
		return e
	}
	_, e = io.Copy(f, r)
	return errors.Join(e, f.Close())
}
