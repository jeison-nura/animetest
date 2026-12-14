---
description: "Run the development pipeline: define → plan → build → review → QA, with specialist passes merged into one verdict"
agent: dev-coordinator
subagent: false
---

Run the development pipeline for the requested change. Stop at every required
human approval gate (especially after a new spec and after the plan); this
command is not approval to skip those checkpoints.

1. **Define.** If the request is ambiguous (no user, no success criterion, no
   constraint), run `interview-me` first. For a new feature or multi-module
   change, produce or reuse a spec; for a trivial fix, record why a spec is not
   applicable and continue.
2. **Plan.** Break the work into vertical tasks with acceptance criteria and
   verification steps.
3. **Build.** Implement one thin increment at a time, test-first. Do not move on
   until the increment compiles and its tests pass.
4. **Review.** Spawn `code-reviewer` with the diff and the acceptance criteria.
5. **QA.** Spawn `test-engineer` with the change and the test command. Run review
   and QA in parallel only when QA is analysis-only; otherwise run QA first and
   re-review after its tests land.

Finish with the Development Verdict template from `dev-coordinator`. Do not
report MERGE while any gate fails or is unverified.
