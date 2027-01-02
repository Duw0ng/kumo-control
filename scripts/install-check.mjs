// Installs Kumo as somebody who only has the README, and uses it. Only for the
// disposable computers of GitHub.
//   node scripts/install-check.mjs readme   the commands of "Quick start", in a clean clone
//   node scripts/install-check.mjs windows ZIP   the archive of the release
import { execFileSync, spawn, spawnSync } from 'node:child_process';
import { appendFileSync, existsSync, mkdirSync, mkdtempSync, readdirSync, readFileSync } from 'node:fs';
import { createServer } from 'node:net';
import { homedir, tmpdir, userInfo } from 'node:os';
import { join } from 'node:path';

if (process.env.GITHUB_ACTIONS !== 'true' || process.env.RUNNER_ENVIRONMENT !== 'github-hosted') throw new Error('only for a disposable computer of GitHub');
const [mode, zip] = process.argv.slice(2);
const origin = 'http://localhost:8080';
const wait = (ms) => new Promise((ok) => setTimeout(ok, ms));
const ok = (text) => console.log('OK   ' + text);
function need(condition, text) {
  if (!condition) throw new Error(text);
}
let cookie = '';
async function api(method, path, body) {
  const r = await fetch(origin + '/api/v1' + path, {
    method,
    headers: { Origin: origin, Cookie: cookie, ...(body && { 'Content-Type': 'application/json' }) },
    body: body && JSON.stringify(body),
    signal: AbortSignal.timeout(120_000),
  });
  const set = r.headers.getSetCookie().map((c) => c.split(';')[0]);
  if (set.length) cookie = set.join('; ');
  const text = await r.text();
  if (!r.ok) throw new Error(`${method} ${path}: ${r.status} ${text.slice(0, 400)}`);
  return text ? JSON.parse(text) : null;
}
async function until(what, seconds, check) {
  for (const end = Date.now() + seconds * 1000; Date.now() < end; await wait(2000)) {
    try {
      const value = await check();
      if (value) return value;
    } catch {
      // not yet
    }
  }
  throw new Error('it never happened: ' + what);
}
const ready = () => until('Kumo answers', 420, async () => (await fetch(origin + '/api/v1/health/ready')).ok);
async function enter(envFile) {
  const password = /^KUMO_ADMIN_PASSWORD=(.+)$/m.exec(readFileSync(envFile, 'utf8'))?.[1].trim();
  need(password, 'there is no password in .env');
  cookie = '';
  await api('POST', '/login', { username: '', password, code: '', remember: false });
  const page = await (await fetch(origin + '/')).text();
  need(page.includes('<div id="root">'), 'the page is not there');
  return password;
}

