import { ja } from './catalog-ja.ts';
import { more } from './catalog-more.ts';

// Applications reviewed by hand. Each entry only describes: nothing here is
// downloaded or executed until its plan is accepted.
export const REVIEWED = '2027-01-01';

export type Group =
  'web' | 'files' | 'media' | 'notes' | 'monitor' | 'dev' | 'data' | 'ai' | 'home' | 'games';
export type Text = [en: string, es: string];
export const inLanguage = (text: Text, lang: 'en' | 'es' | 'ja') =>
  lang === 'ja' ? ja[text[0]] || text[0] : text[lang === 'es' ? 1 : 0];
export interface Param {
  id: string;
  label: Text;
  value: string;
  pattern: string;
  options?: string[];
  optional?: boolean;
}
export interface App {
  id: string;
  name: string;
  group: Group;
  about: Text;
  license: string;
  memory: number; // MB it needs to work comfortably
  only?: 'amd64'; // has no image for ARM
  port?: { inside: number; value: number; open?: boolean; https?: boolean };
  secrets?: string[]; // generated here and kept in .env
  params?: Param[];
  accept?: { text: Text; url: string }; // must be ticked
  first: Text; // what to do after installing
  compose: string; // {port} is the published port, {image} never varies
}

const zone: Param = {
  id: 'TZ',
  label: ['Time zone', 'Zona horaria'],
  value: 'America/Argentina/Buenos_Aires',
  pattern: '[A-Za-z_]+(/[A-Za-z_+\\-0-9]+){0,2}',
};
const address: Param = {
  id: 'ADDRESS',
  label: ['Final address with https:// (optional)', 'Dirección final con https:// (opcional)'],
  value: '',
  pattern: 'https://[a-z0-9.\\-]+',
  optional: true,
};
const register: Text = [
  'Open it now and create your account: the first person to enter becomes the administrator.',
  'Ábrela enseguida y crea tu cuenta: la primera persona que entra queda como administradora.',
];
const database: Text = [
  'Only this server can reach it. Its password is in the .env file of the project. To use it from another project, connect both to the same network in Docker resources.',
  'Solo la alcanza este servidor. Su contraseña está en el archivo .env del proyecto. Para usarla desde otro proyecto, conecta los dos a la misma red en Recursos Docker.',
];

