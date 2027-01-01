package remote

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Duw0ng/kumo-control/internal/model"
)

const maxProxyConfig = 64 << 10

var (
	ErrSiteHost      = errors.New("invalid domain name")
	ErrSiteTaken     = errors.New("that name is already configured in the proxy")
	ErrSiteMissing   = errors.New("that site was not published by Kumo")
	ErrSiteTarget    = errors.New("the container is not running or has no such port")
	ErrSiteRedirect  = errors.New("the other name is not a page published here")
	ErrSiteUsed      = errors.New("other names send their visits to this one; remove them first")
	ErrSiteClosed    = errors.New("the proxy cannot reach that port")
	ErrProxyReady    = errors.New("Kumo cannot publish with this proxy")
	ErrProxyChanged  = errors.New("the proxy configuration changed meanwhile")
	ErrProxyRejected = errors.New("the proxy did not accept the configuration")

	siteHost     = regexp.MustCompile(`^(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z](?:[a-z0-9-]{0,61}[a-z0-9])$`)
	siteBlock    = regexp.MustCompile(`(?ms)^# kumo:begin (\S+) -> ([^\r\n]*)\r?\n.*?^# kumo:end (\S+)[ \t]*(?:\r?\n|\z)`)
	caddyAddress = regexp.MustCompile(`^(?:https?://)?((?:\*\.)?[A-Za-z0-9.-]+\.[A-Za-z0-9-]+)(?::\d+)?(?:/\S*)?$`)
	serverNames  = regexp.MustCompile(`[\s;{]server_name\s+([^;]+);`)
	comments     = regexp.MustCompile(`(?m)^\s*#.*$`)
)

func ValidSiteHost(h string) bool { return len(h) <= 253 && siteHost.MatchString(h) }

// proxyContainer is what the list of containers says about one of them.
type proxyContainer struct {
	ID         string
	Names      []string
	Image      string
	State      string
	Ports      []rawPort
	Labels     map[string]string
	HostConfig struct{ NetworkMode string }
	Mounts     []struct{ Type, Source, Destination string }

	NetworkSettings struct {
		Networks map[string]struct{ Gateway string }
	}
}

func (c proxyContainer) name() string {
	if len(c.Names) == 0 {
		return ""
	}
	return strings.TrimPrefix(c.Names[0], "/")
}
func (c proxyContainer) publishes(port int) bool {
	return slices.ContainsFunc(c.Ports, func(p rawPort) bool { return p.PublicPort == port && p.Type == "tcp" })
}

func proxyKind(image string) string {
	image, _, _ = strings.Cut(strings.ToLower(image), "@")
	base := path.Base(image)
	switch {
	case strings.Contains(image, "nginx-proxy-manager"):
		return model.ProxyOther
	case strings.Contains(base, "caddy"):
		return model.ProxyCaddy
	case strings.Contains(base, "nginx"):
		return model.ProxyNginx
	case strings.Contains(base, "traefik"), strings.Contains(base, "haproxy"), strings.Contains(base, "envoy"), strings.Contains(base, "httpd"), strings.Contains(base, "apache"):
		return model.ProxyOther
	}
	return ""
}

// proxy is a detected proxy with what is needed to change it.
type proxy struct {
	model.Proxy
	unit   *proxyContainer // nil: runs on the system
	inside string          // path of the configuration inside the container
	text   string
	all    []proxyContainer
}

func (p *proxy) onHost() bool { return p.unit == nil || p.unit.HostConfig.NetworkMode == "host" }

// hostFile translates a path inside a container to the server's.
func (c proxyContainer) hostFile(inside string) string {
	best, out := -1, ""
	for _, m := range c.Mounts {
		d := strings.TrimSuffix(m.Destination, "/")
		if (inside == d || strings.HasPrefix(inside, d+"/")) && len(d) > best {
			best, out = len(d), ""
			if m.Type == "bind" {
				out = m.Source + strings.TrimPrefix(inside, d)
			}
		}
	}
	return out
}

