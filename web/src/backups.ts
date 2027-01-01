import type { Backup } from './types';

export function newest(
  list: Backup[],
  server: string,
  container: string,
  files = false,
): Backup | undefined {
  return list.find(
    (b) =>
      b.serverId === server &&
      b.container === container &&
      b.status === 'ok' &&
      (b.engine === 'files') === files,
  );
}

export function backupFile(b: Backup): string {
  const at = new Date(b.startedAt).toISOString();
  return `${b.container}_${at.slice(0, 10)}_${at.slice(11, 13)}${at.slice(14, 16)}.${b.engine === 'files' ? 'tar' : b.engine === 'redis' ? 'rdb' : 'sql'}.gz`;
}

// The password is read inside the container, as when the copy was made.
export function restoreCommand(b: Backup): string {
  if (b.engine === 'redis') return restoreRedis(b);
  const load =
    b.engine === 'postgres'
      ? `psql -U "\${POSTGRES_USER:-postgres}" -d postgres`
      : `MYSQL_PWD="\${MYSQL_ROOT_PASSWORD:-\${MARIADB_ROOT_PASSWORD:-$(cat "\${MYSQL_ROOT_PASSWORD_FILE:-$MARIADB_ROOT_PASSWORD_FILE}")}}" $(command -v mariadb || command -v mysql) -uroot`;
  return `gunzip -c ${backupFile(b)} | docker exec -i ${b.container} sh -c '${load}'`;
}

// Redis reads its snapshot only when it starts, and ignores it when it finds an
// append-only file. A temporary server reads the copy and writes both.
function restoreRedis(b: Backup): string {
  const steps = [
    'cd /data',
    'old=before-$(date +%s)',
    'mkdir $old',
    '{ mv dump.rdb appendonlydir appendonly.aof $old/ 2>/dev/null; cp /copy.rdb dump.rdb; }',
    's=$(command -v redis-server || command -v valkey-server)',
    'c="$(command -v redis-cli || command -v valkey-cli) -s /data/r"',
    '$s --port 0 --unixsocket /data/r --dir /data --dbfilename dump.rdb --save "" --appendonly no --daemonize yes',
    'until $c ping | grep -q PONG; do [ $((i=i+1)) -lt 600 ] && sleep 1 || exit 1; done',
    '$c config set appendonly yes',
    'until $c info persistence | grep -cE "aof_rewrite_(in_progress|scheduled):0" | grep -q 2; do [ $((i=i+1)) -lt 900 ] && sleep 1 || exit 1; done',
    '$c shutdown nosave',
  ];
  return [
    `gunzip -c ${backupFile(b)} > copy.rdb`,
    `docker stop ${b.container}`,
    `docker run --rm --user 0 --volumes-from ${b.container} -v "$PWD/copy.rdb:/copy.rdb:ro" --entrypoint sh $(docker inspect -f '{{.Config.Image}}' ${b.container}) -c '${steps.join(' && ')}'`,
    `docker start ${b.container}`,
  ].join(' && \\\n');
}

// Crafty keeps complete copies of its servers, made with the world saved, in
// its own folder. Copying that and its settings is safer than a live world.
export const craftyFolders = ['/crafty/backups', '/crafty/app/config'];
export const isCrafty = (image: string) => /(^|[/-])crafty/i.test(image);

export function suggestedFolders(image: string, folders: { path: string }[]): string[] {
  const all = folders.map((f) => f.path);
  if (!isCrafty(image)) return all;
  const own = all.filter((p) => craftyFolders.includes(p));
  return own.length ? own : all;
}

// '' when the text is not a folder that can be copied.
export function folderPath(text: string): string {
  const p = text.trim().replace(/\/+$/, '');
  return /^\/[^\n\r]+$/.test(p) && !p.includes('/../') && !/^\/(proc|sys|dev)(\/|$)/.test(p)
    ? p
    : '';
}
