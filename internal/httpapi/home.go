package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Duw0ng/kumo-control/internal/backup"
	"github.com/Duw0ng/kumo-control/internal/dns"
	"github.com/Duw0ng/kumo-control/internal/jobs"
	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/monitor"
	"github.com/Duw0ng/kumo-control/internal/remote"
)

const homeKey = "home.server" // not exported: each Kumo has its own

// HomeConfig is what this Kumo needs to put itself in a server.
type HomeConfig struct {
	Bundle  string            // folder with kumo-linux-amd64 and kumo-linux-arm64
	Web     string            // the panel
	Secrets map[string]string // lines for the .env of a new one
	Data    interface {
		Export(context.Context, io.Writer) error
		Import(ctx context.Context, r io.Reader, replace bool) error
	}
}

type home struct {
	HomeConfig
	mu     sync.Mutex
	state  *model.Home
	moving bool // an installation or a return is in progress
	failed string

	tunnelMu sync.Mutex
	listener net.Listener
	tunnel   *remote.Tunnel
	trial    bool // a new version that nobody confirmed yet; see trial.go
}

var (
	errHomeBusy       = errors.New("something is still running; wait for it to end")
	errHomePort       = errors.New("the port of the tunnel is in use in this computer")
	errHomePermission = errors.New("Kumo needs container control and the terminal in its own server")
)

// UseHome loads what this Kumo knows about the one in a server. Without it the
// feature is off.
func (a *API) UseHome(ctx context.Context, c HomeConfig) error {
	a.home.HomeConfig = c
	a.backups.Export, a.backups.Asleep = c.Data.Export, a.asleep
	a.backups.Enter, a.backups.Leave = a.barrier.enter, a.barrier.leave
	raw, e := a.db.Setting(ctx, homeKey)
	if e != nil || len(raw) == 0 {
		return e
	}
	var s model.Home
	if e = json.Unmarshal(raw, &s); e != nil {
		return e
	}
	a.home.state = &s
	return nil
}

// asleep: the other Kumo watches, copies and updates; doing it twice would
// repeat every alert and every task.
func (a *API) asleep() bool {
	a.home.mu.Lock()
	defer a.home.mu.Unlock()
	return a.home.moving || a.home.trial || a.home.state != nil && a.home.state.Away
}

var errAsleep = errors.New("another Kumo does the work")

// awake also confirms that this controller owns the database.
func (a *API) awake(ctx context.Context) error {
	if a.asleep() {
		return errAsleep
	}
	return a.db.Ping(ctx)
}

type restingStore struct {
	monitor.Store
	awake func(context.Context) error
}

func (r restingStore) Ping(ctx context.Context) error { return r.awake(ctx) }

func (a *API) homeState() *model.Home {
	a.home.mu.Lock()
	defer a.home.mu.Unlock()
	if a.home.state == nil {
		return nil
	}
	s := *a.home.state
	return &s
}

// homeID is the server where a Kumo with these data lives, or empty.
func (a *API) homeID() string {
	if a.update.Server != "" {
		return a.update.Server
	}
	if now := a.homeState(); now != nil {
		return now.Server
	}
	return ""
}

// managersOf are the accounts that manage a server without being administrators.
func (a *API) managersOf(ctx context.Context, server string) ([]string, error) {
	list, e := a.db.Users(ctx)
	out := []string{}
	for _, u := range list {
		if !u.Admin && u.Level(server) == model.LevelManage {
			out = append(out, u.Name)
		}
	}
	return out, e
}

func (a *API) keepHome(ctx context.Context, s *model.Home) error {
	var raw []byte
	if s != nil {
		raw, _ = json.Marshal(s)
	}
	if e := a.db.SetSetting(ctx, homeKey, raw); e != nil {
		return e
	}
	a.home.mu.Lock()
	a.home.state = s
	a.home.mu.Unlock()
	return nil
}

// startMoving stops the work of this Kumo and makes sure that none is left.
func (a *API) startMoving(ctx context.Context, job string) error {
	a.home.mu.Lock()
	if a.home.moving {
		a.home.mu.Unlock()
		return errHomeBusy
	}
	if a.home.trial {
		a.home.mu.Unlock()
		return errMaintenance
	}
	a.home.moving = true
	a.home.mu.Unlock()
	if a.backups.Busy() || !a.barrier.close(ctx, 10*time.Second) { // busy: no need to wait
		a.home.mu.Lock()
		a.home.moving = false
		a.home.mu.Unlock()
		return errHomeBusy
	}
	list, e := a.db.ListJobs(ctx)
	for _, j := range list {
		if j.Active() && j.ID != job {
			e = errHomeBusy
		}
	}
	if a.backups.Busy() {
		e = errHomeBusy
	}
	if e != nil {
		a.stopMoving()
	}
	return e
}
func (a *API) stopMoving() {
	a.home.mu.Lock()
	a.home.moving = false
	a.home.mu.Unlock()
	a.barrier.open()
}

