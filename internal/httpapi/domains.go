package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Duw0ng/kumo-control/internal/dns"
	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/monitor"
	"github.com/Duw0ng/kumo-control/internal/remote"
	"github.com/Duw0ng/kumo-control/internal/security"
)

const dnsKey = "dns_accounts"

// dnsAccount is stored encrypted as a whole; the token never leaves again.
type dnsAccount struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Token string `json:"token,omitempty"`
}

var (
	dnsMu        sync.Mutex // the list is read, changed and written
	errNoAccount = errors.New("DNS account not found")
)

func (a *API) loadDNS(ctx context.Context) ([]dnsAccount, error) {
	list := []dnsAccount{}
	sealed, e := a.db.Setting(ctx, dnsKey)
	if e != nil || len(sealed) == 0 {
		return list, e
	}
	raw, e := a.vault.Open(dnsKey, sealed)
	if e != nil {
		return list, e
	}
	defer clear(raw)
	return list, json.Unmarshal(raw, &list)
}

func (a *API) saveDNS(ctx context.Context, list []dnsAccount) error {
	if len(list) == 0 {
		return a.db.SetSetting(ctx, dnsKey, nil)
	}
	raw, e := json.Marshal(list)
	if e != nil {
		return e
	}
	defer clear(raw)
	sealed, e := a.vault.Seal(dnsKey, raw)
	if e != nil {
		return e
	}
	return a.db.SetSetting(ctx, dnsKey, sealed)
}

func (a *API) cloudflare(token string) dns.Cloudflare {
	return dns.Cloudflare{Base: a.dnsBase, Token: token}
}

func dnsError(w http.ResponseWriter, e error) {
	switch {
	case errors.Is(e, errAudit):
		failCode(w, 503, "audit_unavailable", "Audit unavailable; operation blocked")
	case errors.Is(e, errNoAccount), errors.Is(e, dns.ErrMissing):
		failCode(w, 404, "dns_missing", "Not found at the DNS provider")
	case errors.Is(e, dns.ErrToken):
		failCode(w, 409, "dns_token", strings.TrimPrefix(e.Error(), dns.ErrToken.Error()+": "))
	case errors.Is(e, dns.ErrPermission):
		failCode(w, 409, "dns_permission", strings.TrimPrefix(e.Error(), dns.ErrPermission.Error()+": "))
	case errors.Is(e, dns.ErrRecord):
		failCode(w, 400, "dns_record", dns.ErrRecord.Error())
	case errors.Is(e, dns.ErrChanged):
		failCode(w, 409, "dns_changed", dns.ErrChanged.Error())
	case errors.Is(e, dns.ErrRejected):
		failCode(w, 422, "dns_rejected", strings.TrimPrefix(e.Error(), dns.ErrRejected.Error()+": "))
	case errors.Is(e, dns.ErrUnreachable):
		failCode(w, 502, "dns_unreachable", dns.ErrUnreachable.Error())
	default:
		failCode(w, 500, "internal_error", "Could not use the DNS account")
	}
}

func public(list []dnsAccount) []dnsAccount {
	out := []dnsAccount{}
	for _, x := range list {
		out = append(out, dnsAccount{ID: x.ID, Name: x.Name})
	}
	return out
}

func (a *API) dnsAccounts(w http.ResponseWriter, r *http.Request) {
	list, e := a.loadDNS(r.Context())
	if e != nil {
		dnsError(w, e)
		return
	}
	if !who(r.Context()).Admin {
		list = nil // domains belong to the administrators
	}
	respond(w, 200, public(list))
}

