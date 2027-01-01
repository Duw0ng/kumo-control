package store

import "context"

// sealedSettings are the settings whose value is encrypted, labelled with their
// own key. A new one must be added here, or changing the master key loses it.
var sealedSettings = []string{"notify.discord", "notify.telegram", "backup.destination", "dns_accounts", "cloud.oracle"}

// Reseal passes every secret through change in one transaction: all of them or
// none. It returns how many changed.
func (p *Postgres) Reseal(ctx context.Context, change func(label string, sealed []byte) ([]byte, bool, error)) (int, error) {
	if e := p.lease.check(ctx); e != nil {
		return 0, e
	}
	tx, e := p.pool.Begin(ctx)
	if e != nil {
		return 0, e
	}
	defer tx.Rollback(ctx)
	n := 0
	for _, x := range []struct {
		read, write, label string
		args               []any
	}{
		{"SELECT id,encrypted_key FROM servers", "UPDATE servers SET encrypted_key=$2 WHERE id=$1", "", nil},
		{"SELECT key,value FROM settings WHERE key=ANY($1)", "UPDATE settings SET value=$2 WHERE key=$1", "", []any{sealedSettings}},
		{"SELECT id,totp_pending FROM users WHERE totp_pending IS NOT NULL", "UPDATE users SET totp_pending=$2 WHERE id=$1", "totp:", nil},
		// The codes were noted with the old key and cannot be recognized any more.
		{"SELECT id,totp_secret FROM users WHERE totp_secret IS NOT NULL", "UPDATE users SET totp_secret=$2,recovery='{}' WHERE id=$1", "totp:", nil},
	} {
		rows, e := tx.Query(ctx, x.read, x.args...)
		if e != nil {
			return 0, e
		}
		found := map[string][]byte{}
		for rows.Next() {
			var id string
			var sealed []byte
			if e = rows.Scan(&id, &sealed); e != nil {
				rows.Close()
				return 0, e
			}
			found[id] = sealed
		}
		if e = rows.Err(); e != nil {
			return 0, e
		}
		for id, sealed := range found {
			next, changed, e := change(x.label+id, sealed)
			if e != nil {
				return 0, e
			}
			if !changed {
				continue
			}
			if _, e = tx.Exec(ctx, x.write, id, next); e != nil {
				return 0, e
			}
			n++
		}
	}
	return n, tx.Commit(ctx)
}
