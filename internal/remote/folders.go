package remote

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
)

var (
	ErrFolders     = errors.New("invalid folders")
	ErrFolderGone  = errors.New("a chosen folder is not in the container")
	ErrCopyBroken  = errors.New("the copy stopped halfway")
	ErrRestoreHalf = errors.New("the restore stopped halfway")
	ErrMustStop    = errors.New("stop the container first")
)

// CleanFolders checks paths inside a container and drops the ones that are
// already inside another.
func CleanFolders(paths []string) ([]string, error) {
	out := []string{}
	for _, p := range paths {
		clean := path.Clean(p)
		if !strings.HasPrefix(p, "/") || clean == "/" || len(p) > 1000 || strings.ContainsAny(p, "\x00\r\n") {
			return nil, ErrFolders
		}
		for _, system := range []string{"/proc", "/sys", "/dev"} {
			if within(clean, system) {
				return nil, ErrFolders
			}
		}
		out = append(out, clean)
	}
	slices.Sort(out)
	out = slices.Compact(out)
	kept := []string{}
	for _, p := range out {
		if !slices.ContainsFunc(kept, func(k string) bool { return within(p, k) }) {
			kept = append(kept, p)
		}
	}
	if len(kept) == 0 || len(kept) > 50 {
		return nil, ErrFolders
	}
	return kept, nil
}

func within(p, folder string) bool { return p == folder || strings.HasPrefix(p, folder+"/") }

// Folders lists what a container keeps outside itself, with sizes when the
// container is running and has the tool to measure.
func (SSH) Folders(ctx context.Context, s model.Server, key []byte, id string) ([]model.Folder, error) {
	if !s.Backup {
		return nil, errors.New("backups disabled")
	}
	if !ValidContainerID(id) {
		return nil, errors.New("invalid container ID")
	}
	c, e := connect(ctx, s, key)
	if e != nil {
		return nil, e
	}
	defer c.Close()
	d, e := newDocker(ctx, c.client)
	if e != nil {
		return nil, e
	}
	defer d.close()
	info, e := d.details(ctx, id)
	if e != nil {
		return nil, e
	}
	out := []model.Folder{}
	measure := ""
	for _, m := range info.Mounts {
		if p, e := CleanFolders([]string{m.Destination}); e != nil || p[0] != m.Destination || m.Type != "bind" && m.Type != "volume" || strings.HasSuffix(m.Source, ".sock") || !d.folder(ctx, id, m.Destination) {
			continue
		}
		out = append(out, model.Folder{Path: m.Destination, Source: m.Source, Size: -1})
		measure += " " + quote(m.Destination)
	}
	if info.Status == "running" && measure != "" {
		text, _ := c.command("timeout 15 docker exec " + id + " du -sk --" + measure + " 2>/dev/null; exit 0")
		for _, line := range strings.Split(text, "\n") {
			size, p, ok := strings.Cut(line, "\t")
			if n, e := strconv.ParseInt(size, 10, 64); ok && e == nil {
				for i := range out {
					if out[i].Path == p {
						out[i].Size = n * 1024
					}
				}
			}
		}
	}
	return out, nil
}

// folder tells a mounted folder from a single mounted file.
func (d *dockerClient) folder(ctx context.Context, id, p string) bool {
	r, e := d.request(ctx, http.MethodHead, d.api+"/containers/"+id+"/archive?path="+url.QueryEscape(p))
	if e != nil || r == nil {
		return false
	}
	r.Body.Close()
	raw, e := base64.StdEncoding.DecodeString(r.Header.Get("X-Docker-Container-Path-Stat"))
	var stat struct{ Mode fs.FileMode }
	return e == nil && json.Unmarshal(raw, &stat) == nil && stat.Mode.IsDir()
}

// tailReader remembers the end of a stream.
type tailReader struct {
	r    io.Reader
	tail []byte
}

func (t *tailReader) Read(p []byte) (int, error) {
	n, e := t.r.Read(p)
	t.tail = append(t.tail, p[max(0, n-1024):n]...)
	t.tail = t.tail[max(0, len(t.tail)-1024):]
	return n, e
}

