package remote

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/update"
)

var (
	ErrHomeStart   = errors.New("Kumo did not start in the server")
	ErrHomeBuild   = errors.New("the server could not prepare Kumo")
	ErrHomeData    = errors.New("the data of Kumo could not be passed")
	ErrHomeStuck   = errors.New("the update failed and so did going back")
	ErrHomeGone    = errors.New("there is no Kumo in that server")
	ErrHomeFactor  = errors.New("the administrators need the second factor before putting Kumo on the Internet")
	ErrHomeRefused = errors.New("the server is not ready for Kumo")

	homeVersion = regexp.MustCompile(`^[0-9A-Za-z.-]{1,40}$`)
)

// homeDatabase is one exact image: a tag can change its content.
const homeDatabase = "postgres:16.16-alpine@sha256:e7642ac3e515e24afb33f63eb6a21f3326e4c0ae6110129f5ef206ee48502c93"

// homeCompose is how Kumo runs in a server. Both the panel and the database are
// reached only from inside: the proxy or a tunnel do the rest.
const homeCompose = `# Written by Kumo; an update replaces it.
name: ` + model.HomeProject + `
services:
  db:
    image: ${KUMO_DB_IMAGE:-` + homeDatabase + `}
    environment:
      POSTGRES_DB: kumo
      POSTGRES_USER: kumo
      POSTGRES_PASSWORD: ${POSTGRES_PASSWORD:?}
    volumes:
      - postgres_data:/var/lib/postgresql/data
    networks:
      database:
        aliases: [kumo-control-db] # any project of the proxy's network may have a "db"
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U kumo -d kumo"]
      interval: 5s
      timeout: 3s
      retries: 20
    restart: unless-stopped
    logging: &logs
      driver: json-file
      options: {max-size: 10m, max-file: "3"}
  kumo:
    image: kumo-control:${KUMO_VERSION:?}
    pull_policy: never
    environment:
      DATABASE_URL: postgres://kumo:${POSTGRES_PASSWORD}@kumo-control-db:5432/kumo?sslmode=disable
      KUMO_MASTER_KEY: ${KUMO_MASTER_KEY:?}
      KUMO_PREVIOUS_MASTER_KEY: ${KUMO_PREVIOUS_MASTER_KEY:-}
      KUMO_ADMIN_PASSWORD: ${KUMO_ADMIN_PASSWORD:?}
      KUMO_PUBLIC_ORIGIN: ${KUMO_PUBLIC_ORIGIN:?}
      KUMO_TRUSTED_PROXY_CIDRS: ${KUMO_TRUSTED_PROXY_CIDRS:-}
      KUMO_HOST_ALIASES: ${KUMO_HOST_ALIASES:-}
      KUMO_AUDIT_RETENTION_DAYS: ${KUMO_AUDIT_RETENTION_DAYS:-365}
      KUMO_RESET_2FA: ${KUMO_RESET_2FA:-}
      KUMO_HOME_SERVER: ${KUMO_HOME_SERVER:-}
      KUMO_UPDATE_KEY: ${KUMO_UPDATE_KEY:-}
      KUMO_UPDATE_REPO: ${KUMO_UPDATE_REPO:-}
      KUMO_UPDATE_API: ${KUMO_UPDATE_API:-}
      KUMO_LISTEN: 0.0.0.0:8080
      KUMO_WEB_ROOT: /app/web
      KUMO_BACKUP_DIR: /backups
    volumes:
      - backups:/backups
    depends_on:
      db: {condition: service_healthy}
    networks: [database, management]
    ports:
      - "127.0.0.1:${KUMO_PORT:?}:8080"
    extra_hosts:
      - "host.docker.internal:host-gateway"
    healthcheck:
      test: ["CMD", "/app/kumo", "health"]
      interval: 5s
      timeout: 5s
      retries: 12
    stop_grace_period: 75s
    read_only: true
    tmpfs: [/tmp]
    cap_drop: [ALL]
    security_opt: ["no-new-privileges:true"]
    restart: always # also if the power went out while an update had it stopped
    logging: *logs
volumes:
  postgres_data:
  backups:
networks:
  database:
    internal: true
  management: {}
`

// HomeCompose is for the Kumo that updates itself to this version.
func HomeCompose() string { return homeCompose }

// homeImage adds nothing that has to be downloaded.
const homeImage = `FROM scratch
COPY kumo /app/kumo
COPY web /app/web
COPY certs.pem /etc/ssl/certs/ca-certificates.crt
COPY --chown=10001:10001 backups /backups
USER 10001:10001
WORKDIR /app
EXPOSE 8080
ENTRYPOINT ["/app/kumo"]
`

const (
	homeMarker = ".kumo-home"
	// homeLock is next to the folder, which an installation may erase. Whoever
	// holds it is the only one that changes the Kumo of that server.
	homeLock = ".kumo-control.lock"
	// homeExtra puts Kumo in the network of a proxy that is a container: from
	// there it cannot reach a port that only listens in the server itself.
	homeExtra = "compose.override.yaml"
	homeName  = model.HomeProject + "-kumo-1"
)

