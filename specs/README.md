# MngLib MVP specifications

Start with the [capability map](CAPABILITY_MAP.md) and
[product roadmap](../PLATFORM_ROADMAP.md). Each capability gets one short spec
with its own acceptance criteria. `tasks/plan.md` and `tasks/todo.md` at the
repository root track **only the active, approved spec**; future specs will
replace those task files only after the current work is completed or the user
explicitly chooses to replan.

| Order | Module | Specification | State |
|---|---|---|---|
| 1 | `foundation` | [SPEC-foundation.md](SPEC-foundation.md) | Implemented locally; handoff approved |
| 2 | `identity` | [SPEC-identity.md](SPEC-identity.md) | Draft; awaiting approval |
| 3 | `moderation` | `SPEC-moderation.md` | Not written; admin review, publication/takedown and provider ordering |
| 4 | `public-api` | `SPEC-public-api.md` | Not written; shared web/mobile contract and GraphQL decision |
| 5a | `anime-playback` | `SPEC-anime-playback.md` | Not written; real private HLS playback |
| 5b | `manga-reading` | `SPEC-manga-reading.md` | Not written; real chapter images |
| 6 | `progress` | `SPEC-progress.md` | Not written; cross-session resume |
| 7 | `launch-readiness` | `SPEC-launch-readiness.md` | Not written; private-beta operations and rights |

These are proposed file names, not claims that the future specs have been
approved or implemented. Do not advance to another module before its spec and
plan have been reviewed.
