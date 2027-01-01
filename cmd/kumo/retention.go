package main

import (
	"context"
	"errors"
	"log"
	"strconv"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/store"
)

// retentionDays reads how long audit events and finished jobs are kept. Zero
// keeps them forever. The minimum avoids erasing recent evidence by mistake.
func retentionDays(raw string) (int, error) {
	n, e := strconv.Atoi(raw)
	if e != nil || n < 0 || n > 36500 || (n > 0 && n < 30) {
		return 0, errors.New("KUMO_AUDIT_RETENTION_DAYS must be 0 (keep forever) or 30 to 36500")
	}
	return n, nil
}

func keepRecent(ctx context.Context, db *store.Postgres, days int) {
	if days == 0 {
		return
	}
	tick := time.NewTicker(24 * time.Hour)
	defer tick.Stop()
	for {
		work, cancel := context.WithTimeout(ctx, time.Minute)
		n, e := db.Prune(work, time.Now().UTC().AddDate(0, 0, -days))
		if e == nil && n > 0 {
			// The cleanup itself leaves a trace.
			e = db.Audit(work, model.Audit{Actor: "system", Action: "audit.prune", Target: strconv.FormatInt(n, 10), Result: "ok"})
		}
		cancel()
		if e != nil && ctx.Err() == nil {
			log.Print("Old audit events could not be removed; retrying tomorrow")
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
