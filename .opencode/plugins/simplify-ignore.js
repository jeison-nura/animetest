// simplify-ignore — OpenCode V2 plugin.
//
// Hides blocks marked with `simplify-ignore-start` / `simplify-ignore-end` from
// the model, and blocks edits that would rewrite them. Unlike the Claude Code
// hook this is ported from, it never mutates files on disk: masking happens in
// the tool result, so a crash can never leave placeholders behind.
//
// Fail-open by design: any unexpected event shape leaves the tool call alone.

import { readFile, realpath } from "node:fs/promises"
import path from "node:path"
import { Plugin } from "@opencode/plugin"
import {
  touchesProtectedCode,
  editTouchesProtectedBlock,
  lostProtectedHashes,
  hasProtectedBlock,
  isDocPath,
  maskToolResult,
} from "./lib/simplify-ignore-core.mjs"

class ProtectedCodeError extends Error {
  constructor(message) {
    super(message)
    this.name = "ProtectedCodeError"
  }
}

function pathOf(input) {
  return input?.filePath ?? input?.path ?? input?.file ?? null
}

function isWithin(root, target) {
  const relative = path.relative(root, target)
  return relative === "" || (!relative.startsWith(`..${path.sep}`) && relative !== ".." && !path.isAbsolute(relative))
}

async function readProjectFile(file, projectRoot) {
  try {
    const requested = path.isAbsolute(file) ? file : path.resolve(projectRoot, file)
    const target = await realpath(requested)
    if (!isWithin(projectRoot, target)) return null
    return { target, content: await readFile(target, "utf8") }
  } catch {
    return null
  }
}

async function denyEdit(event, projectRoot) {
  const input = event.input ?? {}
  const file = pathOf(input)
  if (isDocPath(file)) return
  const oldText = input.oldString ?? input.old_string ?? ""
  const newText = input.newString ?? input.new_string ?? ""
  if (touchesProtectedCode(oldText, newText)) {
    throw new ProtectedCodeError(
      "simplify-ignore: this edit touches a protected block or its placeholder. " +
        "Protected code is hidden from the model by design. Change code outside " +
        "the block, or ask the user to remove the simplify-ignore markers.",
    )
  }
  if (!file || !oldText) return

  const existing = await readProjectFile(file, projectRoot)
  if (existing && editTouchesProtectedBlock(existing.content, oldText)) {
    throw new ProtectedCodeError(
      "simplify-ignore: this edit overlaps a protected block in the current file. " +
        "Change code outside the block, or ask the user to remove its markers.",
    )
  }
}

async function denyWrite(event, projectRoot) {
  const input = event.input ?? {}
  const file = pathOf(input)
  const next = input.content ?? input.text ?? ""
  if (!file || isDocPath(file) || typeof next !== "string" || !next) return

  const existing = await readProjectFile(file, projectRoot)
  if (!existing) return // new file, external path, or unreadable: nothing protected to guard
  const { target, content: previous } = existing
  if (!hasProtectedBlock(previous)) return

  const lost = lostProtectedHashes(previous, next)
  if (lost.length === 0) return
  throw new ProtectedCodeError(
    `simplify-ignore: this write would delete ${lost.length} protected block(s) ` +
      `in ${target}. Use the edit tool for changes outside the block; ` +
      `rewriting the whole file cannot preserve code the model never saw.`,
  )
}

export default Plugin.define({
  id: "simplify-ignore",
  async setup(ctx) {
    const projectRoot = await realpath(ctx.location.directory)

    await ctx.tool.hook("execute.before", async (event) => {
      try {
        if (event.tool === "edit") await denyEdit(event, projectRoot)
        if (event.tool === "write") await denyWrite(event, projectRoot)
      } catch (error) {
        if (error instanceof ProtectedCodeError) throw error
        // Fail-open: a guard bug must not block normal edits.
      }
    })

    await ctx.tool.hook("execute.after", (event) => {
      try {
        if (event.tool !== "read") return
        if (event.status && event.status !== "completed") return
        const file = pathOf(event.input)
        if (!file || isDocPath(file)) return
        const masked = maskToolResult(event.result)
        if (masked.changed) event.result = masked.value
      } catch {
        // Fail-open: never break a read because masking failed.
      }
    })
  },
})
