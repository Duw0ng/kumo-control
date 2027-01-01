package store

import (
	"context"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/jackc/pgx/v5"
)

type BackupStore interface {
	SetBackup(ctx context.Context, server string, enabled bool) error
	Backups(ctx context.Context) ([]model.Backup, error)
	AddBackup(ctx context.Context, b model.Backup) error
	FinishBackup(ctx context.Context, b model.Backup) error
	DeleteBackup(ctx context.Context, id string) error
	// SetOffsite records that a second destination has the copy.
	SetOffsite(ctx context.Context, id, destination, name string) error
	SetTested(ctx context.Context, id string, t model.Tested) error
	// InterruptBackups closes copies left unfinished by a previous run.
	InterruptBackups(ctx context.Context) error
	BackupPlans(ctx context.Context) ([]model.BackupPlan, error)
	SetBackupPlan(ctx context.Context, p model.BackupPlan) error
	DeleteBackupPlan(ctx context.Context, server, container string, files bool) error
}

// list avoids sending NULL to a column that does not take it.
func list(paths []string) []string {
	if paths == nil {
		return []string{}
	}
	return paths
}

func (p *Postgres) SetBackup(ctx context.Context, server string, enabled bool) error {
	tag, e := p.pool.Exec(ctx, "UPDATE servers SET backup=$2 WHERE id=$1", server, enabled)
	if e == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if e == nil && !enabled {
		// Without permission a plan could only fail every hour.
		if _, e = p.pool.Exec(ctx, "DELETE FROM backup_plans WHERE server_id=$1", server); e == nil {
			_, e = p.pool.Exec(ctx, "UPDATE alerts SET closed_at=now() WHERE server_id=$1 AND kind IN ($2,$3) AND closed_at IS NULL", server, model.AlertBackup, model.AlertRestore)
		}
	}
	return e
}
func (p *Postgres) Backups(ctx context.Context) ([]model.Backup, error) {
	rows, e := p.pool.Query(ctx, "SELECT id,server_id,server_name,container,engine,paths,scheduled,status,error,size,dump_size,started_at,finished_at,offsite_dest,offsite_name,tested FROM backups ORDER BY started_at DESC LIMIT 5000")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []model.Backup{}
	for rows.Next() {
		var b model.Backup
		if e = rows.Scan(&b.ID, &b.ServerID, &b.ServerName, &b.Container, &b.Engine, &b.Paths, &b.Scheduled, &b.Status, &b.Error, &b.Size, &b.DumpSize, &b.StartedAt, &b.FinishedAt, &b.OffsiteDest, &b.OffsiteName, &b.Tested); e != nil {
			return nil, e
		}
		out = append(out, b)
	}
	return out, rows.Err()
}
func (p *Postgres) AddBackup(ctx context.Context, b model.Backup) error {
	if e := p.lease.check(ctx); e != nil {
		return e
	}
	_, e := p.pool.Exec(ctx, "INSERT INTO backups(id,server_id,server_name,container,engine,scheduled,status,started_at,paths) VALUES($1,$2,$3,$4,$5,$6,'running',$7,$8)", b.ID, b.ServerID, b.ServerName, b.Container, b.Engine, b.Scheduled, b.StartedAt, list(b.Paths))
	return e
}
func (p *Postgres) FinishBackup(ctx context.Context, b model.Backup) error {
	_, e := p.pool.Exec(ctx, "UPDATE backups SET status=$2,error=$3,size=$4,dump_size=$5,finished_at=now() WHERE id=$1", b.ID, b.Status, b.Error, b.Size, b.DumpSize)
	if e == nil && b.Status == model.BackupFailed {
		// Failed copies have no file; a plan failing for weeks must not bury the good ones.
		_, e = p.pool.Exec(ctx, `DELETE FROM backups WHERE status='failed' AND server_id=$1 AND container=$2 AND (engine='files')=$3 AND id NOT IN
 (SELECT id FROM backups WHERE status='failed' AND server_id=$1 AND container=$2 AND (engine='files')=$3 ORDER BY started_at DESC LIMIT 10)`, b.ServerID, b.Container, b.Engine == model.EngineFiles)
	}
	return e
}
func (p *Postgres) SetOffsite(ctx context.Context, id, destination, name string) error {
	_, e := p.pool.Exec(ctx, "UPDATE backups SET offsite_dest=$2,offsite_name=$3 WHERE id=$1", id, destination, name)
	return e
}
func (p *Postgres) SetTested(ctx context.Context, id string, t model.Tested) error {
	_, e := p.pool.Exec(ctx, "UPDATE backups SET tested=$2 WHERE id=$1", id, t)
	return e
}
func (p *Postgres) DeleteBackup(ctx context.Context, id string) error {
	tag, e := p.pool.Exec(ctx, "DELETE FROM backups WHERE id=$1 AND status<>'running'", id)
	if e == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return e
}
func (p *Postgres) InterruptBackups(ctx context.Context) error {
	_, e := p.pool.Exec(ctx, "UPDATE backups SET status='failed',error='interrupted',finished_at=now() WHERE status='running'")
	return e
}
func (p *Postgres) BackupPlans(ctx context.Context) ([]model.BackupPlan, error) {
	rows, e := p.pool.Query(ctx, "SELECT server_id,container,keep,next_at,files,paths FROM backup_plans ORDER BY container,files")
	if e != nil {
		return nil, e
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (b model.BackupPlan, e error) {
		e = r.Scan(&b.ServerID, &b.Container, &b.Keep, &b.NextAt, &b.Files, &b.Paths)
		return b, e
	})
}
func (p *Postgres) SetBackupPlan(ctx context.Context, b model.BackupPlan) error {
	if b.NextAt.IsZero() {
		b.NextAt = time.Now()
	}
	_, e := p.pool.Exec(ctx, "INSERT INTO backup_plans(server_id,container,keep,next_at,files,paths) VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT(server_id,container,files) DO UPDATE SET keep=EXCLUDED.keep,next_at=EXCLUDED.next_at,paths=EXCLUDED.paths", b.ServerID, b.Container, b.Keep, b.NextAt, b.Files, list(b.Paths))
	return e
}
func (p *Postgres) DeleteBackupPlan(ctx context.Context, server, container string, files bool) error {
	tag, e := p.pool.Exec(ctx, "DELETE FROM backup_plans WHERE server_id=$1 AND container=$2 AND files=$3", server, container, files)
	if e == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if e == nil {
		_, e = p.pool.Exec(ctx, "UPDATE alerts SET closed_at=now() WHERE server_id=$1 AND kind IN ($2,$4) AND target=$3 AND closed_at IS NULL", server, model.AlertBackup, model.BackupTarget(container, files), model.AlertRestore)
	}
	return e
}
