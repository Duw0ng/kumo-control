// pack makes the compressed files of a version. Two computers with the same
// files and the same Go make the same bytes: no dates, owners or order of the
// disk. Programs like gzip and zip change from one system to another.
//
//	go run ./scripts/pack tar  OUTPUT FOLDER
//	go run ./scripts/pack zip  OUTPUT FOLDER
package main

import (
	"archive/tar"
	"archive/zip"
	"compress/flate"
	"compress/gzip"
	"errors"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"time"
)

var moment = time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)

func main() {
	if len(os.Args) != 4 || os.Args[1] != "tar" && os.Args[1] != "zip" {
		log.Fatal("usage: pack tar|zip OUTPUT FOLDER")
	}
	out, e := os.OpenFile(os.Args[2], os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if e != nil {
		log.Fatal(e)
	}
	if os.Args[1] == "tar" {
		e = tarball(out, os.Args[3])
	} else {
		e = zipped(out, os.Args[3])
	}
	if e = errors.Join(e, out.Close()); e != nil {
		log.Fatal(e)
	}
}

// each visits the files in order of name, which is how WalkDir goes.
func each(root string, do func(name string, size int64, body io.Reader) error) error {
	return filepath.WalkDir(root, func(p string, d fs.DirEntry, e error) error {
		if e != nil || d.IsDir() {
			return e
		}
		if !d.Type().IsRegular() {
			return errors.New("not a plain file: " + p)
		}
		name, e := filepath.Rel(root, p)
		if e != nil {
			return e
		}
		f, e := os.Open(p)
		if e != nil {
			return e
		}
		defer f.Close()
		i, e := f.Stat()
		if e != nil {
			return e
		}
		return do(filepath.ToSlash(name), i.Size(), f)
	})
}

func tarball(out io.Writer, root string) error {
	z, e := gzip.NewWriterLevel(out, gzip.BestCompression)
	if e != nil {
		return e
	}
	w := tar.NewWriter(z)
	e = each(root, func(name string, size int64, body io.Reader) error {
		if e := w.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: name, Size: size, Mode: 0o644, ModTime: moment, Format: tar.FormatUSTAR}); e != nil {
			return e
		}
		_, e := io.Copy(w, body)
		return e
	})
	return errors.Join(e, w.Close(), z.Close())
}

func zipped(out io.Writer, root string) error {
	w := zip.NewWriter(out)
	w.RegisterCompressor(zip.Deflate, func(o io.Writer) (io.WriteCloser, error) { return flate.NewWriter(o, flate.BestCompression) })
	e := each(root, func(name string, _ int64, body io.Reader) error {
		f, e := w.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: moment})
		if e != nil {
			return e
		}
		_, e = io.Copy(f, body)
		return e
	})
	return errors.Join(e, w.Close())
}