const first: App[] = [
  {
    id: 'uptime-kuma',
    name: 'Uptime Kuma',
    group: 'monitor',
    about: [
      'Watches websites and services and shows a status page.',
      'Vigila sitios y servicios y muestra una página de estado.',
    ],
    license: 'MIT',
    memory: 256,
    port: { inside: 3001, value: 3001 },
    first: register,
    compose: `services:
  app:
    image: louislam/uptime-kuma:2
    restart: unless-stopped
    ports:
      - "{port}:3001"
    volumes:
      - data:/app/data
volumes:
  data:
`,
  },
  {
    id: 'vaultwarden',
    name: 'Vaultwarden',
    group: 'notes',
    about: [
      'Password manager for the Bitwarden applications.',
      'Gestor de contraseñas para las aplicaciones de Bitwarden.',
    ],
    license: 'AGPL-3.0',
    memory: 128,
    port: { inside: 80, value: 8222 },
    params: [address],
    first: [
      'It needs HTTPS: publish it with a domain first. After creating your account, change SIGNUPS_ALLOWED to "false" in the .env file and apply again.',
      'Necesita HTTPS: publícala primero con un dominio. Después de crear tu cuenta, cambia SIGNUPS_ALLOWED a "false" en el archivo .env y aplica otra vez.',
    ],
    compose: `services:
  app:
    image: vaultwarden/server:latest
    restart: unless-stopped
    ports:
      - "{port}:80"
    environment:
      DOMAIN: \${ADDRESS:-http://localhost}
      SIGNUPS_ALLOWED: \${SIGNUPS_ALLOWED:-true}
    volumes:
      - data:/data
volumes:
  data:
`,
  },
  {
    id: 'wordpress',
    name: 'WordPress',
    group: 'web',
    about: ['Websites and blogs, with its database.', 'Sitios web y blogs, con su base de datos.'],
    license: 'GPL-2.0',
    memory: 768,
    port: { inside: 80, value: 8081 },
    secrets: ['DB_PASSWORD', 'DB_ROOT_PASSWORD'],
    first: register,
    compose: `services:
  app:
    image: wordpress:6-apache
    restart: unless-stopped
    ports:
      - "{port}:80"
    environment:
      WORDPRESS_DB_HOST: db
      WORDPRESS_DB_USER: wordpress
      WORDPRESS_DB_PASSWORD: \${DB_PASSWORD}
      WORDPRESS_DB_NAME: wordpress
    volumes:
      - site:/var/www/html
    depends_on:
      db:
        condition: service_healthy
  db:
    image: mariadb:11.8
    restart: unless-stopped
    environment:
      MARIADB_DATABASE: wordpress
      MARIADB_USER: wordpress
      MARIADB_PASSWORD: \${DB_PASSWORD}
      MARIADB_ROOT_PASSWORD: \${DB_ROOT_PASSWORD}
    volumes:
      - db:/var/lib/mysql
    healthcheck:
      test: ["CMD", "healthcheck.sh", "--connect", "--innodb_initialized"]
      interval: 10s
      timeout: 5s
      retries: 12
    stop_grace_period: 60s
volumes:
  site:
  db:
`,
  },
  {
    id: 'n8n',
    name: 'n8n',
    group: 'dev',
    about: [
      'Automates tasks by joining services with each other.',
      'Automatiza tareas uniendo unos servicios con otros.',
    ],
    license: 'Sustainable Use License',
    memory: 1024,
    port: { inside: 5678, value: 5678 },
    params: [address, zone],
    first: [
      'It needs HTTPS to let you enter: publish it with a domain. Then create your account at once: the first one is the owner.',
      'Necesita HTTPS para dejarte entrar: publícala con un dominio. Después crea tu cuenta enseguida: la primera es la dueña.',
    ],
    compose: `services:
  app:
    image: n8nio/n8n:stable
    restart: unless-stopped
    ports:
      - "{port}:5678"
    environment:
      GENERIC_TIMEZONE: \${TZ}
      TZ: \${TZ}
      WEBHOOK_URL: \${ADDRESS:-}
    volumes:
      - data:/home/node/.n8n
volumes:
  data:
`,
  },
  {
    id: 'gitea',
    name: 'Gitea',
    group: 'dev',
    about: ['Your own Git repositories.', 'Tus propios repositorios de Git.'],
    license: 'MIT',
    memory: 512,
    port: { inside: 3000, value: 3000 },
    first: [
      'Open it now and finish the installation page: whoever does it first decides the administrator.',
      'Ábrela enseguida y completa la página de instalación: quien lo haga primero decide quién administra.',
    ],
    compose: `services:
  app:
    image: gitea/gitea:1
    restart: unless-stopped
    ports:
      - "{port}:3000"
    environment:
      USER_UID: "1000"
      USER_GID: "1000"
    volumes:
      - data:/data
volumes:
  data:
`,
  },
  {
    id: 'jellyfin',
    name: 'Jellyfin',
    group: 'media',
    about: [
      'Your films, series and music on any screen.',
      'Tus películas, series y música en cualquier pantalla.',
    ],
    license: 'GPL-2.0',
    memory: 1024,
    port: { inside: 8096, value: 8096 },
    first: [
      'Open it now and create the administrator. Upload your files to the media folder of the project.',
      'Ábrela enseguida y crea al administrador. Sube tus archivos a la carpeta media del proyecto.',
    ],
    compose: `services:
  app:
    image: jellyfin/jellyfin:10
    restart: unless-stopped
    ports:
      - "{port}:8096"
    volumes:
      - config:/config
      - cache:/cache
      - ./media:/media
volumes:
  config:
  cache:
`,
  },
  {
    id: 'freshrss',
    name: 'FreshRSS',
    group: 'notes',
    about: [
      'Reads news from many sites in one place.',
      'Lee noticias de muchos sitios en un lugar.',
    ],
    license: 'AGPL-3.0',
    memory: 256,
    port: { inside: 80, value: 8083 },
    params: [zone],
    first: register,
    compose: `services:
  app:
    image: freshrss/freshrss:1
    restart: unless-stopped
    ports:
      - "{port}:80"
    environment:
      TZ: \${TZ}
      CRON_MIN: "3,33"
    volumes:
      - data:/var/www/FreshRSS/data
      - extensions:/var/www/FreshRSS/extensions
volumes:
  data:
  extensions:
`,
  },
  {
    id: 'minecraft',
    name: 'Minecraft Java',
    group: 'games',
    about: ['One Minecraft server, without a panel.', 'Un servidor de Minecraft, sin panel.'],
    license: 'Apache-2.0 + Minecraft EULA',
    memory: 3072,
    port: { inside: 25565, value: 25565, open: true },
    params: [
      {
        id: 'TYPE',
        label: ['Type', 'Tipo'],
        value: 'PAPER',
        pattern: '[A-Z]+',
        options: ['PAPER', 'VANILLA', 'FABRIC', 'FORGE', 'NEOFORGE'],
      },
      {
        id: 'VERSION',
        label: ['Minecraft version', 'Versión de Minecraft'],
        value: 'LATEST',
        pattern: '[A-Za-z0-9.\\-]{1,30}',
      },
      {
        id: 'MEMORY',
        label: ['Memory for the game', 'Memoria para el juego'],
        value: '2G',
        pattern: '[1-9][0-9]{0,4}[MG]',
      },
    ],
    accept: {
      text: ['I accept the Minecraft EULA', 'Acepto la EULA de Minecraft'],
      url: 'https://www.minecraft.net/eula',
    },
    first: [
      'The first start takes some minutes. Also open the port in the firewall of your provider. The world is in the data volume: copy it from Backups.',
      'El primer arranque tarda unos minutos. Abre también el puerto en el firewall de tu proveedor. El mundo está en el volumen data: cópialo desde Copias.',
    ],
    compose: `services:
  app:
    image: itzg/minecraft-server:stable
    restart: unless-stopped
    tty: true
    stdin_open: true
    ports:
      - "{port}:25565"
    environment:
      EULA: "TRUE"
      TYPE: \${TYPE}
      VERSION: \${VERSION}
      MEMORY: \${MEMORY}
    volumes:
      - data:/data
    stop_grace_period: 120s
volumes:
  data:
`,
  },
  {
    id: 'crafty',
    name: 'Crafty Controller',
    group: 'games',
    about: [
      'Panel to create and manage several Minecraft servers.',
      'Panel para crear y manejar varios servidores de Minecraft.',
    ],
    license: 'GPL-3.0',
    memory: 2048,
    port: { inside: 8443, value: 8443, https: true },
    first: [
      'The first user and password are in config/default-creds.txt, inside the folder of the project. Players use ports 25565 to 25575: open them in the firewall of your provider.',
      'El primer usuario y contraseña están en config/default-creds.txt, dentro de la carpeta del proyecto. Los jugadores usan los puertos 25565 a 25575: ábrelos en el firewall de tu proveedor.',
    ],
    compose: `services:
  app:
    image: registry.gitlab.com/crafty-controller/crafty-4:latest
    restart: unless-stopped
    ports:
      - "{port}:8443"
      - "25565-25575:25565-25575"
    volumes:
      - ./backups:/crafty/backups
      - ./logs:/crafty/logs
      - ./servers:/crafty/servers
      - ./config:/crafty/app/config
      - ./import:/crafty/import
    stop_grace_period: 120s
`,
  },
  {
    id: 'postgres',
    name: 'PostgreSQL',
    group: 'data',
    about: ['Database.', 'Base de datos.'],
    license: 'PostgreSQL',
    memory: 256,
    port: { inside: 5432, value: 5432 },
    secrets: ['POSTGRES_PASSWORD'],
    first: database,
    compose: `services:
  db:
    image: postgres:17
    restart: unless-stopped
    ports:
      - "{port}:5432"
    environment:
      POSTGRES_PASSWORD: \${POSTGRES_PASSWORD}
    volumes:
      - data:/var/lib/postgresql/data
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U postgres"]
      interval: 10s
      timeout: 5s
      retries: 12
    stop_grace_period: 60s
volumes:
  data:
`,
  },
  {
    id: 'mariadb',
    name: 'MariaDB',
    group: 'data',
    about: ['Database compatible with MySQL.', 'Base de datos compatible con MySQL.'],
    license: 'GPL-2.0',
    memory: 256,
    port: { inside: 3306, value: 3306 },
    secrets: ['MARIADB_ROOT_PASSWORD'],
    first: database,
    compose: `services:
  db:
    image: mariadb:11.8
    restart: unless-stopped
    ports:
      - "{port}:3306"
    environment:
      MARIADB_ROOT_PASSWORD: \${MARIADB_ROOT_PASSWORD}
    volumes:
      - data:/var/lib/mysql
    healthcheck:
      test: ["CMD", "healthcheck.sh", "--connect", "--innodb_initialized"]
      interval: 10s
      timeout: 5s
      retries: 12
    stop_grace_period: 60s
volumes:
  data:
`,
  },
  {
    id: 'redis',
    name: 'Redis',
    group: 'data',
    about: [
      'Fast storage in memory for other programs.',
      'Almacén rápido en memoria para otros programas.',
    ],
    license: 'AGPL-3.0 / RSALv2 / SSPLv1',
    memory: 64,
    port: { inside: 6379, value: 6379 },
    secrets: ['REDIS_PASSWORD'],
    first: database,
    compose: `services:
  db:
    image: redis:8
    restart: unless-stopped
    command: ["redis-server", "--appendonly", "yes", "--requirepass", "\${REDIS_PASSWORD}"]
    ports:
      - "{port}:6379"
    environment:
      REDISCLI_AUTH: \${REDIS_PASSWORD}
    volumes:
      - data:/data
    healthcheck:
      test: ["CMD", "redis-cli", "ping"]
      interval: 10s
      timeout: 5s
      retries: 12
volumes:
  data:
`,
  },
  {
    id: 'adminer',
    name: 'Adminer',
    group: 'data',
    about: [
      'Looks inside databases from the browser.',
      'Mira dentro de las bases de datos desde el navegador.',
    ],
    license: 'Apache-2.0 / GPL-2.0',
    memory: 64,
    port: { inside: 8080, value: 8084 },
    first: [
      'Connect it to the network of your database in Docker resources, and use the name of its container as server. Do not open it to the internet.',
      'Conéctala a la red de tu base de datos en Recursos Docker, y usa el nombre de su contenedor como servidor. No la abras a internet.',
    ],
    compose: `services:
  app:
    image: adminer:5
    restart: unless-stopped
    ports:
      - "{port}:8080"
`,
  },
];

