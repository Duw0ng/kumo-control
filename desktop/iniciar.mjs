// Lanzador local de Kumo Control para probarlo SIN Docker.
// Levanta un PostgreSQL 16 portable + el servidor de Kumo, solo en 127.0.0.1.
// Todo lo que genera queda en esta carpeta "local" y en ../.env.
import { spawn, spawnSync } from 'node:child_process';
import {
  existsSync, readFileSync, writeFileSync, rmSync, chmodSync, mkdirSync, cpSync, renameSync, readdirSync,
  openSync, fsyncSync, closeSync, readSync, readlinkSync, realpathSync, statSync,
} from 'node:fs';
import { createHash, randomBytes } from 'node:crypto';
import { createServer } from 'node:net';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const root = dirname(here);
const win = process.platform === 'win32';
const exe = win ? '.exe' : '';
const KUMO_VERSION = '0.2.0-alpha.38'; // la que vino con este archivo
const PG_VERSION = '16.13.0-beta.17';
const PG_INTEGRITY = {
  '@embedded-postgres/windows-x64': 'sha512-jLDV9O5KmoZbv4HyF/UdbJZrnYJTdWSpGxP0RsTxV46PBNN5Yi1DbfFIrVEqgx3uMK0YUgo4g9LpGKq2AX9YpA==',
  '@embedded-postgres/linux-x64': 'sha512-NKvxtem0CyJY2AEK7zYtoUaE54gO1i1O8lDlafUK9dLY+RKqZOyX9VcYCcCeI7ne507An2sjlwTE0nx37KpO/Q==',
};
// Windows reparte al azar los puertos desde el 49152, así que el primero puede estar
// tomado por cualquier programa. Solo Kumo usa este puerto: sirve cualquiera libre.
const PG_PORTS = [54329, 25439, 26439, 27439, 28439];
let pgPort = PG_PORTS[0];
const WEB_PORT = 8080;
const pgPkg = '@embedded-postgres/' + (win ? 'windows-x64' : 'linux-x64');
const bin = join(here, 'node_modules', pgPkg, 'native', 'bin');
const data = join(here, 'pgdata');
const pgLog = join(here, 'postgres.log');
const say = (m) => console.log('[kumo] ' + m);
const die = (m) => { console.error('\n[ERROR] ' + m); process.exit(1); };
const wait = (ms) => new Promise((ok) => setTimeout(ok, ms));
const RESTART = 75; // Kumo bajó otra versión y pide que la arranquemos

