# AGENTS.md

Guidance for AI coding agents working in this repository. Read this before
planning or editing. It applies to the whole monorepo.

## Project overview

MngLib is an anime and manga platform built as a monorepo: a Next.js frontend
and a Go/Rust microservice backend behind a single API gateway.

```
animetest/
  mnglib/     # Next.js frontend (App Router)
  backend/    # API gateway + microservices + local infrastructure
  .agents/    # Agent skills and shared reference checklists
  .opencode/  # OpenCode commands, agents, and docs
```

| Area | Stack | Location |
|---|---|---|
| Frontend | Next.js 16 (App Router), React 19, TypeScript 6, Tailwind CSS 4, shadcn/ui, Lucide | `mnglib/` |
| Gateway | Go 1.24 | `backend/gateway/` |
| Auth | Go | `backend/services/auth/` |
| Catalog | Rust (axum + sqlx) | `backend/services/catalog/` |
| Activity | Go | `backend/services/activity/` |
| Content + transcoder | Go + NATS worker | `backend/services/content/` |
| Local infrastructure | PostgreSQL 17, NATS 2.11, MinIO (S3-compatible) | `backend/deploy/docker-compose.yml` |

**Runtime ports.** Caddy (`backend/deploy/Caddyfile`) is the only public
listener, on `80`/`443`: `app.`, `api.` and `media.<DOMAIN>`. Gateway `8080` is
bound to `127.0.0.1`. Internal services: auth `8081`, catalog `8082`, activity `8083`, content `8084`.
Infrastructure: Postgres `5432`, NATS `4222` (monitor `8222`), MinIO `9000`
(console `9001`).

**Mock mode.** With `NEXT_PUBLIC_API_URL` empty, the frontend serves mock data
and needs no backend. Point it at `http://localhost:8080` to use the real API.

**Source of truth.** `backend/docs/ARCHITECTURE.md`, `backend/README.md`, and
`mnglib/README.md` describe the current implementation. This file defines the
conventions new code must follow. Where they diverge, follow this file and flag
the drift instead of copying the old layout.

## Architecture

### Backend — DDD + hexagonal

Each Go service (auth, activity, content) is an independent module:

```
backend/services/<service>/
  cmd/<service>/main.go      # composition root: wire infrastructure to app
  internal/
    domain/                  # entities, value objects, domain errors, ports
    app/                     # use cases (application services)
    infrastructure/          # HTTP handlers, Postgres repos, NATS, storage, config
  migrations/                # SQL migrations (additive)
```

- Dependency rule: `infrastructure` → `app` → `domain`. Inner layers never
  import outer ones, and `domain` stays framework-free.
- Ports are interfaces owned by the inner layer that needs them; adapters
  implement them under `infrastructure`.
- `domain` enforces invariants and contains no SQL, HTTP, transport JSON tags, or
  NATS code. `app` orchestrates use cases and transactions. `infrastructure`
  only translates between the outside world and the inner layers.
- `main.go` is the only place that constructs concrete implementations.
- The Rust catalog mirrors the same layers: `src/domain`, `src/app`,
  `src/infrastructure`, with `main.rs` as the composition root.
- The gateway is the exception: it is an edge proxy, not a domain service, so it
  keeps `internal/{authmw,config,middleware,proxy}`.

Add a use case to `app` only when it holds logic; a handler may call the
repository port directly for a plain read or write.

### Frontend — feature-based

```
mnglib/src/
  app/                      # routes only: layouts, metadata, composition
  features/
    <feature>/
      api/                  # HTTP calls and DTO mapping
      model/                # types, state, hooks, business rules
      ui/                   # components owned by the feature
      lib/                  # feature-specific helpers
      index.ts              # public surface of the feature
  shared/                   # cross-feature: ui primitives, api client, config, lib
```

- A feature is the unit of change: keep its `api`, `model`, `ui`, and `lib`
  together instead of spreading them across technical folders.
- Routes in `app/` are thin: they compose features and hold no business logic.
- Features do not import another feature's internals. Compose them in `app/` or
  through the other feature's public `index.ts`.
- `shared/` is the lowest layer and never imports from `features/` or `app/`.
- HTTP access and DTO mapping belong in `features/<feature>/api`; reusable
  primitives in `shared/ui`; global config in `shared/config`.

