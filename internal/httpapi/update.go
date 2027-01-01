package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/Duw0ng/kumo-control/internal/backup"
	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/remote"
	"github.com/Duw0ng/kumo-control/internal/update"
)

// Names of the files of a version.
const (
	panelFile    = "kumo-web.tar.gz"
	launcherFile = "iniciar.mjs"
	// NextVersion tells the launcher which version to start.
	NextVersion = "version-nueva.txt"

	updateKey  = "home.update" // not exported, like the rest of home.*
	pendingKey = "home.pending"
)

// UpdateConfig says how this Kumo replaces itself. With neither Desktop nor
// Server it only tells that there is a new version.
type UpdateConfig struct {
	Source  update.Source
	Desktop string // folder of the launcher, which starts the new version
	Server  string // ID of the server where this Kumo lives
	Work    string // for what is downloaded
	Restart func() // ends this process so that the launcher goes on
}

// updateChoice has no automatic mode on purpose: until a stolen key can be
// revoked from afar, somebody has to press the button.
type updateChoice struct {
	Mode string `json:"mode"` // off, notify
}

type updateResult struct {
	From string    `json:"from"`
	To   string    `json:"to"`
	OK   bool      `json:"ok"`
	Code string    `json:"code,omitempty"`
	At   time.Time `json:"at"`
}

type updater struct {
	UpdateConfig
	mu      sync.Mutex
	choice  updateChoice
	last    *updateResult
	found   *update.Release
	checked *time.Time
	failed  string
	phase   string // download, install; empty: nothing in progress
	done    int64
	total   int64
}

type storedUpdate struct {
	updateChoice
	Last *updateResult `json:"last"`
}

// UseUpdates learns how the last update ended: whoever started it is not here
// any more.
func (a *API) UseUpdates(ctx context.Context, c UpdateConfig) error {
	u := &a.update
	u.UpdateConfig, u.choice = c, updateChoice{Mode: "notify"}
	raw, e := a.db.Setting(ctx, updateKey)
	if e != nil {
		return e
	}
	if len(raw) > 0 {
		var s storedUpdate
		if json.Unmarshal(raw, &s) == nil {
			if u.last = s.Last; s.Mode == "off" {
				u.choice.Mode = "off"
			}
		}
	}
	if c.Work != "" {
		os.RemoveAll(c.Work) // of an update that was cut
	}
	trying, e := a.tried(ctx)
	if e != nil {
		log.Print("it is not known whether this version was confirmed: ", e)
		trying = true
	}
	if trying {
		a.home.mu.Lock()
		a.home.trial = true
		a.home.mu.Unlock()
		a.barrier.close(ctx, 0) // nothing could enter yet
		return nil
	}
	return a.settleUpdate(ctx)
}

// settleUpdate writes down how the last update ended.
func (a *API) settleUpdate(ctx context.Context) error {
	u := &a.update
	raw, e := a.db.Setting(ctx, pendingKey)
	if e != nil || len(raw) == 0 {
		return e
	}
	var p updateResult
	if json.Unmarshal(raw, &p) == nil {
		p.OK, p.At = model.Version == p.To, time.Now().UTC()
		result := "ok"
		if !p.OK {
			p.Code, result = "update_undone", "failed"
		}
		u.mu.Lock()
		u.last = &p
		u.mu.Unlock()
		if e = a.db.Audit(ctx, model.Audit{Actor: "system", Action: "kumo.update", Target: p.From + " → " + p.To, Result: result}); e != nil {
			log.Print("the end of the update is not in the audit: ", e)
		}
	}
	return errors.Join(a.saveUpdate(ctx), a.db.SetSetting(ctx, pendingKey, nil))
}

func (a *API) saveUpdate(ctx context.Context) error {
	a.update.mu.Lock()
	raw, _ := json.Marshal(storedUpdate{a.update.choice, a.update.last})
	a.update.mu.Unlock()
	return a.db.SetSetting(ctx, updateKey, raw)
}