// Una versión es usable si están su programa y su panel.
const programa = (v) => join(here, `kumo-${v}${exe}`);
const panel = (v) => join(here, 'web-' + v);
const usable = (v) => existsSync(programa(v)) && existsSync(join(panel(v), 'index.html'));
const valida = (v) => /^\d{1,4}\.\d{1,4}\.\d{1,4}(-(alpha|beta|rc)\.\d{1,4})?$/.test(v);
const numeros = (v) => {
  const [base, extra] = v.split('-');
  const [etapa, n] = extra ? extra.split('.') : ['final', '0'];
  return [...base.split('.').map(Number), ['alpha', 'beta', 'rc', 'final'].indexOf(etapa), Number(n)];
};
function posterior(a, b) {
  const [x, y] = [numeros(a), numeros(b)];
  for (let i = 0; i < x.length; i++) if (x[i] !== y[i]) return x[i] > y[i];
  return false;
}
function leerVersion(nombre) {
  const file = join(here, nombre);
  const v = existsSync(file) ? readFileSync(file, 'utf8').trim() : '';
  return valida(v) && usable(v) ? v : '';
}
// Todo lo que hay que recordar de una actualización está en un solo archivo, que se
// cambia de una vez: o está el de antes o está el nuevo, nunca uno a medias.
//   { version }              se usa esa
//   { version, probando }    se está probando otra; si se corta, se vuelve a "version"
const estadoFile = join(here, 'estado.json');
// Que todavía no exista es normal. Que no se pueda leer no: puede haber una
// actualización a la mitad, y elegir una versión al azar la juntaría con otra base.
function leerEstado() {
  if (!existsSync(estadoFile)) return { version: leerVersion('version.txt'), probando: '' };
  let e;
  try { e = JSON.parse(readFileSync(estadoFile, 'utf8')); } catch { e = null; }
  const buena = (v) => typeof v === 'string' && valida(v);
  if (!e || !buena(e.version) || (e.probando !== undefined && !buena(e.probando)))
    die(`No puedo leer ${estadoFile}, que dice qué versión usar. No cambié nada.\n` +
      'Si no estabas actualizando Kumo, borrá ese archivo y volvé a abrir. Si estabas actualizando, no lo borres:\n' +
      'los datos de antes están en ' + join(here, 'respaldos') + '.');
  return { version: e.version, probando: e.probando ?? '' };
}
// Un solo lanzador por carpeta. El sistema suelta el nombre cuando el proceso
// termina, aunque sea de golpe, así que no queda trabado.
function unico() {
  const nombre = 'kumo-' + createHash('sha256').update(here.toLowerCase()).digest('hex').slice(0, 24);
  return new Promise((ok) => {
    const s = createServer((c) => c.destroy());
    s.once('error', () => ok(false));
    s.listen(win ? '\\\\.\\pipe\\' + nombre : '\0' + nombre, () => { s.unref(); ok(true); });
  });
}
function guardarEstado(e) {
  const nuevo = `${estadoFile}.${process.pid}.nuevo`;
  const f = openSync(nuevo, 'w');
  writeFileSync(f, JSON.stringify(e) + '\n');
  fsyncSync(f);
  closeSync(f);
  renameSync(nuevo, estadoFile);
}
// La de la última actualización o la de este archivo: la más nueva.
function versionActual(guardada) {
  const sirve = guardada && usable(guardada);
  return sirve && (!usable(KUMO_VERSION) || posterior(guardada, KUMO_VERSION)) ? guardada : KUMO_VERSION;
}

function portFree(port) {
  return new Promise((ok) => {
    const s = createServer();
    s.once('error', () => ok(false));
    s.listen(port, '127.0.0.1', () => s.close(() => ok(true)));
  });
}

function loadEnv() {
  const file = join(root, '.env');
  if (!existsSync(file)) {
    writeFileSync(file, [
      'POSTGRES_PASSWORD=' + randomBytes(32).toString('base64url'),
      'KUMO_ADMIN_PASSWORD=' + randomBytes(32).toString('base64url'),
      'KUMO_MASTER_KEY=' + randomBytes(32).toString('base64'),
      'KUMO_PUBLIC_ORIGIN=http://localhost:8080',
      '',
    ].join('\n'), { flag: 'wx', mode: 0o600 });
    say('Generé .env con contraseñas aleatorias.');
  }
  const env = {};
  for (const line of readFileSync(file, 'utf8').split(/\r?\n/)) {
    const i = line.indexOf('=');
    if (i > 0 && !line.startsWith('#')) env[line.slice(0, i).trim()] = line.slice(i + 1).trim();
  }
  for (const k of ['POSTGRES_PASSWORD', 'KUMO_ADMIN_PASSWORD', 'KUMO_MASTER_KEY'])
    if (!env[k]) die(`Falta ${k} en ${file}`);
  return env;
}