const listenScript = `LC_ALL=C; export LC_ALL
ss -H -tln 2>/dev/null | awk '{print $4}' | sed 's/.*://' | grep -x -e 80 -e 443 | sort -u | sed 's/^/@port /'
# Processes of containers are visible here too: only those outside count.
outside() { ! grep -qE 'docker|containerd|kubepods|libpod|/[0-9a-f]{64}' "/proc/$1/cgroup" 2>/dev/null; }
for s in caddy nginx apache2 httpd haproxy traefik lighttpd; do for p in $(pgrep -x "$s"); do outside "$p" && { echo "@service $s"; break; }; done; done
sudo -n ss -H -tlnp '( sport = :80 or sport = :443 )' 2>/dev/null | sed -n 's/.*users:(("\([^"]*\)",pid=\([0-9]*\).*/\1 \2/p' | sort -u | while read -r n p; do if outside "$p"; then echo "@owner $n"; else echo "@owner-container $n"; fi; done
command -v certbot >/dev/null 2>&1 && echo '@certbot'
sudo -n true 2>/dev/null && echo '@sudo'
[ -d "$HOME/kumo/` + model.ProxyProject + `" ] && echo '@installed'; exit 0`

func detectProxy(ctx context.Context, c *connection) (*proxy, error) {
	p := &proxy{Proxy: model.Proxy{Kind: model.ProxyNone, Sites: []model.Site{}, Others: []string{}}}
	if d, e := newDocker(ctx, c.client); e == nil {
		e = d.json(ctx, d.api+"/containers/json", &p.all)
		d.close()
		if e != nil {
			return nil, e
		}
	}
	out, e := c.command(listenScript)
	if e != nil {
		return nil, e
	}
	marks := map[string][]string{}
	for _, line := range strings.Split(out, "\n") {
		k, v, _ := strings.Cut(line, " ")
		marks[k] = append(marks[k], v)
	}
	_, p.Installed = marks["@installed"]
	_, sudo := marks["@sudo"]
	_, certbot := marks["@certbot"]
	for _, port := range []int{443, 80} {
		for i := range p.all {
			if p.unit == nil && p.all[i].publishes(port) {
				p.unit = &p.all[i]
			}
		}
	}
	// Who holds the ports is certain only with sudo; otherwise the programs
	// that are running outside containers are the best guess.
	services := marks["@service"]
	if len(marks["@owner"]) > 0 {
		services = marks["@owner"]
	} else if len(marks["@owner-container"]) > 0 {
		services = nil
	}
	if p.unit == nil && len(marks["@port"]) > 0 && len(services) == 0 {
		for i := range p.all { // host network: Docker does not say its ports
			if x := &p.all[i]; p.unit == nil && x.HostConfig.NetworkMode == "host" && proxyKind(x.Image) != "" {
				p.unit = x
			}
		}
	}
	if p.unit == nil && len(marks["@port"]) == 0 {
		for i := range p.all { // without sites Caddy does not take the ports yet
			if p.all[i].Labels[labelProject] == model.ProxyProject {
				p.unit = &p.all[i]
			}
		}
	}
	switch {
	case p.unit != nil:
		p.Name, p.Container = p.unit.name(), true
		p.Own = p.unit.Labels[labelProject] == model.ProxyProject
		if p.Kind = proxyKind(p.unit.Image); p.Kind == "" {
			p.Kind = model.ProxyOther
		}
	case len(marks["@port"]) == 0:
		return p, nil
	default:
		p.Kind = model.ProxyOther
		if len(services) > 0 {
			p.Name = cleanReason(services[0])
			if p.Name == "caddy" || p.Name == "nginx" {
				p.Kind = p.Name
			}
		}
	}
	switch p.Kind {
	case model.ProxyCaddy:
		p.HTTPS, p.inside = true, "/etc/caddy/Caddyfile"
		p.Config = p.inside
		if p.Container {
			if p.inside, e = p.caddyFile(ctx, c); e != nil {
				return nil, e
			}
			if p.Config = p.unit.hostFile(p.inside); p.Config == "" {
				p.Reason = "config_inside"
				return p, nil
			}
		}
	case model.ProxyNginx:
		if p.Container {
			p.Reason = "nginx_container"
			return p, nil
		}
		p.Config, p.HTTPS = "/etc/nginx/conf.d", certbot
	default:
		p.Reason = "unknown_proxy"
		return p, nil
	}
	return p, p.read(c, sudo)
}

