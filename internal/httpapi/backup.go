package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/Duw0ng/kumo-control/internal/backup"
	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/remote"
	"github.com/Duw0ng/kumo-control/internal/security"
	"github.com/Duw0ng/kumo-control/internal/store"
)

func backupFailure(w http.ResponseWriter, e error) {
	status := map[error]int{backup.ErrBusy: 409, backup.ErrDisabled: 409, backup.ErrPermission: 403, backup.ErrMissing: 404, backup.ErrEngine: 409, backup.ErrSpace: 507, backup.ErrIdle: 409, remote.ErrFolders: 400, remote.ErrFolderGone: 404, backup.ErrDisk: 500, backup.ErrVerify: 500, backup.ErrDestination: 400, backup.ErrSameFolder: 400, backup.ErrOffsite: 502, backup.ErrOffsiteLogin: 502, backup.ErrOffsiteGone: 502, store.ErrNotFound: 404}
	for known, code := range status {
		if errors.Is(e, known) {
			failCode(w, code, backup.Code(e), known.Error())
			return
		}
	}
	remoteError(w, e)
}

// setBackup is its own permission: a copy contains everything the database
// has. Granting it needs the password, like the terminal.
func (a *API) setBackup(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Enabled  *bool  `json:"enabled"`
		Confirm  bool   `json:"confirm"`
		Password string `json:"password"`
	}
	if !decode(w, r, &b) {
		return
	}
	if b.Enabled == nil || !b.Confirm {
		failCode(w, 400, "confirmation_required", "Explicit confirmation required")
		return
	}
	s, ok := a.get(w, r)
	if !ok {
		return
	}
	action := "server.backup.disable"
	if *b.Enabled {
		action = "server.backup.enable"
		if !a.auth.reauthenticate(w, r, b.Password) {
			return
		}
	}
	a.audited(w, r, action, s.ID, "", func(ctx context.Context) error { return a.db.SetBackup(ctx, s.ID, *b.Enabled) }, map[string]bool{"backup": *b.Enabled})
}

func (a *API) listBackups(w http.ResponseWriter, r *http.Request) {
	list, e := a.db.Backups(r.Context())
	if e != nil {
		a.answer(w, nil, e)
		return
	}
	place, e := a.backups.Mark(r.Context(), list)
	if e != nil {
		a.answer(w, nil, e)
		return
	}
	sending := a.backups.Sending()
	testing := a.backups.Testing()
	auto, e := a.backups.AutoTests(r.Context())
	if e != nil {
		a.answer(w, nil, e)
		return
	}
	plans, e := a.db.BackupPlans(r.Context())
	done, restore := a.backups.Status()
	if u := who(r.Context()); !u.Admin {
		list = slices.DeleteFunc(list, func(b model.Backup) bool { return u.Level(b.ServerID) < model.LevelManage })
		plans = slices.DeleteFunc(plans, func(p model.BackupPlan) bool { return u.Level(p.ServerID) < model.LevelManage })
		if restore != nil && !slices.ContainsFunc(list, func(b model.Backup) bool { return b.ID == restore.Backup }) {
			restore = nil
		}
		// They see which copies are safe elsewhere, not where.
		sending = backup.Sending{}
		if place != nil {
			place = &backup.Destination{Kind: place.Kind}
		}
	}
	if place != nil {
		place.SecretKey = ""
	}
	for i := range list {
		if list[i].Status == model.BackupRunning {
			list[i].DumpSize = done
		}
	}
	a.answer(w, map[string]any{"available": a.backups.Dir != "", "folder": a.backups.Dir, "backups": list, "plans": plans, "restore": restore, "destination": place, "sending": sending, "testing": testing, "autoTests": auto}, e)
}

