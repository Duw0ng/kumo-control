package remote

import (
	"context"
	"github.com/Duw0ng/kumo-control/internal/model"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Only enable on an isolated local test fixture. The optional mutations
// are scoped to the exact fixture ID and a name with the required prefix.
func TestLiveFixture(t *testing.T) {
	host := os.Getenv("KUMO_TEST_SSH_HOST")
	if host == "" {
		t.Skip("local SSH fixture not configured")
	}
	if host != "127.0.0.1" && host != "::1" {
		t.Fatal("fixture must be loopback, never a production server")
	}
	port, e := strconv.Atoi(os.Getenv("KUMO_TEST_SSH_PORT"))
	if e != nil {
		t.Fatal(e)
	}
	key, e := os.ReadFile(os.Getenv("KUMO_TEST_SSH_KEY_FILE"))
	if e != nil {
		t.Fatal(e)
	}
	s := model.Server{Host: host, Port: port, Username: os.Getenv("KUMO_TEST_SSH_USER"), Fingerprint: os.Getenv("KUMO_TEST_SSH_FINGERPRINT"), Control: true}
	m := SSH{}
	verifyCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if e = m.Verify(verifyCtx, s, key); e != nil {
		t.Fatal(e)
	}
	snapshot := func() model.Snapshot {
		t.Helper()
		ctx, stop := context.WithTimeout(context.Background(), 20*time.Second)
		defer stop()
		snap, e := m.Snapshot(ctx, s, key)
		if e != nil || !snap.DockerAvailable {
			t.Fatalf("snapshot: %+v error=%v", snap, e)
		}
		if snap.Metrics.CPU == nil || snap.Metrics.Memory == nil || snap.Metrics.Disk == nil {
			t.Fatal("missing metrics")
		}
		return snap
	}
	snap := snapshot()
	id := os.Getenv("KUMO_TEST_CONTAINER_ID")
	if id == "" {
		return
	}
	found := false
	for _, c := range snap.Containers {
		if c.ID == id && strings.HasPrefix(c.Name, "kumo-ci-") {
			found = true
		}
	}
	if !found {
		t.Fatal("refusing to mutate a container outside the disposable fixture")
	}
	for _, action := range []string{"stop", "start", "restart"} {
		started := time.Now()
		ctx, stop := context.WithTimeout(context.Background(), 2*time.Minute)
		e = m.Action(ctx, s, key, id, action)
		stop()
		if e != nil {
			t.Fatal(action, e)
		}
		if os.Getenv("KUMO_TEST_SLOW_STOP") == "1" && (action == "stop" || action == "restart") && time.Since(started) < 38*time.Second {
			t.Fatal("Docker stopped before its graceful shutdown completed")
		}
		if os.Getenv("KUMO_TEST_SLOW_STOP") == "1" && action == "start" {
			// Ensure the fresh PID 1 installed its TERM trap before exercising restart.
			ready := false
			for i := 0; i < 20; i++ {
				ctx, stop := context.WithTimeout(context.Background(), 20*time.Second)
				output, err := m.Logs(ctx, s, key, id)
				stop()
				if err == nil && strings.Count(output, "kumo-fixture") >= 2 {
					ready = true
					break
				}
				time.Sleep(200 * time.Millisecond)
			}
			if !ready {
				t.Fatal("fixture did not initialize after start")
			}
		}
		if os.Getenv("KUMO_TEST_SLOW_STOP") == "1" && action == "stop" {
			ctx, stop := context.WithTimeout(context.Background(), 20*time.Second)
			output, err := m.Logs(ctx, s, key, id)
			stop()
			if err != nil || !strings.Contains(output, "graceful-stop-complete") {
				t.Fatalf("slow stop was not graceful: %v", err)
			}
		}
		state := ""
		for _, c := range snapshot().Containers {
			if c.ID == id {
				state = c.State
			}
		}
		if action == "stop" && state != "exited" || action != "stop" && state != "running" {
			t.Fatalf("wrong state after %s: %s", action, state)
		}
	}
	ctx, stop := context.WithTimeout(context.Background(), 20*time.Second)
	defer stop()
	logs, e := m.Logs(ctx, s, key, id)
	if e != nil || !strings.Contains(logs, "kumo-fixture") {
		t.Fatalf("logs: %v", e)
	}
}
