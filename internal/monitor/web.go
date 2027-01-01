package monitor

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
)

// ValidURL accepts plain web addresses without credentials.
func ValidURL(raw string) bool {
	u, e := url.Parse(raw)
	return e == nil && len(raw) <= 500 && (u.Scheme == "https" || u.Scheme == "http") && u.Hostname() != "" && u.User == nil && u.Fragment == ""
}

// Visit requests the address once. Only the outcome is kept, never the content.
func Visit(ctx context.Context, c model.WebCheck, roots *x509.CertPool) model.WebCheck {
	return visit(ctx, c, roots, nil)
}

// VisitAt is Visit with the connection decided by the caller.
func VisitAt(ctx context.Context, address string, dial func(context.Context, string, string) (net.Conn, error), roots *x509.CertPool) model.WebCheck {
	return visit(ctx, model.WebCheck{URL: address}, roots, dial)
}

func visit(ctx context.Context, c model.WebCheck, roots *x509.CertPool, dial func(context.Context, string, string) (net.Conn, error)) model.WebCheck {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	transport := &http.Transport{DisableKeepAlives: true, TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}, Proxy: nil, DialContext: dial}
	client := &http.Client{Transport: transport, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if dial != nil {
			return http.ErrUseLastResponse // another name may live elsewhere
		}
		if len(via) >= 5 || !ValidURL(r.URL.Scheme+"://"+r.URL.Host) {
			return errors.New("too many redirects")
		}
		return nil
	}}
	start := time.Now()
	now := start.UTC()
	c.CheckedAt, c.OK, c.Status, c.Millis, c.Error, c.CertExpires = &now, false, 0, 0, "", nil
	request, e := http.NewRequestWithContext(ctx, http.MethodGet, c.URL, nil)
	if e == nil {
		request.Header.Set("User-Agent", "KumoControl/"+model.Version)
		var response *http.Response
		if response, e = client.Do(request); e == nil {
			response.Body.Close()
			c.Millis, c.Status = int(time.Since(start).Milliseconds()), response.StatusCode
			if response.TLS != nil && len(response.TLS.PeerCertificates) > 0 {
				expires := response.TLS.PeerCertificates[0].NotAfter.UTC()
				c.CertExpires = &expires
			}
			if c.OK = c.Status < 400; !c.OK {
				c.Error = "http"
			}
		}
	}
	if e != nil {
		c.Error = reason(e)
	}
	if c.OK {
		c.Failures = 0
	} else {
		c.Failures++
	}
	return c
}

func reason(e error) string {
	var dns *net.DNSError
	var certificate *tls.CertificateVerificationError
	switch {
	case errors.As(e, &dns):
		return "dns"
	case errors.As(e, &certificate):
		return "certificate"
	case errors.Is(e, context.DeadlineExceeded) || os.IsTimeout(e):
		return "timeout"
	}
	return "connection"
}

func webVerdicts(c model.WebCheck, now time.Time) map[key]verdict {
	out := map[key]verdict{}
	down, expiring := key{model.AlertWeb, c.URL}, key{model.AlertCertificate, c.URL}
	if c.OK {
		out[down] = verdict{}
	} else if c.Failures >= checkFailure {
		out[down] = verdict{true, c.Error}
		if c.Status > 0 {
			out[down] = verdict{true, http.StatusText(c.Status)}
		}
	}
	if c.CertExpires != nil {
		if c.CertExpires.Sub(now) < certificate {
			out[expiring] = verdict{true, c.CertExpires.Format("2006-01-02")}
		} else {
			out[expiring] = verdict{}
		}
	}
	return out
}

func (s *Service) watchWeb(ctx context.Context) {
	for ctx.Err() == nil {
		work, cancel := dbContext(ctx)
		list, e := s.Store.Checks(work)
		if s.Store.Ping(work) != nil {
			list = nil
		}
		cancel()
		for _, c := range list {
			if e != nil || ctx.Err() != nil {
				break
			}
			// After a failure look again soon, to confirm or rule it out.
			wait := checkEvery
			if c.Failures > 0 && c.Failures < checkFailure {
				wait = 30 * time.Second
			}
			if c.CheckedAt == nil || time.Since(*c.CheckedAt) >= wait {
				s.Check(ctx, c)
			}
		}
		sleep(ctx, s.look)
	}
}

// Check visits one address, stores the result and updates its alerts.
func (s *Service) Check(ctx context.Context, c model.WebCheck) {
	c = Visit(ctx, c, nil)
	if ctx.Err() != nil {
		return
	}
	work, cancel := dbContext(ctx)
	defer cancel()
	if s.Store.SaveCheck(work, c) != nil {
		return
	}
	if open, e := s.openFor(work, "", c.ID); e == nil {
		s.apply(work, c.URL, model.Alert{CheckID: c.ID}, open, webVerdicts(c, time.Now()))
	}
}
