# Fase 6: verificar email y recuperar contraseña

## Para qué

Hacen falta antes de abrir el registro: saber que el correo es de quien se
registra, y que quien olvida la contraseña pueda recuperar la cuenta.

**Fuera de alcance:** cambiar de correo, correos de novedades, elegir proveedor
SMTP real (se decide al desplegar) y ocultar en el registro que un correo ya
existe.

## Enfoques

| Enfoque | A favor | En contra |
|---|---|---|
| **A. Envío directo en segundo plano (elegido)** | Poco código; el enlace secreto nunca se guarda en claro | Un reinicio pierde el correo; se vuelve a pedir |
| B. Cola en Postgres con reintentos | No pierde correos | Más código; guarda el enlace secreto hasta enviarlo |

## Diseño

### Correo (6.1)

- Puerto `Mailer` en Auth, con un adaptador `net/smtp` de la librería estándar.
- Configuración: `SMTP_HOST`, `SMTP_PORT`, `SMTP_USERNAME`, `SMTP_PASSWORD`,
  `MAIL_FROM`, `WEB_URL`. Con usuario y contraseña se exige TLS.
- Local: Mailpit en compose, solo accesible desde tu máquina para leer los correos.
- El envío ocurre después de responder, con tiempo límite.

### Datos

Migración aditiva en Auth:

- `users.email_verified_at`. **Las cuentas existentes quedan verificadas.**
- `account_tokens`: hash del token, usuario, propósito (`verify` o `reset`),
  caducidad y fecha de uso.

El token es aleatorio de 256 bits. Caduca a las 24 horas (verificar) o a los 30
minutos (contraseña), y se consume en una sola operación de base de datos.

### API

El gateway ya deja pasar `/auth/*`.

| Ruta | Respuesta |
|---|---|
| `POST /auth/register` | como hoy, y además envía el correo de verificación |
| `POST /auth/verify-email` `{token}` | 204; 422 si no vale |
| `POST /auth/verify-email/resend` `{email}` | siempre 202 |
| `POST /auth/password-reset` `{email}` | siempre 202 |
| `POST /auth/password-reset/confirm` `{token, password}` | 204; 422 si no vale |

- Las dos rutas "siempre 202" buscan la cuenta después de responder, para que ni
  el texto ni el tiempo delaten si existe.
- Límite: 3 correos por dirección cada 15 minutos (se descartan en silencio) y
  un máximo por IP (429).
- Confirmar una contraseña nueva revoca todas las sesiones, anula los otros
  enlaces de recuperación y marca el correo como verificado. Un access token ya
  emitido sigue valiendo hasta 15 minutos.
- No se escriben tokens ni correos en los logs.

### Sin verificar (6.2)

Se puede iniciar sesión y usar la lista. La comprobación de roles de Auth
responde "no" a publicador y admin hasta que el correo esté verificado; el rol
concedido se conserva.

### Web

- `/verify-email`, `/forgot-password` y `/reset-password`, con enlace desde el
  login y opción de reenviar.
- El token viaja en el fragmento del enlace (`#token=`), que no llega a los logs
  del servidor, y solo se usa al pulsar un botón, para que un antivirus de correo
  no lo gaste.

## Pruebas

- Integración: un correo llega a Mailpit (también en CI).
- Token válido, caducado y reutilizado.
- Pedir recuperación responde igual con y sin cuenta; el límite de peticiones; la
  contraseña nueva revoca las sesiones.
- Un publicador sin verificar no puede publicar.
- Recorrido en navegador contra el stack local.

## A criterio de quien implemente

Textos de los correos y de las páginas, y nombres internos.