// homeRecovery is shared by the installation and by the script that stays in
// the server while a version is tried. .kumo-phase says how far it got:
//
//	copy      nothing of the present one has changed
//	swap      the files are being changed: go back
//	try       the new one is starting: it stays if it works
//	back      going back: go on with it
//	kept      the new one was confirmed and written down: only tidy up
//	returned  the one of before works again: only tidy up
//
// Until the last two nothing that serves to go back is erased, and a question
// to the database that fails is never taken as an answer.
const homeRecovery = `LC_ALL=C; export LC_ALL; PATH="$PATH:/usr/local/bin:/usr/bin:/bin:/snap/bin"; export PATH
d="$HOME/kumo/` + model.HomeProject + `"
phase() { echo "$1" >.kumo-phase.new && mv -f .kumo-phase.new .kumo-phase && sync; }
version() { sed -n "s/^KUMO_VERSION='\{0,1\}\([0-9A-Za-z.-]*\).*/\1/p" .env | tail -n 1; }
# Healthy, and the version that .env asks for.
healthy() {
  want="kumo-control:$(version)"; n=0; while [ $n -lt 50 ]; do
    i=$(docker compose ps -aq kumo 2>/dev/null | head -n 1)
    s=$(docker inspect -f '{{.Config.Image}}|{{if .State.Health}}{{.State.Health.Status}}{{end}}|{{.RestartCount}}' "$i" 2>/dev/null)
    case "$s" in "$want|healthy|"*) return 0;; *"|unhealthy|"*) return 1;; esac
    [ "${s##*|}" -gt 2 ] 2>/dev/null && return 1
    sleep 2; n=$((n+1))
  done; return 1; }
sql() { docker compose exec -T db psql -U kumo -d postgres -v ON_ERROR_STOP=1 -qtAc "$1" </dev/null; }
database() { docker compose up -d --wait --wait-timeout 180 db; }
back() {
  echo '== back'
  [ -f .env.before ] && [ -f compose.before ] && phase back || return 1
  docker compose rm -sf kumo || return 1 # removed: after a cut it must not start with the other database
  database || return 1
  there=$(sql "SELECT coalesce(string_agg(datname, ' ' ORDER BY datname), '') FROM pg_database WHERE datname IN ('kumo','kumo_before','kumo_failed')") || return 1
  case "$there" in
  'kumo kumo_before'|'kumo kumo_before kumo_failed')
    sql "DROP DATABASE IF EXISTS kumo_failed WITH (FORCE)" && sql "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname IN ('kumo','kumo_before') AND pid<>pg_backend_pid()" >/dev/null &&
    docker compose exec -T db psql -U kumo -d postgres -v ON_ERROR_STOP=1 -q -1 -c 'ALTER DATABASE kumo RENAME TO kumo_failed' -c 'ALTER DATABASE kumo_before RENAME TO kumo' </dev/null || return 1;;
  'kumo kumo_failed') ;; # both names had changed already
  *) echo "databases: $there"; return 1;;
  esac
  cp -p .env.before .env && cp -p compose.before compose.yaml && { [ ! -f .home.before ] || cp -p .home.before ` + homeMarker + `; } &&
  if [ -f .extra.before ]; then cp -p .extra.before ` + homeExtra + `; else ours && rm -f ` + homeExtra + `; fi; docker compose up -d && healthy || return 1
  phase returned && tidy; }
# One that somebody else wrote is left alone.
ours() { [ ! -f ` + homeExtra + ` ] || head -n 1 ` + homeExtra + ` | grep -q '^# kumo:network '; }
# The note of the version goes first; what serves to go back, last.
kept() { { [ ! -f .home.next ] || mv -f .home.next ` + homeMarker + `; } && phase kept && confirm && tidy; }
# Until this, the new version changes nothing (internal/httpapi/trial.go).
confirm() { n=0; until docker compose exec -T db psql -U kumo -d kumo -v ON_ERROR_STOP=1 -qc "DELETE FROM settings WHERE key='home.trial'" </dev/null; do n=$((n+1)); [ $n -lt 5 ] || return 1; sleep 2; done; }
tidy() {
  rm -f .env.before compose.before .home.before .home.next .env.keep compose.keep .env.mixed compose.next data.kumoself .kumo-back .extra.before extra.next
  sql "DROP DATABASE IF EXISTS kumo_before WITH (FORCE)"; sql "DROP DATABASE IF EXISTS kumo_failed WITH (FORCE)"
  rm -f .kumo-phase && sync; unwatch; return 0; }
# An update that was cut.
settle() {
  p=$(cat .kumo-phase 2>/dev/null)
  if [ -z "$p" ] && [ -f .env.before ]; then p=try; [ ! -f .kumo-back ] || p=back; fi # of alpha.28
  [ -n "$p" ] || return 0
  echo "== cut ($p)"
  docker info >/dev/null 2>&1 && database || return 1 # not the fault of any version
  case "$p" in
  copy) tidy; docker compose up -d;;
  kept) docker compose up -d && confirm && tidy;;
  returned) tidy; docker compose up -d;;
  try) docker compose up -d --force-recreate kumo >/dev/null 2>&1; if healthy; then kept; else back; fi;;
  swap|back) back;;
  *) return 1;;
  esac; }
# While a version is tried, cron looks every two minutes whether the script was
# cut, also after the server restarts. The rest of the crontab is not touched.
tag='# kumo-recover'
crons() { c=$(crontab -l 2>/dev/null); k=$?; [ $k -eq 0 ] || crontab -l 2>&1 | grep -qi 'no crontab'; }
watch() {
  command -v crontab >/dev/null 2>&1 && crons || return 0
  { printf '%s\n' "$c" | grep -vF "$tag" | sed '/./,$!d'; echo "*/2 * * * * sh \"$d/recover.sh\" >>\"$d/recover.log\" 2>&1 $tag"; } | crontab -; return 0; }
unwatch() {
  command -v crontab >/dev/null 2>&1 && crons || return 0
  case "$c" in *"$tag"*) printf '%s\n' "$c" | grep -vF "$tag" | crontab -;; esac; return 0; }
`

