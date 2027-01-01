package monitor

import (
	"context"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/remote"
	"github.com/Duw0ng/kumo-control/internal/security"
	"github.com/Duw0ng/kumo-control/internal/store"
)

func sample(disk uint64, states ...string) model.LiveSample {
	s := model.LiveSample{Metrics: model.Metrics{Disk: &model.Usage{Used: disk, Total: 100}}, States: []model.ContainerBrief{}}
	for _, v := range states {
		p := strings.Split(v, "|")
		s.States = append(s.States, model.ContainerBrief{ID: p[0], Name: p[0], State: p[1], Status: p[2]})
	}
	return s
}
func never(string) bool { return false }

func TestDiskHysteresis(t *testing.T) {
	tr, k := newTracker(), key{kind: model.AlertDisk}
	for _, c := range []struct {
		used          uint64
		decided, open bool
	}{{89, false, false}, {90, true, true}, {87, false, false}, {84, true, false}} {
		v, ok := tr.observe(sample(c.used), nil, never)[k]
		if ok != c.decided || v.open != c.open {
			t.Fatalf("%d%%: %+v %v", c.used, v, ok)
		}
	}
}

func TestPeaksAreIgnored(t *testing.T) {
	tr, k := newTracker(), key{kind: model.AlertCPU}
	busy, calm := 99.0, 10.0
	for i := range 25 {
		s := model.LiveSample{Metrics: model.Metrics{CPU: &busy}}
		if i == 9 {
			s.Metrics.CPU = &calm
		}
		if got := tr.observe(s, nil, never)[k].open; got != (i >= 19) {
			t.Fatal("sample", i, got)
		}
	}
}

func TestContainerDown(t *testing.T) {
	down := key{model.AlertDown, "db"}
	run := func(onPurpose bool, states ...string) (last map[key]verdict) {
		tr := newTracker()
		for _, s := range states {
			last = tr.observe(sample(1, s), nil, func(string) bool { return onPurpose })
		}
		return last
	}
	up, crash := "db|running|Up 1 hour", "db|exited|Exited (137) 1 minute ago"
	if v := run(false, up, crash, crash)[down]; !v.open || !strings.Contains(v.value, "137") {
		t.Fatal("crash missed", v)
	}
	if run(false, up, crash)[down].open {
		t.Fatal("one sample may be a restart in progress")
	}
	if run(true, up, crash, crash, crash)[down].open {
		t.Fatal("stopped from Kumo")
	}
	if run(false, crash, crash, crash)[down].open {
		t.Fatal("it was already stopped when monitoring began")
	}
	if clean := "db|exited|Exited (0) 1 minute ago"; run(false, up, clean, clean, clean)[down].open {
		t.Fatal("clean exit")
	}
	if v, ok := run(false, up, crash, crash, up)[down]; !ok || v.open {
		t.Fatal("recovery not reported")
	}
	// Removed containers cannot stay in alert; an unanswered Docker decides nothing.
	tr := newTracker()
	if v, ok := tr.observe(sample(1), []key{down}, never)[down]; !ok || v.open {
		t.Fatal("removed container keeps its alert")
	}
	silent := sample(1)
	silent.States = nil
	if _, ok := tr.observe(silent, []key{down}, never)[down]; ok {
		t.Fatal("no answer taken as removal")
	}
}

func TestUnreachableNeedsThreeFailures(t *testing.T) {
	tr, k := newTracker(), key{kind: model.AlertUnreachable}
	tr.failed("x")
	tr.failed("x")
	tr.observe(sample(1), nil, never)
	if tr.failed("x")[k].open || tr.failed("x")[k].open || !tr.failed("ssh_timeout")[k].open {
		t.Fatal("wrong count")
	}
}

func TestVisit(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/ok", func(w http.ResponseWriter, r *http.Request) {})
	mux.HandleFunc("/bad", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(503) })
	mux.HandleFunc("/loop", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/loop", 302) })
	s := httptest.NewTLSServer(mux)
	defer s.Close()
	roots := x509.NewCertPool()
	roots.AddCert(s.Certificate())
	ctx := context.Background()
	ok := Visit(ctx, model.WebCheck{URL: s.URL + "/ok", Failures: 3}, roots)
	if !ok.OK || ok.Status != 200 || ok.CertExpires == nil || ok.Failures != 0 {
		t.Fatalf("%+v", ok)
	}
	if bad := Visit(ctx, model.WebCheck{URL: s.URL + "/bad", Failures: 1}, roots); bad.OK || bad.Error != "http" || bad.Failures != 2 {
		t.Fatalf("%+v", bad)
	}
	if loop := Visit(ctx, model.WebCheck{URL: s.URL + "/loop"}, roots); loop.OK || loop.Error != "connection" {
		t.Fatalf("%+v", loop)
	}
	if untrusted := Visit(ctx, model.WebCheck{URL: s.URL + "/ok"}, nil); untrusted.OK || untrusted.Error != "certificate" {
		t.Fatalf("%+v", untrusted)
	}
	expires := time.Now().Add(5 * 24 * time.Hour)
	v := webVerdicts(model.WebCheck{URL: "u", OK: true, CertExpires: &expires}, time.Now())
	if !v[key{model.AlertCertificate, "u"}].open || v[key{model.AlertWeb, "u"}].open {
		t.Fatal(v)
	}
}

