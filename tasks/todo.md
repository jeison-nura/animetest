# Tareas: microservicios completos y HTTPS

**Plan:** `tasks/plan.md`. Cada cambio de comportamiento empieza con un test que
falla. Cada fase termina en un PR con la CI en verde.

## Fase 0 — Cerrar la CI

- [ ] **0.1 CI en un PR real**
  Abrir el PR de `chore/production-readiness` y corregir lo que falle.
  *Hecho cuando:* todos los checks salen en verde y un cambio roto a propósito
  sale en rojo.

## Fase 1 — HTTPS en el borde

- [x] **1.1 Caddy delante del gateway, la web y MinIO**
  Servicio `edge` en compose con `app.`, `api.` y `media.`; HTTP→HTTPS, HSTS,
  CA interna en local y Let's Encrypt con `DOMAIN` y `ACME_EMAIL`. Solo `edge`
  publica puertos (80 y 443); el gateway deja de publicar el 8080.
  *Hecho cuando:* `curl` a `https://api.<dominio>/healthz` responde 200 con la
  CA local y `http://` redirige.
- [x] **1.2 La web servida en producción**
  Imagen de la web (`pnpm build` + `next start`) detrás de `app.`, con
  `NEXT_PUBLIC_API_URL=https://api.<dominio>`.
  *Hecho cuando:* el recorrido en navegador pasa por HTTPS.
- [x] **1.3 IP real del cliente de punta a punta**
  Gateway: `TRUSTED_PROXIES` con la red de Caddy, y cabecera propia con la IP
  resuelta que sobrescribe la del cliente. Auth: leer esa cabecera.
  *Hecho cuando:* tests demuestran que dos clientes detrás de Caddy tienen
  límites de login separados y que una cabecera falsa del cliente se ignora.
- [x] **1.4 Cookies y orígenes seguros**
  Perfil de producción sin `AUTH_INSECURE_LOCAL_COOKIES`, `WEB_ORIGIN` y CORS en
  `https://app.`, `STORAGE_PUBLIC_ENDPOINT` en `https://media.`.
  *Hecho cuando:* el login deja una cookie `__Host-` `Secure` y una URL firmada
  de subida funciona por `https://media.`.

Ruling: el gateway sigue en `127.0.0.1:8080` (no público) para `pnpm dev`.
Ruling: dominio local `mnglib.localhost`, para que `app.` y `api.` sean el mismo
sitio y el navegador envíe la cookie `SameSite=Lax`.

## Fase 2 — Moderación

- [x] **2.1 Estado de revisión de las fuentes**
  Migración aditiva en Content: columna de revisión (`pending_review` por
  defecto), quién y cuándo revisó, motivo. Las fuentes existentes quedan
  `pending_review`.
  *Hecho cuando:* tests de repositorio cubren las transiciones permitidas y
  rechazan las demás.
- [x] **2.2 Rol admin en Content**
  El cliente de roles acepta `admin`; aprobar, rechazar y retirar lo exigen.
  *Hecho cuando:* un publicador y un usuario normal reciben 403 y nadie puede
  aprobar lo suyo.
- [x] **2.3 Endpoints de moderación**
  `GET /admin/sources?review=pending`, `POST /admin/sources/{id}/approve`,
  `/reject` y `/takedown`, con auditoría y evento `source.taken_down`.
  *Hecho cuando:* tests de handler y de servicio cubren cada acción y su 422/404.
- [x] **2.4 Listado para el usuario**
  `ListSourcesByEntry` devuelve solo `ready` + `approved`, ordenado por nombre
  de proveedor (A–Z).
  *Hecho cuando:* tests con fuentes en cada estado solo muestran las visibles,
  en orden.
- [x] **2.5 Panel de moderación en la web**
  Feature `moderation`: cola, aprobar, rechazar con motivo, retirar. Solo
  visible con rol admin.
  *Hecho cuando:* test de componente y E2E contra el stack real.

Ruling: un admin puede volver a aprobar lo rechazado o retirado; si no, un error
bloquearía ese episodio para el proveedor.
Ruling: una fuente `ready` no admite más subidas, para que no se sustituya media
ya revisada.
Ruling: el panel no aparece en el menú (la web no conoce los roles); se entra por
`/admin/moderation`.
Pendiente para 3.1: el admin debe poder previsualizar el video antes de aprobar.

## Fase 3 — Video de punta a punta

- [x] **3.1 Concesión de reproducción**
  `GET /sources/media/{id}/stream` devuelve la playlist maestra; las de cada
  variante se piden a Content y salen reescritas con cada segmento firmado
  (TTL corto). Fuentes no visibles: 404.
  *Hecho cuando:* tests con la salida real del worker comprueban que cada
  segmento va firmado y que una fuente retirada deja de responder.
- [x] **3.2 Selector de episodio y proveedor en la web**
  `/watch/[id]`: episodios reales, proveedores A–Z con el primero por defecto,
  estados sin fuente / procesando / error.
  *Hecho cuando:* tests de componente cubren cada estado.
- [x] **3.3 Reproductor HLS**
  `hls.js` (o HLS nativo en Safari) con la URL de 3.1; guardar el progreso en
  Activity.
  *Hecho cuando:* E2E: subir, aprobar, reproducir desde almacenamiento privado
  y retomar en otra sesión.

