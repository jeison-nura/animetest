import { test } from "node:test"
import assert from "node:assert/strict"
import { mkdtempSync, mkdirSync, writeFileSync, rmSync } from "node:fs"
import { tmpdir } from "node:os"
import path from "node:path"
import { validateEnvironment } from "./validate-environment.mjs"

function fixture() {
  const root = mkdtempSync(path.join(tmpdir(), "agent-env-"))
  mkdirSync(path.join(root, ".agents", "skills", "sample-skill"), { recursive: true })
  mkdirSync(path.join(root, ".opencode", "agents"), { recursive: true })
  mkdirSync(path.join(root, ".opencode", "commands"), { recursive: true })
  writeFileSync(
    path.join(root, ".opencode", "opencode.json"),
    JSON.stringify({
      agents: {
        build: { permissions: [{ action: "subagent", resource: "*", effect: "deny" }] },
        plan: { permissions: [{ action: "subagent", resource: "*", effect: "deny" }] },
      },
    }),
  )
  writeFileSync(
    path.join(root, ".agents", "skills", "sample-skill", "SKILL.md"),
    "---\nname: sample-skill\ndescription: A sample skill.\n---\n# Sample\n\nText.\n",
  )
  writeFileSync(
    path.join(root, ".opencode", "agents", "sample-coordinator.md"),
    "---\nname: sample-coordinator\nmode: primary\ndescription: Coordinates sample work.\npermissions:\n  - action: subagent\n    resource: \"*\"\n    effect: deny\n  - action: subagent\n    resource: sample-reviewer\n    effect: allow\n---\n# Coordinator\n\n## Composition\n\nDelegates to `sample-reviewer`.\n",
  )
  writeFileSync(
    path.join(root, ".opencode", "agents", "sample-reviewer.md"),
    "---\nname: sample-reviewer\nmode: all\ndescription: Reviews sample changes.\npermissions:\n  - action: subagent\n    resource: \"*\"\n    effect: deny\n---\n# Reviewer\n\n## Composition\n",
  )
  writeFileSync(
    path.join(root, ".opencode", "commands", "sample.md"),
    "---\ndescription: Run sample coordination\nagent: sample-coordinator\nsubagent: false\n---\nRun the coordinator.\n",
  )
  writeFileSync(path.join(root, "target.md"), "# Target\n")
  writeFileSync(
    path.join(root, "AGENTS.md"),
    "# Rules\n\n## Agent orchestration\n\n### Intent → skill mapping\n\n| Intent | Skills |\n|---|---|\n| Sample | `sample-skill` |\n\n### Execution model\n",
  )
  return root
}

test("accepts a valid skills, agents, command, and Markdown link setup", () => {
  const root = fixture()
  try {
    assert.deepEqual(validateEnvironment(root), [])
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})

test("reports invalid skill identity, unresolved agent, broken link, and fences", () => {
  const root = fixture()
  try {
    writeFileSync(
      path.join(root, ".agents", "skills", "sample-skill", "SKILL.md"),
      "---\nname: wrong-name\ndescription: Missing a matching name.\n---\n# Skill\n",
    )
    writeFileSync(
      path.join(root, ".opencode", "commands", "sample.md"),
      "---\ndescription: Broken command\nagent: missing-agent\n---\n# Command\n### Jump\nSee [missing](nope.md).\n```js\n",
    )
    writeFileSync(path.join(root, "AGENTS.md"), "# Rules\n\nSee `../missing-inline.md`.\n")
    const errors = validateEnvironment(root)
    assert.ok(errors.some((error) => error.includes("sample-skill") && error.includes("name")))
    assert.ok(errors.some((error) => error.includes("missing-agent")))
    assert.ok(errors.some((error) => error.includes("nope.md")))
    assert.ok(errors.some((error) => error.includes("missing-inline.md") && error.includes("broken inline path")))
    assert.ok(errors.some((error) => error.includes("fence")))
    assert.ok(errors.some((error) => error.includes("heading level jump")))
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})

test("requires coordinators to deny undeclared subagents and commands to run them in-session", () => {
  const root = fixture()
  try {
    const coordinatorPath = path.join(root, ".opencode", "agents", "sample-coordinator.md")
    writeFileSync(
      coordinatorPath,
      "---\nname: sample-coordinator\nmode: primary\ndescription: Coordinates sample work.\n---\n# Coordinator\n\n## Composition\n",
    )
    const commandPath = path.join(root, ".opencode", "commands", "sample.md")
    writeFileSync(
      commandPath,
      "---\ndescription: Run sample coordination\nagent: sample-coordinator\nsubagent: true\n---\nRun it.\n",
    )
    const errors = validateEnvironment(root)
    assert.ok(errors.some((error) => error.includes("sample-coordinator") && error.includes("deny")))
    assert.ok(errors.some((error) => error.includes("sample.md") && error.includes("subagent: false")))

    writeFileSync(path.join(root, ".opencode", "agents", "sample-coordinator.md"),
      "---\nname: sample-coordinator\nmode: primary\ndescription: Coordinates sample work.\npermissions:\n  - action: subagent\n    resource: \"*\"\n    effect: deny\n  - action: subagent\n    resource: sample-reviewer\n    effect: allow\n---\n# Coordinator\n\n## Composition\n",
    )
    writeFileSync(path.join(root, ".opencode", "commands", "sample.md"),
      "---\ndescription: Run sample coordination\nagent: sample-coordinator\nsubagent: false\n---\nRun it.\n",
    )
    writeFileSync(path.join(root, ".opencode", "opencode.json"), JSON.stringify({
      agents: { build: { permissions: [] }, plan: { permissions: [] } },
    }))
    assert.ok(validateEnvironment(root).some((error) => error.includes("build") && error.includes("deny subagent")))
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})

test("requires every installed skill to appear in the intent map and rejects unknown entries", () => {
  const root = fixture()
  try {
    writeFileSync(
      path.join(root, "AGENTS.md"),
      "# Rules\n\n## Agent orchestration\n\n### Intent → skill mapping\n\n| Intent | Skills |\n|---|---|\n| Other | `missing-skill` |\n\n### Execution model\n",
    )
    const errors = validateEnvironment(root)
    assert.ok(errors.some((error) => error.includes("sample-skill") && error.includes("missing from intent map")))
    assert.ok(errors.some((error) => error.includes("missing-skill") && error.includes("unknown skill")))
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})
