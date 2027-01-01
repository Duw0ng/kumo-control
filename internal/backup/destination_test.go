package backup

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
)

func (m *memory) Setting(context.Context, string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.setting, nil
}
func (m *memory) SetSetting(_ context.Context, _ string, v []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.setting = v
	return nil
}
func (m *memory) SetOffsite(_ context.Context, id, d, name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.list {
		if m.list[i].ID == id {
			m.list[i].OffsiteDest, m.list[i].OffsiteName = d, name
		}
	}
	return nil
}

func made(t *testing.T, s *Service, m *memory) model.Backup {
	t.Helper()
	b, e := s.Start("admin", "srv", "shop-db", nil)
	if e != nil {
		t.Fatal(e)
	}
	s.wg.Wait()
	list, _ := m.Backups(t.Context())
	if list[0].ID != b.ID || list[0].Status != model.BackupOK {
		t.Fatalf("%+v", list[0])
	}
	return list[0]
}

func TestSecondFolder(t *testing.T) {
	s, m, _ := fixture(t)
	ctx := t.Context()
	b := made(t, s, m)
	if s.sendNext(time.Now()) {
		t.Fatal("sent without a destination")
	}
	other := t.TempDir()
	for _, d := range []Destination{{Kind: "ftp"}, {Kind: DestinationFolder, Folder: "relative"}, {Kind: DestinationFolder, Folder: other + "/no"}, {Kind: DestinationFolder, Folder: s.Dir}} {
		if s.SetDestination(ctx, &d) == nil {
			t.Error("accepted", d)
		}
	}
	if e := s.SetDestination(ctx, &Destination{Kind: DestinationFolder, Folder: other}); e != nil {
		t.Fatal(e)
	}
	if bytes.Contains(m.setting, []byte(other)) {
		t.Fatal("stored in the clear")
	}
	// While Kumo is being replaced nothing starts, and what started holds the
	// door until the result is written.
	closed, inside := true, 0
	s.Enter = func() bool {
		if closed {
			return false
		}
		inside++
		return true
	}
	s.Leave = func() {
		if list, _ := m.Backups(t.Context()); list[0].OffsiteDest == "" {
			t.Error("the door was released before the last writing")
		}
		inside--
	}
	if s.sendNext(time.Now()) || s.reserve() {
		t.Fatal("started during the maintenance")
	}
	closed = false
	if !s.sendNext(time.Now()) || s.sendNext(time.Now()) {
		t.Fatal("it must be sent once")
	}
	if inside != 0 {
		t.Fatal("somebody never left", inside)
	}
	s.Enter, s.Leave = nil, nil
	list, _ := m.Backups(ctx)
	b = list[0]
	if _, e := s.Mark(ctx, list); e != nil || !list[0].Offsite {
		t.Fatal("not marked")
	}
	there := filepath.Join(other, b.OffsiteName)
	one, _ := os.ReadFile(there)
	path, _ := s.path(b.ID)
	two, _ := os.ReadFile(path)
	if len(one) == 0 || !bytes.Equal(one, two) || !strings.HasPrefix(b.OffsiteName, "shop-db_") {
		t.Fatal("different files", b.OffsiteName)
	}
	// The first file is lost: the copy still opens.
	os.Remove(path)
	_, in, e := s.Open(ctx, b.ID)
	if e != nil {
		t.Fatal(e)
	}
	if raw, e := io.ReadAll(in); e != nil || len(raw) == 0 {
		t.Fatal(e)
	}
	in.Close()
	// The disk is not connected: nothing is deleted halfway, and it is told.
	os.Rename(filepath.Join(other, marker), filepath.Join(other, "away"))
	if e = s.Delete(ctx, b.ID); !errors.Is(e, ErrOffsiteGone) {
		t.Fatal(e)
	}
	c := made(t, s, m)
	now := time.Now()
	if s.sendNext(now) || s.Sending().Error != "offsite_gone" || len(m.alerts) != 1 || m.alerts[0].Kind != model.AlertOffsite {
		t.Fatal(s.Sending(), m.alerts)
	}
	os.Rename(filepath.Join(other, "away"), filepath.Join(other, marker))
	if s.sendNext(now.Add(time.Minute)) {
		t.Fatal("it did not wait")
	}
	if !s.sendNext(now.Add(16*time.Minute)) || len(m.alerts) != 0 || s.Sending().Error != "" {
		t.Fatal("not recovered", m.alerts)
	}
	if e = s.Delete(ctx, b.ID); e != nil {
		t.Fatal(e)
	}
	if _, e = os.Stat(there); e == nil {
		t.Fatal("the other file stayed")
	}
	// Without a destination, deleting leaves what was sent.
	if e = s.SetDestination(ctx, nil); e != nil {
		t.Fatal(e)
	}
	if e = s.Delete(ctx, c.ID); e != nil {
		t.Fatal(e)
	}
	left, _ := filepath.Glob(filepath.Join(other, "*.kumobak"))
	if len(left) != 1 {
		t.Fatal(left)
	}
}

