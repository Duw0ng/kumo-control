package httpapi

import (
	"archive/tar"
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/Duw0ng/kumo-control/internal/jobs"
	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/remote"
	"github.com/Duw0ng/kumo-control/internal/store"
)

// withProjects connects for one operation on ~/kumo, which needs the same
// permission as files and the terminal.
func (a *API) withProjects(w http.ResponseWriter, r *http.Request, limit time.Duration, run func(context.Context, model.Server, []byte) (any, error)) {
	s, key, ok := a.getKey(w, r)
	if !ok {
		return
	}
	defer clear(key)
	if !s.Terminal {
		failCode(w, 403, "terminal_disabled", "Terminal and files are disabled for this server")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), limit)
	defer cancel()
	out, e := run(ctx, s, key)
	if e != nil {
		importError(w, e)
		return
	}
	respond(w, 200, out)
}

var errAudit = errors.New("audit unavailable")

func importError(w http.ResponseWriter, e error) {
	code, message := remote.ErrorInfo(e)
	status := map[string]int{"import_name": 400, "import_url": 400, "import_archive": 400, "import_limit": 413, "import_exists": 409, "upload_compose": 409, "upload_gone": 404, "import_missing": 404, "git_repo": 409, "git_key": 502, "version_missing": 404, "version_files": 409, "file_permission": 403, "join_files": 409, "join_taken": 409, "join_names": 409, "join_network": 409, "site_host": 400, "site_taken": 409, "site_missing": 404, "site_target": 409, "site_closed": 409, "site_redirect": 409, "site_used": 409, "home_factor": 409, "proxy_not_ready": 409, "proxy_changed": 409, "proxy_rejected": 422, "firewall_rule": 400, "firewall_kind": 409, "firewall_ssh": 409, "firewall_gone": 409, "firewall_failed": 502, "service_sudo": 409, "copy_source": 409, "copy_shared": 409, "copy_compose": 422, "copy_clone": 502, "task_invalid": 400, "task_schedule": 400, "task_cron": 409, "task_denied": 409, "task_changed": 409, "task_missing": 404, "task_running": 409, "move_same": 400, "home_refused": 409, "home_gone": 404, "home_start": 502, "home_data": 502, "home_build": 502, "firewall_on": 409, "firewall_undone": 502, "linux_name": 400, "linux_key": 400, "linux_taken": 409, "linux_gone": 404, "linux_core": 409, "linux_busy": 409, "linux_failed": 502, "database_name": 400, "database_taken": 409, "database_user": 409, "database_failed": 502, "database_core": 409, "database_gone": 404, "database_used": 409, "database_owns": 409}[code]
	switch {
	case errors.Is(e, errAudit):
		failCode(w, 503, "audit_unavailable", "Audit unavailable; operation blocked")
	case errors.Is(e, store.ErrNotFound):
		failCode(w, 409, "auto_needed", "Turn automatic updates on first")
	case errors.Is(e, errControl):
		failCode(w, 403, "control_disabled", "Container control is disabled for this server")
	case errors.Is(e, remote.ErrInterrupted):
		failCode(w, 502, "action_uncertain", "The connection was lost; check the result before retrying")
	case errors.Is(e, remote.ErrFileIncomplete):
		failCode(w, 502, "import_incomplete", "The server did not receive the whole project")
	case status != 0:
		failCode(w, status, code, message)
	default:
		remoteError(w, e)
	}
}

// ownFolder is a folder of the project that a container uses; a name with a dot
// may be a file.
var ownFolder = regexp.MustCompile(`(?m)^\s*-\s*["']?\./([A-Za-z0-9_-]{1,60}):/`)

func (a *API) listImports(w http.ResponseWriter, r *http.Request) {
	a.withProjects(w, r, 20*time.Second, func(ctx context.Context, s model.Server, key []byte) (any, error) {
		return a.remote.ListProjects(ctx, s, key)
	})
}

func (a *API) inspectImport(w http.ResponseWriter, r *http.Request) {
	a.withProjects(w, r, 20*time.Second, func(ctx context.Context, s model.Server, key []byte) (any, error) {
		return a.remote.InspectProject(ctx, s, key, r.PathValue("name"))
	})
}

// create audits, unpacks the files and answers with what was found.
func (a *API) create(w http.ResponseWriter, r *http.Request, name string, limit time.Duration, write func(*tar.Writer) error) {
	if !remote.ValidImportName(name) {
		importError(w, remote.ErrImportName)
		return
	}
	a.withProjects(w, r, limit, func(ctx context.Context, s model.Server, key []byte) (any, error) {
		target := "~/kumo/" + name
		if e := a.audit(ctx, "project.import", s.ID, target, "requested"); e != nil {
			return nil, errAudit
		}
		e := a.remote.CreateProject(ctx, s, key, name, write)
		result := "ok"
		if e != nil {
			result = "failed"
		}
		done, stop := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Second)
		a.audit(done, "project.import", s.ID, target, result)
		stop()
		if e != nil {
			return nil, e
		}
		return a.remote.InspectProject(ctx, s, key, name)
	})
}