func TestAddresses(t *testing.T) {
	for raw, want := range map[string]bool{"https://a.com/x?y=1": true, "http://10.0.0.1:80": true, "ftp://a.com": false, "https://u:p@a.com": false, "javascript:1": false, "https://": false, "/x": false} {
		if ValidURL(raw) != want {
			t.Error(raw)
		}
	}
	token := strings.Repeat("a", 60)
	for raw, want := range map[string]bool{"https://discord.com/api/webhooks/123456/" + token: true, "http://discord.com/api/webhooks/123456/" + token: false, "https://discord.com.evil.test/api/webhooks/123456/" + token: false, "https://evil.test/?https://discord.com/api/webhooks/123456/" + token: false, "https://discord.com/api/webhooks/123456/" + token + "/../x": false} {
		if ValidDiscord(raw) != want {
			t.Error(raw)
		}
	}
}

type memory struct {
	store.MonitorStore
	mu      sync.Mutex
	server  model.Server
	open    []model.Alert
	samples int
	next    int64
	setting []byte
}

func (m *memory) Ping(context.Context) error                       { return nil }
func (m *memory) Checks(context.Context) ([]model.WebCheck, error) { return nil, nil }
func (m *memory) List(context.Context) ([]model.Server, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.server
	s.EncryptedKey = nil // like the real store
	return []model.Server{s}, nil
}
func (m *memory) Get(context.Context, string) (model.Server, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.server, nil
}
func (m *memory) AddSample(context.Context, string, model.LiveSample) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.samples++
	return nil
}
func (m *memory) OpenAlerts(context.Context) ([]model.Alert, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]model.Alert{}, m.open...), nil
}
func (m *memory) OpenAlert(_ context.Context, a model.Alert) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.next++
	a.ID = m.next
	m.open = append(m.open, a)
	return true, nil
}
func (m *memory) CloseAlert(_ context.Context, id int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	kept := []model.Alert{}
	for _, a := range m.open {
		if a.ID != id {
			kept = append(kept, a)
		}
	}
	m.open = kept
	return nil
}
func (m *memory) StoppedByKumo(context.Context, string, string) (bool, error) { return false, nil }
func (m *memory) PruneMonitor(context.Context, time.Time, time.Time) error    { return nil }
func (m *memory) Setting(context.Context, string) ([]byte, error)             { return m.setting, nil }
func (m *memory) SetSetting(_ context.Context, _ string, v []byte) error      { m.setting = v; return nil }

type watcher struct {
	mu    sync.Mutex
	down  bool
	calls int
}

func (w *watcher) WatchUsage(ctx context.Context, _ model.Server, _ []byte, every time.Duration, emit func(model.LiveSample) error) error {
	for ctx.Err() == nil {
		w.mu.Lock()
		w.calls++
		down := w.down
		w.mu.Unlock()
		if down {
			return remote.ErrUnreachable
		}
		if e := emit(sample(10)); e != nil {
			return e
		}
		sleep(ctx, every)
	}
	return ctx.Err()
}

type rewrite struct{ host string }

func (r rewrite) RoundTrip(q *http.Request) (*http.Response, error) {
	q.URL.Scheme, q.URL.Host = "http", r.host
	return http.DefaultTransport.RoundTrip(q)
}

