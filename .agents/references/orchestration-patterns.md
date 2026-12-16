# Orchestration Patterns

Reference catalog of agent orchestration patterns this repo endorses, plus anti-patterns to avoid. Read this before adding a new slash command that coordinates multiple agents, or before introducing a new agent that "wraps" existing ones.

The governing rule: **specialists never invoke other agents; coordinators spawn specialists one level deep.** Skills are mandatory hops inside any agent's workflow.

---

## Endorsed patterns

### 1. Direct invocation (no orchestration)

Single agent, single perspective, single artifact. The default and the cheapest option.

```
user → code-reviewer → report → user
```

**Use when:** the work is one perspective on one artifact and you can describe it in one sentence.

**Examples:**
- "Review this PR" → `code-reviewer`
- "Find security issues in `auth.ts`" → `security-auditor`
- "What tests are missing for the checkout flow?" → `test-engineer`

**Cost:** one round trip. The baseline you should always compare orchestrated patterns against.

---

### 2. Single-agent slash command

A slash command that wraps one agent with the project's skills. Saves the user from re-explaining the workflow every time.

```
/review → code-reviewer (with code-review-and-quality skill) → report
```

**Use when:** the same single-agent invocation happens repeatedly with the same setup.

**Examples in this repo:** `/review`, `/test`, `/code-simplify`.

**Cost:** same as direct invocation. The slash command is just a saved prompt.

**Anti-signal:** if the slash command's body is mostly "decide which agent to call," delete it and let the user call the agent directly.

---

### 3. Parallel fan-out with merge