_Current state:_ `src/entities/` and `src/widgets/` are the legacy FSD layout.
New code goes under `src/features/<feature>/`. When you touch a file in
`entities/` or `widgets/`, migrate it into the owning feature (or `shared/` if
it is genuinely cross-feature); do not add new slices there.

## Build and test commands

Use **pnpm** for the frontend. `pnpm-workspace.yaml` carries security overrides;
`package-lock.json` is stale and must not be regenerated with npm.

### Frontend (run from `mnglib/`)

```bash
pnpm install              # install dependencies
pnpm dev                  # dev server at http://localhost:3000
pnpm build                # production build
pnpm start                # serve the production build
pnpm lint                 # ESLint
pnpm typecheck            # tsc --noEmit
pnpm test                 # Vitest (unit/component), single run
pnpm test:watch           # Vitest in watch mode
pnpm test:e2e             # Playwright E2E (starts the dev server)
pnpm check                # lint + typecheck + unit tests
```

First-time E2E setup: `pnpm exec playwright install chromium`.

### Backend (run from `backend/`)

```bash
make up                   # build and start postgres, nats, minio, all services, gateway
make down                 # stop everything
make logs                 # follow logs
make tidy                 # go mod tidy for gateway, auth, content, activity
make build                # tidy + go build for gateway, auth, content, activity
make smoke                # health + register + login against :8080
```

`make build` does not build the Rust catalog. Build it separately:

```bash
cd services/catalog && cargo build
```

### Tests

```bash
# Go: run from each module directory (gateway, services/auth, services/activity, services/content)
go test ./...

# Rust catalog
cd backend/services/catalog && cargo test
```

Requirements: Docker + Compose, Go 1.24+, Rust 1.80+, Node.js 18+, pnpm.

**CI reality check:** `.github/workflows/main.yml` only sends Discord
notifications; it does not run application lint, tests, or builds.
`.github/workflows/agent-environment.yml` validates the agent pack and its
focused tests only. Run application checks locally before claiming code work is
done.

## Code style guidelines

### Frontend (`mnglib/`)

- TypeScript is `strict`. Do not introduce `any`; prefer `unknown` plus
  narrowing at boundaries.
- Type-only imports are enforced by ESLint:
  `import type { Foo } from "..."` (inline style allowed).
- Import through path aliases, never long relative chains: `@/*`, `@app/*`,
  `@features/*`, `@shared/*`. The legacy `@entities/*` and `@widgets/*` aliases
  exist only until those slices are migrated.
- Organize by feature, not by technical layer (see Architecture). A feature owns
  its `api`, `model`, `ui`, and `lib`; import it through its public `index.ts`,
  never from its internal files.
- Cross-feature composition happens in `app/` routes or through a feature's
  public `index.ts`. `shared/` never imports from `features/` or `app/`.
- Components are function components with named exports. Add `"use client"`
  only when the file needs hooks, browser APIs, or event handlers.
- Style with Tailwind utility classes and the `cn()` helper. No inline styles.
  Use the design tokens defined in `src/app/globals.css`.
- Reusable primitives live in `src/shared/ui`; variants use `class-variance-authority`.
- Naming: files and directories kebab-case, components PascalCase, hooks
  `use*`, types PascalCase.
- Write identifiers, comments, and commit messages in English. User-facing copy
  may be English or Spanish, but stay consistent within a screen.

### Backend

- Go services follow DDD + hexagonal: `cmd/` + `internal/{domain,app,infrastructure}`
  plus `migrations/`. Dependencies point inward (`infrastructure` → `app` →
  `domain`); `domain` imports no framework or transport packages.
- Define ports (repository/gateway interfaces) in the inner layer that uses them
  and implement them under `infrastructure`. Business invariants live in
  `domain`, use cases in `app`, and HTTP/Postgres/NATS/storage details in
  `infrastructure`.
- Run `gofmt` and `go vet ./...`. Wrap errors with context (`fmt.Errorf("...: %w", err)`).
  Propagate `context.Context` through every layer.
- Rust catalog mirrors the same layers: `src/domain`, `src/app`,
  `src/infrastructure`. Keep axum handlers
  thin, put logic in `app`/`domain`, and use parameterized `sqlx` queries. Run
  `cargo fmt` and `cargo clippy -- -D warnings`.
- The gateway is an edge proxy: keep its `internal/{authmw,config,middleware,proxy}`
  layout and do not force domain/app layers onto it.