func (a *API) homeFiles(s model.Server) func(string) (model.HomeFiles, error) {
	return func(arch string) (model.HomeFiles, error) {
		f := model.HomeFiles{Binary: filepath.Join(a.home.Bundle, "kumo-linux-"+arch), Web: a.home.Web, Settings: a.home.Secrets, Aliases: []string{s.Host}}
		_, e := os.Stat(f.Binary)
		return f, e
	}
}

func (a *API) homeAvailable() bool {
	if a.home.Bundle == "" {
		return false
	}
	_, e := os.Stat(a.home.Bundle)
	return e == nil
}

func copyTime(dir, kind string) *time.Time {
	files := backup.SelfCopies(dir, kind)
	if len(files) == 0 {
		return nil
	}
	i, e := os.Stat(files[0])
	if e != nil {
		return nil
	}
	t := i.ModTime().UTC()
	return &t
}

func (a *API) homeStatus(w http.ResponseWriter, r *http.Request) {
	s := a.homeState()
	out := map[string]any{"available": a.homeAvailable(), "version": model.Version, "home": s, "copy": copyTime(a.backups.Dir, backup.SelfOwn), "homeCopy": copyTime(a.backups.Dir, backup.SelfHome)}
	if s != nil {
		out["address"] = remote.HomeAddress(*s)
	}
	a.home.mu.Lock()
	out["moving"], out["copyError"] = a.home.moving, a.home.failed
	a.home.mu.Unlock()
	respond(w, 200, out)
}

func homeError(w http.ResponseWriter, e error) {
	switch {
	case errors.Is(e, errHomeBusy):
		failCode(w, 409, "home_busy", errHomeBusy.Error())
	case errors.Is(e, errHomePort):
		failCode(w, 409, "home_port", errHomePort.Error())
	case errors.Is(e, backup.ErrDisabled), errors.Is(e, backup.ErrVerify), errors.Is(e, backup.ErrDisk), errors.Is(e, backup.ErrSpace):
		failCode(w, 409, backup.Code(e), e.Error())
	default:
		importError(w, e)
	}
}

// withoutFactor names the administrators who only have a password.
func (a *API) withoutFactor(ctx context.Context) ([]string, error) {
	list, e := a.db.Users(ctx)
	out := []string{}
	for _, u := range list {
		if u.Admin && !u.Disabled && !u.TOTP {
			out = append(out, u.Name)
		}
	}
	return out, e
}

// replaces: this Kumo was in use since the one of that server stopped, so its
// data goes there instead of what it had.
func (a *API) replaces(server string) bool {
	now := a.homeState()
	return now != nil && !now.Away && now.Server == server
}

func (a *API) homePlan(w http.ResponseWriter, r *http.Request) {
	a.withProjects(w, r, 24*time.Second, func(ctx context.Context, s model.Server, key []byte) (any, error) {
		p, e := a.remote.PlanHome(ctx, s, key)
		if e != nil {
			return nil, e
		}
		if now := a.homeState(); now != nil && now.Server == s.ID && p.Installed != nil && now.Version != p.Installed.Version {
			now.Version = p.Installed.Version // it updated itself
			a.keepHome(ctx, now)
		}
		names, e := a.withoutFactor(ctx)
		if e != nil {
			return nil, e
		}
		missing := strings.Join(names, ", ")
		if p.Installed != nil && !a.replaces(s.ID) {
			missing = p.Factor
		}
		if missing != "" {
			p.Notes = append(p.Notes, model.MoveNote{Code: "factor", Detail: missing})
		}
		if names, e = a.managersOf(ctx, s.ID); e != nil {
			return nil, e
		} else if len(names) > 0 {
			p.Notes = append(p.Notes, model.MoveNote{Code: "managers", Detail: strings.Join(names, ", ")})
		}
		list, e := a.db.List(ctx)
		if e != nil {
			return nil, e
		}
		for _, x := range list { // what only this network reaches
			ip, e := netip.ParseAddr(x.Host)
			if e == nil && x.Host != s.Host && (ip.IsPrivate() || ip.IsLoopback()) || x.Host == "localhost" {
				p.Notes = append(p.Notes, model.MoveNote{Code: "near", Detail: x.Name})
			}
		}
		if d, e := a.backups.Destination(ctx); e == nil && (d == nil || d.Kind == backup.DestinationFolder) {
			p.Notes = append(p.Notes, model.MoveNote{Code: "copies"})
		}
		return p, nil
	})
}

