package jobs

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/remote"
	"github.com/Duw0ng/kumo-control/internal/security"
	"github.com/Duw0ng/kumo-control/internal/store"
)

func TestActionStatePolicy(t *testing.T) {
	running := model.ContainerState{Status: "running", Running: true, StartedAt: "prior"}
	restarting := model.ContainerState{Status: "restarting", Running: true, Restarting: true}
	paused := model.ContainerState{Status: "paused", Running: true, Paused: true}
	exited := model.ContainerState{Status: "exited"}
	if !allowed("stop", restarting) || !allowed("unpause", paused) || !allowed("stop", running) || !allowed("start", exited) {
		t.Fatal("valid state rejected")
	}
	if allowed("stop", paused) || allowed("restart", restarting) || allowed("kill", running) {
		t.Fatal("unsafe state/action accepted")
	}
	if confirmed("restart", running, running) {
		t.Fatal("unchanged start time is not a proven restart")
	}
	after := running
	after.StartedAt = "new"
	if !confirmed("restart", running, after) || !confirmed("stop", restarting, exited) || !confirmed("unpause", paused, running) {
		t.Fatal("valid result rejected")
	}
	if confirmed("start", exited, restarting) || confirmed("stop", running, paused) {
		t.Fatal("invalid result treated as success")
	}
}

// Fakes implement only the operations the worker may call; any unexpected
// use of an embedded interface fails the test rather than contacting a host.
type runnerStore struct {
	store.Store
	server                                                         model.Server
	getErr, transitionErr, verifyTransitionErr, nameErr, finishErr error
	failFinish                                                     int
	transitions, finishes                                          int
	outcome                                                        model.Job
	storedName                                                     string
	protections                                                    map[string]bool
	protectErr                                                     error
	deployed                                                       []model.Deployment
}

func (s *runnerStore) AddDeployment(_ context.Context, d model.Deployment) error {
	s.deployed = append(s.deployed, d)
	return nil
}

func (s *runnerStore) Get(context.Context, string) (model.Server, error) { return s.server, s.getErr }
func (s *runnerStore) Protections(context.Context, string) (map[string]bool, error) {
	return s.protections, s.protectErr
}
func (s *runnerStore) TransitionJob(_ context.Context, _, _, _ string) error {
	s.transitions++
	if s.transitions == 2 {
		return s.verifyTransitionErr
	}
	return s.transitionErr
}
func (s *runnerStore) SetJobName(_ context.Context, _, name string) error {
	s.storedName = name
	return s.nameErr
}
func (s *runnerStore) FinishJob(_ context.Context, j model.Job) error {
	s.finishes++
	if s.finishes <= s.failFinish {
		return errors.New("persistence failed")
	}
	if s.finishErr != nil {
		return s.finishErr
	}
	s.outcome = j
	return nil
}

type runnerRemote struct {
	remote.Manager
	before, after                  model.ContainerState
	beforeErr, afterErr, actionErr error
	inspections, actions           int
}

