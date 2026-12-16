#!/usr/bin/env node

// Deterministic, no-network routing evals adapted from the upstream
// agent-skills Tier 2 runner. This does not call a model.

import { existsSync, readFileSync, readdirSync } from "node:fs"
import path from "node:path"
import { fileURLToPath } from "node:url"

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "../..")
const SKILLS_DIR = path.join(ROOT, ".agents", "skills")
const CASES_DIR = path.join(ROOT, ".agents", "evals", "cases")
const MIN_POSITIVE = 3
const MIN_NEGATIVE = 2
const COLLISION_WARN = 0.5
const COLLISION_ERROR = 0.75

const STOP_WORDS = new Set([
  "a", "an", "and", "any", "are", "as", "at", "be", "before", "by", "for",
  "from", "in", "into", "is", "it", "its", "my", "need", "needs", "of", "on",
  "or", "our", "so", "that", "them", "this", "to", "use", "want", "we", "when",
  "with", "you", "your", "help", "me", "i",
])

function stem(token) {
  for (const suffix of ["ally", "ing", "ed", "es", "al"]) {
    if (token.length > suffix.length + 3 && token.endsWith(suffix)) {
      token = token.slice(0, -suffix.length)
      break
    }
  }
  if (token.length > 3 && token.endsWith("s") && !token.endsWith("ss")) token = token.slice(0, -1)
  if (token.length > 4 && token.endsWith("e")) token = token.slice(0, -1)
  if (token.length > 4 && token.at(-1) === token.at(-2) && !"aeiou".includes(token.at(-1))) {
    token = token.slice(0, -1)
  }
  if (token.length > 3 && token.endsWith("y")) token = `${token.slice(0, -1)}i`
  return token
}

function tokenize(text) {
  return text
    .toLowerCase()
    .replace(/[^a-z0-9\s-]/g, " ")
    .split(/[\s-]+/)
    .filter((token) => token.length > 2 && !STOP_WORDS.has(token))
    .map(stem)
}

function termFrequency(tokens) {
  const counts = new Map()
  for (const token of tokens) counts.set(token, (counts.get(token) ?? 0) + 1)
  return counts
}

function buildCorpus(skills) {
  const documents = new Map()
  for (const skill of skills) {
    const nameTokens = tokenize(skill.name.replaceAll("-", " "))
    const tokens = [...nameTokens, ...nameTokens, ...tokenize(skill.description)]
    documents.set(skill.name, termFrequency(tokens))
  }

  const documentFrequency = new Map()
  for (const tf of documents.values()) {
    for (const term of tf.keys()) {
      documentFrequency.set(term, (documentFrequency.get(term) ?? 0) + 1)
    }
  }
  const idf = (term) => Math.log(1 + documents.size / (1 + (documentFrequency.get(term) ?? 0)))
  return { documents, idf }
}

function vector(tf, idf) {
  return new Map([...tf].map(([term, frequency]) => [term, frequency * idf(term)]))
}

function cosine(left, right) {
  let dot = 0
  let leftNorm = 0
  let rightNorm = 0
  for (const [term, weight] of left) {
    leftNorm += weight * weight
    const rightWeight = right.get(term)
    if (rightWeight) dot += weight * rightWeight
  }
  for (const weight of right.values()) rightNorm += weight * weight
  if (leftNorm === 0 || rightNorm === 0) return 0
  return dot / (Math.sqrt(leftNorm) * Math.sqrt(rightNorm))
}

function rankWithCorpus(prompt, corpus) {
  const promptVector = vector(termFrequency(tokenize(prompt)), corpus.idf)
  return [...corpus.documents].map(([name, tf]) => ({
    name,
    score: cosine(promptVector, vector(tf, corpus.idf)),
  })).sort((a, b) => b.score - a.score)
}

export function rankSkills(prompt, skills) {
  return rankWithCorpus(prompt, buildCorpus(skills))
}

