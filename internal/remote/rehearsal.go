package remote

import (
	"bufio"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
)

var (
	// These two say nothing about the copy.
	ErrTestRoom  = errors.New("the server has not enough free memory or disk for the test")
	ErrTestStart = errors.New("a database for the test could not be started with this image")
	// This one does.
	ErrTestBroken = errors.New("the copy could not be restored whole")

	testName = regexp.MustCompile(`^kumo-test-[a-f0-9]{12}$`)
	ofTable  = regexp.MustCompile("^CREATE (?:UNLOGGED )?TABLE [`\"A-Za-z_]")
)

// tablesIn counts the tables that a dump says it creates, without mistaking
// the data of PostgreSQL for orders.
func tablesIn(engine string, in io.Reader) (int64, error) {
	r := bufio.NewReaderSize(in, 1<<16)
	n, data, start := int64(0), false, true
	for {
		line, e := r.ReadSlice('\n')
		if start {
			text := string(line[:min(len(line), 200)])
			switch {
			case data:
				data = strings.TrimRight(text, "\r\n") != `\.`
			case engine == model.EnginePostgres && strings.HasPrefix(text, "COPY ") && strings.HasSuffix(strings.TrimRight(string(line), "\r\n"), "FROM stdin;"):
				data = true
			case ofTable.MatchString(text) && !strings.HasPrefix(text, "CREATE TABLE IF NOT"):
				n++
			}
		}
		start = e != bufio.ErrBufferFull
		if e == io.EOF {
			return n, nil
		}
		if e != nil && e != bufio.ErrBufferFull {
			return n, e
		}
	}
}

// ready, load and count run inside the container, which may have few tools;
// extra and filter, in the server.
type rehearsal struct{ run, ready, load, extra, filter, count string }

// Everything runs inside a container without network, made from the image that
// the real database uses, and only through its own local socket.
var rehearsals = map[string]rehearsal{
	model.EnginePostgres: {
		run:   `-e POSTGRES_PASSWORD="$pw" -e POSTGRES_USER="$user" "$img"`,
		ready: `pg_isready -q -h 127.0.0.1 -U "$POSTGRES_USER"`,
		// A dump of everything also tries to make again the user that loads it.
		load:   `psql -X -q -U "$POSTGRES_USER" -d postgres 2>&1 >/dev/null`,
		filter: `grep -E "(ERROR|FATAL|PANIC):" | grep -vcE "current user cannot be dropped|role .* already exists"`,
		count:  `d=0; t=0; for x in $(psql -X -At -U "$POSTGRES_USER" -d template1 -c "select oid from pg_database where datallowconn and not datistemplate"); do b=$(psql -X -At -U "$POSTGRES_USER" -d template1 -c "select datname from pg_database where oid=$x"); n=$(psql -X -At -U "$POSTGRES_USER" -d "$b" -c "select count(*) from pg_class c join pg_namespace s on s.oid=c.relnamespace where c.relkind in (\$\$r\$\$,\$\$p\$\$) and s.nspname not in (\$\$pg_catalog\$\$,\$\$information_schema\$\$)") || exit 1; d=$((d+1)); t=$((t+n)); done; echo "@found $d $t $t"`,
	},
	model.EngineMySQL: {
		run:   `-e MYSQL_ROOT_PASSWORD="$pw" -e MARIADB_ROOT_PASSWORD="$pw" "$img"`,
		ready: `c=$(command -v mariadb || command -v mysql) && MYSQL_PWD="$MYSQL_ROOT_PASSWORD" "$c" -uroot -h127.0.0.1 --protocol=tcp -e "select 1" >/dev/null 2>&1`,
		// The dump brings the passwords of the real one, so it is counted in the
		// same connection.
		load:   `c=$(command -v mariadb || command -v mysql); MYSQL_PWD="$MYSQL_ROOT_PASSWORD" exec "$c" -uroot -N -B 2>/dev/null`,
		extra:  "\nSELECT CONCAT(CHAR(64),'found ',COUNT(DISTINCT IF(table_schema='mysql',NULL,table_schema)),' ',COALESCE(SUM(table_schema<>'mysql'),0),' ',COUNT(*)) FROM information_schema.tables WHERE table_type='BASE TABLE' AND table_schema NOT IN ('information_schema','performance_schema','sys');\n",
		filter: `grep "^@found"`,
	},
	model.EngineRedis: {
		run:    `--entrypoint sh "$img" -c 'while [ ! -e /data/.ready ]; do sleep 0.2; done; exec "$(command -v redis-server || command -v valkey-server)" --dir /data --dbfilename dump.rdb --save "" --appendonly no'`,
		ready:  `[ -d /data ]`,
		filter: `cat`,
		load:   `cat >/data/dump.rdb && : >/data/.ready; c=$(command -v redis-cli || command -v valkey-cli); i=0; while ! "$c" info persistence 2>/dev/null | grep -q "^loading:0"; do i=$((i+1)); [ $i -lt 300 ] || { echo 1; exit 0; }; sleep 1; done; n=$("$c" info keyspace | sed -n "s/^db[0-9]*:keys=\([0-9]*\),.*/\1/p" | awk "{s+=\$1} END {print s+0}"); echo "@found 0 $n 0"`,
	},
}

