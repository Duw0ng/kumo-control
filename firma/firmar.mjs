// Firmador de versiones de Kumo, para quien lo mantiene.
//
// Está aparte a propósito: no ejecuta Kumo ni ningún otro programa descargado, no
// usa paquetes de terceros y Kumo nunca lo actualiza. Solo usa lo que trae Node.js.
// Leelo entero antes de usarlo; si alguien te pasa otro, comparalo con este.
//
// Firma la versión que está en tu computadora, no la que dice GitHub. Antes te pide la
// huella que calculó GitHub por su lado: si no es la misma, no firma.
import { createCipheriv, createDecipheriv, createHash, createPrivateKey, createPublicKey, generateKeyPairSync, randomBytes, scryptSync, sign, verify } from 'node:crypto';
import { closeSync, existsSync, fsyncSync, mkdirSync, openSync, readdirSync, readFileSync, writeFileSync } from 'node:fs';
import { homedir } from 'node:os';
import { dirname, join } from 'node:path';
import { createInterface } from 'node:readline';
import { fileURLToPath } from 'node:url';

const REPOSITORIO = 'https://github.com/Duw0ng/kumo-control';
const PREFIJO = 'kumo-release-v1\n'; // la clave no firma ninguna otra cosa por error
const here = dirname(fileURLToPath(import.meta.url));
const carpeta = process.env.KUMO_FIRMA || join(homedir(), 'Kumo firma');
const claveFile = join(carpeta, 'kumo-firma.key');
const publicaFile = join(carpeta, 'clave-publica.txt');
const scrypt = { N: 2 ** 17, r: 8, p: 1, maxmem: 256 * 1024 * 1024 };

class Alto extends Error {}
const alto = (m) => { throw new Alto(m); };

// En la consola, lo secreto se lee tecla por tecla y no se muestra nada.
function leerOculto() {
  const { stdin } = process;
  return new Promise((listo, falla) => {
    let texto = '';
    const fin = (hacer) => { stdin.off('data', tecla); stdin.setRawMode(false); stdin.pause(); process.stdout.write('\n'); hacer(); };
    const tecla = (datos) => {
      for (const c of datos) {
        if (c === '\r' || c === '\n') return fin(() => listo(texto));
        if (c === '\u0003' || c === '\u0004') return fin(() => falla(new Alto('Cancelado.')));
        if (c === '\u007f' || c === '\b') texto = [...texto].slice(0, -1).join('');
        else if (c >= ' ') texto += c;
      }
    };
    stdin.setEncoding('utf8');
    stdin.setRawMode(true);
    stdin.on('data', tecla);
    stdin.resume();
  });
}
let lineas; // cuando no es una consola, por ejemplo en las pruebas
async function preguntar(texto, { secreto = false } = {}) {
  if (!process.stdin.isTTY || secreto) process.stdout.write(texto);
  if (!process.stdin.isTTY) {
    lineas ??= createInterface({ input: process.stdin })[Symbol.asyncIterator]();
    const { value, done } = await lineas.next();
    return done ? alto('Cancelado.') : value;
  }
  if (secreto) return leerOculto();
  const rl = createInterface({ input: process.stdin, output: process.stdout });
  return new Promise((listo, falla) => {
    rl.on('SIGINT', () => { rl.close(); falla(new Alto('Cancelado.')); });
    rl.question(texto, (r) => { rl.close(); listo(r); });
  });
}

function guardarNuevo(file, texto, mode) {
  const f = openSync(file, 'wx', mode); // nunca pisa un archivo que ya existe
  writeFileSync(f, texto);
  fsyncSync(f);
  closeSync(f);
}
// La clave pública como la guarda Kumo: los 32 bytes, en base64.
const textoPublico = (privada) => createPublicKey(privada).export({ type: 'spki', format: 'der' }).subarray(-32).toString('base64');

