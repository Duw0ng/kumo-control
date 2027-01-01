package httpapi

import (
	"context"
	"errors"
	"io"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/remote"
)

// Files need the terminal permission: a shell already gives the same access.
const (
	maxTransfers    = 4
	transferIdle    = 60 * time.Second
	transferMaxTime = 4 * time.Hour
)

// isTransfer recognizes requests that move whole files and own their limits.
func isTransfer(r *http.Request) bool {
	return strings.HasPrefix(r.URL.Path, "/api/v1/backups/") && strings.HasSuffix(r.URL.Path, "/download") || strings.HasPrefix(r.URL.Path, "/api/v1/servers/") && (strings.HasSuffix(r.URL.Path, "/files/download") || strings.HasSuffix(r.URL.Path, "/files/upload") || strings.HasSuffix(r.URL.Path, "/imports/archive") || strings.HasSuffix(r.URL.Path, "/uploads/archive"))
}

func fileFailure(w http.ResponseWriter, e error) {
	for _, known := range []struct {
		error
		status int
		code   string
	}{
		{remote.ErrFileMissing, 404, "file_not_found"}, {remote.ErrFilePermission, 403, "file_permission"},
		{remote.ErrFileExists, 409, "file_exists"}, {remote.ErrFileChanged, 409, "file_changed"},
		{remote.ErrFileTooLarge, 413, "file_too_large"}, {remote.ErrFileNotText, 415, "file_not_text"},
		{remote.ErrFileKind, 409, "file_kind"}, {remote.ErrFolderNotEmpty, 409, "folder_not_empty"},
		{remote.ErrFilePath, 400, "file_path"}, {remote.ErrFileIncomplete, 502, "file_incomplete"},
	} {
		if errors.Is(e, known.error) {
			failCode(w, known.status, known.code, known.Error())
			return
		}
	}
	remoteError(w, e)
}

// filePath validates the path and asks for a second, explicit request before
// handing over something that looks like a key or a password file.
func filePath(w http.ResponseWriter, raw string, reading, accepted bool) (string, bool) {
	p, e := remote.CleanPath(raw)
	if e != nil {
		fileFailure(w, e)
		return "", false
	}
	if reading && !accepted && remote.Sensitive(p) {
		failCode(w, 409, "file_sensitive", "This file may contain secrets; confirm to open it")
		return "", false
	}
	return p, true
}

// withFiles opens one connection for one operation. With an action, the access
// is audited before it happens, with its path and never its content.
func (a *API) withFiles(w http.ResponseWriter, r *http.Request, action, target string, run func(context.Context, *remote.Files) error) {
	limit := 20 * time.Second
	base := r.Context()
	var entry int
	if isTransfer(r) {
		limit = transferMaxTime
		ctx, cancel := context.WithCancelCause(base)
		defer cancel(nil)
		var ok bool
		if entry, ok = a.transfers.add(r, r.PathValue("id"), model.LevelManage, cancel); !ok {
			failCode(w, 429, "transfer_limit", "Too many transfers")
			return
		}
		defer a.transfers.remove(entry)
		base = ctx
	} else {
		if !a.acquire(w) {
			return
		}
		defer a.release()
	}
	s, key, ok := a.getKey(w, r)
	if !ok {
		return
	}
	defer clear(key)
	if !s.Terminal {
		failCode(w, 403, "terminal_disabled", "Terminal and files are disabled for this server")
		return
	}
	if action != "" && !a.begin(w, r, action, s.ID, target) {
		return
	}
	ctx, cancel := context.WithTimeout(base, limit)
	defer cancel()
	files, e := a.remote.OpenFiles(ctx, s, key)
	if e == nil {
		e = run(ctx, files)
		files.Close()
	}
	if action != "" {
		result := "ok"
		if e != nil {
			result = "failed"
		}
		done, stop := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Second)
		a.audit(done, action, s.ID, target, result)
		stop()
	}
	if e != nil && !errors.Is(e, errAnswered) {
		if ctx.Err() != nil {
			e = remote.ErrTimeout
		}
		fileFailure(w, e)
	}
}

// errAnswered: the operation failed after the response had started.
var errAnswered = errors.New("already answered")

func (a *API) listFiles(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Query().Get("path")
	a.withFiles(w, r, "", "", func(_ context.Context, f *remote.Files) error {
		list, e := f.List(p)
		if e == nil {
			respond(w, 200, list)
		}
		return e
	})
}

