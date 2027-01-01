import type { App, Param, Text } from './catalog-apps';

// Most applications are one program with its data. The ones that need more
// write their own file. Every entry is installed by .github/workflows/catalog.yml.
interface Simple {
  image: string;
  port: number;
  data?: string[]; // folders inside the container that are kept
  files?: Record<string, string>; // folders of the project, to upload files to
  env?: Record<string, string>;
  command?: string;
  protocol?: string;
  user?: string; // when its own user cannot write in a new volume
}
function single(x: Simple): string {
  const data = x.data || [];
  const files = Object.entries(x.files || {});
  const name = (i: number) => (i ? 'data' + (i + 1) : 'data');
  return [
    'services:',
    '  app:',
    '    image: ' + x.image,
    '    restart: unless-stopped',
    ...(x.user ? [`    user: "${x.user}"`] : []),
    ...(x.command ? ['    command: ' + x.command] : []),
    '    ports:',
    `      - "{port}:${x.port}${x.protocol || ''}"`,
    ...(x.env
      ? ['    environment:', ...Object.entries(x.env).map(([k, v]) => `      ${k}: "${v}"`)]
      : []),
    ...(data.length || files.length ? ['    volumes:'] : []),
    ...data.map((d, i) => `      - ${name(i)}:${d}`),
    ...files.map(([d, at]) => `      - ./${d}:${at}`),
    ...(data.length ? ['volumes:', ...data.map((_, i) => `  ${name(i)}:`)] : []),
    '',
  ].join('\n');
}
const waitDb = `    depends_on:
      db:
        condition: service_healthy
`;
const postgres = (name: string) => `  db:
    image: postgres:17
    restart: unless-stopped
    environment:
      POSTGRES_USER: ${name}
      POSTGRES_DB: ${name}
      POSTGRES_PASSWORD: \${DB_PASSWORD}
    volumes:
      - db:/var/lib/postgresql/data
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U ${name}"]
      interval: 10s
      timeout: 5s
      retries: 12
    stop_grace_period: 60s
`;
const mariadb = (name: string) => `  db:
    image: mariadb:11.8
    restart: unless-stopped
    environment:
      MARIADB_DATABASE: ${name}
      MARIADB_USER: ${name}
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
`;

const open: Text = [
  'Anyone who reaches it can use it, because it has no password. Leave it closed, or publish it only behind one.',
  'Cualquiera que llegue puede usarla, porque no tiene contraseña. Déjala cerrada, o publícala solo detrás de una.',
];
const nothing: Text = ['It is ready: open it.', 'Ya está lista: ábrela.'];
const secretIn = (user: string, key: string): Text => [
  `Enter with ${user} and the password ${key} of the .env file of the project.`,
  `Entra con ${user} y la contraseña ${key} del archivo .env del proyecto.`,
];
const changeIt = (user: string, password: string): Text => [
  `Enter now with ${user} and ${password}, and change that password before publishing it: everybody knows it.`,
  `Entra enseguida con ${user} y ${password}, y cambia esa contraseña antes de publicarla: la conoce todo el mundo.`,
];

const upload = (folder: string): Text => [
  `Open it now and create your account: the first person to enter becomes the administrator. Upload your files to the ${folder} folder of the project, from Files.`,
  `Ábrela enseguida y crea tu cuenta: la primera persona que entra queda como administradora. Sube tus archivos a la carpeta ${folder} del proyecto, desde Archivos.`,
];

