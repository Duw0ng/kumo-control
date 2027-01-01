package monitor

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/remote"
	"github.com/Duw0ng/kumo-control/internal/security"
	"github.com/Duw0ng/kumo-control/internal/store"
)

const (
	sampleEvery  = time.Minute
	checkEvery   = 5 * time.Minute
	keepSamples  = 7 * 24 * time.Hour
	keepAlerts   = 90 * 24 * time.Hour
	certificate  = 14 * 24 * time.Hour
	checkFailure = 2 // consecutive failures before an alert
)

type Store interface {
	store.MonitorStore
	List(context.Context) ([]model.Server, error) // without credentials
	Get(context.Context, string) (model.Server, error)
	Ping(context.Context) error
}

type Service struct {
	Store  Store
	Remote interface {
		WatchUsage(ctx context.Context, s model.Server, key []byte, every time.Duration, emit func(model.LiveSample) error) error
	}
	Vault    *security.Vault
	Notifier *Notifier

	every, look time.Duration // test hooks
}

func dbContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, 10*time.Second)
}

// Run works until ctx ends. It follows changes to the server list by itself.
func (s *Service) Run(ctx context.Context) {
	if s.every == 0 {
		s.every, s.look = sampleEvery, 10*time.Second
	}
	var wg sync.WaitGroup
	defer wg.Wait()
	wg.Add(3)
	go func() { defer wg.Done(); s.Notifier.run(ctx) }()
	go func() { defer wg.Done(); s.watchWeb(ctx) }()
	go func() { defer wg.Done(); s.prune(ctx) }()
	active := map[string]context.CancelFunc{}
	defer func() {
		for _, stop := range active {
			stop()
		}
	}()
	tick := time.NewTicker(s.look)
	defer tick.Stop()
	for {
		wanted := map[string]model.Server{}
		work, cancel := dbContext(ctx)
		// Ping also confirms that this controller still owns the database.
		if e := s.Store.Ping(work); e == nil {
			list, e := s.Store.List(work)
			if e != nil {
				cancel()
				goto wait // keep watching what we had
			}
			for _, server := range list {
				if server.Monitor {
					wanted[server.ID] = server
				}
			}
		}
		cancel()
		for id, stop := range active {
			if _, ok := wanted[id]; !ok {
				stop()
				delete(active, id)
			}
		}
		for id, server := range wanted {
			if active[id] == nil {
				watch, stop := context.WithCancel(ctx)
				active[id] = stop
				wg.Add(1)
				go func() { defer wg.Done(); s.watchServer(watch, server) }()
			}
		}
	wait:
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (s *Service) watchServer(ctx context.Context, server model.Server) {
	t := newTracker()
	for ctx.Err() == nil {
		work, cancel := dbContext(ctx)
		full, e := s.Store.Get(work, server.ID)
		cancel()
		if e != nil {
			sleep(ctx, s.every) // database trouble, or just unlinked
			continue
		}
		server = full
		credential, e := s.Vault.Open(server.ID, server.EncryptedKey)
		if e != nil {
			log.Printf("monitoring %s: credential unavailable", server.ID)
			return
		}
		e = s.Remote.WatchUsage(ctx, server, credential, s.every, func(sample model.LiveSample) error {
			work, cancel := dbContext(ctx)
			defer cancel()
			if e := s.Store.AddSample(work, server.ID, sample); e != nil {
				log.Printf("monitoring %s: sample not stored", server.ID)
			}
			open, e := s.openFor(work, server.ID, "")
			if e != nil {
				return nil // decide with the next sample
			}
			known := []key{}
			for k := range open {
				if k.kind == model.AlertBackup || k.kind == model.AlertRestore || k.kind == model.AlertDeploy {
					continue // belongs to another service
				}
				known = append(known, k)
			}
			s.apply(work, server.Name, model.Alert{ServerID: server.ID}, open, t.observe(sample, known, func(name string) bool {
				stopped, e := s.Store.StoppedByKumo(work, server.ID, name)
				return e == nil && stopped
			}))
			return nil
		})
		clear(credential)
		if ctx.Err() != nil {
			return
		}
		code, _ := remote.ErrorInfo(e)
		work, cancel = dbContext(ctx)
		if open, e := s.openFor(work, server.ID, ""); e == nil {
			s.apply(work, server.Name, model.Alert{ServerID: server.ID}, open, t.failed(code))
		}
		cancel()
		sleep(ctx, s.every)
	}
}

func (s *Service) openFor(ctx context.Context, server, check string) (map[key]int64, error) {
	list, e := s.Store.OpenAlerts(ctx)
	out := map[key]int64{}
	for _, a := range list {
		if a.ServerID == server && a.CheckID == check {
			out[key{a.Kind, a.Target}] = a.ID
		}
	}
	return out, e
}

// apply stores the changes and tells about each of them once.
func (s *Service) apply(ctx context.Context, name string, owner model.Alert, open map[key]int64, verdicts map[key]verdict) {
	for k, v := range verdicts {
		id, already := open[k]
		a := owner
		a.Kind, a.Target, a.Value = k.kind, k.target, v.value
		switch {
		case v.open && !already:
			if added, e := s.Store.OpenAlert(ctx, a); e == nil && added {
				s.Notifier.Send(name, a, true)
			}
		case !v.open && already:
			if s.Store.CloseAlert(ctx, id) == nil {
				s.Notifier.Send(name, a, false)
			}
		}
	}
}

func (s *Service) prune(ctx context.Context) {
	for ctx.Err() == nil {
		work, cancel := context.WithTimeout(ctx, time.Minute)
		now := time.Now().UTC()
		if e := s.Store.PruneMonitor(work, now.Add(-keepSamples), now.Add(-keepAlerts)); e != nil && ctx.Err() == nil {
			log.Print("Old samples could not be removed; retrying in an hour")
		}
		cancel()
		sleep(ctx, time.Hour)
	}
}

func sleep(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}
