package remote

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"sync"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
)

var certificateRoots *x509.CertPool // tests only; nil: those of the system

// Certificates asks the server itself which certificate it shows for each of
// its sites, so it does not matter where the names point.
func (SSH) Certificates(ctx context.Context, s model.Server, key []byte) ([]model.SiteCertificate, error) {
	c, e := connect(ctx, s, key)
	if e != nil {
		return nil, e
	}
	defer c.Close()
	p, e := detectProxy(ctx, c)
	if e != nil {
		return nil, e
	}
	sites := []string{}
	for _, x := range p.Sites {
		sites = append(sites, x.Host)
	}
	for _, host := range p.Others { // the ones that Kumo did not publish
		if ValidSiteHost(host) {
			sites = append(sites, host)
		}
	}
	sites = sites[:min(len(sites), 100)]
	out := make([]model.SiteCertificate, len(sites))
	slots := make(chan struct{}, 6)
	var all sync.WaitGroup
	for i, host := range sites {
		all.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			out[i] = c.certificate(ctx, host)
		})
	}
	all.Wait()
	return out, nil
}

func (c *connection) certificate(ctx context.Context, host string) model.SiteCertificate {
	out := model.SiteCertificate{Host: host, Error: "none"}
	ctx, stop := context.WithTimeout(ctx, 8*time.Second)
	defer stop()
	raw, e := c.client.DialContext(ctx, "tcp", "127.0.0.1:443")
	if e != nil {
		return out
	}
	defer raw.Close()
	defer context.AfterFunc(ctx, func() { raw.Close() })()
	// It is only looked at, never trusted: what is wrong with it is the answer.
	t := tls.Client(raw, &tls.Config{ServerName: host, InsecureSkipVerify: true})
	if t.HandshakeContext(ctx) != nil || len(t.ConnectionState().PeerCertificates) == 0 {
		return out
	}
	return describeCertificate(host, t.ConnectionState().PeerCertificates, time.Now())
}

func describeCertificate(host string, chain []*x509.Certificate, now time.Time) model.SiteCertificate {
	leaf := chain[0]
	from, to := leaf.NotBefore.UTC(), leaf.NotAfter.UTC()
	out := model.SiteCertificate{Host: host, From: &from, Expires: &to}
	if len(leaf.Issuer.Organization) > 0 {
		out.Issuer = cleanReason(leaf.Issuer.Organization[0])
	} else {
		out.Issuer = cleanReason(leaf.Issuer.CommonName)
	}
	middle := x509.NewCertPool()
	for _, x := range chain[1:] {
		middle.AddCert(x)
	}
	_, e := leaf.Verify(x509.VerifyOptions{DNSName: host, Intermediates: middle, Roots: certificateRoots, CurrentTime: now})
	var name x509.HostnameError
	switch {
	case e == nil:
	case now.After(to):
		out.Error = "expired"
	case errors.As(e, &name):
		out.Error = "name"
	default:
		out.Error = "unknown"
	}
	return out
}