// setDestination sends every copy to another place, so it asks for the password.
func (a *API) setDestination(w http.ResponseWriter, r *http.Request) {
	var b struct {
		backup.Destination
		Password string `json:"password"`
		Confirm  bool   `json:"confirm"`
	}
	if !decode(w, r, &b) {
		return
	}
	if !b.Confirm {
		failCode(w, 400, "confirmation_required", "Explicit confirmation required")
		return
	}
	action, place := "backup.destination.delete", (*backup.Destination)(nil)
	if b.Kind != "" {
		action, place = "backup.destination.save", &b.Destination
		if !a.auth.reauthenticate(w, r, b.Password) {
			return
		}
	}
	if !a.begin(w, r, action, "", b.Kind) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	e := a.backups.SetDestination(ctx, place)
	result := "ok"
	if e != nil {
		result = "failed"
	}
	if !a.finish(w, r, action, "", b.Kind, result) {
		return
	}
	if e != nil {
		backupFailure(w, e)
		return
	}
	respond(w, 200, map[string]bool{"saved": true})
}

func (a *API) startBackup(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Container string   `json:"container"`
		Paths     []string `json:"paths"` // empty: the database
		Confirm   bool     `json:"confirm"`
	}
	if !decode(w, r, &b) {
		return
	}
	if !b.Confirm || b.Container == "" {
		failCode(w, 400, "confirmation_required", "Explicit confirmation required")
		return
	}
	made, e := a.backups.Start(actor(r.Context()), r.PathValue("id"), b.Container, b.Paths)
	if e != nil {
		backupFailure(w, e)
		return
	}
	respond(w, 202, made)
}

func (a *API) setPlan(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Container string   `json:"container"`
		Keep      int      `json:"keep"` // 0 removes the plan
		Files     bool     `json:"files"`
		Paths     []string `json:"paths"`
	}
	if !decode(w, r, &b) {
		return
	}
	if b.Container == "" || len(b.Container) > 300 || b.Keep < 0 || b.Keep > 90 {
		failCode(w, 400, "invalid_plan", "Keep between 1 and 90 copies")
		return
	}
	s, ok := a.get(w, r)
	if !ok {
		return
	}
	if b.Keep == 0 {
		a.audited(w, r, "backup.plan.delete", s.ID, b.Container, func(ctx context.Context) error { return a.db.DeleteBackupPlan(ctx, s.ID, b.Container, b.Files) }, map[string]bool{"deleted": true})
		return
	}
	if !s.Backup {
		backupFailure(w, backup.ErrPermission)
		return
	}
	if b.Files {
		clean, e := remote.CleanFolders(b.Paths)
		if e != nil {
			backupFailure(w, e)
			return
		}
		b.Paths = clean
	} else {
		b.Paths = nil
	}
	p := model.BackupPlan{ServerID: s.ID, Container: b.Container, Keep: b.Keep, NextAt: time.Now().UTC(), Files: b.Files, Paths: b.Paths}
	if plans, e := a.db.BackupPlans(r.Context()); e == nil {
		for _, old := range plans { // changing how many to keep must not start one
			if old.ServerID == p.ServerID && old.Container == p.Container && old.Files == p.Files {
				p.NextAt = old.NextAt
			}
		}
	}
	a.audited(w, r, "backup.plan.save", s.ID, b.Container, func(ctx context.Context) error { return a.db.SetBackupPlan(ctx, p) }, p)
}

// folders lists what a container keeps, to choose what to copy.
func (a *API) folders(w http.ResponseWriter, r *http.Request) {
	if !a.acquire(w) {
		return
	}
	defer a.release()
	s, key, ok := a.getKey(w, r)
	if !ok {
		return
	}
	defer clear(key)
	if !s.Backup {
		backupFailure(w, backup.ErrPermission)
		return
	}
	list, e := a.remote.Folders(r.Context(), s, key, r.PathValue("container"))
	if e != nil {
		remoteError(w, e)
		return
	}
	respond(w, 200, list)
}

func (a *API) cancelBackup(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Confirm bool `json:"confirm"`
	}
	if !decode(w, r, &b) {
		return
	}
	if !b.Confirm {
		failCode(w, 400, "confirmation_required", "Explicit confirmation required")
		return
	}
	if u := who(r.Context()); !u.Admin && u.Level(a.backups.Working()) < model.LevelManage {
		backupFailure(w, backup.ErrIdle)
		return
	}
	if e := a.backups.Cancel(); e != nil {
		backupFailure(w, e)
		return
	}
	respond(w, 200, map[string]bool{"cancelled": true})
}

