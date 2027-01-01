# Desplegar una web con Kumo

[English](deploy-a-website.md)

Necesitas un servidor conectado con el **control de contenedores** y la **terminal** activados, Docker
con Compose v2, y un dominio. Con el dominio en Cloudflare, Kumo crea solo el registro DNS.

## 1. Llevar la web al servidor

En **Importar**, elige el servidor y de dónde viene:

| Tienes | Pestaña |
|---|---|
| El código en GitHub, GitLab o Gitea | **Repositorio Git**. Es la mejor: después se actualiza con un botón, o sola. |
| Una carpeta en tu computadora | **Archivo ZIP o TAR**. Para una web ya compilada, comprime lo que hay dentro de `dist` o `build`, con `index.html` a la vista. |
| Nada todavía | **Catálogo**: WordPress, Ghost y otras ya vienen listas. |

Ponle un nombre corto, como `mi-web`, y toca **Importar**. Todavía no se ejecuta nada.

## 2. Revisar y ejecutar

Kumo reconoce sitios estáticos, Node.js, Python, Go, PHP, y lo que traiga `Dockerfile` o
`compose.yaml`. Si falta alguno, te propone los archivos: míralos y toca **Guardar estos archivos**.

- Si la web usa variables (claves, direcciones), escríbelas en su `.env` antes de seguir.
- Deja el puerto en `127.0.0.1`. Al publicarla llega por el proxy, con HTTPS.

Toca **Revisar y ejecutar**, lee el plan y toca **Aplicar**.

## 3. Ponerle un dominio

En **Dominios → Publicar**:

1. La primera vez, si nadie atiende los puertos 80 y 443, toca **Instalar el proxy de Kumo**. Si ya
   tienes Caddy o nginx, Kumo usa ese y no toca tus otras páginas.
2. En **Qué publicar**, elige el proyecto. Escribe el subdominio, por ejemplo `tienda`.
3. ¿Más nombres, como `www` u otro dominio? Toca **Agregar otro nombre o dominio**. Cada uno puede
   mostrar la misma página o llevar al primero.
4. Lee lo que va a cambiar y toca **Publicar**. Después, **Comprobar**.

En **Mis dominios** ves todos juntos. Para sumar otro de la misma cuenta de Cloudflare, edita su token y
elígelo en *Zone Resources*. Para otra cuenta, agrega su propio token.

Los puertos 80 y 443 tienen que estar abiertos en el servidor **y** en el panel del proveedor.

## 4. Mantenerla

- **Actualizar:** con Git, abre el proyecto y trae la versión nueva. Si no arranca, vuelve la anterior.
  Puedes dejar las **actualizaciones automáticas** encendidas.
- **Actualizar con un ZIP:** en **Importar**, abre el proyecto, toca **Revisar y ejecutar** y después
  **Subir versión nueva**. Ves qué cambia antes de aceptar. Tu `.env` y los datos quedan.
- **Copias:** en **Copias**, activa la diaria de su base de datos y sus carpetas.
- **Avisos:** en **Monitoreo**, agrega su dirección. Kumo avisa si deja de responder o si vence el
  certificado.

## Si algo falla

| Ves | Suele ser |
|---|---|
| Error 502 | El programa no arrancó, o escucha en otro puerto. Mira sus registros. |
| No responde | Los puertos 80 y 443 están cerrados en el proveedor. |
| El nombre no existe | El DNS tarda unos minutos. |
| Falla al construir | Lee la salida: suele faltar una variable o un script `build` o `start`. |