- Services never listen publicly; only the Caddy edge is published. Do not add
  `ports:` to internal services in `docker-compose.yml`.
- Database migrations are additive. Do not edit an applied migration; add a new one.

## Testing instructions

- Follow TDD for logic, bug fixes, and behavior changes: write a failing test
  first, then the minimum code to pass, then refactor.
- For a bug, reproduce it with a failing test before fixing it (Prove-It
  pattern). A fix without a reproducing test is not done.
- Frontend unit/component tests use Vitest + React Testing Library (jsdom).
  Colocate them next to the source as `*.test.ts` / `*.test.tsx` and import from
  `vitest`. Query by role, label, or text — not by `data-testid` unless nothing
  else is stable.
- Frontend E2E tests live in `mnglib/e2e/*.spec.ts` and run with Playwright in
  Chromium. They run in mock mode by default; set `E2E_BASE_URL` to target an
  already-running server.
- Backend tests are standard Go `_test.go` files. Prefer table-driven tests and
  `httptest` for handlers. Each service is its own module: run `go test ./...`
  inside it.
- Add or update tests with every behavior change. Do not delete, skip, or
  weaken a test to reach green.

**Definition of done:** the relevant test suite passes, `pnpm typecheck` and
`pnpm test` pass for frontend changes, the build succeeds, and the change was
verified at runtime (not just by reading the code). See Known issues for the
current lint status.

## Security considerations

- Never commit secrets or real credentials. Only `.env.example` /
  `.env.local.example` belong in git; `.env*.local` is ignored.
- The `mnglib` / `mnglib_dev` credentials in `docker-compose.yml` are local
  development defaults. Never reuse them in staging or production.
- Auth is security-sensitive: argon2id password hashing; RS256 access tokens
  with a 15-minute lifetime; opaque refresh tokens stored as SHA-256 hashes,
  rotated on every use, with reuse revoking all sessions for the user.
- The gateway is the trust boundary: JWT validation via JWKS, rate limiting, and
  restricted CORS. Internal services assume the gateway already authenticated
  the caller — never expose them directly.
- Validate and sanitize all external input at the boundary. Use parameterized
  SQL only (`sqlx` placeholders / Go driver args); never interpolate SQL.
- Media lives in private MinIO/S3 buckets and is served through short-lived
  signed URLs. Do not make buckets public or cache signed URLs.
- Never log access tokens, refresh tokens, passwords, or PII. Error responses
  to clients must not leak stack traces or internal details.
- Treat dependency changes as security changes. The `pnpm` overrides in
  `pnpm-workspace.yaml` pin patched versions; do not remove or loosen them
  without verifying the advisory.
- Get explicit sign-off before changing auth, permissions, destructive
  migrations, deletions, or anything not reversible with `git revert`.

## Agent orchestration

Three composable layers. Do not confuse them:

| Layer | What it is | Location | Role |
|---|---|---|---|
| **Skill** | A workflow with ordered steps and exit criteria | `.agents/skills/<id>/SKILL.md` | The *how* |
| **Agent** | A role with a perspective and output format | `.opencode/agents/*.md` | The *who* |
| **Command** | A user-facing entry point | `.opencode/commands/*.md` | The *when* |

Agents come in two tiers:

- **Coordinators** (`mode: primary`) — own a pipeline, spawn specialists, merge
  their reports. `dev-coordinator` (`/dev`) and `release-coordinator`
  (`/release`).
- **Specialists** (`mode: all`) — one perspective, one report.
  `code-reviewer`, `security-auditor`, `test-engineer`,
  `web-performance-auditor`.

A coordinator may spawn specialists **one level deep**. A specialist never
spawns another agent. OpenCode enforces this by default:
`experimental.subagent_depth` is `1`, so only a primary agent can fan out.
`.opencode/opencode.json` also denies subagent access to built-in `build` and
`plan`; the two coordinators have explicit, separate specialist allowlists.

Shared checklists live in `.agents/references/` (definition of done, security,
performance, accessibility, observability, testing, orchestration patterns).
Skills are only advertised when the session runs from this directory.

### Core rules

1. Check for an applicable skill before starting work; if one matches, load its
   `SKILL.md` with the `skill` tool and follow it in order.
2. Skills are workflows, not suggestions. Do not skip their verification steps.
3. Coordinators are the only agents allowed to spawn agents, and only one level
   deep. Specialists never call other agents; an agent may invoke skills.
