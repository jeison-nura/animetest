# Spec: identity and publishing boundary

**Status:** approved for planning; implementation requires plan/task review.
**Module:** `identity` in `CAPABILITY_MAP.md`. Depends on `foundation`.
**Product target:** private web beta with owned/licensed sample media; the public
API must also support a future mobile client without requiring a Next.js BFF.

## Objective

Establish trustworthy admin and publisher identities. Only an
operator-provisioned publisher can create a provider and manage that
publisher's own sources and uploads; a platform admin can be provisioned
separately for the next module's review workflow. Refresh rotation, logout
and signing keys must remain secure across restarts and concurrent requests.
Enforce role and ownership rules inside the owning service's application
layer, not only at the gateway or in the browser.

This spec repairs the existing Auth refresh-reuse failure, Content
`StartUpload` build mismatch and publisher-authorization defects. It does
**not** implement admin review, approved-source visibility, HLS playback or
chapter-image processing; those belong to `moderation`, `anime-playback` and
`manga-reading`.

## Go and Rust architecture review

| Component | Current boundary | Decision for this increment |
|---|---|---|
| Go gateway | `cmd/gateway` plus edge-only `internal/{authmw,config,middleware,proxy}` | Keep the gateway exception: do not invent domain/app layers for a reverse proxy. Remove client-controlled identity headers before writing verified identity to requests forwarded to services. |
| Go Auth | `cmd/auth` wires `internal/app`, `internal/domain`, and `internal/adapters/{http,postgres,security}` | Keep `cmd/auth` as composition root. Put session/role policies in domain/app, database/crypto/HTTP in infrastructure. Keep repository interfaces in the application layer. |
| Go Content | `cmd/content` wires app, storage, NATS and Postgres; `cmd/transcode-worker` also performs processing | Keep both entry points. Fix app-level authorization first; extract worker logic only when the video-processing spec touches it. Do not move FFmpeg into domain. |
| Go Activity | `cmd/activity`, `internal/{domain,app,adapters}` | Preserve existing boundaries; progress and response DTO cleanup belong to `progress`, not this spec. |
| Rust Catalog | `src/main.rs` wires `src/{domain,app,adapters}`; repository trait lives in `app` | Rust `main.rs` is the composition root equivalent of Go `cmd/*/main.go`. Keep axum/sqlx outside domain/app. Limit Rust changes to `public-api` unless an integration test identifies a specific defect. |

Existing `adapters/` packages perform the infrastructure role. When a
specific package is changed for this module, move it to `infrastructure/` as
the repository convention requires, in its own focused change with import
updates; avoid a simultaneous mass rename of every service. Domain models in
Auth/Content/Activity currently include transport JSON tags (for example,
`auth/internal/domain/token.go` and `content/internal/domain/source.go`);
move response/request shapes to HTTP infrastructure when those contracts are
touched, without rewriting unrelated Activity/Catalog code.

```mermaid
flowchart TB
    Browser["Web browser"] --> Edge["TLS + Go gateway"]
    Mobile["Future mobile client"] --> Edge
    Edge --> AuthHTTP["Auth HTTP infrastructure"]
    Edge --> ContentHTTP["Content HTTP infrastructure"]
    AuthHTTP --> AuthApp["Auth application: session + role use cases"]
    ContentHTTP --> ContentApp["Content application: publisher ownership"]
    AuthApp --> AuthDomain["Auth domain: user, role, token rules"]
    ContentApp --> ContentDomain["Content domain: provider/source rules"]
    AuthPG["Auth Postgres infrastructure"] --> AuthApp
    ContentPG["Content Postgres infrastructure"] --> ContentApp
    AuthCmd["cmd/auth: wires concrete dependencies"] --> AuthHTTP
    AuthCmd --> AuthPG
    ContentCmd["cmd/content: wires concrete dependencies"] --> ContentHTTP
    ContentCmd --> ContentPG
```

Arrows from HTTP/DB infrastructure to application represent **source
dependencies**; requests flow inward and results flow outward. `cmd` knows
the concrete implementations solely to assemble and start the program.