const homeRecover = homeRecovery + `exec 9>"$HOME/kumo/` + homeLock + `" && flock -n 9 || exit 0
cd "$d" || exit 1
[ -f .kumo-phase ] || [ -f .env.before ] || { unwatch; exit 0; }
date; settle; code=$?; echo "end $code"; tail -n 200 recover.log >recover.log.new && cat recover.log.new >recover.log; rm -f recover.log.new; exit $code
`

const homeLook = `LC_ALL=C; export LC_ALL
d="$HOME/kumo/` + model.HomeProject + `"
printf '@arch %s\n' "$(uname -m)"
printf '@compose %s\n' "$(docker compose version --short 2>/dev/null)"
printf '@free %s\n' "$(df -Pk "$HOME" | awk 'NR==2{print $4}')"
r=$(docker info --format '{{.DockerRootDir}}' 2>/dev/null); [ -n "$r" ] && [ -d "$r" ] && printf '@root %s\n' "$(df -Pk "$r" 2>/dev/null | awk 'NR==2{print $4}')"
printf '@memory %s\n' "$(awk '/^MemAvailable/{print $2}' /proc/meminfo)"
printf '@busy %s\n' "$(ss -H -tln 2>/dev/null | awk '{print $4}' | sed 's/.*://' | sort -un | tr '\n' ' ')"
for c in /etc/ssl/certs/ca-certificates.crt /etc/pki/tls/certs/ca-bundle.crt /etc/ssl/ca-bundle.pem; do [ -s "$c" ] && { echo "@certs $c"; break; }; done
{ [ -f "$d/.env.before" ] || [ -f "$d/.kumo-phase" ]; } && printf '@cut %s\n' "$(sed -n "s/^KUMO_VERSION='\{0,1\}\([0-9A-Za-z.-]*\).*/\1/p" "$d/.env" | head -n 1)"
docker volume inspect ` + model.HomeProject + `_postgres_data >/dev/null 2>&1 && echo '@volume yes'
[ -f "$d/` + homeMarker + `" ] && printf '@factor %s\n' "$(cd "$d" && docker compose exec -T db psql -U kumo -d kumo -v ON_ERROR_STOP=1 -qtAc "SELECT string_agg(name, ', ' ORDER BY name) FROM users WHERE admin AND NOT disabled AND totp_secret IS NULL" </dev/null 2>/dev/null || echo '?')"
if command -v flock >/dev/null 2>&1; then l="$HOME/kumo/` + homeLock + `"; [ -e "$l" ] && ! flock -n "$l" true 2>/dev/null && echo '@working yes'; else echo '@lock no'; fi
[ -f "$d/.kumo-busy" ] && kill -0 "$(cat "$d/.kumo-busy")" 2>/dev/null && echo '@working yes'
command -v crontab >/dev/null 2>&1 && { pgrep -x cron || pgrep -x crond; } >/dev/null 2>&1 || echo '@cron no'
command -v systemctl >/dev/null 2>&1 && [ "$(systemctl is-enabled docker 2>/dev/null)" = disabled ] && echo '@boot no'
if [ -f "$d/` + homeMarker + `" ]; then printf '@home %s\n' "$(head -c 2000 "$d/` + homeMarker + `" | tr -d '\n')"; elif [ -e "$d/.kumo-new" ]; then echo '@leftover yes'; elif [ -e "$d" ]; then echo '@taken yes'; fi; exit 0`

type homeSite struct {
	plan   model.HomePlan
	certs  string
	proxy  *proxy
	server model.Server
}

