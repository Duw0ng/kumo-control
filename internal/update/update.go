// Package update finds, checks and downloads new versions of Kumo.
//
// GitHub only stores them. What makes a version acceptable is a signature that
// the maintainer makes outside GitHub: Kumo holds the keys of every server, so
// whoever took the account must not be able to send it a program.
package update

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	Repository    = "Duw0ng/kumo-control"
	ManifestName  = "manifest.json"
	SignatureName = "manifest.json.sig"

	// officialKey checks the versions of Repository. KUMO_UPDATE_KEY replaces
	// it, for instance in a fork.
	officialKey = "ofhdKHkg9JW6L7yJURBuJ0MVBBJn4q2e0Fs6llA2Cro="

	defaultAPI = "https://api.github.com"

	signed      = "kumo-release-v1\n" // the key signs nothing else by mistake
	maxManifest = 256 << 10
	maxFile     = 200 << 20
)

var (
	ErrKey       = errors.New("invalid update key")
	ErrPlace     = errors.New("the files are in a place that is not GitHub")
	ErrReach     = errors.New("could not reach the page of versions")
	ErrBusy      = errors.New("GitHub asks to wait before looking again")
	ErrSignature = errors.New("the version is not signed by the maintainer")
	ErrFile      = errors.New("a downloaded file is not the signed one")
	ErrDisk      = errors.New("could not store the new version")
	ErrGone      = errors.New("that version is not published any more")
	ErrMissing   = errors.New("the version has no files for this computer")

	versionText = regexp.MustCompile(`^[0-9]{1,4}\.[0-9]{1,4}\.[0-9]{1,4}(-(alpha|beta|rc)\.[0-9]{1,4})?$`)
	fileText    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,80}$`)
	digits      = regexp.MustCompile(`[0-9]+`)
)

type File struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

// Manifest is what the signature covers: with it, every file is known.
type Manifest struct {
	Version string    `json:"version"`
	Commit  string    `json:"commit,omitempty"` // of the code, when it was built from a clean copy
	At      time.Time `json:"at"`
	Notes   string    `json:"notes,omitempty"`
	Files   []File    `json:"files"`
}

// Release is a version that passed every check.
type Release struct {
	Manifest
	Page string
	Sum  string // SHA-256 of the manifest: two with the same one are the same version
	urls map[string]string
}

func ValidVersion(v string) bool { return versionText.MatchString(v) }

// Newer compares two versions. A final one comes after its tests, and alpha,
// beta and rc go in that order.
func Newer(a, b string) bool {
	number := func(s string) (out []int) {
		stage := 9
		for i, x := range []string{"-alpha", "-beta", "-rc"} {
			if strings.Contains(s, x) {
				stage = i
			}
		}
		for i, x := range digits.FindAllString(s, 4) {
			n, _ := strconv.Atoi(x)
			if i == 3 {
				out = append(out, stage)
			}
			out = append(out, n)
		}
		if len(out) == 3 {
			out = append(out, stage)
		}
		return
	}
	return slices.Compare(number(a), number(b)) > 0
}

func ParseKey(text string) (ed25519.PublicKey, error) {
	raw, e := base64.StdEncoding.DecodeString(strings.TrimSpace(text))
	if e != nil || len(raw) != ed25519.PublicKeySize {
		return nil, ErrKey
	}
	return raw, nil
}

// Open checks the signature first and reads the manifest after.
func Open(key ed25519.PublicKey, manifest, signature []byte) (Manifest, error) {
	var m Manifest
	sig, e := base64.StdEncoding.DecodeString(strings.TrimSpace(string(signature)))
	if e != nil || len(key) != ed25519.PublicKeySize || !ed25519.Verify(key, append([]byte(signed), manifest...), sig) {
		return m, ErrSignature
	}
	return Read(manifest)
}

// Read understands a manifest that nobody vouches for yet.
func Read(manifest []byte) (Manifest, error) {
	var m Manifest
	if json.Unmarshal(manifest, &m) != nil || !ValidVersion(m.Version) || len(m.Files) == 0 || len(m.Files) > 40 {
		return m, ErrFile
	}
	seen := map[string]bool{}
	for _, f := range m.Files {
		if seen[f.Name] {
			return m, ErrFile
		}
		seen[f.Name] = true
		if sum, e := hex.DecodeString(f.SHA256); e != nil || len(sum) != 32 || !fileText.MatchString(f.Name) || f.Size <= 0 || f.Size > maxFile {
			return m, ErrFile
		}
	}
	return m, nil
}

// Describe makes the manifest of a folder with the files of a version.
func Describe(dir, version, commit, notes string, at time.Time) ([]byte, error) {
	if !ValidVersion(version) {
		return nil, errors.New("invalid version")
	}
	if commit != "" && !regexp.MustCompile(`^[0-9a-f]{40}$`).MatchString(commit) {
		return nil, errors.New("invalid commit")
	}
	m := Manifest{Version: version, Commit: commit, At: at.UTC().Truncate(time.Second), Notes: notes}
	list, e := os.ReadDir(dir)
	if e != nil {
		return nil, e
	}
	for _, x := range list {
		if !x.Type().IsRegular() || x.Name() == ManifestName || x.Name() == SignatureName {
			continue
		}
		f, e := os.Open(filepath.Join(dir, x.Name()))
		if e != nil {
			return nil, e
		}
		sum := sha256.New()
		n, e := io.Copy(sum, f)
		f.Close()
		if e != nil {
			return nil, e
		}
		m.Files = append(m.Files, File{x.Name(), n, hex.EncodeToString(sum.Sum(nil))})
	}
	raw, e := json.MarshalIndent(m, "", "  ")
	if e == nil {
		_, e = Read(raw)
	}
	return append(raw, '\n'), e
}

// Source is where the versions are.
type Source struct {
	API  string // tests and mirrors; empty: GitHub
	Repo string
	Key  ed25519.PublicKey // nil: nothing can be accepted
	HTTP *http.Client
}

func NewSource(api, repo, key string) (Source, error) {
	s := Source{API: strings.TrimRight(api, "/"), Repo: repo}
	if s.API == "" {
		s.API = defaultAPI
	}
	if s.Repo == "" {
		s.Repo = Repository
	}
	if !regexp.MustCompile(`^[A-Za-z0-9_.-]{1,60}/[A-Za-z0-9_.-]{1,100}$`).MatchString(s.Repo) {
		return s, errors.New("invalid KUMO_UPDATE_REPO")
	}
	if u, e := url.Parse(s.API); e != nil || u.Host == "" || u.Scheme != "https" && u.Hostname() != "127.0.0.1" && u.Hostname() != "localhost" {
		return s, errors.New("invalid KUMO_UPDATE_API")
	}
	s.HTTP = &http.Client{Timeout: 30 * time.Minute, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) >= 5 || !s.allowed(r.URL) {
			return ErrPlace
		}
		return nil
	}}
	if key == "" {
		key = officialKey
	}
	if key == "" {
		return s, nil
	}
	k, e := ParseKey(key)
	s.Key = k
	return s, e
}

// allowed: GitHub answers with the addresses of the files, and sends from one
// to another. Whatever it says, Kumo does not ask inside the network where it
// lives. A mirror can only send to itself.
func (s Source) allowed(u *url.URL) bool {
	if u.User != nil {
		return false
	}
	if s.API != defaultAPI {
		own, e := url.Parse(s.API)
		return e == nil && u.Scheme == own.Scheme && u.Host == own.Host
	}
	return u.Scheme == "https" && (u.Host == "api.github.com" || u.Host == "github.com" || strings.HasSuffix(u.Host, ".githubusercontent.com"))
}

type listed struct {
	Tag    string `json:"tag_name"`
	Draft  bool   `json:"draft"`
	Page   string `json:"html_url"`
	Assets []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
	} `json:"assets"`
}

func (s Source) get(ctx context.Context, address string) (*http.Response, error) {
	r, e := http.NewRequestWithContext(ctx, "GET", address, nil)
	if e != nil {
		return nil, ErrReach
	}
	if !s.allowed(r.URL) {
		return nil, ErrPlace
	}
	r.Header.Set("User-Agent", "kumo-control")
	if strings.HasPrefix(address, s.API) {
		r.Header.Set("Accept", "application/vnd.github+json")
	}
	a, e := s.HTTP.Do(r)
	if errors.Is(e, ErrPlace) {
		return nil, ErrPlace
	}
	if e != nil {
		return nil, ErrReach
	}
	if a.StatusCode == 403 || a.StatusCode == 429 {
		a.Body.Close()
		return nil, ErrBusy
	}
	if a.StatusCode != 200 {
		a.Body.Close()
		return nil, ErrReach
	}
	return a, nil
}

func (s Source) small(ctx context.Context, address string, limit int64) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	a, e := s.get(ctx, address)
	if e != nil {
		return nil, e
	}
	defer a.Body.Close()
	b, e := io.ReadAll(io.LimitReader(a.Body, limit+1))
	if e != nil || int64(len(b)) > limit {
		return nil, ErrReach
	}
	return b, nil
}

// list gives the published versions, newest first.
func (s Source) list(ctx context.Context) ([]Release, error) {
	raw, e := s.small(ctx, s.API+"/repos/"+s.Repo+"/releases?per_page=20", 8<<20)
	if e != nil {
		return nil, e
	}
	var all []listed
	if json.Unmarshal(raw, &all) != nil {
		return nil, ErrReach
	}
	out := []Release{}
	for _, x := range all {
		v := strings.TrimPrefix(x.Tag, "v")
		if x.Draft || !ValidVersion(v) {
			continue
		}
		r := Release{Manifest: Manifest{Version: v}, Page: x.Page, urls: map[string]string{}}
		for _, a := range x.Assets {
			r.urls[a.Name] = a.URL
		}
		out = append(out, r)
	}
	slices.SortFunc(out, func(a, b Release) int {
		if Newer(a.Version, b.Version) {
			return -1
		}
		return 1
	})
	return out, nil
}

// Latest is the newest version after current with a good signature, or nil. One
// that is not signed yet is as if it did not exist; one with a wrong signature
// is an error, because somebody tried.
func (s Source) Latest(ctx context.Context, current string) (*Release, error) {
	if s.Key == nil {
		return nil, ErrKey
	}
	list, e := s.list(ctx)
	if e != nil {
		return nil, e
	}
	for _, r := range list {
		if !Newer(r.Version, current) {
			return nil, nil
		}
		if !r.signed() {
			continue
		}
		if e := s.open(ctx, &r); e != nil {
			return nil, e
		}
		return &r, nil
	}
	return nil, nil
}

// Still confirms, right before installing it, that a version was not taken back
// nor changed.
func (s Source) Still(ctx context.Context, r Release) error {
	list, e := s.list(ctx)
	if e != nil {
		return e
	}
	for _, now := range list {
		if now.Version == r.Version && now.signed() {
			if e := s.open(ctx, &now); e != nil {
				return e
			}
			if now.Sum == r.Sum {
				return nil
			}
		}
	}
	return ErrGone
}

func (r Release) signed() bool { return r.urls[ManifestName] != "" && r.urls[SignatureName] != "" }

// open reads what the version says of itself and who signs it.
func (s Source) open(ctx context.Context, r *Release) error {
	manifest, e := s.small(ctx, r.urls[ManifestName], maxManifest)
	if e != nil {
		return e
	}
	signature, e := s.small(ctx, r.urls[SignatureName], 1024)
	if e != nil {
		return e
	}
	m, e := Open(s.Key, manifest, signature)
	if e != nil {
		return e
	}
	if m.Version != r.Version { // an old signed one under a new name
		return ErrSignature
	}
	sum := sha256.Sum256(manifest)
	r.Manifest, r.Sum = m, hex.EncodeToString(sum[:])
	return nil
}

// Check reads a file that was already downloaded: it must be the signed one.
func (r Release) Check(name, path string) error {
	i := slices.IndexFunc(r.Files, func(f File) bool { return f.Name == name })
	if i < 0 {
		return ErrMissing
	}
	f, e := os.Open(path)
	if e != nil {
		return ErrDisk
	}
	defer f.Close()
	sum := sha256.New()
	if n, e := io.Copy(sum, f); e != nil {
		return ErrDisk
	} else if n != r.Files[i].Size || hex.EncodeToString(sum.Sum(nil)) != r.Files[i].SHA256 {
		return ErrFile
	}
	return nil
}

// Has tells whether the version brings all these files.
func (r Release) Has(names ...string) bool {
	for _, n := range names {
		if !slices.ContainsFunc(r.Files, func(f File) bool { return f.Name == n }) || r.urls[n] == "" {
			return false
		}
	}
	return true
}

type meter struct {
	n    int64
	tell func(int64)
}

func (m *meter) Write(p []byte) (int, error) {
	m.n += int64(len(p))
	if m.tell != nil {
		m.tell(m.n)
	}
	return len(p), nil
}

// Download stores one file of the version, and only if it is the signed one.
func (s Source) Download(ctx context.Context, r Release, name, to string, mode os.FileMode, tell func(int64)) error {
	i := slices.IndexFunc(r.Files, func(f File) bool { return f.Name == name })
	if i < 0 || r.urls[name] == "" {
		return ErrMissing
	}
	want := r.Files[i]
	a, e := s.get(ctx, r.urls[name])
	if e != nil {
		return e
	}
	defer a.Body.Close()
	part := to + ".part"
	out, e := os.OpenFile(part, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
	if e != nil {
		return ErrDisk
	}
	defer os.Remove(part)
	defer out.Close()
	sum := sha256.New()
	wrote := &diskWriter{w: out}
	n, e := io.Copy(io.MultiWriter(wrote, sum, &meter{tell: tell}), io.LimitReader(a.Body, want.Size+1))
	switch {
	case wrote.bad:
		return ErrDisk
	case e != nil:
		return ErrReach
	case n != want.Size || hex.EncodeToString(sum.Sum(nil)) != want.SHA256:
		return ErrFile
	}
	if out.Sync() != nil || out.Close() != nil || os.Rename(part, to) != nil {
		return ErrDisk
	}
	return nil
}

type diskWriter struct {
	w   io.Writer
	bad bool
}

func (d *diskWriter) Write(p []byte) (int, error) {
	n, e := d.w.Write(p)
	d.bad = d.bad || e != nil
	return n, e
}

func Code(e error) string {
	for known, code := range map[error]string{ErrKey: "update_key", ErrReach: "update_reach", ErrPlace: "update_place", ErrBusy: "update_wait", ErrSignature: "update_signature", ErrFile: "update_file", ErrDisk: "update_disk", ErrMissing: "update_missing", ErrGone: "update_gone"} {
		if errors.Is(e, known) {
			return code
		}
	}
	return "update_failed"
}