func TestDestinationRules(t *testing.T) {
	good := Destination{Kind: DestinationS3, Endpoint: "https://x.r2.cloudflarestorage.com/", Bucket: "copias", Prefix: "/kumo", AccessKey: "AKIA", SecretKey: "se/cre+t"}
	c, e := good.clean()
	if e != nil || c.Prefix != "kumo/" || c.Region != "auto" || c.Endpoint != "https://x.r2.cloudflarestorage.com" {
		t.Fatal(c, e)
	}
	for name, change := range map[string]func(*Destination){
		"public http": func(d *Destination) { d.Endpoint = "http://example.com" },
		"path":        func(d *Destination) { d.Endpoint = "https://example.com/x" },
		"credentials": func(d *Destination) { d.Endpoint = "https://a:b@example.com" },
		"bucket":      func(d *Destination) { d.Bucket = "../x" },
		"prefix":      func(d *Destination) { d.Prefix = "../x" },
		"key":         func(d *Destination) { d.AccessKey = "a\nb" },
		"no secret":   func(d *Destination) { d.SecretKey = "" },
	} {
		d := good
		change(&d)
		if _, e := d.clean(); !errors.Is(e, ErrDestination) {
			t.Error(name, e)
		}
	}
	rotated := c
	rotated.SecretKey = "other"
	if rotated.Label() != c.Label() || (Destination{Kind: "s3", Endpoint: c.Endpoint, Bucket: "b"}).Label() == c.Label() {
		t.Error("label")
	}
}

// The example of the documentation of AWS, with its published signature.
func TestSignature(t *testing.T) {
	b := newBucket(Destination{Endpoint: "https://examplebucket.s3.amazonaws.com", Region: "us-east-1", AccessKey: "AKIAIOSFODNN7EXAMPLE", SecretKey: "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY"})
	b.now = func() time.Time { return time.Date(2013, 5, 24, 0, 0, 0, 0, time.UTC) }
	r, _ := http.NewRequest("GET", "https://examplebucket.s3.amazonaws.com/", nil)
	b.sign(r, url.Values{"max-keys": {"2"}, "prefix": {"J"}}, digest(nil))
	if got := r.Header.Get("Authorization"); !strings.HasSuffix(got, "Signature=34b48302e7b5fa45bde8084f4b7868a86f0a534bc59db6670ed5711ef69dc6f7") {
		t.Error(got)
	}
}

// cloud keeps objects in memory and fails when told.
type cloud struct {
	mu      sync.Mutex
	objects map[string][]byte
	parts   map[string]map[int][]byte
	fail    func(*http.Request) int
	aborted int
}

