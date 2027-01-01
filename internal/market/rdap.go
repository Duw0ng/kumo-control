package market

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	Taken   = "taken"
	Free    = "free"    // the registry does not know the name
	Unknown = "unknown" // no public service, or it did not answer
)

type Lookup struct {
	Domain  string `json:"domain"`
	State   string `json:"state"`
	Expires string `json:"expires,omitempty"`
}

var (
	ErrDomain = errors.New("invalid domain name")
	label     = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)
	zone      = regexp.MustCompile(`^[a-z0-9-]+(?:\.[a-z0-9-]+)?$`)
)

const MaxLookups = 12

// Lookup asks each registry through RDAP, the public successor of WHOIS. The
// name being looked up reaches the registry and nobody else.
func (s *Service) Lookup(ctx context.Context, name string, tlds []string) ([]Lookup, error) {
	if !label.MatchString(name) || len(tlds) == 0 || len(tlds) > MaxLookups {
		return nil, ErrDomain
	}
	for _, t := range tlds {
		if len(t) > 80 || !zone.MatchString(t) {
			return nil, ErrDomain
		}
	}
	servers := s.registries(ctx)
	out := make([]Lookup, len(tlds))
	var wg sync.WaitGroup
	for i, t := range tlds {
		out[i] = Lookup{Domain: name + "." + t, State: Unknown}
		base := servers[t[strings.LastIndex(t, ".")+1:]]
		if base == "" {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
			defer cancel()
			b, status, e := s.get(ctx, strings.TrimSuffix(base, "/")+"/domain/"+out[i].Domain)
			if e != nil {
				return
			}
			if status == 404 {
				out[i].State = Free
				return
			}
			var v struct {
				Class  string `json:"objectClassName"`
				Events []struct {
					Action string `json:"eventAction"`
					Date   string `json:"eventDate"`
				}
			}
			if status != 200 || json.Unmarshal(b, &v) != nil || !strings.EqualFold(v.Class, "domain") {
				return
			}
			out[i].State = Taken
			for _, x := range v.Events {
				if at, e := time.Parse(time.RFC3339, x.Date); e == nil && x.Action == "expiration" {
					out[i].Expires = at.UTC().Format("2006-01-02")
				}
			}
		}()
	}
	wg.Wait()
	return out, nil
}

// registries reads IANA's directory of RDAP servers once a day.
func (s *Service) registries(ctx context.Context) map[string]string {
	s.rdapMu.Lock()
	defer s.rdapMu.Unlock()
	if s.rdap != nil && time.Since(s.rdapAt) < 24*time.Hour {
		return s.rdap
	}
	b, status, e := s.get(ctx, s.rdapURL)
	var v struct{ Services [][][]string }
	if e != nil || status != 200 || json.Unmarshal(b, &v) != nil {
		return s.rdap
	}
	list := map[string]string{}
	for _, x := range v.Services {
		if len(x) != 2 {
			continue
		}
		for _, address := range x[1] {
			if u, e := url.Parse(address); e == nil && u.Scheme == "https" && u.Host != "" {
				for _, t := range x[0] {
					list[strings.ToLower(t)] = address
				}
				break
			}
		}
	}
	s.rdap, s.rdapAt = list, time.Now()
	return list
}
