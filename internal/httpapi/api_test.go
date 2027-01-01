package httpapi

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/remote"
	"github.com/Duw0ng/kumo-control/internal/security"
	"github.com/Duw0ng/kumo-control/internal/store"
	"golang.org/x/crypto/ssh"
)

type unused struct{ store.Store } // operations not faked fail loudly

type fakeStore struct {
	unused
	mu          sync.Mutex
	servers     map[string]model.Server
	audits      []model.Audit
	jobs        map[string]model.Job
	unavailable bool
	pingErr     error
	settings    map[string][]byte
	plans       []model.BackupPlan
	protections map[string]map[string]bool
	git         fakeGit
	fakeUsers
	assetList []model.Asset
	woken     []string
}

func (f *fakeStore) List(context.Context) ([]model.Server, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	r := []model.Server{}
	for _, s := range f.servers {
		r = append(r, s)
	}
	return r, nil
}
func (f *fakeStore) Get(_ context.Context, id string) (model.Server, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	s, ok := f.servers[id]
	if !ok {
		return s, store.ErrNotFound
	}
	return s, nil
}
func (f *fakeStore) Add(_ context.Context, s model.Server) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.servers[s.ID] = s
	return nil
}
func (f *fakeStore) active(id string) bool {
	for _, j := range f.jobs {
		if j.ServerID == id && j.Active() {
			return true
		}
	}
	return false
}
func (f *fakeStore) SetControl(_ context.Context, id string, b bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.active(id) {
		return store.ErrJobConflict
	}
	s := f.servers[id]
	s.Control = b
	f.servers[id] = s
	return nil
}
func (f *fakeStore) SetTerminal(_ context.Context, id string, b bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	s := f.servers[id]
	s.Terminal = b
	f.servers[id] = s
	return nil
}
func (f *fakeStore) Protections(_ context.Context, server string) (map[string]bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := map[string]bool{}
	for k, v := range f.protections[server] {
		out[k] = v
	}
	return out, nil
}
func (f *fakeStore) SetProtection(_ context.Context, server, name string, protected bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.protections == nil {
		f.protections = map[string]map[string]bool{}
	}
	if f.protections[server] == nil {
		f.protections[server] = map[string]bool{}
	}
	f.protections[server][name] = protected
	return nil
}
func (f *fakeStore) Delete(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.active(id) {
		return store.ErrJobConflict
	}
	delete(f.servers, id)
	return nil
}
func (f *fakeStore) Audit(_ context.Context, a model.Audit) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.unavailable {
		return context.DeadlineExceeded
	}
	f.audits = append(f.audits, a)
	return nil
}
func (f *fakeStore) Audits(_ context.Context, _ int64) ([]model.Audit, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]model.Audit{}, f.audits...), nil
}
func (f *fakeStore) Ping(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.unavailable {
		return context.DeadlineExceeded
	}
	return f.pingErr
}
func (f *fakeStore) SetJobName(_ context.Context, id, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	j, ok := f.jobs[id]
	if !ok {
		return store.ErrNotFound
	}
	j.ContainerName = name
	f.jobs[id] = j
	return nil
}
func (f *fakeStore) EnqueueJob(_ context.Context, j model.Job) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.unavailable {
		return context.DeadlineExceeded
	}
	s, found := f.servers[j.ServerID]
	if !found {
		return store.ErrNotFound
	}
	if !s.Control {
		return store.ErrControlDisabled
	}
	if f.active(j.ServerID) {
		return store.ErrJobConflict
	}
	if f.jobs == nil {
		f.jobs = map[string]model.Job{}
	}
	f.jobs[j.ID] = j
	f.audits = append(f.audits, model.Audit{Action: "container." + j.Action, ServerID: j.ServerID, Target: j.ContainerID, Result: "requested"})
	return nil
}
func (f *fakeStore) EnqueueBatch(_ context.Context, list []model.Job) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	server := list[0].ServerID
	if !f.servers[server].Control {
		return store.ErrControlDisabled
	}
	if f.active(server) {
		return store.ErrJobConflict
	}
	if f.jobs == nil {
		f.jobs = map[string]model.Job{}
	}
	for _, j := range list {
		f.jobs[j.ID] = j
	}
	f.audits = append(f.audits, model.Audit{Action: "project." + list[0].Action, ServerID: server, Target: list[0].Project, Result: "requested"})
	return nil
}
func (f *fakeStore) PromoteJob(ctx context.Context, id string) error {
	return f.TransitionJob(ctx, id, model.JobPending, model.JobQueued)
}
func (f *fakeStore) CancelBatch(_ context.Context, batch, detail string) (model.Job, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	found, e := model.Job{}, store.ErrNotFound
	for id, j := range f.jobs {
		if j.Batch == batch && j.Status == model.JobPending {
			j.Status, j.Detail = model.JobFailed, detail
			f.jobs[id] = j
			found, e = j, nil
		}
	}
	return found, e
}
func (f *fakeStore) TransitionJob(_ context.Context, id, from, to string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	j, ok := f.jobs[id]
	if !ok || j.Status != from {
		return store.ErrJobConflict
	}
	j.Status = to
	f.jobs[id] = j
	return nil
}
func (f *fakeStore) FinishJob(_ context.Context, j model.Job) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.unavailable {
		return context.DeadlineExceeded
	}
	f.jobs[j.ID] = j
	result := j.Status
	if j.Status == model.JobSucceeded {
		result = "ok"
	}
	f.audits = append(f.audits, model.Audit{Action: "container." + j.Action, ServerID: j.ServerID, Target: j.ContainerID, Result: result})
	return nil
}
func (f *fakeStore) GetJob(_ context.Context, id string) (model.Job, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	j, ok := f.jobs[id]
	if !ok {
		return j, store.ErrNotFound
	}
	return j, nil
}
func (f *fakeStore) ListJobs(context.Context) ([]model.Job, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := []model.Job{}
	for _, j := range f.jobs {
		out = append(out, j)
	}
	return out, nil
}