function installPostgres() {
  if (existsSync(join(bin, 'postgres' + exe))) return;
  say('Descargando PostgreSQL portable desde npm (unos 37 MB, solo la primera vez)...');
  // npm compara lo que baja con esta huella y, si no coincide, no lo instala.
  const dependencies = { [pgPkg]: PG_VERSION };
  const paquete = { name: 'kumo-local', version: '1.0.0', private: true, dependencies };
  writeFileSync(join(here, 'package.json'), JSON.stringify(paquete) + '\n');
  writeFileSync(join(here, 'package-lock.json'), JSON.stringify({
    name: 'kumo-local', version: '1.0.0', lockfileVersion: 3, requires: true,
    packages: {
      '': { name: 'kumo-local', version: '1.0.0', dependencies },
      ['node_modules/' + pgPkg]: {
        version: PG_VERSION,
        resolved: `https://registry.npmjs.org/${pgPkg}/-/${pgPkg.split('/')[1]}-${PG_VERSION}.tgz`,
        integrity: PG_INTEGRITY[pgPkg],
      },
    },
  }) + '\n');
  const r = spawnSync(`npm ci --ignore-scripts --no-audit --no-fund`,
    { cwd: here, stdio: 'inherit', shell: true });
  if (r.status !== 0 || !existsSync(join(bin, 'postgres' + exe))) die('No se pudo descargar PostgreSQL. Revisá la conexión y volvé a intentar.');
}

// stdio "ignore": si PostgreSQL heredara nuestras tuberías, el lanzador quedaría colgado.
const pgctl = (...args) => spawnSync(join(bin, 'pg_ctl' + exe), ['-D', data, ...args], { stdio: 'ignore' }).status === 0;

// Los procesos de PostgreSQL trabajan dentro de la carpeta de la base. En Linux se ve
// cuáles son; en Windows no, y ahí la respuesta es "no sé".
function usanLaBase() {
  if (process.platform !== 'linux') return null;
  const real = realpathSync(data);
  let dudas = false;
  const hay = readdirSync('/proc').some((n) => {
    if (!/^\d+$/.test(n)) return false;
    try { return readlinkSync(`/proc/${n}/cwd`) === real; } catch (e) {
      if (e.code !== 'ENOENT' && /^postgres/.test(nombreDe(n)) && statSync('/proc/' + n).uid === process.getuid()) dudas = true;
      return false;
    }
  });
  return hay || (dudas ? null : false);
}
const nombreDe = (n) => { try { return readFileSync(`/proc/${n}/comm`, 'utf8').trim(); } catch { return ''; } };

// PostgreSQL anota su puerto en la cuarta línea de postmaster.pid.
function puertoAnotado() {
  try { return Number(readFileSync(join(data, 'postmaster.pid'), 'utf8').split('\n')[3]) || 0; } catch { return 0; }
}

// Después de un corte queda anotado un número de proceso. Si ya no existe, PostgreSQL lo
// resuelve solo al arrancar. Si ahora es de otro programa, la nota se aparta, pero solo
// cuando es seguro que nadie usa la base: un puerto callado no lo prueba.
async function corriendo() {
  if (!pgctl('status')) return false;
  pgPort = puertoAnotado() || pgPort;
  for (let i = 0; i < 120; i++) {
    if (!(await portFree(pgPort))) return true;
    if (usanLaBase() === false) {
      say('PostgreSQL se había cortado. Lo vuelvo a iniciar.');
      renameSync(join(data, 'postmaster.pid'), join(here, 'postmaster.pid.viejo'));
      return false;
    }
    await wait(500);
  }
  die('PostgreSQL figura abierto pero no responde, y no es seguro tocar la base así. No cambié nada.\n' +
    'Reiniciá la PC y volvé a abrir Kumo. Si sigue igual, mirá ' + pgLog);
}
async function apagar(mensaje) {
  if ((await corriendo()) && !pgctl('-m', 'fast', '-w', 'stop')) die(mensaje);
}

// Copia en frío de la base antes de estrenar una versión, porque puede migrar las tablas.
const respaldoDe = (v) => join(here, 'respaldos', 'pgdata-antes-de-' + v);
async function backupBeforeUpgrade(version, otraVez = false) {
  const target = respaldoDe(version);
  if (!existsSync(join(data, '.kumo-ready')) || (existsSync(target) && !otraVez)) return;
  await apagar('No pude detener PostgreSQL para hacer el respaldo.');
  say('Respaldando la base antes de actualizar a ' + version + '...');
  mkdirSync(dirname(target), { recursive: true });
  rmSync(target + '.tmp', { recursive: true, force: true });
  cpSync(data, target + '.tmp', { recursive: true });
  if (huella(data) !== huella(target + '.tmp', true)) die('El respaldo de la base salió incompleto. No cambié nada: revisá el espacio libre.');
  if (otraVez) writeFileSync(join(target + '.tmp', '.kumo-auto'), '');
  rmSync(target, { recursive: true, force: true });
  renameSync(target + '.tmp', target);
}

