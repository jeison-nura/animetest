# MngLib — product vision and completion roadmap

**Status:** proposed product plan, 2026-11-16. This document describes the intended
platform and the work required to reach it; it is **not** a claim that all listed
features work today. See `backend/docs/ARCHITECTURE.md` for the existing backend
design and `tasks/plan.md` for the current production-readiness plan.

## What we are building

MngLib is a web platform where people can discover anime and manga, watch an
episode or read a chapter from an available source, and resume where they left
off. A title is catalog metadata; an episode/chapter can have multiple sources
owned by MngLib or a publisher. A platform admin reviews publisher submissions:
only approved, ready, non-taken-down sources are available to signed-in
viewers. Available providers appear by display name A–Z; the first is selected
by default, and the viewer may switch. Publishing, reviewing and viewing are
different permissions.

**First usable release (MVP):**

1. A visitor can discover and search titles and open a title detail page.
2. A member can sign in, select a **real** episode or chapter and an approved
   source (first provider alphabetically by default, with a switcher), then
   play video or view actual manga page images.
3. A member can resume progress on another visit and sign out, revoking the
   session. Access is checked at the server, not only in the UI.
4. An authorized publisher can upload one supported video input or a supported
   chapter-image set; processing produces private, playable/readable assets.
5. A platform admin reviews submitted sources before publication, can reject
   or take them down, and sees failures; operators can recover processing jobs.
   Only content we are permitted to distribute is published.

**Not required for the first release:** ratings, comments, achievements, social
features, recommendations, multiple video formats, or a public third-party
publisher portal. Treat them as later phases rather than letting them block
basic watching and reading.

**Client direction:** support the existing web app and a future mobile app
through a client-independent public API. GraphQL is the preferred direction to
explore for catalog, source selection and user activity; it is not yet
implemented or selected as the only protocol.

## User journeys

```mermaid
flowchart LR
    D["Discover / search"] --> T["Open anime or manga title"]
    T --> E{"Choose episode<br/>or chapter"}
    E --> S["List available, permitted sources"]
    S --> P{"First provider A–Z by default;<br/>viewer may switch"}
    P --> V["Play HLS video"]
    P --> R["Read chapter images"]
    V --> G["Save playback progress"]
    R --> G
    G --> C["Resume on next visit"]
```

Publishing is a separate journey: operator provisions a publisher and verifies
distribution rights → publisher submits a source and uploads a supported
file/set → validate and process it → platform admin reviews and approves or
rejects the submission → publish only when both approved and ready → admin
can take it down later. An ordinary account must not be able to submit content;
a publisher cannot approve their own submission.

## Current implementation versus intended architecture

```mermaid
flowchart TB
    Browser["Browser + Next.js<br/>mock UI, client-managed tokens today"]
    Gateway["Go gateway<br/>JWT verification, routing, CORS, rate limit"]
    Browser --> Gateway
    Gateway --> Auth["Auth (Go)"]
    Gateway --> Catalog["Catalog (Rust)"]
    Gateway --> Activity["Activity (Go)"]
    Gateway --> Content["Content (Go)"]
    Auth --> AuthDB[("Auth database")]
    Catalog --> CatalogDB[("Catalog database")]
    Activity --> ActivityDB[("Activity database")]
    Content --> ContentDB[("Content database")]
    Content --> NATS["NATS / JetStream"]
    NATS --> Worker["Transcode worker (Go + FFmpeg)"]
    Content --> Store[("Private MinIO / S3")]
    Worker --> Store
    Worker --> ContentDB
```

The databases are logically separate but run on one local PostgreSQL instance.
Compose currently publishes infrastructure ports; the diagram shows the *intended*
gateway boundary, not a verified production network configuration.

**Target refinement for web + mobile (proposal, not an implemented contract):**

```mermaid
flowchart TB
    Web["Browser / Next.js"] --> Edge["HTTPS edge + public Go API"]
    Mobile["Future mobile app"] --> Edge
    Edge --> GQL["Proposed GraphQL endpoint<br/>typed queries / mutations"]
    Edge --> Auth["Auth endpoints<br/>session rotation + managed signing keys"]
    Edge --> Upload["Upload initiation / completion API"]
    GQL --> Catalog["Catalog: titles and episode/chapter metadata"]
    GQL --> Activity["Activity: user lists and progress"]
    GQL --> Content["Content: publisher ownership, admin review,<br/>approved-source selection and playback grants"]
    Upload --> Content
    Content --> DB[("Content DB + durable job outbox")]
    DB --> Relay["Outbox publisher"]
    Relay --> Bus["Authenticated NATS / JetStream"]
    Bus --> Worker["Bounded, idempotent media worker"]
    Worker --> Storage[("Private object storage")]
    Content --> Delivery["Authorized media delivery<br/>signed playlist chain / CDN policy"]
    Delivery --> Storage
    Web --> Delivery
    Mobile --> Delivery
```

