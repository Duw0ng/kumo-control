package store

import (
	"context"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/jackc/pgx/v5"
)

type AssetStore interface {
	Assets(ctx context.Context) ([]model.Asset, error)
	// SaveAsset adds or replaces. ErrNameTaken: another one has that name.
	SaveAsset(ctx context.Context, a model.Asset) error
	// SetAssetDate only moves the date, and only if it was not renamed meanwhile.
	SetAssetDate(ctx context.Context, a model.Asset) error
	DeleteAsset(ctx context.Context, id string) error
}

func (p *Postgres) Assets(ctx context.Context) ([]model.Asset, error) {
	rows, e := p.pool.Query(ctx, "SELECT id,kind,name,provider,cost,currency,months,COALESCE(to_char(renews_on,'YYYY-MM-DD'),''),auto,notice,COALESCE(server_id,''),url,note,anchor,checked_at,tried_at FROM assets ORDER BY renews_on NULLS LAST,name")
	if e != nil {
		return nil, e
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (a model.Asset, e error) {
		e = r.Scan(&a.ID, &a.Kind, &a.Name, &a.Provider, &a.Cost, &a.Currency, &a.Months, &a.RenewsOn, &a.Auto, &a.Notice, &a.ServerID, &a.URL, &a.Note, &a.Anchor, &a.CheckedAt, &a.TriedAt)
		return a, e
	})
}
func (p *Postgres) SaveAsset(ctx context.Context, a model.Asset) error {
	return p.inTx(ctx, func(tx pgx.Tx) error {
		var taken bool
		if e := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM assets WHERE name=$1 AND id<>$2)", a.Name, a.ID).Scan(&taken); e != nil {
			return e
		}
		if taken {
			return ErrNameTaken
		}
		// Renaming must not leave the alert of the old name open.
		if _, e := tx.Exec(ctx, "UPDATE alerts SET closed_at=now() WHERE kind=$1 AND closed_at IS NULL AND target IN (SELECT name FROM assets WHERE id=$2 AND name<>$3)", model.AlertRenewal, a.ID, a.Name); e != nil {
			return e
		}
		_, e := tx.Exec(ctx, `INSERT INTO assets(id,kind,name,provider,cost,currency,months,renews_on,auto,notice,server_id,url,note,anchor,checked_at,tried_at)
 VALUES($1,$2,$3,$4,$5,$6,$7,NULLIF($8,'')::date,$9,$10,NULLIF($11,''),$12,$13,$14,$15,$16)
 ON CONFLICT(id) DO UPDATE SET kind=EXCLUDED.kind,name=EXCLUDED.name,provider=EXCLUDED.provider,cost=EXCLUDED.cost,currency=EXCLUDED.currency,months=EXCLUDED.months,
 renews_on=EXCLUDED.renews_on,auto=EXCLUDED.auto,notice=EXCLUDED.notice,server_id=EXCLUDED.server_id,url=EXCLUDED.url,note=EXCLUDED.note,anchor=EXCLUDED.anchor,checked_at=EXCLUDED.checked_at,tried_at=EXCLUDED.tried_at`,
			a.ID, a.Kind, a.Name, a.Provider, a.Cost, a.Currency, a.Months, a.RenewsOn, a.Auto, a.Notice, a.ServerID, a.URL, a.Note, a.Anchor, a.CheckedAt, a.TriedAt)
		return e
	})
}
func (p *Postgres) SetAssetDate(ctx context.Context, a model.Asset) error {
	_, e := p.pool.Exec(ctx, "UPDATE assets SET renews_on=NULLIF($3,'')::date,anchor=$4,checked_at=$5,tried_at=$6 WHERE id=$1 AND name=$2", a.ID, a.Name, a.RenewsOn, a.Anchor, a.CheckedAt, a.TriedAt)
	return e
}
func (p *Postgres) DeleteAsset(ctx context.Context, id string) error {
	return p.inTx(ctx, func(tx pgx.Tx) error {
		if _, e := tx.Exec(ctx, "UPDATE alerts SET closed_at=now() WHERE kind=$1 AND closed_at IS NULL AND target=(SELECT name FROM assets WHERE id=$2)", model.AlertRenewal, id); e != nil {
			return e
		}
		return changed(tx.Exec(ctx, "DELETE FROM assets WHERE id=$1", id))
	})
}
