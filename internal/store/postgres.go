package store

import (
	"context"
	"errors"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrNotFound        = errors.New("not found")
	ErrJobConflict     = errors.New("another action is active on this server")
	ErrControlDisabled = errors.New("container control disabled")
)

type Store interface {
	MonitorStore
	BackupStore
	GitStore
	UserStore
	AssetStore
	List(context.Context) ([]model.Server, error)
	Get(context.Context, string) (model.Server, error)
	Add(context.Context, model.Server) error
	SetControl(context.Context, string, bool) error
	SetTerminal(context.Context, string, bool) error
	// Protections returns the explicit choices of a server by container name.
	Protections(ctx context.Context, server string) (map[string]bool, error)
	SetProtection(ctx context.Context, server, name string, protected bool) error
	Delete(context.Context, string) error
	Audit(context.Context, model.Audit) error
	// Audits returns up to 100 events older than before (0 means newest).
	Audits(ctx context.Context, before int64) ([]model.Audit, error)
	Ping(context.Context) error
	SetJobName(context.Context, string, string) error
	EnqueueJob(context.Context, model.Job) error
	EnqueueBatch(context.Context, []model.Job) error
	PromoteJob(ctx context.Context, id string) error
	CancelBatch(ctx context.Context, batch, detail string) (model.Job, error)
	TransitionJob(context.Context, string, string, string) error
	FinishJob(context.Context, model.Job) error
	GetJob(context.Context, string) (model.Job, error)
	ListJobs(context.Context) ([]model.Job, error)
}
type Postgres struct {
	pool  *pgxpool.Pool
	lease *lease
}

