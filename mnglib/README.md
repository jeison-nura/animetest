# MngLib — Frontend

Aplicación web de anime y manga construida con Next.js (App Router), React, TypeScript y Tailwind CSS 4.

## Requisitos

- Node.js compatible con las versiones fijadas en `package.json`
- pnpm (`pnpm-lock.yaml` es el lockfile principal; no usar npm install)

## Puesta en marcha

```bash
pnpm install --frozen-lockfile
cp .env.example .env.local
pnpm dev
```

Abre `http://localhost:3000`.

### Variables de entorno

```bash
# Vacío → modo mock (datos de ejemplo, no requiere backend)
NEXT_PUBLIC_API_URL=

# Apuntando al gateway backend → API real (con HTTPS: https://api.mnglib.localhost,
# que compose ya compila en la imagen de la web)
NEXT_PUBLIC_API_URL=http://localhost:8080
```

Ver `.env.example` y `.env.local.example`.

## Scripts

```bash
pnpm dev           # servidor de desarrollo
pnpm build         # build de producción
pnpm start         # servir build de producción
pnpm lint          # ESLint
pnpm typecheck     # TypeScript
```

## Estructura

```
src/
  app/            # Rutas (App Router): home, search, profile, my-list, read, watch, login
  entities/       # Modelos y APIs de dominio: catalog, user
  features/       # Casos de uso: auth, episode-interactions
  widgets/        # Bloques grandes de UI: hero-carousel, video-player, manga-reader, side-nav
  shared/         # UI base, config, helpers, cliente HTTP
```

## Conexión con el backend

- `src/shared/api/http-client.ts` gestiona fetch al gateway, tokens y refresh.
- `src/entities/catalog/api/catalog-api.ts` y `src/entities/user/api/user-api.ts` consumen `/catalog/*` y `/me/*`.
- `src/features/auth/api/auth-api.ts` consume `/auth/login` y `/auth/logout`.
- Con `NEXT_PUBLIC_API_URL` vacío, todo corre con mocks (`isMockMode()`).

## Rutas principales

| Ruta | Descripción |
|---|---|
| `/home` | Home con hero carousel, tendencias, top picks |
| `/search` | Búsqueda de anime y manga |
| `/my-list` | Listas personales del usuario |
| `/favourites` | Favoritos |
| `/profile` | Perfil, stats, actividad, ajustes |
| `/watch/:id` | Player de anime |
| `/read/:id` | Lector de manga |
| `/login` | Autenticación |
