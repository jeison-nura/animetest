# Spec: foundation

**Status:** implemented locally; foundation verification and handoff approved
by the project owner.
**Module:** `foundation` in `CAPABILITY_MAP.md`.
**Delivery target:** the first small, independently verifiable increment toward
the private web beta. It does not deploy the application or create new product
behavior.

## Objective

Give the team a trustworthy, repeatable baseline for subsequent MVP work.
Repair independent verification blockers in the existing gateway limiter/tests
and frontend lint toolchain; record remaining service failures rather than
masking them. A new contributor must be able to tell which checks pass, which
are blocked by the local environment, and which represent product defects.

## Tech stack and commands

Keep the existing Next.js/React/TypeScript frontend, four independent Go
modules, Rust Catalog, pnpm lockfile and Docker Compose. Do not change framework
or API architecture in this module.

```text
From mnglib/:
  pnpm lint
  pnpm typecheck
  pnpm test
  pnpm build

From each of backend/gateway/, backend/services/auth/,
backend/services/activity/ and backend/services/content/:
  go test ./...
  go vet ./...

From backend/services/catalog/:
  cargo fmt --all -- --check
  cargo test --locked
  cargo clippy --locked -- -D warnings

From repository root:
  git diff --check
```

`backend/Makefile` currently makes `build` depend on `go mod tidy`; don't use
that mutating target as proof that a clean checkout builds. Run the Go
commands directly until a non-mutating build target is approved.

## Project structure and affected boundaries

- `mnglib/package.json`, `mnglib/pnpm-lock.yaml`, frontend lint configuration
  and adjacent tests: frontend toolchain and checks. `package-lock.json` is
  stale and must not become the install source of truth.
- `backend/gateway/internal/middleware/`: the existing limiter behavior and
  tests. This module fixes outdated test calls and the client-key bypass
  (source ports and untrusted forwarded headers); `identity` owns auth-specific
  rate limits and the broader session policy.
- `.github/workflows/`: application quality checks may be proposed after
  local commands are reproducible. The agent-environment workflow is separate.
- `specs/CAPABILITY_MAP.md` and this spec: baseline ownership. The other module
  specs will define fixes for Auth, Content and real media behavior.

## Code style

Keep existing package conventions and narrowly scoped patches. Go is formatted
with `gofmt`; TypeScript remains strict and uses the project's path aliases.
Use behavior-oriented test names such as
`TestRateLimit_UntrustedProxyUsesRemoteAddr`; do not silence errors with
`eslint-disable`, `@ts-ignore` or skipped tests. Do not add new dependencies
unless an existing compatible version cannot make the check work.

## Testing strategy

First reproduce the current failures. For the gateway fix, update test calls,
test reconnections with different source ports and spoofed forwarded headers,
and make assertions match the intended identity boundary: different client IPs
should not share a limit merely because they use one trusted proxy. Do not
weaken an assertion simply to get green. For the frontend lint compatibility
fix, verify the chosen
dependency versions against the committed pnpm lockfile and run lint,
typecheck, unit tests and build. Keep the four Go modules and Rust Catalog
visible as separate gates; report rather than hide unrelated Auth/Content
failures. On a host where the Rust linker or Docker daemon is unavailable,
verify those gates in CI or a suitable environment and state the limitation.

## Boundaries

- **Always:** preserve uncommitted user changes; use pnpm; keep the committed
  lockfile consistent with the selected dependencies; distinguish product
  failures from host-toolchain failures; add regression tests for behavior
  changed by any fix.
- **Ask first:** choosing a TypeScript major-version downgrade versus waiting
  for compatible lint tooling; adding or changing an application CI workflow;
  changing any authentication/authorization or CORS policy; approve the
  gateway client-IP limiter policy explicitly as part of this spec before code.
- **Never:** disable a failing test/lint rule to claim a green check; install
  dependencies with npm in this workspace; edit `package-lock.json` as the
  authoritative lockfile; declare the MVP production-ready on toolchain checks.

## Success criteria

1. The gateway test package compiles and `go test ./...` passes in the gateway
   module; reconnection/source-port changes and untrusted forwarded headers
   cannot bypass a per-client limiter. Distinct clients behind a trusted proxy
   are limited independently only when that proxy reliably overwrites the
   forwarded address.
2. `pnpm lint`, `pnpm typecheck`, `pnpm test` and `pnpm build` pass with one
   compatible, locked frontend dependency set.
3. The verification record reports the exact command and status for each Go
   module and Rust Catalog. Known Auth refresh-reuse failure and Content build
   and ownership issues stay **explicitly red** until the `identity` module
   fixes them; no test is skipped to make the baseline look green.
4. The verification commands are reproducible without silently modifying
   module manifests or replacing the pnpm lockfile. Any proposed CI job has
   the same commands and fails on a broken application rather than passing
   solely because the agent pack validates.

## Decisions recorded

1. The project owner approved a temporary TypeScript 6 pin after confirming
   the installed lint stack cannot run with TypeScript 7; ESLint 9 also avoids
   peer-version conflicts. Reconsider TypeScript 7 when supported by lint.
2. Application CI is deferred to `launch-readiness`; the failing Auth/Content
   suites remain explicit release blockers, not silently excluded checks.
3. The project owner approved fixing the source errors revealed by working
   lint and patching the Next.js 16.4.4 moderate advisory.
