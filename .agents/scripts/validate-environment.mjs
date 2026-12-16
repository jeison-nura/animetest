#!/usr/bin/env node

import { existsSync, readFileSync, readdirSync } from "node:fs"
import path from "node:path"
import { fileURLToPath } from "node:url"

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "../..")

function walk(directory) {
  if (!existsSync(directory)) return []
  return readdirSync(directory, { withFileTypes: true })
    .sort((a, b) => a.name.localeCompare(b.name))
    .flatMap((entry) => {
      const fullPath = path.join(directory, entry.name)
      if (entry.isDirectory()) return walk(fullPath)
      return entry.isFile() ? [fullPath] : []
    })
}

function frontmatter(file, errors, root = ROOT) {
  const text = readFileSync(file, "utf8")
  const lines = text.split(/\r?\n/)
  if (lines[0]?.trim() !== "---") {
    errors.push(`${relative(file, root)}: missing YAML frontmatter`)
    return { fields: {}, body: text }
  }

  const end = lines.findIndex((line, index) => index > 0 && line.trim() === "---")
  if (end < 0) {
    errors.push(`${relative(file, root)}: unclosed YAML frontmatter`)
    return { fields: {}, body: text }
  }

  const yaml = lines.slice(1, end)
  const fields = {}
  for (const line of yaml) {
    const match = line.match(/^([A-Za-z_][\w-]*):\s*(.*)$/)
    if (match) fields[match[1]] = unquote(match[2].trim())
  }
  return { fields, yaml, body: lines.slice(end + 1).join("\n") }
}

function unquote(value) {
  if (value.length >= 2 && ((value.startsWith('"') && value.endsWith('"')) || (value.startsWith("'") && value.endsWith("'")))) {
    return value.slice(1, -1)
  }
  return value
}

function relative(file, root = ROOT) {
  return path.relative(root, file).split(path.sep).join("/")
}

function parsePermissions(yaml = []) {
  const permissions = []
  let current = null
  for (const line of yaml) {
    if (/^\s*-\s+action:\s*/.test(line)) {
      if (current) permissions.push(current)
      current = { action: line.replace(/^\s*-\s+action:\s*/, "").trim() }
    } else if (current) {
      const match = line.match(/^\s+(resource|effect):\s*(.*)$/)
      if (match) current[match[1]] = unquote(match[2].trim())
    }
  }
  if (current) permissions.push(current)
  return permissions
}