type fakeRemote struct {
	git                    fakeGit
	compose                model.ComposePlan
	created                *bytes.Buffer
	project                []model.ProjectContainer
	follow                 func(ctx context.Context, out func([]byte) error, state func(string) error) error
	terminal               func(container string, cols, rows int) remote.Terminal
	actions, verifications atomic.Int32
	mu                     sync.Mutex
	states                 map[string]model.ContainerState
	started                chan string
	unblock                chan struct{}
	actionErr              error
}

func (f *fakeRemote) Verify(context.Context, model.Server, []byte) error {
	f.verifications.Add(1)
	return nil
}
func (f *fakeRemote) Snapshot(context.Context, model.Server, []byte) (model.Snapshot, error) {
	return model.Snapshot{DockerAvailable: true, Containers: []model.Container{}}, nil
}
func (f *fakeRemote) Inspect(_ context.Context, s model.Server, _ []byte, id string) (model.ContainerState, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	state, ok := f.states[s.ID+id]
	if !ok {
		timeout := 60
		return model.ContainerState{Name: "fixture", StopTimeout: &timeout, Status: "running", Running: true, StartedAt: "before"}, nil
	}
	return state, nil
}
func (f *fakeRemote) Action(ctx context.Context, s model.Server, _ []byte, id, action string) error {
	f.actions.Add(1)
	if f.started != nil {
		f.started <- s.ID
	}
	if f.unblock != nil {
		select {
		case <-f.unblock:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.states == nil {
		f.states = map[string]model.ContainerState{}
	}
	state := model.ContainerState{Status: "running", Running: true, StartedAt: "after"}
	if action == "stop" {
		state = model.ContainerState{Status: "exited"}
	}
	f.states[s.ID+id] = state
	return f.actionErr
}
func (f *fakeRemote) Details(context.Context, model.Server, []byte, string) (model.ContainerDetails, error) {
	return model.ContainerDetails{Name: "fixture", RestartPolicy: "no"}, nil
}
func (f *fakeRemote) OpenTerminal(_ context.Context, _ model.Server, _ []byte, container string, cols, rows int) (remote.Terminal, error) {
	if f.terminal == nil {
		return nil, remote.ErrAuth
	}
	return f.terminal(container, cols, rows), nil
}
func (f *fakeRemote) WatchUsage(ctx context.Context, _ model.Server, _ []byte, _ time.Duration, emit func(model.LiveSample) error) error {
	share := 12.5
	if e := emit(model.LiveSample{Containers: []model.ContainerUsage{{ID: "x", CPU: &share, Memory: 7}}}); e != nil {
		return e
	}
	<-ctx.Done()
	return ctx.Err()
}
func (f *fakeRemote) Project(context.Context, model.Server, []byte, string) ([]model.ProjectContainer, error) {
	return f.project, nil
}
func (f *fakeRemote) Inventory(context.Context, model.Server, []byte) (model.Inventory, error) {
	return model.Inventory{}, nil
}
func (f *fakeRemote) VolumeSizes(context.Context, model.Server, []byte) (map[string]int64, error) {
	return map[string]int64{"data": 5}, nil
}
func (f *fakeRemote) FollowLogs(ctx context.Context, _ model.Server, _ []byte, _ string, out func([]byte) error, state func(string) error) error {
	return f.follow(ctx, out, state)
}
func (f *fakeRemote) Logs(context.Context, model.Server, []byte, string) (string, error) {
	return "hello", nil
}
func waitJob(t *testing.T, db *fakeStore, id string) model.Job {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		j, e := db.GetJob(context.Background(), id)
		if e == nil && !j.Active() {
			return j
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("job did not finish")
	return model.Job{}
}
func TestAPIGuards(t *testing.T) {
	vault, e := security.NewVault(base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if e != nil {
		t.Fatal(e)
	}
	db := &fakeStore{servers: map[string]model.Server{}}
	rem := &fakeRemote{}
	h := New(db, rem, vault, "a-long-test-password", "http://localhost:8080", false)
	var cookie *http.Cookie
	req := func(method, path, body, origin string, want int) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://localhost:8080/api/v1"+path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", origin)
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: got %d want %d: %s", method, path, w.Code, want, w.Body.String())
		}
		return w
	}
	origin := "http://localhost:8080"
	req("GET", "/servers", "", origin, 401)
	req("POST", "/login", `{"password":"a-long-test-password"}`, "http://evil.test", 403)
	w := req("POST", "/login", `{"password":"a-long-test-password"}`, origin, 200)
	cookie = w.Result().Cookies()[0]
	if !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode {
		t.Fatal("cookie flags")
	}
	pub, priv, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	block, e := ssh.MarshalPrivateKey(priv, "test")
	if e != nil {
		t.Fatal(e)
	}
	pubSSH, e := ssh.NewPublicKey(pub)
	if e != nil {
		t.Fatal(e)
	}
	v := model.Registration{Name: "Test", Host: "192.0.2.1", Port: 22, Username: "test", Fingerprint: ssh.FingerprintSHA256(pubSSH), PrivateKey: string(pem.EncodeToMemory(block))}
	unicode := v
	unicode.Name = strings.Repeat("雲", 80)
	if e = validate(unicode); e != nil {
		t.Fatal("80 rune name rejected", e)
	}
	unicode.Name += "雲"
	if e = validate(unicode); e == nil {
		t.Fatal("81 rune name accepted")
	}
	data, _ := json.Marshal(v)
	w = req("POST", "/servers", string(data), origin, 201)
	if strings.Contains(w.Body.String(), "EncryptedKey") || strings.Contains(w.Body.String(), "PRIVATE KEY") {
		t.Fatal("credential leak")
	}
	if rem.verifications.Load() != 1 {
		t.Fatal("registration skipped verification")
	}
	var s model.Server
	if e = json.Unmarshal(w.Body.Bytes(), &s); e != nil {
		t.Fatal(e)
	}
	path := "/servers/" + s.ID + "/containers/" + strings.Repeat("a", 64) + "/action"
	req("POST", path, `{"action":"restart","confirm":true}`, origin, 403)
	req("PATCH", "/servers/"+s.ID+"/control", `{"control":true,"confirm":true}`, origin, 200)
	req("POST", path, `{"action":"restart","confirm":false}`, origin, 400)
	req("POST", path, `{"action":"delete","confirm":true}`, origin, 400)
	db.unavailable = true
	req("POST", path, `{"action":"restart","confirm":true}`, origin, 503)
	db.unavailable = false
	if rem.actions.Load() != 0 {
		t.Fatal("mutated without permission/confirmation/audit")
	}
	w = req("POST", path, `{"action":"restart","confirm":true}`, origin, 202)
	var job model.Job
	if e = json.Unmarshal(w.Body.Bytes(), &job); e != nil {
		t.Fatal(e)
	}
	if w.Header().Get("Location") != "/api/v1/jobs/"+job.ID {
		t.Fatal("missing job location")
	}
	final := waitJob(t, db, job.ID)
	if final.Status != model.JobSucceeded || rem.actions.Load() != 1 {
		t.Fatalf("job: %+v", final)
	}
	req("GET", "/jobs/"+job.ID, "", origin, 200)
	req("POST", "/logout", "{}", origin, 200)
	req("GET", "/servers", "", origin, 401)
}

func TestActionJobsSurviveRequestAndIsolateServers(t *testing.T) {
	vault, e := security.NewVault(base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if e != nil {
		t.Fatal(e)
	}
	db := &fakeStore{servers: map[string]model.Server{}}
	for _, id := range []string{"one", "two"} {
		encrypted, e := vault.Seal(id, []byte("mock-key"))
		if e != nil {
			t.Fatal(e)
		}
		db.servers[id] = model.Server{ID: id, Control: true, EncryptedKey: encrypted}
	}
	rem := &fakeRemote{started: make(chan string, 2), unblock: make(chan struct{})}
	defer func() {
		select {
		case <-rem.unblock:
		default:
			close(rem.unblock)
		}
	}()
	h := New(db, rem, vault, "a-long-test-password", "http://localhost:8080", false)
	origin := "http://localhost:8080"
	cid := strings.Repeat("b", 64)
	req := func(ctx context.Context, method, path, body string, cookie *http.Cookie, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, origin+"/api/v1"+path, strings.NewReader(body)).WithContext(ctx)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", origin)
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("got %d want %d: %s", w.Code, want, w.Body.String())
		}
		return w
	}
	cookie := req(context.Background(), "POST", "/login", `{"password":"a-long-test-password"}`, nil, 200).Result().Cookies()[0]
	path := func(s string) string { return "/servers/" + s + "/containers/" + cid + "/action" }
	start := func(ctx context.Context, s string) model.Job {
		w := req(ctx, "POST", path(s), `{"action":"stop","confirm":true}`, cookie, 202)
		var j model.Job
		if e = json.Unmarshal(w.Body.Bytes(), &j); e != nil {
			t.Fatal(e)
		}
		return j
	}
	ctx, cancel := context.WithCancel(context.Background())
	first := start(ctx, "one")
	cancel() // Simulate browser/tab cancellation after admission.
	select {
	case s := <-rem.started:
		if s != "one" {
			t.Fatal(s)
		}
	case <-time.After(time.Second):
		t.Fatal("first worker never started")
	}
	req(context.Background(), "GET", "/jobs/"+first.ID, "", cookie, 200)
	req(context.Background(), "POST", path("one"), `{"action":"stop","confirm":true}`, cookie, 409)
	req(context.Background(), "PATCH", "/servers/one/control", `{"control":false,"confirm":true}`, cookie, 409)
	req(context.Background(), "DELETE", "/servers/one", `{"confirm":true}`, cookie, 409)
	// Neither read-only requests nor a second server wait for the first.
	req(context.Background(), "GET", "/servers/one/snapshot", "", cookie, 200)
	second := start(context.Background(), "two")
	select {
	case s := <-rem.started:
		if s != "two" {
			t.Fatal(s)
		}
	case <-time.After(time.Second):
		t.Fatal("second server blocked")
	}
	close(rem.unblock)
	for _, j := range []model.Job{first, second} {
		final := waitJob(t, db, j.ID)
		if final.Status != model.JobSucceeded || final.ObservedState != "exited" {
			t.Fatalf("unexpected final job: %+v", final)
		}
	}
	if rem.actions.Load() != 2 {
		t.Fatal("unexpected dispatch count")
	}
	req(context.Background(), "PATCH", "/servers/one/control", `{"control":false,"confirm":true}`, cookie, 200)
	h.StopAcceptingJobs()
	drain, cancelDrain := context.WithTimeout(context.Background(), time.Second)
	defer cancelDrain()
	if !h.WaitJobs(drain) {
		t.Fatal("workers not drained")
	}
}

func TestUncertainActionIsInspectedWithoutRetry(t *testing.T) {
	vault, e := security.NewVault(base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if e != nil {
		t.Fatal(e)
	}
	encrypted, e := vault.Seal("one", []byte("key"))
	if e != nil {
		t.Fatal(e)
	}
	db := &fakeStore{servers: map[string]model.Server{"one": {ID: "one", Control: true, EncryptedKey: encrypted}}}
	rem := &fakeRemote{actionErr: context.DeadlineExceeded}
	h := New(db, rem, vault, "a-long-test-password", "http://localhost:8080", false)
	r := httptest.NewRequest("POST", "http://localhost:8080/api/v1/login", strings.NewReader(`{"password":"a-long-test-password"}`))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "http://localhost:8080")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	cookie := w.Result().Cookies()[0]
	r = httptest.NewRequest("POST", "http://localhost:8080/api/v1/servers/one/containers/"+strings.Repeat("c", 64)+"/action", strings.NewReader(`{"action":"stop","confirm":true}`))
	r.AddCookie(cookie)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "http://localhost:8080")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 202 {
		t.Fatal(w.Body.String())
	}
	var j model.Job
	if e = json.Unmarshal(w.Body.Bytes(), &j); e != nil {
		t.Fatal(e)
	}
	j = waitJob(t, db, j.ID)
	if j.Status != model.JobUnknown || j.ObservedState != "exited" || j.Detail != "action_uncertain" || rem.actions.Load() != 1 {
		t.Fatalf("unexpected uncertain result: %+v", j)
	}
}

