package remote

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"

	"github.com/Duw0ng/kumo-control/internal/model"
	"golang.org/x/crypto/ssh"
)

// ErrDump means the dump program ended with an error or is not in the image.
var ErrDump = errors.New("database dump failed")

// ErrDumpLogin means Kumo did not find the password of the database.
var ErrDumpLogin = errors.New("could not log in to the database")

const (
	postgresLogin = `if [ -n "${POSTGRES_PASSWORD_FILE:-}" ]; then PGPASSWORD=$(cat "$POSTGRES_PASSWORD_FILE"); else PGPASSWORD="${POSTGRES_PASSWORD:-}"; fi; export PGPASSWORD; `
	mysqlLogin    = `f="${MYSQL_ROOT_PASSWORD_FILE:-${MARIADB_ROOT_PASSWORD_FILE:-}}"; if [ -n "$f" ]; then MYSQL_PWD=$(cat "$f"); else MYSQL_PWD="${MYSQL_ROOT_PASSWORD:-${MARIADB_ROOT_PASSWORD:-}}"; fi; export MYSQL_PWD; `
)

// The scripts run inside the database's own container and use the credentials
// already there, so no password travels or appears in a command line.
var dumpScripts = map[string]string{
	model.EnginePostgres: postgresLogin + `exec pg_dumpall --clean --if-exists -U "${POSTGRES_USER:-postgres}"`,
	model.EngineMySQL:    mysqlLogin + `d=$(command -v mariadb-dump || command -v mysqldump) || exit 127; exec "$d" -uroot --all-databases --single-transaction --quick --routines --events --triggers`,
	model.EngineRedis:    redisScript,
}

// DumpComplete looks for the line each program writes only at the very end.
func DumpComplete(engine string, tail []byte) bool {
	switch engine {
	case model.EnginePostgres:
		return bytes.Contains(tail, []byte("PostgreSQL database cluster dump complete"))
	case model.EngineMySQL:
		return bytes.Contains(tail, []byte("-- Dump completed"))
	case model.EngineRedis:
		return len(tail) > rdbTail && tail[len(tail)-rdbTail-1] == 0xff
	}
	return false
}

func dumpCommand(id, engine string) (string, error) {
	script, ok := dumpScripts[engine]
	if !ok || !ValidContainerID(id) || strings.Contains(script, "'") {
		return "", errors.New("invalid dump request")
	}
	in := ""
	if engine == model.EngineRedis {
		in = "-i "
	}
	return "docker exec " + in + id + " sh -c '" + script + "'", nil
}

// DumpDatabase writes a logical dump of every database in the container.
func (SSH) DumpDatabase(ctx context.Context, s model.Server, key []byte, id, engine string, out io.Writer) error {
	if !s.Backup {
		return errors.New("backups disabled")
	}
	command, e := dumpCommand(id, engine)
	if e != nil {
		return e
	}
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	c, e := connect(ctx, s, key)
	if e != nil {
		return e
	}
	defer c.Close()
	go keepAlive(ctx, c)
	var in io.Reader
	if engine == model.EngineRedis {
		if in, e = c.redisInput(ctx, id); e != nil {
			return e
		}
	}
	session, e := c.client.NewSession()
	if e != nil {
		return ErrRemote
	}
	defer session.Close()
	// The error text of the tool can quote data, so it is not kept.
	session.Stdin, session.Stdout, session.Stderr = in, out, io.Discard
	if e = session.Run(command); e == nil {
		return nil
	}
	var exit *ssh.ExitError
	switch {
	case ctx.Err() != nil:
		return ErrTimeout
	case errors.As(e, &exit) && engine == model.EngineRedis && exit.ExitStatus() == 77:
		return ErrDumpLogin
	case errors.As(e, &exit):
		return ErrDump
	}
	return ErrRemote
}
