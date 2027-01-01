// Package market reads public price lists. It never buys anything and sends no
// account, address or project data: every request is a plain download.
package market

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Plan struct {
	Provider string   `json:"provider"`
	Name     string   `json:"name"`
	CPU      int      `json:"cpu"`     // 0: not published
	Memory   float64  `json:"memory"`  // GB
	Disk     int      `json:"disk"`    // GB
	Traffic  int      `json:"traffic"` // GB per month
	Amount   float64  `json:"amount"`  // per month
	Currency string   `json:"currency"`
	Places   int      `json:"places"`
	Regions  []string `json:"-"`
}
type Domain struct {
	Registration float64 `json:"registration"` // first year
	Renewal      float64 `json:"renewal"`      // each following year
	Transfer     float64 `json:"transfer"`
}
type Source struct {
	URL       string     `json:"url"`
	FetchedAt *time.Time `json:"fetchedAt"`
	Error     string     `json:"error,omitempty"`
}
type Data struct {
	Sources map[string]Source  `json:"sources"`
	Plans   []Plan             `json:"plans"`
	Domains map[string]Domain  `json:"domains"` // USD, Porkbun
	Rates   map[string]float64 `json:"rates"`   // per USD
	TLDs    []string           `json:"tlds"`
}

//go:embed tlds.txt
var knownTLDs string

type fetcher struct {
	name, url string
	read      func([]byte, *Data) error
}

var fetchers = []fetcher{
	{"vultr", "https://api.vultr.com/v2/plans?per_page=500", readVultr},
	{"linode", "https://api.linode.com/v4/linode/types", readLinode},
	{"ovh", "https://api.ovh.com/1.0/order/catalog/public/vps?ovhSubsidiary=FR", readOVH},
	{"porkbun", "https://api.porkbun.com/api/json/v3/pricing/get", readPorkbun},
	{"rates", "https://open.er-api.com/v6/latest/USD", readRates},
	{"iana", "https://data.iana.org/TLD/tlds-alpha-by-domain.txt", readTLDs},
}

var errFormat = errors.New("format")

type Service struct {
	Client   *http.Client
	fetchers []fetcher
	mu       sync.Mutex // one refresh at a time
	rdapMu   sync.Mutex
	rdap     map[string]string
	rdapAt   time.Time
	rdapURL  string
}

func New() *Service {
	return &Service{fetchers: fetchers, rdapURL: "https://data.iana.org/rdap/dns.json", Client: &http.Client{Timeout: 25 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if r.URL.Scheme != "https" || len(via) > 4 {
			return errors.New("redirect refused")
		}
		return nil
	}}}
}

// Empty is what is known before the first refresh.
func (s *Service) Empty() Data {
	d := Data{Sources: map[string]Source{}, Plans: []Plan{}, Domains: map[string]Domain{}, Rates: map[string]float64{}, TLDs: strings.Fields(knownTLDs)}
	for _, f := range s.fetchers {
		d.Sources[f.name] = Source{URL: f.url}
	}
	return d
}

func (s *Service) get(ctx context.Context, url string) ([]byte, int, error) {
	r, e := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if e != nil {
		return nil, 0, e
	}
	r.Header.Set("User-Agent", "KumoControl")
	r.Header.Set("Accept", "application/json, application/rdap+json, text/plain")
	res, e := s.Client.Do(r)
	if e != nil {
		return nil, 0, e
	}
	defer res.Body.Close()
	const limit = 24 << 20
	b, e := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if e == nil && len(b) > limit {
		e = errFormat
	}
	return b, res.StatusCode, e
}

// Refresh downloads every source. One that fails keeps its previous data with
// its previous date, so a stale price is never shown as new.
func (s *Service) Refresh(ctx context.Context, old Data) Data {
	s.mu.Lock()
	defer s.mu.Unlock()
	fresh := make([]Data, len(s.fetchers))
	failures := make([]string, len(s.fetchers))
	var wg sync.WaitGroup
	for i, f := range s.fetchers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			b, status, e := s.get(ctx, f.url)
			switch {
			case e != nil && !errors.Is(e, errFormat):
				failures[i] = "unreachable"
			case e == nil && status != 200:
				failures[i] = "status " + strconv.Itoa(status)
			case e != nil || f.read(b, &fresh[i]) != nil:
				failures[i] = "format"
			}
		}()
	}
	wg.Wait()
	out := s.Empty()
	now := time.Now().UTC()
	for i, f := range s.fetchers {
		source := old.Sources[f.name]
		source.URL, source.Error = f.url, failures[i]
		from := old
		if failures[i] == "" {
			source.FetchedAt = &now
			from = fresh[i]
		}
		out.Sources[f.name] = source
		switch f.name {
		case "porkbun":
			if from.Domains != nil {
				out.Domains = from.Domains
			}
		case "rates":
			if from.Rates != nil {
				out.Rates = from.Rates
			}
		case "iana":
			if len(from.TLDs) > 0 {
				out.TLDs = from.TLDs
			}
		default:
			for _, p := range from.Plans {
				if p.Provider == f.name {
					out.Plans = append(out.Plans, p)
				}
			}
		}
	}
	return out
}

func sane(n float64) bool { return n > 0 && n < 1e6 && !math.IsNaN(n) }