async function crearClave() {
  console.log('\nTodavía no tenés una clave para firmar. La hago ahora.');
  console.log('Elegí una frase larga, de varias palabras (16 letras o más). No se ve mientras la escribís.\n');
  const frase = await preguntar('Frase: ', { secreto: true });
  if (frase.length < 16) alto('Es muy corta: usá 16 letras o más. No cambié nada.');
  if ((await preguntar('Otra vez: ', { secreto: true })) !== frase) alto('No son iguales. No cambié nada.');
  const { privateKey } = generateKeyPairSync('ed25519');
  const [sal, iv] = [randomBytes(16), randomBytes(12)];
  const cifrar = createCipheriv('aes-256-gcm', scryptSync(frase.normalize('NFC'), sal, 32, scrypt), iv);
  const datos = Buffer.concat([cifrar.update(privateKey.export({ type: 'pkcs8', format: 'der' })), cifrar.final(), cifrar.getAuthTag()]);
  mkdirSync(carpeta, { recursive: true });
  guardarNuevo(claveFile, JSON.stringify({ formato: 'kumo-firma-1', sal: sal.toString('base64'), iv: iv.toString('base64'), datos: datos.toString('base64') }) + '\n', 0o600);
  if (textoPublico(abrir(frase)) !== textoPublico(privateKey)) alto('La clave guardada no se puede abrir. Borrá ' + claveFile + ' y probá de nuevo.');
  writeFileSync(publicaFile, textoPublico(privateKey) + '\n');
  console.log('\nListo. Ahora hacé dos cosas:');
  console.log('  1. Copiá esta carpeta a un pendrive:  ' + carpeta);
  console.log('  2. Anotá la frase en otro lado. Sin la carpeta y la frase no vas a poder publicar versiones.');
  console.log('\nEsta es tu CLAVE PÚBLICA. No es secreta y es lo único que se comparte:\n\n  ' + textoPublico(privateKey) + '\n');
}

function abrir(frase) {
  const g = JSON.parse(readFileSync(claveFile, 'utf8'));
  if (g.formato !== 'kumo-firma-1') alto('No reconozco el archivo de la clave.');
  const datos = Buffer.from(g.datos, 'base64');
  const d = createDecipheriv('aes-256-gcm', scryptSync(frase.normalize('NFC'), Buffer.from(g.sal, 'base64'), 32, scrypt), Buffer.from(g.iv, 'base64'));
  d.setAuthTag(datos.subarray(-16));
  return createPrivateKey({ key: Buffer.concat([d.update(datos.subarray(0, -16)), d.final()]), type: 'pkcs8', format: 'der' });
}

const orden = (v) => {
  const [base, extra = 'final.0'] = v.split('-');
  const [etapa, n] = extra.split('.');
  return [...base.split('.').map(Number), ['alpha', 'beta', 'rc', 'final'].indexOf(etapa), Number(n)];
};
const comparar = (a, b) => { const [x, y] = [orden(a), orden(b)]; for (let i = 0; i < 5; i++) if (x[i] !== y[i]) return x[i] - y[i]; return 0; };

// Lo que Kumo necesita encontrar en cada versión. Ni uno más, para que no se cuele otro.
const ARCHIVOS = ['Kumo-Control-windows.zip', 'iniciar.mjs', 'kumo-linux-amd64', 'kumo-linux-arm64', 'kumo-web.tar.gz', 'kumo-windows-amd64.exe'];

// Los archivos de la carpeta tienen que ser, uno por uno, los que dice el manifiesto.
function comprobar(m, dir) {
  if (!/^[0-9a-f]{40}$/.test(m.commit ?? '')) alto('Esta versión no dice de qué código salió: es de prueba. No firmo.');
  const nombres = (m.files ?? []).map((f) => f.name).sort();
  if (nombres.join('\n') !== [...ARCHIVOS].sort().join('\n')) alto('La lista de archivos no es la que corresponde. No firmo.\n' + nombres.join('\n'));
  for (const f of m.files) {
    const file = join(dir, f.name);
    if (!existsSync(file)) alto('Falta ' + file + '. No firmo.');
    const datos = readFileSync(file);
    if (datos.length !== f.size || createHash('sha256').update(datos).digest('hex') !== f.sha256) alto('NO COINCIDE ' + f.name + ' con lo que dice el manifiesto. No firmo.');
  }
}

