// Package dns manages the records of the administrator's own domains. Only
// Cloudflare for now, with a token limited to DNS.
package dns

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

var (
	ErrToken       = errors.New("the provider did not accept the token")
	ErrPermission  = errors.New("the token is valid but lacks a permission")
	ErrUnreachable = errors.New("the DNS provider did not answer")
	ErrRecord      = errors.New("invalid DNS record")
	ErrChanged     = errors.New("the record changed meanwhile")
	ErrMissing     = errors.New("not found at the provider")
	ErrRejected    = errors.New("the provider refused the change")
)

type Zone struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"` // active, pending…
}

type Record struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Name     string `json:"name"`
	Content  string `json:"content"`
	TTL      int    `json:"ttl"` // 1: automatic
	Priority int    `json:"priority"`
	Proxied  bool   `json:"proxied"`
	CanProxy bool   `json:"canProxy"`
	Comment  string `json:"comment"`
	Editable bool   `json:"editable"`
	Revision string `json:"revision"`
}

var types = []string{"A", "AAAA", "CNAME", "MX", "TXT", "SRV", "CAA", "NS"}

func (r *Record) seal() {
	raw, _ := json.Marshal([]any{r.Type, r.Name, r.Content, r.TTL, r.Priority, r.Proxied, r.Comment})
	sum := sha256.Sum256(raw)
	r.Revision = hex.EncodeToString(sum[:12])
}

var (
	idPattern = regexp.MustCompile(`^[a-f0-9]{32}$`)
	label     = `[a-z0-9_](?:[a-z0-9_-]{0,61}[a-z0-9_])?`
	hostName  = regexp.MustCompile(`^(?:` + label + `\.)*` + label + `\.?$`)
	ownName   = regexp.MustCompile(`^(?:\*\.)?(?:` + label + `\.)*` + label + `$`)
	caaValue  = regexp.MustCompile(`^(\d{1,3})\s+(issue|issuewild|iodef)\s+"?([^"\s][^"]*)"?$`)
)

func host(s string) bool { return len(s) <= 253 && hostName.MatchString(strings.ToLower(s)) }

// body checks a record and gives it the form the provider expects.
func (r *Record) body(zone string) (map[string]any, error) {
	r.Type, r.Name, r.Content = strings.ToUpper(strings.TrimSpace(r.Type)), strings.ToLower(strings.TrimSpace(r.Name)), strings.TrimSpace(r.Content)
	r.Name = strings.TrimSuffix(r.Name, ".")
	if r.Name == "" || r.Name == "@" {
		r.Name = zone
	} else if r.Name != zone && !strings.HasSuffix(r.Name, "."+zone) {
		r.Name += "." + zone
	}
	if !slices.Contains(types, r.Type) || len(r.Name) > 253 || !ownName.MatchString(r.Name) || r.TTL != 1 && (r.TTL < 60 || r.TTL > 86400) || r.Priority < 0 || r.Priority > 65535 || len(r.Comment) > 100 || strings.ContainsFunc(r.Content+r.Comment, unicode.IsControl) {
		return nil, ErrRecord
	}
	out := map[string]any{"type": r.Type, "name": r.Name, "ttl": r.TTL, "comment": r.Comment}
	ok := false
	switch r.Type {
	case "A", "AAAA":
		a, e := netip.ParseAddr(r.Content)
		ok = e == nil && a.Is4() == (r.Type == "A") && a.Zone() == ""
		out["proxied"] = r.Proxied
	case "CNAME":
		ok = host(r.Content) && !strings.EqualFold(strings.TrimSuffix(r.Content, "."), r.Name)
		out["proxied"] = r.Proxied
	case "NS":
		ok = host(r.Content)
	case "MX":
		ok = host(r.Content)
		out["priority"] = r.Priority
	case "TXT":
		ok = r.Content != "" && len(r.Content) <= 2048
		if ok && !strings.HasPrefix(r.Content, `"`) {
			text, parts := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(r.Content), []string{}
			for len(text) > 0 {
				n := min(len(text), 250)
				for n < len(text) && (text[n-1] == '\\' || text[n]&0xC0 == 0x80) {
					n-- // neither an escape nor a letter is split
				}
				parts, text = append(parts, `"`+text[:n]+`"`), text[n:]
			}
			r.Content = strings.Join(parts, " ")
		}
	case "CAA":
		m := caaValue.FindStringSubmatch(r.Content)
		if ok = m != nil; ok {
			flags, _ := strconv.Atoi(m[1])
			ok = flags < 256
			out["data"] = map[string]any{"flags": flags, "tag": m[2], "value": m[3]}
		}
	case "SRV": // weight port target, with the priority apart
		f := strings.Fields(r.Content)
		if ok = len(f) == 3 && (host(f[2]) || f[2] == "."); ok {
			weight, e1 := strconv.ParseUint(f[0], 10, 16)
			port, e2 := strconv.ParseUint(f[1], 10, 16)
			ok = e1 == nil && e2 == nil
			out["data"] = map[string]any{"priority": r.Priority, "weight": weight, "port": port, "target": f[2]}
		}
	}
	if !ok {
		return nil, ErrRecord
	}
	if out["data"] == nil {
		out["content"] = r.Content
	}
	return out, nil
}

