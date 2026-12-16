# Upstream Agent Skills: Adoption Notes

Reviewed the upstream `agent-skills` checkout for features that improve this
project's OpenCode V2 environment. The skills
themselves are already present under `.agents/skills/`; this note covers the
supporting runtime and quality tooling.

## Adopted

| Upstream asset | Project adaptation | Reason |
|----------------|--------------------|--------|
| `hooks/simplify-ignore.sh` | `.opencode/plugins/simplify-ignore.js` | Preserve protected-code intent using OpenCode V2 `execute.before`/`execute.after` hooks, without rewriting files on disk. |
| `scripts/validate-skills.js`, `validate-reference-links.js`, `validate-commands.js` | `.agents/scripts/validate-environment.mjs` | Adapt the relevant structural, path, agent, and command checks to this repo without carrying over Claude/Codex/Gemini host schemas. This is not a port of the full prose linter. |
| Tier 2 of `scripts/run-evals.js` + `evals/cases/*.json` | `.agents/scripts/run-skill-evals.mjs` + `.agents/evals/cases/*.json` | Deterministic trigger/top-k and description-collision evals; no model calls or external dependencies. |
| Host-specific agent controls | `.opencode/opencode.json` + agent frontmatter | Restrict built-in `build`/`plan` from spawning; allow each coordinator to launch only its pipeline specialists. |
| Hook documentation | `.agents/references/hooks.md` | Record the V2 behavior, limits, and runtime verification steps. |
| Upstream CI checks | `.github/workflows/agent-environment.yml` | Run the deterministic environment validator and focused tests only when agent-environment files change. |

## Deliberately not adopted

| Upstream asset | Decision | Reason |
|----------------|----------|--------|
| `hooks/session-start.sh` | No plugin | OpenCode discovers skills and `AGENTS.md` natively. Injecting `using-agent-skills` at session start would duplicate the skill router and consume context. |
| `hooks/sdd-cache-pre.sh` / `sdd-cache-post.sh` | No cache plugin | The cache needs origin `ETag`/`Last-Modified` headers and a way to replace a fetch result after a `304`. OpenCode's tool hooks do not expose the required response headers. Re-fetching current docs is safer than a cache that cannot prove freshness. |
| Tier 3 of `scripts/run-evals.js` | Not ported | Its execution and grading path is tied to Claude Code's headless CLI. A faithful OpenCode behavioral runner needs an approved model, cost budget, isolation design, and result retention policy. |
| `scripts/validate-artifact-paths.js` | Defer | The current repo has no approved single spec/plan artifact-path contract. First decide whether `SPEC.md`, `tasks/plan.md`, and `tasks/todo.md` are canonical here. |

## Local checks

Run the structural validator, routing evals, and focused unit tests:

```bash
node .agents/scripts/validate-environment.mjs
node .agents/scripts/run-skill-evals.mjs --min-rank1 95
node --test .agents/scripts/validate-environment.test.mjs .agents/scripts/run-skill-evals.test.mjs .opencode/plugins/lib/simplify-ignore-core.test.mjs
```

`/validate-env` is the OpenCode command entry point. The structural checks are
and the Tier 2 routing evals are deterministic; neither calls a model or
requires network access. The same gates run in
`.github/workflows/agent-environment.yml` for environment-file changes.
