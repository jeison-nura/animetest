import { test } from "node:test"
import assert from "node:assert/strict"
import {
  hasProtectedBlock,
  maskProtectedBlocks,
  protectedBlocks,
  touchesProtectedCode,
  lostProtectedHashes,
  isDocPath,
  maskToolResult,
  editTouchesProtectedBlock,
} from "./simplify-ignore-core.mjs"

const sample = `const a = 1
/* simplify-ignore-start: perf-critical */
const b = unrolled()
const c = unrolledToo()
/* simplify-ignore-end */
const d = 4
`

test("detects a protected block", () => {
  assert.equal(hasProtectedBlock(sample), true)
  assert.equal(hasProtectedBlock("const a = 1\n"), false)
  assert.equal(hasProtectedBlock(undefined), false)
})

test("masks a block into one placeholder line and keeps the rest", () => {
  const masked = maskProtectedBlocks(sample)
  assert.match(masked, /\/\* BLOCK_[0-9a-f]{8}: perf-critical \*\//)
  assert.equal(masked.includes("unrolled()"), false)
  assert.equal(masked.includes("const a = 1"), true)
  assert.equal(masked.includes("const d = 4"), true)
  assert.equal(masked.split("\n").length, 4)
})

test("masking is idempotent", () => {
  const once = maskProtectedBlocks(sample)
  assert.equal(maskProtectedBlocks(once), once)
})

test("preserves comment style per marker", () => {
  const py = "# simplify-ignore-start\nx = 1\n# simplify-ignore-end\n"
  assert.match(maskProtectedBlocks(py), /^# BLOCK_[0-9a-f]{8}$/m)

  const html = "<!-- simplify-ignore-start -->\n<p>x</p>\n<!-- simplify-ignore-end -->\n"
  assert.match(maskProtectedBlocks(html), /<!-- BLOCK_[0-9a-f]{8} -->/)
})

test("an unterminated block stays visible", () => {
  const open = "/* simplify-ignore-start */\nconst x = 1\n"
  assert.equal(maskProtectedBlocks(open), open)
  assert.deepEqual(protectedBlocks(open), [])
})

test("blocks are hashed by content", () => {
  const [block] = protectedBlocks(sample)
  assert.match(block.hash, /^[0-9a-f]{8}$/)
  assert.equal(block.reason, "perf-critical")
  assert.equal(block.startLine, 2)
  assert.equal(block.endLine, 5)
})

test("edits touching markers or placeholders are flagged", () => {
  assert.equal(touchesProtectedCode("/* simplify-ignore-start */"), true)
  assert.equal(touchesProtectedCode("const x = 1", "/* BLOCK_de115a1d */"), true)
  assert.equal(touchesProtectedCode("const x = 1"), false)
})

test("lost protected hashes are reported", () => {
  const maskedStripped = "const a = 1\nconst d = 4\n"
  assert.equal(lostProtectedHashes(sample, maskedStripped).length, 1)
  assert.deepEqual(lostProtectedHashes(sample, sample), [])
  assert.deepEqual(lostProtectedHashes("const a = 1\n", "const b = 2\n"), [])
})

test("reports deletion when identical protected blocks appear more than once", () => {
  const repeated = [sample, sample].join("\n")
  assert.equal(lostProtectedHashes(repeated, sample).length, 1)
})

test("docs are exempt so they can quote the markers", () => {
  assert.equal(isDocPath("docs/notes.md"), true)
  assert.equal(isDocPath("README.MDX"), true)
  assert.equal(isDocPath("src/loop.ts"), false)
  assert.equal(isDocPath(undefined), false)
})

test("marker-like text in quoted strings is not treated as a block", () => {
  const source = [
    'const start = "/* simplify-ignore-start */"',
    'const end = "/* simplify-ignore-end */"',
  ].join("\n")
  assert.deepEqual(protectedBlocks(source), [])
  assert.equal(maskProtectedBlocks(source), source)
})

test("tool results are cloned and protected text is masked recursively", () => {
  const result = Object.freeze({
    title: "src/example.ts",
    output: sample,
    metadata: Object.freeze({ nested: Object.freeze(["safe", sample]) }),
  })
  const masked = maskToolResult(result)
  assert.equal(masked.changed, true)
  assert.notEqual(masked.value, result)
  assert.equal(masked.value.output.includes("unrolled()"), false)
  assert.equal(masked.value.metadata.nested[0], "safe")
  assert.equal(masked.value.metadata.nested[1].includes("unrolled()"), false)
  assert.equal(result.output, sample)
})

test("tool result masking preserves identity when nothing changes", () => {
  const result = Object.freeze({ output: "no protected block" })
  assert.deepEqual(maskToolResult(result), { value: result, changed: false })
})

test("masks line-numbered read-tool output", () => {
  const output = [
    "Read file src/example.ts, lines 1-5",
    "1: const before = true",
    "2: ",
    "3: /* simplify-ignore-start: perf-critical */",
    "4: const protectedValue = 'hidden'",
    "5: /* simplify-ignore-end */",
    "6: const after = true",
  ].join("\n")
  const masked = maskToolResult({ output })
  assert.equal(masked.changed, true)
  assert.equal(masked.value.output.includes("protectedValue"), false)
  assert.match(masked.value.output, /3: \/\* BLOCK_[0-9a-f]{8}: perf-critical \*\//)
})

test("detects edits inside a protected block without requiring marker text", () => {
  assert.equal(editTouchesProtectedBlock(sample, "const b = unrolled()"), true)
  assert.equal(editTouchesProtectedBlock(sample, "const a = 1"), false)
  assert.equal(editTouchesProtectedBlock(sample, "const a = 1\n/* simplify-ignore-start"), true)
  assert.equal(editTouchesProtectedBlock("const x = 1", "const x = 1"), false)
  assert.equal(editTouchesProtectedBlock(sample, ""), false)
})