GraphQL would be a public aggregation layer on the existing Go gateway, **not
replacement microservices**. Query resolvers call the existing service APIs;
authorization and source ownership stay in the services so another client or
API path cannot bypass them. Define pagination, query-cost/depth and alias
limits, timeouts, per-user rate limits and batched fetching before opening this
endpoint. Use GraphQL for metadata and commands returning metadata, **not video
segment transport or large upload bytes**. Keep private media delivery and
bounded upload transfer as separate HTTP/storage flows.

The authentication, GraphQL schema/aggregation, HLS delivery, and outbox designs
need short ADRs before implementation. For web, prefer a server-set
`HttpOnly; Secure; SameSite` refresh cookie; for mobile, choose an OS-protected
refresh credential and a documented bearer-token rotation/revocation flow.
Both clients can use short-lived access tokens over HTTPS. Cookie use on web
also requires CSRF/origin protection; the mobile client is not expected to
share the browser's cookie policy. For local HTTP development, specify a
separate safe development policy; do not silently weaken production cookies.
Do not assume a signed master playlist grants access to its child playlists or
segments. Keep storage private and avoid proxying all media bytes through the
Go gateway without a capacity decision.

## Honest status and gaps

| Capability | What exists now | What is still required |
|---|---|---|
| Discovery and title pages | Frontend home/search and Rust catalog routes | Prove real API data, stable title IDs, empty/error states and pagination |
| Watching | `/watch/[id]` and a player UI; Content stream endpoint and transcoder | Select actual episode and approved provider A–Z (first by default, switchable); wire real HLS; sign every requested media asset; test playback from private storage |
| Reading | `/read/[id]` and reader UI; Content signed-page endpoint | Replace numbered placeholder canvases with real chapter images; upload/process image sets; select actual chapter and approved provider A–Z |
| Account and progress | Auth and Activity endpoints, frontend login/list/profile screens | Server-managed refresh session, reliable logout, working cross-device progress/resume and authorization tests |
| Providers and uploads | Provider/source/upload endpoints, worker | Publisher/admin roles and ownership checks; admin review and publication states; approved-only viewer access; repair Content build; enforce upload/processing limits; durable/idempotent jobs |
| Interactions | Comments/rating UI | Gateway/service contract not complete; defer from MVP or implement end to end |
| Release operations | Local Docker Compose, smoke command and agent-pack checks | Lock down deployment, secrets and signing keys; application CI, observability, backups and recovery exercises |

**Current identity-increment status:** the earlier Content `StartUpload`
signature/build failure, test fixture panic, Auth refresh-reuse rollback,
gateway identity-header spoofing, and JavaScript-readable web refresh flow
were addressed locally with tests. Publisher roles and operator audit now
persist in Auth; Content checks current roles for writes. Until moderation
exists, viewer listings/grants deliberately deny all unreviewed sources.
Admin approval, alphabetical provider ordering, actual media delivery,
real-gateway browser verification and stable deployment remain unfinished.
PostgreSQL integration tests passed while an isolated Docker container was
available, but Docker is currently offline again; Rust tests remain
unverified in this host environment. See the active `tasks/todo.md`;
neither increment implies private-beta readiness.

## Build order and acceptance gates

### P0 — Restore a reliable, safe foundation

- [x] Repair Content API compilation; fix the Auth refresh-reuse regression
  with a persisted-revocation test.
- [ ] Provision admin and publisher roles without self-service escalation;
  enforce publisher role and provider/source ownership in Content application
  use cases, including uploads; test cross-account denial.
- [ ] Design and implement server-managed refresh cookies, logout revocation,
  concurrent refresh handling, CSRF/origin protections, and persistent JWT
  signing keys. Test session rotation and sign-out end to end.
- [x] Repair Gateway limiter/test compilation and frontend toolchain checks
  in the foundation increment.
- [x] Verify gateway identity forwarding cannot be spoofed; limiter
  reconnect/spoofing regressions have local tests.
- [ ] Validate the deployed edge overwrites forwarded headers before enabling
  `TRUSTED_PROXIES`.
- [ ] Use non-public infrastructure networking and deployment-managed
  credentials; do not ship the current dev Compose defaults as production.