// caddyFile reads which configuration Caddy was started with.
func (p *proxy) caddyFile(ctx context.Context, c *connection) (string, error) {
	d, e := newDocker(ctx, c.client)
	if e != nil {
		return "", e
	}
	defer d.close()
	var v struct{ Args []string }
	if e = d.json(ctx, d.api+"/containers/"+p.unit.ID+"/json", &v); e != nil {
		return "", e
	}
	for i, a := range v.Args {
		if (a == "--config" || a == "-config") && i+1 < len(v.Args) {
			return path.Clean(v.Args[i+1]), nil
		}
		if x, ok := strings.CutPrefix(a, "--config="); ok {
			return path.Clean(x), nil
		}
	}
	return p.inside, nil
}

func (p *proxy) read(c *connection, sudo bool) error {
	f := quote(p.Config)
	script := `[ -r ` + f + ` ] && [ -w ` + f + ` ] && echo '@own'; true`
	if p.Kind == model.ProxyNginx {
		// Reloading a system service always needs an administrator.
		if !sudo {
			p.Reason = "needs_sudo"
			return nil
		}
		p.Privilege = true
		script = `sudo -n nginx -T 2>/dev/null | head -c 200000`
	} else {
		out, e := c.command(script)
		if e != nil {
			return e
		}
		if p.Privilege = !strings.Contains(out, "@own") || !p.Container; p.Privilege && !sudo {
			p.Reason = "needs_sudo"
			return nil
		}
		script = p.sudo() + `head -c ` + strconv.Itoa(maxProxyConfig+1) + ` -- ` + f
	}
	text, e := c.command(script)
	if e != nil || p.Kind == model.ProxyNginx && text == "" { // nginx -T is silent when it is broken
		p.Reason = "config_unreadable"
		return nil
	}
	p.text = text
	p.Sites = kumoSites(text)
	if p.Kind == model.ProxyNginx {
		if !regexp.MustCompile(`(?m)^\s*include\s+/etc/nginx/conf\.d/\*(?:\.conf)?;`).MatchString(text) {
			p.Reason = "nginx_layout"
			return nil
		}
		p.Others = nginxHosts(text)
	} else {
		if len(text) > maxProxyConfig || strings.HasPrefix(strings.TrimSpace(text), "{\"") {
			p.Reason = "config_format"
			return nil
		}
		p.Others = caddyHosts(siteBlock.ReplaceAllString(text, ""))
	}
	p.Others = slices.DeleteFunc(p.Others, func(h string) bool { return h == "_" || !strings.Contains(h, ".") })
	slices.Sort(p.Others)
	p.Others = slices.Compact(p.Others)
	p.Ready = true
	return nil
}

func (p *proxy) sudo() string {
	if p.Privilege {
		return "sudo -n "
	}
	return ""
}

func kumoSites(text string) []model.Site {
	sites := []model.Site{}
	for _, m := range siteBlock.FindAllStringSubmatch(text, -1) {
		if m[1] == m[3] && ValidSiteHost(m[1]) {
			to, _ := strings.CutPrefix(m[2], "https://")
			if to == m[2] || !ValidSiteHost(to) {
				to = ""
			}
			sites = append(sites, model.Site{Host: m[1], Target: cleanReason(m[2]), Redirect: to, TLS: strings.Contains(m[0], "tls_insecure_skip_verify") || strings.Contains(m[0], "proxy_pass https://")})
		}
	}
	return sites
}

