# Kumo Control

**Tu infraestructura existente, desde un único panel autohospedado.**

Kumo Control vincula servidores Linux por SSH y descubre métricas y Docker sin
instalar agentes, migrar aplicaciones ni abrir un puerto TCP de Docker.

[English](README.md) · [日本語](README.ja.md) · [Arquitectura](docs/architecture.md) ·
[Seguridad](docs/security.md) · [API](docs/openapi.yaml)

> **v0.2.0-alpha.40: vista previa de desarrollo, no certificada para producción.**
> Las pruebas automáticas cubren el servidor, PostgreSQL y la lógica del navegador. La
> instalación con Docker Compose se prueba en GitHub con cada cambio. La cobertura con
> servidores reales es parcial. Consulta [las verificaciones](docs/verification.md).

![Resumen de la demo, con servidores simulados](docs/img/overview-es.png)

## Qué incluye

**Servidores:** SSH con identidad ED25519 fijada, sin agente. Métricas en vivo, historial, avisos por
Discord, Telegram y correo, servicios, tareas programadas, usuarios de Linux y sus claves, ufw, iptables y el
firewall de Oracle Cloud, terminal y archivos.

**Docker:** proyectos, contenedores, imágenes, volúmenes y redes; archivos de Compose con un plan
antes de cada cambio y versiones anteriores para volver; un catálogo de 60
aplicaciones, que se instalan y comprueban cada mes;
mudanza de un proyecto con sus datos a otro servidor.

**Despliegue:** repositorios de Git públicos y privados, webhooks, actualización automática, control
de salud y vuelta a la versión anterior, copias de prueba que pasan a producción.

**Dominios:** publicación con HTTPS por Caddy, nginx o el proxy de Kumo; DNS de Cloudflare;
certificados.

**Datos:** copias diarias cifradas de PostgreSQL, MySQL, MariaDB, Redis y carpetas, un segundo destino
(carpeta o S3) y pruebas semanales de restauración; creación y borrado de bases y
usuarios.

**Costos:** comparación de servidores y dominios de muchos proveedores con sus fuentes, sin comprar, y
vencimientos de lo que ya tienes.

**Panel:** varios usuarios con permisos por servidor, segundo factor, auditoría, español, inglés y japonés,
claro y oscuro, versión móvil y una demo que no contacta servidores.

**El propio Kumo:** vive en tu computadora o en uno de tus servidores, copia su base y se actualiza
solo con versiones firmadas.

**Todavía no:** entrada con Google o GitHub, otros proveedores de DNS, claves SSH con
frase de paso, Docker sin root. Ver el [roadmap](docs/roadmap.md).

**Empieza aquí:** [desplegar una web](docs/desplegar-una-web.md) ·
[preguntas frecuentes](docs/preguntas-frecuentes.md).

## Windows, sin Docker