func (a *API) addDNSAccount(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Name     string `json:"name"`
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if !decode(w, r, &b) {
		return
	}
	b.Name = strings.TrimSpace(b.Name)
	token, problem := dns.CleanToken(b.Token)
	if b.Token = token; problem == "key" {
		failCode(w, 400, "dns_global_key", "That is the Global API Key, not an API token")
		return
	}
	if len(b.Name) > 80 || problem != "" {
		failCode(w, 400, "dns_token_format", "That does not look like an API token")
		return
	}
	if !a.auth.reauthenticate(w, r, b.Password) {
		return
	}
	zones, e := a.cloudflare(b.Token).Check(r.Context())
	if e != nil {
		dnsError(w, e)
		return
	}
	if len(zones) == 0 {
		failCode(w, 409, "dns_no_zones", "The token gives access to no domain")
		return
	}
	if b.Name == "" {
		b.Name = "Cloudflare · " + zones[0].Name
	}
	id, e := security.RandomID()
	if e != nil {
		failCode(w, 500, "internal_error", "Could not generate ID")
		return
	}
	account := dnsAccount{id, b.Name, b.Token}
	a.audited(w, r, "dns.connect", "", b.Name, func(ctx context.Context) error {
		dnsMu.Lock()
		defer dnsMu.Unlock()
		list, e := a.loadDNS(ctx)
		if e != nil {
			return e
		}
		return a.saveDNS(ctx, append(list, account))
	}, dnsAccount{ID: id, Name: b.Name})
}

func (a *API) removeDNSAccount(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("account")
	list, e := a.loadDNS(r.Context())
	i := slices.IndexFunc(list, func(x dnsAccount) bool { return x.ID == id })
	if e == nil && i < 0 {
		e = errNoAccount
	}
	if e != nil {
		dnsError(w, e)
		return
	}
	a.audited(w, r, "dns.disconnect", "", list[i].Name, func(ctx context.Context) error {
		dnsMu.Lock()
		defer dnsMu.Unlock()
		list, e := a.loadDNS(ctx)
		if e != nil {
			return e
		}
		return a.saveDNS(ctx, slices.DeleteFunc(list, func(x dnsAccount) bool { return x.ID == id }))
	}, map[string]bool{"removed": true})
}

// withDNS runs one call to the provider with a stored account.
func (a *API) withDNS(w http.ResponseWriter, r *http.Request, run func(dns.Cloudflare) (any, error)) {
	list, e := a.loadDNS(r.Context())
	i := slices.IndexFunc(list, func(x dnsAccount) bool { return x.ID == r.PathValue("account") })
	if e == nil && i < 0 {
		e = errNoAccount
	}
	var out any
	if e == nil {
		out, e = run(a.cloudflare(list[i].Token))
	}
	if e != nil {
		dnsError(w, e)
		return
	}
	respond(w, 200, out)
}

func (a *API) dnsZones(w http.ResponseWriter, r *http.Request) {
	a.withDNS(w, r, func(c dns.Cloudflare) (any, error) { return c.Zones(r.Context()) })
}
func (a *API) dnsRecords(w http.ResponseWriter, r *http.Request) {
	a.withDNS(w, r, func(c dns.Cloudflare) (any, error) { return c.Records(r.Context(), r.PathValue("zone")) })
}
func (a *API) dnsExport(w http.ResponseWriter, r *http.Request) {
	a.withDNS(w, r, func(c dns.Cloudflare) (any, error) {
		b, e := c.Export(r.Context(), r.PathValue("zone"))
		return map[string]string{"text": string(b)}, e
	})
}

// changeDNS creates, changes or deletes one record. What was there before is
// written to the audit log, so a mistake can be undone by hand.
func (a *API) changeDNS(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Record   dns.Record `json:"record"`
		Revision string     `json:"revision"`
		Confirm  bool       `json:"confirm"`
	}
	if !decode(w, r, &b) {
		return
	}
	if !b.Confirm {
		failCode(w, 400, "confirmation_required", "Explicit confirmation required")
		return
	}
	zone, id := r.PathValue("zone"), r.PathValue("record")
	action := map[string]string{"POST": "dns.create", "PUT": "dns.update", "DELETE": "dns.delete"}[r.Method]
	a.withDNS(w, r, func(c dns.Cloudflare) (any, error) {
		target := b.Record.Type + " " + b.Record.Name
		if len(target) > 300 {
			return nil, dns.ErrRecord
		}
		if a.audit(r.Context(), action, "", target, "requested") != nil {
			return nil, errAudit
		}
		var out dns.Record
		var e error
		switch r.Method {
		case "POST":
			out, e = c.Create(r.Context(), zone, b.Record)
		case "PUT":
			out, e = c.Update(r.Context(), zone, id, b.Revision, b.Record)
		default:
			out, e = c.Delete(r.Context(), zone, id, b.Revision)
		}
		result := "ok"
		if e != nil {
			result = "failed"
			if errors.Is(e, dns.ErrUnreachable) {
				result = "unknown"
			}
		} else {
			target = out.Type + " " + out.Name + " → " + out.Content
			if len(target) > 300 {
				target = strings.ToValidUTF8(target[:300], "") + "…"
			}
		}
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Second)
		a.audit(ctx, action, "", target, result)
		cancel()
		return out, e
	})
}

