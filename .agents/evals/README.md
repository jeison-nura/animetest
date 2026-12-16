# Skill Routing Evals

These deterministic evals check whether each skill's description contains the
vocabulary users actually use and whether unrelated skills stay out of first
place. They are adapted from the upstream `agent-skills` Tier 2 runner.

They use stemmed TF-IDF over skill names and descriptions. This is a **lexical
approximation**, not a semantic model evaluation; it catches obvious routing
regressions without network access, provider setup, or token cost.
The adapted cases are currently in English, so this suite does not prove that
Spanish prompts route correctly; that needs a multilingual semantic eval or
separately agreed bilingual skill descriptions.

## Run

```bash
node .agents/scripts/run-skill-evals.mjs
node .agents/scripts/run-skill-evals.mjs --min-rank1 95
```

Every skill has one case file under `cases/` with at least three positive
prompts and two negative prompts. Positive prompts must rank their skill in the
configured top-k; negative prompts must not rank their skill first. When a
negative prompt declares an `owner`, that skill must outrank the evaluated skill
so the case cannot pass vacuously.

The runner also checks case coverage, skill-name/file-name parity, description
collisions, and an optional minimum rank-1 percentage. If a positive prompt
misses, improve the skill's `description` before changing or weakening the eval.

## Scope

- These evals are free, deterministic checks and run in CI when agent files
  change.
- They do not execute skills or grade behavioral outcomes.
- The upstream Tier 3 executor invokes Claude Code and consumes model tokens;
  it was not ported because this project has no approved model/budget contract
  for automated behavioral evals.
- Case prompts were adapted from the upstream `evals/cases/`; behavioral
  `evals[]` and Claude-specific fixture workspaces were intentionally omitted.