Descarga `Kumo-Control-windows.zip` de las versiones publicadas, ábrelo en una carpeta tuya y ejecuta
`local/Iniciar Kumo.bat`. Necesita [Node.js](https://nodejs.org) y baja un PostgreSQL portable la
primera vez. La contraseña queda en `.env`, que crea solo.

## Instalación local

Necesitas Git, Docker con Compose v2, Python 3 y acceso a los registros de dependencias.
Abre una terminal y ejecuta:

```bash
git clone https://github.com/Duw0ng/kumo-control.git
cd kumo-control
python3 scripts/init_env.py
docker compose up -d --build
```

En Windows puedes sustituir `python3 scripts/init_env.py` por `py -3 scripts/init_env.py`.
Abre **http://localhost:8080**, usando exactamente esa dirección. La contraseña
de administrador está en la variable `KUMO_ADMIN_PASSWORD` de tu archivo
`.env`. También puedes entrar directamente a la demo interactiva.

PostgreSQL guarda los datos en un volumen y no se publica. La interfaz solo se
publica en localhost. Para acceder desde otro dispositivo necesitas configurar
un proxy HTTPS o túnel seguro y `KUMO_PUBLIC_ORIGIN` con la URL exacta HTTPS.
No expongas esta versión directamente a Internet.

## Kumo siempre prendido

Desde **Kumo siempre prendido**, el Kumo de tu computadora se instala en uno de tus servidores y se
muda ahí con todos sus datos. Se abre por SSH, sin nada expuesto, o con un dominio y HTTPS. Necesita
Docker en el servidor. La carpeta de `KUMO_SERVER_BUNDLE` debe tener `kumo-linux-amd64` y
`kumo-linux-arm64`. Para recuperar una copia de Kumo: `kumo import ARCHIVO.kumoself`, con la misma
`KUMO_MASTER_KEY`.

## Conectar tu primer VPS

1. Utiliza un servidor autorizado de laboratorio. Crea una clave dedicada
   (`ssh-keygen -t ed25519 -f ./kumo-test-key`; sin frase de paso en esta versión).
   Autoriza **solo la clave pública** en la cuenta Linux que hayas preparado.
2. Desde la consola previamente confiable del servidor, obtén su identidad con
   `ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub`. Copia el valor SHA256.
   No confíes ciegamente en una huella obtenida mediante una conexión no verificada.
3. En el panel selecciona Vincular servidor. Completa nombre, host, puerto, usuario,
   huella y clave privada. Deja el control desmarcado para inspección inicial.
4. Docker requiere permisos de la cuenta sobre `/var/run/docker.sock` y que
   OpenSSH permita reenvío de socket Unix local: `AllowStreamLocalForwarding` y también
   `AllowTcpForwarding` en `local` o `yes`, que es lo que trae de fábrica. Si no se cumple, se mostrarán las métricas Linux y el error Docker.
5. Habilita control de contenedores solamente si confías en el operador y
   confirma las acciones y consulta el panel de trabajos. Kumo no cambia el
   tiempo de cierre de Docker. Si el resultado es incierto, inspecciona el
   contenedor antes de reintentar. El acceso al socket Docker suele equivaler a root.

Kumo no instala software ni modifica el servidor al vincularlo. El modo demo
no usa claves, servidores ni llamadas remotas y se reinicia al salir.

## Desarrollo y operación

- Ejecuta `go test ./...` y `go vet ./...` desde la raíz.
- En `web`: `npm ci`, `npm test`, `npm run build`, `npm run dev`.
- Para usar Vite con el backend, configura `KUMO_PUBLIC_ORIGIN=http://localhost:5173`.
- `go.sum` y `web/package-lock.json` están versionados.
- Las copias se guardan en `KUMO_BACKUP_DIR` (un volumen en Compose), cifradas con la clave
  maestra. `kumo decrypt-backup ARCHIVO SALIDA` recupera una solo con `KUMO_MASTER_KEY`.
  Guarda una copia descargada en otro lugar.
- `KUMO_RESET_2FA=1` quita el segundo factor del dueño al iniciar. Bórralo después.
- `KUMO_PREVIOUS_MASTER_KEY` guarda la clave anterior al cambiar `KUMO_MASTER_KEY`. Ver [seguridad](docs/security.md).
- `KUMO_AUDIT_RETENTION_DAYS` (365 por defecto, 0 guarda todo) limita la auditoría y los
  trabajos terminados.
- `docker compose down` detiene Kumo; **no uses `down -v` salvo que quieras
  eliminar su base de datos y las copias**.
- Solo un trabajo activo por servidor, hasta cuatro servidores en paralelo.
  El límite de observación de una acción es de 30 minutos, no un tiempo de
  SIGKILL. No se repiten trabajos automáticamente al reiniciar Kumo.
- Respalda la base y guarda la clave maestra fuera de ella. No subas `.env`
  al repositorio. Perder la clave maestra impide recuperar las credenciales.
- Para cambiar una credencial o huella, desvincula y registra nuevamente;
  revoca aparte la clave antigua en el servidor.
- Desvincular no modifica contenedores ni elimina archivos remotos.

## Próximos pasos

La arquitectura, decisiones, límites y roadmap técnico están documentados en
[docs/architecture.md](docs/architecture.md). Revisa el modelo de amenazas antes de
habilitar operaciones reales. Licencia Apache-2.0; mantenedor Duw0ng.