func (a *API) proxyFor(w http.ResponseWriter, r *http.Request) {
	a.withProjects(w, r, 25*time.Second, func(ctx context.Context, s model.Server, key []byte) (any, error) {
		return a.remote.Proxy(ctx, s, key)
	})
}

func (a *API) installProxy(w http.ResponseWriter, r *http.Request) {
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
	a.create(w, r, model.ProxyProject, 24*time.Second, remote.PackFiles(remote.ProxyFiles()))
}

func (a *API) publishSite(w http.ResponseWriter, r *http.Request) {
	var b struct {
		model.SiteRequest
		Confirm bool `json:"confirm"`
	}
	if !decode(w, r, &b) {
		return
	}
	a.site(w, r, b.Confirm, "site.publish", b.Host, func(ctx context.Context, s model.Server, key []byte) (any, error) {
		return a.remote.Publish(ctx, s, key, b.SiteRequest)
	})
}

func (a *API) unpublishSite(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Confirm bool `json:"confirm"`
	}
	if !decode(w, r, &b) {
		return
	}
	a.site(w, r, b.Confirm, "site.unpublish", r.PathValue("host"), func(ctx context.Context, s model.Server, key []byte) (any, error) {
		return map[string]bool{"removed": true}, a.remote.Unpublish(ctx, s, key, r.PathValue("host"))
	})
}

// joinProxy only writes a file; the project's plan decides what happens next.
func (a *API) joinProxy(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Container string `json:"container"`
		Confirm   bool   `json:"confirm"`
	}
	if !decode(w, r, &b) {
		return
	}
	if !b.Confirm || b.Container == "" || len(b.Container) > 200 {
		failCode(w, 400, "confirmation_required", "Explicit confirmation required")
		return
	}
	a.withProjects(w, r, 25*time.Second, func(ctx context.Context, s model.Server, key []byte) (any, error) {
		if !s.Control {
			return nil, errControl
		}
		if a.audit(ctx, "site.join", s.ID, b.Container, "requested") != nil {
			return nil, errAudit
		}
		project, e := a.remote.JoinProxy(ctx, s, key, b.Container)
		result := "ok"
		if e != nil {
			result = "failed"
		}
		done, stop := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Second)
		a.audit(done, "site.join", s.ID, b.Container, result)
		stop()
		return map[string]string{"project": project}, e
	})
}

// site changes the proxy. A certificate can take a minute, so the request has
// its own limit, and the work goes on if the browser leaves.
func (a *API) site(w http.ResponseWriter, r *http.Request, confirm bool, action, host string, run func(context.Context, model.Server, []byte) (any, error)) {
	if !confirm {
		failCode(w, 400, "confirmation_required", "Explicit confirmation required")
		return
	}
	if !remote.ValidSiteHost(host) {
		importError(w, remote.ErrSiteHost)
		return
	}
	http.NewResponseController(w).SetWriteDeadline(time.Now().Add(4 * time.Minute))
	r = r.WithContext(context.WithoutCancel(r.Context()))
	a.withProjects(w, r, 3*time.Minute, func(ctx context.Context, s model.Server, key []byte) (any, error) {
		if !s.Control {
			return nil, errControl
		}
		if a.audit(ctx, action, s.ID, host, "requested") != nil {
			return nil, errAudit
		}
		out, e := run(ctx, s, key)
		result := "ok"
		if e != nil {
			result = "failed"
			if errors.Is(e, remote.ErrInterrupted) || errors.Is(e, remote.ErrTimeout) {
				result = "unknown"
			}
		}
		done, stop := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Second)
		a.audit(done, action, s.ID, host, result)
		stop()
		return out, e
	})
}

