package store

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrExport        = errors.New("this is not a complete copy of Kumo")
	ErrExportVersion = errors.New("the copy is from another version of Kumo; use that version, and update later")
	ErrNotEmpty      = errors.New("this Kumo already has servers")
)

const exportFormat = "kumo-export-1"

// firstTables are the ones that others point to.
var firstTables = []string{"servers", "users", "web_checks"}

type exportHeader struct {
	Format string    `json:"format"`
	Schema int       `json:"schema"`
	At     time.Time `json:"at"`
}
type exportTable struct {
	Table   string   `json:"table"`
	Columns []string `json:"columns"`
	End     bool     `json:"end,omitempty"`
}

// tables lists what a copy has. The sessions are of this address and the ledger
// of migrations is of each database.
func tables(ctx context.Context, tx pgx.Tx) ([]exportTable, int, error) {
	rows, e := tx.Query(ctx, `SELECT c.table_name, array_agg(c.column_name::text ORDER BY c.ordinal_position)
 FROM information_schema.columns c JOIN information_schema.tables t USING (table_schema, table_name)
 WHERE table_schema=current_schema() AND t.table_type='BASE TABLE' AND c.table_name NOT IN ('schema_migrations','sessions')
 GROUP BY 1 ORDER BY COALESCE(array_position($1::text[], c.table_name::text), 1000), 1`, firstTables)
	if e != nil {
		return nil, 0, e
	}
	list, e := pgx.CollectRows(rows, func(r pgx.CollectableRow) (t exportTable, e error) { return t, r.Scan(&t.Table, &t.Columns) })
	if e != nil {
		return nil, 0, e
	}
	schema := 0
	return list, schema, tx.QueryRow(ctx, "SELECT max(version) FROM schema_migrations").Scan(&schema)
}

func (t exportTable) names() string {
	out := []string{}
	for _, c := range t.Columns {
		out = append(out, pgx.Identifier{c}.Sanitize())
	}
	return strings.Join(out, ",")
}

// chunks writes each piece with its length, so that the reader knows the end.
type chunks struct{ w io.Writer }

func (c chunks) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if e := binary.Write(c.w, binary.BigEndian, uint32(len(p))); e != nil {
		return 0, e
	}
	return c.w.Write(p)
}

// Export writes the whole database as of one moment. The secrets stay as they
// are, encrypted with the master key, but the names and addresses are not:
// whoever calls encrypts the result.
func (p *Postgres) Export(ctx context.Context, w io.Writer) error {
	tx, e := p.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return e
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	list, schema, e := tables(ctx, tx)
	if e != nil {
		return e
	}
	out := json.NewEncoder(w)
	if e = out.Encode(exportHeader{exportFormat, schema, time.Now().UTC()}); e != nil {
		return e
	}
	for _, t := range list {
		if e = out.Encode(t); e != nil {
			return e
		}
		where := ""
		switch t.Table {
		case "container_jobs": // what is running here does not run there
			where = " WHERE status NOT IN ('pending','queued','running','verifying')"
		case "backups":
			where = " WHERE status <> 'running'"
		case "settings": // what this Kumo knows about the other one
			where = " WHERE key NOT LIKE 'home.%'"
		}
		if _, e = tx.Conn().PgConn().CopyTo(ctx, chunks{w}, "COPY (SELECT "+t.names()+" FROM "+pgx.Identifier{t.Table}.Sanitize()+where+") TO STDOUT"); e != nil {
			return e
		}
		if e = binary.Write(w, binary.BigEndian, uint32(0)); e != nil {
			return e
		}
	}
	return out.Encode(exportTable{End: true})
}

// pieces reads what chunks wrote, up to the empty one.
type pieces struct {
	r    *bufio.Reader
	left uint32
	done bool
}

func (p *pieces) Read(b []byte) (int, error) {
	if p.done {
		return 0, io.EOF
	}
	if p.left == 0 {
		if e := binary.Read(p.r, binary.BigEndian, &p.left); e != nil {
			return 0, ErrExport
		}
		if p.left == 0 {
			p.done = true
			return 0, io.EOF
		}
	}
	n, e := p.r.Read(b[:min(len(b), int(p.left))])
	p.left -= uint32(n)
	if e != nil {
		e = ErrExport
	}
	return n, e
}

// Reader opens the database of a Kumo that is running, only to export it: it
// neither takes control nor changes the tables.
func Reader(ctx context.Context, url string) (*Postgres, error) {
	pool, e := pgxpool.New(ctx, url)
	if e != nil {
		return nil, e
	}
	return &Postgres{pool: pool}, nil
}

// Import replaces everything with a copy made by Export, or changes nothing.
// Without replace it only fills a Kumo that has no servers yet.
func (p *Postgres) Import(ctx context.Context, r io.Reader, replace bool) error {
	if e := p.lease.check(ctx); e != nil {
		return e
	}
	tx, e := p.pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	known, schema, e := tables(ctx, tx)
	if e != nil {
		return e
	}
	if !replace {
		n := 0
		if e = tx.QueryRow(ctx, "SELECT count(*) FROM servers").Scan(&n); e != nil {
			return e
		}
		if n > 0 {
			return ErrNotEmpty
		}
	}
	in := bufio.NewReaderSize(r, 64<<10)
	line := func(v any) error {
		text, e := in.ReadSlice('\n')
		if e != nil || json.Unmarshal(text, v) != nil {
			return ErrExport
		}
		return nil
	}
	var head exportHeader
	if e = line(&head); e != nil || head.Format != exportFormat {
		return ErrExport
	}
	if head.Schema != schema {
		return ErrExportVersion
	}
	names := []string{"sessions"}
	columns := map[string]string{}
	for _, t := range known {
		names = append(names, pgx.Identifier{t.Table}.Sanitize())
		columns[t.Table] = t.names()
	}
	if _, e = tx.Exec(ctx, "TRUNCATE "+strings.Join(names, ",")); e != nil {
		return e
	}
	for {
		var t exportTable
		if e = line(&t); e != nil {
			return e
		}
		if t.End {
			break
		}
		// The names come from the file: only the ones that exist here are used.
		if want, ok := columns[t.Table]; !ok || want != t.names() {
			return ErrExport
		}
		delete(columns, t.Table)
		body := &pieces{r: in}
		if _, e = tx.Conn().PgConn().CopyFrom(ctx, body, "COPY "+pgx.Identifier{t.Table}.Sanitize()+" ("+t.names()+") FROM STDIN"); e != nil {
			return e
		}
		if !body.done {
			return ErrExport
		}
	}
	if len(columns) > 0 {
		return ErrExport
	}
	for _, t := range []string{"audit_events", "alerts"} { // the ones that count by themselves
		if _, e = tx.Exec(ctx, "SELECT setval(pg_get_serial_sequence("+quoteText(t)+",'id'), (SELECT COALESCE(max(id),0)+1 FROM "+t+"), false)"); e != nil {
			return e
		}
	}
	return tx.Commit(ctx)
}

func quoteText(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
