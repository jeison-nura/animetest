# Agents

Agents are OpenCode's named assistants: a system prompt, model preference, permissions, and display metadata. This repository uses two tiers.

## Coordinators

| Agent | Pipeline | Delegates to |
|---------|----------|--------------|
| [dev-coordinator](../agents/dev-coordinator.md) | define → plan → build → verify → review → QA | `code-reviewer`, `test-engineer` |
| [release-coordinator](../agents/release-coordinator.md) | pre-flight → security → performance → image → CI → rollout → rollback | `security-auditor`, `web-performance-auditor` |

Coordinators are `mode: primary`. A primary agent is the only one that can spawn
subagents, because `experimental.subagent_depth` defaults to `1`. That is why a
coordinator cannot itself be a subagent and still delegate.
The project config denies subagent access to built-in `build` and `plan`, while
coordinator frontmatter grants only each pipeline's named specialists.

## Specialists

| Agent | Role | Best for |
|---------|------|----------|
| [code-reviewer](../agents/code-reviewer.md) | Senior Staff Engineer | Five-axis review before merge |
| [security-auditor](../agents/security-auditor.md) | Security Engineer | Vulnerability detection, OWASP-style audit |
| [test-engineer](../agents/test-engineer.md) | QA Engineer | Test strategy, coverage analysis, Prove-It pattern |
| [web-performance-auditor](../agents/web-performance-auditor.md) | Web Performance Engineer | Core Web Vitals audit, loading/rendering/network analysis |

Specialists are `mode: all`: usable as a subagent or selected directly as the
primary agent (Tab). They produce one perspective and never spawn another agent.

## How agents relate to skills and commands

Three layers, each with a distinct job:

| Layer | What it is | Example | Composition role |
|-------|-----------|---------|------------------|
| **Skill** | A workflow with steps and exit criteria | `code-review-and-quality` | The *how* — invoked from inside an agent or command |
| **Agent** | A role with a perspective and an output format | `code-reviewer` | The *who* — adopts a viewpoint, produces a report |
| **Command** | A user-facing entry point | `/review`, `/ship` | The *when* — composes agents and skills |

Coordinators may spawn specialists, one level deep. Specialists never spawn another agent. Skills are mandatory hops inside an agent's workflow.

## When to use each

### Pipeline (coordinator)

Pick this when a change has to move through multiple governed stages and you want one verdict at the end.

- `/dev` → runs `dev-coordinator`: define, plan, build, then spawns `code-reviewer` and `test-engineer`
- `/release` → runs `release-coordinator`: pre-flight, then spawns `security-auditor` and `web-performance-auditor`, then image, CI, rollout, rollback

Coordinators run as the session agent (`agent:` in the command frontmatter). They are not subagents, and they cannot be: only a primary agent can spawn.

### Direct agent invocation

Pick this when you want one perspective on the current change and the user is in the loop.

- "Review this PR" → invoke `code-reviewer` directly
- "Are there security issues in `auth.ts`?" → invoke `security-auditor` directly
- "What tests are missing for the checkout flow?" → invoke `test-engineer` directly
- "Audit Core Web Vitals on the product page" → invoke `web-performance-auditor` directly

### Slash command (skill in the current session)

Pick this when there is a repeatable workflow you would otherwise re-explain every time.

- `/review` → invokes `code-review-and-quality` in the current session
- `/test` → invokes `test-driven-development` in the current session
- `/build` → invokes `incremental-implementation` and `test-driven-development`
- `/spec`, `/plan`, `/constraints`, `/code-simplify` → invoke their skill in the current session
- `/validate-env` → runs the agent-environment contract checks and focused plugin tests

These commands do **not** spawn a specialist agent; they run the skill with the current session's context.

### Slash command (coordinator or specialist)

Pick a coordinator when the change needs a governed pipeline, or a specialist command for one focused pass.

- `/dev` → `dev-coordinator`; defines and plans with approval gates, builds the change, then runs `code-reviewer` + `test-engineer` in parallel
- `/release` → `release-coordinator`; runs pre-flight, then `security-auditor` + (for web changes) `web-performance-auditor`, builds changed backend images, and checks CI/rollout/rollback
- `/ship` → compatibility alias for `/release` (same coordinator and gates)
- `/webperf` → runs `web-performance-auditor` directly in the current session

Coordinators run as primary agents and may spawn only their allowlisted specialists. All fan-outs are one level deep. See [.agents/references/orchestration-patterns.md](../../.agents/references/orchestration-patterns.md) for the full pattern catalog and anti-patterns.

## Decision matrix

```
Is the work a single perspective on a single artifact?
├── Yes → Direct agent invocation
└── No  → Does it need a governed end-to-end pipeline?
         ├── Yes → /dev (development) or /release (deployment)
         └── No  → Is it one focused web performance audit?
                  ├── Yes → /webperf
                  └── No  → Sequential slash commands (/spec → /plan → /build → /test → /review)
```

