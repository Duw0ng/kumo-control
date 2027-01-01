package store

import (
	"context"
	"errors"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var ErrNameTaken = errors.New("name already in use")

type UserStore interface {
	Users(ctx context.Context) ([]model.User, error)
	User(ctx context.Context, id string) (model.User, error)
	UserByName(ctx context.Context, name string) (model.User, error)
	AddUser(ctx context.Context, u model.User) error
	// UpdateUser replaces role, state and grants. Disabling ends the sessions.
	UpdateUser(ctx context.Context, u model.User) error
	DeleteUser(ctx context.Context, id string) error
	// SetPassword ends every session of the user except keep.
	SetPassword(ctx context.Context, id string, hash []byte, temporary bool, keep []byte) error
	SetPendingTOTP(ctx context.Context, id string, secret []byte) error
	EnableTOTP(ctx context.Context, id string, secret []byte, step int64, recovery [][]byte) error
	DisableTOTP(ctx context.Context, id string) error
	// UseTOTP and UseRecovery report whether the code had not been used yet.
	UseTOTP(ctx context.Context, id string, step int64) (bool, error)
	UseRecovery(ctx context.Context, id string, hash []byte) (bool, error)

	AddSession(ctx context.Context, s model.Session) error
	// Session returns a session and its user with one read.
	Session(ctx context.Context, hash []byte) (model.Session, model.User, error)
	Sessions(ctx context.Context, user string) ([]model.Session, error)
	TouchSession(ctx context.Context, hash []byte, at time.Time) error
	DeleteSession(ctx context.Context, hash []byte) error
	PruneSessions(ctx context.Context, now time.Time) error
}

const userColumns = `u.id,u.name,u.admin,u.disabled,u.must_change,u.totp_secret IS NOT NULL,cardinality(u.recovery),u.created_at,u.last_login,
 u.password_hash,u.totp_secret,u.totp_pending,COALESCE((SELECT jsonb_object_agg(server_id,level) FROM user_grants g WHERE g.user_id=u.id),'{}')`

func userFields(u *model.User) []any {
	return []any{&u.ID, &u.Name, &u.Admin, &u.Disabled, &u.MustChange, &u.TOTP, &u.Recovery, &u.CreatedAt, &u.LastLogin, &u.PasswordHash, &u.Secret, &u.Pending, &u.Grants}
}
func scanUser(row interface{ Scan(...any) error }) (u model.User, e error) {
	if e = row.Scan(userFields(&u)...); errors.Is(e, pgx.ErrNoRows) {
		e = ErrNotFound
	}
	return
}

func (p *Postgres) Users(ctx context.Context) ([]model.User, error) {
	rows, e := p.pool.Query(ctx, "SELECT "+userColumns+" FROM users u ORDER BY u.id<>$1,u.name", model.OwnerID)
	if e != nil {
		return nil, e
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (model.User, error) { return scanUser(r) })
}
func (p *Postgres) User(ctx context.Context, id string) (model.User, error) {
	return scanUser(p.pool.QueryRow(ctx, "SELECT "+userColumns+" FROM users u WHERE u.id=$1", id))
}
func (p *Postgres) UserByName(ctx context.Context, name string) (model.User, error) {
	return scanUser(p.pool.QueryRow(ctx, "SELECT "+userColumns+" FROM users u WHERE u.name=$1", name))
}

func (p *Postgres) inTx(ctx context.Context, run func(pgx.Tx) error) error {
	if e := p.lease.check(ctx); e != nil {
		return e
	}
	tx, e := p.pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if e = run(tx); e != nil {
		return e
	}
	return tx.Commit(ctx)
}

func setGrants(ctx context.Context, tx pgx.Tx, u model.User) error {
	if _, e := tx.Exec(ctx, "DELETE FROM user_grants WHERE user_id=$1", u.ID); e != nil {
		return e
	}
	for server, level := range u.Grants {
		if _, e := tx.Exec(ctx, "INSERT INTO user_grants(user_id,server_id,level) VALUES($1,$2,$3)", u.ID, server, level); e != nil {
			var bad *pgconn.PgError
			if errors.As(e, &bad) && bad.Code == "23503" { // the server was unlinked meanwhile
				return ErrNotFound
			}
			return e
		}
	}
	return nil
}

func (p *Postgres) AddUser(ctx context.Context, u model.User) error {
	return p.inTx(ctx, func(tx pgx.Tx) error {
		tag, e := tx.Exec(ctx, "INSERT INTO users(id,name,admin,must_change,password_hash) VALUES($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING", u.ID, u.Name, u.Admin, u.MustChange, u.PasswordHash)
		if e != nil {
			return e
		}
		if tag.RowsAffected() == 0 {
			return ErrNameTaken
		}
		return setGrants(ctx, tx, u)
	})
}

// changed turns "no such row" into an error. The owner is never a target.
func changed(tag pgconn.CommandTag, e error) error {
	if e == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return e
}

func (p *Postgres) UpdateUser(ctx context.Context, u model.User) error {
	return p.inTx(ctx, func(tx pgx.Tx) error {
		if e := changed(tx.Exec(ctx, "UPDATE users SET admin=$2,disabled=$3 WHERE id=$1 AND id<>$4", u.ID, u.Admin, u.Disabled, model.OwnerID)); e != nil {
			return e
		}
		if u.Disabled {
			if _, e := tx.Exec(ctx, "DELETE FROM sessions WHERE user_id=$1", u.ID); e != nil {
				return e
			}
		}
		return setGrants(ctx, tx, u)
	})
}
func (p *Postgres) DeleteUser(ctx context.Context, id string) error {
	return changed(p.pool.Exec(ctx, "DELETE FROM users WHERE id=$1 AND id<>$2", id, model.OwnerID))
}
func (p *Postgres) SetPassword(ctx context.Context, id string, hash []byte, temporary bool, keep []byte) error {
	return p.inTx(ctx, func(tx pgx.Tx) error {
		if e := changed(tx.Exec(ctx, "UPDATE users SET password_hash=$2,must_change=$3 WHERE id=$1 AND id<>$4", id, hash, temporary, model.OwnerID)); e != nil {
			return e
		}
		_, e := tx.Exec(ctx, "DELETE FROM sessions WHERE user_id=$1 AND token_hash IS DISTINCT FROM $2", id, keep)
		return e
	})
}
func (p *Postgres) SetPendingTOTP(ctx context.Context, id string, secret []byte) error {
	return changed(p.pool.Exec(ctx, "UPDATE users SET totp_pending=$2 WHERE id=$1", id, secret))
}
func (p *Postgres) EnableTOTP(ctx context.Context, id string, secret []byte, step int64, recovery [][]byte) error {
	return changed(p.pool.Exec(ctx, "UPDATE users SET totp_secret=$2,totp_pending=NULL,totp_step=$3,recovery=$4 WHERE id=$1", id, secret, step, recovery))
}
func (p *Postgres) DisableTOTP(ctx context.Context, id string) error {
	return changed(p.pool.Exec(ctx, "UPDATE users SET totp_secret=NULL,totp_pending=NULL,recovery='{}' WHERE id=$1", id))
}
func (p *Postgres) UseTOTP(ctx context.Context, id string, step int64) (bool, error) {
	tag, e := p.pool.Exec(ctx, "UPDATE users SET totp_step=$2 WHERE id=$1 AND totp_step<$2", id, step)
	return e == nil && tag.RowsAffected() == 1, e
}
func (p *Postgres) UseRecovery(ctx context.Context, id string, hash []byte) (bool, error) {
	tag, e := p.pool.Exec(ctx, "UPDATE users SET recovery=array_remove(recovery,$2) WHERE id=$1 AND $2=ANY(recovery)", id, hash)
	return e == nil && tag.RowsAffected() == 1, e
}

func (p *Postgres) AddSession(ctx context.Context, s model.Session) error {
	return p.inTx(ctx, func(tx pgx.Tx) error {
		if _, e := tx.Exec(ctx, "INSERT INTO sessions(token_hash,user_id,stamp,ip,agent,remember,created_at,seen_at,expires_at) VALUES($1,$2,$3,$4,$5,$6,$7,$7,$8)", s.Hash, s.UserID, s.Stamp, s.IP, s.Agent, s.Remember, s.CreatedAt, s.ExpiresAt); e != nil {
			return e
		}
		_, e := tx.Exec(ctx, "UPDATE users SET last_login=$2 WHERE id=$1", s.UserID, s.CreatedAt)
		return e
	})
}

const sessionColumns = "s.token_hash,s.user_id,s.stamp,s.ip,s.agent,s.remember,s.created_at,s.seen_at,s.expires_at"

func sessionFields(s *model.Session) []any {
	return []any{&s.Hash, &s.UserID, &s.Stamp, &s.IP, &s.Agent, &s.Remember, &s.CreatedAt, &s.SeenAt, &s.ExpiresAt}
}
func (p *Postgres) Session(ctx context.Context, hash []byte) (s model.Session, u model.User, e error) {
	e = p.pool.QueryRow(ctx, "SELECT "+sessionColumns+","+userColumns+" FROM sessions s JOIN users u ON u.id=s.user_id WHERE s.token_hash=$1", hash).Scan(append(sessionFields(&s), userFields(&u)...)...)
	if errors.Is(e, pgx.ErrNoRows) {
		e = ErrNotFound
	}
	return
}
func (p *Postgres) Sessions(ctx context.Context, user string) ([]model.Session, error) {
	rows, e := p.pool.Query(ctx, "SELECT "+sessionColumns+" FROM sessions s WHERE s.user_id=$1 ORDER BY s.seen_at DESC", user)
	if e != nil {
		return nil, e
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (s model.Session, e error) {
		e = r.Scan(sessionFields(&s)...)
		return s, e
	})
}
func (p *Postgres) TouchSession(ctx context.Context, hash []byte, at time.Time) error {
	_, e := p.pool.Exec(ctx, "UPDATE sessions SET seen_at=$2 WHERE token_hash=$1", hash, at)
	return e
}
func (p *Postgres) DeleteSession(ctx context.Context, hash []byte) error {
	_, e := p.pool.Exec(ctx, "DELETE FROM sessions WHERE token_hash=$1", hash)
	return e
}
func (p *Postgres) PruneSessions(ctx context.Context, now time.Time) error {
	_, e := p.pool.Exec(ctx, "DELETE FROM sessions WHERE expires_at<$1", now)
	return e
}
