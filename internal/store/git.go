package store

import (
	"context"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/jackc/pgx/v5"
)

type GitStore interface {
	AddDeployment(ctx context.Context, d model.Deployment) error
	// Deployments returns the last 20 of a project, newest first.
	Deployments(ctx context.Context, server, project string) ([]model.Deployment, error)
	GitWatches(ctx context.Context) ([]model.GitWatch, error)
	AddGitWatch(ctx context.Context, server, project string) error
	// SaveGitWatch stores the outcome of a check; it never adds a watch.
	SaveGitWatch(ctx context.Context, w model.GitWatch) error
	DeleteGitWatch(ctx context.Context, server, project string) error
	// SetGitHook gives a project a webhook, or removes it with "".
	SetGitHook(ctx context.Context, server, project, hook string) error
	// WakeGitWatch makes the project of a webhook be checked now.
	WakeGitWatch(ctx context.Context, hook string) error
}

const deploymentsKept = 20

func (p *Postgres) AddDeployment(ctx context.Context, d model.Deployment) error {
	_, e := p.pool.Exec(ctx, "INSERT INTO deployments(id,server_id,project,from_commit,to_commit,subject,auto,result,detail) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) ON CONFLICT DO NOTHING", d.ID, d.ServerID, d.Project, d.From, d.To, d.Subject, d.Auto, d.Result, d.Detail)
	if e == nil {
		_, e = p.pool.Exec(ctx, "DELETE FROM deployments WHERE server_id=$1 AND project=$2 AND id NOT IN (SELECT id FROM deployments WHERE server_id=$1 AND project=$2 ORDER BY at DESC LIMIT $3)", d.ServerID, d.Project, deploymentsKept)
	}
	return e
}
func (p *Postgres) Deployments(ctx context.Context, server, project string) ([]model.Deployment, error) {
	rows, e := p.pool.Query(ctx, "SELECT id,server_id,project,from_commit,to_commit,subject,auto,result,detail,at FROM deployments WHERE server_id=$1 AND project=$2 ORDER BY at DESC", server, project)
	if e != nil {
		return nil, e
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (d model.Deployment, e error) {
		e = r.Scan(&d.ID, &d.ServerID, &d.Project, &d.From, &d.To, &d.Subject, &d.Auto, &d.Result, &d.Detail, &d.At)
		return d, e
	})
}
func (p *Postgres) GitWatches(ctx context.Context) ([]model.GitWatch, error) {
	rows, e := p.pool.Query(ctx, "SELECT server_id,project,next_at,checked_at,failed_commit,error,failures,hook FROM git_watches ORDER BY next_at")
	if e != nil {
		return nil, e
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (w model.GitWatch, e error) {
		e = r.Scan(&w.ServerID, &w.Project, &w.NextAt, &w.CheckedAt, &w.Failed, &w.Error, &w.Failures, &w.Hook)
		w.Hooked = w.Hook != ""
		return w, e
	})
}
func (p *Postgres) AddGitWatch(ctx context.Context, server, project string) error {
	_, e := p.pool.Exec(ctx, "INSERT INTO git_watches(server_id,project,next_at) VALUES($1,$2,$3) ON CONFLICT DO NOTHING", server, project, time.Now())
	return e
}
func (p *Postgres) SaveGitWatch(ctx context.Context, w model.GitWatch) error {
	_, e := p.pool.Exec(ctx, "UPDATE git_watches SET next_at=$3,checked_at=$4,failed_commit=$5,error=$6,failures=$7 WHERE server_id=$1 AND project=$2", w.ServerID, w.Project, w.NextAt, w.CheckedAt, w.Failed, w.Error, w.Failures)
	return e
}
func (p *Postgres) DeleteGitWatch(ctx context.Context, server, project string) error {
	_, e := p.pool.Exec(ctx, "DELETE FROM git_watches WHERE server_id=$1 AND project=$2", server, project)
	if e == nil {
		_, e = p.pool.Exec(ctx, "UPDATE alerts SET closed_at=now() WHERE server_id=$1 AND kind=$2 AND target=$3 AND closed_at IS NULL", server, model.AlertDeploy, project)
	}
	return e
}
func (p *Postgres) SetGitHook(ctx context.Context, server, project, hook string) error {
	tag, e := p.pool.Exec(ctx, "UPDATE git_watches SET hook=$3 WHERE server_id=$1 AND project=$2", server, project, hook)
	if e == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return e
}
func (p *Postgres) WakeGitWatch(ctx context.Context, hook string) error {
	_, e := p.pool.Exec(ctx, "UPDATE git_watches SET next_at=now() WHERE hook=$1 AND hook<>'' AND next_at>now()", hook)
	return e
}