// repack passes one folder's tar on, with paths from the root of the
// container. Docker writes the closing blocks only if it could read it all.
func repack(in io.Reader, root string, out *tar.Writer) (int, error) {
	source := &tailReader{r: in}
	r := tar.NewReader(source)
	base, files, first := path.Base(root), 0, true
	place := func(name string) (string, bool) {
		clean := path.Clean(name)
		if clean != base && !strings.HasPrefix(clean, base+"/") {
			return "", false
		}
		return strings.TrimPrefix(root+strings.TrimPrefix(clean, base), "/"), true
	}
	for {
		h, e := r.Next()
		if e == io.EOF {
			break
		}
		if e != nil {
			return files, ErrCopyBroken
		}
		name, ok := place(h.Name)
		if !ok {
			return files, ErrCopyBroken
		}
		if first && h.Typeflag != tar.TypeDir {
			return files, ErrFolders // a single mounted file cannot be put back this way
		}
		first = false
		if h.Name = name; h.Typeflag == tar.TypeDir {
			h.Name += "/"
		}
		if h.Typeflag == tar.TypeLink {
			if h.Linkname, ok = place(h.Linkname); !ok {
				return files, ErrCopyBroken
			}
		}
		longNames(h)
		if e = out.WriteHeader(h); e != nil {
			return files, e
		}
		if h.Typeflag == tar.TypeReg {
			files++
			if _, e = io.Copy(out, r); e != nil {
				if errors.Is(e, io.ErrUnexpectedEOF) {
					return files, ErrCopyBroken
				}
				return files, e
			}
		}
	}
	if _, e := io.Copy(io.Discard, source); e != nil || len(source.tail) < 1024 || bytes.ContainsFunc(source.tail, func(c rune) bool { return c != 0 }) {
		return files, ErrCopyBroken
	}
	return files, nil
}

// CopyFolders writes one tar with every folder. It reads through Docker, so it
// works for files of any owner and also with the container stopped.
func (SSH) CopyFolders(ctx context.Context, s model.Server, key []byte, id string, paths []string, out io.Writer) error {
	if !s.Backup || !ValidContainerID(id) {
		return errors.New("backups disabled")
	}
	paths, e := CleanFolders(paths)
	if e != nil {
		return e
	}
	return withDocker(ctx, s, key, func(ctx context.Context, d *dockerClient) error {
		w := tar.NewWriter(out)
		for _, p := range paths {
			r, e := d.request(ctx, http.MethodGet, d.api+"/containers/"+id+"/archive?path="+url.QueryEscape(p))
			var refused *DockerError
			if errors.As(e, &refused) && refused.Status == 404 {
				return ErrFolderGone
			}
			if e != nil {
				return e
			}
			if r == nil {
				return ErrRemote
			}
			_, e = repack(r.Body, p, w)
			r.Body.Close()
			if e != nil {
				if ctx.Err() != nil {
					return ErrTimeout
				}
				return e
			}
		}
		return w.Close()
	})
}

// withDocker is for long transfers: the connection is kept alive.
func withDocker(ctx context.Context, s model.Server, key []byte, run func(context.Context, *dockerClient) error) error {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	c, e := connect(ctx, s, key)
	if e != nil {
		return e
	}
	defer c.Close()
	go keepAlive(ctx, c)
	d, e := newDocker(ctx, c.client)
	if e != nil {
		return e
	}
	defer d.close()
	return run(ctx, d)
}

// Aside is where a restored copy goes when it must not replace anything.
func Aside(at time.Time) string { return "kumo-restored-" + at.UTC().Format("20060102-150405") }

// longNames uses the format without limits. The one that was read may not
// hold a longer path, and its old names must not come back.
func longNames(h *tar.Header) {
	h.Format = tar.FormatPAX
	delete(h.PAXRecords, "path")
	delete(h.PAXRecords, "linkpath")
}

// relocate moves every entry of a copy into a folder inside its own root, so
// it lands on the same disk or volume but next to the present files.
func relocate(in io.Reader, roots []string, aside string, out io.Writer) error {
	r, w := tar.NewReader(in), tar.NewWriter(out)
	place := func(name string) (string, bool) {
		full := "/" + strings.Trim(name, "/")
		for _, root := range roots {
			if within(full, root) {
				return strings.TrimPrefix(root+"/"+aside+strings.TrimPrefix(full, root), "/"), true
			}
		}
		return "", false
	}
	for {
		h, e := r.Next()
		if e == io.EOF {
			return w.Close()
		}
		if e != nil {
			return e
		}
		if aside != "" {
			name, ok := place(h.Name)
			if !ok {
				return ErrFolders
			}
			if h.Name = name; h.Typeflag == tar.TypeDir {
				h.Name += "/"
			}
			if h.Typeflag == tar.TypeLink {
				if h.Linkname, ok = place(h.Linkname); !ok {
					return ErrFolders
				}
			}
		}
		longNames(h)
		if e = w.WriteHeader(h); e != nil {
			return e
		}
		if _, e = io.Copy(w, r); e != nil {
			return e
		}
	}
}

