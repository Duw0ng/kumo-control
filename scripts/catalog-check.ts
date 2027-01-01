// Installs one application of the catalog as Kumo would, and waits until it
// answers. Only for the disposable computers of GitHub: it runs containers.
//   node --experimental-strip-types scripts/catalog-check.ts list | NAME
import { execFileSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { apps, render } from '../web/src/catalog-apps.ts';

const [want] = process.argv.slice(2);
if (want === 'list') {
  console.log(JSON.stringify(apps.map((a) => a.id)));
  process.exit();
}
const app = apps.find((a) => a.id === want);
if (!app) throw new Error('no such application: ' + want);
const dir = mkdtempSync(join(tmpdir(), 'kumo-'));
const values = Object.fromEntries((app.params || []).map((p) => [p.id, p.value || (p.id === 'ADMIN_EMAIL' ? 'me@example.com' : '')]));
const port = app.port!.value;
const { compose, env } = render(app, port, false, values);
writeFileSync(join(dir, 'compose.yaml'), compose);
if (env) writeFileSync(join(dir, '.env'), env);
for (const [, folder] of compose.matchAll(/^\s*- \.\/([\w-]+):/gm)) mkdirSync(join(dir, folder));
const docker = (...args: string[]) =>
  execFileSync('docker', ['compose', ...args], {
    cwd: dir,
    encoding: 'utf8',
    maxBuffer: 1 << 26,
  });
const wait = (ms: number) => new Promise((ok) => setTimeout(ok, ms));
type State = { Service: string; State: string; Health: string };
const states = (): State[] =>
  docker('ps', '-a', '--format', 'json')
    .trim()
    .split('\n')
    .filter(Boolean)
    .map((l) => JSON.parse(l));
const restarts = () =>
  docker('ps', '-aq')
    .trim()
    .split('\n')
    .map((id) =>
      Number(
        execFileSync('docker', ['inspect', '-f', '{{.RestartCount}}', id], {
          encoding: 'utf8',
        }),
      ),
    )
    .reduce((a, b) => a + b, 0);
// Databases and games do not speak HTTP: it is enough that they stay up.
const silent =
  app.group === 'games' ? app.id !== 'crafty' : ['postgres', 'mariadb', 'mysql', 'redis', 'valkey', 'mongodb'].includes(app.id);
process.env.NODE_TLS_REJECT_UNAUTHORIZED = '0'; // crafty signs its own certificate

let answer = '';
try {
  docker('config', '--quiet');
  execFileSync('docker', ['compose', 'pull', '--quiet'], {
    cwd: dir,
    stdio: 'inherit',
  });
  // Many cheap servers are ARM.
  const arm = docker('config', '--images')
    .trim()
    .split('\n')
    .filter(
      (image) =>
        !/"architecture":\s*"arm64"/.test(
          execFileSync('docker', ['buildx', 'imagetools', 'inspect', '--raw', image], { encoding: 'utf8' }),
        ),
    );
  console.log('without ARM: ' + (arm.join(' ') || 'none'));
  if (!!arm.length !== (app.only === 'amd64')) throw new Error('the catalog says something else about ARM');
  docker('up', '-d');
  const end = Date.now() + 8 * 60_000;
  while (Date.now() < end && !answer) {
    await wait(5000);
    const now = states();
    if (silent) {
      if (now.every((s) => s.State === 'running' && (!s.Health || s.Health === 'healthy'))) answer = 'running';
      continue;
    }
    try {
      const r = await fetch(`${app.port!.https ? 'https' : 'http'}://127.0.0.1:${port}/`, {
        redirect: 'manual',
        signal: AbortSignal.timeout(10_000),
      });
      if (r.status < 500) answer = 'HTTP ' + r.status;
    } catch {
      // not yet
    }
  }
  if (!answer) throw new Error('it did not answer');
  const before = restarts();
  await wait(20_000);
  const after = states();
  if (restarts() !== before || after.some((s) => s.State !== 'running' || s.Health === 'unhealthy'))
    throw new Error('it does not stay up: ' + JSON.stringify(after.map((s) => [s.Service, s.State, s.Health])));
  const memory = execFileSync('docker', ['stats', '--no-stream', '--format', '{{.Name}} {{.MemUsage}}'], { encoding: 'utf8' });
  console.log(`OK ${app.id}: ${answer}, restarts ${before}\n${memory}`);
} catch (e) {
  console.log(docker('logs', '--no-color', '--tail', '60'));
  console.log('FAILED ' + app.id + ': ' + (e as Error).message);
  process.exitCode = 1;
}
docker('down', '-v', '--timeout', '5');