// TryRestore loads a copy in a throwaway database, next to the real one but
// apart from it, and counts what is inside. in is compressed.
func (SSH) TryRestore(ctx context.Context, s model.Server, key []byte, id, engine, name string, size int64, in io.Reader) (model.Tested, error) {
	var out model.Tested
	how, ok := rehearsals[engine]
	if !s.Backup || !s.Control || !ok || !ValidContainerID(id) || !testName.MatchString(name) {
		return out, errors.New("test not allowed")
	}
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	c, e := connect(ctx, s, key)
	if e != nil {
		return out, e
	}
	defer c.Close()
	go keepAlive(ctx, c)
	defer func() { // also when this connection is what failed
		if _, e := c.command(`docker rm -fv ` + name + ` >/dev/null 2>&1; exit 0`); e != nil {
			if c, e := connect(context.Background(), s, key); e == nil {
				c.command(`docker rm -fv ` + name + ` >/dev/null 2>&1; exit 0`)
				c.Close()
			}
		}
	}()
	text, e := c.command(`LC_ALL=C; export LC_ALL
for x in $(docker ps -aq --filter label=kumo.test); do docker rm -fv "$x" >/dev/null 2>&1; done
m=$(awk '/^MemAvailable/{print int($2/1024)}' /proc/meminfo); f=$(df -Pm "$(docker info -f '{{.DockerRootDir}}')" 2>/dev/null | awk 'NR==2{print $4}')
[ "${m:-9999}" -ge 700 ] && [ "${f:-999999}" -ge ` + strconv.FormatInt(size*3>>20+1024, 10) + ` ] || { echo '@room'; exit 0; }
img=$(docker inspect --type container -f '{{.Image}}' ` + id + `) || { echo '@start'; exit 0; }
user=$(docker inspect --type container -f '{{range .Config.Env}}{{println .}}{{end}}' ` + id + ` | sed -n 's/^POSTGRES_USER=//p' | head -n 1); user=${user:-postgres}
pw=$(head -c 18 /dev/urandom | base64 | tr -dc 'A-Za-z0-9')
docker run -d --name ` + name + ` --label kumo.test=1 --network none --memory 1g --cpus 1 --restart no ` + how.run + ` >/dev/null 2>&1 || { echo '@start'; exit 0; }
n=$(command -v setsid || command -v nohup); $n sh -c 'sleep 14400; docker rm -fv ` + name + `' </dev/null >/dev/null 2>&1 &
i=0; while ! docker exec ` + name + ` sh -c ` + quote(how.ready) + ` >/dev/null 2>&1; do i=$((i+1)); [ $i -lt 120 ] && [ "$(docker inspect -f '{{.State.Running}}' ` + name + `)" = true ] || { echo '@start'; exit 0; }; sleep 1; done
echo '@ready'; exit 0`)
	switch {
	case ctx.Err() != nil:
		return out, ErrTimeout
	case e != nil:
		return out, e
	case strings.Contains(text, "@room"):
		return out, ErrTestRoom
	case !strings.Contains(text, "@ready"):
		return out, ErrTestStart
	}
	// The same bytes are read here, to know how many tables there should be.
	pr, pw := io.Pipe()
	type seen struct {
		n int64
		e error
	}
	expected := make(chan seen, 1)
	go func() {
		var x seen
		z, e := gzip.NewReader(pr)
		if x.e = e; e == nil {
			if engine == model.EngineRedis {
				_, x.e = io.Copy(io.Discard, z)
			} else {
				x.n, x.e = tablesIn(engine, z)
			}
		}
		io.Copy(io.Discard, pr)
		expected <- x
	}()
	session, e := c.client.NewSession()
	if e != nil {
		pw.Close()
		return out, ErrRemote
	}
	defer session.Close()
	defer context.AfterFunc(ctx, func() { session.Close() })()
	said := &capped{max: 4096}
	session.Stdin, session.Stdout, session.Stderr = io.TeeReader(in, pw), said, io.Discard
	e = session.Run(`{ gunzip; printf %s ` + quote(how.extra) + `; } | docker exec -i ` + name + ` sh -c ` + quote(how.load) + ` | ` + how.filter + `; exit 0`)
	pw.Close()
	want := <-expected
	if ctx.Err() != nil {
		return out, ErrTimeout
	}
	if e != nil {
		return out, ErrRemote
	}
	if want.e != nil {
		return out, ErrTestBroken
	}
	answer := strings.TrimSpace(said.String())
	if how.count != "" {
		if answer != "0" {
			return out, ErrTestBroken // some order failed
		}
		if answer, e = c.command(`docker exec ` + name + ` sh -c ` + quote(how.count)); e != nil {
			return out, ErrTestBroken
		}
	}
	f := strings.Fields(answer)
	if len(f) != 4 || f[0] != "@found" {
		return out, ErrTestBroken
	}
	var n [3]int64
	for i := range n {
		if n[i], e = strconv.ParseInt(f[i+1], 10, 64); e != nil {
			return out, ErrTestBroken
		}
	}
	if engine == model.EngineRedis {
		out.Keys = n[1]
	} else {
		out.Databases, out.Tables = n[0], n[1]
	}
	if n[2] < want.n {
		return out, ErrTestBroken
	}
	out.At = time.Now().UTC()
	return out, nil
}