function validTriggerList(value) {
  return Array.isArray(value) && value.every((entry) =>
    entry && typeof entry.prompt === "string" && entry.prompt.trim().length > 0)
}

export function evaluateRouting(skills, cases, { minRank1 = null } = {}) {
  const errors = []
  const warnings = []
  const corpus = buildCorpus(skills)
  const skillNames = new Set(skills.map((skill) => skill.name))
  let passed = 0
  let positives = 0
  let negatives = 0
  let rank1 = 0

  for (const skill of skills) {
    if (!cases.some((item) => item.file === `${skill.name}.json`)) {
      errors.push(`${skill.name}: no eval case file (.agents/evals/cases/${skill.name}.json)`)
    }
  }

  for (const item of cases) {
    if (item.parseError) {
      errors.push(`${item.file}: invalid JSON — ${item.parseError}`)
      continue
    }
    const data = item.data
    const expected = item.file.replace(/\.json$/, "")
    if (data.skill_name !== expected) {
      errors.push(`${item.file}: skill_name "${data.skill_name}" does not match filename`)
    }
    if (!skillNames.has(expected)) {
      errors.push(`${item.file}: no skill named ${expected}`)
      continue
    }

    const positive = data.trigger?.positive
    const negative = data.trigger?.negative
    if (!validTriggerList(positive)) errors.push(`${item.file}: trigger.positive must be a list of non-empty prompts`)
    if (!validTriggerList(negative)) errors.push(`${item.file}: trigger.negative must be a list of non-empty prompts`)
    if (!validTriggerList(positive) || !validTriggerList(negative)) continue

    for (const trigger of positive) {
      positives++
      const topK = trigger.top_k ?? 3
      if (!Number.isInteger(topK) || topK < 1 || topK > skills.length) {
        errors.push(`${item.file}: invalid top_k ${topK}; expected an integer from 1 to ${skills.length}`)
        continue
      }
      const ranking = rankWithCorpus(trigger.prompt, corpus)
      const index = ranking.findIndex((entry) => entry.name === expected)
      const score = ranking[index]?.score ?? 0
      if (index === 0 && score > 0) rank1++
      if (score > 0 && index >= 0 && index < topK) {
        passed++
      } else if (score === 0) {
        errors.push(`${expected}: positive prompt shares no vocabulary with its description: "${trigger.prompt}"`)
      } else {
        const top = ranking.filter((entry) => entry.score > 0).slice(0, 3)
          .map((entry) => `${entry.name} (${entry.score.toFixed(2)})`).join(", ")
        errors.push(`${expected}: positive prompt ranked #${index + 1} (need top ${topK}); top 3: ${top}`)
      }
    }

    for (const trigger of negative) {
      negatives++
      const ranking = rankWithCorpus(trigger.prompt, corpus)
      const selfIndex = ranking.findIndex((entry) => entry.name === expected)
      const selfScore = ranking[selfIndex]?.score ?? 0
      let ok = true
      if (selfIndex === 0 && selfScore > 0) {
        errors.push(`${expected}: ranked #1 for a negative prompt: "${trigger.prompt}"`)
        ok = false
      }
      if (trigger.owner) {
        if (!skillNames.has(trigger.owner)) {
          errors.push(`${item.file}: negative prompt declares unknown owner "${trigger.owner}"`)
          ok = false
        } else {
          const ownerIndex = ranking.findIndex((entry) => entry.name === trigger.owner)
          const ownerScore = ranking[ownerIndex]?.score ?? 0
          if (ownerScore === 0 || ownerIndex > selfIndex) {
            errors.push(`${expected}: owner ${trigger.owner} does not outrank it for negative prompt: "${trigger.prompt}"`)
            ok = false
          }
        }
      }
      if (ok) passed++
    }

    if (positive.length < MIN_POSITIVE || negative.length < MIN_NEGATIVE) {
      errors.push(`${expected}: needs at least ${MIN_POSITIVE} positive and ${MIN_NEGATIVE} negative prompts; found ${positive.length}/${negative.length}`)
    }
  }

  const names = [...corpus.documents.keys()]
  for (let leftIndex = 0; leftIndex < names.length; leftIndex++) {
    for (let rightIndex = leftIndex + 1; rightIndex < names.length; rightIndex++) {
      const leftName = names[leftIndex]
      const rightName = names[rightIndex]
      const similarity = cosine(
        vector(corpus.documents.get(leftName), corpus.idf),
        vector(corpus.documents.get(rightName), corpus.idf),
      )
      if (similarity >= COLLISION_ERROR) {
        errors.push(`description collision: ${leftName} ↔ ${rightName} (${Math.round(similarity * 100)}% similar)`)
      } else if (similarity >= COLLISION_WARN) {
        warnings.push(`description overlap: ${leftName} ↔ ${rightName} (${Math.round(similarity * 100)}% similar)`)
      }
    }
  }

  const rank1Rate = positives === 0 ? 0 : (rank1 / positives) * 100
  if (minRank1 !== null && rank1Rate < minRank1) {
    errors.push(`rank-1 rate ${rank1Rate.toFixed(0)}% is below required ${minRank1}%`)
  }

  return { errors, warnings, passed, positives, negatives, rank1, rank1Rate }
}