Multiple agents operate on the same input concurrently, each producing an independent report. A merge step (in the main agent's context) synthesizes them into a single decision.

```
                    ┌─→ code-reviewer    ─┐
/ship → fan out  ───┼─→ security-auditor ─┤→ merge → go/no-go + rollback
                    └─→ test-engineer    ─┘
```

**Use when:**
- The sub-tasks are genuinely independent (no shared mutable state, no ordering dependency)
- Each sub-agent benefits from its own context window
- The merge step is small enough to stay in the main context
- Wall-clock latency matters

**Examples in this repo:** `/ship`.

**Cost:** N parallel sub-agent contexts + one merge turn. Higher than direct invocation, but faster wall-clock and produces better reports because each sub-agent stays focused on its single perspective.

**Validation checklist before adopting this pattern:**
- [ ] Can I run all sub-agents at the same time without ordering issues?
- [ ] Does each agent produce a different *kind* of finding, not just the same finding from a different angle?
- [ ] Will the merge step fit in the main agent's remaining context?
- [ ] Is the user's wait time long enough that parallelism is actually noticeable?

If any answer is "no," fall back to direct invocation or a single-agent command.

---

### 4. Sequential pipeline as user-driven slash commands

The user runs slash commands in a defined order, carrying context (or commit history) between them. There is no orchestrator agent — the user IS the orchestrator.

```
user runs:  /spec  →  /plan  →  /build  →  /test  →  /review  →  /ship
```

**Use when:** the workflow has dependencies (each step needs the previous step's output) and human judgment between steps adds value.

**Examples in this repo:** the entire DEFINE → PLAN → BUILD → VERIFY → REVIEW → SHIP lifecycle.

**Cost:** one sub-agent context per step. Free for the orchestration layer because there is no orchestrator agent.

**Why not automate it:** an LLM "lifecycle orchestrator" would (a) lose nuance between steps because it has to summarize for hand-off, (b) skip the human checkpoints that catch wrong-direction work early, and (c) double the token cost via paraphrasing turns.

---

### 5. Research isolation (context preservation)

When a task requires reading large amounts of material that shouldn't pollute the main context, spawn a research sub-agent that returns only a digest.

```
main agent → research sub-agent (reads 50 files) → digest → main agent continues
```

**Use when:**
- The main session needs to stay focused on a downstream task
- The investigation result is much smaller than the input it consumes
- The decision quality benefits from the main agent having room to think after

**Examples:** "Find every call site of this deprecated API across the monorepo," "Summarize what these 30 ADRs say about caching."

**Cost:** one isolated sub-agent context. Worth it any time the alternative is loading hundreds of files into the main context.

**Use the built-in `explore` subagent** rather than defining a custom research agent. `explore` is read-only, purpose-built for this pattern, and already has the tool access a research pass needs. Define a custom research subagent only when `explore` doesn't fit (e.g. you need a domain-specific system prompt the model wouldn't infer).

---

## OpenCode compatibility

This catalog is harness-agnostic, but this repository runs on OpenCode V2. Here is how each pattern maps onto OpenCode's primitives.

### Where agents live

Project agents live in `.opencode/agents/<name>.md`; global agents live in `~/.config/opencode/agents/<name>.md`. A nested path becomes part of the agent ID:

```text
.opencode/agents/team/reviewer.md  →  team/reviewer
```

Project definitions override global definitions with the same ID. The Markdown body is the agent's system prompt; frontmatter accepts `description`, `mode`, `model`, `permissions`, `steps`, `hidden`, `color`, `disabled`, and `request`.

### Coordinators

A coordinator is a `mode: primary` agent that owns a fixed pipeline and spawns
its declared specialists. It cannot be `mode: subagent`: with a depth of `1`, a
subagent cannot spawn anything, so a subagent coordinator would silently lose
its fan-out.

Commands bind to a coordinator with `agent:` in the command frontmatter and
`subagent: false`, so the coordinator runs as the session agent:

```yaml
---
description: Run the development pipeline
agent: dev-coordinator
subagent: false
---
```

Two coordinators ship with this repo: `dev-coordinator` (development) and
`release-coordinator` (deployment). Each declares exactly which specialists it
may spawn; anything outside that set is a recommendation in the report, not a
spawn.

### Subagents

OpenCode runs a subagent in a fresh child session. Set `mode: subagent` for a child-only agent, or `mode: all` to allow both primary and subagent use. The parent launches it with the `subagent` tool; the child returns only its report to the parent.

- The parent's `subagent` permission controls which agents it may launch.
- The child uses its own configured permissions and model; it inherits the parent's model when none is configured.
- `experimental.subagent_depth` defaults to `1`, so a subagent cannot launch another subagent unless the user raises it. Anti-pattern B (agent-calls-agent) and Anti-pattern D (deep agent trees) are therefore blocked by default.
- In this repository, `.opencode/opencode.json` additionally denies `subagent` to built-in `build` and `plan`; only the two primary coordinators have named specialist allowlists.

### Built-in agents

| Built-in | Purpose |
|----------|---------|
| `explore` | Read-only codebase search and analysis. Use this for Pattern 5 (research isolation). |
| `general` | Multi-step research and modification with broad tool access; cannot launch more subagents. |

The built-in primary agents are `build` and `plan`. Don't redefine the built-ins; layer specialist agents (code-reviewer, security-auditor, test-engineer) on top of them.

### Parallel fan-out

For Pattern 3, issue **multiple `subagent` calls in a single assistant turn**. OpenCode runs them concurrently; sequential turns serialize execution. `/dev` and `/release` call this out explicitly. Any new coordinator should do the same.

### MCP servers

MCP is session configuration, not agent frontmatter. Add servers with `opencode mcp add <name> ...` or under `mcp.servers` in `opencode.json(c)`. An agent that needs a browser, database, or documentation server gets it from the session, not from a per-agent field.

### Competing hypotheses in OpenCode

OpenCode has no Agent Teams equivalent: subagents report back to the parent and cannot message each other. Use this pattern instead:

1. Assign one hypothesis per subagent and tell each one to **disprove** its hypothesis, not confirm it.
2. Ask each for evidence, the test that would distinguish it, and the conditions under which it is wrong.
3. Merge the reports in the main session; where they conflict, run a second round of subagents with the narrowed question.
4. Keep the investigation in the main session. Do not wrap it in a `/debug` command that hides the human checkpoint.

For a production incident where the wrong fix is expensive, this is worth the extra tokens. For a routine PR review, stick with `/ship`.

---

## Anti-patterns

### A. Router agent ("meta-orchestrator")

An agent whose job is to decide which other agent to call.

```
/work → router-agent → "this needs a review" → code-reviewer → router (paraphrases) → user
```

**Why it fails:**
- Pure routing layer with no domain value
- Adds two paraphrasing hops → information loss + roughly 2× token cost
- The user already knew they wanted a review; they could have called `/review` directly
- Replicates the work that slash commands and intent mapping in `AGENTS.md` already do

**What to do instead:** add or refine slash commands. Document intent → command mapping in `AGENTS.md`.

---

### B. Specialist that calls another agent

A `code-reviewer` that internally invokes `security-auditor` when it sees auth code.

**Why it fails:**
- Agents were designed to produce a single perspective; chaining them defeats that
- The summary the calling agent passes loses context the called agent needs
- Failure modes multiply (which agent's output format wins? whose rules apply?)
- Hides cost from the user

**What to do instead:** have the calling agent *recommend* a follow-up audit in its report. The user or a slash command runs the second pass.

**The coordinator exception:** a named pipeline agent (`dev-coordinator`, `release-coordinator`) may spawn its declared specialists one level deep and merge their reports. What remains forbidden is an agent inventing delegation at runtime, spawning a specialist outside its declared set, or nesting deeper than one level.

---

### C. Sequential orchestrator that paraphrases

An agent that calls `/spec`, then `/plan`, then `/build`, etc. on the user's behalf.

**Why it fails:**
- Loses the human checkpoints that catch wrong-direction work
- Each hand-off summarizes context — accumulated drift over a long pipeline
- Doubles token cost: orchestrator turn + sub-agent turn for every step
- Removes user agency at exactly the points where judgment matters most

**What to do instead:** keep the user as the orchestrator. Document the recommended sequence in `README.md` and let users invoke it.

---

### D. Deep agent trees

`/ship` calls a `pre-ship-coordinator` that calls a `quality-coordinator` that calls `code-reviewer`.

**Why it fails:**
- Each layer adds latency and tokens with no decision value
- Debugging becomes a multi-level investigation
- The leaf agents lose context to multiple summarization steps

**What to do instead:** keep the orchestration depth at most 1 (slash command → agents). The merge happens in the main agent.

---

## Decision flow

When considering a new orchestrated workflow, walk this flow:

```
Is the work one perspective on one artifact?
├── Yes → Direct invocation. Stop.
└── No  → Will the same composition repeat?
         ├── No  → Direct invocation, ad hoc. Stop.
         └── Yes → Are sub-tasks independent?
                  ├── No  → Sequential slash commands run by user (Pattern 4).
                  └── Yes → Parallel fan-out with merge (Pattern 3).
                           Validate against the checklist above.
                           If any check fails → fall back to single-agent command (Pattern 2).
```

---

## When to add a new pattern to this catalog

Add a new entry only after:

1. You've used the pattern at least twice in real work
2. You can name a concrete artifact in this repo that demonstrates it
3. You can explain why an existing pattern wouldn't have worked
4. You can describe its anti-pattern shadow (what people will mistakenly build instead)

Premature catalog entries become aspirational documentation that no one follows.