## Commands and project structure

```text
From backend/gateway/, backend/services/auth/ and backend/services/content/:
  go test ./...
  go vet ./...
  go build ./...

From mnglib/ (for web session changes):
  pnpm lint
  pnpm typecheck
  pnpm test
  pnpm build

From backend/services/catalog/:
  cargo fmt --all -- --check
  cargo test --locked
  cargo clippy --locked -- -D warnings
```

Keep additive SQL migrations under each service's `migrations/`; do not edit
previously applied migrations. Keep auth/content ports in `internal/app`,
business invariants in `internal/domain`, transport/SQL/crypto in
`internal/infrastructure`, and only wiring/startup/shutdown in `cmd/`. The
Go gateway remains edge infrastructure rather than a DDD service. Rust
Catalog remains unchanged in this module, but must be retested before beta.

**Code style example:** application code depends on its own port, never a
concrete Postgres package:

```go
type UserRepository interface {
    GetByID(ctx context.Context, userID string) (*domain.User, error)
}
```

Go uses `gofmt`, wrapped errors and `context.Context`; Rust uses `cargo fmt`
and clippy. The example states the dependency direction, not a demand to
rename the existing port before its behavior is changed.

## Behavioral contract

### Members and publishers

- Registration creates a regular member. A public endpoint never grants an
  admin/publisher role; operator provisioning updates Auth's persistent role
  record through an authenticated, out-of-band operational procedure.
- A publisher may create or update only their own provider and sources,
  initiate and finish only their own upload jobs, and inspect only their own
  job state. Unapproved users and other publishers get a consistent denial;
  no signed upload URL is issued before authorization succeeds.
- Revoking admin or publisher permissions must prevent the next privileged
  action immediately, even if the caller still holds a valid access token.
  Content and moderation must recheck authoritative roles on privileged
  operations; roles embedded in a JWT alone are insufficient.
- Separate publisher write permissions from member read permissions:
  **provider ownership must not be the viewing rule**. The `moderation` spec
  owns actual viewer grants and requires sources to be approved, ready and
  non-taken-down before any signed-in member can read/watch. Existing as well
  as new stream/page grant paths must fail closed for unreviewed sources until
  moderation implements the approved-source policy; never replace the
  owner-only read check with unrestricted member access in isolation.
- The gateway derives identity from a verified access token, overwrites or
  strips incoming `X-User-*` headers, and passes trusted identity to internal
  services. Internal services are never publicly exposed and must still
  enforce role/resource policy. Document the network trust assumption.

### Sessions

- The reused refresh token revokes all active sessions for its user **in a
  committed transaction**; return the reuse error only after revocation is
  durable. Concurrent use of the same token cannot issue two live successors.
- Refresh token hashes remain server-side. Successful logout revokes the
  supplied refresh session; client-side deletion alone is not logout.
- Web refresh credentials use server-set `HttpOnly; Secure; SameSite` cookies
  and CSRF/origin protection. Development HTTP requires an explicit separate
  policy and may never silently enable insecure production cookies.
- The private-beta browser uses dedicated `/auth/browser/login`,
  `/auth/browser/refresh` and `/auth/browser/logout` routes; they never return
  the refresh credential in JSON. The existing JSON-token routes remain an
  explicit non-browser/future-mobile compatibility contract for now; the web
  client must stop calling them for refresh. Migrating or restricting those
  routes further is a separate reviewed API change.
- Beta web and API use separate hostnames within the same site (for example,
  `app.example.com` and `api.example.com`); use host-only cookies on the API
  host unless a wider cookie scope is justified. Lock down allowed origins
  and credentialed requests. Require the exact configured web `Origin` on
  every browser session-changing request, including login. An explicit
  localhost-only HTTP mode may use a distinct non-Secure host-only cookie;
  production continues to require HTTPS and `Secure` cookies.
- Preserve a client-independent auth contract for a future mobile app:
  short-lived bearer access token and rotating refresh credential held in
  OS-protected storage. This spec defines and tests the protocol; it does not
  build a mobile application.