func (u *updater) method() string {
	switch {
	case u.Desktop != "":
		return "desktop"
	case u.Server != "":
		return "server"
	}
	return "manual"
}

// needed are the files of a version that this Kumo would use.
func (u *updater) needed() []string {
	linux := "kumo-linux-" + runtime.GOARCH
	if u.method() == "server" {
		return []string{linux, panelFile}
	}
	own := linux
	if runtime.GOOS == "windows" {
		own = "kumo-windows-amd64.exe"
	}
	out := []string{own, panelFile, launcherFile}
	for _, x := range []string{"kumo-linux-amd64", "kumo-linux-arm64"} { // for the servers
		if x != own {
			out = append(out, x)
		}
	}
	return out
}

func (a *API) updateStatus(w http.ResponseWriter, _ *http.Request) { respond(w, 200, a.updateState()) }

func (a *API) updateState() map[string]any {
	u := &a.update
	u.mu.Lock()
	defer u.mu.Unlock()
	out := map[string]any{"version": model.Version, "method": u.method(), "signed": u.Source.Key != nil, "repository": u.Source.Repo, "mode": u.choice.Mode,
		"checkedAt": u.checked, "error": u.failed, "phase": u.phase, "done": u.done, "total": u.total, "last": u.last, "available": nil, "trial": a.onTrial()}
	if r := u.found; r != nil {
		size := int64(0)
		for _, n := range u.needed() {
			for _, f := range r.Files {
				if f.Name == n {
					size += f.Size
				}
			}
		}
		out["available"] = map[string]any{"version": r.Version, "at": r.At, "notes": r.Notes, "page": safePage(r.Page), "size": size, "fingerprint": r.Sum}
	}
	return out
}

// safePage: the address comes from outside the signature, and somebody clicks it.
func safePage(text string) string {
	if u, e := url.Parse(text); e == nil && u.Scheme == "https" && u.Host == "github.com" {
		return text
	}
	return ""
}

func (a *API) lookForUpdate(ctx context.Context) error {
	r, e := a.update.Source.Latest(ctx, model.Version)
	now := time.Now().UTC()
	u := &a.update
	u.mu.Lock()
	defer u.mu.Unlock()
	u.checked, u.failed = &now, ""
	if e != nil {
		// What was seen before may have been taken back since.
		u.failed, u.found = update.Code(e), nil
		return e
	}
	u.found = r
	return nil
}

func updateError(w http.ResponseWriter, e error) {
	if errors.Is(e, errHomeBusy) {
		homeError(w, e)
		return
	}
	failCode(w, 409, updateCode(e), e.Error())
}

func updateCode(e error) string {
	if code := update.Code(e); code != "update_failed" {
		return code
	}
	if errors.Is(e, errHomeBusy) {
		return "home_busy"
	}
	if errors.Is(e, errHomePermission) {
		return "home_permission"
	}
	return backup.Code(e)
}

func (a *API) checkUpdate(w http.ResponseWriter, r *http.Request) {
	if e := a.lookForUpdate(r.Context()); e != nil {
		updateError(w, e)
		return
	}
	respond(w, 200, a.updateState())
}

func (a *API) chooseUpdate(w http.ResponseWriter, r *http.Request) {
	var b updateChoice
	if !decode(w, r, &b) {
		return
	}
	if b.Mode != "off" && b.Mode != "notify" {
		failCode(w, 400, "invalid_request", "Invalid choice")
		return
	}
	if !a.begin(w, r, "kumo.update_mode", "", b.Mode) {
		return
	}
	a.update.mu.Lock()
	a.update.choice = b
	a.update.mu.Unlock()
	if a.saveUpdate(r.Context()) != nil {
		failCode(w, 500, "internal_error", "Could not store the choice")
		return
	}
	respond(w, 200, a.updateState())
}