## Worked example: valid orchestration

`/dev` is the canonical development pipeline:

```
/dev (dev-coordinator, primary)
  ├── define → plan → build → verify
  ├── (parallel) code-reviewer    → review report
  └── (parallel) test-engineer    → coverage report
                  ↓ (coordinator merges evidence)
        Development Verdict
```

Why this works:

- Each coordinator has one fixed pipeline; it does not route arbitrary requests
- Each specialist operates on the same diff but produces a **different perspective**
- They have no dependencies on each other → genuine parallelism, real wall-clock savings
- Specialists run in fresh child sessions and return reports
- The coordinator owns the merge and keeps the user-facing gate explicit

`/release` uses the same pattern with `security-auditor` and the conditional
`web-performance-auditor`, followed by changed backend image builds, CI,
rollout, and rollback gates. The Compose file is local-only; it is not a
production deployment manifest.
`/ship` is only an alias; it does not create a second pipeline.

## Worked example: invalid orchestration (do not build this)

A `meta-orchestrator` agent whose job is "decide which other agent to call":

```
/work-on-pr → meta-orchestrator
                  ↓ (decides "this needs a review")
              code-reviewer
                  ↓ (returns)
              meta-orchestrator (paraphrases result)
                  ↓
              user
```

Why this fails:

- Pure routing layer with no domain value
- Adds two paraphrasing hops → information loss + 2× token cost
- The user already knows they want a review; let them call `/review` directly
- Replicates work that slash commands and `AGENTS.md` intent-mapping already do

## Rules for agents

1. An agent is a single role with a single output format. If you find yourself adding a second role, create a second agent.
2. **Specialists do not invoke other agents.** Composition is the job of coordinators, slash commands, or the user. OpenCode also blocks nested subagents by default (`experimental.subagent_depth` defaults to `1`), so the rule is enforced for you.
3. An agent may invoke skills (the *how*).
4. Every agent file ends with a "Composition" block stating where it fits, which agents it may spawn (coordinators), and which it must not.

## OpenCode V2 interop

### Locations

Project agents live in `.opencode/agents/<name>.md`; global agents live in `~/.config/opencode/agents/<name>.md`. A nested path becomes part of the agent ID:

```text
.opencode/agents/team/reviewer.md  →  team/reviewer
```

Project definitions override global definitions with the same ID. The Markdown body is the agent's system prompt.

### Frontmatter

Markdown frontmatter accepts the same fields as an `agents` entry in `opencode.json(c)`:

| Field | Behavior |
|-------|----------|
| `description` | Shown to the model when choosing which agent to launch |
| `mode` | `primary`, `subagent`, or `all` |
| `model` | `provider/model` with an optional `#variant` |
| `permissions` | Ordered allow/ask/deny rules |
| `steps` | Maximum number of model steps |
| `hidden` | Removes the agent from normal listings |
| `color` | Six-digit hex color |
| `disabled` | Removes a built-in or custom agent |
| `request` | Per-agent headers and body overlays |

Do not use legacy top-level fields such as `temperature`, `top_p`, `prompt`, `permission`, `tools`, `disable`, or `maxSteps` in new V2 agent configuration.

### Modes and subagents

| Mode | Behavior |
|------|----------|
| `primary` | Runs as the main agent for a session |
| `subagent` | Runs only in a child session through the `subagent` tool |
| `all` | Runs either as a primary agent or a subagent |

Subagents run with fresh context in foreground or background child sessions. The parent's `subagent` permissions control which agents it may launch; the child uses its own configured permissions.

Built-in agents:

| Agent | Mode | Purpose |
|-------|------|---------|
| `build` | `primary` | Default coding agent |
| `plan` | `primary` | Explores and plans without editing normal project files |
| `general` | `subagent` | Research and multi-step work with broad tool access |
| `explore` | `subagent` | Read-only codebase search and analysis |

### Parallel fan-out

Issue multiple `subagent` calls in a **single assistant turn**. Sequential turns serialize execution. `/dev` and `/release` call this out explicitly; any new coordinator should do the same.

### MCP servers

MCP is session configuration, not agent frontmatter. Add servers with `opencode mcp add <name> ...` or under `mcp.servers` in `opencode.json(c)`. An agent that needs a browser, database, or documentation server gets it from the session.

## Adding a new agent

1. Create `.opencode/agents/<role>.md` with the same frontmatter format used by existing agents.
2. Define the role, scope, output format, and rules in the Markdown body.
3. Add a **Composition** block at the bottom (Invoke directly when / Invoke via / Do not invoke from another agent).
4. Add the agent to the table at the top of this file.
5. If the agent enables a new orchestration pattern, document it in `.agents/references/orchestration-patterns.md` rather than inventing the pattern in the agent file itself.