func (r *runnerRemote) Inspect(context.Context, model.Server, []byte, string) (model.ContainerState, error) {
	r.inspections++
	if r.inspections == 1 {
		return r.before, r.beforeErr
	}
	return r.after, r.afterErr
}
func (r *runnerRemote) Action(ctx context.Context, _ model.Server, _ []byte, _, _ string) error {
	r.actions++
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return r.actionErr
}
func TestRunOutcomes(t *testing.T) {
	stopTimeout := 60
	before := model.ContainerState{Name: "database-fixture", StopTimeout: &stopTimeout, Status: "running", Running: true, StartedAt: "prior"}
	stopped := model.ContainerState{Name: "database-fixture", Status: "exited"}
	boom := errors.New("fixture failure")
	tests := []struct {
		name                           string
		edit                           func(*runnerStore, *runnerRemote, *model.Job)
		status, detail                 string
		actions, inspections, finishes int
	}{
		{"transition failure", func(s *runnerStore, r *runnerRemote, j *model.Job) { s.transitionErr = boom }, model.JobFailed, "dispatch_not_started", 0, 0, 1},
		{"server read failure", func(s *runnerStore, r *runnerRemote, j *model.Job) { s.getErr = boom }, model.JobFailed, "permission_or_server_unavailable", 0, 0, 1},
		{"permission revoked", func(s *runnerStore, r *runnerRemote, j *model.Job) { s.server.Control = false }, model.JobFailed, "permission_or_server_unavailable", 0, 0, 1},
		{"invalid encrypted key", func(s *runnerStore, r *runnerRemote, j *model.Job) { s.server.EncryptedKey = []byte("invalid") }, model.JobFailed, "credential_unavailable", 0, 0, 1},
		{"inspection failure", func(s *runnerStore, r *runnerRemote, j *model.Job) { r.beforeErr = remote.ErrTimeout }, model.JobFailed, "preflight_failed", 0, 1, 1},
		{"name persistence failure", func(s *runnerStore, r *runnerRemote, j *model.Job) { s.nameErr = boom }, model.JobFailed, "dispatch_not_started", 0, 1, 1},
		{"state changed", func(s *runnerStore, r *runnerRemote, j *model.Job) {
			r.before = stopped
			r.before.StopTimeout = &stopTimeout
		}, model.JobFailed, "state_changed", 0, 1, 1},
		{"protected without its name", func(s *runnerStore, r *runnerRemote, j *model.Job) { r.before.Image = "postgres:16" }, model.JobFailed, "name_confirmation_required", 0, 1, 1},
		{"protected with another name", func(s *runnerStore, r *runnerRemote, j *model.Job) {
			s.protections = map[string]bool{"database-fixture": true}
			j.ConfirmName = "database"
		}, model.JobFailed, "name_confirmation_required", 0, 1, 1},
		{"protected with its exact name", func(s *runnerStore, r *runnerRemote, j *model.Job) {
			r.before.Image = "postgres:16"
			j.ConfirmName = "database-fixture"
		}, model.JobSucceeded, "confirmed", 1, 2, 1},
		{"protection removed by the administrator", func(s *runnerStore, r *runnerRemote, j *model.Job) {
			r.before.Image = "postgres:16"
			s.protections = map[string]bool{"database-fixture": false}
		}, model.JobSucceeded, "confirmed", 1, 2, 1},
		{"unreadable protection blocks the action", func(s *runnerStore, r *runnerRemote, j *model.Job) { s.protectErr = boom }, model.JobFailed, "dispatch_not_started", 0, 1, 1},
		{"default timeout unacknowledged", func(s *runnerStore, r *runnerRemote, j *model.Job) { r.before.StopTimeout = nil }, model.JobFailed, "default_timeout_ack_required", 0, 1, 1},
		{"default timeout explicitly acknowledged", func(s *runnerStore, r *runnerRemote, j *model.Job) {
			r.before.StopTimeout = nil
			j.DefaultTimeoutAcknowledged = true
		}, model.JobSucceeded, "confirmed", 1, 2, 1},
		{"explicit zero timeout is not unset", func(s *runnerStore, r *runnerRemote, j *model.Job) { zero := 0; r.before.StopTimeout = &zero }, model.JobSucceeded, "confirmed", 1, 2, 1},
		{"action error with observed state", func(s *runnerStore, r *runnerRemote, j *model.Job) {
			r.actionErr = &remote.DockerError{Status: 409, Reason: "fixture conflict"}
		}, model.JobFailed, "action_rejected", 1, 2, 1},
		{"rejection stays definite without postflight", func(s *runnerStore, r *runnerRemote, j *model.Job) {
			r.actionErr = &remote.DockerError{Status: 404}
			r.afterErr = boom
		}, model.JobFailed, "action_rejected", 1, 2, 1},
		{"server error on stop is uncertain", func(s *runnerStore, r *runnerRemote, j *model.Job) {
			r.actionErr = &remote.DockerError{Status: 500}
		}, model.JobUnknown, "action_uncertain", 1, 2, 1},
		{"start refused with a port in use", func(s *runnerStore, r *runnerRemote, j *model.Job) {
			j.Action = "start"
			r.before = stopped
			r.actionErr = &remote.DockerError{Status: 500, Reason: "port is already allocated"}
		}, model.JobFailed, "action_rejected", 1, 2, 1},
		{"start error but running is uncertain", func(s *runnerStore, r *runnerRemote, j *model.Job) {
			j.Action = "start"
			r.before = stopped
			r.after = before
			r.actionErr = &remote.DockerError{Status: 500}
		}, model.JobUnknown, "action_uncertain", 1, 2, 1},
		{"forced stop is not a clean stop", func(s *runnerStore, r *runnerRemote, j *model.Job) { r.after.ExitCode = 137 }, model.JobSucceeded, model.DetailForced, 1, 2, 1},
		{"out of memory stop", func(s *runnerStore, r *runnerRemote, j *model.Job) {
			r.after.ExitCode = 137
			r.after.OOMKilled = true
		}, model.JobSucceeded, model.DetailOOM, 1, 2, 1},
		{"restart does not claim a clean shutdown", func(s *runnerStore, r *runnerRemote, j *model.Job) {
			j.Action = "restart"
			r.after = before
			r.after.StartedAt = "new"
		}, model.JobSucceeded, "restart_confirmed", 1, 2, 1},
		{"postflight inspection failure", func(s *runnerStore, r *runnerRemote, j *model.Job) { r.afterErr = boom }, model.JobUnknown, "verification_failed", 1, 2, 1},
		{"state not confirmed", func(s *runnerStore, r *runnerRemote, j *model.Job) { r.after = before }, model.JobUnknown, "state_unconfirmed", 1, 2, 1},
		{"verifying transition persistence error", func(s *runnerStore, r *runnerRemote, j *model.Job) { s.verifyTransitionErr = boom }, model.JobSucceeded, "confirmed", 1, 2, 1},
		{"action timeout plus failed verification", func(s *runnerStore, r *runnerRemote, j *model.Job) {
			r.actionErr = context.DeadlineExceeded
			r.afterErr = boom
		}, model.JobUnknown, "verification_failed", 1, 2, 1},
		{"successful stop", func(s *runnerStore, r *runnerRemote, j *model.Job) {}, model.JobSucceeded, "confirmed", 1, 2, 1},
		{"retry only outcome persistence", func(s *runnerStore, r *runnerRemote, j *model.Job) { s.failFinish = 2 }, model.JobSucceeded, "confirmed", 1, 2, 3},
		{"persistent outcome failure", func(s *runnerStore, r *runnerRemote, j *model.Job) { s.finishErr = boom }, "", "", 1, 2, 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			vault, e := security.NewVault(base64.StdEncoding.EncodeToString(make([]byte, 32)))
			if e != nil {
				t.Fatal(e)
			}
			key, e := vault.Seal("server", []byte("fixture-key"))
			if e != nil {
				t.Fatal(e)
			}
			s := &runnerStore{server: model.Server{ID: "server", Control: true, EncryptedKey: key}}
			r := &runnerRemote{before: before, after: stopped}
			j := model.Job{ID: "job", ServerID: "server", ContainerID: "fixture", Action: "stop", Status: model.JobQueued}
			tt.edit(s, r, &j)
			Runner{Store: s, Remote: r, Vault: vault, wait: func(time.Duration) {}}.Run(j)
			if s.outcome.Status != tt.status || s.outcome.Detail != tt.detail || r.actions != tt.actions || r.inspections != tt.inspections || s.finishes != tt.finishes {
				t.Fatalf("outcome=%+v actions=%d inspections=%d finishes=%d", s.outcome, r.actions, r.inspections, s.finishes)
			}
			if tt.name == "action error with observed state" && (s.outcome.ErrorCode != "docker_conflict" || !strings.Contains(s.outcome.ErrorMessage, "fixture conflict") || s.outcome.ObservedState != "exited") {
				t.Fatal("lost diagnostic or observation")
			}
			if tt.name == "successful stop" && (s.storedName != "database-fixture" || s.outcome.ContainerName != "database-fixture") {
				t.Fatal("container name lost")
			}
		})
	}
}