func nginxHosts(text string) []string {
	hosts := []string{}
	text = comments.ReplaceAllString(siteBlock.ReplaceAllString(text, ""), "")
	for _, m := range serverNames.FindAllStringSubmatch(text, -1) {
		for _, h := range strings.Fields(m[1]) {
			hosts = append(hosts, strings.ToLower(strings.Trim(h, `"'`)))
		}
	}
	return hosts
}

// caddyHosts lists the site addresses written at the top level.
func caddyHosts(text string) []string {
	hosts, depth := []string{}, 0
	for _, line := range strings.Split(text, "\n") {
		line, _, _ = strings.Cut(line, "#")
		line = strings.TrimSpace(line)
		if depth == 0 {
			for _, word := range strings.FieldsFunc(strings.TrimSuffix(line, "{"), func(r rune) bool { return r == ',' || r == ' ' || r == '\t' }) {
				if m := caddyAddress.FindStringSubmatch(word); m != nil {
					hosts = append(hosts, strings.ToLower(m[1]))
				}
			}
		}
		// Placeholders such as {host} open and close on the same line.
		depth = max(0, depth+strings.Count(line, "{")-strings.Count(line, "}"))
	}
	return hosts
}

func covers(hosts []string, host string) bool {
	return slices.ContainsFunc(hosts, func(h string) bool { return strings.EqualFold(h, host) })
}

// upstream is how the proxy reaches the program, and its description.
func (p *proxy) upstream(site model.SiteRequest) (address, label string, e error) {
	if site.Port < 1 || site.Port > 65535 {
		return "", "", ErrSiteTarget
	}
	port := strconv.Itoa(site.Port)
	gateway := ""
	if !p.onHost() {
		for _, n := range p.unit.NetworkSettings.Networks {
			if a, e := netip.ParseAddr(n.Gateway); e == nil {
				gateway = a.String()
			}
		}
	}
	if site.Container == "" {
		label = ":" + port
		if p.onHost() {
			return "127.0.0.1:" + port, label, nil
		}
		if gateway == "" {
			return "", "", ErrSiteClosed
		}
		return net.JoinHostPort(gateway, port), label, nil
	}
	i := slices.IndexFunc(p.all, func(c proxyContainer) bool { return c.name() == site.Container })
	if i < 0 || p.all[i].State != "running" || p.unit != nil && p.all[i].ID == p.unit.ID {
		return "", "", ErrSiteTarget
	}
	c := p.all[i]
	label = c.name() + ":" + port
	if c.HostConfig.NetworkMode == "host" {
		if p.onHost() {
			return "127.0.0.1:" + port, label, nil
		}
		if gateway != "" {
			return net.JoinHostPort(gateway, port), label, nil
		}
		return "", "", ErrSiteClosed
	}
	if !p.onHost() {
		for n := range c.NetworkSettings.Networks {
			if _, shared := p.unit.NetworkSettings.Networks[n]; shared && n != "bridge" { // the default one has no names
				return c.name() + ":" + port, label, nil
			}
		}
	}
	for _, x := range c.Ports {
		if x.PrivatePort != site.Port || x.PublicPort == 0 || x.Type != "tcp" {
			continue
		}
		a, e := netip.ParseAddr(x.IP)
		if e != nil {
			continue
		}
		switch public := strconv.Itoa(x.PublicPort); {
		case p.onHost() && (a.IsUnspecified() || a.IsLoopback()):
			return "127.0.0.1:" + public, label, nil
		case p.onHost():
			return net.JoinHostPort(a.String(), public), label, nil
		case a.IsUnspecified() && gateway != "":
			return net.JoinHostPort(gateway, public), label, nil
		}
	}
	return "", "", ErrSiteClosed
}