async function readme() {
  const text = readFileSync('README.md', 'utf8');
  const block = /^## Quick start$[^]*?^```bash\n([^]*?)^```$/m.exec(text)?.[1];
  need(block?.includes('git clone'), 'the README has no quick start');
  // The last command follows the log for ever. The rest runs as it is written.
  const commands = block.trim().split('\n').filter((l) => !l.includes('logs -f'));
  const dir = mkdtempSync(join(tmpdir(), 'kumo-'));
  const at = commands.findIndex((l) => l.startsWith('cd '));
  need(at > 0, 'the README does not enter the folder');
  commands.splice(at + 1, 0, 'git checkout -q ' + process.env.GITHUB_SHA);
  console.log(commands.join('\n'));
  execFileSync('bash', ['-euc', commands.join('\n')], { cwd: dir, stdio: 'inherit' });
  const folder = join(dir, readdirSync(dir)[0]);
  await ready();
  const password = await enter(join(folder, '.env'));
  ok('the quick start of the README');

  // "Register a real Linux server", with this same computer.
  const sh = (c) => execFileSync('bash', ['-euc', c], { cwd: dir, encoding: 'utf8' }).trim();
  const keygen = /ssh-keygen -t ed25519 -f \S+ -C "[^"]+"/.exec(text)?.[0];
  const print = /ssh-keygen -lf \/etc\/ssh\/\S+/.exec(text)?.[0];
  need(keygen && print, 'the README does not say how to make the key');
  sh(keygen + ' -N ""');
  const ssh = join(homedir(), '.ssh');
  mkdirSync(ssh, { recursive: true, mode: 0o700 });
  appendFileSync(join(ssh, 'authorized_keys'), readFileSync(join(dir, 'kumo-test-key.pub')), { mode: 0o600 });
  sh('chmod go-w "$HOME"; chmod 600 ~/.ssh/authorized_keys; sudo systemctl start ssh');
  const fingerprint = /SHA256:\S+/.exec(sh(print))[0];
  const server = await api('POST', '/servers', {
    name: 'This one',
    host: sh("ip -4 -o addr show docker0 | awk '{print $4}' | cut -d/ -f1"),
    port: 22,
    username: userInfo().username,
    fingerprint,
    privateKey: readFileSync(join(dir, 'kumo-test-key'), 'utf8'),
    control: true,
  });
  const id = '/servers/' + server.id;
  const seen = await api('GET', id + '/snapshot');
  need(seen.containers.some((c) => c.name.includes('kumo-control')), 'it does not see its own containers');
  ok('a server registered with the steps of the README');

  await api('PATCH', id + '/terminal', { enabled: true, confirm: true, password });
  await api('POST', id + '/imports', { name: 'hello', confirm: true, compose: 'services:\n  web:\n    image: nginx:alpine\n    ports: ["127.0.0.1:18080:80"]\n' });
  const plan = await api('GET', id + '/projects/hello/compose');
  const job = await api('POST', id + '/projects/hello/compose', { action: 'apply', confirm: true, revision: plan.revision, defaultTimeoutAcknowledged: true });
  const end = await until('the project runs', 180, async () => {
    const j = await api('GET', '/jobs/' + job.id);
    return !['pending', 'queued', 'running', 'verifying'].includes(j.status) && j;
  });
  need(end.status === 'succeeded', 'the project failed: ' + JSON.stringify(end));
  need((await (await fetch('http://127.0.0.1:18080/')).text()).includes('nginx'), 'the project does not answer');
  ok('a project deployed and answering');

  // "docker compose down" keeps everything, as "Operations" says.
  execFileSync('bash', ['-euc', 'docker compose down && docker compose up -d'], { cwd: folder, stdio: 'inherit' });
  await ready();
  await enter(join(folder, '.env'));
  need((await api('GET', '/servers')).length === 1, 'the server was lost');
  await api('GET', id + '/snapshot');
  ok('down and up: the data and the key are still there');
}

async function windows() {
  const dir = mkdtempSync(join(tmpdir(), 'kumo '));
  // By its whole path: the one of Git does not open a ZIP.
  execFileSync(join(process.env.SystemRoot, 'System32', 'tar.exe'), ['-xf', zip, '-C', dir], { stdio: 'inherit' });
  const root = join(dir, 'Kumo Control');
  const local = join(root, 'local');
  const open = () => spawn('cmd', ['/c', 'Iniciar Kumo.bat'], { cwd: local, stdio: ['ignore', 'inherit', 'inherit'] });
  const cut = (p) => spawnSync('taskkill', ['/PID', String(p.pid), '/T', '/F'], { stdio: 'inherit' });
  // Another program has the usual port of the database: it must not matter.
  const taken = createServer().listen(54329, '127.0.0.1');
  let p = open();
  await ready();
  taken.close();
  await enter(join(root, '.env'));
  need(existsSync(join(local, 'pgdata')), 'the database is somewhere else');
  ok('the first start in Windows');
  // Closing the window ends it at once, without a goodbye.
  cut(p);
  await wait(5000);
  p = open();
  await ready();
  await enter(join(root, '.env'));
  ok('opened again after closing the window');
  cut(p);
}

await (mode === 'windows' ? windows() : readme());
process.exit(0);
