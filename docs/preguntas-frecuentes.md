# Preguntas frecuentes

[English](faq.md)

**¿Kumo instala algo en mis servidores?** No. Entra por SSH, igual que tú. Lo que escribe son los proyectos
que creas con él, en `~/kumo`, y su proxy si se lo pides.

**¿Qué pasa con mis aplicaciones si Kumo se apaga?** Nada: son contenedores de Docker comunes. Se detiene el
trabajo del propio Kumo: monitoreo, copias diarias y actualizaciones automáticas. Para que siga con tu
computadora apagada, usa **Kumo siempre prendido**.

**¿Puedo seguir usando la terminal y Docker Compose?** Sí. Kumo lee el estado real cada vez y no guarda una
versión propia de tus archivos.

**¿Por qué pide la huella del servidor?** Para estar seguro de que habla con tu servidor y no con alguien en el
medio. Léela en el propio servidor con el comando del README.

**Mi clave tiene frase de paso.** Todavía no se puede usar. Crea otra clave solo para Kumo, sin frase. Kumo la
guarda cifrada.

**¿Qué es la clave maestra?** `KUMO_MASTER_KEY`, en el archivo `.env`, cifra las claves SSH, los tokens y las
copias. Sin ella nadie puede recuperarlos. Guarda una copia fuera de la computadora y fuera del servidor.

**Perdí el teléfono del segundo factor.** Usa un código de recuperación. Si tampoco los tienes, el dueño puede
iniciar Kumo una vez con `KUMO_RESET_2FA=1`; un administrador puede quitar el de otro usuario en **Usuarios**.

**Publiqué un proyecto y la dirección no responde.** Casi siempre están cerrados los puertos 80 y 443. Tienen que
estar abiertos en el servidor **y** en el panel del proveedor, si tiene firewall. En **Dominios**, *Comprobar*
dice qué falla.

**Kumo muestra un puerto abierto y mi firewall dice que está cerrado.** Los puertos que publica Docker no pasan
por ufw ni iptables. Para cerrar uno, publícalo como `127.0.0.1:8080:80` en su archivo de Compose.

**¿Las copias sirven de verdad?** Cada una se vuelve a leer completa antes de darla por buena. Con **Probar cada
semana**, Kumo además restaura la más nueva en una base descartable. Una copia en el mismo servidor no te protege
de perder el servidor: agrega un segundo destino.

**¿Qué hace una actualización de Kumo con mis datos?** Antes copia su base de datos. Si la versión nueva no
arranca, vuelve la anterior con sus datos.

**¿Cómo me mudo a otro servidor?** Un proyecto: **Mover a otro servidor**. El propio Kumo: **Volver a usar este**
y después instalarlo en el otro.

**¿Kumo manda datos a alguien?** Sobre ti o tus servidores, no. Consulta GitHub para buscar versiones, las listas
públicas de precios cuando tocas *Actualizar precios*, y los servicios que conectas: Cloudflare, Oracle, Discord,
Telegram, tu correo o tu almacenamiento.

**¿Está listo para producción?** Todavía no: es una alpha. Qué se probó, y cómo, está en
[las verificaciones](verification.md); qué protege, en [seguridad](security.md) (en inglés).