func (a *API) applyUpdate(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Version     string `json:"version"`
		Fingerprint string `json:"fingerprint"` // of what was shown
		Confirm     bool   `json:"confirm"`
	}
	if !decode(w, r, &b) {
		return
	}
	if !b.Confirm || !update.ValidVersion(b.Version) {
		failCode(w, 400, "confirmation_required", "Explicit confirmation required")
		return
	}
	// Again now: it must still be published, and be the same one.
	if e := a.lookForUpdate(r.Context()); e != nil {
		updateError(w, e)
		return
	}
	a.update.mu.Lock()
	found := a.update.found
	a.update.mu.Unlock()
	if found == nil || found.Version != b.Version || found.Sum != b.Fingerprint {
		updateError(w, update.ErrGone)
		return
	}
	if e := a.startUpdate(r.Context(), actor(r.Context()), *found); e != nil {
		updateError(w, e)
		return
	}
	respond(w, 202, a.updateState())
}

// startUpdate checks that it can be done now and does it apart.
func (a *API) startUpdate(ctx context.Context, by string, r update.Release) error {
	u := &a.update
	if u.method() == "manual" || !r.Has(u.needed()...) {
		return update.ErrMissing
	}
	if e := a.startMoving(ctx, ""); e != nil {
		return e
	}
	if e := a.db.Audit(ctx, model.Audit{Actor: by, Action: "kumo.update", Target: model.Version + " → " + r.Version, Result: "requested"}); e != nil {
		a.stopMoving()
		return e
	}
	u.mu.Lock()
	u.phase, u.done, u.total = "download", 0, 0
	for _, n := range u.needed() {
		for _, f := range r.Files {
			if f.Name == n {
				u.total += f.Size
			}
		}
	}
	u.mu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Hour)
		defer cancel()
		e := a.runUpdate(ctx, r)
		if e == nil && u.method() == "desktop" {
			return // the launcher goes on; this process is about to end
		}
		if e == nil {
			// The script stops this one long before it ends. If it is still here,
			// something is not as it should, and Kumo cannot stay closed for ever.
			time.Sleep(time.Minute)
			e = remote.ErrHomeStart
		}
		log.Print("Kumo was not updated: ", e)
		now := updateResult{From: model.Version, To: r.Version, Code: updateCode(e), At: time.Now().UTC()}
		u.mu.Lock()
		u.phase, u.last = "", &now
		u.mu.Unlock()
		done, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		a.saveUpdate(done)
		a.db.SetSetting(done, pendingKey, nil)
		a.db.Audit(done, model.Audit{Actor: by, Action: "kumo.update", Target: now.From + " → " + now.To, Result: "failed"})
		os.RemoveAll(u.Work)
		a.stopMoving()
	}()
	return nil
}

func (a *API) runUpdate(ctx context.Context, r update.Release) error {
	u := &a.update
	if os.RemoveAll(u.Work) != nil || os.MkdirAll(u.Work, 0o700) != nil {
		return update.ErrDisk
	}
	before := int64(0)
	for _, n := range u.needed() {
		to := filepath.Join(u.Work, n)
		if e := u.Source.Download(ctx, r, n, to, 0o755, func(now int64) {
			u.mu.Lock()
			u.done = before + now
			u.mu.Unlock()
		}); e != nil {
			return e
		}
		u.mu.Lock()
		before = u.done
		u.mu.Unlock()
	}
	panel := filepath.Join(u.Work, "web")
	if e := update.Unpack(filepath.Join(u.Work, panelFile), panel); e != nil {
		return e
	}
	u.mu.Lock()
	u.phase = "install"
	u.mu.Unlock()
	// The download may have lasted long: it must still be published, be the same
	// one, and the files still be the signed ones.
	if e := u.Source.Still(ctx, r); e != nil {
		return e
	}
	for _, n := range u.needed() {
		if e := r.Check(n, filepath.Join(u.Work, n)); e != nil {
			return e
		}
	}
	raw, _ := json.Marshal(updateResult{From: model.Version, To: r.Version})
	if e := a.db.SetSetting(ctx, pendingKey, raw); e != nil {
		return e
	}
	if u.method() == "desktop" {
		return a.updateDesktop(r.Version, panel)
	}
	return a.updateServer(ctx, r.Version, panel)
}