var archs = map[string]string{"x86_64": "amd64", "amd64": "amd64", "aarch64": "arm64", "arm64": "arm64"}

func (c *connection) home(ctx context.Context, s model.Server) (*homeSite, error) {
	out, e := c.command(homeLook)
	if e != nil {
		return nil, e
	}
	seen := map[string]string{}
	for line := range strings.Lines(out) {
		if k, v, ok := strings.Cut(strings.TrimSpace(line), " "); ok && strings.HasPrefix(k, "@") {
			seen[k] = strings.TrimSpace(v)
		}
	}
	h := &homeSite{server: s, certs: seen["@certs"], plan: model.HomePlan{Arch: archs[seen["@arch"]], Port: 8090, Problems: []model.MoveNote{}, Notes: []model.MoveNote{}}}
	p := &h.plan
	problem := func(code, detail string) { p.Problems = append(p.Problems, model.MoveNote{Code: code, Detail: detail}) }
	note := func(code, detail string) { p.Notes = append(p.Notes, model.MoveNote{Code: code, Detail: detail}) }
	kib := func(k string) int64 { n, _ := strconv.ParseInt(seen[k], 10, 64); return n << 10 }
	if p.Arch == "" {
		problem("arch", seen["@arch"])
	}
	d, e := newDocker(ctx, c.client)
	if e != nil {
		code, _ := ErrorInfo(e)
		problem("docker", code)
	} else {
		d.close()
		if major, _, _ := strings.Cut(strings.TrimPrefix(seen["@compose"], "v"), "."); major == "" || major == "1" {
			problem("compose", "")
		}
	}
	if seen["@working"] != "" {
		problem("working", "")
	}
	if seen["@lock"] != "" {
		problem("lock", "")
	}
	if seen["@cron"] != "" {
		note("cron", "")
	}
	if seen["@boot"] != "" {
		note("boot", "")
	}
	if h.certs == "" {
		problem("certs", "")
	}
	p.Free, p.Memory = kib("@free"), kib("@memory")
	if r := kib("@root"); r > 0 && r < p.Free {
		p.Free = r
	}
	if p.Free < 2<<30 {
		problem("space", "")
	}
	if p.Memory < 300<<20 {
		note("memory", "")
	}
	if text := seen["@home"]; text != "" {
		var at model.Home
		if json.Unmarshal([]byte(text), &at) != nil || at.Port < 1 || at.Port > 65535 || !homeVersion.MatchString(at.Version) {
			problem("taken", "")
		} else {
			at.Server, at.Name, at.Away = s.ID, s.Name, false
			if v := seen["@cut"]; homeVersion.MatchString(v) && seen["@working"] == "" {
				at.Version = v // the note was not written yet
				note("cut", "")
			}
			p.Installed, p.Port, p.Factor = &at, at.Port, seen["@factor"]
			if update.Newer(at.Version, model.Version) { // the older one would not understand the database
				problem("newer", at.Version)
			}
		}
	} else {
		if seen["@taken"] != "" || seen["@volume"] != "" && seen["@leftover"] == "" {
			problem("taken", "")
		}
		busy := strings.Fields(seen["@busy"])
		for slices.Contains(busy, strconv.Itoa(p.Port)) && p.Port < 8190 {
			p.Port++
		}
	}
	if h.proxy, e = detectProxy(ctx, c); e == nil {
		p.Proxy = h.proxy.Ready && h.proxy.HTTPS && (h.proxy.onHost() || h.proxy.network() != "")
	}
	return h, nil
}

// PlanHome says whether Kumo can live in a server, or what is there.
func (SSH) PlanHome(ctx context.Context, s model.Server, key []byte) (model.HomePlan, error) {
	c, e := connect(ctx, s, key)
	if e != nil {
		return model.HomePlan{}, e
	}
	defer c.Close()
	h, e := c.home(ctx, s)
	if e != nil {
		return model.HomePlan{}, e
	}
	return h.plan, nil
}

// dotenv writes a value so that Compose reads back exactly the same.
func dotenv(v string) string {
	if !strings.ContainsAny(v, "'\n\r") {
		return "'" + v + "'"
	}
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, `$`, `\$`, "\n", `\n`, "\r", `\r`).Replace(v) + `"`
}

func envText(values map[string]string) string {
	b := strings.Builder{}
	for _, k := range slices.Sorted(maps.Keys(values)) {
		b.WriteString(k + "=" + dotenv(values[k]) + "\n")
	}
	return b.String()
}

const homeIncoming = ".kumo-in-"