func caddyBlock(host, label, upstream string, tls bool) string {
	inner := "\treverse_proxy " + upstream + "\n"
	if tls {
		inner = "\treverse_proxy " + upstream + " {\n\t\ttransport http {\n\t\t\ttls\n\t\t\ttls_insecure_skip_verify\n\t\t}\n\t}\n"
	}
	return "# kumo:begin " + host + " -> " + label + "\n" + host + " {\n" + inner + "}\n# kumo:end " + host + "\n"
}

// redirectBlock sends the visits of a name to another one, keeping the page.
func redirectBlock(kind, host, to string) string {
	inner := host + " {\n\tredir https://" + to + "{uri} 308\n}\n"
	if kind == model.ProxyNginx {
		inner = "server {\n    listen 80;\n    server_name " + host + ";\n    return 308 https://" + to + "$request_uri;\n}\n"
	}
	return "# kumo:begin " + host + " -> https://" + to + "\n" + inner + "# kumo:end " + host + "\n"
}

func nginxBlock(host, label, upstream string, tls bool) string {
	scheme := "http"
	if tls {
		scheme = "https"
	}
	return `# kumo:begin ` + host + ` -> ` + label + `
server {
    listen 80;
    server_name ` + host + `;
    client_max_body_size 1g;
    location / {
        proxy_pass ` + scheme + `://` + upstream + `;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_read_timeout 1h;
    }
}
# kumo:end ` + host + `
`
}

// withoutSite removes Kumo's own block and nothing else.
func withoutSite(text, host string) (string, bool) {
	for _, m := range siteBlock.FindAllStringSubmatchIndex(text, -1) {
		if text[m[2]:m[3]] == host && text[m[6]:m[7]] == host {
			before := text[:m[0]]
			if strings.HasSuffix(before, "\n\n") {
				before = before[:len(before)-1] // the line addSite left between
			}
			rest, _ := withoutSite(before+text[m[1]:], host)
			return rest, true
		}
	}
	return text, false
}

func addSite(text, block string) string {
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	if text != "" && !strings.HasSuffix(text, "\n\n") {
		text += "\n"
	}
	return text + block
}

// changeScript replaces one file only if it is still the one that was read,
// lets the proxy judge it, and puts the old one back if it is refused.
func changeScript(sudo, file, old, next, check, reload string) string {
	f := quote(file)
	encode := func(s string) string {
		return `printf %s ` + quote(base64.StdEncoding.EncodeToString([]byte(s))) + ` | base64 -d`
	}
	put := func(s string) string { return encode(s) + ` | ` + sudo + `tee ` + f + ` >/dev/null` }
	read := sudo + `cat ` + f + ` 2>/dev/null`
	restore := put(old)
	if old == "" {
		restore = sudo + `rm -f -- ` + f
	}
	change := put(next)
	if next == "" {
		change = sudo + `rm -f -- ` + f
	}
	return `{ LC_ALL=C; export LC_ALL
[ "$(` + read + ` | sha256sum)" = "$(` + encode(old) + ` | sha256sum)" ] || { echo '@exit 90'; exit; }
(umask 077; b="$HOME/.kumo/proxy"; mkdir -p "$b" && ` + read + ` > "$b/$(date -u +%Y%m%dT%H%M%SZ)-` + path.Base(file) + `"; ls -1 "$b" | head -n -20 | while read -r x; do rm -f -- "$b/$x"; done)
` + change + ` || { ` + restore + `; echo '@exit 91'; exit; }
if { ` + check + ` && ` + reload + `; } </dev/null 2>&1; then echo '@exit 0'; else ` + restore + `; { ` + reload + `; } </dev/null >/dev/null 2>&1; echo '@exit 92'; fi; } | ` + keepGoing
}