// Un resumen de los nombres y el contenido de una carpeta. Con "asegurar", además espera
// a que cada archivo esté en el disco y no solo en la memoria.
function huella(base, asegurar = false) {
  const total = createHash('sha256');
  const trozo = Buffer.allocUnsafe(1 << 20);
  const ver = (dentro) => {
    for (const x of readdirSync(join(base, dentro), { withFileTypes: true }).sort((a, b) => (a.name < b.name ? -1 : 1))) {
      const p = join(dentro, x.name);
      if (x.isDirectory()) { total.update(`c ${p}\n`); ver(p); continue; }
      const h = createHash('sha256');
      const f = openSync(join(base, p), asegurar ? 'r+' : 'r');
      try {
        for (let n; (n = readSync(f, trozo, 0, trozo.length, null)) > 0;) h.update(trozo.subarray(0, n));
        if (asegurar) fsyncSync(f);
      } finally { closeSync(f); }
      total.update(`a ${p} ${h.digest('hex')}\n`);
    }
  };
  ver('');
  return total.digest('hex');
}

// La versión nueva no arrancó: la base vuelve a como estaba. Se puede cortar en
// cualquier punto y repetir: el respaldo no se toca.
async function volverBase(version) {
  if (existsSync(data)) await apagar('No pude detener PostgreSQL. El respaldo está en ' + respaldoDe(version));
  const [mala, vuelta] = [data + '-fallida', data + '-vuelta'];
  rmSync(vuelta, { recursive: true, force: true });
  cpSync(respaldoDe(version), vuelta, { recursive: true }); // si falta disco, lo que hay no se tocó
  if (huella(respaldoDe(version)) !== huella(vuelta, true)) die('No pude copiar el respaldo entero. Está en ' + respaldoDe(version));
  chmodSync(vuelta, 0o700); // PostgreSQL no acepta una carpeta que otros puedan leer
  rmSync(join(vuelta, '.kumo-auto'), { force: true });
  rmSync(mala, { recursive: true, force: true });
  if (existsSync(data)) renameSync(data, mala);
  renameSync(vuelta, data);
  rmSync(mala, { recursive: true, force: true });
}

// Después de confirmar queda ordenar. Si esto se corta, se completa al arrancar.
function ordenar(version) {
  const lanzador = join(here, `iniciar-${version}.mjs`);
  if (existsSync(lanzador)) renameSync(lanzador, join(here, 'iniciar.mjs'));
  if (!existsSync(join(here, 'respaldos'))) return;
  // De los respaldos que hace una actualización quedan tres. Los demás no se tocan.
  const viejos = readdirSync(join(here, 'respaldos'))
    .map((n) => n.replace('pgdata-antes-de-', ''))
    .filter((v) => valida(v) && existsSync(join(respaldoDe(v), '.kumo-auto')));
  viejos.sort((a, b) => (posterior(a, b) ? -1 : 1));
  for (const v of viejos.slice(3)) rmSync(respaldoDe(v), { recursive: true, force: true });
}

