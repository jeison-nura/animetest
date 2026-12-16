---
description: "Run the release pipeline: pre-flight gates → security/performance audits → image build → CI → rollout → rollback"
agent: release-coordinator
subagent: false
---

Run the release pipeline for the requested target.

1. **Pre-flight.** Run the build, typecheck, full test suite, and lint. Record
   the real outcome of each; `not run` is a valid value, a guess is not.
2. **Audit.** Spawn `security-auditor` and, only for web-facing changes,
   `web-performance-auditor`. Issue both calls in a single turn so they run in
   parallel. Pass artifacts, diffs, and target URLs — never a conclusion.
3. **Image.** Build the changed application images using the repository's
   `backend/deploy/docker-compose.yml` service targets; report image IDs/tags,
   scan build contexts for secrets, and call out floating or non-digest-pinned
   bases. That Compose file is local development infrastructure, not a
   production deployment manifest. Do not push or deploy without explicit
   authorization.
4. **CI.** Confirm CI runs the same gates you ran locally. Missing CI is an open
   risk, not a pass.
5. **Rollout and rollback.** Define the staged plan with thresholds and owners,
   plus a concrete rollback command or revert path.

Finish with the Release Verdict template from `release-coordinator` and state
the rollback plan explicitly before recommending GO.