var (
	pasted    = regexp.MustCompile(`cf(?:ut|at|k)_[A-Za-z0-9_-]+`)
	oldKey    = regexp.MustCompile(`^[a-f0-9]{37,45}$`)
	tokenForm = regexp.MustCompile(`^[A-Za-z0-9_-]{40,200}$`)
)

// CleanToken finds the token in what was pasted (Cloudflare also shows a whole
// curl command) and tells apart the usual mistakes: "key" is the Global API
// Key, "format" anything that cannot be a token.
func CleanToken(s string) (token, problem string) {
	s = strings.TrimSpace(s)
	if found := pasted.FindString(s); found != "" {
		s = found
	} else if len(s) > 7 && strings.EqualFold(s[:7], "bearer ") {
		s = strings.TrimSpace(s[7:])
	}
	s = strings.Trim(s, `"'`)
	switch {
	case strings.HasPrefix(s, "cfk_"), oldKey.MatchString(s):
		return "", "key"
	case !tokenForm.MatchString(s), strings.HasPrefix(s, "cf") && strings.Contains(s[:5], "_") && len(s) < 45:
		return "", "format"
	}
	return s, ""
}

// Check lists the domains and, if that is refused, finds out whether the token
// itself or its permissions are the problem.
func (c Cloudflare) Check(ctx context.Context) ([]Zone, error) {
	list, e := c.Zones(ctx)
	if errors.Is(e, ErrToken) && !strings.HasPrefix(c.Token, "cfat_") { // accounts verify theirs elsewhere
		var v struct{ Status string }
		if _, bad := c.call(ctx, "GET", "/user/tokens/verify", nil, &v); bad == nil {
			if v.Status == "active" {
				return nil, fmt.Errorf("%w: %s", ErrPermission, strings.TrimPrefix(e.Error(), ErrToken.Error()+": "))
			}
			return nil, fmt.Errorf("%w: token %s", ErrToken, clean(v.Status))
		}
	}
	return list, e
}

type Cloudflare struct {
	Base  string // empty: the real one
	HTTP  *http.Client
	Token string
}

var client = &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func (c Cloudflare) send(ctx context.Context, method, path string, body any) ([]byte, int, error) {
	base, h := c.Base, c.HTTP
	if base == "" {
		base = "https://api.cloudflare.com/client/v4"
	}
	if h == nil {
		h = client
	}
	var in io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		in = bytes.NewReader(raw)
	}
	r, e := http.NewRequestWithContext(ctx, method, base+path, in)
	if e != nil {
		return nil, 0, ErrUnreachable
	}
	r.Header.Set("Authorization", "Bearer "+c.Token)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("User-Agent", "KumoControl")
	res, e := h.Do(r)
	if e != nil {
		return nil, 0, ErrUnreachable // the original error could name the request
	}
	defer res.Body.Close()
	b, e := io.ReadAll(io.LimitReader(res.Body, 16<<20))
	if e != nil {
		return nil, 0, ErrUnreachable
	}
	return b, res.StatusCode, nil
}

func clean(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
	if r := []rune(s); len(r) > 240 {
		s = string(r[:240])
	}
	return strings.TrimSpace(s)
}