export function more(x: { zone: Param; address: Param; register: Text; database: Text }): App[] {
  const { zone, address, register, database } = x;
  const email: Param = {
    id: 'ADMIN_EMAIL',
    label: ['Your email, to sign in', 'Tu correo, para entrar'],
    value: 'admin@example.com',
    pattern: '[A-Za-z0-9._+\\-]+@[A-Za-z0-9.\\-]+\\.[A-Za-z]{2,}',
  };
  const one = (
    id: string,
    name: string,
    group: App['group'],
    about: Text,
    license: string,
    memory: number,
    value: number,
    first: Text,
    run: Simple,
    rest: Partial<App> = {},
  ): App => ({
    id,
    name,
    group,
    about,
    license,
    memory,
    port: { inside: run.port, value },
    first,
    compose: single(run),
    ...rest,
  });
  return [
    // Websites
    {
      id: 'ghost',
      name: 'Ghost',
      group: 'web',
      about: ['Blog and newsletters.', 'Blog y boletines por correo.'],
      license: 'MIT',
      memory: 1024,
      port: { inside: 2368, value: 2368 },
      secrets: ['DB_PASSWORD', 'DB_ROOT_PASSWORD'],
      params: [address],
      first: [
        'Publish it with the address you wrote, and create your account in /ghost at once: the first one is the owner.',
        'Publícala con la dirección que escribiste y crea tu cuenta enseguida en /ghost: la primera es la dueña.',
      ],
      compose: `services:
  app:
    image: ghost:6-alpine
    restart: unless-stopped
    ports:
      - "{port}:2368"
    environment:
      url: \${ADDRESS:-http://localhost:2368}
      database__client: mysql
      database__connection__host: db
      database__connection__user: ghost
      database__connection__password: \${DB_PASSWORD}
      database__connection__database: ghost
    volumes:
      - content:/var/lib/ghost/content
${waitDb}  db:
    image: mysql:8.4
    restart: unless-stopped
    environment:
      MYSQL_DATABASE: ghost
      MYSQL_USER: ghost
      MYSQL_PASSWORD: \${DB_PASSWORD}
      MYSQL_ROOT_PASSWORD: \${DB_ROOT_PASSWORD}
    volumes:
      - db:/var/lib/mysql
    healthcheck:
      test: ["CMD-SHELL", "mysql -h 127.0.0.1 -ughost -p$\${MYSQL_PASSWORD} -e 'SELECT 1' ghost"]
      interval: 10s
      timeout: 5s
      retries: 18
    stop_grace_period: 60s
volumes:
  content:
  db:
`,
    },
    {
      id: 'matomo',
      name: 'Matomo',
      group: 'web',
      about: [
        'Statistics of the visits of your sites.',
        'Estadísticas de las visitas a tus sitios.',
      ],
      license: 'GPL-3.0',
      memory: 768,
      port: { inside: 80, value: 8085 },
      secrets: ['DB_PASSWORD', 'DB_ROOT_PASSWORD'],
      first: [
        'Open it now and follow the installation: the data of the database is already filled in, and there you create the administrator.',
        'Ábrela enseguida y sigue la instalación: los datos de la base ya están puestos, y ahí creas al administrador.',
      ],
      compose: `services:
  app:
    image: matomo:5-apache
    restart: unless-stopped
    ports:
      - "{port}:80"
    environment:
      MATOMO_DATABASE_HOST: db
      MATOMO_DATABASE_ADAPTER: mysql
      MATOMO_DATABASE_USERNAME: matomo
      MATOMO_DATABASE_PASSWORD: \${DB_PASSWORD}
      MATOMO_DATABASE_DBNAME: matomo
    volumes:
      - site:/var/www/html
${waitDb}${mariadb('matomo')}volumes:
  site:
  db:
`,
    },
    {
      id: 'umami',
      name: 'Umami',
      group: 'web',
      about: [
        'Simple statistics of visits, without cookies.',
        'Estadísticas de visitas simples, sin cookies.',
      ],
      license: 'MIT',
      memory: 512,
      port: { inside: 3000, value: 3007 },
      secrets: ['DB_PASSWORD', 'APP_SECRET'],
      first: changeIt('admin', 'umami'),
      compose: `services:
  app:
    image: ghcr.io/umami-software/umami:postgresql-latest
    restart: unless-stopped
    ports:
      - "{port}:3000"
    environment:
      DATABASE_URL: postgresql://umami:\${DB_PASSWORD}@db:5432/umami
      APP_SECRET: \${APP_SECRET}
${waitDb}${postgres('umami')}volumes:
  db:
`,
    },
    {
      id: 'directus',
      name: 'Directus',
      group: 'web',
      about: [
        'Contents and an API for your website or application.',
        'Contenidos y una API para tu web o aplicación.',
      ],
      license: 'BSL 1.1',
      memory: 512,
      port: { inside: 8055, value: 8055 },
      secrets: ['ADMIN_PASSWORD', 'SECRET'],
      params: [email, address],
      first: [
        secretIn('your email', 'ADMIN_PASSWORD')[0],
        secretIn('tu correo', 'ADMIN_PASSWORD')[1],
      ],
      compose: single({
        image: 'directus/directus:11',
        port: 8055,
        data: ['/directus/database', '/directus/uploads'],
        env: {
          SECRET: '${SECRET}',
          ADMIN_EMAIL: '${ADMIN_EMAIL}',
          ADMIN_PASSWORD: '${ADMIN_PASSWORD}',
          DB_CLIENT: 'sqlite3',
          DB_FILENAME: '/directus/database/data.db',
          PUBLIC_URL: '${ADDRESS:-}',
        },
      }),
    },
    // Files and documents
    {
      id: 'nextcloud',
      name: 'Nextcloud',
      group: 'files',
      about: [
        'Your files, calendar and contacts on every device.',
        'Tus archivos, calendario y contactos en todos tus dispositivos.',
      ],
      license: 'AGPL-3.0',
      memory: 1536,
      port: { inside: 80, value: 8086 },
      secrets: ['DB_PASSWORD', 'DB_ROOT_PASSWORD'],
      params: [
        {
          id: 'DOMAIN',
          label: ['Its domain, without https:// (optional)', 'Su dominio, sin https:// (opcional)'],
          value: '',
          pattern: '[a-z0-9.\\-]+',
          optional: true,
        },
      ],
      first: [
        'Open it now and create the administrator: the first person to enter decides it. If you publish it, it only accepts the domain you wrote.',
        'Ábrela enseguida y crea al administrador: lo decide la primera persona que entra. Si la publicas, solo acepta el dominio que escribiste.',
      ],
      compose: `services:
  app:
    image: nextcloud:stable-apache
    restart: unless-stopped
    ports:
      - "{port}:80"
    environment:
      MYSQL_HOST: db
      MYSQL_DATABASE: nextcloud
      MYSQL_USER: nextcloud
      MYSQL_PASSWORD: \${DB_PASSWORD}
      REDIS_HOST: redis
      NEXTCLOUD_TRUSTED_DOMAINS: localhost \${DOMAIN:-}
      TRUSTED_PROXIES: 172.16.0.0/12
    volumes:
      - site:/var/www/html
${waitDb}  redis:
    image: redis:8
    restart: unless-stopped
${mariadb('nextcloud')}volumes:
  site:
  db:
`,
    },
    {
      id: 'immich',
      name: 'Immich',
      group: 'files',
      about: [
        'Your photos and videos, with a phone application.',
        'Tus fotos y videos, con aplicación para el teléfono.',
      ],
      license: 'AGPL-3.0',
      memory: 6144,
      port: { inside: 2283, value: 2283 },
      secrets: ['DB_PASSWORD'],
      first: register,
      compose: `services:
  app:
    image: ghcr.io/immich-app/immich-server:release
    restart: unless-stopped
    ports:
      - "{port}:2283"
    environment:
      DB_HOSTNAME: db
      DB_USERNAME: postgres
      DB_DATABASE_NAME: immich
      DB_PASSWORD: \${DB_PASSWORD}
      REDIS_HOSTNAME: redis
    volumes:
      - photos:/data
${waitDb}  immich-machine-learning:
    image: ghcr.io/immich-app/immich-machine-learning:release
    restart: unless-stopped
    volumes:
      - models:/cache
  redis:
    image: valkey/valkey:8
    restart: unless-stopped
  db:
    image: ghcr.io/immich-app/postgres:14-vectorchord0.4.3-pgvectors0.2.0
    restart: unless-stopped
    shm_size: 128mb
    environment:
      POSTGRES_USER: postgres
      POSTGRES_DB: immich
      POSTGRES_PASSWORD: \${DB_PASSWORD}
      POSTGRES_INITDB_ARGS: --data-checksums
    volumes:
      - db:/var/lib/postgresql/data
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U postgres -d immich"]
      interval: 10s
      timeout: 5s
      retries: 18
    stop_grace_period: 60s
volumes:
  photos:
  models:
  db:
`,
    },
    {
      id: 'paperless',
      name: 'Paperless-ngx',
      group: 'files',
      about: [
        'Keeps your scanned papers and finds them by their text.',
        'Guarda tus papeles escaneados y los encuentra por su texto.',
      ],
      license: 'GPL-3.0',
      memory: 2048,
      port: { inside: 8000, value: 8010 },
      secrets: ['DB_PASSWORD', 'SECRET_KEY', 'ADMIN_PASSWORD'],
      params: [address, zone],
      first: secretIn('admin', 'ADMIN_PASSWORD'),
      compose: `services:
  app:
    image: ghcr.io/paperless-ngx/paperless-ngx:latest
    restart: unless-stopped
    ports:
      - "{port}:8000"
    environment:
      PAPERLESS_REDIS: redis://redis:6379
      PAPERLESS_DBHOST: db
      PAPERLESS_DBUSER: paperless
      PAPERLESS_DBNAME: paperless
      PAPERLESS_DBPASS: \${DB_PASSWORD}
      PAPERLESS_SECRET_KEY: \${SECRET_KEY}
      PAPERLESS_ADMIN_USER: admin
      PAPERLESS_ADMIN_PASSWORD: \${ADMIN_PASSWORD}
      PAPERLESS_URL: \${ADDRESS:-}
      PAPERLESS_TIME_ZONE: \${TZ}
      PAPERLESS_OCR_LANGUAGE: spa+eng
    volumes:
      - data:/usr/src/paperless/data
      - media:/usr/src/paperless/media
${waitDb}  redis:
    image: redis:8
    restart: unless-stopped
${postgres('paperless')}volumes:
  data:
  media:
  db:
`,
    },
    one(
      'stirling-pdf',
      'Stirling PDF',
      'files',
      [
        'Joins, splits, signs and converts PDF files.',
        'Une, separa, firma y convierte archivos PDF.',
      ],
      'MIT (core)',
      1536,
      8087,
      open,
      {
        image: 'stirlingtools/stirling-pdf:latest',
        port: 8080,
        data: ['/configs'],
        env: { SECURITY_ENABLELOGIN: 'false' },
      },
    ),
    one(
      'syncthing',
      'Syncthing',
      'files',
      [
        'Keeps folders equal between your devices.',
        'Mantiene carpetas iguales entre tus dispositivos.',
      ],
      'MPL-2.0',
      256,
      8384,
      [
        'Open it and set a user and a password in its settings before publishing it.',
        'Ábrela y pon un usuario y una contraseña en sus ajustes antes de publicarla.',
      ],
      { image: 'syncthing/syncthing:latest', port: 8384, data: ['/var/syncthing'] },
    ),
    one(
      'docuseal',
      'DocuSeal',
      'files',
      ['Documents to fill in and sign online.', 'Documentos para completar y firmar en línea.'],
      'AGPL-3.0',
      512,
      3002,
      register,
      { image: 'docuseal/docuseal:latest', port: 3000, data: ['/data'] },
    ),
    one(
      'privatebin',
      'PrivateBin',
      'files',
      ['Shares encrypted text that deletes itself.', 'Comparte texto cifrado que se borra solo.'],
      'Zlib',
      64,
      8088,
      nothing,
      { image: 'privatebin/nginx-fpm-alpine:latest', port: 8080, data: ['/srv/data'] },
    ),
    // Films, music and books
    one(
      'navidrome',
      'Navidrome',
      'media',
      [
        'Your music, as your own streaming service.',
        'Tu música, como tu propio servicio de streaming.',
      ],
      'GPL-3.0',
      256,
      4533,
      upload('music'),
      { image: 'deluan/navidrome:latest', port: 4533, data: ['/data'], files: { music: '/music' } },
    ),
    one(
      'audiobookshelf',
      'Audiobookshelf',
      'media',
      ['Audiobooks and podcasts.', 'Audiolibros y podcasts.'],
      'GPL-3.0',
      512,
      13378,
      upload('audiobooks'),
      {
        image: 'ghcr.io/advplyr/audiobookshelf:latest',
        port: 80,
        data: ['/config', '/metadata'],
        files: { audiobooks: '/audiobooks', podcasts: '/podcasts' },
      },
    ),
    one(
      'kavita',
      'Kavita',
      'media',
      ['Reader of manga, comics and books.', 'Lector de manga, cómics y libros.'],
      'GPL-3.0',
      768,
      5001,
      upload('books'),
      {
        image: 'jvmilazz0/kavita:latest',
        port: 5000,
        data: ['/kavita/config'],
        files: { books: '/books' },
      },
    ),
    // Notes and organization
    one(
      'memos',
      'Memos',
      'notes',
      ['Quick notes, like a private wall.', 'Notas rápidas, como un muro privado.'],
      'MIT',
      128,
      5230,
      register,
      { image: 'neosmemo/memos:stable', port: 5230, data: ['/var/opt/memos'] },
    ),
    one(
      'linkding',
      'linkding',
      'notes',
      ['Keeps and orders your bookmarks.', 'Guarda y ordena tus marcadores.'],
      'MIT',
      256,
      9090,
      secretIn('admin', 'ADMIN_PASSWORD'),
      {
        image: 'sissbruecker/linkding:latest',
        port: 9090,
        data: ['/etc/linkding/data'],
        env: { LD_SUPERUSER_NAME: 'admin', LD_SUPERUSER_PASSWORD: '${ADMIN_PASSWORD}' },
      },
      { secrets: ['ADMIN_PASSWORD'] },
    ),
    one(
      'actual',
      'Actual Budget',
      'notes',
      ['Your personal budget.', 'Tu presupuesto personal.'],
      'MIT',
      256,
      5006,
      [
        'It needs HTTPS: publish it with a domain. Then open it and choose its password at once.',
        'Necesita HTTPS: publícala con un dominio. Después ábrela y elige su contraseña enseguida.',
      ],
      { image: 'actualbudget/actual-server:latest', port: 5006, data: ['/data'] },
    ),
    one(
      'mealie',
      'Mealie',
      'notes',
      ['Recipes, menus and shopping lists.', 'Recetas, menús y listas de compras.'],
      'AGPL-3.0',
      512,
      9925,
      changeIt('changeme@example.com', 'MyPassword'),
      {
        image: 'ghcr.io/mealie-recipes/mealie:latest',
        port: 9000,
        data: ['/app/data'],
        env: { ALLOW_SIGNUP: 'false', TZ: '${TZ}' },
      },
      { params: [zone] },
    ),
    one(
      'vikunja',
      'Vikunja',
      'notes',
      ['Tasks, lists and boards.', 'Tareas, listas y tableros.'],
      'AGPL-3.0',
      256,
      3456,
      register,
      {
        image: 'vikunja/vikunja:latest',
        port: 3456,
        user: '0:0',
        data: ['/app/vikunja/files'],
        env: {
          VIKUNJA_SERVICE_PUBLICURL: '${ADDRESS:-http://localhost:3456}',
          VIKUNJA_SERVICE_SECRET: '${SECRET}',
          VIKUNJA_DATABASE_PATH: '/app/vikunja/files/vikunja.db',
        },
      },
      { secrets: ['SECRET'], params: [address] },
    ),
    one(
      'excalidraw',
      'Excalidraw',
      'notes',
      ['Whiteboard to draw ideas.', 'Pizarra para dibujar ideas.'],
      'MIT',
      64,
      8089,
      open,
      { image: 'excalidraw/excalidraw:latest', port: 80 },
    ),
    {
      id: 'wikijs',
      name: 'Wiki.js',
      group: 'notes',
      about: ['A wiki for your team or project.', 'Una wiki para tu equipo o proyecto.'],
      license: 'AGPL-3.0',
      memory: 512,
      port: { inside: 3000, value: 3003 },
      secrets: ['DB_PASSWORD'],
      first: register,
      compose: `services:
  app:
    image: ghcr.io/requarks/wiki:2
    restart: unless-stopped
    ports:
      - "{port}:3000"
    environment:
      DB_TYPE: postgres
      DB_HOST: db
      DB_PORT: "5432"
      DB_USER: wiki
      DB_PASS: \${DB_PASSWORD}
      DB_NAME: wiki
${waitDb}${postgres('wiki')}volumes:
  db:
`,
    },
    {
      id: 'docmost',
      name: 'Docmost',
      group: 'notes',
      about: ['Shared documents, like Notion.', 'Documentos compartidos, al estilo de Notion.'],
      license: 'AGPL-3.0',
      memory: 768,
      port: { inside: 3000, value: 3004 },
      secrets: ['DB_PASSWORD', 'APP_SECRET'],
      params: [address],
      first: register,
      compose: `services:
  app:
    image: docmost/docmost:latest
    restart: unless-stopped
    ports:
      - "{port}:3000"
    environment:
      APP_URL: \${ADDRESS:-http://localhost:3000}
      APP_SECRET: \${APP_SECRET}
      DATABASE_URL: postgresql://docmost:\${DB_PASSWORD}@db:5432/docmost
      REDIS_URL: redis://redis:6379
    volumes:
      - data:/app/data/storage
${waitDb}  redis:
    image: redis:8
    restart: unless-stopped
${postgres('docmost')}volumes:
  data:
  db:
`,
    },
    {
      id: 'firefly',
      name: 'Firefly III',
      group: 'notes',
      about: ['Your accounts and expenses.', 'Tus cuentas y gastos.'],
      license: 'AGPL-3.0',
      memory: 512,
      port: { inside: 8080, value: 8090 },
      secrets: ['DB_PASSWORD', 'DB_ROOT_PASSWORD', 'APP_KEY'],
      params: [address, zone],
      first: register,
      compose: `services:
  app:
    image: fireflyiii/core:latest
    restart: unless-stopped
    ports:
      - "{port}:8080"
    environment:
      APP_KEY: \${APP_KEY}
      APP_URL: \${ADDRESS:-http://localhost}
      TRUSTED_PROXIES: "**"
      TZ: \${TZ}
      DB_CONNECTION: mysql
      DB_HOST: db
      DB_PORT: "3306"
      DB_DATABASE: firefly
      DB_USERNAME: firefly
      DB_PASSWORD: \${DB_PASSWORD}
    volumes:
      - upload:/var/www/html/storage/upload
${waitDb}${mariadb('firefly')}volumes:
  upload:
  db:
`,
    },
    {
      id: 'miniflux',
      name: 'Miniflux',
      group: 'notes',
      about: ['Minimal reader of news.', 'Lector de noticias minimalista.'],
      license: 'Apache-2.0',
      memory: 128,
      port: { inside: 8080, value: 8091 },
      secrets: ['DB_PASSWORD', 'ADMIN_PASSWORD'],
      first: secretIn('admin', 'ADMIN_PASSWORD'),
      compose: `services:
  app:
    image: ghcr.io/miniflux/miniflux:latest
    restart: unless-stopped
    ports:
      - "{port}:8080"
    environment:
      DATABASE_URL: postgres://miniflux:\${DB_PASSWORD}@db/miniflux?sslmode=disable
      RUN_MIGRATIONS: "1"
      CREATE_ADMIN: "1"
      ADMIN_USERNAME: admin
      ADMIN_PASSWORD: \${ADMIN_PASSWORD}
${waitDb}${postgres('miniflux')}volumes:
  db:
`,
    },
    // Watching and notices
    one(
      'grafana',
      'Grafana',
      'monitor',
      ['Charts from your databases and metrics.', 'Gráficos de tus bases y métricas.'],
      'AGPL-3.0',
      512,
      3005,
      secretIn('admin', 'ADMIN_PASSWORD'),
      {
        image: 'grafana/grafana:latest',
        port: 3000,
        data: ['/var/lib/grafana'],
        env: {
          GF_SECURITY_ADMIN_PASSWORD: '${ADMIN_PASSWORD}',
          GF_SERVER_ROOT_URL: '${ADDRESS:-}',
        },
      },
      { secrets: ['ADMIN_PASSWORD'], params: [address] },
    ),
    one(
      'beszel',
      'Beszel',
      'monitor',
      ['Use of your servers, with small agents.', 'Uso de tus servidores, con agentes pequeños.'],
      'MIT',
      64,
      8092,
      register,
      { image: 'henrygd/beszel:latest', port: 8090, data: ['/beszel_data'] },
    ),
    one(
      'ntfy',
      'ntfy',
      'monitor',
      ['Notices to your phone from any program.', 'Avisos a tu teléfono desde cualquier programa.'],
      'Apache-2.0 / GPL-2.0',
      64,
      8093,
      [
        'Anyone who knows the name of a topic can read it and write in it. Use names that are hard to guess, or turn on its users.',
        'Quien conozca el nombre de un tema puede leerlo y escribir en él. Usa nombres difíciles de adivinar, o activa sus usuarios.',
      ],
      {
        image: 'binwiederhier/ntfy:latest',
        port: 80,
        command: '["serve"]',
        data: ['/var/cache/ntfy', '/var/lib/ntfy'],
        env: { NTFY_CACHE_FILE: '/var/cache/ntfy/cache.db' },
      },
    ),
    one(
      'gotify',
      'Gotify',
      'monitor',
      ['Receives and shows notices of your programs.', 'Recibe y muestra avisos de tus programas.'],
      'MIT',
      64,
      8094,
      secretIn('admin', 'ADMIN_PASSWORD'),
      {
        image: 'gotify/server:latest',
        port: 80,
        data: ['/app/data'],
        env: { GOTIFY_DEFAULTUSER_PASS: '${ADMIN_PASSWORD}' },
      },
      { secrets: ['ADMIN_PASSWORD'] },
    ),
    one(
      'changedetection',
      'changedetection.io',
      'monitor',
      ['Tells you when a page changes.', 'Te avisa cuando una página cambia.'],
      'Apache-2.0',
      256,
      5002,
      [
        'It has no password until you set one in its settings. Do it before publishing it.',
        'No tiene contraseña hasta que le pones una en sus ajustes. Hazlo antes de publicarla.',
      ],
      { image: 'ghcr.io/dgtlmoon/changedetection.io:latest', port: 5000, data: ['/datastore'] },
    ),
    // For developers
    one(
      'code-server',
      'code-server',
      'dev',
      ['VS Code in the browser.', 'VS Code en el navegador.'],
      'MIT',
      1024,
      8095,
      [
        'Enter with the password PASSWORD of the .env file. Who enters can run programs: publish it only if you need it.',
        'Entra con la contraseña PASSWORD del archivo .env. Quien entra puede ejecutar programas: publícala solo si la necesitas.',
      ],
      {
        image: 'codercom/code-server:latest',
        port: 8080,
        data: ['/home/coder'],
        env: { PASSWORD: '${PASSWORD}' },
      },
      { secrets: ['PASSWORD'] },
    ),
    one(
      'node-red',
      'Node-RED',
      'dev',
      ['Automations drawn with blocks.', 'Automatizaciones dibujadas con bloques.'],
      'Apache-2.0',
      256,
      1880,
      open,
      { image: 'nodered/node-red:latest', port: 1880, data: ['/data'] },
    ),
    one(
      'nocodb',
      'NocoDB',
      'dev',
      [
        'Databases as spreadsheets, like Airtable.',
        'Bases de datos como planillas, al estilo de Airtable.',
      ],
      'Sustainable Use License',
      1024,
      8101,
      register,
      { image: 'nocodb/nocodb:latest', port: 8080, data: ['/usr/app/data'] },
    ),
    one(
      'metabase',
      'Metabase',
      'dev',
      ['Questions and dashboards about your data.', 'Preguntas y tableros sobre tus datos.'],
      'AGPL-3.0',
      2048,
      3006,
      register,
      {
        image: 'metabase/metabase:latest',
        port: 3000,
        data: ['/metabase-data'],
        env: { MB_DB_FILE: '/metabase-data/metabase.db' },
      },
    ),
    one(
      'registry',
      'Docker Registry',
      'dev',
      ['Keeps your own Docker images.', 'Guarda tus propias imágenes de Docker.'],
      'Apache-2.0',
      128,
      5000,
      open,
      { image: 'registry:3', port: 5000, data: ['/var/lib/registry'] },
    ),
    one(
      'it-tools',
      'IT Tools',
      'dev',
      ['Many small tools for developers.', 'Muchas herramientas chicas para programar.'],
      'GPL-3.0',
      64,
      8097,
      nothing,
      { image: 'corentinth/it-tools:latest', port: 80 },
    ),
    one(
      'searxng',
      'SearXNG',
      'dev',
      [
        'Searches in many engines without following you.',
        'Busca en muchos buscadores sin seguirte.',
      ],
      'AGPL-3.0',
      256,
      8098,
      open,
      {
        image: 'searxng/searxng:latest',
        port: 8080,
        data: ['/etc/searxng', '/var/cache/searxng'],
        env: { SEARXNG_SECRET: '${SECRET}' },
      },
      { secrets: ['SECRET'] },
    ),
    // Databases and their tools
    one(
      'mysql',
      'MySQL',
      'data',
      ['Database.', 'Base de datos.'],
      'GPL-2.0',
      512,
      3307,
      database,
      {
        image: 'mysql:8.4',
        port: 3306,
        data: ['/var/lib/mysql'],
        env: { MYSQL_ROOT_PASSWORD: '${MYSQL_ROOT_PASSWORD}' },
      },
      { secrets: ['MYSQL_ROOT_PASSWORD'] },
    ),
    one(
      'mongodb',
      'MongoDB',
      'data',
      ['Database of documents.', 'Base de datos de documentos.'],
      'SSPL-1.0',
      512,
      27017,
      [
        database[0] + ' The user is root. It needs a processor with AVX.',
        database[1] + ' El usuario es root. Necesita un procesador con AVX.',
      ],
      {
        image: 'mongo:8',
        port: 27017,
        data: ['/data/db', '/data/configdb'],
        env: {
          MONGO_INITDB_ROOT_USERNAME: 'root',
          MONGO_INITDB_ROOT_PASSWORD: '${MONGO_PASSWORD}',
        },
      },
      { secrets: ['MONGO_PASSWORD'] },
    ),
    one(
      'valkey',
      'Valkey',
      'data',
      [
        'Fast storage in memory, free continuation of Redis.',
        'Almacén rápido en memoria, continuación libre de Redis.',
      ],
      'BSD-3-Clause',
      64,
      6380,
      database,
      {
        image: 'valkey/valkey:8',
        port: 6379,
        command: '["valkey-server", "--appendonly", "yes", "--requirepass", "${VALKEY_PASSWORD}"]',
        data: ['/data'],
      },
      { secrets: ['VALKEY_PASSWORD'] },
    ),
    one(
      'meilisearch',
      'Meilisearch',
      'data',
      ['Fast search for your website.', 'Buscador rápido para tu web.'],
      'MIT',
      256,
      7700,
      [
        'Its key is MEILI_MASTER_KEY, in the .env file of the project. Make others from it for your website.',
        'Su clave es MEILI_MASTER_KEY, en el archivo .env del proyecto. Crea otras a partir de ella para tu web.',
      ],
      {
        image: 'getmeili/meilisearch:latest',
        port: 7700,
        data: ['/meili_data'],
        env: {
          MEILI_ENV: 'production',
          MEILI_NO_ANALYTICS: 'true',
          MEILI_MASTER_KEY: '${MEILI_MASTER_KEY}',
        },
      },
      { secrets: ['MEILI_MASTER_KEY'] },
    ),
    one(
      'rabbitmq',
      'RabbitMQ',
      'data',
      [
        'Queues of messages between programs, with its panel.',
        'Colas de mensajes entre programas, con su panel.',
      ],
      'MPL-2.0',
      256,
      15672,
      secretIn('admin', 'RABBITMQ_PASSWORD'),
      {
        image: 'rabbitmq:4-management',
        port: 15672,
        data: ['/var/lib/rabbitmq'],
        env: { RABBITMQ_DEFAULT_USER: 'admin', RABBITMQ_DEFAULT_PASS: '${RABBITMQ_PASSWORD}' },
      },
      { secrets: ['RABBITMQ_PASSWORD'] },
    ),
    one(
      'pgadmin',
      'pgAdmin',
      'data',
      ['Manages PostgreSQL from the browser.', 'Administra PostgreSQL desde el navegador.'],
      'PostgreSQL',
      512,
      5050,
      [
        'Enter with your email and the password PGADMIN_PASSWORD of the .env file. Connect it to the network of your database in Docker resources.',
        'Entra con tu correo y la contraseña PGADMIN_PASSWORD del archivo .env. Conéctala a la red de tu base en Recursos Docker.',
      ],
      {
        image: 'dpage/pgadmin4:latest',
        port: 80,
        data: ['/var/lib/pgadmin'],
        env: {
          PGADMIN_DEFAULT_EMAIL: '${ADMIN_EMAIL}',
          PGADMIN_DEFAULT_PASSWORD: '${PGADMIN_PASSWORD}',
        },
      },
      { secrets: ['PGADMIN_PASSWORD'], params: [email] },
    ),
    one(
      'phpmyadmin',
      'phpMyAdmin',
      'data',
      [
        'Manages MySQL and MariaDB from the browser.',
        'Administra MySQL y MariaDB desde el navegador.',
      ],
      'GPL-2.0',
      128,
      8099,
      [
        'Connect it to the network of your database in Docker resources, and use the name of its container as server. Do not open it to the internet.',
        'Conéctala a la red de tu base en Recursos Docker, y usa el nombre de su contenedor como servidor. No la abras a internet.',
      ],
      { image: 'phpmyadmin:5', port: 80, env: { PMA_ARBITRARY: '1' } },
    ),
    // Artificial intelligence
    one(
      'open-webui',
      'Open WebUI',
      'ai',
      [
        'Chat for models of your own or of other services.',
        'Chat para modelos propios o de otros servicios.',
      ],
      'Open WebUI License',
      1536,
      8100,
      register,
      {
        image: 'ghcr.io/open-webui/open-webui:main',
        port: 8080,
        data: ['/app/backend/data'],
        env: { WEBUI_SECRET_KEY: '${SECRET}' },
      },
      { secrets: ['SECRET'] },
    ),
    one(
      'ollama',
      'Ollama',
      'ai',
      ['Runs language models in your server.', 'Ejecuta modelos de lenguaje en tu servidor.'],
      'MIT',
      8192,
      11434,
      [
        'It has no password: do not open it to the internet. Connect it to the network of Open WebUI to chat. Without a graphics card it is slow.',
        'No tiene contraseña: no la abras a internet. Conéctala a la red de Open WebUI para conversar. Sin placa de video es lenta.',
      ],
      { image: 'ollama/ollama:latest', port: 11434, data: ['/root/.ollama'] },
    ),
    // Home and games
    one(
      'home-assistant',
      'Home Assistant',
      'home',
      ['Controls the devices of your home.', 'Controla los dispositivos de tu casa.'],
      'Apache-2.0',
      1024,
      8123,
      [
        register[0] + ' In a server outside your home it does not find devices by itself.',
        register[1] + ' En un servidor fuera de tu casa no encuentra dispositivos solo.',
      ],
      {
        image: 'ghcr.io/home-assistant/home-assistant:stable',
        port: 8123,
        data: ['/config'],
        env: { TZ: '${TZ}' },
      },
      { params: [zone] },
    ),
    one(
      'bedrock',
      'Minecraft Bedrock',
      'games',
      [
        'One server for phones, consoles and Windows.',
        'Un servidor para teléfonos, consolas y Windows.',
      ],
      'Apache-2.0 + Minecraft EULA',
      1024,
      19132,
      [
        'The first start takes some minutes. Open the port as UDP in the firewall of your provider.',
        'El primer arranque tarda unos minutos. Abre el puerto como UDP en el firewall de tu proveedor.',
      ],
      {
        image: 'itzg/minecraft-bedrock-server:latest',
        port: 19132,
        protocol: '/udp',
        data: ['/data'],
        env: { EULA: 'TRUE' },
      },
      {
        port: { inside: 19132, value: 19132, open: true },
        accept: {
          text: ['I accept the Minecraft EULA', 'Acepto la EULA de Minecraft'],
          url: 'https://www.minecraft.net/eula',
        },
      },
    ),
  ];
}
