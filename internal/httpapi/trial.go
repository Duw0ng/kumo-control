package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
)

// A version that has just been installed may still be taken back, and with it
// its database; not what it did in other servers. Until whoever installs it
// confirms it, it answers and lets look, but changes nothing and starts nothing
// by itself. The confirmation is the same note that decides which version is
// used after a cut, so the two cannot disagree.

// TrialKey is written by the script of the server, which erases it at the end.
const TrialKey = "home.trial"

const launcherState = "estado.json"

func (a *API) tried(ctx context.Context) (bool, error) {
	switch a.update.method() {
	case "desktop":
		raw, e := os.ReadFile(filepath.Join(a.update.Desktop, launcherState))
		if errors.Is(e, fs.ErrNotExist) {
			return false, nil
		}
		var s struct {
			Trying string `json:"probando"`
		}
		if e == nil {
			e = json.Unmarshal(raw, &s)
		}
		return s.Trying == model.Version, e
	case "server":
		raw, e := a.db.Setting(ctx, TrialKey)
		return string(raw) == model.Version, e
	}
	return false, nil
}

func (a *API) onTrial() bool {
	a.home.mu.Lock()
	defer a.home.mu.Unlock()
	return a.home.trial
}

// WatchTrial opens the door when the version is confirmed. In doubt it stays
// closed: whoever installs it has a limit of time and takes it back.
func (a *API) WatchTrial(ctx context.Context) {
	if !a.onTrial() {
		return
	}
	log.Print("new version on trial: nothing is changed until it is confirmed")
	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	for told := false; ; {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		work, cancel := context.WithTimeout(ctx, 5*time.Second)
		trying, e := a.tried(work)
		if e == nil && !trying {
			e = a.endTrial(work)
		}
		cancel()
		if e != nil && !told {
			told = true
			log.Print("it is not known yet whether the new version was confirmed: ", e)
		}
		if !a.onTrial() {
			log.Print("the new version was confirmed")
			return
		}
	}
}

func (a *API) endTrial(ctx context.Context) error {
	if e := a.settleUpdate(ctx); e != nil {
		return e
	}
	a.home.mu.Lock()
	a.home.trial = false
	a.home.mu.Unlock()
	a.barrier.open()
	return nil
}
