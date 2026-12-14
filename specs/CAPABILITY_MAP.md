# MVP capability map — approved boundaries

**Approved direction:** private web beta using owned or licensed sample content.
Keep the public API usable by a future mobile client; evaluate GraphQL for
screen data without making the MVP depend on a premature wholesale migration.
This map is the index for the small `SPEC-<module-id>.md` documents. See
`../PLATFORM_ROADMAP.md` for product journeys and the broader launch roadmap.

| Module ID | Responsibility | Depends on |
|---|---|---|
| `foundation` | Reproducible quality checks, repair gateway limiter/test and frontend toolchain blockers, record remaining baseline failures | — |
| `identity` | Web/mobile-compatible identity contract, refresh rotation/logout, operator-provisioned admin/publisher roles and Content ownership boundary | `foundation` |
| `moderation` | Admin review UI/API, source publication and takedown; only approved ready sources are visible; provider choice ordered A–Z | `identity` |
| `public-api` | Stable title/episode/chapter/source/progress contracts for web and mobile; evaluate a bounded GraphQL aggregation layer without moving authorization out of services | `moderation` |
| `anime-playback` | Approved video ingest, durable processing, source selection and private HLS playback | `public-api` |
| `manga-reading` | Approved chapter-image ingest, source selection and real page delivery/reader | `public-api` |
| `progress` | Per-user playback/reading progress and resume across visits | `anime-playback`, `manga-reading` |
| `launch-readiness` | Private-beta network/secrets, rights verification, observability, backups and end-to-end quality gates | `progress` |

```mermaid
flowchart LR
    F["foundation"] --> I["identity"]
    I --> R["moderation"]
    R --> A["public-api"]
    A --> V["anime-playback"]
    A --> M["manga-reading"]
    V --> P["progress"]
    M --> P
    P --> L["launch-readiness"]
```

**Build order:** foundation → identity → moderation → public-api → anime-playback and
manga-reading → progress → launch-readiness. Each module has its own
specification, plan approval and small test-first implementation tasks.
GraphQL is a proposal for the `public-api` spec, not a prerequisite for fixing
authentication, authorization or moderation. Video bytes, manga image files
and upload bytes remain outside GraphQL.

**Scope rule:** this order describes dependencies, not permission to ship an
insecure intermediate build. Existing security defects remain release blockers
until their owning module is complete. No module's completion implies that
the whole platform or private beta is ready.
