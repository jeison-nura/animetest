# Backend MngLib

Microservicios detrás de un API Gateway. Arquitectura completa en `docs/ARCHITECTURE.md`.

## Servicios

| Servicio | Lenguaje | Puerto | DB | Descripción |
|---|---|---|---|---|
| Gateway | Go | 8080 | — | Punto de entrada: routing, JWT, rate limit, CORS |
| Auth | Go | 8081 | `auth` | Registro, login, refresh tokens, logout |
| Catalog | Rust (axum) | 8082 | `catalog` | Anime/manga, búsqueda, listados, hero slides |
| Activity | Go | 8083 | `activity` | Listas, progreso, historial, perfil |
| Content | Go | 8084 | `content` | Providers, sources, uploads, streaming/páginas |
| Transcode Worker | Go | — | `content` | Procesa uploads (HLS/páginas) vía NATS |

Infraestructura: PostgreSQL 17, NATS 2.11 y MinIO (S3-compatible) vía Docker Compose.

## Requisitos

- Docker + docker compose (o el plugin `docker-compose`)
- Go >= 1.25 (compilar en local)
- Rust >= 1.88 (compilar Catalog en local)
- openssl (generar las claves la primera vez)
- make (opcional)

## Correr todo

La primera vez, crear `deploy/.env` (compose no arranca sin él):

```bash
cd backend
cp deploy/.env.example deploy/.env
for name in POSTGRES_PASSWORD MINIO_ROOT_PASSWORD NATS_PASSWORD SERVICE_ROLE_TOKEN; do
  sed -i "s/^$name=.*/$name=$(openssl rand -hex 24)/" deploy/.env
done
openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 -out deploy/auth-private.pem
chmod 644 deploy/auth-private.pem   # el contenedor de Auth corre como otro usuario
```

Si ya tenías el volumen `pgdata` con otra clave, cambia la clave en Postgres o borra el volumen.

```bash
cd backend
make up          # Caddy + web + gateway + servicios + postgres + nats + minio
make smoke       # health, register y login de prueba
make logs        # seguir logs
make down        # detener todo
```

El primer build descarga dependencias (necesita red).

Solo Caddy (puertos `80` y `443`) escucha en la red. Gateway `:8080`, Postgres `:5432` y MinIO `:9000` (consola `:9001`, usuario `mnglib`) quedan en `127.0.0.1`; NATS no se publica.

### HTTPS

| Nombre | Qué sirve |
|---|---|
| `https://app.mnglib.localhost` | La web |
| `https://api.mnglib.localhost` | La API (gateway) |
| `https://media.mnglib.localhost` | Subidas y descargas con URL firmada |

HTTP redirige a HTTPS. En local, Caddy firma los certificados con su propia CA. Para que el navegador no avise, instálala una vez (Windows, en PowerShell o cmd):

```bash
docker compose -f deploy/docker-compose.yml cp edge:/data/caddy/pki/authorities/local/root.crt deploy/caddy-root.crt
certutil -user -addstore Root deploy\caddy-root.crt
```

En producción: `DOMAIN` con tu dominio (registros `app`, `api` y `media` apuntando al servidor), `ACME_EMAIL`, y puertos 80/443 abiertos; Caddy pide los certificados a Let's Encrypt. La URL de la API se compila dentro de la web, así que al cambiar `DOMAIN` hay que reconstruirla (`make up` lo hace).

Para desarrollar la web con `pnpm dev`, descomenta en `deploy/.env` las tres líneas de HTTP local.

## Compilar en local (sin Docker)

```bash
make tidy && make build
```

Levantar manualmente: Postgres en local →

```bash
DATABASE_URL=postgres://... ./services/auth/cmd/auth/auth
CATALOG_SERVICE_URL=... ./gateway/cmd/gateway/gateway
```

Cada servicio se configura por variables de entorno (ver `deploy/docker-compose.yml`).

## Endpoints (vía gateway :8080)

### Auth (público)

| Método | Ruta | Descripción |
|---|---|---|
| POST | `/auth/register` | `{email, username, password}` |
| POST | `/auth/login` | Clientes nativos → `{accessToken, refreshToken, user}` |
| POST | `/auth/refresh` | `{refreshToken}` → nuevo par (rotación con detección de reuso) |
| POST | `/auth/logout` | `{refreshToken}` → revoca |
| POST | `/auth/browser/{login,refresh,logout}` | Web: el refresh token va en cookie `HttpOnly` |
| GET | `/auth/.well-known/jwks.json` | claves públicas RS256 |
| GET | `/healthz` | estado del gateway |

### Catalog (lectura pública: `GET`/`HEAD` sin JWT)

| Método | Ruta | Descripción |
|---|---|---|
| GET | `/catalog/hero-slides` | slides del hero |
| GET | `/catalog/top-picks` | top picks |
| GET | `/catalog/trending` | tendencias |
| GET | `/catalog/top-manga` | top manga |
| GET | `/catalog/entries/{id}` | detalle de entry |
| GET | `/catalog/entries?ids=1,2` | varias entries (máx. 100); omite las desconocidas |
| GET | `/catalog/search?q=&kind=anime|manga` | búsqueda paginada |
| POST | `/catalog/entries` | crear un título (JWT de admin) → 201 |
| GET | `/catalog/entries/{id}/available` | `{numbers}`: episodios o capítulos con alguna fuente aprobada |
| PUT | `/catalog/entries/{id}` | reemplazar un título (JWT de admin); `kind` no cambia |

