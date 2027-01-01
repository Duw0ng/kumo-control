package update

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNewer(t *testing.T) {
	order := []string{"0.1.3", "0.2.0-alpha.9", "0.2.0-alpha.27", "0.2.0-beta.1", "0.2.0-rc.1", "0.2.0", "0.10.0", "1.0.0-rc.1", "1.0.0"}
	for i, a := range order {
		for j, b := range order {
			if Newer(a, b) != (i > j) {
				t.Error(a, b)
			}
		}
	}
	for _, bad := range []string{"", "1", "1.0", "../1.0.0", "1.0.0-x", "1.0.0/2", "v1.0.0"} {
		if ValidVersion(bad) {
			t.Error("accepted", bad)
		}
	}
}

// sign does what desktop/firmar.mjs does.
func sign(key ed25519.PrivateKey, manifest []byte) string {
	return base64.StdEncoding.EncodeToString(ed25519.Sign(key, append([]byte(signed), manifest...))) + "\n"
}

type hub struct {
	*httptest.Server
	files map[string][]byte
	list  []listed
}

func newHub(t *testing.T) *hub {
	h := &hub{files: map[string][]byte{}}
	h.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/repos/") {
			json.NewEncoder(w).Encode(h.list)
			return
		}
		b, ok := h.files[r.URL.Path]
		if !ok {
			w.WriteHeader(404)
			return
		}
		w.Write(b)
	}))
	t.Cleanup(h.Close)
	return h
}
func (h *hub) publish(tag string, files map[string][]byte) {
	x := listed{Tag: tag, Page: h.URL + "/" + tag}
	for n, b := range files {
		h.files["/"+tag+"/"+n] = b
		x.Assets = append(x.Assets, struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		}{n, h.URL + "/" + tag + "/" + n})
	}
	h.list = append(h.list, x)
}

func TestLatest(t *testing.T) {
	public, private, _ := ed25519.GenerateKey(nil)
	_, thief, _ := ed25519.GenerateKey(nil)
	ctx := context.Background()
	make := func(version string, by ed25519.PrivateKey) map[string][]byte {
		dir := t.TempDir()
		os.WriteFile(filepath.Join(dir, "kumo"), []byte("program "+version), 0o600)
		m, e := Describe(dir, version, "", "notes", time.Now())
		if e != nil {
			t.Fatal(e)
		}
		out := map[string][]byte{"kumo": []byte("program " + version), ManifestName: m}
		if by != nil {
			out[SignatureName] = []byte(sign(by, m))
		}
		return out
	}
	h := newHub(t)
	s, e := NewSource(h.URL, "a/b", base64.StdEncoding.EncodeToString(public))
	if e != nil {
		t.Fatal(e)
	}
	if r, e := s.Latest(ctx, "0.2.0-alpha.27"); r != nil || e != nil {
		t.Fatal(r, e)
	}
	h.publish("v0.2.0-alpha.28", make("0.2.0-alpha.28", private))
	h.publish("v0.2.0-alpha.29", make("0.2.0-alpha.29", nil)) // waits for its signature
	h.publish("nightly", make("0.3.0", private))
	r, e := s.Latest(ctx, "0.2.0-alpha.27")
	if e != nil || r == nil || r.Version != "0.2.0-alpha.28" || !r.Has("kumo") || r.Has("other") {
		t.Fatal(r, e)
	}
	if r, e := s.Latest(ctx, "0.2.0-alpha.28"); r != nil || e != nil {
		t.Fatal("offered the same or an older one", r, e)
	}

	if e = s.Still(ctx, *r); e != nil {
		t.Fatal(e)
	}
	published := h.list
	h.list = nil
	if e = s.Still(ctx, *r); !errors.Is(e, ErrGone) {
		t.Fatal("it was taken back", e)
	}
	h.list = published
	other := *r
	other.Sum = strings.Repeat("0", 64)
	if e = s.Still(ctx, other); !errors.Is(e, ErrGone) {
		t.Fatal("it is not the one that was accepted", e)
	}

	to := filepath.Join(t.TempDir(), "kumo")
	if e = s.Download(ctx, *r, "kumo", to, 0o700, nil); e != nil {
		t.Fatal(e)
	}
	if b, _ := os.ReadFile(to); string(b) != "program 0.2.0-alpha.28" {
		t.Fatal(string(b))
	}
	for _, bad := range []string{"program 0.2.0-alpha.2X", "short", "program 0.2.0-alpha.28 and more"} {
		h.files["/v0.2.0-alpha.28/kumo"] = []byte(bad)
		other := filepath.Join(t.TempDir(), "kumo")
		if e = s.Download(ctx, *r, "kumo", other, 0o700, nil); !errors.Is(e, ErrFile) {
			t.Fatal("accepted another file", e)
		}
		if _, e = os.Stat(other); e == nil {
			t.Fatal("left a wrong file")
		}
	}

	h.publish("v0.2.0-alpha.30", make("0.2.0-alpha.30", thief))
	if r, e := s.Latest(ctx, "0.2.0-alpha.27"); r != nil || !errors.Is(e, ErrSignature) {
		t.Fatal("accepted another signature", r, e)
	}
	h.list = nil
	h.publish("v0.2.0-alpha.31", make("0.2.0-alpha.28", private)) // an old signed one with a new name
	if _, e := s.Latest(ctx, "0.2.0-alpha.28"); !errors.Is(e, ErrSignature) {
		t.Fatal("accepted a renamed version", e)
	}
	s.Key = nil
	if _, e := s.Latest(ctx, "0.1.0"); !errors.Is(e, ErrKey) {
		t.Fatal(e)
	}
}