export const apps: App[] = [...first, ...more({ zone, address, register, database })].sort((a, b) =>
  a.name.localeCompare(b.name),
);
export const groups: [Group, Text][] = [
  ['web', ['Websites', 'Sitios web']],
  ['data', ['Databases', 'Bases de datos']],
  ['files', ['Files and documents', 'Archivos y documentos']],
  ['notes', ['Organization', 'Organización']],
  ['media', ['Films, music and books', 'Películas, música y libros']],
  ['dev', ['Development', 'Desarrollo']],
  ['monitor', ['Monitoring and notices', 'Monitoreo y avisos']],
  ['ai', ['Artificial intelligence', 'Inteligencia artificial']],
  ['home', ['Home', 'Casa']],
  ['games', ['Games', 'Juegos']],
];

// Finds by name, description or group, without accents.
const plain = (s: string) =>
  s
    .normalize('NFD')
    .replace(/[\u0300-\u036f]/g, '')
    .toLowerCase();
export function findApps(text: string, group: string): App[] {
  const words = plain(text).split(/\s+/).filter(Boolean);
  return apps.filter((a) => {
    const kind = groups.find((g) => g[0] === a.group)![1];
    const all = plain(
      [a.name, a.id, ...a.about, ...kind, inLanguage(a.about, 'ja'), inLanguage(kind, 'ja')].join(
        ' ',
      ),
    );
    return (!group || a.group === group) && words.every((w) => all.includes(w));
  });
}

const letters = 'ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnpqrstuvwxyz23456789';
export function secret(length = 32): string {
  let out = '';
  while (out.length < length)
    for (const b of crypto.getRandomValues(new Uint8Array(length)))
      if (b < 224 && out.length < length) out += letters[b % 56]; // 224 = 4 × 56: no bias
  return out;
}

export function validParam(p: Param, value: string): boolean {
  if (!value) return !!p.optional;
  return new RegExp('^(?:' + p.pattern + ')$').test(value);
}

// The files of a new project. Values were checked with validParam.
export function render(
  app: App,
  port: number,
  open: boolean,
  values: Record<string, string>,
  make = secret,
): { compose: string; env: string } {
  const env = [
    ...(app.secrets || []).map((s) => s + '=' + make()),
    ...(app.params || []).filter((p) => values[p.id]).map((p) => p.id + '=' + values[p.id]),
  ];
  return {
    compose: app.compose.replace('{port}', (open ? '' : '127.0.0.1:') + port),
    env: env.length ? env.join('\n') + '\n' : '',
  };
}