Cuerpo: `{kind, slug, title, description, year, rating, episodes|chapters, color, isNew, relatedId, genres}`.
Episodios y capítulos son un número. Errores: 403 sin rol admin, 409 `slug` repetido, 422 campo inválido.

Forma de una entry: `{id, kind, slug, title, description, year, rating, color, isNew, relatedId, genres}`
más `episodes` (anime) o `chapters` (manga); `rating` es numérico.

### Activity (requiere JWT)

| Método | Ruta | Descripción |
|---|---|---|
| GET | `/me/profile` | `{id, username, handle, email}` del token (lo responde el gateway) |
| GET | `/me/lists/anime` / `/me/lists/manga` | `[{catalogId, status}]`; la web une con el catálogo |
| POST | `/me/lists` | crear/actualizar entrada |
| POST | `/me/progress` | actualizar progreso |
| DELETE | `/me/lists/{catalogId}` | quitar un título de la lista |
| GET | `/me/notifications` | `[{catalogId, kind, number, createdAt}]`: novedades aprobadas de tus títulos (máx. 50) |
| GET | `/me/continue-watching` | `[{catalogId, episode, progress, provider, updatedAt}]` |
| GET | `/me/activity/recent` / `history` | actividad reciente / historial |
| GET | `/me/profile/stats` / `genre-affinities` | stats de perfil |
| GET | `/me/achievements` | logros |
| GET/PUT | `/me/settings` | preferencias |

### Content (requiere JWT)

| Método | Ruta | Descripción |
|---|---|---|
| GET | `/sources/entry/{entryId}` | fuentes disponibles para un entry |
| GET | `/sources/media/{id}/stream` | dónde reproducir: playlist HLS o enlace externo |
| GET | `/sources/media/{id}/hls/{playlist}` | playlist con cada segmento firmado (JWT; admins también ven lo pendiente) |
| GET | `/sources/media/{id}/pages` | URLs firmadas de páginas manga |
| POST | `/providers` | crear proveedor (scans) |
| POST | `/provider/sources` | registrar source |
| POST | `/uploads` | iniciar upload |
| POST | `/uploads/{jobId}/complete` | completar upload |
| GET | `/uploads/{jobId}` | estado del upload |

Un capítulo se sube como `.zip` o `.cbz` con imágenes JPEG, PNG o WebP (máx. 500 páginas, 20 MB y 40 megapíxeles cada una). Las páginas se ordenan por nombre (`2` antes que `10`) y se convierten a WebP de hasta 1600 px de ancho.
| GET | `/admin/sources?review=pending_review` | cola de moderación (admin) |
| POST | `/admin/sources/{id}/approve` | aprobar (solo media terminada; nunca la propia) |
| POST | `/admin/sources/{id}/reject` | rechazar, con `reason` |
| POST | `/admin/sources/{id}/takedown` | retirar, con `reason` |

Rutas protegidas requieren header `Authorization: Bearer <accessToken>`.

## Roles

Nadie puede darse un rol desde la API. Un operador los asigna con la herramienta incluida en la imagen de Auth:

```bash
# el id del usuario
docker compose -f deploy/docker-compose.yml exec postgres psql -U mnglib -d auth -c "select id from users where email='tu@correo'"
# publisher o admin
docker compose -f deploy/docker-compose.yml exec auth /bin/roles grant --user-id <id> --role admin --operator-id <quién>
```

Una fuente solo la ven los usuarios si su media terminó de procesarse y un admin la aprobó. El panel está en `/admin/moderation`.

## Detalles de seguridad

- Passwords: argon2id (64MB, t=3, p=4).
- Access token: JWT RS256, 15 min. El gateway valida firma (JWKS desde auth, refresco cada 10 min) y expiración.
- Refresh tokens: opacos (32 bytes aleatorios), guardados hasheados (SHA-256), rotación en cada uso; reuso detectado → se revocan todas las sesiones del usuario.
- Media: buckets privados en MinIO/S3; solo URLs firmadas de corta vida.
- HTTPS termina en Caddy (HSTS). El gateway solo confía en `X-Forwarded-For` desde la IP fija de Caddy y pasa la IP real a Auth en `X-Client-IP`.
- CORS restringido al origen del frontend; rate limit por IP en el gateway (token bucket: ráfaga `RATE_LIMIT_BURST`=200, recarga `RATE_LIMIT_PER_SECOND`=10).
- Login: 10 fallos por cuenta y dirección, 100 por cuenta, cada 15 minutos.
- Subidas: máximo `MAX_UPLOAD_MB` (1024).

## Estructura

```
backend/
  gateway/                  # Go — routing, JWT (JWKS), CORS, rate limit
  services/
    auth/                   # Go — hexagonal: domain / app / infrastructure
    catalog/                # Rust (axum + sqlx) — hexagonal
    activity/               # Go — hexagonal
    content/                # Go — API + worker transcode (cmd/content, cmd/transcode-worker)
  deploy/                   # docker-compose + init scripts
  docs/                     # ARCHITECTURE.md
```

Cada servicio: `cmd/` + `internal/{domain,app,infrastructure}` + `migrations/`.
`app` contiene casos de uso y define los puertos (incluidos los repositorios);
`infrastructure` implementa esos puertos y contiene los adaptadores HTTP,
Postgres, NATS y storage. La regla de dependencias es
`infrastructure → app → domain`. Los servicios nunca se exponen al exterior;
solo el gateway publica puertos.
