// Package oracle opens ports in the network of Oracle Cloud, next to the
// firewall of the server itself. It speaks a few requests of the Core Services
// API instead of carrying the whole SDK.
package oracle

import (
	"bytes"
	"context"
	"crypto"
	"crypto/md5"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

var (
	ErrConfig   = errors.New("incomplete configuration")
	ErrKey      = errors.New("not a private key without passphrase")
	ErrPair     = errors.New("the key does not belong to that configuration")
	ErrLogin    = errors.New("Oracle refused the key")
	ErrDenied   = errors.New("Oracle did not find it or the user lacks a permission")
	ErrBusy     = errors.New("Oracle asks to wait")
	ErrChanged  = errors.New("it changed meanwhile")
	ErrOffline  = errors.New("Oracle did not answer")
	ErrRejected = errors.New("Oracle refused the change")

	ocid        = regexp.MustCompile(`^ocid1\.[a-z0-9]+\.[a-z0-9]+\.[a-z0-9-]*\.[A-Za-z0-9._-]{10,200}$`)
	region      = regexp.MustCompile(`^[a-z]{2,4}-[a-z]{3,20}-[0-9]$`)
	fingerprint = regexp.MustCompile(`^[0-9a-f]{2}(:[0-9a-f]{2}){15}$`)

	// base is the address of the service; only a test build changes it.
	base = "https://iaas.%s.oraclecloud.com"
)

// Account is one user of a tenancy, with its own key.
type Account struct {
	Tenancy     string `json:"tenancy"`
	User        string `json:"user"`
	Fingerprint string `json:"fingerprint"`
	Region      string `json:"region"`
	Key         string `json:"key"`
}

// Parse reads the text that the console shows after adding a key, and the file
// of the key.
func Parse(config, key string) (Account, error) {
	a := Account{}
	for _, line := range strings.Split(config, "\n") {
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		if v, _, _ = strings.Cut(v, "#"); true {
			v = strings.TrimSpace(v)
		}
		switch strings.TrimSpace(k) {
		case "user":
			a.User = v
		case "fingerprint":
			a.Fingerprint = strings.ToLower(v)
		case "tenancy":
			a.Tenancy = v
		case "region":
			a.Region = v
		}
	}
	if !ocid.MatchString(a.User) || !strings.HasPrefix(a.User, "ocid1.user.") || !ocid.MatchString(a.Tenancy) || !strings.HasPrefix(a.Tenancy, "ocid1.tenancy.") || !fingerprint.MatchString(a.Fingerprint) || !region.MatchString(a.Region) {
		return a, ErrConfig
	}
	private, e := privateKey(key)
	if e != nil {
		return a, e
	}
	public, e := x509.MarshalPKIXPublicKey(&private.PublicKey)
	if e != nil {
		return a, ErrKey
	}
	sum := md5.Sum(public) // how Oracle names a key; it protects nothing
	pairs := make([]string, len(sum))
	for i, b := range sum {
		pairs[i] = fmt.Sprintf("%02x", b)
	}
	if strings.Join(pairs, ":") != a.Fingerprint {
		return a, ErrPair
	}
	a.Key = string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(private)}))
	return a, nil
}

func privateKey(text string) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(strings.TrimSpace(text)))
	if block == nil || len(text) > 20000 {
		return nil, ErrKey
	}
	if k, e := x509.ParsePKCS1PrivateKey(block.Bytes); e == nil {
		return k, nil
	}
	if k, e := x509.ParsePKCS8PrivateKey(block.Bytes); e == nil {
		if r, ok := k.(*rsa.PrivateKey); ok {
			return r, nil
		}
	}
	return nil, ErrKey
}

type Client struct {
	account Account
	key     *rsa.PrivateKey
	http    *http.Client
	base    string
	wait    time.Duration
	now     func() time.Time
}

func New(a Account) (*Client, error) {
	key, e := privateKey(a.Key)
	if e != nil {
		return nil, e
	}
	address := base
	if strings.Contains(address, "%s") {
		address = fmt.Sprintf(address, a.Region)
	}
	return &Client{account: a, key: key, base: address + "/20160918", wait: time.Second, now: time.Now,
		http: &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

// sign follows version 1 of the signatures of Oracle Cloud Infrastructure.
func (c *Client) sign(r *http.Request, body []byte) error {
	r.Header.Set("Date", c.now().UTC().Format(http.TimeFormat))
	target := strings.ToLower(r.Method) + " " + r.URL.RequestURI()
	names := []string{"date", "(request-target)", "host"}
	lines := []string{"date: " + r.Header.Get("Date"), "(request-target): " + target, "host: " + r.URL.Host}
	if r.Method == http.MethodPost || r.Method == http.MethodPut {
		sum := sha256.Sum256(body)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Content-Sha256", base64.StdEncoding.EncodeToString(sum[:]))
		names = append(names, "content-length", "content-type", "x-content-sha256")
		lines = append(lines, fmt.Sprintf("content-length: %d", len(body)), "content-type: application/json", "x-content-sha256: "+r.Header.Get("X-Content-Sha256"))
	}
	digest := sha256.Sum256([]byte(strings.Join(lines, "\n")))
	signature, e := rsa.SignPKCS1v15(rand.Reader, c.key, crypto.SHA256, digest[:])
	if e != nil {
		return ErrKey
	}
	r.Header.Set("Authorization", fmt.Sprintf(`Signature version="1",headers="%s",keyId="%s/%s/%s",algorithm="rsa-sha256",signature="%s"`,
		strings.Join(names, " "), c.account.Tenancy, c.account.User, c.account.Fingerprint, base64.StdEncoding.EncodeToString(signature)))
	return nil
}

// call sends one request. match, when set, makes the change fail if somebody
// else changed the same thing after it was read.
func (c *Client) call(ctx context.Context, method, path string, query url.Values, in, out any, match string) (http.Header, error) {
	var body []byte
	if in != nil {
		var e error
		if body, e = json.Marshal(in); e != nil {
			return nil, e
		}
	}
	address := c.base + path
	if len(query) > 0 {
		address += "?" + query.Encode()
	}
	r, e := http.NewRequestWithContext(ctx, method, address, bytes.NewReader(body))
	if e != nil {
		return nil, ErrRejected
	}
	if match != "" {
		r.Header.Set("If-Match", match)
	}
	if e = c.sign(r, body); e != nil {
		return nil, e
	}
	answer, e := c.http.Do(r)
	if e != nil {
		return nil, ErrOffline
	}
	defer answer.Body.Close()
	raw, e := io.ReadAll(io.LimitReader(answer.Body, 4<<20))
	if e != nil {
		return nil, ErrOffline
	}
	switch code := answer.StatusCode; {
	case code < 300:
	case code == 401:
		return nil, ErrLogin
	case code == 403 || code == 404: // Oracle does not say which
		return nil, ErrDenied
	case code == 412 || code == 409:
		return nil, ErrChanged
	case code == 429:
		return nil, ErrBusy
	case code >= 500:
		return nil, ErrOffline
	default:
		var said struct{ Message string }
		json.Unmarshal(raw, &said)
		return nil, fmt.Errorf("%w: %.200s", ErrRejected, said.Message)
	}
	if out != nil && json.Unmarshal(raw, out) != nil {
		return nil, ErrOffline
	}
	return answer.Header, nil
}