// homeSettings are the lines of .env that each installation or update decides.
func homeSettings(h model.Home, aliases []string) map[string]string {
	out := map[string]string{"KUMO_VERSION": h.Version, "KUMO_PORT": strconv.Itoa(h.Port), "KUMO_PUBLIC_ORIGIN": HomeAddress(h), "KUMO_TRUSTED_PROXY_CIDRS": "", "KUMO_HOST_ALIASES": "", "KUMO_HOME_SERVER": h.Server}
	if h.Mode == model.HomeDomain {
		// Only the proxy of the server can reach the port, and it arrives from
		// the gateway of a network whose range Docker chooses.
		out["KUMO_TRUSTED_PROXY_CIDRS"] = "10.0.0.0/8,172.16.0.0/12,192.168.0.0/16"
	}
	pairs := []string{}
	for _, a := range aliases {
		pairs = append(pairs, a+"=host.docker.internal")
	}
	out["KUMO_HOST_ALIASES"] = strings.Join(pairs, ",")
	return out
}

// HomeTunnelPort is where the tunnel listens in the computer of whoever uses
// it. It is part of the address that the other Kumo accepts.
const HomeTunnelPort = 8090

func HomeAddress(h model.Home) string {
	if h.Mode == model.HomeDomain {
		return "https://" + h.Host
	}
	// Not "localhost": its cookies would be the ones of the Kumo of here.
	return "http://127.0.0.1:" + strconv.Itoa(HomeTunnelPort)
}

// homeScript installs or updates with what arrived in the folder in. It goes on
// if the connection is lost, and leaves the server as it was when something
// fails. Nothing of the server is touched before holding the lock.
func homeScript(h model.Home, previous, certs, host string, ssh int, in string) string {
	marker, _ := json.Marshal(map[string]any{"version": h.Version, "mode": h.Mode, "host": h.Host, "port": h.Port, "at": h.At})
	fresh := "no"
	if previous == "" {
		fresh = "yes"
	}
	return homeRecovery + `new=` + quote(h.Version) + `; old=` + quote(previous) + `; fresh=` + fresh + `; in="$HOME/kumo/` + in + `"
work() {
undo_new() { cd "$d" && docker compose down -v --timeout 10; docker image rm "kumo-control:$new"; cd "$HOME" && rm -rf -- "$d"; } >/dev/null 2>&1
# The copy counts as good when it has the same tables with the same rows.
count() { docker compose exec -T db psql -U kumo -d "$1" -v ON_ERROR_STOP=1 -qtA </dev/null -c "SELECT string_agg(t.relname || '=' || (xpath('/row/n/text()', query_to_xml(format('SELECT count(*) AS n FROM %I', t.relname), false, true, '')))[1]::text, ' ' ORDER BY t.relname) FROM pg_class t WHERE t.relkind='r' AND t.relnamespace='public'::regnamespace"; }
same() { a=$(count kumo) && b=$(count kumo_before) && [ -n "$a" ] && [ "$a" = "$b" ]; }
# Somebody else may have been here between the plan and the lock.
if [ $fresh = yes ]; then
  if [ -e "$d" ]; then
    [ -e "$d/.kumo-new" ] && [ ! -f "$d/` + homeMarker + `" ] || return 28
    if [ -f "$d/compose.yaml" ]; then (cd "$d" && docker compose down -v --timeout 10) >/dev/null 2>&1; fi; rm -rf -- "$d"
  fi
  if docker volume inspect ` + model.HomeProject + `_postgres_data >/dev/null 2>&1; then return 28; fi
  mkdir "$d" && : >"$d/.kumo-new" && cd "$d" || return 20
else
  cd "$d" && [ -f ` + homeMarker + ` ] || return 28
  settle || return 26
  [ -n "$p" ] || [ "$(version)" = "$old" ] || return 28
  old=$(version)
  rm -rf next data.kumoself .env.next extra.next
fi
echo $$ >.kumo-busy # for the versions before alpha.29
mv "$in/next" next && mv "$in/.env.next" .env.next && { [ ! -f next/` + homeExtra + ` ] || mv next/` + homeExtra + ` extra.next; } && { [ ! -f "$in/data.kumoself" ] || mv "$in/data.kumoself" data.kumoself; } || return 20
[ ! -f extra.next ] || ours || { rm -rf next extra.next .env.next data.kumoself; return 28; }
echo '== image'
cp ` + quote(certs) + ` "next/certs.pem" && docker build -q -t "kumo-control:$new" next || { rm -rf next data.kumoself .env.next; [ $fresh = yes ] && undo_new; return 21; }
mv next/compose.yaml compose.next && rm -rf next
# An older Kumo may be doing this: the new one knows better what it needs.
docker run --rm "kumo-control:$new" server-compose >compose.own 2>/dev/null </dev/null && grep -q '^services:' compose.own && mv compose.own compose.next
rm -f compose.own
# Kumo manages its own server too, and from a container the public address may
# lead nowhere.
p=` + strconv.Itoa(ssh) + `
if ! docker run --rm --add-host host.docker.internal:host-gateway "kumo-control:$new" reach "host.docker.internal:$p" >/dev/null 2>&1; then
  sed -i "s/^KUMO_HOST_ALIASES=.*/KUMO_HOST_ALIASES=''/" .env.next
  docker run --rm "kumo-control:$new" reach ` + quote(net.JoinHostPort(host, strconv.Itoa(ssh))) + ` >/dev/null 2>&1 || echo '@note alone'
fi
if [ $fresh = yes ]; then
  mv compose.next compose.yaml && mv .env.next .env && { [ ! -f extra.next ] || mv extra.next ` + homeExtra + `; } || { undo_new; return 20; }
  echo '== database'
  database || { undo_new; return 21; }
  echo '== data'
  docker compose run --rm -T kumo import - <data.kumoself || { undo_new; return 22; }
  rm -f data.kumoself
  echo '== start'
  docker compose up -d kumo && healthy || { docker compose logs --no-log-prefix --tail 8 kumo; undo_new; return 23; }
  printf '%s\n' ` + quote(string(marker)) + ` >.home.next && mv .home.next ` + homeMarker + ` && sync && rm -f .kumo-new
else
  # What the administrator added stays; what an update decides changes.
  { grep -vE "^($(cut -d= -f1 .env.next | paste -sd '|' -))=" .env; cat .env.next; } >.env.mixed && chmod 600 .env.mixed && rm -f .env.next && mkdir -p -m 700 copies &&
  cat >recover.sh <<'KUMO_RECOVER' && phase copy || return 20
` + homeRecover + `KUMO_RECOVER
  watch
  echo '== copy'
  # Nothing of the present one changes until its copy is complete.
  dump="copies/before-$new.dump"
  database && docker compose stop kumo &&
  sql "DROP DATABASE IF EXISTS kumo_before WITH (FORCE)" && sql "DROP DATABASE IF EXISTS kumo_failed WITH (FORCE)" && sql "CREATE DATABASE kumo_before TEMPLATE kumo" && same &&
  docker compose exec -T db pg_dump -U kumo -Fc kumo >"$dump.part" </dev/null && [ -s "$dump.part" ] && mv "$dump.part" "$dump" &&
  cp -p ` + homeMarker + ` .home.before && printf '%s\n' ` + quote(string(marker)) + ` >.home.next &&
  { [ ! -f ` + homeExtra + ` ] || cp -p ` + homeExtra + ` .extra.before; } && cp -p compose.yaml compose.before && cp -p .env .env.before && phase swap || {
    rm -f "$dump.part"; tidy; docker compose up -d; return 24; }
  echo '== start'
  mv .env.mixed .env && mv compose.next compose.yaml && { if [ -f extra.next ]; then mv extra.next ` + homeExtra + `; elif ours; then rm -f ` + homeExtra + `; fi; } && { [ ! -f data.kumoself ] || docker compose run --rm -T kumo import --replace - <data.kumoself; } && phase try &&
  docker compose exec -T db psql -U kumo -d kumo -v ON_ERROR_STOP=1 -qc "INSERT INTO settings(key, value) VALUES ('home.trial', convert_to('$new', 'UTF8')) ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value" </dev/null &&
  docker compose up -d && healthy || {
    docker compose logs --no-log-prefix --tail 8 kumo
    back && return 25
    return 26; }
  kept || return 26
  ls -t copies/before-*.dump | tail -n +4 | while read -r f; do rm -f -- "$f"; done
  for t in $(docker image ls kumo-control --format '{{.Tag}}'); do [ "$t" = "$new" ] || [ "$t" = "$old" ] || docker image rm "kumo-control:$t"; done >/dev/null 2>&1
fi
return 0; }
{ { exec 9>"$HOME/kumo/` + homeLock + `" && flock -n 9; } 2>/dev/null && { work </dev/null 2>&1; code=$?; } || code=${code:-27}; rm -rf -- "$in"; rm -f "$d/.kumo-busy"; echo "@exit $code"; } | ` + keepGoing + `
`
}