- Load signing keys from deployment-managed, persistent secret material;
  gateway JWKS verification must survive Auth restart. Document key rotation
  and loss/recovery behavior before public launch.
- The beta mounts the current RS256 private key as a read-only PEM file and
  Auth refuses to start without it. During rotation, continue publishing
  previous **public** keys in JWKS until all access tokens they signed expire,
  plus gateway JWKS cache/refresh and clock-skew allowance; never publish old
  private keys. Remove previous public keys only after that overlap.

## Testing strategy

Write failing regression tests before each behavior fix. Test Auth
revocation/rotation against a real PostgreSQL transaction (mocks that only
record a method call do not prove a commit), two concurrent refreshes, and
logout. Test HTTP cookie flags and CSRF/origin checks. Test Content as two
users and an operator-provisioned publisher: provider creation, registration,
upload signing/completion/status, and cross-account denial. Test
gateway header spoofing before/after JWT verification. Include web browser
session/login/logout tests against the real gateway, not only mock mode.
Keep normal service unit tests fast; use a reproducible integration
environment for Postgres and private storage.

## Boundaries

- **Always:** preserve existing uncommitted changes; separate behavior fixes
  from package moves; derive permissions from verified server identity; keep
  secrets/refresh tokens out of logs; test role and resource ownership at the
  application boundary.
- **Ask first:** the role bootstrap/provisioning command and storage design,
  key distribution/rotation, cookie domain and local-HTTP policy, migration
  that changes existing data, or exposing any service directly.
- **Never:** accept client-declared publisher roles or `X-User-*` as proof of
  identity; grant media access merely because a user owns a provider; return
  a presigned PUT URL before authorization; weaken or skip failing tests.

## Success criteria

1. Go Auth, Content and gateway build, vet and unit tests pass. Content
   `StartUpload(ctx, userID, req)` matches the handler's contract; existing
   Content test fixtures no longer panic.
2. Reuse revocation survives rollback/error paths; concurrent rotation issues
   at most one successor; logout revokes an active session. Demonstrate with
   real database-backed tests.
3. An ordinary member cannot create a provider, register another publisher's
   source, or obtain a signed upload URL. An operator-provisioned publisher can do so
   only for an owned provider/source/job. Tests cover every protected use case.
4. Admin and publisher roles cannot be self-assigned through registration,
   login or source requests. Publisher ownership is established independently
   of viewer access. Existing stream/page grant endpoints must not grant
   access to unreviewed media; `moderation` will implement and test
   approved-source viewing.
5. Web login/refresh/logout works with protected cookies and without
   JavaScript-readable refresh credentials; gateway identity header spoofing
   is ineffective. Signing keys remain stable over restart.
6. Package moves do not invert dependencies: `domain` imports no
   HTTP/SQL/queue frameworks; `app` uses ports; `cmd` only composes. A real
   integration test and the recorded checks pass before this module is
   called complete.

## Decisions and remaining verification

1. The project owner approved restricted operator provisioning for the first
   admin/publisher accounts, not a public role-management API. Moderation
   will provide the admin's content-review UI/API.
2. Admin/publisher role revocation takes effect immediately on privileged
   operations; review the authoritative-role lookup contract in the plan.
3. Web and API will use different hostnames on the same site. Exact hostnames
   and HTTPS origin configuration must be supplied before beta deployment;
   never bake the illustrative `example.com` values into production code.
   The project owner approved distinct browser cookie routes and an explicit
   localhost-only insecure development mode; preserve the existing token-body
   routes as the non-browser contract for now.
4. Can the integration suite run against a managed PostgreSQL/Compose
   environment? This Windows shell currently has no Docker daemon and a
   broken MSVC linker path for Rust Catalog.
5. Key distribution was approved as read-only mounted PEM; rotation uses
   overlapping old public keys until token TTL plus JWKS/cache and skew
   allowance. Exact deployment mount paths remain configuration, not source.