func (p *proxy) tools() (check, reload string) {
	if p.Kind == model.ProxyNginx {
		return "sudo -n nginx -t", "{ sudo -n systemctl reload nginx 2>/dev/null || sudo -n nginx -s reload; }"
	}
	// adapt only reads; validate would also create log files, as another user.
	// The reload itself is atomic: a refused one leaves Caddy as it was.
	run, file := p.sudo(), quote(p.inside)
	if p.Container {
		run = "docker exec " + quote(p.Name) + " "
	}
	return run + "caddy adapt --adapter caddyfile --config " + file + " >/dev/null", run + "caddy reload --adapter caddyfile --config " + file
}

// change writes a configuration and returns the proxy's words if it refuses.
func (p *proxy) change(ctx context.Context, c *connection, file, old, next string) error {
	check, reload := p.tools()
	out := &capped{max: 64 << 10}
	code, e := c.follow(ctx, changeScript(p.sudo(), file, old, next, check, reload), out)
	switch {
	case e != nil:
		return e
	case code == 0:
		return nil
	case code == 90:
		return ErrProxyChanged
	case code == 91:
		return ErrFilePermission
	}
	return fmt.Errorf("%w: %s", ErrProxyRejected, refusal(out.String()))
}

// refusal picks the useful line among the proxy's log.
func refusal(out string) string {
	best := ""
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.Contains(line, `"level":"info"`) || strings.Contains(line, "\tINFO\t") {
			continue
		}
		if lower := strings.ToLower(line); best == "" || strings.Contains(lower, "error") || strings.Contains(lower, "emerg") {
			best = line
		}
	}
	return cleanReason(best)
}

func (p *proxy) nginxFile(host string) string { return p.Config + "/kumo-" + host + ".conf" }

// nginxSite reads Kumo's own file for a name, as certbot may have changed it.
func (p *proxy) nginxSite(c *connection, host string) (string, error) {
	return c.command(`sudo -n cat ` + quote(p.nginxFile(host)) + ` 2>/dev/null; exit 0`)
}

func withProxy(ctx context.Context, s model.Server, key []byte, run func(*connection, *proxy) error) error {
	if !s.Terminal {
		return errors.New("terminal and files disabled")
	}
	c, e := connect(ctx, s, key)
	if e != nil {
		return e
	}
	defer c.Close()
	p, e := detectProxy(ctx, c)
	if e != nil {
		return e
	}
	return run(c, p)
}

// Proxy tells who answers on ports 80 and 443 and what is published.
func (SSH) Proxy(ctx context.Context, s model.Server, key []byte) (out model.Proxy, e error) {
	e = withProxy(ctx, s, key, func(_ *connection, p *proxy) error {
		out = p.Proxy
		return nil
	})
	return
}

func (SSH) Publish(ctx context.Context, s model.Server, key []byte, site model.SiteRequest) (out model.SiteResult, e error) {
	if !ValidSiteHost(site.Host) {
		return out, ErrSiteHost
	}
	if !s.Control {
		return out, errors.New("container control disabled")
	}
	e = withProxy(ctx, s, key, func(c *connection, p *proxy) error {
		if !p.Ready {
			return ErrProxyReady
		}
		if covers(p.Others, site.Host) {
			return ErrSiteTaken
		}
		var block string
		if site.Redirect != "" {
			// Only to a page that is here: neither a circle nor a chain.
			if site.Redirect == site.Host || !slices.ContainsFunc(p.Sites, func(x model.Site) bool { return x.Host == site.Redirect && x.Redirect == "" }) ||
				slices.ContainsFunc(p.Sites, func(x model.Site) bool { return x.Redirect == site.Host }) {
				return ErrSiteRedirect
			}
			out.Upstream, block = "https://"+site.Redirect, redirectBlock(p.Kind, site.Host, site.Redirect)
		} else {
			upstream, label, e := p.upstream(site)
			if e != nil {
				return e
			}
			out.Upstream = upstream
			out.Reachable = p.reaches(c, upstream)
			block = nginxBlock(site.Host, label, upstream, site.TLS)
			if p.Kind == model.ProxyCaddy {
				block = caddyBlock(site.Host, label, upstream, site.TLS)
			}
		}
		if p.Kind == model.ProxyCaddy {
			out.HTTPS = "automatic"
			rest, _ := withoutSite(p.text, site.Host)
			return p.change(ctx, c, p.Config, p.text, addSite(rest, block))
		}
		old, e := p.nginxSite(c, site.Host)
		if e != nil {
			return e
		}
		if e = p.change(ctx, c, p.nginxFile(site.Host), old, block); e != nil {
			return e
		}
		out.HTTPS, out.Detail = "unavailable", ""
		if !p.HTTPS {
			return nil
		}
		log := &capped{max: 64 << 10}
		code, e := c.follow(ctx, `{ LC_ALL=C; export LC_ALL; sudo -n sh -c 'ls -d /etc/letsencrypt/accounts/*/directory/*' >/dev/null 2>&1 || { echo '@exit 93'; exit; }
sudo -n certbot --nginx -n --redirect --keep-until-expiring -d `+quote(site.Host)+` </dev/null 2>&1; echo "@exit $?"; } | `+keepGoing, log)
		switch {
		case e != nil || code != 0 && code != 93:
			out.HTTPS, out.Detail = "failed", refusal(log.String())
		case code == 0:
			out.HTTPS = "ok"
		}
		return nil
	})
	return
}

