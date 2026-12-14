import { test } from "node:test"
import assert from "node:assert/strict"
import { evaluateRouting, rankSkills } from "./run-skill-evals.mjs"

const skills = [
  {
    name: "debugging-and-error-recovery",
    description: "Debug failing behavior, reproduce errors, find root causes, and add regression tests.",
  },
  {
    name: "documentation-and-adrs",
    description: "Write architecture decisions, ADRs, README files, and API documentation.",
  },
]

const cases = [
  {
    file: "debugging-and-error-recovery.json",
    data: {
      skill_name: "debugging-and-error-recovery",
      trigger: {
        positive: [
          { prompt: "Debug this failing test and find the root cause", top_k: 1 },
          { prompt: "Reproduce this error and fix it with a regression test", top_k: 1 },
          { prompt: "Something broke; localize the failure and debug it", top_k: 1 },
        ],
        negative: [
          { prompt: "Write an architecture decision record", owner: "documentation-and-adrs" },
          { prompt: "Update the README with the new service design", owner: "documentation-and-adrs" },
        ],
      },
    },
  },
  {
    file: "documentation-and-adrs.json",
    data: {
      skill_name: "documentation-and-adrs",
      trigger: {
        positive: [
          { prompt: "Write an architecture decision record for this change", top_k: 1 },
          { prompt: "Document the API and update the README", top_k: 1 },
          { prompt: "Record the architecture decision and alternatives", top_k: 1 },
        ],
        negative: [
          { prompt: "Debug this failing test and find the root cause", owner: "debugging-and-error-recovery" },
          { prompt: "Reproduce the error and add a regression test", owner: "debugging-and-error-recovery" },
        ],
      },
    },
  },
]

test("ranks the intended skill first for signature prompts", () => {
  assert.equal(rankSkills("Debug this failing test and find the root cause", skills)[0].name,
    "debugging-and-error-recovery")
  assert.equal(rankSkills("Write an architecture decision record for this change", skills)[0].name,
    "documentation-and-adrs")
})

test("passes positive top-k and pairwise negative-owner routing cases", () => {
  const report = evaluateRouting(skills, cases)
  assert.deepEqual(report.errors, [])
  assert.equal(report.positives, 6)
  assert.equal(report.negatives, 4)
  assert.equal(report.rank1, 6)
})

test("rejects a positive prompt routed outside top-k and an unknown negative owner", () => {
  const changed = structuredClone(cases)
  changed[0].data.trigger.positive[0].prompt = "Write architecture decisions and API documentation"
  changed[0].data.trigger.negative[0].owner = "missing-skill"
  const report = evaluateRouting(skills, changed)
  assert.ok(report.errors.some((error) => error.includes("positive prompt")))
  assert.ok(report.errors.some((error) => error.includes("unknown owner")))
})

test("reports missing case coverage, malformed case names, and insufficient triggers", () => {
  const incomplete = [
    {
      file: "documentation-and-adrs.json",
      data: {
        skill_name: "wrong-name",
        trigger: { positive: [], negative: [] },
      },
    },
  ]
  const report = evaluateRouting(skills, incomplete)
  assert.ok(report.errors.some((error) => error.includes("no eval case file")))
  assert.ok(report.errors.some((error) => error.includes("does not match filename")))
  assert.ok(report.errors.some((error) => error.includes("needs at least")))
})

test("flags highly similar skill descriptions", () => {
  const similar = [
    { name: "api-contracts", description: "Design stable API contracts and interfaces for modules." },
    { name: "api-contracts-v2", description: "Design stable API contracts and interfaces for modules." },
  ]
  const report = evaluateRouting(similar, [])
  assert.ok(report.errors.some((error) => error.includes("collision")))
})