async function firmar() {
  const versiones = join(here, 'versiones');
  const lista = (existsSync(versiones) ? readdirSync(versiones) : [])
    .filter((v) => /^\d+\.\d+\.\d+(-(alpha|beta|rc)\.\d+)?$/.test(v) && existsSync(join(versiones, v, 'manifest.json')))
    .sort(comparar);
  if (!lista.length) { console.log('\nNo hay ninguna versión para firmar en ' + versiones); return; }
  console.log('\nVersiones que tenés acá: ' + lista.join(', '));
  const version = (await preguntar('¿Cuál firmás? Escribila entera: ')).trim().replace(/^v/, '');
  if (!lista.includes(version)) alto('Esa versión no está. No firmé nada.');
  const salida = join(versiones, version, 'manifest.json.sig');
  const manifiesto = readFileSync(join(versiones, version, 'manifest.json'));
  const m = JSON.parse(manifiesto);
  if (m.version !== version) alto('La carpeta dice ' + version + ' y el archivo dice ' + m.version + '. No firmo.');
  comprobar(m, join(versiones, version));
  const huella = createHash('sha256').update(manifiesto).digest('hex');
  console.log(`\n  Kumo Control ${version}  (${m.at.slice(0, 10)})\n`);
  for (const f of m.files) console.log(`  ${f.sha256.slice(0, 16)}…  ${f.name}`);
  console.log('\n  Código (commit):  ' + m.commit);
  console.log('\n  Huella de tu compilación:\n  ' + huella);
  if (existsSync(salida)) { console.log('\nYa está firmada. La firma está en:\n  ' + salida); return; }
  console.log('\nAbrí el borrador de esta versión en GitHub y copiá la huella que muestra ahí:\n  ' + REPOSITORIO + '/releases\n');
  const otra = (await preguntar('Huella de GitHub: ')).trim().toLowerCase();
  if (!/^[0-9a-f]{64}$/.test(otra)) alto('Eso no es una huella entera (son 64 letras y números). No firmé nada.');
  if (otra !== huella) alto('NO COINCIDEN. GitHub compiló algo distinto de lo que tenés acá.\nNo firmé nada. No publiques esta versión hasta saber por qué.');
  console.log('Coinciden.\n');
  let privada;
  try { privada = abrir(await preguntar('Tu frase: ', { secreto: true })); } catch (e) { if (e instanceof Alto) throw e; alto('La frase no es esa. No firmé nada.'); }
  const publica = existsSync(publicaFile) ? readFileSync(publicaFile, 'utf8').trim() : '';
  if (textoPublico(privada) !== publica) alto('La clave no es la de ' + publicaFile + '. No firmé nada.');
  const mensaje = Buffer.concat([Buffer.from(PREFIJO), manifiesto]);
  const firma = sign(null, mensaje, privada);
  if (!verify(null, mensaje, createPublicKey(privada), firma)) alto('La firma no se pudo comprobar.');
  guardarNuevo(salida, firma.toString('base64') + '\n', 0o644);
  console.log('\nListo. Arrastrá este archivo al borrador en GitHub y recién ahí tocá "Publish release":\n  ' + salida + '\n');
}

try {
  if (existsSync(claveFile) && readFileSync(claveFile)[0] !== 0x7b)
    alto('La clave que hay es de la alpha.27, que se hacía de otra forma.\nSi nunca publicaste una versión con ella, cambiale el nombre a ' + claveFile + ' y volvé a abrir esto para hacer una nueva.');
  if (existsSync(claveFile)) await firmar();
  else await crearClave();
} catch (e) {
  console.error('\n' + (e instanceof Alto ? e.message : 'Error: ' + e.message) + '\n');
  process.exitCode = 1;
}