async function startPostgres(env) {
  if (!existsSync(join(data, '.kumo-ready'))) {
    say('Creando la base de datos local...');
    if (existsSync(data)) die(`La carpeta ${data} quedó a medio crear. Borrala y volvé a intentar.`);
    const pw = join(here, '.pw');
    writeFileSync(pw, env.POSTGRES_PASSWORD, { mode: 0o600 });
    const r = spawnSync(join(bin, 'initdb' + exe),
      ['-D', data, '-U', 'kumo', '-A', 'scram-sha-256', '--pwfile=' + pw, '-E', 'UTF8', '--locale=C'], { encoding: 'utf8' });
    rmSync(pw, { force: true });
    if (r.status !== 0) {
      rmSync(data, { recursive: true, force: true });
      die('initdb falló:\n' + (r.error?.message || r.stderr || r.stdout || 'código ' + r.status));
    }
    writeFileSync(join(data, '.kumo-ready'), '');
  }
  if (await corriendo()) { say('PostgreSQL ya estaba corriendo.'); return; }
  say('Iniciando PostgreSQL...');
  for (const puerto of PG_PORTS) {
    if (!(await portFree(puerto))) continue;
    pgPort = puerto;
    if (pgctl('-l', pgLog, '-o', `-p ${puerto} -h 127.0.0.1`, '-w', '-t', '60', 'start')) return;
    if (await portFree(puerto)) break; // el motivo no es el puerto
  }
  const motivo = existsSync(pgLog) ? '\n' + readFileSync(pgLog, 'utf8').trim().split('\n').slice(-5).join('\n') : '';
  die('PostgreSQL no arrancó. Mirá ' + pgLog + motivo);
}

function lanzar(version, env) {
  return spawn(programa(version), [], {
    stdio: 'inherit',
    env: {
      ...process.env,
      // El usuario "kumo" usa la base "postgres" (el paquete portable no trae createdb).
      DATABASE_URL: `postgres://kumo:${encodeURIComponent(env.POSTGRES_PASSWORD)}@127.0.0.1:${pgPort}/postgres?sslmode=disable`,
      KUMO_MASTER_KEY: env.KUMO_MASTER_KEY,
      KUMO_ADMIN_PASSWORD: env.KUMO_ADMIN_PASSWORD,
      KUMO_PUBLIC_ORIGIN: 'http://localhost:8080',
      KUMO_LISTEN: '127.0.0.1:' + WEB_PORT,
      KUMO_WEB_ROOT: panel(version),
      KUMO_SERVER_BUNDLE: join(here, 'servidor-' + version),
      KUMO_UPDATE_DIR: here,
      KUMO_BACKUP_DIR: env.KUMO_BACKUP_DIR || join(here, 'copias'),
      ...Object.fromEntries(
        ['KUMO_AUDIT_RETENTION_DAYS', 'KUMO_RESET_2FA', 'KUMO_PREVIOUS_MASTER_KEY', 'KUMO_UPDATE_KEY', 'KUMO_UPDATE_REPO', 'KUMO_UPDATE_API']
          .filter((k) => env[k])
          .map((k) => [k, env[k]]),
      ),
    },
  });
}

// Espera a que responda esa versión, o a que el proceso termine. Cada pregunta
// tiene su límite: una que queda colgada no alarga la espera.
async function responde(kumo, version, segundos) {
  const limite = Date.now() + segundos * 1000;
  while (Date.now() < limite && !kumo.terminado) {
    try {
      const r = await fetch(`http://127.0.0.1:${WEB_PORT}/api/v1/health`, { signal: AbortSignal.timeout(3000) });
      if (r.ok && (await r.json()).version === version && !kumo.terminado) return true;
    } catch { /* todavía iniciando */ }
    await wait(500);
  }
  return false;
}