// pour runs a command and writes its input.
func (c *connection) pour(ctx context.Context, script string, write func(io.Writer) error) error {
	session, e := c.client.NewSession()
	if e != nil {
		return ErrRemote
	}
	defer session.Close()
	in, e := session.StdinPipe()
	if e != nil {
		return ErrRemote
	}
	defer context.AfterFunc(ctx, func() { session.Close() })()
	said := &tail{}
	session.Stderr = said
	if e = session.Start(script); e != nil {
		return ErrRemote
	}
	if e = write(in); e != nil {
		return e // without closing: what arrived is not whole
	}
	in.Close()
	if session.Wait() != nil {
		if ctx.Err() != nil {
			return ErrTimeout
		}
		return ErrFileIncomplete
	}
	return nil
}

// packHome sends the program, the panel and the files around them.
func packHome(w io.Writer, f model.HomeFiles, env, extra string) error {
	zip := gzip.NewWriter(w)
	out := tar.NewWriter(zip)
	add := func(name string, mode int64, size int64, r io.Reader) error {
		if e := out.WriteHeader(&tar.Header{Name: name, Mode: mode, Size: size, Typeflag: tar.TypeReg, ModTime: time.Now()}); e != nil {
			return e
		}
		_, e := io.Copy(out, r)
		return e
	}
	folder := func(name string) error {
		return out.WriteHeader(&tar.Header{Name: name + "/", Mode: 0o755, Typeflag: tar.TypeDir, ModTime: time.Now()})
	}
	file := func(name string, mode int64, from string) error {
		in, e := os.Open(from)
		if e != nil {
			return e
		}
		defer in.Close()
		i, e := in.Stat()
		if e != nil {
			return e
		}
		return add(name, mode, i.Size(), in)
	}
	e := errors.Join(folder("next"), folder("next/backups"), file("next/kumo", 0o755, f.Binary))
	if e == nil {
		e = filepath.WalkDir(f.Web, func(p string, d fs.DirEntry, e error) error {
			if e != nil {
				return e
			}
			rel, e := filepath.Rel(f.Web, p)
			if e != nil {
				return e
			}
			name := path.Join("next/web", filepath.ToSlash(rel))
			if d.IsDir() {
				return folder(name)
			}
			return file(name, 0o644, p)
		})
	}
	for name, text := range map[string]string{"next/Dockerfile": homeImage, "next/compose.yaml": homeCompose, "next/" + homeExtra: extra, ".env.next": env} {
		if e == nil && text != "" {
			e = add(name, 0o600, int64(len(text)), strings.NewReader(text))
		}
	}
	return errors.Join(e, out.Close(), zip.Close())
}

