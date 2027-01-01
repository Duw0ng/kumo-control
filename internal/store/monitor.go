package store

import (
	"context"
	"errors"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/jackc/pgx/v5"
)

// MonitorStore is the part of the store that monitoring uses.
type MonitorStore interface {
	SetMonitor(ctx context.Context, server string, enabled bool) error
	AddSample(ctx context.Context, server string, s model.LiveSample) error
	History(ctx context.Context, server, container string, span time.Duration, interval int) (model.History, error)
	OpenAlerts(ctx context.Context) ([]model.Alert, error)
	Alerts(ctx context.Context) ([]model.Alert, error)
	OpenAlert(ctx context.Context, a model.Alert) (bool, error)
	CloseAlert(ctx context.Context, id int64) error
	StoppedByKumo(ctx context.Context, server, name string) (bool, error)
	Checks(ctx context.Context) ([]model.WebCheck, error)
	AddCheck(ctx context.Context, c model.WebCheck) error
	SaveCheck(ctx context.Context, c model.WebCheck) error
	DeleteCheck(ctx context.Context, id string) error
	Setting(ctx context.Context, key string) ([]byte, error)
	SetSetting(ctx context.Context, key string, value []byte) error
	PruneMonitor(ctx context.Context, samples, alerts time.Time) error
}

const MaxChecks = 20

var ErrLimit = errors.New("limit reached")

func (p *Postgres) SetMonitor(ctx context.Context, server string, enabled bool) error {
	tag, e := p.pool.Exec(ctx, "UPDATE servers SET monitor=$2 WHERE id=$1", server, enabled)
	if e == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if e == nil && !enabled {
		// Nobody watches these conditions any more, so they cannot stay open.
		_, e = p.pool.Exec(ctx, "UPDATE alerts SET closed_at=now() WHERE server_id=$1 AND closed_at IS NULL AND kind<>$2 AND kind<>$3 AND kind<>$4", server, model.AlertBackup, model.AlertDeploy, model.AlertRestore)
	}
	return e
}

func (p *Postgres) AddSample(ctx context.Context, server string, s model.LiveSample) error {
	b := &pgx.Batch{}
	m := s.Metrics
	usage := func(u *model.Usage) (used, total any) {
		if u == nil {
			return nil, nil
		}
		return int64(u.Used), int64(u.Total)
	}
	var received, sent any
	if m.Network != nil {
		received, sent = m.Network.Received, m.Network.Sent
	}
	memory, memoryTotal := usage(m.Memory)
	disk, diskTotal := usage(m.Disk)
	b.Queue("INSERT INTO samples(server_id,at,cpu,memory,memory_total,disk,disk_total,temperature,received,sent) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) ON CONFLICT DO NOTHING", server, m.SampledAt, m.CPU, memory, memoryTotal, disk, diskTotal, m.Temperature, received, sent)
	names := map[string]string{}
	for _, c := range s.States {
		names[c.ID] = c.Name
	}
	for _, c := range s.Containers {
		if name := names[c.ID]; name != "" {
			b.Queue("INSERT INTO container_samples(server_id,name,at,cpu,memory) VALUES($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING", server, name, m.SampledAt, c.CPU, int64(c.Memory))
		}
	}
	return p.pool.SendBatch(ctx, b).Close()
}

func (p *Postgres) History(ctx context.Context, server, container string, span time.Duration, interval int) (model.History, error) {
	out := model.History{Interval: interval, Points: []model.Point{}, Containers: []string{}}
	since := time.Now().UTC().Add(-span)
	bucket := "date_bin(make_interval(secs => $3), at, 'epoch') AS bucket, avg(cpu)::float8, max(cpu)::float8, avg(memory)::float8, "
	args := []any{server, since, interval}
	query := "SELECT " + bucket + "max(memory_total)::float8, avg(disk)::float8, max(disk_total)::float8, max(temperature)::float8, avg(received)::float8, avg(sent)::float8 FROM samples WHERE server_id=$1 AND at >= $2 GROUP BY bucket ORDER BY bucket"
	if container != "" {
		query = "SELECT " + bucket + "NULL::float8, NULL::float8, NULL::float8, NULL::float8, NULL::float8, NULL::float8 FROM container_samples WHERE server_id=$1 AND at >= $2 AND name=$4 GROUP BY bucket ORDER BY bucket"
		args = append(args, container)
	}
	rows, e := p.pool.Query(ctx, query, args...)
	if e != nil {
		return out, e
	}
	for rows.Next() {
		var v model.Point
		if e = rows.Scan(&v.At, &v.CPU, &v.CPUMax, &v.Memory, &v.Total, &v.Disk, &v.DiskMax, &v.Temperature, &v.Received, &v.Sent); e != nil {
			rows.Close()
			return out, e
		}
		out.Points = append(out.Points, v)
	}
	if e = rows.Err(); e != nil {
		return out, e
	}
	names, e := p.pool.Query(ctx, "SELECT DISTINCT name FROM container_samples WHERE server_id=$1 AND at >= $2 ORDER BY name", server, since)
	if e != nil {
		return out, e
	}
	list, e := pgx.CollectRows(names, pgx.RowTo[string])
	if list != nil {
		out.Containers = list
	}
	return out, e
}

const alertColumns = "id,COALESCE(server_id,''),COALESCE(check_id,''),kind,target,value,opened_at,closed_at"

