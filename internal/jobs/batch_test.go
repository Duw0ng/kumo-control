package jobs

import (
	"context"
	"encoding/base64"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/remote"
	"github.com/Duw0ng/kumo-control/internal/security"
	"github.com/Duw0ng/kumo-control/internal/store"
)

func pc(service, status string, depends ...string) model.ProjectContainer {
	c := model.ProjectContainer{ID: service, Service: service, State: model.ContainerState{Name: "shop-" + service, Status: status, Running: status == "running"}, DependsOn: map[string]string{}}
	for _, d := range depends {
		name, condition, found := strings.Cut(d, ":")
		if !found {
			condition = "service_started"
		}
		c.DependsOn[name] = condition
	}
	return c
}
func order(p model.ProjectPlan) string {
	names := []string{}
	for _, s := range p.Steps {
		names = append(names, s.Service)
	}
	return strings.Join(names, " ")
}

func TestPlanOrder(t *testing.T) {
	project := []model.ProjectContainer{
		pc("app", "running", "db:service_healthy", "cache"), pc("cache", "running"),
		pc("db", "running"), pc("proxy", "running", "app"),
	}
	for action, want := range map[string]string{"stop": "proxy app db cache", "restart": "cache db app proxy"} {
		if got := order(Plan("shop", action, project, nil)); got != want {
			t.Errorf("%s: %q want %q", action, got, want)
		}
	}
	p := Plan("shop", "restart", project, map[string]bool{"shop-db": true})
	if !p.Steps[1].WaitHealthy || !p.Steps[1].Protected || p.Steps[0].WaitHealthy {
		t.Fatalf("%+v", p.Steps)
	}
	if Plan("shop", "stop", project, nil).Steps[2].WaitHealthy {
		t.Fatal("stopping must not wait for health")
	}
	// A dependency that is already running still orders what goes through it.
	project[0].State = model.ContainerState{Name: "shop-app", Status: "running", Running: true}
	project[2].State.Status, project[3].State.Status = "exited", "exited"
	if got := order(Plan("shop", "start", project, nil)); got != "db proxy" {
		t.Fatal(got)
	}
}

func TestPlanCycleAndSkipped(t *testing.T) {
	if got := order(Plan("x", "stop", []model.ProjectContainer{pc("a", "running", "b"), pc("b", "running", "a", "missing")}, nil)); got != "a b" {
		t.Fatal(got)
	}
	setup, oneOff := pc("migrate", "exited"), pc("shell", "exited")
	oneOff.OneOff = true
	failed := pc("seed", "exited")
	failed.State.ExitCode = 1
	p := Plan("x", "start", []model.ProjectContainer{setup, oneOff, failed, pc("cache", "running"),
		pc("app", "exited", "migrate:service_completed_successfully", "seed:service_completed_successfully")}, nil)
	reasons := map[string]string{}
	for _, s := range p.Skipped {
		reasons[s.Name] = s.Reason
	}
	want := map[string]string{"shop-migrate": SkipCompleted, "shop-shell": SkipOneOff, "shop-cache": SkipState}
	if order(p) != "seed app" || !reflect.DeepEqual(reasons, want) {
		t.Fatal(order(p), reasons)
	}
}

type batchStore struct {
	runnerStore
	promoted  []string
	cancelled string
	conflict  string
}

func (s *batchStore) PromoteJob(_ context.Context, id string) error {
	if id == s.conflict {
		return store.ErrJobConflict
	}
	s.promoted = append(s.promoted, id)
	return nil
}
func (s *batchStore) CancelBatch(_ context.Context, batch, detail string) (model.Job, error) {
	s.cancelled = batch + ":" + detail
	return model.Job{}, nil
}

// batchRemote models each container by name.
type batchRemote struct {
	remote.Manager
	state  map[string]model.ContainerState
	sent   []string
	reject string
	health []string // reported by db, one per inspection after it starts
}

func (r *batchRemote) Inspect(_ context.Context, _ model.Server, _ []byte, id string) (model.ContainerState, error) {
	s := r.state[id]
	if id == "db" && s.Running && len(r.health) > 0 {
		s.Health = r.health[0]
		if len(r.health) > 1 {
			r.health = r.health[1:]
		}
	}
	return s, nil
}
func (r *batchRemote) Action(_ context.Context, _ model.Server, _ []byte, id, action string) error {
	r.sent = append(r.sent, id)
	if id == r.reject {
		return &remote.DockerError{Status: 409, Reason: "no"}
	}
	s := r.state[id]
	s.Running = action != "stop"
	s.Status = map[bool]string{true: "running", false: "exited"}[s.Running]
	r.state[id] = s
	return nil
}

func TestRunBatch(t *testing.T) {
	vault, e := security.NewVault(base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if e != nil {
		t.Fatal(e)
	}
	key, e := vault.Seal("srv", []byte("k"))
	if e != nil {
		t.Fatal(e)
	}
	for _, c := range []struct {
		name         string
		set          func(*batchStore, *batchRemote)
		stopAfter    int // Kumo starts closing after this many checks
		result, sent string
		cancelled    string
	}{
		{"every step in order", nil, 99, "ok", "db app proxy", ""},
		{"a refusal stops the rest", func(s *batchStore, r *batchRemote) { r.reject = "app" }, 99, "failed", "db app", "b:" + BatchStopped},
		{"cancelled while waiting", func(s *batchStore, r *batchRemote) { s.conflict = "app" }, 99, "cancelled", "db", ""},
		{"waits for the health check", func(s *batchStore, r *batchRemote) {
			r.health = []string{"starting", "starting", "starting", "healthy"}
		}, 99, "ok", "db app proxy", ""},
		{"unhealthy dependency", func(s *batchStore, r *batchRemote) { r.health = []string{"starting", "unhealthy"} }, 99, "failed", "db", "b:" + BatchNotReady},
		{"never healthy", func(s *batchStore, r *batchRemote) { r.health = []string{"starting"} }, 9999, "failed", "db", "b:" + BatchNotReady},
		{"Kumo closing", nil, 1, "interrupted", "db", "b:" + BatchInterrupted},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := &batchStore{runnerStore: runnerStore{server: model.Server{ID: "srv", Control: true, EncryptedKey: key}}}
			r := &batchRemote{state: map[string]model.ContainerState{}}
			steps := []Step{}
			for _, id := range []string{"db", "app", "proxy"} {
				r.state[id] = model.ContainerState{Name: id, Status: "exited"}
				steps = append(steps, Step{Job: model.Job{ID: id, ServerID: "srv", ContainerID: id, Action: "start", Batch: "b"}, WaitHealthy: id == "db" && c.stopAfter != 1})
			}
			if c.set != nil {
				c.set(s, r)
			}
			checks := 0
			result := Runner{Store: s, Remote: r, Vault: vault, wait: func(time.Duration) {}}.RunBatch(steps, func() bool { checks++; return checks > c.stopAfter })
			if sent := strings.Join(r.sent, " "); result != c.result || sent != c.sent || s.cancelled != c.cancelled {
				t.Fatalf("%s | %s | %s", result, sent, s.cancelled)
			}
			if strings.Join(s.promoted, " ") != c.sent {
				t.Fatal("sent without being recorded first:", s.promoted)
			}
		})
	}
}