// occupied tells whether a name already shows something else: publishing Kumo
// there would take that page off.
func occupied(p model.Proxy, host string, port int) bool {
	return covers(p.Others, host) || slices.ContainsFunc(p.Sites, func(x model.Site) bool {
		return x.Host == host && x.Target != ":"+strconv.Itoa(port) && x.Target != homeName+":8080"
	})
}

// InstallHome puts this version of Kumo in a server, or updates the one there.
// data writes a copy of this Kumo; it goes to a new one, or replaces what the
// one there has when again is set. started is true once Kumo works there, even
// if its domain could not be published.
func (r SSH) InstallHome(ctx context.Context, s model.Server, key []byte, want model.Home, again bool, f func(arch string) (model.HomeFiles, error), data func(io.Writer) error, out io.Writer) (done model.Home, started bool, e error) {
	say := func(format string, a ...any) { fmt.Fprintf(out, format+"\n", a...) }
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	c, e := connect(ctx, s, key)
	if e != nil {
		return want, false, e
	}
	defer c.Close()
	go keepAlive(ctx, c)
	h, e := c.home(ctx, s)
	if e != nil {
		return want, false, e
	}
	if len(h.plan.Problems) > 0 || want.Mode == model.HomeDomain && (!h.plan.Proxy || !ValidSiteHost(want.Host)) {
		return want, false, ErrHomeRefused
	}
	// The accounts that count are the ones of the Kumo that will be on the
	// Internet, unless the data of this one replaces them.
	if at := h.plan.Installed; want.Mode == model.HomeDomain && at != nil && !again && at.Mode != model.HomeDomain && h.plan.Factor != "" {
		return want, false, ErrHomeFactor
	}
	if want.Mode == model.HomeDomain && occupied(h.proxy.Proxy, want.Host, h.plan.Port) {
		return want, false, ErrSiteTaken
	}
	files, e := f(h.plan.Arch)
	if e != nil {
		return want, false, ErrHomeBuild
	}
	want.Port, want.At, want.Server = h.plan.Port, time.Now().UTC(), s.ID
	env := homeSettings(want, files.Aliases)
	previous := ""
	if h.plan.Installed != nil {
		previous = h.plan.Installed.Version
	} else {
		maps.Copy(env, files.Settings)
	}
	extra, site := "", model.SiteRequest{Host: want.Host, Port: want.Port}
	if want.Mode == model.HomeDomain && !h.proxy.onHost() {
		extra = overrideText(h.proxy.network(), []string{"kumo"}, false)
		site = model.SiteRequest{Host: want.Host, Port: 8080, Container: homeName}
	}
	say("→ %s", s.Name)
	say("  kumo %s, %s, 127.0.0.1:%d", want.Version, h.plan.Arch, want.Port)
	// It arrives in a folder of its own, so that two at once do not mix.
	in := homeIncoming + rand.Text()
	dir := `cd "$HOME/kumo/` + in + `" && umask 077 && `
	sent := &counter{last: time.Now(), tell: func(n int64) { say("  … %d MB", n>>20) }}
	prepare := `umask 077; mkdir -p "$HOME/kumo"; find "$HOME/kumo" -maxdepth 1 -name '` + homeIncoming + `*' -mmin +1440 -exec rm -rf -- {} +; mkdir "$HOME/kumo/` + in + `" && `
	if e = c.pour(ctx, prepare+dir+`tar -xzf - --no-same-owner && chmod -R go+rX next`, func(w io.Writer) error {
		return packHome(io.MultiWriter(w, sent), files, envText(env), extra)
	}); e == nil && (previous == "" || again) {
		if e = c.pour(ctx, dir+`cat >data.part && mv data.part data.kumoself`, data); e != nil {
			e = errors.Join(ErrHomeData, e)
		}
	}
	if e != nil {
		c.command(`rm -rf -- "$HOME/kumo/` + in + `"`)
		return want, false, e
	}
	seen := &notes{out: out}
	code, e := c.follow(ctx, homeScript(want, previous, h.certs, s.Host, s.Port, in), seen)
	if e != nil {
		return want, false, e
	}
	if seen.alone {
		say("⚠ host.docker.internal:%d", s.Port)
	}
	switch code {
	case 0:
	case 22:
		return want, false, ErrHomeData
	case 23, 25:
		return want, false, ErrHomeStart
	case 26:
		return want, false, ErrHomeStuck
	case 27, 28: // another installation, now or since the plan
		return want, false, ErrHomeRefused
	default:
		return want, false, ErrHomeBuild
	}
	before := ""
	if h.plan.Installed != nil && h.plan.Installed.Mode == model.HomeDomain {
		before = h.plan.Installed.Host
	}
	s.Terminal, s.Control = true, true
	if before != "" && before != want.Host {
		if e = r.Unpublish(ctx, s, key, before); e != nil && !errors.Is(e, ErrSiteMissing) {
			say("⚠ %s: %s", before, e)
		}
	}
	if want.Mode == model.HomeDomain {
		say("== https://%s", want.Host)
		if _, e = r.Publish(ctx, s, key, site); e != nil {
			return want, true, e
		}
	}
	return want, true, nil
}

