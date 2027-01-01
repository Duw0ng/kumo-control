package store

import (
	"context"
	"errors"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/jackc/pgx/v5"
)

// activeStatus lists every state that reserves a server. Pending steps count,
// so nothing can slip in between two steps of a project action.
const activeStatus = "('pending','queued','running','verifying')"

// EnqueueBatch stores the whole intent before anything is sent. All jobs belong
// to one server and one batch.
func (p *Postgres) EnqueueBatch(ctx context.Context, list []model.Job) error {
	if len(list) == 0 {
		return errors.New("empty batch")
	}
	if e := p.lease.check(ctx); e != nil {
		return e
	}
	tx, e := p.pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	first := list[0]
	if e = admit(ctx, tx, first.ServerID); e != nil {
		return e
	}
	for _, j := range list {
		if _, e = tx.Exec(ctx, `INSERT INTO container_jobs(id,server_id,container_id,container_name,action,status,created_at,updated_at,default_timeout_ack,batch,project,step,steps,actor)
 VALUES($1,$2,$3,$4,$5,'pending',$6,$6,$7,$8,$9,$10,$11,$12)`, j.ID, j.ServerID, j.ContainerID, j.ContainerName, j.Action, j.CreatedAt, j.DefaultTimeoutAcknowledged, j.Batch, j.Project, j.Step, j.Steps, actor(j)); e != nil {
			return e
		}
	}
	if _, e = tx.Exec(ctx, "INSERT INTO audit_events(actor,action,server_id,target,result) VALUES($4,$1,$2,$3,'requested')", "project."+first.Action, first.ServerID, first.Project, actor(first)); e != nil {
		return e
	}
	return tx.Commit(ctx)
}

// admit locks the server and checks that a new action may start on it.
func admit(ctx context.Context, tx pgx.Tx, server string) error {
	var allowed, busy bool
	e := tx.QueryRow(ctx, "SELECT control FROM servers WHERE id=$1 FOR UPDATE", server).Scan(&allowed)
	if errors.Is(e, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if e != nil {
		return e
	}
	if !allowed {
		return ErrControlDisabled
	}
	if e = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM container_jobs WHERE server_id=$1 AND status IN "+activeStatus+")", server).Scan(&busy); e != nil {
		return e
	}
	if busy {
		return ErrJobConflict
	}
	return nil
}

// PromoteJob turns a pending step into a queued job and audits it. A step that
// is no longer pending returns ErrJobConflict.
func (p *Postgres) PromoteJob(ctx context.Context, id string) error {
	if e := p.lease.check(ctx); e != nil {
		return e
	}
	tag, e := p.pool.Exec(ctx, `WITH promoted AS (
 UPDATE container_jobs SET status='queued',updated_at=now() WHERE id=$1 AND status='pending' RETURNING server_id,container_id,action,actor)
 INSERT INTO audit_events(actor,action,server_id,target,result)
 SELECT actor,'container.'||action,server_id,container_id,'requested' FROM promoted`, id)
	if e == nil && tag.RowsAffected() != 1 {
		return ErrJobConflict
	}
	return e
}

// CancelBatch closes the steps that were not sent yet and returns one of them.
// ErrNotFound means there was nothing left to cancel.
func (p *Postgres) CancelBatch(ctx context.Context, batch, detail string) (model.Job, error) {
	if batch == "" {
		return model.Job{}, ErrNotFound
	}
	return scanJob(p.pool.QueryRow(ctx, `WITH cancelled AS (
 UPDATE container_jobs SET status='failed',detail=$2,updated_at=now() WHERE batch=$1 AND status='pending' RETURNING *)
 SELECT `+jobColumns+` FROM cancelled ORDER BY step LIMIT 1`, batch, detail))
}

// Prune deletes audit events and finished jobs older than the given time.
func (p *Postgres) Prune(ctx context.Context, before time.Time) (int64, error) {
	if e := p.lease.check(ctx); e != nil {
		return 0, e
	}
	events, e := p.pool.Exec(ctx, "DELETE FROM audit_events WHERE at < $1", before)
	if e != nil {
		return 0, e
	}
	old, e := p.pool.Exec(ctx, "DELETE FROM container_jobs WHERE updated_at < $1 AND status NOT IN "+activeStatus, before)
	return events.RowsAffected() + old.RowsAffected(), e
}