var errControl = errors.New("control disabled")

// checkSite visits a name from here, through a public DNS server, the way any
// visitor would.
// outside tells whether an address is of the Internet.
func outside(ip netip.Addr) bool {
	ip = ip.Unmap()
	return ip.IsGlobalUnicast() && !ip.IsPrivate() && !netip.MustParsePrefix("100.64.0.0/10").Contains(ip)
}

func (a *API) checkSite(w http.ResponseWriter, r *http.Request) {
	if !who(r.Context()).Manages() { // it makes Kumo visit the address
		failCode(w, 403, "level_required", "Your account may not do this")
		return
	}
	host := strings.ToLower(r.URL.Query().Get("host"))
	if !remote.ValidSiteHost(host) {
		importError(w, remote.ErrSiteHost)
		return
	}
	out := model.SiteCheck{Addresses: []string{}}
	list, e := a.resolver.Addresses(r.Context(), host)
	if e != nil {
		failCode(w, 502, "dns_lookup", "No public DNS server answered")
		return
	}
	if out.Addresses = list; len(list) == 0 {
		out.Error = "dns"
		respond(w, 200, out)
		return
	}
	// The name may be of whoever asks: it must not be used to look around the
	// network where Kumo lives.
	if ip, e := netip.ParseAddr(list[0]); !who(r.Context()).Admin && (e != nil || !outside(ip)) {
		out.Error = "connection"
		respond(w, 200, out)
		return
	}
	visit := monitor.VisitAt(r.Context(), "https://"+host+"/", func(ctx context.Context, network, address string) (net.Conn, error) {
		_, port, e := net.SplitHostPort(address)
		if e != nil {
			return nil, e
		}
		return (&net.Dialer{Timeout: 8 * time.Second}).DialContext(ctx, network, net.JoinHostPort(list[0], port))
	}, a.siteTLS)
	out.OK, out.Status, out.Error, out.Expires = visit.OK, visit.Status, visit.Error, visit.CertExpires
	// A page that asks for a login still proves that everything is connected.
	if visit.Status > 0 && visit.Status < 500 {
		out.OK, out.Error = true, ""
	}
	respond(w, 200, out)
}

func (a *API) composeVersions(w http.ResponseWriter, r *http.Request) {
	a.withProjects(w, r, 20*time.Second, func(ctx context.Context, s model.Server, key []byte) (any, error) {
		return a.remote.ComposeVersions(ctx, s, key, r.PathValue("project"))
	})
}
func (a *API) composeVersion(w http.ResponseWriter, r *http.Request) {
	a.withProjects(w, r, 20*time.Second, func(ctx context.Context, s model.Server, key []byte) (any, error) {
		return a.remote.ComposeVersion(ctx, s, key, r.PathValue("project"), r.PathValue("version"))
	})
}
func (a *API) restoreVersion(w http.ResponseWriter, r *http.Request) {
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
	project, id := r.PathValue("project"), r.PathValue("version")
	if !remote.ValidVersion(id) || len(project) > 200 {
		importError(w, remote.ErrVersionMissing)
		return
	}
	a.withProjects(w, r, 20*time.Second, func(ctx context.Context, s model.Server, key []byte) (any, error) {
		if a.audit(ctx, "compose.restore", s.ID, project+" "+id, "requested") != nil {
			return nil, errAudit
		}
		e := a.remote.RestoreVersion(ctx, s, key, project, id)
		result := "ok"
		if e != nil {
			result = "failed"
		}
		done, stop := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Second)
		a.audit(done, "compose.restore", s.ID, project+" "+id, result)
		stop()
		return map[string]bool{"restored": e == nil}, e
	})
}

// siteRequest: publishing may wait for a certificate.
func siteRequest(r *http.Request) bool {
	return r.Method != "GET" && strings.HasPrefix(r.URL.Path, "/api/v1/servers/") && (strings.Contains(r.URL.Path, "/sites") || strings.HasSuffix(r.URL.Path, "/copy"))
}