func (c Cloudflare) call(ctx context.Context, method, path string, body, result any) (pages int, e error) {
	raw, status, e := c.send(ctx, method, path, body)
	if e != nil {
		return 0, e
	}
	var v struct {
		Success bool
		Errors  []struct {
			Code    int
			Message string
			Chain   []struct{ Message string } `json:"error_chain"`
		}
		Result json.RawMessage
		Info   struct {
			Pages int `json:"total_pages"`
		} `json:"result_info"`
	}
	bad := json.Unmarshal(raw, &v) != nil
	switch {
	case status == 401 || status == 403:
		if len(v.Errors) == 0 {
			return 0, fmt.Errorf("%w: HTTP %d", ErrToken, status)
		}
		return 0, fmt.Errorf("%w: %d %s", ErrToken, v.Errors[0].Code, clean(v.Errors[0].Message))
	case status == 404:
		return 0, ErrMissing
	case status >= 500 || status == 429 || bad:
		return 0, ErrUnreachable
	case !v.Success || status >= 300:
		if len(v.Errors) == 0 {
			return 0, ErrRejected
		}
		x := v.Errors[0]
		if x.Code == 6003 || x.Code == 9109 || x.Code == 10000 { // malformed or unknown token
			for _, y := range x.Chain {
				x.Message += ": " + y.Message
			}
			return 0, fmt.Errorf("%w: %d %s", ErrToken, x.Code, clean(x.Message))
		}
		if len(x.Chain) > 0 {
			x.Message += ": " + x.Chain[0].Message
		}
		return 0, fmt.Errorf("%w: %s", ErrRejected, clean(x.Message))
	}
	if result != nil && json.Unmarshal(v.Result, result) != nil {
		return 0, ErrUnreachable
	}
	return v.Info.Pages, nil
}

func (c Cloudflare) Zones(ctx context.Context) ([]Zone, error) {
	list := []Zone{}
	for page := 1; page <= 20; page++ {
		var some []Zone
		pages, e := c.call(ctx, "GET", "/zones?per_page=50&page="+strconv.Itoa(page), nil, &some)
		if e != nil {
			return nil, e
		}
		if list = append(list, some...); page >= pages {
			break
		}
	}
	return list, nil
}

func (c Cloudflare) zone(ctx context.Context, id string) (Zone, error) {
	list, e := c.Zones(ctx)
	if i := slices.IndexFunc(list, func(z Zone) bool { return z.ID == id && idPattern.MatchString(id) }); i >= 0 {
		return list[i], nil
	}
	if e == nil {
		e = ErrMissing
	}
	return Zone{}, e
}

type wire struct {
	ID, Type, Name, Content, Comment string
	TTL                              int
	Priority                         *int
	Proxied                          bool
	Proxiable                        bool
	Meta                             struct {
		ReadOnly bool `json:"read_only"`
	}
	Data struct {
		Priority *int
		Weight   int
		Port     int
		Target   string
		Flags    int
		Tag      string
		Value    string
	}
}

func (w wire) record() Record {
	r := Record{ID: w.ID, Type: w.Type, Name: w.Name, Content: w.Content, TTL: w.TTL, Proxied: w.Proxied, CanProxy: w.Proxiable, Comment: w.Comment, Editable: slices.Contains(types, w.Type) && !w.Meta.ReadOnly}
	if w.Priority != nil {
		r.Priority = *w.Priority
	}
	switch w.Type {
	case "SRV":
		if w.Data.Priority != nil {
			r.Priority = *w.Data.Priority
		}
		r.Content = fmt.Sprintf("%d %d %s", w.Data.Weight, w.Data.Port, w.Data.Target)
	case "CAA":
		r.Content = fmt.Sprintf(`%d %s "%s"`, w.Data.Flags, w.Data.Tag, w.Data.Value)
	}
	r.seal()
	return r
}

func (c Cloudflare) Records(ctx context.Context, zone string) ([]Record, error) {
	if !idPattern.MatchString(zone) {
		return nil, ErrMissing
	}
	list := []Record{}
	for page := 1; page <= 50; page++ {
		var some []wire
		pages, e := c.call(ctx, "GET", "/zones/"+zone+"/dns_records?per_page=100&order=name&page="+strconv.Itoa(page), nil, &some)
		if e != nil {
			return nil, e
		}
		for _, w := range some {
			list = append(list, w.record())
		}
		if page >= pages {
			break
		}
	}
	return list, nil
}

func (c Cloudflare) Create(ctx context.Context, zone string, r Record) (Record, error) {
	z, e := c.zone(ctx, zone)
	if e != nil {
		return r, e
	}
	body, e := r.body(z.Name)
	if e != nil {
		return r, e
	}
	var w wire
	_, e = c.call(ctx, "POST", "/zones/"+zone+"/dns_records", body, &w)
	return w.record(), e
}