func readVultr(b []byte, d *Data) error {
	var v struct {
		Plans []struct {
			ID        string
			Type      string
			CPU       int `json:"vcpu_count"`
			RAM       float64
			Disk      int
			Disks     int `json:"disk_count"`
			Bandwidth int
			Monthly   float64 `json:"monthly_cost"`
			Locations []string
		}
	}
	if json.Unmarshal(b, &v) != nil {
		return errFormat
	}
	for _, p := range v.Plans {
		if (p.Type == "vc2" || p.Type == "vhf" || p.Type == "vhp") && sane(p.Monthly) && p.RAM > 0 {
			d.Plans = append(d.Plans, Plan{Provider: "vultr", Name: p.ID, CPU: p.CPU, Memory: p.RAM / 1024, Disk: p.Disk * max(1, p.Disks), Traffic: p.Bandwidth, Amount: p.Monthly, Currency: "USD", Places: len(p.Locations)})
		}
	}
	return some(len(d.Plans))
}

func readLinode(b []byte, d *Data) error {
	var v struct {
		Data []struct {
			Label    string
			Class    string
			Price    struct{ Monthly float64 }
			Memory   float64
			Disk     int
			Transfer int
			VCPUs    int
			GPUs     int
		}
	}
	if json.Unmarshal(b, &v) != nil {
		return errFormat
	}
	for _, p := range v.Data {
		if (p.Class == "nanode" || p.Class == "standard" || p.Class == "dedicated") && p.GPUs == 0 && sane(p.Price.Monthly) {
			d.Plans = append(d.Plans, Plan{Provider: "linode", Name: p.Label, CPU: p.VCPUs, Memory: p.Memory / 1024, Disk: p.Disk / 1024, Traffic: p.Transfer, Amount: p.Price.Monthly, Currency: "USD"})
		}
	}
	return some(len(d.Plans))
}

var ovhPlan = regexp.MustCompile(`^vps-(\d{4})-model\d+$`)

// readOVH keeps the newest generation. The list has prices without VAT but not
// always the hardware, which then stays unknown.
func readOVH(b []byte, d *Data) error {
	var v struct {
		Locale struct{ CurrencyCode string }
		Plans  []struct {
			PlanCode, InvoiceName string
			Pricings              []struct {
				Capacities           []string
				Commitment, Interval int
				IntervalUnit, Mode   string
				Price                float64
			}
			Blobs struct {
				Technical struct {
					CPU     struct{ Cores int }
					Memory  struct{ Size float64 }
					Storage struct {
						Disks []struct{ Capacity int }
					}
				}
			}
		}
	}
	if json.Unmarshal(b, &v) != nil {
		return errFormat
	}
	currency := v.Locale.CurrencyCode
	if currency == "" {
		currency = "EUR"
	}
	newest := ""
	for _, p := range v.Plans {
		if m := ovhPlan.FindStringSubmatch(p.PlanCode); m != nil && m[1] > newest {
			newest = m[1]
		}
	}
	for _, p := range v.Plans {
		if m := ovhPlan.FindStringSubmatch(p.PlanCode); m == nil || m[1] != newest {
			continue
		}
		for _, x := range p.Pricings {
			amount := x.Price / 1e8
			if x.Mode == "default" && x.Commitment == 0 && x.Interval == 1 && x.IntervalUnit == "month" && strings.Contains(strings.Join(x.Capacities, ","), "renew") && sane(amount) {
				t := p.Blobs.Technical
				plan := Plan{Provider: "ovh", Name: p.InvoiceName, CPU: t.CPU.Cores, Memory: t.Memory.Size, Amount: math.Round(amount*100) / 100, Currency: currency}
				if len(t.Storage.Disks) > 0 {
					plan.Disk = t.Storage.Disks[0].Capacity
				}
				d.Plans = append(d.Plans, plan)
				break
			}
		}
	}
	return some(len(d.Plans))
}

func readPorkbun(b []byte, d *Data) error {
	var v struct {
		Pricing map[string]struct{ Registration, Renewal, Transfer any }
	}
	if json.Unmarshal(b, &v) != nil {
		return errFormat
	}
	number := func(x any) float64 {
		n, _ := strconv.ParseFloat(strings.ReplaceAll(fmt.Sprint(x), ",", ""), 64)
		return n
	}
	d.Domains = map[string]Domain{}
	for tld, p := range v.Pricing {
		x := Domain{number(p.Registration), number(p.Renewal), number(p.Transfer)}
		if sane(x.Registration) && sane(x.Renewal) && len(tld) < 64 {
			d.Domains[strings.ToLower(tld)] = x
		}
	}
	return some(len(d.Domains))
}

func readRates(b []byte, d *Data) error {
	var v struct {
		Result string
		Base   string `json:"base_code"`
		Rates  map[string]float64
	}
	if json.Unmarshal(b, &v) != nil || v.Result != "success" || v.Base != "USD" || v.Rates["USD"] != 1 {
		return errFormat
	}
	d.Rates = map[string]float64{}
	for code, n := range v.Rates {
		if len(code) == 3 && n > 0 {
			d.Rates[code] = n
		}
	}
	return some(len(d.Rates))
}

var tldPattern = regexp.MustCompile(`^(?:[a-z]{2,63}|xn--[a-z0-9-]{1,59})$`)

func readTLDs(b []byte, d *Data) error {
	for _, line := range strings.Fields(strings.ToLower(regexp.MustCompile(`(?m)^#.*$`).ReplaceAllString(string(b), ""))) {
		if !tldPattern.MatchString(line) {
			return errFormat
		}
		d.TLDs = append(d.TLDs, line)
	}
	sort.Strings(d.TLDs)
	if len(d.TLDs) < 500 {
		return errFormat
	}
	return nil
}

func some(n int) error {
	if n == 0 {
		return errFormat
	}
	return nil
}
