package store

import (
	"context"
	"errors"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/jackc/pgx/v5"
)

const jobColumns = "id,server_id,container_id,action,status,detail,observed_state,created_at,updated_at,container_name,default_timeout_ack,error_code,error_message,batch,project,step,steps,auto,actor"

func jobAudit(action string) string {
	if model.ComposeJob(action) {
		return "project." + action
	}
	return "container." + action
}

// actor tells apart what Kumo did by itself, which someone allowed before.
func actor(j model.Job) string {
	if j.Auto {
		return "kumo"
	}
	if j.Actor != "" {
		return j.Actor
	}
	return "admin"
}

func scanJob(row interface{ Scan(...any) error }) (model.Job, error) {
	var j model.Job
	e := row.Scan(&j.ID, &j.ServerID, &j.ContainerID, &j.Action, &j.Status, &j.Detail, &j.ObservedState, &j.CreatedAt, &j.UpdatedAt, &j.ContainerName, &j.DefaultTimeoutAcknowledged, &j.ErrorCode, &j.ErrorMessage, &j.Batch, &j.Project, &j.Step, &j.Steps, &j.Auto, &j.Actor)
	if errors.Is(e, pgx.ErrNoRows) {
		e = ErrNotFound
	}
	return j, e
}

// EnqueueJob atomically stores the operator's intent and the job. The
// server row lock also serializes permission edits / unlinks with admission.
func (p *Postgres) EnqueueJob(ctx context.Context, j model.Job) error {
	if e := p.lease.check(ctx); e != nil {
		return e
	}
	tx, e := p.pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if e = admit(ctx, tx, j.ServerID); e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO container_jobs(id,server_id,container_id,action,status,created_at,updated_at,default_timeout_ack,project,auto,actor)
 VALUES($1,$2,$3,$4,'queued',$5,$5,$6,$7,$8,$9)`, j.ID, j.ServerID, j.ContainerID, j.Action, j.CreatedAt, j.DefaultTimeoutAcknowledged, j.Project, j.Auto, actor(j)); e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, "INSERT INTO audit_events(actor,action,server_id,target,result) VALUES($4,$1,$2,$3,'requested')", jobAudit(j.Action), j.ServerID, j.ContainerID, actor(j)); e != nil {
		return e
	}
	return tx.Commit(ctx)
}

func (p *Postgres) TransitionJob(ctx context.Context, id, from, to string) error {
	if !(from == model.JobQueued && to == model.JobRunning || from == model.JobRunning && to == model.JobVerifying) {
		return errors.New("invalid job transition")
	}
	tag, e := p.pool.Exec(ctx, "UPDATE container_jobs SET status=$3, updated_at=now() WHERE id=$1 AND status=$2", id, from, to)
	if e == nil && tag.RowsAffected() != 1 {
		return ErrJobConflict
	}
	return e
}

// FinishJob commits the final state and final audit together, never
// advertising success when the audit could not be saved.
func (p *Postgres) FinishJob(ctx context.Context, j model.Job) error {
	result := "unknown"
	switch j.Status {
	case model.JobSucceeded:
		result = "ok"
		if j.Detail == model.DetailForced || j.Detail == model.DetailOOM {
			result = "forced"
		}
	case model.JobFailed:
		result = "failed"
	case model.JobUnknown:
	default:
		return errors.New("invalid terminal job status")
	}
	tx, e := p.pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	tag, e := tx.Exec(ctx, `UPDATE container_jobs SET status=$2,detail=$3,observed_state=$4,container_name=CASE WHEN $5<>'' THEN $5 ELSE container_name END,error_code=$6,error_message=$7,updated_at=now()
 WHERE id=$1 AND status IN ('queued','running','verifying')`, j.ID, j.Status, j.Detail, j.ObservedState, j.ContainerName, j.ErrorCode, j.ErrorMessage)
	if e != nil {
		return e
	}
	if tag.RowsAffected() == 0 {
		// An ambiguous commit may be retried; do not duplicate the audit entry.
		var status, detail, observed, code, message string
		if e = tx.QueryRow(ctx, "SELECT status,detail,observed_state,error_code,error_message FROM container_jobs WHERE id=$1", j.ID).Scan(&status, &detail, &observed, &code, &message); e != nil {
			return e
		}
		if status == j.Status && detail == j.Detail && observed == j.ObservedState && code == j.ErrorCode && message == j.ErrorMessage {
			return tx.Commit(ctx)
		}
		return ErrJobConflict
	}
	if _, e = tx.Exec(ctx, "INSERT INTO audit_events(actor,action,server_id,target,result) VALUES($5,$1,$2,$3,$4)", jobAudit(j.Action), j.ServerID, j.ContainerID, result, actor(j)); e != nil {
		return e
	}
	return tx.Commit(ctx)
}
func (p *Postgres) GetJob(ctx context.Context, id string) (model.Job, error) {
	return scanJob(p.pool.QueryRow(ctx, "SELECT "+jobColumns+" FROM container_jobs WHERE id=$1", id))
}
func (p *Postgres) ListJobs(ctx context.Context) ([]model.Job, error) {
	rows, e := p.pool.Query(ctx, "SELECT "+jobColumns+" FROM container_jobs ORDER BY (status IN "+activeStatus+") DESC, created_at DESC, step LIMIT 100")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []model.Job{}
	for rows.Next() {
		j, e := scanJob(rows)
		if e != nil {
			return nil, e
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

// Called only when a new controller owns the database. Never replays a
// potentially applied mutation after a crash; the operator must inspect it.
func (p *Postgres) RecoverJobs(ctx context.Context) error {
	// Steps never sent were not audited as actions, so they add no outcome.
	if _, e := p.pool.Exec(ctx, "UPDATE container_jobs SET status='failed',detail='batch_interrupted',updated_at=now() WHERE status='pending'"); e != nil {
		return e
	}
	_, e := p.pool.Exec(ctx, `WITH interrupted AS (
 UPDATE container_jobs SET status=CASE WHEN status='queued' THEN 'failed' ELSE 'unknown' END,
 detail=CASE WHEN status='queued' THEN 'interrupted_before_dispatch' ELSE 'interrupted' END,
 updated_at=now() WHERE status IN ('queued','running','verifying')
 RETURNING server_id,container_id,action,status,actor)
 INSERT INTO audit_events(actor,action,server_id,target,result)
 SELECT actor,CASE WHEN action IN ('apply','pull','rebuild','update','release','down','clone','move') THEN 'project.' ELSE 'container.' END||action,server_id,container_id,CASE WHEN status='failed' THEN 'failed' ELSE 'unknown' END FROM interrupted`)
	return e
}

func (p *Postgres) SetJobName(ctx context.Context, id, name string) error {
	tag, e := p.pool.Exec(ctx, "UPDATE container_jobs SET container_name=$2,updated_at=now() WHERE id=$1 AND status='running'", id, name)
	if e == nil && tag.RowsAffected() != 1 {
		return ErrJobConflict
	}
	return e
}
