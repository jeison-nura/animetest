# Hooks and plugins

OpenCode V2 has no shell hooks. There is no `PreToolUse` / `PostToolUse` /
`Stop` contract, no exit-code-2 protocol, and no stdin JSON envelope. What it
has is **plugins**: TypeScript or JavaScript files under `.opencode/plugins/`
that register typed callbacks.

This document records what was ported from the upstream `agent-skills` hooks,
what was deliberately not ported, and how to verify the plugin at runtime.

## Map

| Upstream hook | OpenCode V2 equivalent | Status |
|---|---|---|
| `session-start.sh` (SessionStart) | None needed — OpenCode routes skills natively from `description` | Not ported |
| `simplify-ignore.sh` (Pre/PostToolUse, Stop) | `ctx.tool.hook("execute.before"\|"execute.after")` | Ported |
| `sdd-cache-pre.sh` / `sdd-cache-post.sh` (WebFetch) | No equivalent: `execute.before` cannot substitute a result, and `execute.after` sees no HTTP headers | Not ported |

### Why `session-start` is not ported

The upstream script injects `using-agent-skills` at session start and says so
itself: do not wire it where the host already routes skills from their
descriptions. OpenCode does. Injecting it again duplicates the router and burns
context. `AGENTS.md` already carries the intent map that this hook was trying to
provide.

### Why `sdd-cache` is not ported

The cache works by blocking `WebFetch` and returning cached content on a `304`.
OpenCode's `execute.before` can inspect or replace **input**, not output, and the
`execute.after` hook receives the processed result without the `ETag` /
`Last-Modified` headers the cache needs to revalidate. A faithful port would
require an external proxy or an MCP server, which is more machinery than the
cache is worth. The `source-driven-development` skill still requires verifying
against current docs; it just does not get the cross-session shortcut.

## simplify-ignore

### Behaviour in OpenCode

The upstream hook rewrites files on disk before a read and restores them after
an edit. That is unsafe here: OpenCode's `edit` matches exact text, so replacing
file contents behind the tool's back would turn ordinary edits into mismatches.

The port keeps the intent and changes the mechanism:

| Tool | Behaviour |
|---|---|
| `read` | Protected blocks are replaced in the **tool result** with a single `BLOCK_<hash>` placeholder line. The file on disk is untouched. |
| `edit` | Denied when `oldString`/`newString` contains a marker or `BLOCK_` placeholder, or when the old-text range overlaps a protected block in the current file. |
| `write` | Denied when the file currently has protected blocks and the new content drops any of them. |

Consequences:

- The read guard applies to source files on every task, not only while `/code-simplify` is active. Markdown/documentation files are exempt so they can explain the marker syntax.
- OpenCode prefixes read output with line numbers; the masker recognizes and preserves that prefix on the placeholder line.
- Nothing is ever written to disk, so a crash cannot leave placeholders behind.
- Rewriting a whole protected file is refused instead of silently losing code.
  Change the surrounding code with `edit`; remove the markers explicitly if the
  block should stop being protected.
- This is a best-effort tool guard, **not a security boundary**. Shell commands,
  external editors, and other tools that mutate files are not intercepted; do
  not rely on it for access control or protection from a malicious agent.
- Masking is fail-open. If the event shape changes, reads return the raw file
  (protected code becomes visible) rather than breaking every read.

### Annotation syntax

```js
/* simplify-ignore-start: perf-critical */
// manually unrolled XOR — 3x faster than a loop
result[0] = buf[0] ^ key[0]
/* simplify-ignore-end */
```

`//`, `/* */`, `#`, and `<!-- -->` styles are detected from the start marker.
Multiple blocks per file are supported. An unterminated block stays visible.

### Files

- `.opencode/plugins/simplify-ignore.js` — hook registration.
- `.opencode/plugins/lib/simplify-ignore-core.mjs` — pure logic, no OpenCode imports.
- `.opencode/plugins/lib/simplify-ignore-core.test.mjs` — unit tests.

Run the logic tests:

```bash
node --test .opencode/plugins/lib/simplify-ignore-core.test.mjs
```

### Runtime verification

The unit tests cover the logic, not the hook wiring. After changing the plugin,
restart OpenCode and check:

1. Create a source file with a marked block.
2. Ask the agent to read it — the block must appear as `BLOCK_<hash>`, not as code.
3. Ask the agent to edit code outside the block — it must succeed.
4. Ask the agent to edit a line inside the block — it must be refused.
5. Ask the agent to rewrite the whole file with `write` — it must be refused.
6. After plugin edits, run `opencode reload` and `opencode plugin list`. Confirm
   the plugin is listed before assuming the guard works. A plugin that fails to
   load leaves the guard inactive.

## Adding another plugin

1. Put the pure logic in `.opencode/plugins/lib/<name>.mjs` and test it with
   `node --test`.
2. Keep the hook file thin; it should only translate events into logic calls.
3. Fail open unless the guard's whole purpose is to block. A plugin bug must not
   take the session down.
4. Register hooks in `setup(ctx)` and keep the returned registration only if you
   need to dispose it early.
5. Document the behaviour here, not in the plugin file alone.
