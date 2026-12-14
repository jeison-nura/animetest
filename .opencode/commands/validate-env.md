---
description: "Validate agent contracts, Markdown references, skill routing evals, and simplify-ignore plugin logic"
---

Run the local agent-environment quality gates:

1. `node .agents/scripts/validate-environment.mjs`
2. `node .agents/scripts/run-skill-evals.mjs --min-rank1 95`
3. `node --test .agents/scripts/validate-environment.test.mjs .agents/scripts/run-skill-evals.test.mjs .opencode/plugins/lib/simplify-ignore-core.test.mjs`

Report each command's actual exit status and output. Do not weaken or skip a
failing check; fix the underlying issue or report why it cannot be resolved.