// installHome sends the whole Kumo, with its keys, to a server. That is why it
// asks for the password again.
func (a *API) installHome(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Mode     string `json:"mode"`
		Host     string `json:"host"`
		Password string `json:"password"`
		Confirm  bool   `json:"confirm"`
	}
	if !decode(w, r, &b) {
		return
	}
	b.Host = strings.ToLower(strings.TrimSpace(b.Host))
	if !b.Confirm || b.Mode != model.HomePrivate && b.Mode != model.HomeDomain {
		failCode(w, 400, "confirmation_required", "Explicit confirmation required")
		return
	}
	if b.Mode == model.HomePrivate {
		b.Host = ""
	} else if !remote.ValidSiteHost(b.Host) {
		importError(w, remote.ErrSiteHost)
		return
	}
	s, ok := a.get(w, r)
	if !ok {
		return
	}
	if !s.Terminal || !s.Control {
		failCode(w, 403, "home_permission", "The server needs container control and the terminal")
		return
	}
	if !a.homeAvailable() {
		failCode(w, 409, "home_unavailable", "This Kumo was not delivered with the files for a server")
		return
	}
	if now := a.homeState(); now != nil && now.Server != s.ID && now.Away {
		failCode(w, 409, "home_elsewhere", "Kumo already lives in another server")
		return
	}
	if !a.auth.reauthenticate(w, r, b.Password) {
		return
	}
	if now := a.homeState(); b.Mode == model.HomeDomain && (now == nil || !now.Away) {
		if names, e := a.withoutFactor(r.Context()); e != nil || len(names) > 0 {
			failCode(w, 409, "home_factor", remote.ErrHomeFactor.Error())
			return
		}
	}
	want := model.Home{Server: s.ID, Name: s.Name, Mode: b.Mode, Host: b.Host, Version: model.Version}
	a.projectJob(w, r, model.Job{ServerID: s.ID, Project: model.HomeProject, Action: model.JobHome}, func(run jobs.Runner, j model.Job, out outputWriter) {
		run.RunHome(j, func(ctx context.Context, s model.Server, key []byte) (string, error) {
			return a.putHome(ctx, j.ID, s, key, want, out)
		})
	})
}

func (a *API) putHome(ctx context.Context, job string, s model.Server, key []byte, want model.Home, out io.Writer) (string, error) {
	if e := a.startMoving(ctx, job); errors.Is(e, errHomeBusy) {
		return "home_busy", errHomeBusy
	} else if e != nil {
		return "", e
	}
	defer a.stopMoving()
	a.closeTunnel()
	send := func(w io.Writer) error {
		return backup.SealSelf(a.vault, w, func(w io.Writer) error { return a.home.Data.Export(ctx, w) })
	}
	// The data goes the first time, and also when this one was in use since.
	again := a.replaces(s.ID)
	files := a.homeFiles(s)
	done, started, e := a.remote.InstallHome(ctx, s, key, want, again, func(arch string) (model.HomeFiles, error) {
		// Asked once the server was accepted, and long before the proxy asks for
		// a certificate: if the name did not exist by then, it would wait.
		if want.Mode == model.HomeDomain {
			a.pointHome(ctx, s, want.Host, out)
		}
		return files(arch)
	}, send, out)
	if !started {
		return "", e
	}
	done.Away = true
	if ke := a.keepHome(ctx, &done); ke != nil {
		return "", ke
	}
	if e != nil {
		return "home_site", e
	}
	return "home_done", nil
}

