# Tareas: producción

**Plan:** `tasks/plan.md`. Cada arreglo de bug empieza con un test que falla.
El número entre corchetes es el hallazgo de la auditoría del 2026-12-13.

## Fase 0 — Guardar el trabajo

- [x] **0.1 Commit del trabajo pendiente** [1]
  Crear una rama y hacer commit, por grupos lógicos, de los 71 archivos
  modificados y las carpetas sin seguimiento (`infrastructure/`, tests, roles,
  `specs/`, `.agents/`, `.opencode/`).
  *Hecho cuando:* `git status` está limpio y la rama está subida.

## Fase 1 — Que funcione de punta a punta

- [x] **1.1 Arreglar la transcodificación** [2]
  `content/cmd/transcode-worker/main.go`: usar `%v` en
  `-hls_segment_filename` y en la playlist (`stream_%v.m3u8`), con la clave de
  la playlist acorde en `app/types.go`. Escalar manteniendo la proporción
  (`scale=-2:1080`) y aceptar videos sin audio (mapa `a:0?` o una sola
  variante sin audio).
  *Hecho cuando:* un test de integración con un video lavfi de 5 s genera
  `master.m3u8` y segmentos para ambas variantes, con y sin audio.

- [x] **1.2 Dirección pública para enlaces firmados** [8]
  Añadir `STORAGE_PUBLIC_ENDPOINT` a content y worker; firmar los PUT/GET con
  un cliente S3 que use esa dirección.
  *Hecho cuando:* desde el host, un `curl -T` al `uploadUrl` devuelto por
  `POST /uploads` sube el archivo.

- [x] **1.3 Contrato API único entre web y backend** [3]
  Definir las formas en `backend/README.md`. Catalog: `episodes`/`chapters` en
  vez de `episodeCount`/`chapterCount`, `rating` numérico. Activity: listas y
  "continuar viendo" con los campos que la web necesita (o mapeo en
  `features/*/api`). Quitar o implementar `/me/profile` (usar los claims del
  token) y `/episodes/{id}/comments` (fuera de alcance → dejar en mock).
  Actualizar los mocks.
  *Hecho cuando:* hay un test por endpoint que valida el JSON real contra el
  tipo de la web, y home, perfil y mi lista cargan contra el gateway.

- [x] **1.4 Watch/read cargan datos en el cliente** [4]
  `mnglib/src/app/watch/[id]/page.tsx` y `read/[id]/page.tsx`: mover la carga
  a una vista cliente con `useAsyncData`; la página solo pasa el `id`.
  *Hecho cuando:* ambas páginas renderizan con sesión iniciada contra el
  backend real, y el E2E en modo mock sigue pasando.

- [x] **1.5 Ajustes por defecto para usuarios nuevos** [6]
  `activity/internal/infrastructure/postgres/repo.go` `Settings`: si no hay
  fila, devolver valores por defecto en vez de error.
  *Hecho cuando:* un test de repo con usuario sin fila obtiene 200 y valores
  por defecto.

**Checkpoint 1:** `make up`, registro, login y navegación completa sin errores
en consola ni 4xx/5xx inesperados.
Verificado: stack completo, subida y transcodificación de punta a punta y recorrido en navegador.
Los 401 al recargar son esperados (el token solo vive en memoria y se renueva).

## Fase 2 — Seguridad

- [x] **2.1 Cerrar la infraestructura** [7]
  `docker-compose.yml`: quitar `ports:` de Postgres, NATS y MinIO (o atarlos a
  `127.0.0.1`); claves por variable obligatoria (`${VAR:?}`); NATS con
  usuario/clave; quitar los valores por defecto con credenciales de
  `config.go` de cada servicio y del worker.
  *Hecho cuando:* `make up` sin variables falla con un mensaje claro y ningún
  servicio interno escucha en `0.0.0.0`.

- [x] **2.2 Límite de tamaño en subidas** [9]
  En `CompleteUpload`, hacer `HeadObject` y rechazar si supera
  `MAX_UPLOAD_MB` antes de encolar. El worker vuelve a comprobarlo antes de
  descargar.
  *Hecho cuando:* un test con un objeto mayor que el límite devuelve 422 y no
  publica en NATS.

- [x] **2.3 Proteger el login** [10]
  Auth: semáforo que limite las verificaciones argon2 simultáneas y un límite
  de intentos por email (ventana deslizante en memoria o en Postgres).
  *Hecho cuando:* tests demuestran que el intento N+1 devuelve 429 y que más
  de K verificaciones concurrentes esperan.