func Open(ctx context.Context, url string) (*Postgres, error) {
	cfg, e := pgxpool.ParseConfig(url)
	if e != nil {
		return nil, e
	}
	if cfg.MaxConns < 2 {
		return nil, errors.New("database pool requires at least two connections")
	}
	p, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		return nil, e
	}
	// v0.1 supports one controller per database: two live instances would
	// recover each other's jobs. See lease.go.
	l := &lease{pool: p, done: make(chan struct{})}
	if e = l.first(ctx); e != nil {
		p.Close()
		return nil, e
	}
	watchCtx, stop := context.WithCancel(context.Background())
	l.stop = stop
	go l.watch(watchCtx)
	s := &Postgres{pool: p, lease: l}
	if e = s.migrate(ctx); e != nil {
		s.Close()
		return nil, e
	}
	return s, nil
}
func (p *Postgres) Close() {
	if p.lease != nil {
		p.lease.close()
	}
	p.pool.Close()
}
func (p *Postgres) migrate(ctx context.Context) error {
	tx, e := p.pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	// Serialize migrations across accidental concurrent startups.
	if _, e = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(772103)"); e != nil {
		return e
	}
	// Bootstrap the migration ledger, then run each numbered migration once.
	if _, e = tx.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (version integer PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now())`); e != nil {
		return e
	}
	migrations := [][]string{
		{
			`CREATE TABLE IF NOT EXISTS servers (
 id text PRIMARY KEY, name text NOT NULL, host text NOT NULL, port integer NOT NULL CHECK(port BETWEEN 1 AND 65535),
 username text NOT NULL, fingerprint text NOT NULL, encrypted_key bytea NOT NULL,
 control boolean NOT NULL DEFAULT false, created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(host,port,username))`,
			`CREATE TABLE IF NOT EXISTS audit_events (
 id bigserial PRIMARY KEY, at timestamptz NOT NULL DEFAULT now(), actor text NOT NULL,
 action text NOT NULL, server_id text NOT NULL, target text NOT NULL, result text NOT NULL)`,
		},
		{
			`CREATE TABLE IF NOT EXISTS container_jobs (
 id text PRIMARY KEY, server_id text NOT NULL, container_id text NOT NULL,
 action text NOT NULL CHECK(action IN ('start','stop','restart','unpause')),
 status text NOT NULL CHECK(status IN ('queued','running','verifying','succeeded','failed','unknown')),
 detail text NOT NULL DEFAULT '', observed_state text NOT NULL DEFAULT '',
 created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now())`,
			`CREATE UNIQUE INDEX IF NOT EXISTS container_jobs_one_active_per_server ON container_jobs(server_id)
 WHERE status IN ('queued','running','verifying')`,
			`CREATE INDEX IF NOT EXISTS container_jobs_recent ON container_jobs(created_at DESC)`,
		},
		{
			`ALTER TABLE container_jobs ADD COLUMN IF NOT EXISTS container_name text NOT NULL DEFAULT ''`,
			`ALTER TABLE container_jobs ADD COLUMN IF NOT EXISTS default_timeout_ack boolean NOT NULL DEFAULT false`,
			`ALTER TABLE container_jobs ADD COLUMN IF NOT EXISTS error_code text NOT NULL DEFAULT ''`,
			`ALTER TABLE container_jobs ADD COLUMN IF NOT EXISTS error_message text NOT NULL DEFAULT ''`,
			`ALTER TABLE audit_events ADD COLUMN IF NOT EXISTS source_ip text NOT NULL DEFAULT ''`,
		},
		{
			`ALTER TABLE servers ADD COLUMN IF NOT EXISTS terminal boolean NOT NULL DEFAULT false`,
		},
		{
			// Keyed by name: recreating a container changes its ID.
			`CREATE TABLE IF NOT EXISTS container_protection (
 server_id text NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
 name text NOT NULL, protected boolean NOT NULL, PRIMARY KEY(server_id, name))`,
		},
		{
			`ALTER TABLE container_jobs ADD COLUMN IF NOT EXISTS batch text NOT NULL DEFAULT ''`,
			`ALTER TABLE container_jobs ADD COLUMN IF NOT EXISTS project text NOT NULL DEFAULT ''`,
			`ALTER TABLE container_jobs ADD COLUMN IF NOT EXISTS step integer NOT NULL DEFAULT 0`,
			`ALTER TABLE container_jobs ADD COLUMN IF NOT EXISTS steps integer NOT NULL DEFAULT 0`,
			`ALTER TABLE container_jobs DROP CONSTRAINT IF EXISTS container_jobs_status_check`,
			`ALTER TABLE container_jobs ADD CONSTRAINT container_jobs_status_check
 CHECK(status IN ('pending','queued','running','verifying','succeeded','failed','unknown'))`,
			`CREATE INDEX IF NOT EXISTS container_jobs_batch ON container_jobs(batch) WHERE batch <> ''`,
		},
		{
			`ALTER TABLE servers ADD COLUMN IF NOT EXISTS monitor boolean NOT NULL DEFAULT false`,
			`CREATE TABLE IF NOT EXISTS samples (
 server_id text NOT NULL REFERENCES servers(id) ON DELETE CASCADE, at timestamptz NOT NULL,
 cpu real, memory bigint, memory_total bigint, disk bigint, disk_total bigint, PRIMARY KEY(server_id, at))`,
			`CREATE TABLE IF NOT EXISTS container_samples (
 server_id text NOT NULL REFERENCES servers(id) ON DELETE CASCADE, name text NOT NULL, at timestamptz NOT NULL,
 cpu real, memory bigint NOT NULL, PRIMARY KEY(server_id, name, at))`,
			`CREATE TABLE IF NOT EXISTS web_checks (
 id text PRIMARY KEY, url text NOT NULL UNIQUE, checked_at timestamptz, ok boolean NOT NULL DEFAULT false,
 status integer NOT NULL DEFAULT 0, millis integer NOT NULL DEFAULT 0, error text NOT NULL DEFAULT '',
 cert_expires timestamptz, failures integer NOT NULL DEFAULT 0)`,
			`CREATE TABLE IF NOT EXISTS alerts (
 id bigserial PRIMARY KEY, server_id text REFERENCES servers(id) ON DELETE CASCADE,
 check_id text REFERENCES web_checks(id) ON DELETE CASCADE, kind text NOT NULL, target text NOT NULL DEFAULT '',
 value text NOT NULL DEFAULT '', opened_at timestamptz NOT NULL DEFAULT now(), closed_at timestamptz)`,
			`CREATE UNIQUE INDEX IF NOT EXISTS alerts_one_open ON alerts(COALESCE(server_id,''),COALESCE(check_id,''),kind,target) WHERE closed_at IS NULL`,
			`CREATE TABLE IF NOT EXISTS settings (key text PRIMARY KEY, value bytea NOT NULL)`,
		},
		{
			`ALTER TABLE servers ADD COLUMN IF NOT EXISTS backup boolean NOT NULL DEFAULT false`,
			// No reference to servers: copies outlive an unlinked server.
			`CREATE TABLE IF NOT EXISTS backups (
 id text PRIMARY KEY, server_id text NOT NULL, server_name text NOT NULL, container text NOT NULL, engine text NOT NULL,
 scheduled boolean NOT NULL, status text NOT NULL CHECK(status IN ('running','ok','failed')), error text NOT NULL DEFAULT '',
 size bigint NOT NULL DEFAULT 0, dump_size bigint NOT NULL DEFAULT 0, started_at timestamptz NOT NULL, finished_at timestamptz)`,
			`CREATE TABLE IF NOT EXISTS backup_plans (
 server_id text NOT NULL REFERENCES servers(id) ON DELETE CASCADE, container text NOT NULL,
 keep integer NOT NULL CHECK(keep BETWEEN 1 AND 90), next_at timestamptz NOT NULL, PRIMARY KEY(server_id, container))`,
		},
		{
			`ALTER TABLE container_jobs DROP CONSTRAINT IF EXISTS container_jobs_action_check`,
			`ALTER TABLE container_jobs ADD CONSTRAINT container_jobs_action_check
 CHECK(action IN ('start','stop','restart','unpause','apply','pull'))`,
		},
		{
			`ALTER TABLE container_jobs DROP CONSTRAINT IF EXISTS container_jobs_action_check`,
			`ALTER TABLE container_jobs ADD CONSTRAINT container_jobs_action_check
 CHECK(action IN ('start','stop','restart','unpause','apply','pull','rebuild','update','down','clone'))`,
		},
		{
			`ALTER TABLE backups ADD COLUMN IF NOT EXISTS paths text[] NOT NULL DEFAULT '{}'`,
			`ALTER TABLE backup_plans ADD COLUMN IF NOT EXISTS files boolean NOT NULL DEFAULT false`,
			`ALTER TABLE backup_plans ADD COLUMN IF NOT EXISTS paths text[] NOT NULL DEFAULT '{}'`,
			`ALTER TABLE backup_plans DROP CONSTRAINT IF EXISTS backup_plans_pkey`,
			`ALTER TABLE backup_plans ADD PRIMARY KEY (server_id, container, files)`,
		},
		{
			`ALTER TABLE container_jobs ADD COLUMN IF NOT EXISTS auto boolean NOT NULL DEFAULT false`,
			`ALTER TABLE container_jobs DROP CONSTRAINT IF EXISTS container_jobs_action_check`,
			`ALTER TABLE container_jobs ADD CONSTRAINT container_jobs_action_check
 CHECK(action IN ('start','stop','restart','pause','unpause','apply','pull','rebuild','update','release','down','clone'))`,
			`CREATE TABLE IF NOT EXISTS deployments (
 id text PRIMARY KEY, server_id text NOT NULL REFERENCES servers(id) ON DELETE CASCADE, project text NOT NULL,
 from_commit text NOT NULL, to_commit text NOT NULL, subject text NOT NULL, auto boolean NOT NULL,
 result text NOT NULL, detail text NOT NULL, at timestamptz NOT NULL DEFAULT now())`,
			`CREATE INDEX IF NOT EXISTS deployments_recent ON deployments(server_id, project, at DESC)`,
			`CREATE TABLE IF NOT EXISTS git_watches (
 server_id text NOT NULL REFERENCES servers(id) ON DELETE CASCADE, project text NOT NULL,
 next_at timestamptz NOT NULL DEFAULT now(), checked_at timestamptz, failed_commit text NOT NULL DEFAULT '',
 error text NOT NULL DEFAULT '', failures integer NOT NULL DEFAULT 0, PRIMARY KEY(server_id, project))`,
		},
		{
			`CREATE TABLE IF NOT EXISTS users (
 id text PRIMARY KEY, name text NOT NULL UNIQUE, admin boolean NOT NULL DEFAULT false,
 disabled boolean NOT NULL DEFAULT false, must_change boolean NOT NULL DEFAULT false, password_hash bytea,
 totp_secret bytea, totp_pending bytea, totp_step bigint NOT NULL DEFAULT 0, recovery bytea[] NOT NULL DEFAULT '{}',
 created_at timestamptz NOT NULL DEFAULT now(), last_login timestamptz)`,
			`INSERT INTO users(id,name,admin) VALUES('owner','admin',true) ON CONFLICT DO NOTHING`,
			`CREATE TABLE IF NOT EXISTS user_grants (
 user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE, server_id text NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
 level text NOT NULL CHECK(level IN ('view','operate','manage')), PRIMARY KEY(user_id, server_id))`,
			`CREATE TABLE IF NOT EXISTS sessions (
 token_hash bytea PRIMARY KEY, user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE, stamp bytea,
 ip text NOT NULL, agent text NOT NULL, remember boolean NOT NULL, created_at timestamptz NOT NULL,
 seen_at timestamptz NOT NULL, expires_at timestamptz NOT NULL)`,
			`CREATE INDEX IF NOT EXISTS sessions_user ON sessions(user_id)`,
			`ALTER TABLE container_jobs ADD COLUMN IF NOT EXISTS actor text NOT NULL DEFAULT 'admin'`,
			`UPDATE container_jobs SET actor='kumo' WHERE auto`,
		},
		{
			`CREATE TABLE IF NOT EXISTS assets (
 id text PRIMARY KEY, kind text NOT NULL CHECK(kind IN ('domain','server','other')), name text NOT NULL UNIQUE, provider text NOT NULL,
 cost double precision NOT NULL, currency text NOT NULL, months integer NOT NULL, renews_on date, auto boolean NOT NULL, notice integer NOT NULL,
 server_id text REFERENCES servers(id) ON DELETE SET NULL, url text NOT NULL, note text NOT NULL, anchor integer NOT NULL,
 checked_at timestamptz, tried_at timestamptz)`,
		},
		{
			`ALTER TABLE backups ADD COLUMN IF NOT EXISTS offsite_dest text NOT NULL DEFAULT ''`,
			`ALTER TABLE backups ADD COLUMN IF NOT EXISTS offsite_name text NOT NULL DEFAULT ''`,
		},
		{
			`ALTER TABLE samples ADD COLUMN IF NOT EXISTS temperature real`,
			`ALTER TABLE samples ADD COLUMN IF NOT EXISTS received real`,
			`ALTER TABLE samples ADD COLUMN IF NOT EXISTS sent real`,
		},
		{
			`ALTER TABLE git_watches ADD COLUMN IF NOT EXISTS hook text NOT NULL DEFAULT ''`,
		},
		{
			`ALTER TABLE container_jobs DROP CONSTRAINT IF EXISTS container_jobs_action_check`,
			`ALTER TABLE container_jobs ADD CONSTRAINT container_jobs_action_check
 CHECK(action IN ('start','stop','restart','pause','unpause','apply','pull','rebuild','update','release','down','clone','move'))`,
		},
		{
			`ALTER TABLE backups ADD COLUMN IF NOT EXISTS tested jsonb`,
		},
		{
			`ALTER TABLE container_jobs DROP CONSTRAINT IF EXISTS container_jobs_action_check`,
			`ALTER TABLE container_jobs ADD CONSTRAINT container_jobs_action_check
 CHECK(action IN ('start','stop','restart','pause','unpause','apply','pull','rebuild','update','release','down','clone','move','home'))`,
		},
	}
	for i, statements := range migrations {
		version := i + 1
		var exists bool
		if e = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE version=$1)", version).Scan(&exists); e != nil {
			return e
		}
		if exists {
			continue
		}
		for _, q := range statements {
			if _, e = tx.Exec(ctx, q); e != nil {
				return e
			}
		}
		if _, e = tx.Exec(ctx, "INSERT INTO schema_migrations(version) VALUES($1)", version); e != nil {
			return e
		}
	}
	return tx.Commit(ctx)
}

const cols = "id,name,host,port,username,fingerprint,control,terminal,monitor,backup,created_at,encrypted_key"

func scan(row interface{ Scan(...any) error }) (model.Server, error) {
	var s model.Server
	e := row.Scan(&s.ID, &s.Name, &s.Host, &s.Port, &s.Username, &s.Fingerprint, &s.Control, &s.Terminal, &s.Monitor, &s.Backup, &s.CreatedAt, &s.EncryptedKey)
	if errors.Is(e, pgx.ErrNoRows) {
		e = ErrNotFound
	}
	return s, e
}
func (p *Postgres) List(ctx context.Context) ([]model.Server, error) {
	rows, e := p.pool.Query(ctx, "SELECT "+cols+" FROM servers ORDER BY created_at DESC")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []model.Server{}
	for rows.Next() {
		s, e := scan(rows)
		if e != nil {
			return nil, e
		}
		s.EncryptedKey = nil
		out = append(out, s)
	}
	return out, rows.Err()
}
func (p *Postgres) Get(ctx context.Context, id string) (model.Server, error) {
	return scan(p.pool.QueryRow(ctx, "SELECT "+cols+" FROM servers WHERE id=$1", id))
}
func (p *Postgres) Add(ctx context.Context, s model.Server) error {
	_, e := p.pool.Exec(ctx, `INSERT INTO servers (id,name,host,port,username,fingerprint,control,created_at,encrypted_key) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, s.ID, s.Name, s.Host, s.Port, s.Username, s.Fingerprint, s.Control, s.CreatedAt, s.EncryptedKey)
	return e
}