// notes passes the output on and keeps the remarks of the script.
type notes struct {
	out   io.Writer
	alone bool
}

func (n *notes) Write(p []byte) (int, error) {
	if text := string(p); strings.Contains(text, "@note alone") {
		n.alone = true
		if _, e := io.WriteString(n.out, strings.ReplaceAll(text, "@note alone\n", "")); e != nil {
			return 0, e
		}
		return len(p), nil
	}
	return n.out.Write(p)
}

// SwitchHome starts or stops the Kumo of a server, without its database.
func (SSH) SwitchHome(ctx context.Context, s model.Server, key []byte, on bool) error {
	c, e := connect(ctx, s, key)
	if e != nil {
		return e
	}
	defer c.Close()
	action := "rm -sf" // only stopped, it would come back when the server restarts
	if on {
		action = "up -d --wait --wait-timeout 90"
	}
	out, e := c.command(`cd "$HOME/kumo/` + model.HomeProject + `" 2>/dev/null && [ -f ` + homeMarker + ` ] || { echo '@gone'; exit 0; }; docker compose ` + action + ` kumo >/dev/null 2>&1 </dev/null; echo "@exit $?"`)
	switch {
	case e != nil && timedOut(ctx, e):
		return ErrTimeout
	case e != nil:
		return e
	case strings.Contains(out, "@gone"):
		return ErrHomeGone
	case !strings.Contains(out, "@exit 0"):
		return ErrHomeStart
	}
	return nil
}

// CopyHome brings an encrypted copy of the Kumo of a server, running or not.
func (SSH) CopyHome(ctx context.Context, s model.Server, key []byte, out io.Writer) error {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	c, e := connect(ctx, s, key)
	if e != nil {
		return e
	}
	defer c.Close()
	go keepAlive(ctx, c)
	session, e := c.client.NewSession()
	if e != nil {
		return ErrRemote
	}
	defer session.Close()
	defer context.AfterFunc(ctx, func() { session.Close() })()
	session.Stdout, session.Stderr = out, io.Discard
	if session.Run(`cd "$HOME/kumo/`+model.HomeProject+`" 2>/dev/null && [ -f `+homeMarker+` ] || exit 1; if [ -n "$(docker compose ps -q --status running kumo)" ]; then docker compose exec -T kumo /app/kumo export - </dev/null; else docker compose run --rm -T kumo export - </dev/null; fi`) != nil {
		return ErrHomeData
	}
	return nil
}

// Tunnel opens connections to one port that only the server itself reaches.
type Tunnel struct {
	c    *connection
	port string
	stop context.CancelFunc
}

func (SSH) OpenTunnel(ctx context.Context, s model.Server, key []byte, port int) (*Tunnel, error) {
	c, e := connect(ctx, s, key)
	if e != nil {
		return nil, e
	}
	alive, stop := context.WithCancel(context.Background())
	go keepAlive(alive, c)
	return &Tunnel{c, strconv.Itoa(port), stop}, nil
}
func (t *Tunnel) Dial() (net.Conn, error) { return t.c.client.Dial("tcp", "127.0.0.1:"+t.port) }
func (t *Tunnel) Close()                  { t.stop(); t.c.Close() }
