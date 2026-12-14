# Plan: completar los microservicios y servir por HTTPS

**Estado:** propuesto, sin empezar. **Origen:** diagrama de componentes del
2026-12-13 (qué existe y qué falta). **Tareas:** `tasks/todo.md`.

Sustituye al plan de preparación para producción; lo único que quedaba abierto
(ver la CI en un PR real) pasa a la fase 0.

## Objetivo

Que un publicador suba un episodio o un capítulo, un admin lo apruebe y un
usuario lo vea o lo lea desde la web, todo servido por HTTPS. Hoy la cadena se
corta en Content: no entrega nada hasta que exista la moderación.

## Orden y motivo

| Fase | Qué | Por qué en este orden |
|---|---|---|
| 0 | Cerrar la CI | Todo lo demás se apoya en que cada PR se prueba solo. |
| 1 | HTTPS en el borde | Las cookies seguras, la IP real y las URLs firmadas dependen de ella; mejor resolverlo antes de añadir rutas. |
| 2 | Moderación | Sin aprobación, Content no puede entregar nada: desbloquea video y manga. |
| 3 | Video de punta a punta | El camino más avanzado: el worker ya genera HLS. |
| 4 | Manga de punta a punta | Reutiliza la moderación y la entrega firmada de la fase 3. |
| 5 | Catálogo y eventos | Que el catálogo deje de ser de ejemplo y los servicios reaccionen a `source.ready`. |
| 6 | Cuentas | Verificar email y recuperar contraseña: necesarios antes de abrir el registro. |
| 7 | Operación | Despliegue, copias de seguridad y métricas para un beta privado. |

Las fases 5 y 6 pueden ir en paralelo con la 3 y la 4. La 7 puede empezar en
cuanto exista la 1.

## Decisiones

- **HTTPS (propuesta):** Caddy delante de todo, en el mismo compose. Termina
  TLS con certificados automáticos (Let's Encrypt en producción, su CA interna
  en local), redirige HTTP a HTTPS y añade HSTS. Tres nombres: `app.` (web),
  `api.` (gateway) y `media.` (MinIO, solo URLs firmadas). Si se despliega en un
  cloud con balanceador propio, Caddy se sustituye por ese balanceador sin
  tocar los servicios. Los servicios internos siguen en HTTP dentro de la red
  privada; mTLS interno queda fuera de alcance.
- **IP del cliente:** el gateway es el único que decide la IP real (ya lo hace
  para el rate limit con `TRUSTED_PROXIES`) y la reenvía en una cabecera propia
  que sobrescribe la que mande el cliente. Auth la lee de ahí. Hoy Auth toma el
  último salto de `X-Forwarded-For`, que con Caddy delante sería la IP de Caddy
  para todos: el límite de login se compartiría entre usuarios.
- **Estados de una fuente:** procesamiento (`processing`, `ready`, `failed`) y
  revisión (`pending_review`, `approved`, `rejected`, `taken_down`) son dos
  columnas distintas. Visible solo si `ready` y `approved`. Un publicador nunca
  aprueba lo suyo. Retirar no borra: deja rastro.
- **Entrega de video:** Content sirve las playlists HLS reescritas, con cada
  segmento firmado (TTL corto). Una URL firmada de la playlist maestra no da
  acceso a los segmentos. Nada de bytes de video por el gateway.
- **Reproductor web:** `hls.js` (Chrome y Firefox no reproducen HLS de forma
  nativa). Es la única dependencia nueva prevista.
- **Eventos durables:** outbox en la base de Content; un relé publica en NATS.
  Sustituye a "publicar y luego guardar", que pierde eventos si el proceso cae
  entre los dos pasos.
- **Correo:** SMTP genérico configurable (en local, Mailpit en compose). El
  proveedor real se decide al desplegar.

## Decisiones abiertas (no bloquean el inicio)

- Dónde se despliega (VPS con compose o cloud) y con qué dominio. El plan
  asume VPS con compose; la fase 7 se ajusta a la respuesta.
- Cómo entran los títulos al catálogo: alta manual por admin (propuesto) o
  importación desde una fuente externa.
- Derechos: solo contenido propio o con licencia. El código no lo resuelve.

## Riesgos

- Los certificados reales necesitan un dominio y los puertos 80/443 abiertos;
  en local se prueba con la CA interna de Caddy.
- Reescribir playlists depende del formato que genera FFmpeg; los tests usan
  la salida real del worker, no playlists inventadas.
- Las migraciones de estados de fuente deben ser aditivas: hay datos de
  ejemplo y despliegues locales con volúmenes existentes.

## Fuera de alcance

GraphQL, comentarios y valoraciones, recomendaciones, logros, la app móvil
(su API de login ya existe), DRM, mTLS interno y varias regiones.

## Verificación global

- CI en verde en el PR de cada fase.
- `make up` + `make smoke` por HTTPS con la CA local de Caddy.
- Recorrido en navegador: un publicador sube un video y un capítulo, un admin
  los aprueba, otro usuario los ve y los lee, retoma el progreso y el admin
  retira la fuente; después ya no se puede ver.