func (c *cloud) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.fail != nil {
		if code := c.fail(r); code != 0 {
			w.WriteHeader(code)
			return
		}
	}
	if digest(body) != r.Header.Get("X-Amz-Content-Sha256") || !strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 Credential=ak1/") {
		w.WriteHeader(403)
		return
	}
	q, name := r.URL.Query(), r.URL.Path
	id := q.Get("uploadId")
	switch {
	case r.Method == "POST" && q.Has("uploads"):
		c.parts["u+/1"] = map[int][]byte{}
		fmt.Fprint(w, "<InitiateMultipartUploadResult><UploadId>u+/1</UploadId></InitiateMultipartUploadResult>")
	case r.Method == "PUT" && id != "":
		n := 0
		fmt.Sscan(q.Get("partNumber"), &n)
		c.parts[id][n] = body
		w.Header().Set("ETag", fmt.Sprintf(`"%d"`, n))
	case r.Method == "POST":
		var done struct {
			Part []struct {
				PartNumber int
				ETag       string
			}
		}
		if xml.Unmarshal(body, &done) != nil || len(done.Part) != len(c.parts[id]) {
			fmt.Fprint(w, "<Error><Code>InvalidPart</Code></Error>")
			return
		}
		sort.Slice(done.Part, func(i, j int) bool { return done.Part[i].PartNumber < done.Part[j].PartNumber })
		for _, p := range done.Part {
			c.objects[name] = append(c.objects[name], c.parts[id][p.PartNumber]...)
		}
		fmt.Fprint(w, "<CompleteMultipartUploadResult/>")
	case r.Method == "DELETE" && id != "":
		c.aborted++
		w.WriteHeader(204)
	case r.Method == "DELETE":
		delete(c.objects, name)
		w.WriteHeader(204)
	case r.Method == "PUT":
		c.objects[name] = body
	default:
		o, ok := c.objects[name]
		if !ok {
			w.WriteHeader(404)
			return
		}
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(o))
	}
}

func TestBucket(t *testing.T) {
	c := &cloud{objects: map[string][]byte{}, parts: map[string]map[int][]byte{}}
	server := httptest.NewServer(c)
	defer server.Close()
	d := Destination{Kind: DestinationS3, Endpoint: server.URL, Bucket: "copias", Prefix: "kumo", AccessKey: "ak1", SecretKey: "secret"}
	s, m, _ := fixture(t)
	if e := s.SetDestination(t.Context(), &d); e != nil {
		t.Fatal(e)
	}
	if len(c.objects) != 0 {
		t.Fatal("the test file stayed")
	}
	b := made(t, s, m)
	if !s.sendNext(time.Now()) {
		t.Fatal(s.Sending())
	}
	path, _ := s.path(b.ID)
	os.Remove(path)
	_, in, e := s.Open(t.Context(), b.ID)
	if e != nil {
		t.Fatal(e)
	}
	in.Close()
	// Same account and address: the secret need not be typed again.
	again := d
	again.SecretKey, again.Prefix = "", "otro"
	if e = s.SetDestination(t.Context(), &again); e != nil {
		t.Fatal(e)
	}
	elsewhere := d
	elsewhere.SecretKey, elsewhere.Endpoint = "", "http://127.0.0.1:1"
	if e = s.SetDestination(t.Context(), &elsewhere); !errors.Is(e, ErrDestination) {
		t.Fatal("the secret would have gone elsewhere", e)
	}

	full, _ := d.clean()
	k := newBucket(full)
	k.part, k.wait = 1000, time.Millisecond
	data := bytes.Repeat([]byte("0123456789"), 1234)
	failures := 0
	c.fail = func(r *http.Request) int {
		if r.URL.Query().Get("partNumber") == "4" && failures < 2 {
			failures++
			return 503
		}
		return 0
	}
	var sent int64
	if e = k.Put(t.Context(), "big", bytes.NewReader(data), int64(len(data)), func(n int64) { sent += n }); e != nil || sent != int64(len(data)) || failures != 2 {
		t.Fatal(e, sent, failures)
	}
	if !bytes.Equal(c.objects["/copias/kumo/big"], data) {
		t.Fatal("joined wrong")
	}
	c.fail = func(r *http.Request) int {
		if r.URL.Query().Get("partNumber") == "4" {
			return 403
		}
		return 0
	}
	if e = k.Put(t.Context(), "bad", bytes.NewReader(data), int64(len(data)), func(int64) {}); !errors.Is(e, ErrOffsiteLogin) || c.aborted != 1 {
		t.Fatal(e, c.aborted)
	}
	c.fail = nil
	if _, e = k.Get(t.Context(), "none"); !errors.Is(e, ErrOffsiteGone) {
		t.Fatal(e)
	}
}