// pointHome creates the DNS record when there is an account with that domain
// and no record yet. Anything else is left to the administrator.
func (a *API) pointHome(ctx context.Context, s model.Server, host string, out io.Writer) {
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	if list, e := a.resolver.Addresses(ctx, host); e == nil && len(list) > 0 {
		fmt.Fprintf(out, "  %s → %s\n", host, strings.Join(list, ", "))
		return
	}
	ip, e := netip.ParseAddr(s.Host)
	accounts, e2 := a.loadDNS(ctx)
	if e != nil || e2 != nil {
		fmt.Fprintf(out, "⚠ DNS: %s → ?\n", host)
		return
	}
	for _, account := range accounts {
		api := a.cloudflare(account.Token)
		zones, e := api.Zones(ctx)
		if e != nil {
			continue
		}
		best := dns.Zone{}
		for _, z := range zones {
			if (host == z.Name || strings.HasSuffix(host, "."+z.Name)) && len(z.Name) > len(best.Name) {
				best = z
			}
		}
		if best.ID == "" {
			continue
		}
		records, e := api.Records(ctx, best.ID)
		if e != nil {
			continue
		}
		for _, x := range records {
			if x.Name == host {
				fmt.Fprintf(out, "⚠ DNS: %s → %s\n", host, x.Content)
				return
			}
		}
		kind := "A"
		if ip.Is6() {
			kind = "AAAA"
		}
		if a.audit(ctx, "dns.create", s.ID, host, "requested") != nil {
			return
		}
		_, e = api.Create(ctx, best.ID, dns.Record{Type: kind, Name: host, Content: ip.String(), TTL: 1, Comment: "Kumo"})
		result := "ok"
		if e != nil {
			result = "failed"
		}
		a.audit(ctx, "dns.create", s.ID, host, result)
		if e == nil {
			fmt.Fprintf(out, "  DNS: %s → %s\n", host, ip)
			return
		}
	}
	fmt.Fprintf(out, "⚠ DNS: %s → %s\n", host, ip)
}

// returnHome makes this Kumo work again, with what the other one learned.
func (a *API) returnHome(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Password string `json:"password"`
		Confirm  bool   `json:"confirm"`
		Without  bool   `json:"without"` // the server is lost: go on with what there is here
	}
	if !decode(w, r, &b) {
		return
	}
	if !b.Confirm {
		failCode(w, 400, "confirmation_required", "Explicit confirmation required")
		return
	}
	state := a.homeState()
	if state == nil || !state.Away {
		failCode(w, 409, "home_gone", remote.ErrHomeGone.Error())
		return
	}
	if !a.auth.reauthenticate(w, r, b.Password) {
		return
	}
	http.NewResponseController(w).SetWriteDeadline(time.Now().Add(20 * time.Minute))
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 19*time.Minute)
	defer cancel()
	if e := a.startMoving(ctx, ""); e != nil {
		homeError(w, e)
		return
	}
	defer a.stopMoving()
	if !a.begin(w, r, "home.return", state.Server, "") {
		return
	}
	e := a.bringHome(ctx, *state, b.Without)
	result := "ok"
	if e != nil {
		result = "failed"
	}
	a.audit(ctx, "home.return", state.Server, "", result)
	if e != nil {
		homeError(w, e)
		return
	}
	a.closeTunnel()
	respond(w, 200, map[string]bool{"returned": true})
}

func (a *API) bringHome(ctx context.Context, state model.Home, without bool) (e error) {
	back := func() error {
		state.Away = false
		return a.keepHome(ctx, &state)
	}
	s, key, e := a.homeServer(ctx, state)
	if without {
		if e == nil { // two at the same time would repeat everything
			short, cancel := context.WithTimeout(ctx, 30*time.Second)
			if e := a.remote.SwitchHome(short, s, key, false); e != nil {
				log.Print("the Kumo of the server could not be stopped")
			}
			cancel()
			clear(key)
		}
		return back()
	}
	if e != nil {
		return e
	}
	defer clear(key)
	if e = a.remote.SwitchHome(ctx, s, key, false); e != nil {
		return e
	}
	defer func() {
		if e != nil {
			a.remote.SwitchHome(context.WithoutCancel(ctx), s, key, true)
		}
	}()
	// Without changes here: what was stopped cannot change either.
	name, e := a.fetchHome(ctx, s, key)
	if e != nil {
		return e
	}
	file, e := os.Open(name)
	if e != nil {
		return e
	}
	defer file.Close()
	plain, e := backup.OpenSelf(a.vault, file)
	if e != nil {
		return e
	}
	here, e := a.backups.Local(ctx)
	if e != nil {
		return e
	}
	if e = a.home.Data.Import(ctx, plain, true); e != nil {
		log.Print("the data of the server was not accepted: ", e)
		return remote.ErrHomeData
	}
	return errors.Join(a.backups.Adopt(ctx, here), back())
}

func (a *API) homeServer(ctx context.Context, state model.Home) (model.Server, []byte, error) {
	s, e := a.db.Get(ctx, state.Server)
	if e != nil {
		return s, nil, remote.ErrHomeGone
	}
	key, e := a.vault.Open(s.ID, s.EncryptedKey)
	return s, key, e
}

func (a *API) fetchHome(ctx context.Context, s model.Server, key []byte) (string, error) {
	return a.backups.KeepSelf(backup.SelfHome, time.Now(), func(w io.Writer) error { return a.remote.CopyHome(ctx, s, key, w) })
}