function checkMarkdown(files, errors, root = ROOT) {
  const linkPattern = /\[[^\]]*\]\(([^)]+)\)/g
  for (const file of files) {
    const text = readFileSync(file, "utf8")
    const lines = text.split(/\r?\n/)
    const fences = lines.filter((line) => /^\s*```/.test(line)).length
    if (fences % 2 !== 0) errors.push(`${relative(file, root)}: unbalanced code fence`)

    let inFence = false
    let previousHeading = 0
    for (let index = 0; index < lines.length; index++) {
      const line = lines[index]
      if (/^\s*```/.test(line)) {
        inFence = !inFence
        continue
      }
      if (inFence) continue
      const heading = line.match(/^ {0,3}(#{1,6})\s+/)
      if (heading) {
        const level = heading[1].length
        if (previousHeading > 0 && level > previousHeading + 1) {
          errors.push(`${relative(file, root)}:${index + 1}: heading level jump (h${previousHeading} to h${level})`)
        }
        previousHeading = level
      }
      for (const match of line.matchAll(linkPattern)) {
        const raw = match[1].trim()
        if (!raw || /^(?:https?:|mailto:|data:|#)/i.test(raw)) continue
        let destination
        try {
          destination = decodeURIComponent(raw.split(/[?#]/, 1)[0].replace(/^<|>$/g, ""))
        } catch {
          errors.push(`${relative(file, root)}:${index + 1}: malformed Markdown link encoding: ${raw}`)
          continue
        }
        if (!destination) continue
        const target = path.resolve(path.dirname(file), destination)
        if (!existsSync(target)) {
          errors.push(`${relative(file, root)}:${index + 1}: broken Markdown link: ${raw}`)
        }
      }
    }
  }
}

function checkInlinePaths(files, root, errors) {
  const pathExtensions = /\.(?:md|mdx|sh|mjs|js|ts|tsx|json|jsonc|ya?ml)$/i
  for (const file of files) {
    const lines = readFileSync(file, "utf8").split(/\r?\n/)
    let inFence = false
    for (let index = 0; index < lines.length; index++) {
      const line = lines[index]
      if (/^\s*```/.test(line)) {
        inFence = !inFence
        continue
      }
      if (inFence) continue

      for (const match of line.matchAll(/`([^`\n]+)`/g)) {
        const token = match[1].trim()
        if (!token || /\s|[<>*\[\]]/.test(token)) continue
        const candidate = token.split("#", 1)[0]
        const rooted = [".agents/", ".opencode/", ".github/workflows/"].some((prefix) => candidate.startsWith(prefix))
        const isRelative = /^(?:\.\.\/|\.\/|skills\/|references\/)/.test(candidate)
        if ((!rooted && !isRelative) || !pathExtensions.test(candidate)) continue
        const target = rooted
          ? path.resolve(root, candidate)
          : path.resolve(path.dirname(file), candidate)
        if (!existsSync(target)) {
          errors.push(`${relative(file, root)}:${index + 1}: broken inline path: ${token}`)
        }
      }
    }
  }
}

function checkIntentMap(root, skillIDs, errors) {
  const file = path.join(root, "AGENTS.md")
  if (!existsSync(file)) {
    errors.push("AGENTS.md: required to map user intent to the installed skills")
    return
  }
  const text = readFileSync(file, "utf8")
  const heading = "### Intent → skill mapping"
  const start = text.indexOf(heading)
  if (start < 0) {
    errors.push("AGENTS.md: missing ### Intent → skill mapping")
    return
  }
  const bodyStart = start + heading.length
  const nextHeading = text.indexOf("\n### ", bodyStart)
  const section = text.slice(bodyStart, nextHeading < 0 ? text.length : nextHeading)
  const mapped = new Set([...section.matchAll(/`([a-z0-9]+(?:-[a-z0-9]+)+)`/g)].map((match) => match[1]))

  for (const id of mapped) {
    if (!skillIDs.has(id)) errors.push(`AGENTS.md: intent map references unknown skill: ${id}`)
  }
  for (const id of skillIDs) {
    if (!mapped.has(id)) errors.push(`AGENTS.md: skill missing from intent map: ${id}`)
  }
}

function validateEnvironment(root = ROOT) {
  const errors = []
  const skillsRoot = path.join(root, ".agents", "skills")
  const agentsRoot = path.join(root, ".opencode", "agents")
  const commandsRoot = path.join(root, ".opencode", "commands")
  const agents = new Map()
  const skillIDs = new Set()
  const markdownFiles = [path.join(root, "AGENTS.md")].filter(existsSync)
  const configFile = path.join(root, ".opencode", "opencode.json")

  if (!existsSync(configFile)) {
    errors.push(".opencode/opencode.json: required to enforce coordinator-only subagent access")
  } else {
    try {
      const config = JSON.parse(readFileSync(configFile, "utf8"))
      for (const id of ["build", "plan"]) {
        const permissions = config.agents?.[id]?.permissions
        const denied = Array.isArray(permissions) && permissions.some(
          (rule) => rule.action === "subagent" && rule.resource === "*" && rule.effect === "deny",
        )
        if (!denied) {
          errors.push(`.opencode/opencode.json: built-in ${id} must deny subagent "*"; use /dev or /release to delegate`)
        }
      }
    } catch (error) {
      errors.push(`.opencode/opencode.json: invalid JSON (${error.message})`)
    }
  }

  for (const directory of walk(skillsRoot).filter((entry) => path.basename(entry) === "SKILL.md")) {
    const skillID = path.basename(path.dirname(directory))
    const parsed = frontmatter(directory, errors, root)
    markdownFiles.push(directory)
    skillIDs.add(skillID)
    if (parsed.fields.name !== skillID) {
      errors.push(`${relative(directory, root)}: name must match skill directory (${skillID})`)
    }
    if (!parsed.fields.description) errors.push(`${relative(directory, root)}: description is required`)
    if (parsed.fields.description?.length > 1024) {
      errors.push(`${relative(directory, root)}: description exceeds 1024 characters`)
    }
  }

  checkIntentMap(root, skillIDs, errors)

  for (const file of walk(agentsRoot).filter((entry) => entry.endsWith(".md"))) {
    const id = path.relative(agentsRoot, file).replaceAll(path.sep, "/").replace(/\.md$/, "")
    const parsed = frontmatter(file, errors, root)
    markdownFiles.push(file)
    agents.set(id, parsed)
    if (parsed.fields.name !== id) errors.push(`${relative(file, root)}: name must match agent ID (${id})`)
    if (!parsed.fields.description) errors.push(`${relative(file, root)}: description is required`)
    if (!new Set(["primary", "subagent", "all"]).has(parsed.fields.mode)) {
      errors.push(`${relative(file, root)}: mode must be primary, subagent, or all`)
    }

    const permissions = parsePermissions(parsed.yaml)
    const subagentRules = permissions.filter((rule) => rule.action === "subagent")
    const wildcardDeny = subagentRules.some((rule) => rule.resource === "*" && rule.effect === "deny")
    if (parsed.fields.mode === "all" && !wildcardDeny) {
      errors.push(`${relative(file, root)}: specialist agents must deny subagent: "*"`)
    }
    if (parsed.fields.mode === "all" && subagentRules.some((rule) => rule.effect === "allow")) {
      errors.push(`${relative(file, root)}: specialist agents may not allow spawning subagents`)
    }
    if (id.endsWith("-coordinator")) {
      if (parsed.fields.mode !== "primary") errors.push(`${relative(file, root)}: coordinators must use mode: primary`)
      if (!wildcardDeny) errors.push(`${relative(file, root)}: coordinators must deny subagent: "*" before allowlisting specialists`)
      if (!/^## Composition\s*$/m.test(parsed.body)) errors.push(`${relative(file, root)}: missing ## Composition`)
      if (!subagentRules.some((rule) => rule.effect === "allow" && rule.resource && rule.resource !== "*")) {
        errors.push(`${relative(file, root)}: coordinators must allowlist at least one specialist`)
      }
    }
  }

  for (const [id, parsed] of agents) {
    const subagentRules = parsePermissions(parsed.yaml).filter((rule) => rule.action === "subagent")
    if (parsed.fields.mode === "primary" && !id.endsWith("-coordinator") && subagentRules.some((rule) => rule.effect === "allow")) {
      errors.push(`${relative(path.join(agentsRoot, `${id}.md`), root)}: only coordinators may allow subagent spawning`)
    }
    if (!id.endsWith("-coordinator")) continue
    for (const rule of subagentRules.filter((entry) => entry.effect === "allow" && entry.resource !== "*")) {
      const specialist = agents.get(rule.resource)
      if (!specialist) {
        errors.push(`${relative(path.join(agentsRoot, `${id}.md`), root)}: allowlisted specialist does not exist: ${rule.resource}`)
      } else if (specialist.fields.mode !== "all" && specialist.fields.mode !== "subagent") {
        errors.push(`${relative(path.join(agentsRoot, `${id}.md`), root)}: allowlisted agent must support subagent mode: ${rule.resource}`)
      }
    }
  }

  for (const file of walk(commandsRoot).filter((entry) => entry.endsWith(".md"))) {
    const parsed = frontmatter(file, errors, root)
    markdownFiles.push(file)
    if (!parsed.fields.description) errors.push(`${relative(file, root)}: command description is required`)
    if (parsed.fields.subagent && !new Set(["true", "false"]).has(parsed.fields.subagent)) {
      errors.push(`${relative(file, root)}: subagent must be true or false`)
    }
    if (parsed.fields.agent) {
      const agent = agents.get(parsed.fields.agent)
      if (!agent) {
        errors.push(`${relative(file, root)}: configured agent does not exist: ${parsed.fields.agent}`)
      } else {
        if (agent.fields.mode === "primary" && parsed.fields.subagent !== "false") {
          errors.push(`${relative(file, root)}: command selecting a coordinator must set subagent: false`)
        }
      }
    }
  }

  for (const directory of [path.join(root, ".agents"), path.join(root, ".opencode")]) {
    for (const file of walk(directory)) {
      if (file.endsWith(".md") && !markdownFiles.includes(file)) markdownFiles.push(file)
    }
  }
  const uniqueMarkdownFiles = [...new Set(markdownFiles)]
  checkMarkdown(uniqueMarkdownFiles, errors, root)
  checkInlinePaths(uniqueMarkdownFiles, root, errors)
  return errors
}

function main() {
  const errors = validateEnvironment()
  if (errors.length === 0) {
    console.log("Agent environment validation passed.")
    return
  }
  console.error(`Agent environment validation failed (${errors.length} issue${errors.length === 1 ? "" : "s"}):`)
  for (const error of errors) console.error(`- ${error}`)
  process.exitCode = 1
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) main()

export { validateEnvironment }