func (a *API) readFile(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	p, ok := filePath(w, q.Get("path"), true, q.Get("sensitive") == "1")
	if !ok {
		return
	}
	a.withFiles(w, r, "file.read", p, func(_ context.Context, f *remote.Files) error {
		text, e := f.ReadText(p)
		if e == nil {
			respond(w, 200, text)
		}
		return e
	})
}

// saveFile has its own size limit: the file limit plus JSON escaping.
func (a *API) saveFile(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Path     string `json:"path"`
		Text     string `json:"text"`
		Revision string `json:"revision"` // empty creates a new file
	}
	if !decodeLimit(w, r, &b, 7*remote.MaxTextFile) {
		return
	}
	p, ok := filePath(w, b.Path, false, true)
	if !ok {
		return
	}
	a.withFiles(w, r, "file.save", p, func(_ context.Context, f *remote.Files) error {
		saved, e := f.SaveText(p, b.Text, b.Revision)
		if e == nil {
			saved.Text = "" // the browser already has it
			respond(w, 200, saved)
		}
		return e
	})
}

// changeFile covers the small operations: mkdir, rename and delete.
func (a *API) changeFile(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Action  string `json:"action"`
		Path    string `json:"path"`
		To      string `json:"to"`
		Confirm bool   `json:"confirm"`
	}
	if !decode(w, r, &b) {
		return
	}
	if !b.Confirm {
		failCode(w, 400, "confirmation_required", "Explicit confirmation required")
		return
	}
	p, ok := filePath(w, b.Path, false, true)
	if !ok {
		return
	}
	target := p
	var run func(f *remote.Files) error
	switch b.Action {
	case "mkdir":
		run = func(f *remote.Files) error { return f.Mkdir(p) }
	case "delete":
		run = func(f *remote.Files) error { return f.Delete(p) }
	case "rename":
		to, ok := filePath(w, b.To, false, true)
		if !ok {
			return
		}
		target = p + " → " + to
		run = func(f *remote.Files) error { return f.Rename(p, to) }
	default:
		failCode(w, 400, "invalid_action", "Unknown file action")
		return
	}
	a.withFiles(w, r, "file."+b.Action, target, func(_ context.Context, f *remote.Files) error {
		e := run(f)
		if e == nil {
			respond(w, 200, map[string]bool{"done": true})
		}
		return e
	})
}

func (a *API) downloadFile(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	p, ok := filePath(w, q.Get("path"), true, q.Get("sensitive") == "1")
	if !ok {
		return
	}
	a.withFiles(w, r, "file.download", p, func(ctx context.Context, f *remote.Files) error {
		in, size, e := f.Open(p)
		if e != nil {
			return e
		}
		defer in.Close()
		control := http.NewResponseController(w)
		// Always a download: a page stored on a server must never run here.
		attachment(w, path.Base(p))
		w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
		n, e := io.Copy(rolling{w, control}, io.LimitReader(in, size))
		if e != nil || n != size {
			// Without the promised length the browser reports a failed download.
			abort(control)
			return errAnswered
		}
		return nil
	})
}

// rolling extends the server's write limit while the browser keeps reading.
type rolling struct {
	w       io.Writer
	control *http.ResponseController
}

func (r rolling) Write(p []byte) (int, error) {
	r.control.SetWriteDeadline(time.Now().Add(transferIdle))
	return r.w.Write(p)
}

func abort(c *http.ResponseController) { c.SetWriteDeadline(time.Now()) }

type rollingReader struct {
	r       io.Reader
	control *http.ResponseController
}

func (r rollingReader) Read(p []byte) (int, error) {
	r.control.SetReadDeadline(time.Now().Add(transferIdle))
	return r.r.Read(p)
}

func (a *API) uploadFile(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	p, ok := filePath(w, q.Get("path"), false, true)
	if !ok {
		return
	}
	// A simple form from another site cannot send this type, on top of the
	// Origin check that every change already has.
	if r.Header.Get("Content-Type") != "application/octet-stream" || r.ContentLength < 0 {
		failCode(w, 415, "invalid_upload", "Send the file as application/octet-stream with its length")
		return
	}
	if r.ContentLength > remote.MaxUpload {
		fileFailure(w, remote.ErrFileTooLarge)
		return
	}
	control := http.NewResponseController(w)
	control.SetWriteDeadline(time.Now().Add(transferMaxTime))
	a.withFiles(w, r, "file.upload", p, func(_ context.Context, f *remote.Files) error {
		e := f.Upload(p, rollingReader{r.Body, control}, r.ContentLength, q.Get("replace") == "1")
		if e == nil {
			respond(w, 200, map[string]bool{"done": true})
		}
		return e
	})
}