// WatchHome keeps, in the computer that rests, a daily copy of the Kumo of the
// server: if that server is lost, everything is still here.
func (a *API) WatchHome(ctx context.Context) {
	wait := time.NewTimer(20 * time.Second)
	defer wait.Stop()
	defer a.closeTunnel()
	for {
		select {
		case <-ctx.Done():
			return
		case <-wait.C:
		}
		wait.Reset(a.homeTurn(ctx))
	}
}

func (a *API) homeTurn(ctx context.Context) time.Duration {
	state := a.homeState()
	a.home.mu.Lock()
	moving := a.home.moving
	a.home.mu.Unlock()
	if state == nil || !state.Away || moving || a.onTrial() {
		return time.Minute
	}
	if last := copyTime(a.backups.Dir, backup.SelfHome); last != nil && time.Since(*last) < 24*time.Hour {
		return 10 * time.Minute
	}
	work, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	s, key, e := a.homeServer(work, *state)
	if e == nil {
		_, e = a.fetchHome(work, s, key)
		clear(key)
	}
	if ctx.Err() != nil {
		return time.Hour
	}
	a.home.mu.Lock()
	a.home.failed = ""
	if e != nil {
		a.home.failed = backup.Code(e)
	}
	a.home.mu.Unlock()
	a.backups.TrimHome(ctx)
	return 10 * time.Minute
}

// openHome gives the address of the Kumo of the server, opening the way to it
// when it has none of its own.
func (a *API) openHome(w http.ResponseWriter, r *http.Request) {
	state := a.homeState()
	if state == nil {
		failCode(w, 404, "home_gone", remote.ErrHomeGone.Error())
		return
	}
	if state.Mode == model.HomePrivate {
		if e := a.openTunnel(r.Context(), *state); e != nil {
			homeError(w, e)
			return
		}
	}
	respond(w, 200, map[string]string{"address": remote.HomeAddress(*state)})
}

func (a *API) homeWay(ctx context.Context, state model.Home, renew bool) (*remote.Tunnel, error) {
	a.home.tunnelMu.Lock()
	defer a.home.tunnelMu.Unlock()
	if a.home.tunnel != nil {
		if !renew {
			return a.home.tunnel, nil
		}
		a.home.tunnel.Close()
		a.home.tunnel = nil
	}
	s, key, e := a.homeServer(ctx, state)
	if e != nil {
		return nil, e
	}
	defer clear(key)
	t, e := a.remote.OpenTunnel(ctx, s, key, state.Port)
	if e == nil {
		a.home.tunnel = t
	}
	return t, e
}

func (a *API) openTunnel(ctx context.Context, state model.Home) error {
	t, e := a.homeWay(ctx, state, false)
	if e != nil {
		return e
	}
	c, e := t.Dial()
	if e != nil { // it was from before a cut, or nobody listens there
		if t, e = a.homeWay(ctx, state, true); e != nil {
			return e
		}
		if c, e = t.Dial(); e != nil {
			return remote.ErrHomeStart
		}
	}
	c.Close()
	a.home.tunnelMu.Lock()
	defer a.home.tunnelMu.Unlock()
	if a.home.listener != nil {
		return nil
	}
	l, e := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(remote.HomeTunnelPort)))
	if e != nil {
		return errHomePort
	}
	a.home.listener = l
	go a.serveTunnel(l, state)
	return nil
}

func (a *API) serveTunnel(l net.Listener, state model.Home) {
	places := make(chan struct{}, 64)
	for {
		c, e := l.Accept()
		if e != nil {
			return
		}
		select {
		case places <- struct{}{}:
		default:
			c.Close()
			continue
		}
		go func() {
			defer func() { c.Close(); <-places }()
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			t, e := a.homeWay(ctx, state, false)
			var far net.Conn
			if e == nil {
				far, e = t.Dial()
			}
			if e != nil {
				if t, e = a.homeWay(ctx, state, true); e != nil {
					return
				}
				if far, e = t.Dial(); e != nil {
					return
				}
			}
			defer far.Close()
			ended := make(chan struct{}, 2)
			go func() { io.Copy(far, c); ended <- struct{}{} }()
			go func() { io.Copy(c, far); ended <- struct{}{} }()
			<-ended
		}()
	}
}

func (a *API) closeTunnel() {
	a.home.tunnelMu.Lock()
	defer a.home.tunnelMu.Unlock()
	if a.home.listener != nil {
		a.home.listener.Close()
		a.home.listener = nil
	}
	if a.home.tunnel != nil {
		a.home.tunnel.Close()
		a.home.tunnel = nil
	}
}
