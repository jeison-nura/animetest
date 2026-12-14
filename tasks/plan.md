# Plan: dejar MngLib lista para producción

**Estado:** propuesto, sin empezar. **Origen:** auditoría del 2026-12-13
(seguridad, estructura y preparación para producción). **Tareas:** `tasks/todo.md`.

Sustituye a los planes anteriores (foundation, identity y gorm). Lo que seguía
abierto en ellos está hecho o entra aquí.

## Objetivo

Que la web funcione contra el backend real, que la infraestructura sea segura
para exponerla y que cada cambio pase por CI. Esto no incluye funciones de
producto nuevas (ver "Fuera de alcance").

## Orden y motivo

| Fase | Qué | Por qué en este orden |
|---|---|---|
| 0 | Guardar el trabajo en git | Hay 71 archivos sin commit y carpetas sin seguimiento. Sin esto, todo lo demás corre riesgo. |
| 1 | Que funcione de punta a punta | Hoy ningún video se procesa y la web solo funciona en modo mock. |
| 2 | Seguridad | Abre la infraestructura y el login a abusos en cuanto se despliega. |
| 3 | Robustez | Sesiones, worker y gateway fallan ante concurrencia o reinicios. |
| 4 | Plataforma | CI, arranque reproducible y limpieza para que los cambios sean baratos. |

Las fases 2 y 3 pueden ir en paralelo una vez cerrada la 1. La tarea 4.1 (CI)
puede adelantarse en cualquier momento; cuanto antes, mejor.

## Decisiones

- **Contrato API:** la forma de los datos la define el backend. La web se
  adapta en `features/*/api` (mapeo de DTO), no en los componentes.
  `rating` sale como número (`serde-float` o `float` en Catalog).
- **Páginas watch/read:** los datos se cargan en el cliente con `useAsyncData`,
  como en `home`. El token sigue solo en memoria; no se mueve a cookies
  legibles por JS.
- **Refresh en varias pestañas:** se serializa con `navigator.locks` en el
  cliente. El backend mantiene la detección de reutilización tal cual.
- **Login con token en el cuerpo (`/auth/login`, `/auth/refresh`, `/auth/logout`):**
  se mantiene (decidido): la plataforma será multiplataforma y es la API de los
  clientes nativos. La web usa las rutas `/auth/browser/*`.
- **Sin dependencias nuevas** salvo un limitador si `x/time/rate` no basta.

## Riesgos

- Cambiar el contrato API rompe los mocks. Se actualizan en la misma tarea.
- Atar puertos de compose a `127.0.0.1` cambia el flujo local; documentarlo.
- Los tests de Rust no compilan en Windows (`link.exe` de Git Bash ensombrece
  al de MSVC). Ejecutarlos en Docker o en CI.

## Fuera de alcance (producto, no fallos)

Reproductor HLS real y lector con imágenes reales, moderación y panel de
administración, escritura de estadísticas, logros y actividad, comentarios y
valoraciones, despliegue con HTTPS, copias de seguridad y monitorización.
Necesitan su propia spec en `specs/`.

## Verificación global

- `go vet ./... && go test ./...` en gateway, auth, activity y content.
- `cargo test` de Catalog (en Docker o CI).
- `pnpm check` y `pnpm test:e2e` en `mnglib/`.
- `make up` + `make smoke` + recorrido en navegador contra el gateway real:
  registro, login, home, perfil, mi lista, watch/read, logout.