// restoreBackup writes on the server, so it asks for the password; replacing
// files also asks for the name of the container.
func (a *API) restoreBackup(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Replace     bool   `json:"replace"`
		ConfirmName string `json:"confirmName"`
		Password    string `json:"password"`
		Confirm     bool   `json:"confirm"`
	}
	if !decode(w, r, &b) {
		return
	}
	if !b.Confirm {
		failCode(w, 400, "confirmation_required", "Explicit confirmation required")
		return
	}
	id := r.PathValue("backup")
	list, e := a.db.Backups(r.Context())
	if e != nil {
		a.answer(w, nil, e)
		return
	}
	for _, x := range list {
		if x.ID != id || who(r.Context()).Level(x.ServerID) < model.LevelManage && !who(r.Context()).Admin {
			continue
		}
		if b.Replace && b.ConfirmName != x.Container {
			failCode(w, 400, "name_confirmation_required", "Type the exact container name")
			return
		}
		if !a.auth.reauthenticate(w, r, b.Password) {
			return
		}
		out, e := a.backups.Restore(actor(r.Context()), id, b.Replace)
		if e != nil {
			backupFailure(w, e)
			return
		}
		respond(w, 202, out)
		return
	}
	backupFailure(w, backup.ErrMissing)
}

// ownBackup finds a copy of a server that the account manages. Administrators
// also reach the copies of servers that are no longer registered.
func (a *API) ownBackup(w http.ResponseWriter, r *http.Request, id string) (model.Backup, bool) {
	list, e := a.db.Backups(r.Context())
	if e != nil {
		a.answer(w, nil, e)
		return model.Backup{}, false
	}
	u := who(r.Context())
	for _, b := range list {
		if b.ID == id && (u.Admin || u.Level(b.ServerID) >= model.LevelManage) {
			return b, true
		}
	}
	backupFailure(w, backup.ErrMissing)
	return model.Backup{}, false
}

func (a *API) deleteBackup(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Confirm bool `json:"confirm"`
	}
	if !decode(w, r, &b) {
		return
	}
	if !b.Confirm {
		failCode(w, 400, "confirmation_required", "Explicit confirmation required")
		return
	}
	id := r.PathValue("backup")
	if _, ok := a.ownBackup(w, r, id); !ok {
		return
	}
	if !a.begin(w, r, "backup.delete", "", id) {
		return
	}
	e := a.backups.Delete(r.Context(), id)
	result := "ok"
	if e != nil {
		result = "failed"
	}
	if !a.finish(w, r, "backup.delete", "", id, result) {
		return
	}
	if e != nil {
		backupFailure(w, e)
		return
	}
	respond(w, 200, map[string]bool{"deleted": true})
}

// testBackup restores a copy in a throwaway database. It changes nothing that
// exists, but it runs a container, so it takes container control.
func (a *API) testBackup(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Confirm bool `json:"confirm"`
	}
	if !decode(w, r, &b) {
		return
	}
	if !b.Confirm {
		failCode(w, 400, "confirmation_required", "Explicit confirmation required")
		return
	}
	id := r.PathValue("backup")
	if _, ok := a.ownBackup(w, r, id); !ok {
		return
	}
	if e := a.backups.Test(actor(r.Context()), id); e != nil {
		backupFailure(w, e)
		return
	}
	respond(w, 202, map[string]bool{"testing": true})
}

func (a *API) setTests(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Weekly bool `json:"weekly"`
	}
	if !decode(w, r, &b) {
		return
	}
	target := "off"
	if b.Weekly {
		target = "weekly"
	}
	a.audited(w, r, "backup.tests", "", target, func(ctx context.Context) error { return a.backups.SetAutoTests(ctx, b.Weekly) }, map[string]bool{"weekly": b.Weekly})
}

