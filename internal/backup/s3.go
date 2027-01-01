package backup

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

// bucket speaks the small part of S3 that copies need: R2, B2, AWS, MinIO and
// the rest understand it.
type bucket struct {
	Destination
	client *http.Client
	part   int64
	wait   time.Duration // before repeating a request that failed
	now    func() time.Time
}

func newBucket(d Destination) *bucket {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.ResponseHeaderTimeout = 3 * time.Minute
	return &bucket{Destination: d, part: 32 << 20, wait: 2 * time.Second, now: time.Now,
		client: &http.Client{Transport: t, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

func digest(p []byte) string { h := sha256.Sum256(p); return hex.EncodeToString(h[:]) }
func mac(key []byte, text string) []byte {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(text))
	return h.Sum(nil)
}
func escape(s string) string { return strings.ReplaceAll(url.QueryEscape(s), "+", "%20") }

// sign follows AWS Signature Version 4. Bucket and object names only have
// characters that need no escaping.
func (b *bucket) sign(r *http.Request, query url.Values, sum string) {
	at := b.now().UTC()
	stamp, day := at.Format("20060102T150405Z"), at.Format("20060102")
	keys := make([]string, 0, len(query))
	for k := range query {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	pairs := []string{}
	for _, k := range keys {
		pairs = append(pairs, escape(k)+"="+escape(query.Get(k)))
	}
	r.URL.RawQuery = strings.Join(pairs, "&")
	r.Header.Set("X-Amz-Date", stamp)
	r.Header.Set("X-Amz-Content-Sha256", sum)
	const signed = "host;x-amz-content-sha256;x-amz-date"
	request := strings.Join([]string{r.Method, r.URL.EscapedPath(), r.URL.RawQuery,
		"host:" + r.URL.Host, "x-amz-content-sha256:" + sum, "x-amz-date:" + stamp, "", signed, sum}, "\n")
	scope := day + "/" + b.Region + "/s3/aws4_request"
	key := mac(mac(mac(mac([]byte("AWS4"+b.SecretKey), day), b.Region), "s3"), "aws4_request")
	signature := mac(key, "AWS4-HMAC-SHA256\n"+stamp+"\n"+scope+"\n"+digest([]byte(request)))
	r.Header.Set("Authorization", "AWS4-HMAC-SHA256 Credential="+b.AccessKey+"/"+scope+", SignedHeaders="+signed+", Signature="+hex.EncodeToString(signature))
}

func (b *bucket) once(ctx context.Context, method, name string, query url.Values, body []byte, wrap func(io.Reader) io.Reader) (*http.Response, error) {
	var in io.Reader
	if body != nil {
		in = bytes.NewReader(body)
		if wrap != nil {
			in = wrap(in)
		}
	}
	r, e := http.NewRequestWithContext(ctx, method, strings.TrimRight(b.Endpoint, "/")+"/"+b.Bucket+"/"+b.Prefix+name, in)
	if e != nil {
		return nil, ErrDestination
	}
	r.ContentLength = int64(len(body))
	b.sign(r, query, digest(body))
	answer, e := b.client.Do(r)
	if e != nil {
		return nil, ErrOffsite
	}
	switch {
	case answer.StatusCode < 300:
		return answer, nil
	case answer.StatusCode == 401 || answer.StatusCode == 403:
		e = ErrOffsiteLogin
	case answer.StatusCode == 404:
		e = ErrOffsiteGone
	case answer.StatusCode == 429 || answer.StatusCode >= 500:
		e = ErrOffsite
	default:
		e = errRefused
	}
	io.CopyN(io.Discard, answer.Body, 4096)
	answer.Body.Close()
	return nil, e
}

var errRefused = fmt.Errorf("%w: refused", ErrOffsite)

// do repeats what a bad connection broke; a clear refusal is final.
func (b *bucket) do(ctx context.Context, method, name string, query url.Values, body []byte, sent func(int64)) (*http.Response, error) {
	for try := 0; ; try++ {
		var passed int64
		wrap := func(in io.Reader) io.Reader {
			if sent == nil {
				return in
			}
			return &progress{in, func(n int64) { passed += n; sent(n) }}
		}
		r, e := b.once(ctx, method, name, query, body, wrap)
		if e == nil || !errors.Is(e, ErrOffsite) || errors.Is(e, errRefused) || try == 4 || ctx.Err() != nil {
			return r, e
		}
		if sent != nil {
			sent(-passed)
		}
		select {
		case <-ctx.Done():
			return nil, ErrOffsite
		case <-time.After(b.wait << try):
		}
	}
}

type progress struct {
	io.Reader
	seen func(int64)
}

func (p *progress) Read(b []byte) (int, error) {
	n, e := p.Reader.Read(b)
	p.seen(int64(n))
	return n, e
}

func (b *bucket) small(ctx context.Context, method, name string, query url.Values, body []byte, out any) error {
	r, e := b.do(ctx, method, name, query, body, nil)
	if e != nil {
		return e
	}
	defer r.Body.Close()
	raw, e := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if e != nil {
		return ErrOffsite
	}
	// Joining the parts can fail after a first line that said it went well.
	if bytes.Contains(raw, []byte("<Error>")) {
		return errRefused
	}
	if out != nil && xml.Unmarshal(raw, out) != nil {
		return errRefused
	}
	return nil
}

func (b *bucket) Put(ctx context.Context, name string, in io.ReaderAt, size int64, sent func(int64)) error {
	part := max(b.part, size/9000+1) // 10000 parts at most
	if size <= part {
		body := make([]byte, size)
		if _, e := io.ReadFull(io.NewSectionReader(in, 0, size), body); e != nil {
			return ErrDisk
		}
		r, e := b.do(ctx, http.MethodPut, name, nil, body, sent)
		if e != nil {
			return e
		}
		r.Body.Close()
		return b.has(ctx, name, size)
	}
	var started struct{ UploadId string }
	if e := b.small(ctx, http.MethodPost, name, url.Values{"uploads": {""}}, []byte{}, &started); e != nil {
		return e
	}
	id := url.Values{"uploadId": {started.UploadId}}
	e := b.parts(ctx, name, started.UploadId, in, size, part, sent)
	if e != nil {
		// What was already there costs money until it is discarded.
		clean, stop := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
		defer stop()
		b.small(clean, http.MethodDelete, name, id, nil, nil)
		return e
	}
	return b.has(ctx, name, size)
}

func (b *bucket) parts(ctx context.Context, name, id string, in io.ReaderAt, size, part int64, sent func(int64)) error {
	type done struct {
		PartNumber int
		ETag       string
	}
	var all struct {
		XMLName xml.Name `xml:"CompleteMultipartUpload"`
		Part    []done
	}
	buffer := make([]byte, part)
	for at := int64(0); at < size; at += part {
		body := buffer[:min(part, size-at)]
		if _, e := io.ReadFull(io.NewSectionReader(in, at, int64(len(body))), body); e != nil {
			return ErrDisk
		}
		n := len(all.Part) + 1
		r, e := b.do(ctx, http.MethodPut, name, url.Values{"partNumber": {fmt.Sprint(n)}, "uploadId": {id}}, body, sent)
		if e != nil {
			return e
		}
		r.Body.Close()
		all.Part = append(all.Part, done{n, r.Header.Get("ETag")})
	}
	raw, e := xml.Marshal(all)
	if e != nil {
		return ErrOffsite
	}
	return b.small(ctx, http.MethodPost, name, url.Values{"uploadId": {id}}, raw, nil)
}

// has confirms the size. The content was already checked by the other side,
// which refuses a request whose signed digest does not match.
func (b *bucket) has(ctx context.Context, name string, size int64) error {
	r, e := b.do(ctx, http.MethodHead, name, nil, nil, nil)
	if e != nil {
		return e
	}
	r.Body.Close()
	if r.ContentLength != size {
		return ErrVerify
	}
	return nil
}

func (b *bucket) Get(ctx context.Context, name string) (io.ReadCloser, error) {
	r, e := b.do(ctx, http.MethodGet, name, nil, nil, nil)
	if e != nil {
		return nil, e
	}
	return r.Body, nil
}

func (b *bucket) Delete(ctx context.Context, name string) error {
	if e := b.small(ctx, http.MethodDelete, name, nil, nil, nil); !errors.Is(e, ErrOffsiteGone) {
		return e
	}
	return nil
}