4. If no skill applies, say so and proceed with the normal workflow. Do not force
   a skill onto a trivial task.
5. Do not silently lower the quality bar. If a check blocks you, report it
   instead of adding `@ts-ignore`, `eslint-disable`, skipped tests, or lowering a
   threshold.

### Intent → skill mapping

| Intent | Skills |
|---|---|
| New feature or project | `spec-driven-development` → `planning-and-task-breakdown` → `incremental-implementation` + `test-driven-development` |
| Bug or unexpected behavior | `debugging-and-error-recovery` → `test-driven-development` |
| Code review | `code-review-and-quality` |
| Refactor or simplification | `code-simplification` |
| API or module boundary | `api-and-interface-design` |
| UI work | `frontend-ui-engineering` |
| High-stakes or unfamiliar code | `doubt-driven-development` |
| Logs, metrics, traces, alerts | `observability-and-instrumentation` |
| Deploy or launch | `shipping-and-launch` |
| Browser runtime, DOM, console, network, or accessibility verification | `browser-testing-with-devtools` |
| CI pipeline, automated quality gates, or deployment automation | `ci-cd-and-automation` |
| No written quality bar or a check/threshold needs enforcement | `constraint-driven-development` |
| Session setup, stale instructions, or agent context quality | `context-engineering` |
| Replacing or retiring an API, system, dependency, or feature | `deprecation-and-migration` |
| Architecture decision, onboarding, README, or API documentation | `documentation-and-adrs` |
| Branches, commits, pull requests, releases, or versioning | `git-workflow-and-versioning` |
| Refining an early idea or exploring product directions | `idea-refine` |
| The request is underspecified and intent or success criteria are unclear | `interview-me` |
| Measured performance requirement, regression, or slow path | `performance-optimization` |
| Authentication, authorization, untrusted input, secrets, or personal data | `security-and-hardening` |
| Framework/library-specific API or setup decision | `source-driven-development` |
| Starting a session or choosing which skill applies | `using-agent-skills` |

### Execution model

1. Identify the task type and whether a skill applies.
2. Load the skill and follow its process; load referenced checklists when the
   skill points to them.
3. Do not implement until the skill's required gates (spec, plan, failing test)
   are satisfied.
4. Finish only with evidence: passing tests, build output, or runtime data.

### Anti-rationalization

These thoughts are not valid reasons to skip a skill:

- "This is too small for a skill."
- "I can just quickly implement it."
- "I'll gather context first and decide later."
- "I'll add tests after it works."
- "I'll clean it up in a follow-up."

If the task is genuinely trivial, state why no skill applies and proceed.

### Commands and agents

Capabilities: `/spec`, `/plan`, `/build`, `/test`, `/review`, `/constraints`,
`/code-simplify`, `/dev`, `/release`, `/ship`, `/webperf`, `/validate-env`.

Two pipelines, one compatibility alias:

- `/dev` runs `dev-coordinator` (define → plan → build → review → QA), pauses
  for required spec/plan approvals, and spawns `code-reviewer` + `test-engineer`.
- `/release` runs `release-coordinator` (pre-flight → security/performance →
  image → CI → rollout → rollback) and spawns `security-auditor` +
  `web-performance-auditor`.
- `/validate-env` checks skill/agent/command contracts, Markdown and inline
  references, deterministic skill-routing evals, and focused plugin tests; run
  the underlying commands in
  `.agents/references/upstream-adoption.md` for the exact gates.
- `/ship` is a compatibility alias for `/release`; it selects
  `release-coordinator` and runs the same gates.

Do not build a router agent that decides which other agent to call. Coordinators
exist because their pipelines are fixed and named, not because they route
arbitrary requests.

## Known issues

- Frontend lint now runs with TypeScript 6 and ESLint 9. It still reports a
  warning about `window.location.assign()` in `src/shared/api/http-client.ts`;
  keep the warning visible until the session flow is redesigned.
- Open release blockers from the 2026-12-13 audit are tracked in
  `tasks/plan.md` and `tasks/todo.md`.

## References

- `README.md` — monorepo overview and local development
- `backend/README.md` — services, endpoints, and environment variables
- `backend/docs/ARCHITECTURE.md` — full backend architecture
- `mnglib/README.md` — frontend structure and API wiring
- `.agents/references/definition-of-done.md` — project-wide completion bar
- `.agents/references/orchestration-patterns.md` — agent/command patterns and anti-patterns