// current reads a record and refuses if it is not the one that was reviewed.
func (c Cloudflare) current(ctx context.Context, zone, id, revision string) (Record, error) {
	if !idPattern.MatchString(zone) || !idPattern.MatchString(id) {
		return Record{}, ErrMissing
	}
	var w wire
	if _, e := c.call(ctx, "GET", "/zones/"+zone+"/dns_records/"+id, nil, &w); e != nil {
		return Record{}, e
	}
	r := w.record()
	if r.Revision != revision {
		return r, ErrChanged
	}
	if !r.Editable {
		return r, ErrRecord
	}
	return r, nil
}

func (c Cloudflare) Update(ctx context.Context, zone, id, revision string, r Record) (Record, error) {
	z, e := c.zone(ctx, zone)
	if e != nil {
		return r, e
	}
	old, e := c.current(ctx, zone, id, revision)
	if e != nil {
		return r, e
	}
	if r.Type = strings.ToUpper(r.Type); r.Type != old.Type {
		return r, ErrRecord // a different type is a different record
	}
	body, e := r.body(z.Name)
	if e != nil {
		return r, e
	}
	var w wire
	_, e = c.call(ctx, "PATCH", "/zones/"+zone+"/dns_records/"+id, body, &w)
	return w.record(), e
}

func (c Cloudflare) Delete(ctx context.Context, zone, id, revision string) (Record, error) {
	old, e := c.current(ctx, zone, id, revision)
	if e == nil {
		_, e = c.call(ctx, "DELETE", "/zones/"+zone+"/dns_records/"+id, nil, nil)
	}
	return old, e
}

// Export returns the zone as a standard text file.
func (c Cloudflare) Export(ctx context.Context, zone string) ([]byte, error) {
	if !idPattern.MatchString(zone) {
		return nil, ErrMissing
	}
	b, status, e := c.send(ctx, "GET", "/zones/"+zone+"/dns_records/export", nil)
	switch {
	case e != nil:
		return nil, e
	case status == 401 || status == 403:
		return nil, ErrToken
	case status != 200:
		return nil, ErrUnreachable
	}
	return b, nil
}

// Resolver asks public servers directly. The system would remember for up to
// half an hour that a name just created did not exist. Some networks block
// one way or another, so several are tried and the system's is the last.
type Resolver struct {
	URLs []string // tests; empty: the public ones
	HTTP *http.Client
}

var resolvers = []string{"https://cloudflare-dns.com/dns-query", "https://dns.google/resolve", "https://1.1.1.1/dns-query"}

func (d Resolver) Addresses(ctx context.Context, name string) ([]string, error) {
	urls := d.URLs
	if len(urls) == 0 {
		urls = resolvers
	}
	for _, u := range urls {
		if list, e := d.ask(ctx, u, name); e == nil {
			return list, nil
		}
	}
	if len(d.URLs) > 0 {
		return nil, ErrUnreachable
	}
	for _, server := range []string{"1.1.1.1:53", "8.8.8.8:53", ""} {
		r := &net.Resolver{PreferGo: server != ""}
		if server != "" {
			r.Dial = func(ctx context.Context, network, _ string) (net.Conn, error) {
				return (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, network, server)
			}
		}
		work, cancel := context.WithTimeout(ctx, 4*time.Second)
		found, e := r.LookupHost(work, name+".")
		cancel()
		var missing *net.DNSError
		if e == nil {
			return found, nil
		}
		if errors.As(e, &missing) && missing.IsNotFound {
			return []string{}, nil
		}
	}
	return nil, ErrUnreachable
}

func (d Resolver) ask(ctx context.Context, base, name string) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	list, answered := []string{}, false
	h := d.HTTP
	if h == nil {
		h = client
	}
	for _, kind := range []string{"A", "AAAA"} {
		r, e := http.NewRequestWithContext(ctx, "GET", base+"?type="+kind+"&name="+url.QueryEscape(name), nil)
		if e != nil {
			return nil, ErrUnreachable
		}
		r.Header.Set("Accept", "application/dns-json")
		res, e := h.Do(r)
		if e != nil {
			break
		}
		var v struct {
			Status *int
			Answer []struct{ Data string }
		}
		e = json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&v)
		res.Body.Close()
		if e != nil || res.StatusCode != 200 || v.Status == nil || *v.Status != 0 && *v.Status != 3 {
			break
		}
		answered = true
		for _, x := range v.Answer {
			if a, e := netip.ParseAddr(x.Data); e == nil {
				list = append(list, a.String())
			}
		}
	}
	if !answered {
		return nil, ErrUnreachable
	}
	return list, nil
}