function loadSkills(root) {
  const skillsDir = path.join(root, ".agents", "skills")
  if (!existsSync(skillsDir)) return []
  return readdirSync(skillsDir, { withFileTypes: true })
    .filter((entry) => entry.isDirectory())
    .sort((a, b) => a.name.localeCompare(b.name))
    .flatMap((entry) => {
      const file = path.join(skillsDir, entry.name, "SKILL.md")
      if (!existsSync(file)) return []
      const source = readFileSync(file, "utf8")
      const frontmatter = source.match(/^---[ \t]*\r?\n([\s\S]*?)\r?\n---[ \t]*(?:\r?\n|$)/)
      if (!frontmatter) return []
      const name = frontmatter[1].match(/^name:\s*(.+)$/m)?.[1]?.trim()
      const description = frontmatter[1].match(/^description:\s*(.+)$/m)?.[1]?.trim()
      return name && description ? [{ name, description }] : []
    })
}

function loadCases(root) {
  const casesDir = path.join(root, ".agents", "evals", "cases")
  if (!existsSync(casesDir)) return []
  return readdirSync(casesDir).filter((file) => file.endsWith(".json")).sort().map((file) => {
    try {
      return { file, data: JSON.parse(readFileSync(path.join(casesDir, file), "utf8")) }
    } catch (error) {
      return { file, parseError: error.message }
    }
  })
}

export function runSkillEvals(root = ROOT, options = {}) {
  return evaluateRouting(loadSkills(root), loadCases(root), options)
}

function main(args = process.argv.slice(2)) {
  let minRank1 = null
  const rankIndex = args.indexOf("--min-rank1")
  if (rankIndex !== -1) {
    const raw = args[rankIndex + 1]
    minRank1 = Number(raw)
    if (raw === undefined || raw === "" || !Number.isFinite(minRank1) || minRank1 < 0 || minRank1 > 100) {
      console.error("--min-rank1 must be a number from 0 to 100")
      process.exitCode = 1
      return
    }
  }

  const skills = loadSkills(ROOT)
  const cases = loadCases(ROOT)
  const report = evaluateRouting(skills, cases, { minRank1 })
  console.log(`Running deterministic skill routing evals: ${skills.length} skills, ${cases.length} case files`)
  for (const warning of report.warnings) console.warn(`WARN: ${warning}`)
  for (const error of report.errors) console.error(`FAIL: ${error}`)
  console.log(`${report.passed} checks passed; ${report.errors.length} failure(s), ${report.warnings.length} warning(s)`)
  console.log(`rank-1: ${report.rank1Rate.toFixed(0)}% (${report.rank1}/${report.positives} positive prompts)`)
  if (report.errors.length > 0) process.exitCode = 1
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) main()