Ruling: las playlists exigen JWT y el reproductor usa `hls.js` en todos los
navegadores, sin HLS nativo; así no hay una ruta pública nueva. iOS anterior a
17.1 no reproduce.
Ruling: sin estado "procesando" para el usuario, porque solo se listan fuentes
listas y aprobadas.
Límite: tras retirar una fuente, los segmentos ya firmados valen hasta
`PRESIGN_TTL` (1 h).

## Fase 4 — Manga de punta a punta

- [x] **4.1 Subida de un capítulo**
  Varias imágenes por URLs firmadas (o un archivo comprimido), con límite de
  número y tamaño.
  *Hecho cuando:* tests rechazan tipos y tamaños no permitidos con 422.
- [x] **4.2 Procesado de páginas en el worker**
  Validar que son imágenes, convertir a WebP, guardar en orden con
  `InsertPages`, marcar la fuente `ready`.
  *Hecho cuando:* test con imágenes reales genera las páginas en orden.
- [x] **4.3 Lector con páginas reales**
  `GET /sources/media/{id}/pages` firma cada página; `/read/[id]` las muestra,
  con navegación por teclado y en móvil.
  *Hecho cuando:* E2E: subir, aprobar, leer y retomar.

Ruling: el capítulo se sube como un solo `.zip`/`.cbz`, no imagen por imagen;
usa el mismo flujo que el video.
Límite: la tira larga no guarda el progreso. Content no comprueba que un
capítulo pertenezca a una obra de tipo manga.

## Fase 5 — Catálogo y eventos

- [x] **5.1 Outbox en Content**
  Los eventos se guardan en la misma transacción que el cambio y un relé los
  publica en NATS; reintenta sin duplicar efectos.
  *Hecho cuando:* un test que corta el relé a mitad no pierde ni duplica
  eventos.

Ruling: el worker solo escribe en el outbox; el relé corre en la API de Content.
La fila se borra al publicarse (la auditoría ya está en `source_reviews`).
Límite: NATS descarta duplicados durante 2 minutos; si el relé cae tras publicar
y vuelve más tarde, el evento llega dos veces. Los consumidores de 5.3 y 5.4
deben ser idempotentes.

- [x] **5.2 Alta de títulos en Catalog**
  Endpoints de admin para crear y editar títulos, episodios y capítulos.
  *Hecho cuando:* tests de Rust cubren validación y permisos.

Ruling: los títulos los carga un admin a mano (`POST`/`PUT /catalog/entries`);
episodios y capítulos siguen siendo un número del título. No hay borrado ni
pantalla en la web.
- [x] **5.3 Disponibilidad en Catalog**
  Consumir `source.approved` y `source.taken_down` para saber qué episodios tienen
  fuentes.
  *Hecho cuando:* test con eventos repetidos deja el contador correcto.

Ruling: cuenta `source.approved`, no `source.ready`: `ready` sale antes de la
aprobación y las fuentes de tipo enlace no lo emiten. 5.4 debe avisar también
con `source.approved`.
- [x] **5.4 Avisos en Activity**
  Consumir `source.approved`: aviso a quien tiene el título en su lista.
  *Hecho cuando:* test de consumidor idempotente.

Ruling: un aviso por usuario y episodio; no avisa a quien lo abandonó ni de lo
publicado antes de que Activity empezara a escuchar. Se leen en
`GET /me/notifications`; la página web sigue sin construir.

## Fase 6 — Cuentas

**Aplazada (2026-12-14):** no hay servicio SMTP. Solo queda el puerto `Mailer`
en Auth. Diseño y plan en `docs/superpowers/`. No abrir el registro al público
hasta completarla.

- [ ] **6.1 Envío de correo**
  Puerto de correo en Auth con SMTP; Mailpit en compose para local.
  *Hecho cuando:* test de integración contra Mailpit.
- [ ] **6.2 Verificar email**
  Token de un solo uso y con caducidad; sin verificar no se puede publicar.
  *Hecho cuando:* tests de token caducado, reutilizado y válido.
- [ ] **6.3 Recuperar contraseña**
  Pedir el enlace siempre responde igual (no delata cuentas); cambiarla revoca
  todas las sesiones.
  *Hecho cuando:* tests de los tres casos y del límite de peticiones.

## Fase 7 — Operación

- [ ] **7.1 Despliegue**
  Compose de producción (o manifiestos del cloud elegido) y pipeline que
  publica imágenes con versión desde la CI.
  *Hecho cuando:* un despliegue desde cero sigue solo la documentación.
- [ ] **7.2 Copias de seguridad**
  Backup diario de Postgres y del bucket, con prueba de restauración.
  *Hecho cuando:* una restauración en un entorno vacío recupera los datos.
- [ ] **7.3 Métricas y alertas**
  Métricas por servicio (peticiones, errores, latencia, cola del worker) y
  alertas básicas.
  *Hecho cuando:* una caída simulada del worker dispara una alerta.
- [ ] **7.4 Limpieza de subidas abandonadas**
  Regla de ciclo de vida en `uploads/` del bucket.
  *Hecho cuando:* una subida sin completar desaparece tras el plazo.

**Checkpoint final:** verificación global de `tasks/plan.md` en verde.
