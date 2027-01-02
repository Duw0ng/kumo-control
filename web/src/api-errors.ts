import type { Language } from './i18n.ts';
import { ja } from './api-errors-ja.ts';

export class ApiError extends Error {
  readonly status: number;
  readonly code: string;
  readonly diagnostic: string;
  readonly retryAfter: number | null;
  constructor(status: number, code: string, diagnostic: string, retryAfter: number | null = null) {
    super(diagnostic || code);
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
    this.diagnostic = diagnostic;
    this.retryAfter = retryAfter;
  }
}
type L = Language;
export const messages: Record<string, [string, string]> = {
  session_expired: [
    'Your session has expired. Sign in again.',
    'Tu sesión ha vencido. Inicia sesión nuevamente.',
  ],
  invalid_credentials: ['Wrong user or password.', 'Usuario o contraseña incorrectos.'],
  second_factor_required: [
    'Enter the code of your authenticator application.',
    'Escribe el código de tu aplicación de autenticación.',
  ],
  invalid_code: [
    'Wrong code, or it was already used. Wait for the next one.',
    'Código incorrecto o ya usado. Espera el siguiente.',
  ],
  password_change_required: [
    'Choose your own password first.',
    'Primero elige tu propia contraseña.',
  ],
  weak_password: [
    'Use at least 12 characters, different from the present password and without your user name.',
    'Usa al menos 12 caracteres, distinta de la actual y sin tu nombre de usuario.',
  ],
  owner_password: [
    'The password of the owner is set in the .env file.',
    'La contraseña del dueño se define en el archivo .env.',
  ],
  totp_active: ['The second factor is already on.', 'El segundo factor ya está activo.'],
  totp_not_started: ['Start again.', 'Empieza de nuevo.'],
  session_not_found: ['That session already ended.', 'Esa sesión ya terminó.'],
  admin_only: ['Only an administrator can do this.', 'Solo un administrador puede hacer esto.'],
  owner_only: [
    'Only the owner can change administrators.',
    'Solo el dueño puede cambiar a los administradores.',
  ],
  level_required: [
    'Your account does not have permission for this on this server.',
    'Tu cuenta no tiene permiso para esto en este servidor.',
  ],
  user_name: [
    'Use 2 to 32 lowercase letters, numbers, dots or hyphens. Some names are reserved.',
    'Usa de 2 a 32 minúsculas, números, puntos o guiones. Algunos nombres están reservados.',
  ],
  user_exists: ['There is already a user with that name.', 'Ya hay un usuario con ese nombre.'],
  user_not_found: [
    'That user or server no longer exists. Refresh the page.',
    'Ese usuario o servidor ya no existe. Actualiza la página.',
  ],
  user_limit: ['There are too many users.', 'Hay demasiados usuarios.'],
  login_rate_limited: [
    'Too many attempts from this address.',
    'Demasiados intentos desde esta dirección.',
  ],
  session_limit: ['Too many sessions. Sign out first.', 'Demasiadas sesiones. Cierra una primero.'],
  database_unavailable: ['Database unavailable.', 'Base de datos no disponible.'],
  terminal_disabled: [
    'Terminal access is disabled for this server.',
    'La terminal está deshabilitada en este servidor.',
  ],
  terminal_limit: ['Too many open terminals.', 'Hay demasiadas terminales abiertas.'],
  stream_limit: ['Too many live views are open.', 'Hay demasiadas vistas en vivo abiertas.'],
  controller_inactive: [
    'Another Kumo controller owns this database. Actions are blocked.',
    'Otro controlador Kumo está usando esta base. Las acciones están bloqueadas.',
  ],
  audit_unavailable: [
    'Audit unavailable; operation blocked.',
    'Auditoría no disponible; operación bloqueada.',
  ],
  audit_outcome_unknown: [
    'Audit outcome unavailable. Inspect before retrying.',
    'Resultado de auditoría desconocido. Inspecciona antes de reintentar.',
  ],
  ssh_unreachable: [
    'Could not reach the SSH host or port.',
    'No se pudo conectar al host o puerto SSH.',
  ],
  ssh_auth_failed: [
    'SSH authentication failed. Check the account and key.',
    'Autenticación SSH fallida. Revisa el usuario y la clave.',
  ],
  ssh_timeout: [
    'Remote connection or operation timed out.',
    'La conexión u operación remota agotó su tiempo de espera.',
  ],
  ssh_identity_mismatch: [
    'SSH host fingerprint mismatch. Verify independently.',
    'La huella SSH no coincide. Verifícala de forma independiente.',
  ],
  ssh_handshake_failed: ['SSH handshake failed.', 'Falló la negociación SSH.'],
  linux_required: ['Only Linux servers are supported.', 'Solo se admiten servidores Linux.'],
  docker_permission_denied: [
    'Docker access denied. Check socket and SSH permissions.',
    'Acceso a Docker denegado. Revisa los permisos del socket y SSH.',
  ],
  docker_unavailable: ['Docker socket unavailable.', 'Socket Docker no disponible.'],
  docker_not_found: ['Docker resource not found.', 'Docker no encontró el recurso.'],
  docker_conflict: [
    'Docker rejected the operation due to a conflict.',
    'Docker rechazó la operación por un conflicto.',
  ],
  docker_rejected: ['Docker rejected the operation.', 'Docker rechazó la operación.'],
  remote_failed: [
    'Remote operation failed. Inspect before retrying.',
    'La operación remota falló. Inspecciona antes de reintentar.',
  ],
  origin_forbidden: [
    'Request origin is not allowed.',
    'El origen de la solicitud no está permitido.',
  ],
  unsupported_media: ['Request format is unsupported.', 'Formato de solicitud no admitido.'],
  invalid_json: ['Invalid request data.', 'Datos de solicitud inválidos.'],
  invalid_request: ['Invalid request.', 'Solicitud inválida.'],
  invalid_server_fields: [
    'Check the server name, port and SSH user.',
    'Revisa el nombre, puerto y usuario SSH.',
  ],
  invalid_host: [
    'Enter a bare IP address or hostname.',
    'Ingresa una IP o nombre de host sin protocolo.',
  ],
  invalid_fingerprint: [
    'Supply a valid ED25519 SHA256 host fingerprint.',
    'Ingresa una huella ED25519 SHA256 válida.',
  ],
  invalid_key: [
    'Supply a valid dedicated SSH key without a passphrase.',
    'Ingresa una clave SSH dedicada válida sin frase de paso.',
  ],
  remote_busy: [
    'Too many remote reads. Try again shortly.',
    'Demasiadas consultas remotas. Reintenta en breve.',
  ],
  worker_busy: [
    'Action workers are busy or stopping. Check jobs first.',
    'Los trabajadores están ocupados o deteniéndose. Revisa los trabajos.',
  ],
  server_job_active: [
    'An action is already active on this server.',
    'Ya hay una acción activa en este servidor.',
  ],
  control_disabled: [
    'Container control is disabled for this server.',
    'El control de contenedores está deshabilitado para este servidor.',
  ],
  confirmation_required: ['Explicit confirmation required.', 'Se requiere confirmación explícita.'],
  invalid_action: [
    'Invalid or unconfirmed container action.',
    'Acción de contenedor inválida o sin confirmar.',
  ],
  name_confirmation_required: [
    'Type the exact container name.',
    'Escribe el nombre exacto del contenedor.',
  ],
  protection_failed: [
    'Could not read or update container protection.',
    'No se pudo leer o cambiar la protección del contenedor.',
  ],
  plan_changed: [
    'The project changed. Review the plan again.',
    'El proyecto cambió. Revisa el plan de nuevo.',
  ],
  project_not_found: ['Project not found.', 'Proyecto no encontrado.'],
  default_timeout_ack_required: [
    'Accept the default stop time first.',
    'Primero acepta el tiempo de cierre predeterminado.',
  ],
  nothing_to_cancel: ['No steps are waiting.', 'No quedan pasos en espera.'],
  file_not_found: ['File or folder not found.', 'No se encontró el archivo o la carpeta.'],
  file_permission: [
    'The SSH user has no permission for this.',
    'El usuario SSH no tiene permiso para esto.',
  ],
  file_exists: ['Something with that name already exists.', 'Ya existe algo con ese nombre.'],
  file_changed: [
    'The file changed on the server since you opened it. Copy your text, reopen it and apply your changes again.',
    'El archivo cambió en el servidor desde que lo abriste. Copia tu texto, vuelve a abrirlo y aplica tus cambios otra vez.',
  ],
  file_too_large: [
    'Too large. Text files open up to 1 MiB; uploads accept up to 2 GiB.',
    'Demasiado grande. Los archivos de texto se abren hasta 1 MiB; se pueden subir hasta 2 GiB.',
  ],
  file_not_text: [
    'It is not a text file. You can download it.',
    'No es un archivo de texto. Puedes descargarlo.',
  ],
  file_kind: ['It is not a regular file.', 'No es un archivo común.'],
  folder_not_empty: [
    'The folder is not empty. Kumo deletes only empty folders.',
    'La carpeta no está vacía. Kumo solo borra carpetas vacías.',
  ],
  file_path: [
    'Use a complete path that starts with /.',
    'Usa una ruta completa que empiece con /.',
  ],
  file_incomplete: [
    'The save could not be confirmed. A copy of the previous content was kept in the same folder, with “.kumo-backup-” in its name.',
    'No se pudo confirmar el guardado. En la misma carpeta quedó una copia del contenido anterior, con “.kumo-backup-” en el nombre.',
  ],
  invalid_domain: ['That is not a valid domain name.', 'No es un nombre de dominio válido.'],
  version_missing: [
    'That version is no longer on the server.',
    'Esa versión ya no está en el servidor.',
  ],
  version_files: [
    'The project uses other files now, so that version cannot be put back.',
    'El proyecto ahora usa otros archivos, así que esa versión no se puede volver a poner.',
  ],
  join_files: [
    'That project was not created from one ordinary Compose file, so Kumo cannot add the network. Add it by hand.',
    'Ese proyecto no se creó con un solo archivo de Compose común, así que Kumo no puede agregarle la red. Agrégala a mano.',
  ],
  join_taken: [
    'The project already has its own override file. Add the network there by hand.',
    'El proyecto ya tiene su propio archivo "override". Agrega la red ahí a mano.',
  ],
  join_names: [
    'Both projects have a service with the same name and Docker could mix them up. Rename the service in the Compose file of the project you want to publish.',
    'Los dos proyectos tienen un servicio con el mismo nombre y Docker podría confundirlos. Cambia el nombre del servicio en el Compose del proyecto que quieres publicar.',
  ],
  join_network: [
    'The proxy has no private network that the project can join.',
    'El proxy no tiene una red privada a la que se pueda sumar el proyecto.',
  ],
  dns_lookup: [
    'No public DNS server answered from this network, so the name could not be checked. The site may be working: open it.',
    'Ningún servidor DNS público respondió desde esta red, así que no se pudo comprobar el nombre. El sitio puede estar funcionando: ábrelo.',
  ],
  site_host: [
    'That is not a valid name. Example: app.example.com',
    'Ese no es un nombre válido. Ejemplo: app.ejemplo.com',
  ],
  site_taken: [
    'That name already has a page in this proxy. Kumo does not replace it.',
    'Ese nombre ya tiene una página en este proxy. Kumo no la reemplaza.',
  ],
  site_missing: ['Kumo did not publish that site.', 'Ese sitio no lo publicó Kumo.'],
  site_target: [
    'That container is not running or does not have that port.',
    'Ese contenedor no está corriendo o no tiene ese puerto.',
  ],
  site_redirect: [
    'The other name has to be a page already published in this server, and not send its visits to another.',
    'El otro nombre tiene que ser una página ya publicada en este servidor, y no llevar a otra.',
  ],
  site_used: [
    'Other names send their visits to this one. Stop publishing them first.',
    'Otros nombres llevan sus visitas a este. Deja de publicarlos primero.',
  ],
  site_closed: [
    'The proxy cannot reach that port. Put the project in the same Docker network as the proxy, or open the port in its Compose file (if the proxy is a container, without "127.0.0.1:").',
    'El proxy no llega a ese puerto. Pon el proyecto en la misma red de Docker que el proxy, o abre el puerto en su Compose (si el proxy es un contenedor, sin "127.0.0.1:").',
  ],
  proxy_not_ready: [
    'Kumo cannot publish with this proxy.',
    'Kumo no puede publicar con este proxy.',
  ],
  proxy_changed: [
    'Somebody changed the proxy configuration meanwhile. Nothing was touched; try again.',
    'Alguien cambió la configuración del proxy mientras tanto. No se tocó nada; vuelve a intentar.',
  ],
  proxy_rejected: [
    'The proxy did not accept the change and its configuration was left as before.',
    'El proxy no aceptó el cambio y su configuración quedó como antes.',
  ],
  dns_missing: [
    'Not found in the DNS account. Refresh the list.',
    'No se encontró en la cuenta de DNS. Actualiza la lista.',
  ],
  dns_token: [
    'Cloudflare did not recognize the token. Copy it again whole, or create another one. Cloudflare says:',
    'Cloudflare no reconoció el token. Cópialo de nuevo completo, o crea otro. Cloudflare dice:',
  ],
  dns_permission: [
    'The token is valid, but it does not let Kumo list your domains. Add the permission Zone · Zone · Read and include your domain in its resources. Cloudflare says:',
    'El token es válido, pero no deja a Kumo ver tus dominios. Agrégale el permiso Zone · Zone · Read e incluye tu dominio en sus recursos. Cloudflare dice:',
  ],
  dns_global_key: [
    'That is the Global API Key, not a token. In Cloudflare use "Create Token"; the result starts with cfut_.',
    'Esa es la Global API Key, no un token. En Cloudflare usa "Create Token" (Crear token); el resultado empieza con cfut_.',
  ],
  dns_token_format: [
    'That does not look like a whole API token. It usually starts with cfut_ or cfat_ and Cloudflare shows it only once, when it is created.',
    'Eso no parece un token de API completo. Suele empezar con cfut_ o cfat_ y Cloudflare lo muestra una sola vez, al crearlo.',
  ],
  dns_record: [
    'The record is not valid. Check the name and the content.',
    'El registro no es válido. Revisa el nombre y el contenido.',
  ],
  dns_changed: [
    'The record changed meanwhile. Refresh the list and look again.',
    'El registro cambió mientras tanto. Actualiza la lista y vuelve a mirar.',
  ],
  dns_rejected: ['Cloudflare refused the change.', 'Cloudflare rechazó el cambio.'],
  dns_unreachable: [
    'The DNS provider did not answer. Refresh before trying again.',
    'El proveedor de DNS no respondió. Actualiza antes de volver a intentar.',
  ],
  import_name: [
    'Use lowercase letters, numbers, hyphens and underscores for the name.',
    'Usa minúsculas, números, guiones y guiones bajos para el nombre.',
  ],
  upload_compose: [
    'The archive has a Compose file with another name than the one this project uses. Rename it in the archive, and upload it again.',
    'El archivo trae el Compose con otro nombre que el que usa este proyecto. Cámbiale el nombre dentro del archivo y súbelo de nuevo.',
  ],
  upload_gone: [
    'That upload is no longer there. Upload it again.',
    'Esa versión ya no está. Súbela de nuevo.',
  ],
  import_exists: [
    'There is already a project with that name. To replace it, open it below and press “Upload a new version”.',
    'Ya hay un proyecto con ese nombre. Para reemplazarlo, ábrelo abajo y toca “Subir versión nueva”.',
  ],
  import_url: [
    'Use an https:// address without a user or password in it, or git@server:owner/project.',
    'Usa una dirección https:// sin usuario ni contraseña dentro, o git@servidor:dueño/proyecto.',
  ],
  resource_in_use: [
    'A container uses it, even if it is stopped. Remove the container first.',
    'Un contenedor lo usa, aunque esté detenido. Quita primero el contenedor.',
  ],
  container_running: [
    'Stop the container before removing it.',
    'Detén el contenedor antes de quitarlo.',
  ],
  network_builtin: [
    'This network belongs to Docker and cannot be changed.',
    'Esta red es de Docker y no se puede cambiar.',
  ],
  resource_gone: [
    'It no longer exists on the server. Refresh the list.',
    'Ya no existe en el servidor. Actualiza la lista.',
  ],
  invalid_asset: [
    'Check the name, the date and the cost. A domain is written like example.com.',
    'Revisa el nombre, la fecha y el costo. Un dominio se escribe como ejemplo.com.',
  ],
  asset_exists: ['There is already one with that name.', 'Ya hay uno con ese nombre.'],
  asset_not_found: ['It is no longer in the list.', 'Ya no está en la lista.'],
  asset_once: ['It has no next date.', 'No tiene una fecha siguiente.'],
  registry_silent: [
    'The registry of that domain does not publish the date, or did not answer. Write it by hand.',
    'El registro de ese dominio no publica la fecha o no respondió. Escríbela a mano.',
  ],
  git_repo: [
    'This project does not come from a Git repository.',
    'Este proyecto no viene de un repositorio de Git.',
  ],
  git_key: [
    'The server could not create the key. Check that it has ssh-keygen and free space.',
    'El servidor no pudo crear la clave. Revisa que tenga ssh-keygen y espacio libre.',
  ],
  git_target: [
    'Choose a branch or a version of the project.',
    'Elige una rama o una versión del proyecto.',
  ],
  import_archive: [
    'The archive cannot be read, is empty or contains unsafe paths.',
    'El archivo no se puede leer, está vacío o contiene rutas peligrosas.',
  ],
  import_limit: [
    'Too large: up to 512 MiB, 2 GiB unpacked and 50,000 files.',
    'Demasiado grande: hasta 512 MiB, 2 GiB descomprimido y 50.000 archivos.',
  ],
  import_missing: ['The project folder no longer exists.', 'La carpeta del proyecto ya no existe.'],
  import_incomplete: [
    'The project did not arrive complete, so it was not created.',
    'El proyecto no llegó completo, así que no se creó.',
  ],
  import_empty: ['There is nothing to import.', 'No hay nada para importar.'],
  not_imported: [
    'Only for projects imported with Kumo.',
    'Solo para proyectos importados con Kumo.',
  ],
  compose_source: [
    'Kumo cannot tell which files created this project. Its containers may come from different folders.',
    'Kumo no puede saber con qué archivos se creó este proyecto. Sus contenedores pueden venir de carpetas distintas.',
  ],
  compose_files_missing: [
    'The project files are not on the server, or the SSH user cannot read them. This is usual when it was created with Portainer or a similar tool.',
    'Los archivos del proyecto no están en el servidor o el usuario SSH no puede leerlos. Es lo habitual si se creó con Portainer u otra herramienta parecida.',
  ],
  compose_unavailable: [
    'The SSH user cannot run “docker compose” on this server.',
    'El usuario SSH no puede ejecutar “docker compose” en este servidor.',
  ],
  compose_output: [
    'This version of Docker Compose cannot simulate the changes, or answers in a way Kumo does not know. Nothing was changed.',
    'Esta versión de Docker Compose no puede simular los cambios o responde de una forma que Kumo no conoce. No se cambió nada.',
  ],
  backup_busy: [
    'Another copy is being made. Wait for it to finish.',
    'Hay otra copia en curso. Espera a que termine.',
  ],
  backup_unavailable: ['No folder for copies is set.', 'No hay una carpeta para las copias.'],
  backup_disk: [
    'The copy could not be written to disk. Check the free space.',
    'No se pudo escribir la copia en el disco. Revisa el espacio libre.',
  ],
  backup_unverified: [
    'The copy was incomplete or did not pass the check, so it was discarded.',
    'La copia quedó incompleta o no pasó la comprobación, así que se descartó.',
  ],
  backup_container_missing: [
    'The container does not exist or is not running.',
    'El contenedor no existe o no está en ejecución.',
  ],
  backup_space: [
    'There is not enough free disk on this computer. Kumo always leaves 1 GB free. Delete old copies or keep fewer.',
    'No hay suficiente espacio libre en esta computadora. Kumo siempre deja 1 GB libre. Borra copias viejas o guarda menos.',
  ],
  backup_cancelled: ['Cancelled.', 'Cancelada.'],
  auto_needed: ['Turn automatic updates on first.', 'Activa primero la actualización automática.'],
  firewall_rule: [
    'Check the rule: one port or range, and an address like 203.0.113.5 or 10.0.0.0/8.',
    'Revisa la regla: un puerto o un rango, y una dirección como 203.0.113.5 o 10.0.0.0/8.',
  ],
  task_invalid: [
    'The task needs a name of up to 60 letters and a command.',
    'La tarea necesita un nombre de hasta 60 letras y un comando.',
  ],
  task_schedule: [
    'That schedule is not valid, or never happens.',
    'Ese horario no es válido, o no ocurre nunca.',
  ],
  task_cron: [
    'This server does not have cron. On Ubuntu or Debian: sudo apt install cron',
    'Este servidor no tiene cron. En Ubuntu o Debian: sudo apt install cron',
  ],
  task_denied: [
    'The server does not let this user have scheduled tasks.',
    'El servidor no deja que este usuario tenga tareas programadas.',
  ],
  task_changed: [
    'The tasks changed at the same time. Try again.',
    'Las tareas cambiaron al mismo tiempo. Vuelve a intentarlo.',
  ],
  task_missing: ['That task is no longer there.', 'Esa tarea ya no está.'],
  task_running: ['The task is already running.', 'La tarea ya está en marcha.'],
  telegram_token: [
    'Telegram does not know that token. Copy it whole from @BotFather.',
    'Telegram no reconoce ese token. Cópialo entero desde @BotFather.',
  ],
  telegram_failed: [
    'Telegram did not accept the message. Check that the bot was not blocked.',
    'Telegram no aceptó el mensaje. Comprueba que el bot no esté bloqueado.',
  ],
  test_room: [
    'The server does not have enough free memory or disk for the test.',
    'El servidor no tiene suficiente memoria o disco libre para la prueba.',
  ],
  test_start: [
    'A test database could not be started with this image. This says nothing about the copy.',
    'No se pudo arrancar una base de prueba con esta imagen. Eso no dice nada malo de la copia.',
  ],
  test_broken: [
    'The copy could not be restored whole. Make a new one now and test it.',
    'La copia no se pudo restaurar entera. Haz una nueva ahora y pruébala.',
  ],
  firewall_on: [
    'There is already a firewall with rules, or ufw is not installed.',
    'Ya hay un firewall con reglas, o ufw no está instalado.',
  ],
  firewall_undone: [
    'With the firewall on, Kumo could not enter again. The server turns it off by itself in about a minute.',
    'Con el firewall encendido Kumo no pudo volver a entrar. El servidor lo apaga solo en cerca de un minuto.',
  ],
  linux_name: [
    'Use lowercase letters, numbers, - and _, up to 31.',
    'Usa minúsculas, números, - y _, hasta 31.',
  ],
  linux_key: [
    'That is not one public SSH key. It is the .pub file, and starts with ssh-.',
    'Eso no es una clave SSH pública. Es el archivo .pub, y empieza con ssh-.',
  ],
  linux_taken: ['That user already exists.', 'Ese usuario ya existe.'],
  linux_gone: ['That user or key is no longer there.', 'Ese usuario o esa clave ya no está.'],
  linux_core: [
    'Kumo enters with that user or key, or it is the one of the system. It is not changed from here.',
    'Kumo entra con ese usuario o esa clave, o es el del sistema. No se cambia desde aquí.',
  ],
  linux_busy: [
    'That user has programs running. Block it first and stop them.',
    'Ese usuario tiene programas en marcha. Bloquéalo primero y detenlos.',
  ],
  linux_failed: ['The server refused the change.', 'El servidor rechazó el cambio.'],
  database_name: [
    'Use lowercase letters, numbers and _, starting with a letter. Some names are reserved.',
    'Usa minúsculas, números y _, empezando con una letra. Algunos nombres están reservados.',
  ],
  database_taken: ['That database or user already exists.', 'Esa base o ese usuario ya existe.'],
  database_user: [
    'The password of that user is not changed from here.',
    'La contraseña de ese usuario no se cambia desde aquí.',
  ],
  database_failed: ['The database refused the change.', 'La base rechazó el cambio.'],
  mail_invalid: [
    'Check the server and the addresses. The user and the password go together.',
    'Revisa el servidor y las direcciones. El usuario y la contraseña van juntos.',
  ],
  mail_reach: [
    'The mail server did not answer with a secure connection. Check its name and the port.',
    'El servidor de correo no respondió con una conexión segura. Revisa su nombre y el puerto.',
  ],
  mail_login: [
    'The mail server refused the user or the password. Gmail needs an application password.',
    'El servidor de correo rechazó el usuario o la contraseña. Gmail pide una contraseña de aplicación.',
  ],
  mail_refused: [
    'The mail server refused the message. Check the sender and who receives it.',
    'El servidor de correo rechazó el mensaje. Revisa el remitente y los destinatarios.',
  ],
  database_confirm: ['Type its exact name.', 'Escribe su nombre exacto.'],
  database_core: [
    'Kumo does not delete that one: it belongs to the system or to the administrator, or has an unusual name.',
    'Kumo no borra ese: es del sistema o del administrador, o tiene un nombre poco común.',
  ],
  database_gone: [
    'That database or user no longer exists.',
    'Esa base o ese usuario ya no existe.',
  ],
  database_used: [
    'A program is connected to it. Stop that program first and try again.',
    'Hay un programa conectado. Detén primero ese programa y prueba de nuevo.',
  ],
  database_owns: [
    'That user still owns a database, or has permissions in one. Delete the database first.',
    'Ese usuario todavía es dueño de una base, o tiene permisos en una. Borra primero la base.',
  ],
  update_key: [
    'This Kumo has no key to check versions with.',
    'Este Kumo no tiene una clave para comprobar versiones.',
  ],
  update_reach: [
    'GitHub did not answer. Try again later.',
    'GitHub no respondió. Prueba más tarde.',
  ],
  update_wait: [
    'GitHub asks to wait before looking again. Try in an hour.',
    'GitHub pide esperar antes de volver a mirar. Prueba en una hora.',
  ],
  update_signature: [
    'There is a version whose signature is not good. Kumo ignored it: do not install it by hand.',
    'Hay una versión con una firma que no es válida. Kumo la ignoró: no la instales a mano.',
  ],
  update_file: [
    'What was downloaded is not what was signed, and it was thrown away.',
    'Lo que se descargó no es lo que se firmó, y se descartó.',
  ],
  update_disk: [
    'The new version could not be stored. Check the free disk.',
    'No se pudo guardar la versión nueva. Revisa el espacio libre.',
  ],
  update_missing: [
    'That version has no files for this Kumo.',
    'Esa versión no trae archivos para este Kumo.',
  ],
  update_place: [
    'The files of that version are in a place that is not GitHub. Nothing was downloaded.',
    'Los archivos de esa versión están en un lugar que no es GitHub. No se descargó nada.',
  ],
  update_gone: ['That version is not published any more.', 'Esa versión ya no está publicada.'],
  maintenance: [
    'Kumo is being updated or moved. Try again in a minute.',
    'Kumo se está actualizando o mudando. Prueba de nuevo en un minuto.',
  ],
  update_undone: [
    'the new version did not start, and this one came back with its data.',
    'la versión nueva no arrancó, y volvió esta con sus datos.',
  ],
  update_failed: ['something went wrong, and nothing changed.', 'algo falló, y no cambió nada.'],
  home_start: [
    'Kumo did not start in the server. Everything there was left as it was.',
    'Kumo no arrancó en el servidor. Ahí quedó todo como estaba.',
  ],
  home_build: [
    'The server could not prepare Kumo. Look at the last lines below.',
    'El servidor no pudo preparar a Kumo. Mira las últimas líneas de abajo.',
  ],
  home_data: [
    'The data of Kumo could not be passed, and nothing changed.',
    'No se pudieron pasar los datos de Kumo, y no cambió nada.',
  ],
  home_stuck: [
    'The update failed and so did going back. The copy is in ~/kumo/kumo-control/copies.',
    'Falló la actualización y también la vuelta atrás. La copia está en ~/kumo/kumo-control/copies.',
  ],
  home_gone: ['There is no Kumo in that server.', 'No hay un Kumo en ese servidor.'],
  home_refused: [
    'The server is not ready for Kumo. Check it again.',
    'El servidor no está listo para Kumo. Revísalo de nuevo.',
  ],
  home_busy: [
    'Something is still running in Kumo: an action, a copy, an upload or an open terminal. End it and try again.',
    'Kumo todavía está haciendo algo: una acción, una copia, una subida o una terminal abierta. Termínalo y prueba de nuevo.',
  ],
  home_port: [
    'Another program of this computer uses port 8090. Close it and try again.',
    'Otro programa de esta computadora usa el puerto 8090. Ciérralo y prueba de nuevo.',
  ],
  home_permission: [
    'That server needs container control and the terminal allowed.',
    'Ese servidor necesita el control de contenedores y la terminal permitidos.',
  ],
  home_unavailable: [
    'This Kumo was not delivered with the files for a server.',
    'Este Kumo no trae los archivos para un servidor.',
  ],
  home_elsewhere: [
    'Kumo already lives in another server. Use this one again first.',
    'Kumo ya vive en otro servidor. Antes vuelve a usar este.',
  ],
  home_grant: [
    'Kumo lives in that server: whoever manages it can read its keys and reach every server. Give a lower permission, or make that person an administrator.',
    'Kumo vive en ese servidor: quien lo administra puede leer sus claves y llegar a todos los servidores. Dale un permiso menor, o hazlo administrador.',
  ],
  home_factor: [
    'Every administrator needs the second factor before putting Kumo on the Internet.',
    'Todos los administradores necesitan el segundo factor antes de poner Kumo en Internet.',
  ],
  move_same: ['Choose another server.', 'Elige otro servidor.'],
  move_data: ['The data could not be copied whole.', 'No se pudieron copiar los datos completos.'],
  move_start: [
    'The project does not work in the new server.',
    'El proyecto no funciona en el servidor nuevo.',
  ],
  move_permission: [
    'Both servers need container control and the terminal allowed.',
    'Los dos servidores necesitan el control de contenedores y la terminal permitidos.',
  ],
  oracle_config: [
    'The text is incomplete: it needs user, fingerprint, tenancy and region, as Oracle shows it.',
    'El texto está incompleto: necesita user, fingerprint, tenancy y region, como lo muestra Oracle.',
  ],
  oracle_key: [
    'That file is not the private key, or it has a passphrase.',
    'Ese archivo no es la clave privada, o tiene una contraseña.',
  ],
  oracle_pair: [
    'The key does not belong to that text: use the file downloaded when that key was added.',
    'La clave no corresponde a ese texto: usa el archivo que se descargó al agregar esa clave.',
  ],
  oracle_login: [
    'Oracle refused the key. A new one takes a few minutes; also check that the clock of the computer is right.',
    'Oracle rechazó la clave. Una nueva tarda unos minutos; revisa también que la hora de la computadora esté bien.',
  ],
  oracle_denied: [
    'The Oracle user lacks a permission. Check the policy and that the user is in the group; it takes a few minutes to apply.',
    'Al usuario de Oracle le falta un permiso. Revisa la política y que el usuario esté en el grupo; tarda unos minutos en aplicarse.',
  ],
  oracle_busy: ['Oracle asks to wait a moment.', 'Oracle pide esperar un momento.'],
  oracle_changed: [
    'Something changed in Oracle at the same time. Try again.',
    'Algo cambió en Oracle al mismo tiempo. Vuelve a intentarlo.',
  ],
  oracle_offline: ['Oracle did not answer.', 'Oracle no respondió.'],
  oracle_rejected: ['Oracle did not accept the change.', 'Oracle no aceptó el cambio.'],
  oracle_not_here: [
    'Oracle does not find this server by its address. It is in another account or region, or the user cannot see it yet.',
    'Oracle no encuentra este servidor por su dirección. Está en otra cuenta o región, o el usuario todavía no puede verlo.',
  ],
  oracle_full: [
    'This server already has the five security groups that Oracle allows.',
    'Este servidor ya tiene los cinco grupos de seguridad que permite Oracle.',
  ],
  oracle_not_ours: [
    'Kumo did not make that rule: change it in the Oracle console.',
    'Esa regla no la hizo Kumo: cámbiala en la consola de Oracle.',
  ],
  oracle_missing: ['No Oracle account is connected.', 'No hay una cuenta de Oracle conectada.'],
  firewall_kind: ['Kumo cannot change this firewall.', 'Kumo no puede cambiar este firewall.'],
  firewall_ssh: [
    'Kumo does not remove that rule: it may be the way into the server.',
    'Kumo no quita esa regla: puede ser la entrada al servidor.',
  ],
  firewall_gone: [
    'The rules changed in the meantime. Refresh and try again.',
    'Las reglas cambiaron mientras tanto. Actualiza y vuelve a intentarlo.',
  ],
  firewall_failed: ['The firewall did not accept the change.', 'El firewall no aceptó el cambio.'],
  copy_source: [
    'Only a project from Git with a single ordinary Compose file can be copied, without an override of its own.',
    'Solo se puede copiar un proyecto de Git con un único archivo de Compose común, sin un override propio.',
  ],
  copy_shared: [
    'It cannot be copied: the test version would use the same thing as this project.',
    'No se puede copiar: la versión de prueba usaría lo mismo que este proyecto.',
  ],
  copy_compose: [
    'Compose rejects the files of that branch, or it is older than 2.24.4.',
    'Compose rechaza los archivos de esa rama, o es anterior a la versión 2.24.4.',
  ],
  copy_clone: [
    'The repository could not be downloaded. Check that the branch exists.',
    'No se pudo descargar el repositorio. Revisa que la rama exista.',
  ],
  invalid_variables: [
    'Some value cannot be saved: each one takes a single line.',
    'Hay un valor que no se puede guardar: cada uno ocupa una sola línea.',
  ],
  database_silent: [
    'The database refused the login or did not answer.',
    'La base rechazó el acceso o no respondió.',
  ],
  backup_login: [
    'Kumo did not find the password of this database in its container.',
    'Kumo no encontró la contraseña de esta base en su contenedor.',
  ],
  offsite_invalid: [
    'Check the second destination: some value is not valid. The address must be https, without a path.',
    'Revisa el segundo destino: hay un valor que no es válido. La dirección debe ser https, sin ruta.',
  ],
  offsite_failed: [
    'The second destination did not answer or refused the file. Check the address, the bucket and the region.',
    'El segundo destino no respondió o rechazó el archivo. Revisa la dirección, el bucket y la región.',
  ],
  offsite_login: [
    'The second destination refused the key, or the key cannot write in that bucket.',
    'El segundo destino rechazó la clave, o la clave no puede escribir en ese bucket.',
  ],
  offsite_gone: [
    'The second destination is not there: check that the disk is connected, or that the folder or bucket exists.',
    'El segundo destino no está: revisa que el disco esté conectado, o que la carpeta o el bucket existan.',
  ],
  offsite_same: [
    'That is the folder Kumo already uses. Choose one on another disk.',
    'Esa es la carpeta que Kumo ya usa. Elige una en otro disco.',
  ],
  service_core: [
    'Kumo does not do that with this service: the server could become unreachable.',
    'Kumo no hace eso con este servicio: se podría perder el acceso al servidor.',
  ],
  service_missing: ['That service is not there.', 'Ese servicio no existe.'],
  service_tool: ['This server does not use systemd.', 'Este servidor no usa systemd.'],
  service_sudo: [
    'The SSH user needs sudo without a password for systemctl.',
    'El usuario SSH necesita sudo sin contraseña para systemctl.',
  ],
  service_action: ['That action is not allowed.', 'Esa acción no está permitida.'],
  backup_idle: ['Nothing is running now.', 'No hay nada en curso.'],
  backup_folders: [
    'Choose at least one folder, with its full path inside the container.',
    'Elige al menos una carpeta, con su ruta completa dentro del contenedor.',
  ],
  backup_folder_gone: [
    'One of the folders no longer exists in the container.',
    'Una de las carpetas ya no existe en el contenedor.',
  ],
  backup_broken: [
    'The server stopped sending the folder halfway, usually because a file changed while it was read. It was discarded. Try again, or stop the program first.',
    'El servidor dejó de enviar la carpeta a la mitad, casi siempre porque un archivo cambió mientras se leía. Se descartó. Prueba otra vez o detén antes el programa.',
  ],
  restore_half: [
    'The restore stopped halfway: some files may already be there. Your copy is intact; check the free space of the server and repeat it.',
    'La recuperación se cortó a la mitad: puede haber archivos ya puestos. Tu copia está intacta; revisa el espacio libre del servidor y repítela.',
  ],
  restore_running: [
    'Stop the container before replacing its files.',
    'Detén el contenedor antes de reemplazar sus archivos.',
  ],
  backup_engine: ['Kumo cannot copy this database.', 'Kumo no puede copiar esta base de datos.'],
  backup_disabled: [
    'Copies are not enabled for this server.',
    'Las copias no están habilitadas en este servidor.',
  ],
  backup_dump: [
    'The database rejected the copy. Its image may lack the tool or its password may have changed.',
    'La base de datos rechazó la copia. Puede que falte la herramienta o que su contraseña haya cambiado.',
  ],
  interrupted: ['Interrupted because Kumo was closed.', 'Se interrumpió porque se cerró Kumo.'],
  invalid_plan: ['Invalid number of copies.', 'Cantidad de copias inválida.'],
  weak_passphrase: ['Use at least 12 characters.', 'Usa al menos 12 caracteres.'],
  wrong_passphrase: ['Wrong passphrase or damaged file.', 'Frase incorrecta o archivo dañado.'],
  export_failed: [
    'The configuration could not be exported.',
    'No se pudo exportar la configuración.',
  ],
  import_failed: [
    'The import stopped halfway. Repeat it: only what is missing is added.',
    'La importación se cortó. Repítela: solo se agrega lo que falta.',
  ],
  transfer_limit: ['Too many transfers at once.', 'Hay demasiadas transferencias a la vez.'],
  check_limit: [
    'That address was already added, or there are already 20.',
    'Esa dirección ya estaba agregada, o ya hay 20.',
  ],
  invalid_url: [
    'Write a complete address, such as https://example.com.',
    'Escribe una dirección completa, como https://ejemplo.com.',
  ],
  invalid_webhook: [
    'That is not a Discord webhook address.',
    'Esa no es una dirección de webhook de Discord.',
  ],
  webhook_failed: [
    'Discord did not accept the message. Check that the webhook still exists.',
    'Discord no aceptó el mensaje. Revisa que el webhook siga existiendo.',
  ],
  monitor_failed: [
    'Monitoring data could not be read or saved.',
    'No se pudieron leer o guardar los datos de monitoreo.',
  ],
  invalid_container: ['Invalid container ID.', 'ID de contenedor inválido.'],
  server_not_found: ['Server not found.', 'Servidor no encontrado.'],
  server_read_failed: ['Could not read server.', 'No se pudo consultar el servidor.'],
  server_list_failed: ['Could not list servers.', 'No se pudieron listar los servidores.'],
  credential_failed: [
    'Credential error. Check the master key.',
    'Error de credencial. Revisa la clave maestra.',
  ],
  register_failed: [
    'Registration could not be saved; check duplicates and refresh.',
    'No se pudo guardar el registro; revisa duplicados y actualiza.',
  ],
  control_failed: ['Could not update permissions.', 'No se pudieron actualizar los permisos.'],
  unlink_failed: ['Could not unlink server.', 'No se pudo desvincular el servidor.'],
  job_persist_failed: [
    'Job could not be persisted. Check jobs before retrying.',
    'No se pudo registrar el trabajo. Revisa los trabajos antes de reintentar.',
  ],
  jobs_read_failed: ['Could not read jobs.', 'No se pudieron consultar los trabajos.'],
  job_not_found: ['Job not found.', 'Trabajo no encontrado.'],
  audit_read_failed: [
    'Could not read audit events.',
    'No se pudieron consultar los eventos de auditoría.',
  ],
  network_error: [
    'Cannot reach Kumo Control. Check its connection.',
    'No se puede conectar con Kumo Control. Revisa su conexión.',
  ],
  internal_error: [
    'Internal error. Check controller logs.',
    'Error interno. Revisa los registros del controlador.',
  ],
  unavailable: ['Service unavailable.', 'Servicio no disponible.'],
  forbidden: ['Operation not allowed.', 'Operación no permitida.'],
  not_found: ['Resource not found.', 'Recurso no encontrado.'],
  conflict: ['Operation conflict.', 'Conflicto de operación.'],
};
export function describeCode(code: string, lang: L, diagnostic = ''): string {
  const known = code in messages ? code : 'internal_error';
  const text = lang === 'ja' ? ja[known] : messages[known][lang === 'es' ? 1 : 0];
  // Preserve a bounded daemon reason as a technical diagnostic while keeping
  // the user's main explanation localized. Never echo raw network/auth errors.
  if (
    diagnostic &&
    (code === 'dns_rejected' ||
      code === 'dns_token' ||
      code === 'dns_permission' ||
      code === 'proxy_rejected' ||
      code === 'copy_shared')
  )
    return text + ' ' + diagnostic;
  return code.startsWith('docker_') &&
    diagnostic &&
    diagnostic.startsWith('Docker rejected request')
    ? text + ' ' + diagnostic
    : text;
}
export function formatApiError(e: unknown, lang: L): string {
  if (e instanceof ApiError) {
    const msg = describeCode(e.code, lang, e.diagnostic);
    if (!e.retryAfter) return msg;
    return lang === 'ja'
      ? `${msg} ${e.retryAfter} 秒後にもう一度試してください。`
      : msg + (lang === 'es' ? ' Reintenta en ' : ' Retry in ') + e.retryAfter + ' s.';
  }
  return e instanceof Error ? e.message : String(e);
}
export function expiresSession(path: string, status: number): boolean {
  return status === 401 && path !== '/login' && path !== '/session';
}
