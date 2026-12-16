---
description: "Compatibility alias: run the release pipeline via release-coordinator"
agent: release-coordinator
subagent: false
---

Run the release pipeline for this change, using the `release-coordinator`
workflow. `/ship` is a compatibility alias for `/release`; both execute the
same gates and produce the same Release Verdict.

Do not deploy automatically. Return the evidence, blockers, risks, rollout
plan, and concrete rollback path so the user can make the release decision.