func (a *API) importText(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Name    string `json:"name"`
		Compose string `json:"compose"`
		Env     string `json:"env"`
		URL     string `json:"url"`
		Branch  string `json:"branch"`
		Private bool   `json:"private"`
		Confirm bool   `json:"confirm"`
	}
	if !decodeLimit(w, r, &b, 2<<20) {
		return
	}
	if !b.Confirm {
		failCode(w, 400, "confirmation_required", "Explicit confirmation required")
		return
	}
	if b.URL == "" {
		if strings.TrimSpace(b.Compose) == "" {
			failCode(w, 400, "import_empty", "There is nothing to import")
			return
		}
		files := map[string]string{"compose.yaml": strings.ReplaceAll(b.Compose, "\r\n", "\n")}
		if b.Env != "" {
			files[".env"] = strings.ReplaceAll(b.Env, "\r\n", "\n")
		}
		a.create(w, r, b.Name, 30*time.Second, func(out *tar.Writer) error {
			// Docker would make these folders as root, and then nobody could
			// upload anything to them.
			made := map[string]bool{}
			for _, m := range ownFolder.FindAllStringSubmatch(files["compose.yaml"], 40) {
				if made[m[1]] {
					continue
				}
				made[m[1]] = true
				if e := out.WriteHeader(&tar.Header{Name: m[1] + "/", Mode: 0o755, Typeflag: tar.TypeDir, ModTime: time.Now()}); e != nil {
					return e
				}
			}
			return remote.PackFiles(files)(out)
		})
		return
	}
	address, e := remote.GitAddress(b.URL, b.Private)
	if e == nil && !remote.ValidImportName(b.Name) {
		e = remote.ErrImportName
	}
	if e != nil {
		importError(w, e)
		return
	}
	s, ok := a.get(w, r)
	if !ok {
		return
	}
	if !s.Terminal {
		failCode(w, 403, "terminal_disabled", "Terminal and files are disabled for this server")
		return
	}
	a.projectJob(w, r, model.Job{ServerID: s.ID, Project: b.Name, Action: model.JobClone}, func(run jobs.Runner, j model.Job, out outputWriter) {
		run.RunClone(j, address, b.Branch, out)
	})
}

// importArchive keeps the upload in a temporary file while it is checked.
func (a *API) importArchive(w http.ResponseWriter, r *http.Request) {
	a.receive(w, r, func(r *http.Request, write func(*tar.Writer) error) {
		a.create(w, r, r.URL.Query().Get("name"), archiveTime, write)
	})
}

const archiveTime = 15 * time.Minute

// uploadable: Git brings its own versions, and Kumo updates itself.
func uploadable(p model.ComposePlan) bool {
	return p.Imported && !p.Git && p.Project != model.HomeProject
}

// stageUpload receives a new version of a project and compares it. What runs is
// not touched.
func (a *API) stageUpload(w http.ResponseWriter, r *http.Request) {
	target := model.ComposeTarget{Project: r.PathValue("project"), File: r.URL.Query().Get("file")}
	if target.Project == model.HomeProject {
		failCode(w, 409, "not_imported", "Only available for projects imported with Kumo")
		return
	}
	a.receive(w, r, func(r *http.Request, write func(*tar.Writer) error) {
		a.withProjects(w, r, archiveTime, func(ctx context.Context, s model.Server, key []byte) (any, error) {
			if a.audit(ctx, "project.upload", s.ID, target.Project, "requested") != nil {
				return nil, errAudit
			}
			return a.remote.StageUpload(ctx, s, key, target, write)
		})
	})
}

func (a *API) uploads(w http.ResponseWriter, r *http.Request) {
	a.withProjects(w, r, 20*time.Second, func(ctx context.Context, s model.Server, key []byte) (any, error) {
		return a.remote.Uploads(ctx, s, key, r.PathValue("project"))
	})
}

func (a *API) receive(w http.ResponseWriter, r *http.Request, use func(*http.Request, func(*tar.Writer) error)) {
	if media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); media != "application/octet-stream" || r.Header.Get("Origin") != a.origin {
		failCode(w, 415, "unsupported_media", "Unsupported upload")
		return
	}
	if r.ContentLength <= 0 || r.ContentLength > remote.MaxArchive {
		importError(w, remote.ErrImportLimit)
		return
	}
	ctx, cancel := context.WithCancelCause(r.Context())
	defer cancel(nil)
	transfer, ok := a.transfers.add(r, r.PathValue("id"), model.LevelManage, cancel)
	if !ok {
		failCode(w, 429, "transfer_limit", "Too many transfers")
		return
	}
	defer a.transfers.remove(transfer)
	r = r.WithContext(ctx)
	s, ok := a.get(w, r)
	if !ok {
		return
	}
	if !s.Terminal { // before receiving anything
		failCode(w, 403, "terminal_disabled", "Terminal and files are disabled for this server")
		return
	}
	file, e := os.CreateTemp(a.backups.Dir, ".import-*") // empty: the system's folder
	if e != nil {
		failCode(w, 500, "backup_disk", "Could not store the upload")
		return
	}
	defer os.Remove(file.Name())
	defer file.Close()
	n, e := io.Copy(file, contextReader{ctx, rollingReader{r.Body, http.NewResponseController(w)}})
	if e != nil || n != r.ContentLength {
		failCode(w, 400, "import_incomplete", "The upload was interrupted")
		return
	}
	write, e := remote.PackArchive(file, n)
	if e != nil {
		importError(w, e)
		return
	}
	http.NewResponseController(w).SetWriteDeadline(time.Now().Add(20 * time.Minute))
	use(r, write)
}