// Serialize server permission changes/unlinks with enqueue using a row lock.
// While a job is active its authorization cannot be revoked mid-flight; no
// new jobs are admitted on that server until its terminal outcome is stored.
func (p *Postgres) changeServer(ctx context.Context, id string, query string, args ...any) error {
	tx, e := p.pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	var control bool
	if e = tx.QueryRow(ctx, "SELECT control FROM servers WHERE id=$1 FOR UPDATE", id).Scan(&control); e != nil {
		if errors.Is(e, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return e
	}
	var active bool
	if e = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM container_jobs WHERE server_id=$1 AND status IN "+activeStatus+")", id).Scan(&active); e != nil {
		return e
	}
	if active {
		return ErrJobConflict
	}
	if _, e = tx.Exec(ctx, query, args...); e != nil {
		return e
	}
	return tx.Commit(ctx)
}
func (p *Postgres) SetControl(ctx context.Context, id string, control bool) error {
	return p.changeServer(ctx, id, "UPDATE servers SET control=$2 WHERE id=$1", id, control)
}

// SetTerminal is allowed during a container action: revoking access must
// never have to wait.
func (p *Postgres) SetTerminal(ctx context.Context, id string, enabled bool) error {
	tag, e := p.pool.Exec(ctx, "UPDATE servers SET terminal=$2 WHERE id=$1", id, enabled)
	if e == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return e
}
func (p *Postgres) Protections(ctx context.Context, server string) (map[string]bool, error) {
	rows, e := p.pool.Query(ctx, "SELECT name, protected FROM container_protection WHERE server_id=$1", server)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	choices := map[string]bool{}
	for rows.Next() {
		var name string
		var protected bool
		if e = rows.Scan(&name, &protected); e != nil {
			return nil, e
		}
		choices[name] = protected
	}
	return choices, rows.Err()
}
func (p *Postgres) SetProtection(ctx context.Context, server, name string, protected bool) error {
	_, e := p.pool.Exec(ctx, `INSERT INTO container_protection(server_id,name,protected) VALUES($1,$2,$3)
 ON CONFLICT(server_id,name) DO UPDATE SET protected=EXCLUDED.protected`, server, name, protected)
	return e
}
func (p *Postgres) Delete(ctx context.Context, id string) error {
	return p.changeServer(ctx, id, "DELETE FROM servers WHERE id=$1", id)
}
func (p *Postgres) Audit(ctx context.Context, a model.Audit) error {
	if a.At.IsZero() {
		a.At = time.Now().UTC()
	}
	_, e := p.pool.Exec(ctx, "INSERT INTO audit_events(at,actor,action,server_id,target,result,source_ip) VALUES($1,$2,$3,$4,$5,$6,$7)", a.At, a.Actor, a.Action, a.ServerID, a.Target, a.Result, a.SourceIP)
	return e
}
func (p *Postgres) Audits(ctx context.Context, before int64) ([]model.Audit, error) {
	r, e := p.pool.Query(ctx, "SELECT id,at,actor,action,server_id,target,result,source_ip FROM audit_events WHERE $1 = 0 OR id < $1 ORDER BY id DESC LIMIT 100", before)
	if e != nil {
		return nil, e
	}
	defer r.Close()
	out := []model.Audit{}
	for r.Next() {
		var a model.Audit
		if e = r.Scan(&a.ID, &a.At, &a.Actor, &a.Action, &a.ServerID, &a.Target, &a.Result, &a.SourceIP); e != nil {
			return nil, e
		}
		out = append(out, a)
	}
	return out, r.Err()
}

// Ping reports readiness: the database answers and this controller owns it.
func (p *Postgres) Ping(ctx context.Context) error {
	if e := p.pool.Ping(ctx); e != nil {
		return e
	}
	return p.lease.check(ctx)
}