- [ ] Align the frontend lint toolchain and address known Go dependency
  advisories; run dependency audits against the committed lockfiles.

**Gate:** all affected Go suites and frontend lint/typecheck/tests/build pass;
unauthorized publishing and refresh reuse are rejected in integration tests.
No real content or public deployment before this gate. Identity completion
alone does not authorize viewing: moderation remains a separate gate.

### P1 — Deliver one real anime + manga journey

- [ ] Provide a platform-admin-only review queue and approve/reject/takedown
  actions with an audit trail. A source is visible to signed-in members only
  when approved and ready; revoke grants on takedown. A publisher cannot
  approve their own source.
- [ ] List only eligible approved providers by display name A–Z; select the
  first by default for an episode/chapter, let the viewer switch, and show a
  no-source state if none qualify. Publisher ownership must not gate viewing.
- [ ] Define a shared contract: title → episode/chapter → available sources →
  selected media asset. Use real IDs, not hardcoded episode/chapter `1`.
- [ ] Decide whether GraphQL improves web/mobile screen data needs over the
  existing REST gateway; prototype one title-to-source query and one progress
  mutation before committing to a migration. Keep existing endpoints during
  transition and verify both clients obey the same authorization rules.
- [ ] Integrate frontend routes with real catalog/content APIs; handle no-source,
  processing, failed, taken-down and expired-grant states.
- [ ] Make one supported video ingest format produce unique, private HLS
  variants. Authorize the master, variants and every segment; test in a real
  browser against private object storage.
- [ ] Implement chapter-image ingestion, ordered page storage and actual image
  rendering (keyboard/mobile navigation, loading and failure states).
- [ ] Record and restore per-user progress for selected episode/chapter across
  sessions; verify ownership and source-independent resume behavior.

**Gate:** a publisher submits sample licensed media, a platform admin approves
it, and a separate signed-in member can choose providers, watch, read and
resume through the gateway without mock data. Unapproved and taken-down
sources remain inaccessible.

### P2 — Make publishing and operations dependable

- [ ] Make upload completion and work dispatch durable (transactional outbox or
  an equivalently tested design); claim jobs atomically and handle retries.
- [ ] Enforce object size **before** download, validate type/content, limit
  worker disk/CPU/time, and ensure HLS variants never overwrite each other.
- [ ] Extend the MVP review/takedown workflow with rights records and a
  report/removal process.
- [ ] Add request/job tracing, useful progress and failure metrics, alerts,
  backups with restore tests, and application CI for Go, Rust, frontend and
  integration tests.

**Gate:** worker restart and duplicate delivery do not lose or duplicate
published sources; takedown removes access; a backup can be restored.

### P3 — Expand only after the core works

- [ ] Add comments/ratings with moderation and real API contracts.
- [ ] Improve search relevance, accessibility, SEO, performance and mobile UX
  using measured results.
- [ ] Add more publisher models, formats, regions, languages or CDN options
  only with corresponding rights, tests and operational capacity.

## Decisions to make before committing to a public launch

1. **Rights and business model:** original/licensed media only? Which territories,
   provider agreements, takedown process and allowed external links? Code alone
   cannot grant streaming or manga-distribution rights.
2. **MVP scope:** one operator-provisioned publisher first, or approved outside
   publishers too? The former reduces moderation and trust-boundary complexity.
3. **Access model:** catalog visibility is undecided; playback/reading requires
   sign-in and admin-approved content. Decide grant expiry per user/session
   and whether CDN delivery is required at launch.
4. **Media policy:** supported video container/codec and chapter image formats,
   maximum sizes, retention and processing budget.
5. **Launch target:** local demo, private beta, or public service? Reliability,
   privacy, security and rights requirements differ significantly.
6. **Shared API:** keep REST only, or add GraphQL for typed web/mobile
   composition? Measure real screen requests and operational cost before
   committing; leave uploads and media delivery outside GraphQL.

## Repeatable verification

Run from the indicated directories, without using `make tidy` as a test gate
(it changes module files):

```text
mnglib/: pnpm lint && pnpm typecheck && pnpm test && pnpm build
backend/gateway/: go test ./...
backend/services/auth/: go test ./...
backend/services/activity/: go test ./...
backend/services/content/: go test ./...
backend/services/catalog/: cargo fmt -- --check && cargo test --locked
backend/: docker compose -f deploy/docker-compose.yml config
backend/: make up && make smoke
```

Add real-API browser tests for watch/read/resume, private-media playback, upload
permissions, and worker retry behavior. A mock-mode green build is not the MVP
gate. Score release readiness again only after those tests and a rights review.