func TestDefaultTimeoutRequiresAcknowledgementAndName(t *testing.T) {
	vault, e := security.NewVault(base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if e != nil {
		t.Fatal(e)
	}
	key, e := vault.Seal("one", []byte("fixture-key"))
	if e != nil {
		t.Fatal(e)
	}
	cid := strings.Repeat("d", 64)
	db := &fakeStore{servers: map[string]model.Server{"one": {ID: "one", Control: true, EncryptedKey: key}}}
	rem := &fakeRemote{states: map[string]model.ContainerState{"one" + cid: {Name: "database-fixture", Status: "running", Running: true, StartedAt: "before"}}}
	h := New(db, rem, vault, "a-long-test-password", "http://localhost:8080", false)
	var cookie *http.Cookie
	req := func(method, path, body string, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, "http://localhost:8080/api/v1"+path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "http://localhost:8080")
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("got %d want %d: %s", w.Code, want, w.Body.String())
		}
		return w
	}
	cookie = req("POST", "/login", `{"password":"a-long-test-password"}`, 200).Result().Cookies()[0]
	path := "/servers/one/containers/" + cid
	w := req("GET", path+"/inspect", "", 200)
	var inspect model.ContainerState
	if e = json.Unmarshal(w.Body.Bytes(), &inspect); e != nil || inspect.StopTimeout != nil || inspect.Name != "database-fixture" {
		t.Fatal(inspect, e)
	}
	w = req("POST", path+"/action", `{"action":"stop","confirm":true}`, 202)
	var j model.Job
	if e = json.Unmarshal(w.Body.Bytes(), &j); e != nil {
		t.Fatal(e)
	}
	j = waitJob(t, db, j.ID)
	if j.Status != model.JobFailed || j.Detail != "default_timeout_ack_required" || j.ContainerName != "database-fixture" || rem.actions.Load() != 0 {
		t.Fatalf("unexpected job %+v", j)
	}
	w = req("POST", path+"/action", `{"action":"stop","confirm":true,"defaultTimeoutAcknowledged":true}`, 202)
	if e = json.Unmarshal(w.Body.Bytes(), &j); e != nil {
		t.Fatal(e)
	}
	j = waitJob(t, db, j.ID)
	if j.Status != model.JobSucceeded || j.ContainerName != "database-fixture" || rem.actions.Load() != 1 {
		t.Fatalf("unexpected acknowledged job %+v", j)
	}
}
