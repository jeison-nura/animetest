# MngLib

Plataforma de anime y manga construida como monorepo: frontend **Next.js** y backend de **microservicios** (Go + Rust) detrás de un API Gateway.

## Estructura

```
animetest/
  backend/    # Gateway (Go) + servicios: auth, catalog, content, activity
  mnglib/     # Frontend Next.js (App Router)
```

## Stack

### Frontend (`mnglib/`)

- Next.js (App Router) + React
- TypeScript + Tailwind CSS 4
- ShadCN UI + Lucide

### Backend (`backend/`)

- **Gateway** (Go): punto único de entrada, valida JWT, rate limit, CORS.
- **Auth** (Go): registro, login, refresh tokens rotativos, logout.
- **Catalog** (Rust/axum): anime, manga, búsqueda, listados, hero slides.
- **Content** (Go): proveedores/scans, uploads, streaming HLS y páginas de manga (+ worker de transcodificación).
- **Activity** (Go): listas personales, progreso, historial y perfil.
- Infraestructura local: PostgreSQL, NATS y MinIO vía Docker Compose.

Ver `backend/docs/ARCHITECTURE.md` para la arquitectura completa.

## Desarrollo

### Backend

```bash
cd backend
# la primera vez: crear deploy/.env como explica backend/README.md
make up      # levanta postgres + nats + minio + todos los servicios + gateway
make smoke   # health + register + login de prueba
```

Web en `https://app.mnglib.localhost` y API en `https://api.mnglib.localhost` (ver HTTPS en `backend/README.md`).

### Frontend

```bash
cd mnglib
cp .env.example .env.local     # dejar vacío = modo mock; apuntar a gateway para API real
pnpm install --frozen-lockfile
pnpm dev
```

Disponible en `http://localhost:3000`.

## Estado actual

- Frontend con vistas de home, búsqueda, perfil, my list, favoritos, notificaciones, login, player y manga reader.
- Funciona con datos mock o contra el gateway real.
- Backend: Auth, Catalog, Activity y Content desplegados vía compose; Content incluye worker de transcodificación.
- Streaming/páginas vía URLs firmadas contra MinIO (compatible S3).

## Documentación

- Visión del producto, estado real y hoja de ruta: `PLATFORM_ROADMAP.md`
- Especificaciones pequeñas del MVP: `specs/README.md`
- Arquitectura: `backend/docs/ARCHITECTURE.md`
- Frontend: `mnglib/README.md`
- Backend: `backend/README.md`

## Licencia

Proyecto privado — ver licencia en el repositorio.