async function main() {
  if (!(await unico())) die('Kumo ya se está abriendo o está abierto en otra ventana.');
  for (const n of readdirSync(here)) if (/^estado\.json\.\d+\.nuevo$/.test(n)) rmSync(join(here, n), { force: true }); // de un corte
  const estado = leerEstado();
  if (estado.probando && !usable(estado.version))
    die(`La actualización a ${estado.probando} se cortó y falta la versión de antes, ${estado.version}. No cambié nada:\n` +
      `volvé a poner ${programa(estado.version)} y ${panel(estado.version)}.`);
  // Con una prueba cortada, la que vale es la que había antes, aunque haya otra más nueva.
  let version = estado.probando ? estado.version : versionActual(estado.version);
  if (!usable(version)) die(`Faltan ${programa(version)} o ${panel(version)}`);
  if (!(await portFree(WEB_PORT))) die('El puerto 8080 está ocupado: Kumo ya está abierto u otro programa lo usa.');
  const env = loadEnv();
  installPostgres();
  rmSync(join(here, 'version-nueva.txt'), { force: true }); // de un cierre a la mitad
  if (estado.probando) {
    const cortada = estado.probando;
    if (!existsSync(join(respaldoDe(cortada), '.kumo-ready'))) die(`La actualización a ${cortada} se cortó y falta su respaldo. No cambié nada.`);
    say(`La actualización a ${cortada} se cortó. Vuelvo a la ${version} con los datos de antes...`);
    await volverBase(cortada);
    rmSync(join(here, `iniciar-${cortada}.mjs`), { force: true });
  } else ordenar(version);
  guardarEstado({ version });
  await backupBeforeUpgrade(version);
  await startPostgres(env);

  let kumo;
  let cerrando = false;
  // En Windows, Ctrl+C ya le llega a Kumo por la consola y kill() lo cortaría de golpe:
  // lo dejamos terminar solo, porque espera hasta 60 s a los trabajos en curso.
  process.on('SIGINT', () => {
    cerrando = true;
    say('Cerrando Kumo. Si hay acciones en curso puede tardar hasta un minuto...');
    if (!win) kumo?.kill('SIGTERM');
  });
  for (const s of ['SIGTERM', 'SIGHUP']) process.on(s, () => { cerrando = true; kumo?.kill('SIGTERM'); });

  const arrancar = (v) => {
    const p = lanzar(v, env);
    p.fin = new Promise((ok) => {
      p.on('error', (e) => { console.error('[ERROR] No se pudo ejecutar Kumo: ' + e.message); p.terminado = true; ok(1); });
      p.on('exit', (code) => { p.terminado = true; ok(code ?? 0); });
    });
    return p;
  };

  let anterior = ''; // la que se usaba, mientras se prueba otra
  let codigo = 0;
  for (let primera = true; ; primera = false) {
    kumo = arrancar(version);
    const bien = await responde(kumo, version, anterior ? 120 : 45);
    if (bien) {
      if (anterior) {
        guardarEstado({ version }); // desde acá, la nueva es la que vale
        anterior = '';
        ordenar(version);
        say('Kumo se actualizó a ' + version + '.');
      }
      console.log('\n  Kumo Control ' + version + ' está listo:  http://localhost:8080');
      console.log('  Contraseña de administrador: valor de KUMO_ADMIN_PASSWORD en');
      console.log('  ' + join(root, '.env'));
      console.log('\n  Dejá esta ventana abierta. Para apagarlo: Ctrl+C.\n');
      if (primera && win && !process.argv.includes('--no-abrir')) spawn('cmd', ['/c', 'start', '', 'http://localhost:8080'], { stdio: 'ignore' });
    } else if (anterior && !cerrando) {
      say(`La versión ${version} no arrancó. Vuelvo a la ${anterior} con los datos de antes...`);
      kumo.kill();
      await kumo.fin;
      await volverBase(version);
      rmSync(join(here, `iniciar-${version}.mjs`), { force: true });
      version = anterior;
      anterior = '';
      guardarEstado({ version });
      await startPostgres(env);
      continue;
    } else if (!kumo.terminado) console.error('[ERROR] Kumo no respondió a tiempo.');
    codigo = await kumo.fin;
    if (codigo !== RESTART || cerrando) break;
    const nueva = leerVersion('version-nueva.txt');
    rmSync(join(here, 'version-nueva.txt'), { force: true });
    if (nueva && posterior(nueva, version)) {
      say(`Actualizando de ${version} a ${nueva}...`);
      anterior = version;
      version = nueva;
      await backupBeforeUpgrade(version, true); // detiene PostgreSQL
      guardarEstado({ version: anterior, probando: version });
    }
    await startPostgres(env);
  }
  say('Cerrando PostgreSQL...');
  pgctl('-m', 'fast', '-w', 'stop');
  process.exit(codigo === RESTART ? 0 : codigo);
}
main().catch((e) => die(e.message));
