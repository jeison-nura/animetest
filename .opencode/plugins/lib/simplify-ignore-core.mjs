// Pure helpers for the simplify-ignore plugin.
// No OpenCode imports here so the logic can be unit-tested with `node --test`.

import { createHash } from "node:crypto"

const START = /^\s*(?:\d+:\s*)?(?:\/\/|#|\/\*|<!--)\s*simplify-ignore-start\b/
const END = /^\s*(?:\d+:\s*)?(?:\/\/|#|\/\*|<!--)\s*simplify-ignore-end\b/
const PLACEHOLDER = /BLOCK_([0-9a-f]{8})/

export { START, END, PLACEHOLDER as PLACEHOLDER_RE }

export function hasProtectedBlock(text) {
  if (typeof text !== "string") return false
  const lines = text.split("\n")
  return lines.some((line) => START.test(line)) && lines.some((line) => END.test(line))
}

function detectStyle(markerLine) {
  const s = markerLine.trim().replace(/^\d+:\s*/, "")
  if (s.startsWith("<!--")) return { open: "<!-- ", close: " -->" }
  if (s.startsWith("//")) return { open: "// ", close: "" }
  if (s.startsWith("#")) return { open: "# ", close: "" }
  return { open: "/* ", close: " */" }
}

function reasonOf(markerLine) {
  const idx = markerLine.indexOf("simplify-ignore-start")
  const rest = markerLine.slice(idx + "simplify-ignore-start".length)
  const m = rest.match(/^[^\S\n]*:[^\S\n]*(.*)$/)
  if (!m) return ""
  return m[1].replace(/\s*(\*\/|-->)\s*$/, "").trim()
}

function hashOf(raw) {
  return createHash("sha256").update(raw).digest("hex").slice(0, 8)
}

/**
 * Split a text into protected blocks.
 * Returns [{ hash, reason, raw, startLine, endLine }] with 1-based line numbers.
 * An unterminated block is ignored (fail-open: content stays visible).
 */
export function protectedBlocks(text) {
  if (typeof text !== "string") return []
  const lines = text.split("\n")
  const blocks = []
  let current = null
  lines.forEach((line, i) => {
    if (!current && START.test(line)) {
      current = { startLine: i + 1, lines: [line], reason: reasonOf(line) }
      return
    }
    if (current) {
      current.lines.push(line)
      if (END.test(line)) {
        const raw = current.lines.join("\n")
        blocks.push({
          hash: hashOf(raw),
          reason: current.reason,
          raw,
          startLine: current.startLine,
          endLine: i + 1,
        })
        current = null
      }
    }
  })
  return blocks
}

/**
 * Replace each protected block with a single placeholder line.
 * Idempotent: already-masked text is returned unchanged.
 */
export function maskProtectedBlocks(text) {
  if (!hasProtectedBlock(text)) return text
  const lines = text.split("\n")
  const out = []
  let current = null

  for (const line of lines) {
    if (!current && START.test(line)) {
      current = { lines: [line], reason: reasonOf(line), style: detectStyle(line) }
      continue
    }
    if (current) {
      current.lines.push(line)
      if (END.test(line)) {
        const hash = hashOf(current.lines.join("\n"))
        const prefix = (current.lines[0].match(/^\s*(?:\d+:\s*)?/) || [""])[0]
        const label = current.reason ? `: ${current.reason}` : ""
        out.push(`${prefix}${current.style.open}BLOCK_${hash}${label}${current.style.close}`)
        current = null
      }
      continue
    }
    out.push(line)
  }

  // Unterminated block: keep the original lines rather than hiding code that
  // has no end marker.
  if (current) out.push(...current.lines)
  return out.join("\n")
}

/** True when an edit targets protected code or the markers themselves. */
export function touchesProtectedCode(...strings) {
  return strings.some(
    (s) => typeof s === "string" && (START.test(s) || END.test(s) || PLACEHOLDER.test(s)),
  )
}

/** True when an exact edit's old text overlaps a protected block in the file. */
export function editTouchesProtectedBlock(source, oldString) {
  if (typeof source !== "string" || typeof oldString !== "string" || !oldString) return false
  const blocks = protectedBlocks(source)
  if (blocks.length === 0) return false

  const lines = source.split("\n")
  const lineOffsets = []
  let offset = 0
  for (const line of lines) {
    lineOffsets.push(offset)
    offset += line.length + 1
  }

  const ranges = blocks.map((block) => ({
    start: lineOffsets[block.startLine - 1],
    end: lineOffsets[block.endLine - 1] + lines[block.endLine - 1].length,
  }))

  let searchFrom = 0
  while (searchFrom <= source.length - oldString.length) {
    const start = source.indexOf(oldString, searchFrom)
    if (start < 0) return false
    const end = start + oldString.length
    if (ranges.some((range) => start < range.end && end > range.start)) return true
    searchFrom = start + 1
  }
  return false
}

/** Docs may legitimately quote the markers; the guard is for code files. */
export function isDocPath(filePath) {
  if (typeof filePath !== "string") return false
  return /\.(md|mdx|txt|rst|adoc)$/i.test(filePath)
}

/** Clone a serializable tool result while masking protected text fields. */
export function maskToolResult(value) {
  const seen = new WeakMap()

  function visit(current) {
    if (typeof current === "string") {
      if (!hasProtectedBlock(current)) return { value: current, changed: false }
      return { value: maskProtectedBlocks(current), changed: true }
    }
    if (current === null || typeof current !== "object") {
      return { value: current, changed: false }
    }
    if (seen.has(current)) return { value: seen.get(current), changed: false }

    if (Array.isArray(current)) {
      const clone = []
      seen.set(current, clone)
      let changed = false
      for (const item of current) {
        const result = visit(item)
        clone.push(result.value)
        changed = result.changed || changed
      }
      return { value: changed ? clone : current, changed }
    }

    const prototype = Object.getPrototypeOf(current)
    if (prototype !== Object.prototype && prototype !== null) {
      return { value: current, changed: false }
    }

    const clone = Object.create(prototype)
    seen.set(current, clone)
    let changed = false
    for (const [key, child] of Object.entries(current)) {
      const result = visit(child)
      clone[key] = result.value
      changed = result.changed || changed
    }
    return { value: changed ? clone : current, changed }
  }

  return visit(value)
}

/** Hashes present in `before` that are missing from `after`. */
export function lostProtectedHashes(before, after) {
  const remaining = new Map()
  for (const block of protectedBlocks(after)) {
    remaining.set(block.hash, (remaining.get(block.hash) ?? 0) + 1)
  }

  const lost = []
  for (const block of protectedBlocks(before)) {
    const count = remaining.get(block.hash) ?? 0
    if (count === 0) {
      lost.push(block.hash)
    } else {
      remaining.set(block.hash, count - 1)
    }
  }
  return lost
}