// eachRoot gives the part of every folder apart, with names that begin in it.
// Docker refuses to write from the root of a container that is read-only, even
// when the files belong to one of its volumes.
func eachRoot(in io.Reader, roots []string, put func(root string, part io.Reader) error) error {
	r := tar.NewReader(in)
	h, e := r.Next()
	for e == nil {
		i := slices.IndexFunc(roots, func(root string) bool { return within("/"+strings.Trim(h.Name, "/"), root) })
		if i < 0 {
			return ErrFolders
		}
		root := roots[i]
		pr, pw := io.Pipe()
		done := make(chan error, 1)
		go func() {
			e := put(root, pr)
			pr.CloseWithError(io.ErrClosedPipe) // whoever writes does not wait for ever
			done <- e
		}()
		w := tar.NewWriter(pw)
		var bad error
		for e == nil && bad == nil && within("/"+strings.Trim(h.Name, "/"), root) {
			inside := func(name string) string {
				return "." + strings.TrimPrefix("/"+strings.Trim(name, "/"), root)
			}
			if h.Name = inside(h.Name); h.Typeflag == tar.TypeDir {
				h.Name += "/"
			}
			if h.Typeflag == tar.TypeLink {
				h.Linkname = inside(h.Linkname)
			}
			longNames(h)
			if bad = w.WriteHeader(h); bad == nil {
				_, bad = io.Copy(w, r)
			}
			if bad == nil {
				h, e = r.Next()
			}
		}
		if bad == nil && e != nil && e != io.EOF {
			bad = e
		}
		if bad == nil {
			w.Close() // it can be refused once everything was read; done tells
			pw.Close()
		} else {
			pw.CloseWithError(fmt.Errorf("%w", bad)) // see RestoreFolders
		}
		if failed := <-done; failed != nil {
			return failed
		}
		if bad != nil {
			return ErrRestoreHalf
		}
	}
	if e != io.EOF {
		return ErrRestoreHalf
	}
	return nil
}

// RestoreFolders puts a copy back. With aside it goes to a new folder; without
// it, it replaces files, which is only allowed while the container is stopped.
func (SSH) RestoreFolders(ctx context.Context, s model.Server, key []byte, id string, roots []string, aside string, in io.Reader) error {
	if !s.Backup || !s.Control || !ValidContainerID(id) {
		return errors.New("restore not allowed")
	}
	return withDocker(ctx, s, key, func(ctx context.Context, d *dockerClient) error {
		if aside == "" {
			state, e := d.inspect(ctx, id)
			if e != nil {
				return e
			}
			if state.Status != "exited" && state.Status != "created" {
				return ErrMustStop
			}
		}
		for _, p := range roots { // a missing folder would end up inside the container and be lost
			r, e := d.request(ctx, http.MethodHead, d.api+"/containers/"+id+"/archive?path="+url.QueryEscape(p))
			if e != nil {
				var refused *DockerError
				if errors.As(e, &refused) && refused.Status == 404 {
					return ErrFolderGone
				}
				return e
			}
			if r != nil {
				r.Body.Close()
			}
		}
		var spec struct {
			HostConfig struct{ ReadonlyRootfs bool }
		}
		if e := d.json(ctx, d.api+"/containers/"+id+"/json", &spec); e != nil {
			return e
		}
		pr, pw := io.Pipe()
		defer pr.Close()
		go func() {
			e := relocate(in, roots, aside, pw)
			if e != nil {
				// net/http compares this error, and the ones of archive/tar
				// cannot be compared: that would end the whole program.
				e = fmt.Errorf("%w", e)
			}
			pw.CloseWithError(e)
		}()
		put := func(root string, part io.Reader) error {
			req, e := http.NewRequestWithContext(ctx, http.MethodPut, "http://docker"+d.api+"/containers/"+id+"/archive?path="+url.QueryEscape(root), part)
			if e != nil {
				return ErrRemote
			}
			req.Header.Set("Content-Type", "application/x-tar")
			res, e := d.http.Do(req)
			if e != nil {
				return ErrRestoreHalf
			}
			defer res.Body.Close()
			if res.StatusCode != 200 {
				return ErrRestoreHalf
			}
			return nil
		}
		if spec.HostConfig.ReadonlyRootfs {
			return eachRoot(pr, roots, put)
		}
		return put("/", pr) // this way the chosen folders get back their owner too
	})
}