func (p *Postgres) alerts(ctx context.Context, where string) ([]model.Alert, error) {
	rows, e := p.pool.Query(ctx, "SELECT "+alertColumns+" FROM alerts "+where)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []model.Alert{}
	for rows.Next() {
		var a model.Alert
		if e = rows.Scan(&a.ID, &a.ServerID, &a.CheckID, &a.Kind, &a.Target, &a.Value, &a.OpenedAt, &a.ClosedAt); e != nil {
			return nil, e
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
func (p *Postgres) OpenAlerts(ctx context.Context) ([]model.Alert, error) {
	return p.alerts(ctx, "WHERE closed_at IS NULL")
}

// Alerts returns the open ones first and then the most recent closed ones.
func (p *Postgres) Alerts(ctx context.Context) ([]model.Alert, error) {
	return p.alerts(ctx, "ORDER BY (closed_at IS NULL) DESC, opened_at DESC LIMIT 100")
}

// OpenAlert reports whether the alert is new. One that is already open is left
// as it is, so nobody is told twice.
func (p *Postgres) OpenAlert(ctx context.Context, a model.Alert) (bool, error) {
	tag, e := p.pool.Exec(ctx, "INSERT INTO alerts(server_id,check_id,kind,target,value) VALUES(NULLIF($1,''),NULLIF($2,''),$3,$4,$5) ON CONFLICT DO NOTHING", a.ServerID, a.CheckID, a.Kind, a.Target, a.Value)
	return e == nil && tag.RowsAffected() == 1, e
}
func (p *Postgres) CloseAlert(ctx context.Context, id int64) error {
	_, e := p.pool.Exec(ctx, "UPDATE alerts SET closed_at=now() WHERE id=$1 AND closed_at IS NULL", id)
	return e
}

// StoppedByKumo tells whether the last action on the container was a stop, or
// one is in progress: the container is down on purpose.
func (p *Postgres) StoppedByKumo(ctx context.Context, server, name string) (bool, error) {
	var action, status string
	e := p.pool.QueryRow(ctx, "SELECT action,status FROM container_jobs WHERE server_id=$1 AND container_name=$2 AND status<>'failed' AND status<>'pending' ORDER BY updated_at DESC LIMIT 1", server, name).Scan(&action, &status)
	if errors.Is(e, pgx.ErrNoRows) {
		return false, nil
	}
	busy := status == model.JobQueued || status == model.JobRunning || status == model.JobVerifying
	return action == "stop" || busy, e
}

func (p *Postgres) Checks(ctx context.Context) ([]model.WebCheck, error) {
	rows, e := p.pool.Query(ctx, "SELECT id,url,checked_at,ok,status,millis,error,cert_expires,failures FROM web_checks ORDER BY url")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []model.WebCheck{}
	for rows.Next() {
		var c model.WebCheck
		if e = rows.Scan(&c.ID, &c.URL, &c.CheckedAt, &c.OK, &c.Status, &c.Millis, &c.Error, &c.CertExpires, &c.Failures); e != nil {
			return nil, e
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
func (p *Postgres) AddCheck(ctx context.Context, c model.WebCheck) error {
	tag, e := p.pool.Exec(ctx, "INSERT INTO web_checks(id,url) SELECT $1,$2 WHERE (SELECT count(*) FROM web_checks) < $3 ON CONFLICT(url) DO NOTHING", c.ID, c.URL, MaxChecks)
	if e == nil && tag.RowsAffected() == 0 {
		return ErrLimit
	}
	return e
}
func (p *Postgres) SaveCheck(ctx context.Context, c model.WebCheck) error {
	_, e := p.pool.Exec(ctx, "UPDATE web_checks SET checked_at=$2,ok=$3,status=$4,millis=$5,error=$6,cert_expires=$7,failures=$8 WHERE id=$1", c.ID, c.CheckedAt, c.OK, c.Status, c.Millis, c.Error, c.CertExpires, c.Failures)
	return e
}
func (p *Postgres) DeleteCheck(ctx context.Context, id string) error {
	tag, e := p.pool.Exec(ctx, "DELETE FROM web_checks WHERE id=$1", id)
	if e == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return e
}

// Setting returns nil when the key is not set. Secrets arrive encrypted.
func (p *Postgres) Setting(ctx context.Context, key string) ([]byte, error) {
	var value []byte
	e := p.pool.QueryRow(ctx, "SELECT value FROM settings WHERE key=$1", key).Scan(&value)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil, nil
	}
	return value, e
}
func (p *Postgres) SetSetting(ctx context.Context, key string, value []byte) error {
	if value == nil {
		_, e := p.pool.Exec(ctx, "DELETE FROM settings WHERE key=$1", key)
		return e
	}
	_, e := p.pool.Exec(ctx, "INSERT INTO settings(key,value) VALUES($1,$2) ON CONFLICT(key) DO UPDATE SET value=EXCLUDED.value", key, value)
	return e
}
func (p *Postgres) PruneMonitor(ctx context.Context, samples, alerts time.Time) error {
	b := &pgx.Batch{}
	b.Queue("DELETE FROM samples WHERE at < $1", samples)
	b.Queue("DELETE FROM container_samples WHERE at < $1", samples)
	b.Queue("DELETE FROM alerts WHERE closed_at < $1", alerts)
	return p.pool.SendBatch(ctx, b).Close()
}
