package httpapi

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/update"
)

func TestUpdates(t *testing.T) {
	f := newTermFixture(t, true)
	ctx := context.Background()
	source, e := update.NewSource("http://127.0.0.1:1", "", "")
	if e != nil {
		t.Fatal(e)
	}
	// The process that started the update is gone: this one says how it went.
	f.db.SetSetting(ctx, pendingKey, []byte(`{"from":"`+model.Version+`","to":"9.9.9"}`))
	if e = f.api.UseUpdates(ctx, UpdateConfig{Source: source, Work: t.TempDir()}); e != nil {
		t.Fatal(e)
	}
	if out := string(f.call("GET", "/update", "", 200)); !strings.Contains(out, `"update_undone"`) || !strings.Contains(out, `"method":"manual"`) {
		t.Fatal(out)
	}
	if left, _ := f.db.Setting(ctx, pendingKey); len(left) != 0 {
		t.Fatal("it would be told again")
	}
	if update.Repository != source.Repo {
		t.Fatal(source.Repo)
	}
	f.call("POST", "/update/check", `{}`, 409)
	f.call("POST", "/update/apply", `{"version":"9.9.9","confirm":true}`, 409) // nobody offered it
	f.call("PUT", "/update", `{"mode":"auto"}`, 400)                           // nobody presses the button
	f.call("PUT", "/update", `{"mode":"off"}`, 200)

	// A version that was seen and cannot be confirmed now is not installed.
	f.api.update.Source.Key = make([]byte, 32)
	f.api.update.found = &update.Release{Manifest: update.Manifest{Version: "9.9.9"}}
	f.call("POST", "/update/apply", `{"version":"9.9.9","confirm":true}`, 409)
	if f.api.update.found != nil {
		t.Fatal("still offered")
	}
}

func TestMaintenance(t *testing.T) {
	f := newTermFixture(t, true)
	ctx := context.Background()
	if !f.api.barrier.enter() {
		t.Fatal("closed without reason")
	}
	short, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	if e := f.api.startMoving(short, ""); !errors.Is(e, errHomeBusy) {
		t.Fatal("did not wait for what was inside", e)
	}
	cancel()
	f.api.barrier.leave()
	if e := f.api.startMoving(ctx, ""); e != nil {
		t.Fatal(e)
	}
	f.call("GET", "/servers", "", 200) // looking is fine
	f.call("POST", "/backups/cancel", `{}`, 503)
	f.call("POST", "/checks", `{"url":"https://example.com"}`, 503)
	if _, e := f.api.startJob(model.Job{ServerID: "srv", Project: "x", Action: model.JobApply}, nil); !errors.Is(e, errBusy) {
		t.Fatal("a job of Kumo itself entered", e)
	}
	f.api.stopMoving()
	f.call("POST", "/checks", `{"url":"https://example.com"}`, 409) // reaches the store, which here is always full
	if f.api.barrier.inside != 0 {
		t.Fatal("somebody never left")
	}
}

// Whatever the order, a change is refused or waited for, never cut.
func TestGateRace(t *testing.T) {
	g := &gate{}
	var working atomic.Int32
	stop := make(chan struct{})
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				if g.enter() {
					working.Add(1)
					time.Sleep(50 * time.Microsecond)
					working.Add(-1)
					g.leave()
				}
			}
		}()
	}
	for range 200 {
		if g.close(context.Background(), time.Second) {
			if n := working.Load(); n != 0 {
				t.Error("closed with work inside", n)
			}
			g.open()
		}
	}
	close(stop)
	wg.Wait()
}

// A version on trial lets look and changes nothing; the same note that decides
// which version is used opens the door.
func TestTrial(t *testing.T) {
	f := newTermFixture(t, true)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	dir := t.TempDir()
	note := func(text string) {
		if e := os.WriteFile(filepath.Join(dir, launcherState), []byte(text), 0o600); e != nil {
			t.Fatal(e)
		}
	}
	note(`{"version":"0.0.1","probando":"` + model.Version + `"}`)
	f.db.SetSetting(ctx, pendingKey, []byte(`{"from":"0.0.1","to":"`+model.Version+`"}`))
	if e := f.api.UseUpdates(ctx, UpdateConfig{Desktop: dir, Work: t.TempDir()}); e != nil {
		t.Fatal(e)
	}
	if out := string(f.call("GET", "/update", "", 200)); !strings.Contains(out, `"trial":true`) || !strings.Contains(out, `"last":null`) {
		t.Fatal("told as done before being confirmed", out)
	}
	f.call("POST", "/checks", `{"url":"https://example.com"}`, 503)
	f.call("POST", "/home/open", `{}`, 503)
	f.call("PUT", "/update", `{"mode":"off"}`, 503)
	if !f.api.asleep() || f.api.barrier.enter() {
		t.Fatal("what Kumo does by itself is not stopped")
	}
	if e := f.api.startMoving(ctx, ""); e == nil {
		t.Fatal("another update could start")
	}
	go f.api.WatchTrial(ctx)
	note("") // it cannot be read: still closed
	time.Sleep(1200 * time.Millisecond)
	if !f.api.onTrial() {
		t.Fatal("opened in doubt")
	}
	note(`{"version":"` + model.Version + `"}`)
	for end := time.Now().Add(3 * time.Second); f.api.onTrial() && time.Now().Before(end); {
		time.Sleep(20 * time.Millisecond)
	}
	if out := string(f.call("GET", "/update", "", 200)); !strings.Contains(out, `"trial":false`) || !strings.Contains(out, `"ok":true`) {
		t.Fatal(out)
	}
	if f.api.asleep() || !f.api.barrier.enter() {
		t.Fatal("still closed after being confirmed")
	}
	f.api.barrier.leave()
}

// A copy or a sending holds the door until its last writing.
func TestCopiesHoldTheGate(t *testing.T) {
	f := newTermFixture(t, true)
	f.api.backups.Enter, f.api.backups.Leave = f.api.barrier.enter, f.api.barrier.leave
	if !f.api.backups.Enter() {
		t.Fatal("closed")
	}
	short, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if e := f.api.startMoving(short, ""); !errors.Is(e, errHomeBusy) {
		t.Fatal(e)
	}
	f.api.backups.Leave()
}