func (a *API) downloadBackup(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithCancelCause(r.Context())
	defer cancel(nil)
	id := r.PathValue("backup")
	copied, ok := a.ownBackup(w, r, id)
	if !ok {
		return
	}
	entry, ok := a.transfers.add(r, copied.ServerID, model.LevelManage, cancel)
	if !ok {
		failCode(w, 429, "transfer_limit", "Too many transfers")
		return
	}
	defer a.transfers.remove(entry)
	if !a.begin(w, r, "backup.download", "", id) {
		return
	}
	b, in, e := a.backups.Open(ctx, id)
	if e != nil {
		a.finish(w, r, "backup.download", "", id, "failed")
		backupFailure(w, e)
		return
	}
	defer in.Close()
	control := http.NewResponseController(w)
	name := strings.Map(func(c rune) rune {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.' {
			return c
		}
		return '_'
	}, b.Container) + "_" + b.StartedAt.UTC().Format("2006-01-02_1504") + map[string]string{model.EngineFiles: ".tar.gz", model.EngineRedis: ".rdb.gz"}[b.Engine]
	if b.Engine != model.EngineFiles && b.Engine != model.EngineRedis {
		name += ".sql.gz"
	}
	attachment(w, name)
	_, e = io.Copy(rolling{w, control}, contextReader{ctx, in})
	result := "ok"
	if e != nil {
		result = "failed"
	}
	done, stop := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Second)
	a.audit(done, "backup.download", "", id, result)
	stop()
	if e != nil {
		// The size was not announced, so only a broken connection tells the
		// browser that the file is incomplete.
		panic(http.ErrAbortHandler)
	}
}

type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (c contextReader) Read(p []byte) (int, error) {
	if e := c.ctx.Err(); e != nil {
		return 0, e
	}
	return c.r.Read(p)
}

func attachment(w http.ResponseWriter, name string) {
	h := w.Header()
	h.Set("Content-Type", "application/octet-stream")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
}

// exported is the configuration worth moving to another installation. History,
// jobs, audit and backups stay behind.
type exported struct {
	Version string           `json:"version"`
	MadeAt  time.Time        `json:"madeAt"`
	Servers []exportedServer `json:"servers"`
	Checks  []string         `json:"checks"`
}
type exportedServer struct {
	Name        string          `json:"name"`
	Host        string          `json:"host"`
	Port        int             `json:"port"`
	Username    string          `json:"username"`
	Fingerprint string          `json:"fingerprint"`
	PrivateKey  string          `json:"privateKey"`
	Protections map[string]bool `json:"protections"`
}

func (a *API) exportConfig(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Password   string `json:"password"`
		Passphrase string `json:"passphrase"`
	}
	if !decode(w, r, &b) {
		return
	}
	if len(b.Passphrase) < security.MinPassphrase || len(b.Passphrase) > 1024 {
		failCode(w, 400, "weak_passphrase", "Use at least 12 characters")
		return
	}
	if !a.auth.reauthenticate(w, r, b.Password) {
		return
	}
	if !a.begin(w, r, "config.export", "", "") {
		return
	}
	out, e := a.collect(r.Context())
	var file []byte
	if e == nil {
		var raw []byte
		if raw, e = json.Marshal(out); e == nil {
			file, e = security.SealPassphrase(b.Passphrase, raw)
			clear(raw)
		}
	}
	result := "ok"
	if e != nil {
		result = "failed"
	}
	if !a.finish(w, r, "config.export", "", "", result) {
		return
	}
	if e != nil {
		failCode(w, 500, "export_failed", "Could not export the configuration")
		return
	}
	attachment(w, "kumo-config_"+time.Now().UTC().Format("2006-01-02")+".kumocfg")
	w.Write(file)
}