func TestSignatureCoversEverything(t *testing.T) {
	public, private, _ := ed25519.GenerateKey(nil)
	m := []byte(`{"version":"1.0.0","files":[{"name":"kumo","size":1,"sha256":"` + strings.Repeat("a", 64) + `"}]}`)
	if _, e := Open(public, m, []byte(sign(private, m))); e != nil {
		t.Fatal(e)
	}
	if _, e := Open(public, append(m, ' '), []byte(sign(private, m))); !errors.Is(e, ErrSignature) {
		t.Fatal(e)
	}
	// The same key over the bare text, as another program would sign.
	if _, e := Open(public, m, []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(private, m)))); !errors.Is(e, ErrSignature) {
		t.Fatal(e)
	}
	for _, name := range []string{"../kumo", "a/b", `a\b`, "", "C:x"} {
		bad, _ := json.Marshal(Manifest{Version: "1.0.0", Files: []File{{name, 1, strings.Repeat("a", 64)}}})
		if _, e := Read(bad); e == nil {
			t.Error("accepted", name)
		}
	}
}

func TestUnpack(t *testing.T) {
	pack := func(names ...string) string {
		var b bytes.Buffer
		z := gzip.NewWriter(&b)
		w := tar.NewWriter(z)
		for _, n := range names {
			w.WriteHeader(&tar.Header{Name: n, Mode: 0o644, Size: 1, Typeflag: tar.TypeReg})
			w.Write([]byte("x"))
		}
		w.Close()
		z.Close()
		f := filepath.Join(t.TempDir(), "w.tar.gz")
		os.WriteFile(f, b.Bytes(), 0o600)
		return f
	}
	to := filepath.Join(t.TempDir(), "web")
	if e := Unpack(pack("./index.html", "assets/a.js"), to); e != nil {
		t.Fatal(e)
	}
	if _, e := os.Stat(filepath.Join(to, "assets", "a.js")); e != nil {
		t.Fatal(e)
	}
	for _, bad := range [][]string{{"index.html", "../x"}, {"index.html", "/x"}, {"index.html", `a\..\x`}, {"a.js"}} {
		if e := Unpack(pack(bad...), to); !errors.Is(e, ErrFile) {
			t.Error(bad, e)
		}
	}
	if _, e := os.Stat(filepath.Join(to, "index.html")); e != nil {
		t.Fatal("a bad one destroyed the good one")
	}
}

func TestPlaces(t *testing.T) {
	s, _ := NewSource("", "", "")
	for address, want := range map[string]bool{
		"https://github.com/a/b/releases/download/v1/x": true, "https://objects.githubusercontent.com/x?sig=1": true, "https://api.github.com/x": true,
		"http://github.com/x": false, "https://github.com.evil.example/x": false, "https://evilgithubusercontent.com/x": false, "https://169.254.169.254/latest": false,
		"https://user@github.com/x": false, "file:///etc/passwd": false, "https://localhost/x": false,
	} {
		u, _ := url.Parse(address)
		if s.allowed(u) != want {
			t.Error(address)
		}
	}
	reached := false
	inside := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true }))
	defer inside.Close()
	front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, inside.URL, 302) }))
	defer front.Close()
	if s, _ = NewSource(front.URL, "", ""); s.API != front.URL {
		t.Fatal(s.API)
	}
	for _, address := range []string{front.URL + "/x", inside.URL} {
		if _, e := s.get(context.Background(), address); !errors.Is(e, ErrPlace) || reached {
			t.Fatal("went where it should not", address, e)
		}
	}
}

func TestCheck(t *testing.T) {
	p := filepath.Join(t.TempDir(), "x")
	os.WriteFile(p, []byte("AAAA"), 0o600)
	r := Release{Manifest: Manifest{Files: []File{{Name: "x", Size: 4, SHA256: "63c1dd951ffedf6f7fd968ad4efa39b8ed584f162f46e715114ee184f8de9201"}}}}
	if e := r.Check("x", p); e != nil {
		t.Fatal(e)
	}
	os.WriteFile(p, []byte("BBBB"), 0o600)
	if e := r.Check("x", p); !errors.Is(e, ErrFile) {
		t.Fatal("same size, other content", e)
	}
}

func TestOfficialKey(t *testing.T) {
	s, e := NewSource("", "", "")
	if e != nil || len(s.Key) != ed25519.PublicKeySize || s.Repo != Repository || s.API != defaultAPI {
		t.Fatal(s, e)
	}
}