// updateDesktop leaves the files next to the present ones, under names of their
// own, and lets the launcher try them.
func (a *API) updateDesktop(version, panel string) error {
	u := &a.update
	own, ext := u.needed()[0], ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}
	bundle := filepath.Join(u.Desktop, "servidor-"+version)
	if os.RemoveAll(bundle) != nil || os.MkdirAll(bundle, 0o755) != nil || os.RemoveAll(filepath.Join(u.Desktop, "web-"+version)) != nil {
		return update.ErrDisk
	}
	if own == "kumo-linux-"+runtime.GOARCH { // it is for the servers too
		if os.Link(filepath.Join(u.Work, own), filepath.Join(bundle, own)) != nil {
			return update.ErrDisk
		}
	}
	moves := map[string]string{
		filepath.Join(u.Work, own):          filepath.Join(u.Desktop, "kumo-"+version+ext),
		panel:                               filepath.Join(u.Desktop, "web-"+version),
		filepath.Join(u.Work, launcherFile): filepath.Join(u.Desktop, "iniciar-"+version+".mjs"),
	}
	for _, n := range u.needed()[3:] {
		moves[filepath.Join(u.Work, n)] = filepath.Join(bundle, n)
	}
	for from, to := range moves {
		if os.Rename(from, to) != nil {
			return update.ErrDisk
		}
	}
	if os.WriteFile(filepath.Join(u.Desktop, NextVersion), []byte(version+"\n"), 0o600) != nil {
		return update.ErrDisk
	}
	os.RemoveAll(u.Work)
	u.Restart()
	return nil
}

// updateServer does what the Kumo of a computer would do, from inside: it
// enters its own server, and the script there goes on when this one is stopped.
func (a *API) updateServer(ctx context.Context, version, panel string) error {
	u := &a.update
	s, e := a.db.Get(ctx, u.Server)
	if e != nil {
		return remote.ErrHomeGone
	}
	if !s.Control || !s.Terminal {
		return errHomePermission
	}
	key, e := a.vault.Open(s.ID, s.EncryptedKey)
	if e != nil {
		return e
	}
	defer clear(key)
	plan, e := a.remote.PlanHome(ctx, s, key)
	if e != nil {
		return e
	}
	if plan.Installed == nil || plan.Installed.Version != model.Version {
		return remote.ErrHomeGone
	}
	want := *plan.Installed
	want.Version = version
	files := func(arch string) (model.HomeFiles, error) {
		if arch != runtime.GOARCH {
			return model.HomeFiles{}, update.ErrMissing
		}
		return model.HomeFiles{Binary: filepath.Join(u.Work, "kumo-linux-"+arch), Web: panel, Aliases: []string{s.Host}}, nil
	}
	_, started, e := a.remote.InstallHome(ctx, s, key, want, false, files, nil, io.Discard)
	if e == nil && !started {
		e = remote.ErrHomeStart
	}
	return e
}

// WatchUpdates looks for versions by itself, unless it was turned off.
func (a *API) WatchUpdates(ctx context.Context) {
	u := &a.update
	tick := time.NewTimer(time.Minute)
	defer tick.Stop()
	next := time.Time{}
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		tick.Reset(5 * time.Minute)
		u.mu.Lock()
		choice, busy := u.choice, u.phase != ""
		u.mu.Unlock()
		now := time.Now()
		if choice.Mode == "off" || busy || a.onTrial() || u.Source.Key == nil {
			continue
		}
		if now.After(next) {
			next = now.Add(6 * time.Hour)
			if e := a.lookForUpdate(ctx); errors.Is(e, update.ErrSignature) {
				log.Print("a version with a wrong signature was ignored")
			} else if e != nil {
				next = now.Add(time.Hour)
			}
		}
	}
}