// reaches opens a connection from where the proxy is. It answers nil when the
// tools to find out are missing.
func (p *proxy) reaches(c *connection, upstream string) *bool {
	host, port, _ := net.SplitHostPort(upstream)
	h, n := quote(host), quote(port)
	script := `if command -v nc >/dev/null 2>&1; then nc -z -w 3 ` + h + ` ` + n + ` >/dev/null 2>&1 && echo yes || echo no
elif command -v bash >/dev/null 2>&1; then timeout 4 bash -c '</dev/tcp/$0/$1' ` + h + ` ` + n + ` 2>/dev/null && echo yes || echo no; fi; exit 0`
	if p.Container {
		script = "docker exec " + quote(p.Name) + " sh -c " + quote(script) + " 2>/dev/null; exit 0"
	}
	out, e := c.command(script)
	answer := strings.TrimSpace(out)
	if e != nil || answer != "yes" && answer != "no" {
		return nil
	}
	yes := answer == "yes"
	return &yes
}

func (SSH) Unpublish(ctx context.Context, s model.Server, key []byte, host string) error {
	if !ValidSiteHost(host) {
		return ErrSiteHost
	}
	if !s.Control {
		return errors.New("container control disabled")
	}
	return withProxy(ctx, s, key, func(c *connection, p *proxy) error {
		if !p.Ready {
			return ErrProxyReady
		}
		if slices.ContainsFunc(p.Sites, func(x model.Site) bool { return x.Redirect == host }) {
			return ErrSiteUsed
		}
		if p.Kind == model.ProxyNginx {
			old, e := p.nginxSite(c, host)
			if e != nil {
				return e
			}
			if old == "" {
				return ErrSiteMissing
			}
			return p.change(ctx, c, p.nginxFile(host), old, "")
		}
		next, found := withoutSite(p.text, host)
		if !found {
			return ErrSiteMissing
		}
		return p.change(ctx, c, p.Config, p.text, next)
	})
}

// ProxyFiles is the proxy Kumo offers. It shares the server's network, so it
// reaches programs that only listen on 127.0.0.1, and its administration is a
// socket inside the container instead of a port.
func ProxyFiles() map[string]string {
	return map[string]string{
		"compose.yaml": `services:
  caddy:
    image: caddy:2-alpine
    restart: unless-stopped
    network_mode: host
    volumes:
      - ./config:/etc/caddy
      - data:/data
      - state:/config
volumes:
  data:
  state:
`,
		"config/Caddyfile": `# Kumo adds and removes only the blocks between "kumo:begin" and "kumo:end".
{
	admin unix//tmp/caddy-admin.sock
}
`,
	}
}