func (a *API) collect(ctx context.Context) (exported, error) {
	out := exported{Version: model.Version, MadeAt: time.Now().UTC(), Servers: []exportedServer{}, Checks: []string{}}
	list, e := a.db.List(ctx)
	if e != nil {
		return out, e
	}
	for _, item := range list {
		s, e := a.db.Get(ctx, item.ID)
		if e != nil {
			return out, e
		}
		key, e := a.vault.Open(s.ID, s.EncryptedKey)
		if e != nil {
			return out, e
		}
		choices, e := a.db.Protections(ctx, s.ID)
		if e != nil {
			return out, e
		}
		out.Servers = append(out.Servers, exportedServer{s.Name, s.Host, s.Port, s.Username, s.Fingerprint, string(key), choices})
		clear(key)
	}
	checks, e := a.db.Checks(ctx)
	for _, c := range checks {
		out.Checks = append(out.Checks, c.URL)
	}
	return out, e
}

// importConfig only adds. Servers already registered are left as they are, and
// every permission starts off, whatever it was before.
func (a *API) importConfig(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Password   string `json:"password"`
		Passphrase string `json:"passphrase"`
		File       []byte `json:"file"` // base64
	}
	if !decodeLimit(w, r, &b, 4<<20) {
		return
	}
	if !a.auth.reauthenticate(w, r, b.Password) {
		return
	}
	raw, e := security.OpenPassphrase(b.Passphrase, b.File)
	if e != nil {
		failCode(w, 400, "wrong_passphrase", "Wrong passphrase or damaged file")
		return
	}
	defer clear(raw)
	var in exported
	if e = json.Unmarshal(raw, &in); e != nil {
		failCode(w, 400, "wrong_passphrase", "Wrong passphrase or damaged file")
		return
	}
	if !a.begin(w, r, "config.import", "", "") {
		return
	}
	added, skipped, e := a.restore(r.Context(), in)
	result := "ok"
	if e != nil {
		result = "failed"
	}
	if !a.finish(w, r, "config.import", "", "", result) {
		return
	}
	if e != nil {
		failCode(w, 500, "import_failed", "Import stopped before finishing; repeating it adds only what is missing")
		return
	}
	respond(w, 200, map[string]int{"added": added, "skipped": skipped})
}

func (a *API) restore(ctx context.Context, in exported) (added, skipped int, e error) {
	list, e := a.db.List(ctx)
	if e != nil {
		return
	}
	known := map[string]bool{}
	address := func(host string, port int, user string) string {
		raw, _ := json.Marshal([]any{host, port, user})
		return string(raw)
	}
	for _, s := range list {
		known[address(s.Host, s.Port, s.Username)] = true
	}
	for _, x := range in.Servers {
		v := model.Registration{Name: x.Name, Host: x.Host, Port: x.Port, Username: x.Username, Fingerprint: x.Fingerprint, PrivateKey: x.PrivateKey}
		if known[address(x.Host, x.Port, x.Username)] || validate(v) != nil {
			skipped++
			continue
		}
		s := model.Server{Name: x.Name, Host: x.Host, Port: x.Port, Username: x.Username, Fingerprint: x.Fingerprint, CreatedAt: time.Now().UTC()}
		if s.ID, e = security.RandomID(); e != nil {
			return
		}
		if s.EncryptedKey, e = a.vault.Seal(s.ID, []byte(x.PrivateKey)); e != nil {
			return
		}
		if e = a.db.Add(ctx, s); e != nil {
			return
		}
		added++
		for name, protected := range x.Protections {
			if e = a.db.SetProtection(ctx, s.ID, name, protected); e != nil {
				return
			}
		}
	}
	for _, url := range in.Checks {
		id, ie := security.RandomID()
		if ie != nil {
			return added, skipped, ie
		}
		if ce := a.db.AddCheck(ctx, model.WebCheck{ID: id, URL: url}); ce != nil && !errors.Is(ce, store.ErrLimit) {
			return added, skipped, ce
		}
	}
	return
}

// Backups returns the service that makes copies in dir, or a disabled one when
// dir is empty; the caller decides when it runs.
func (a *API) Backups(dir string) *backup.Service {
	a.backups.Dir = dir
	return a.backups
}
