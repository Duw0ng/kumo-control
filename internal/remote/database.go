package remote

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"strings"

	"github.com/Duw0ng/kumo-control/internal/model"
	"golang.org/x/crypto/ssh"
)

// Fixed questions to the catalogs of each engine: no table of the user is read
// and nothing the client sent takes part in them.
const (
	postgresAsk = `select json_build_object('version', current_setting('server_version'),
 'uptime', extract(epoch from now() - pg_postmaster_start_time())::bigint,
 'connections', (select count(*) from pg_stat_activity where datname is not null),
 'limit', current_setting('max_connections')::int,
 'databases', (select json_agg(x) from (select datname as name, case when has_database_privilege(datname, 'CONNECT') then pg_database_size(datname) end as size,
  pg_get_userbyid(datdba) as owner, (select count(*) from pg_stat_activity a where a.datname = d.datname) as connections
  from pg_database d where not datistemplate order by datname limit 200) x),
 'users', (select json_agg(x) from (select rolname as name, rolsuper as admin, rolcanlogin as login from pg_roles where rolname !~ '^pg_' order by rolname limit 200) x));
`
	mysqlAsk = `select 'version', version();
show global status like 'Uptime';
show global status like 'Threads_connected';
show variables like 'max_connections';
select 'database', s.schema_name, coalesce(sum(t.data_length + t.index_length), 0) from information_schema.schemata s left join information_schema.tables t on t.table_schema = s.schema_name where s.schema_name not in ('information_schema', 'performance_schema', 'mysql', 'sys') group by s.schema_name order by s.schema_name limit 200;
select 'user', user, host, super_priv from mysql.user order by user, host limit 200;
`
)

var askScripts = map[string]string{
	model.EnginePostgres: postgresLogin + `exec psql -X -q -At -v ON_ERROR_STOP=1 -U "${POSTGRES_USER:-postgres}" -d postgres`,
	model.EngineMySQL:    mysqlLogin + `c=$(command -v mariadb || command -v mysql) || exit 127; exec "$c" -uroot -N -B`,
	model.EngineRedis:    redisLogin + `"$c" info; echo "@save"; "$c" config get save; "$c" config get maxclients`,
}

// DatabaseStatus asks a database server in a container about itself.
func (SSH) DatabaseStatus(ctx context.Context, s model.Server, key []byte, id, engine string) (model.DatabaseStatus, error) {
	none := model.DatabaseStatus{}
	script, ok := askScripts[engine]
	if !ok || !ValidContainerID(id) || !s.Backup {
		return none, errors.New("invalid database request")
	}
	c, e := connect(ctx, s, key)
	if e != nil {
		return none, e
	}
	defer c.Close()
	var in io.Reader = strings.NewReader(map[string]string{model.EnginePostgres: postgresAsk, model.EngineMySQL: mysqlAsk}[engine])
	if engine == model.EngineRedis {
		if in, e = c.redisInput(ctx, id); e != nil {
			return none, e
		}
	}
	session, e := c.client.NewSession()
	if e != nil {
		return none, ErrRemote
	}
	defer session.Close()
	out := &capped{max: 512 * 1024}
	session.Stdin, session.Stdout, session.Stderr = in, out, io.Discard
	if e = session.Run("docker exec -i " + id + " sh -c " + quote(script)); e != nil {
		var exit *ssh.ExitError
		switch {
		case timedOut(ctx, e):
			return none, ErrTimeout
		case errors.As(e, &exit):
			return none, ErrDatabase
		}
		return none, ErrRemote
	}
	return parseDatabase(engine, out.String())
}

// ErrDatabase means the engine refused the login or did not answer.
var ErrDatabase = errors.New("the database did not answer")

func parseDatabase(engine, out string) (model.DatabaseStatus, error) {
	d := model.DatabaseStatus{Persistent: true}
	switch engine {
	case model.EnginePostgres:
		if json.Unmarshal(bytes.TrimSpace([]byte(out)), &d) != nil {
			return d, ErrDatabase
		}
	case model.EngineMySQL:
		parseMySQL(out, &d)
	case model.EngineRedis:
		parseRedis(out, &d)
	}
	if d.Version == "" {
		return d, ErrDatabase
	}
	d.Engine, d.Version = engine, cleanReason(d.Version)
	if d.Databases == nil {
		d.Databases = []model.DatabaseEntry{}
	}
	if d.Users == nil {
		d.Users = []model.DatabaseUser{}
	}
	for i := range d.Databases {
		d.Databases[i].Name, d.Databases[i].Owner = cleanReason(d.Databases[i].Name), cleanReason(d.Databases[i].Owner)
	}
	for i := range d.Users {
		d.Users[i].Name, d.Users[i].Host = cleanReason(d.Users[i].Name), cleanReason(d.Users[i].Host)
	}
	return d, nil
}

func number(s string) int64 {
	n, _ := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	return n
}

func parseMySQL(out string, d *model.DatabaseStatus) {
	for _, line := range strings.Split(out, "\n") {
		f := strings.Split(line, "\t")
		switch {
		case len(f) == 2 && f[0] == "version":
			d.Version = f[1]
		case len(f) == 2 && f[0] == "Uptime":
			d.Uptime = number(f[1])
		case len(f) == 2 && f[0] == "Threads_connected":
			d.Connections = number(f[1])
		case len(f) == 2 && f[0] == "max_connections":
			d.Limit = number(f[1])
		case len(f) == 3 && f[0] == "database":
			size := number(f[2])
			d.Databases = append(d.Databases, model.DatabaseEntry{Name: f[1], Size: &size})
		case len(f) == 4 && f[0] == "user": // a role of MariaDB has no host
			d.Users = append(d.Users, model.DatabaseUser{Name: f[1], Host: f[2], Admin: f[3] == "Y", Login: f[2] != ""})
		}
	}
}

func parseRedis(out string, d *model.DatabaseStatus) {
	info, rest, _ := strings.Cut(strings.ReplaceAll(out, "\r", ""), "@save\n")
	values := map[string]string{}
	for _, line := range strings.Split(info, "\n") {
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		values[k] = v
		if name, isDB := strings.CutPrefix(k, "db"); isDB && strings.HasPrefix(v, "keys=") {
			count, _, _ := strings.Cut(strings.TrimPrefix(v, "keys="), ",")
			keys := number(count)
			d.Databases = append(d.Databases, model.DatabaseEntry{Name: name, Keys: &keys})
		}
	}
	if d.Version = values["valkey_version"]; d.Version == "" {
		d.Version = values["redis_version"]
	}
	d.Uptime, d.Connections, d.Memory = number(values["uptime_in_seconds"]), number(values["connected_clients"]), number(values["used_memory"])
	lines := strings.Split(rest, "\n")
	saves := true // without permission to ask, nothing is claimed
	for i := 0; i+1 < len(lines); i += 2 {
		switch lines[i] {
		case "save":
			saves = strings.TrimSpace(lines[i+1]) != ""
		case "maxclients":
			d.Limit = number(lines[i+1])
		}
	}
	d.Persistent = saves || values["aof_enabled"] == "1"
}