- [x] **2.4 Validación en el servidor** [11]
  - Registro: formato de email y usuario (`^[a-zA-Z0-9_]{3,24}$`), contraseña
    de 8 a 128 caracteres.
  - Activity: `kind` y `status` contra la lista permitida → 422.
  - Content: `kind` de proveedor solo `scan`/`external` para publicadores;
    `format` y `kind` de fuente validados; `externalUrl` solo `https://`.
  - Usar `DisallowUnknownFields` y `MaxBytesReader` en todos los handlers.
  *Hecho cuando:* tests de tabla cubren cada entrada inválida con 422.

- [x] **2.5 Separar "no encontrado" de "error interno" en Auth** [13]
  `auth/internal/app/service.go` `Refresh` y `Logout`: solo
  `ErrInvalidRefresh` borra la cookie; los errores de base de datos devuelven
  503 y no fingen éxito.
  *Hecho cuando:* tests con repositorio que falla devuelven 503 y no borran la
  cookie.

**Fase 2 verificada:** tests de Go, Rust y web en verde; en el stack real: registro
inválido 422, intento 11 de login 429, base de datos caída 503 sin borrar la cookie.
Pendiente: recorrido en navegador.

## Fase 3 — Robustez

- [x] **3.1 Refresh coordinado entre pestañas** [5]
  `mnglib/src/shared/api/http-client.ts`: envolver el refresh en
  `navigator.locks.request("mnglib-refresh", …)`; dentro del lock, si otra
  pestaña ya renovó, reutilizar el resultado (por ejemplo vía
  `BroadcastChannel`).
  *Hecho cuando:* un test simula dos refrescos simultáneos y solo sale una
  petición; un E2E con dos pestañas no cierra la sesión.

- [x] **3.2 Ciclo de vida del worker** [12]
  `InProgress()` periódico mientras FFmpeg corre; al recibir la señal de
  parada, `Nak` en vez de marcar fallido; `SetState` solo avanza
  (`WHERE state IN (...)` previos).
  *Hecho cuando:* tests demuestran que un trabajo de más de `AckWait` no se
  duplica y que `uploaded` no pisa a `completed`.

- [x] **3.3 Reintento rápido de JWKS** [14]
  `gateway/internal/authmw/keys.go`: reintentar con backoff si falla la carga
  inicial, y refrescar ante un `kid` desconocido (como mucho una vez cada
  30 s).
  *Hecho cuando:* tests con un servidor JWKS que falla al principio y con
  rotación de clave validan tokens en segundos.

**Fase 3 verificada:** tests en verde; en el stack real, el worker detenido a mitad
devolvió el trabajo y lo completó al arrancar, y dos pestañas recargando a la vez
conservaron la sesión. Se corrigió además el 429 sin cabeceras CORS.
Pendiente de decidir: el límite de 120 peticiones por minuto es bajo (RATE_LIMIT_RPM).

## Fase 4 — Plataforma

- [ ] **4.1 CI de la aplicación** [15]
  Workflow con: `go vet` + `go test` por módulo, `cargo test` + `clippy` para
  Catalog, `pnpm check` + `pnpm build` para la web. Acciones fijadas por SHA.
  En `main.yml`: quitar `@everyone` y el insulto, fijar la acción por SHA.
  *Hecho cuando:* un PR muestra todos los checks en verde y uno roto en rojo.

- [x] **4.2 Arranque reproducible** [16]
  - `backend/.env.example` con todas las variables obligatorias y cómo generar
    la clave RSA.
  - Corregir `mnglib/.env.example` (sin `/api/v1`).
  - Borrar `mnglib/package-lock.json`; añadir `packageManager` a
    `package.json`.
  - Dockerfiles: quitar `go mod tidy` y `|| true`; versiones de Go alineadas
    con `go.mod`; imágenes `minio`/`mc` con versión fija.
  - Actualizar `README.md` y `backend/README.md`.
  *Hecho cuando:* desde un clon limpio, siguiendo solo el README,
  `make up && make smoke` funciona.

- [x] **4.3 Limpieza de código** [17]
  - Activity: borrar los casos de uso que solo reenvían; handlers llaman al
    repo directamente.
  - Catalog: una sola conexión (SeaORM con `sea-orm-migration`, o sqlx para
    ambos).
  - Borrar `writeNotDeployed`, `EnsureDependencies`, `ObjectStorage`,
    `Config.InternalSlug`/`ExternalDomain` sin uso.
  - Decidir el login antiguo (ver plan) y borrarlo si no hace falta.
  - Actualizar `AGENTS.md` (ya no hay `adapters/`).
  *Hecho cuando:* todos los tests siguen en verde y `grep` no encuentra
  referencias a lo borrado.

**4.1:** workflow escrito, validado con actionlint y ensayado en Linux. Falta verlo
en un PR real en GitHub para marcarla.

**Verificación final:** Go (con -race e integración), Rust, web y E2E en verde; clon
limpio con `make up && make smoke`; recorrido en navegador y cierre de sesión contra
el stack real.

**Checkpoint final:** verificación global de `tasks/plan.md` en verde.