func TestServiceTellsOnceAndFollowsPermission(t *testing.T) {
	texts := make(chan string, 10)
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		texts <- string(b)
		w.WriteHeader(204)
	}))
	defer hook.Close()
	vault, _ := security.NewVault(base64.StdEncoding.EncodeToString(make([]byte, 32)))
	sealed, _ := vault.Seal("s", []byte("k"))
	db := &memory{server: model.Server{ID: "s", Name: "VM", Monitor: true, EncryptedKey: sealed}}
	n := NewNotifier(db, vault)
	n.Client.Transport = rewrite{strings.TrimPrefix(hook.URL, "http://")}
	secret := "https://discord.com/api/webhooks/123456/" + strings.Repeat("a", 60)
	if e := n.Save(context.Background(), &Discord{URL: secret, Lang: "es"}); e != nil || strings.Contains(string(db.setting), "discord") {
		t.Fatal("webhook not encrypted", e)
	}
	w := &watcher{down: true}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		(&Service{Store: db, Remote: w, Vault: vault, Notifier: n, every: 2 * time.Millisecond, look: 2 * time.Millisecond}).Run(ctx)
		close(done)
	}()
	next := func() string {
		select {
		case s := <-texts:
			return s
		case <-time.After(3 * time.Second):
			t.Fatal("no notification")
			return ""
		}
	}
	if s := next(); !strings.Contains(s, "servidor sin respuesta") || !strings.Contains(s, `"parse":[]`) {
		t.Fatal(s)
	}
	time.Sleep(30 * time.Millisecond)
	w.mu.Lock()
	w.down = false
	w.mu.Unlock()
	if s := next(); !strings.Contains(s, "resuelto") {
		t.Fatal("told more than once, or never solved:", s)
	}
	db.mu.Lock()
	db.server.Monitor = false
	db.mu.Unlock()
	time.Sleep(30 * time.Millisecond)
	w.mu.Lock()
	before := w.calls
	w.mu.Unlock()
	time.Sleep(30 * time.Millisecond)
	w.mu.Lock()
	after := w.calls
	w.mu.Unlock()
	db.mu.Lock()
	stored := db.samples
	db.mu.Unlock()
	if before != after || stored == 0 {
		t.Fatal("kept sampling after being disabled", before, after)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("did not stop")
	}
}

func TestText(t *testing.T) {
	for want, got := range map[string]string{
		"🔴 **VM** — contenedor caído: crafty\\_container (Exited (137))":   Text("es", "VM", model.Alert{Kind: model.AlertDown, Target: "crafty_container", Value: "Exited (137)"}, true),
		"🟢 **VM** — solved: server not reachable":                          Text("en", "VM", model.Alert{Kind: model.AlertUnreachable}, false),
		"🔴 **https://a.com** — la web no funciona (no respondió a tiempo)": Text("es", "https://a.com", model.Alert{Kind: model.AlertWeb, Target: "https://a.com", Value: "timeout"}, true),
	} {
		if got != want {
			t.Errorf("%s\n%s", got, want)
		}
	}
}

func TestPostHidesTheAddress(t *testing.T) {
	n := NewNotifier(nil, nil)
	n.Client.Transport = failing{}
	e := n.Post(context.Background(), Discord{URL: "https://discord.com/api/webhooks/1/SECRET"}, "x")
	if e == nil || strings.Contains(e.Error(), "SECRET") {
		t.Fatal(e)
	}
}

type failing struct{}

func (failing) RoundTrip(*http.Request) (*http.Response, error) { return nil, errors.New("network") }

type keyed struct {
	*memory
	lock   sync.Mutex
	values map[string][]byte
	open   []model.Alert
}

func (k *keyed) Setting(_ context.Context, key string) ([]byte, error) {
	k.lock.Lock()
	defer k.lock.Unlock()
	return k.values[key], nil
}
func (k *keyed) SetSetting(_ context.Context, key string, v []byte) error {
	k.lock.Lock()
	defer k.lock.Unlock()
	k.values[key] = v
	return nil
}
func (k *keyed) OpenAlerts(context.Context) ([]model.Alert, error) { return k.open, nil }

func TestSilenceHoldsAndThenTells(t *testing.T) {
	texts := make(chan string, 10)
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		texts <- string(b)
	}))
	defer hook.Close()
	vault, _ := security.NewVault(base64.StdEncoding.EncodeToString(make([]byte, 32)))
	db := &keyed{memory: &memory{}, values: map[string][]byte{}}
	n := NewNotifier(db, vault)
	n.Client.Transport = rewrite{strings.TrimPrefix(hook.URL, "http://")}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	n.Save(ctx, &Discord{URL: "https://discord.com/api/webhooks/123456/" + strings.Repeat("a", 60), Lang: "es"})
	later := time.Now().Add(time.Hour)
	n.Silence(ctx, &later)
	alert := model.Alert{Kind: model.AlertRenewal, Target: "ejemplo.com", Value: "2027-01-05"}
	n.Send("ejemplo.com", alert, true)
	n.endSilence(ctx) // not yet
	go n.run(ctx)
	select {
	case s := <-texts:
		t.Fatal("spoke while silenced", s)
	case <-time.After(100 * time.Millisecond):
	}
	past := time.Now().Add(-time.Second)
	n.Silence(ctx, &past)
	db.open = []model.Alert{alert}
	n.endSilence(ctx)
	select {
	case s := <-texts:
		if !strings.Contains(s, "se acerca un vencimiento") || !strings.Contains(s, "2027-01-05") {
			t.Fatal(s)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("what happened meanwhile was never told")
	}
	if at, _ := n.Silent(ctx); at != nil {
		t.Fatal("still silent")
	}
}
