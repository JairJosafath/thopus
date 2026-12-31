// What waits for a person (#994, "Approval rules" of docs/plans/done/everyday-settings-in-the-ui.md): a list of
// approval rules as five switches and rules of one's own. For each file the first rule that fits counts
// (internal/model/approval.go), so the order is part of the list. A rule nobody touched is never written anew:
// every step here hands the same object on, so it comes back byte for byte.

import type { ApprovalRequirement, ApprovalRule, Unit } from '../k8s/types'
import { choicesOf } from './choices'
import { titleOf } from './describe'

/** The CRD's caps. */
export const MAX_RULES = 16
const MAX_ITEMS = 16
const MAX_PATH = 256
const MAX_LABEL = 100
const MAX_LINES = 2147483647

export const RISK_LABEL = 'risk/high'
export const USUAL_LINES = 400
const DOCS = '*.md'

export type SwitchKey = 'everything' | 'dependencies' | 'risk' | 'lines' | 'docs'
export const SWITCHES: SwitchKey[] = ['everything', 'dependencies', 'risk', 'lines', 'docs']

const NODE = ['*package.json', '*package-lock.json']
const PYTHON = ['*pyproject.toml', '*uv.lock']
const GO = ['*go.mod', '*go.sum']
/** The files with the dependencies of a part, by the framework it was made from (templates/). */
const DEPENDENCIES: Record<string, string[]> = {
  'python-fastapi': PYTHON,
  'python-cli': PYTHON,
  'node-cli': NODE,
  'react-vite': NODE,
  'vscode-extension': NODE,
  'go-cli': GO,
  'go-kubebuilder': GO,
  'aws-lambda-ts': NODE,
  'aws-ec2-ts': NODE,
  'aws-fargate-ts': NODE,
  'aws-static-site-ts': NODE,
  'aws-queue-ts': NODE,
  'aws-schedule-ts': NODE,
  'aws-event-ts': NODE,
  'aws-lambda-go': [...GO, ...NODE],
  'aws-lambda-py': [...PYTHON, ...NODE],
  'godot-web': [],
  hello: [],
  'hello-html': [],
}
const ALL_DEPENDENCIES = [...NODE, ...PYTHON, ...GO]

export interface DependencyFiles {
  /** The patterns, each with * in front, as parts may share a repository. */
  files: string[]
  /** The parts made from something this page doesn't know: their files are to be added by hand. */
  unknown: string[]
}

/** The files with the dependencies of an app's parts; of all there are, while it has no parts. */
export function dependencyFiles(units: Unit[]): DependencyFiles {
  if (!units.length) return { files: ALL_DEPENDENCIES, unknown: [] }
  const known = units.map((u) => ({ unit: u, files: DEPENDENCIES[choicesOf(u).framework ?? ''] }))
  return {
    files: ALL_DEPENDENCIES.filter((f) => known.some((k) => k.files?.includes(f))),
    unknown: known.filter((k) => !k.files).map((k) => titleOf(k.unit)),
  }
}

const rank = (require: ApprovalRequirement) => (require === 'Person' ? 2 : require === 'None' ? 0 : 1)
const paths = (rule: ApprovalRule) => rule.paths ?? []
const labels = (rule: ApprovalRule) => rule.labels ?? []
const lines = (rule: ApprovalRule) => rule.changedLinesOver ?? 0
const only = (rule: ApprovalRule, field?: 'paths' | 'labels' | 'lines') =>
  Boolean(paths(rule).length) === (field === 'paths') &&
  Boolean(labels(rule).length) === (field === 'labels') &&
  Boolean(lines(rule)) === (field === 'lines')

export const sameRules = (a: ApprovalRule[], b: ApprovalRule[]) => JSON.stringify(a) === JSON.stringify(b)

/** Whether the rule is exactly the switch's. */
function is(key: SwitchKey, rule: ApprovalRule): boolean {
  switch (key) {
    case 'everything':
      return rule.require === 'Person' && only(rule)
    case 'dependencies':
      return rule.require === 'Person' && only(rule, 'paths') && paths(rule).every((p) => ALL_DEPENDENCIES.includes(p))
    case 'risk':
      return rule.require === 'Person' && only(rule, 'labels') && labels(rule).join('\n') === RISK_LABEL
    case 'lines':
      return rule.require === 'Person' && only(rule, 'lines')
    case 'docs':
      return rule.require === 'None' && only(rule, 'paths') && paths(rule).join('\n') === DOCS
  }
}

/** Where each switch's rule is in the list: a switch without one is off, and every other rule is one's own. */
export function switchesIn(rules: ApprovalRule[]): Partial<Record<SwitchKey, number>> {
  const out: Partial<Record<SwitchKey, number>> = {}
  const weaker = rules.findIndex((r) => r.require !== 'Person')
  for (const key of SWITCHES) {
    const i = rules.findIndex((r) => is(key, r))
    // After a rule that asks for less, "everything" is only what is left: a rule of one's own.
    if (i >= 0 && !(key === 'everything' && weaker >= 0 && weaker < i)) out[key] = i
  }
  return out
}

/** The rules no switch shows, by their place in the list. */
export function ownRules(rules: ApprovalRule[]): number[] {
  const shown = Object.values(switchesIn(rules))
  return rules.map((_, i) => i).filter((i) => !shown.includes(i))
}

function insert(rules: ApprovalRule[], at: number, rule: ApprovalRule): ApprovalRule[] {
  return [...rules.slice(0, at), rule, ...rules.slice(at)]
}

/** The list with a new rule before the first that asks for less, so it isn't hidden by one. */
export function addRule(rules: ApprovalRule[], rule: ApprovalRule): ApprovalRule[] {
  const at = rules.findIndex((r) => rank(r.require) < rank(rule.require))
  return insert(rules, at < 0 ? rules.length : at, rule)
}

export const removeRule = (rules: ApprovalRule[], at: number) => rules.filter((_, i) => i !== at)

/** The list with one rule changed: in its place, unless it now asks something else of the change. */
export function changeRule(rules: ApprovalRule[], at: number, rule: ApprovalRule): ApprovalRule[] {
  if (sameRules([rules[at]], [rule])) return rules
  if (rules[at].require !== rule.require) return addRule(removeRule(rules, at), rule)
  return rules.map((r, i) => (i === at ? rule : r))
}

/** The list with the rule at `at` put before the one at `before`. */
export const putBefore = (rules: ApprovalRule[], at: number, before: number) =>
  insert(removeRule(rules, at), before, rules[at])

/**
 * The list with a switch turned on. A rule that was there when the page read the list (`was`) comes back as it
 * was and where it was; a new one goes where it counts.
 */
export function turnOn(rules: ApprovalRule[], key: SwitchKey, was: ApprovalRule[], files: string[]): ApprovalRule[] {
  const old = switchesIn(was)[key]
  if (old !== undefined) {
    const later = was.slice(old + 1).find((r) => rules.includes(r))
    if (later) return insert(rules, rules.indexOf(later), was[old])
    if (was[old].require !== 'Person') return [...rules, was[old]]
    const before = was.slice(0, old).filter((r) => rules.includes(r))
    return insert(rules, before.length ? rules.indexOf(before[before.length - 1]) + 1 : 0, was[old])
  }
  switch (key) {
    case 'everything':
      return [{ require: 'Person' }, ...rules]
    case 'dependencies': {
      const rule: ApprovalRule = { paths: files, require: 'Person' }
      const { everything } = switchesIn(rules)
      return insert(rules, everything === undefined ? 0 : everything + 1, rule)
    }
    case 'risk':
      return addRule(rules, { labels: [RISK_LABEL], require: 'Person' })
    case 'lines':
      return addRule(rules, { changedLinesOver: USUAL_LINES, require: 'Person' })
    case 'docs':
      return [...rules, { paths: [DOCS], require: 'None' }]
  }
}

export function turnOff(rules: ApprovalRule[], key: SwitchKey): ApprovalRule[] {
  const at = switchesIn(rules)[key]
  return at === undefined ? rules : removeRule(rules, at)
}

/** The dependency files the app's parts have and the switch's rule leaves out, as after a new part. */
export function missingFiles(rules: ApprovalRule[], files: string[]): string[] {
  const at = switchesIn(rules).dependencies
  return at === undefined ? [] : files.filter((f) => !paths(rules[at]).includes(f))
}

/** The pattern as * alone writes it: a folder is everything in it. */
const glob = (pattern: string) => (pattern.endsWith('/') ? `${pattern}*` : pattern)

/** Whether a text fits a pattern in which * is any run of characters. */
function fits(pattern: string, text: string): boolean {
  const [first, ...rest] = pattern.split('*')
  if (!rest.length) return pattern === text
  if (!text.startsWith(first)) return false
  let at = first.length
  const last = rest.pop()!
  for (const part of rest) {
    const i = text.indexOf(part, at)
    if (i < 0) return false
    at = i + part.length
  }
  return text.length - at >= last.length && text.endsWith(last)
}

/** Whether a file is under a path of a rule (internal/model MatchesPath). */
export const matchesPath = (pattern: string, file: string) => fits(glob(pattern), file) || fits(pattern, file)

/** Whether every file of `inner` is one of `outer`; no paths are every file. Never wrongly yes. */
export function coversPaths(outer: string[], inner: string[]): boolean {
  if (!outer.length) return true
  // A * of the inner one can only be matched by a * of the outer one, so it stands as a letter no path has.
  return inner.length > 0 && inner.every((p) => outer.some((q) => fits(glob(q), glob(p).replaceAll('*', '\u0000'))))
}

/** Whether some file fits both patterns. */
function meet(a: string, b: string): boolean {
  const [p, q] = [glob(a), glob(b)]
  // row[j]: whether what is left of p and q.slice(j) have a text in common.
  let row = Array.from({ length: q.length + 1 }, (_, j) => /^\**$/.test(q.slice(j)))
  for (let i = p.length - 1; i >= 0; i--) {
    const next = new Array<boolean>(q.length + 1)
    for (let j = q.length; j >= 0; j--) {
      const [x, y] = [p[i], q[j]]
      next[j] =
        x === '*'
          ? row[j] || (j < q.length && next[j + 1])
          : j < q.length && (y === '*' ? next[j + 1] || row[j] : x === y && row[j + 1])
    }
    row = next
  }
  return row[0]
}
const meetPaths = (a: string[], b: string[]) => !a.length || !b.length || a.some((p) => b.some((q) => meet(p, q)))

export interface Hidden {
  /** The earlier rule. */
  by: number
  /** Whether nothing is left for the later one, or only some of its files go to the earlier one. */
  whole: boolean
}

/**
 * The earlier rule that keeps a rule from counting: for all it is for, or, where the rule asks for a person and
 * the earlier one for less, for some. Two rules that ask the same hide nothing worth a word.
 */
export function hiddenBy(rules: ApprovalRule[], at: number): Hidden | undefined {
  const rule = rules[at]
  const earlier = rules.slice(0, at).map((r, by) => ({ r, by }))
  const whole = earlier.find(
    ({ r }) =>
      coversPaths(paths(r), paths(rule)) &&
      lines(r) <= lines(rule) &&
      // A label that asks for less counts only when a person put it on, so such a rule never takes all.
      (!labels(r).length ||
        (r.require === 'Person' && labels(rule).length > 0 && labels(rule).every((l) => labels(r).includes(l)))),
  )
  if (whole) return { by: whole.by, whole: true }
  if (rule.require !== 'Person') return undefined
  const part = earlier.find(({ r }) => r.require !== 'Person' && meetPaths(paths(r), paths(rule)))
  return part && { by: part.by, whole: false }
}

const or = (items: string[]) =>
  items.length < 2 ? items.join('') : `${items.slice(0, -1).join(', ')} or ${items[items.length - 1]}`

/** What a rule is for, in words. */
export function forWords(rule: ApprovalRule): string {
  const of = [
    ...(lines(rule) ? [`of more than ${lines(rule)} lines`] : []),
    ...(labels(rule).length ? [`with the label ${or(labels(rule))}`] : []),
  ].join(' ')
  if (paths(rule).length) return `${or(paths(rule))}${of ? `, in a change ${of}` : ''}`
  return of ? `A change ${of}` : 'Every change'
}

export const ASKS: Record<ApprovalRequirement, string> = {
  Person: 'waits for you',
  Reviewer: 'needs only the reviewer',
  None: 'needs nobody: green checks are enough',
}

/** A rule of one's own as its form has it: a path or a label on each line. */
export interface RuleText {
  paths: string
  labels: string
  lines: string
  require: ApprovalRequirement
}

export const textOf = (rule: ApprovalRule): RuleText => ({
  paths: paths(rule).join('\n'),
  labels: labels(rule).join('\n'),
  lines: lines(rule) ? String(lines(rule)) : '',
  require: rule.require,
})

export type RuleFaults = Partial<Record<'paths' | 'labels' | 'lines', string>>

const listOf = (text: string) => [
  ...new Set(
    text
      .split('\n')
      .map((l) => l.trim())
      .filter(Boolean),
  ),
]

/** A number of lines as typed, or why it isn't one. */
export function linesOf(text: string): number | string {
  const n = Number(text.trim())
  return /^\d+$/.test(text.trim()) && n >= 1 && n <= MAX_LINES ? n : 'Write a whole number, 1 or more.'
}

/** The rule a form holds, or what is wrong with it. What the form didn't change of `was` stays as it is. */
export function readRule(text: RuleText, was?: ApprovalRule): { rule: ApprovalRule } | { faults: RuleFaults } {
  const before = was && textOf(was)
  const faults: RuleFaults = {}
  const out: ApprovalRule = { ...was, require: text.require }
  if (text.paths !== before?.paths) {
    const list = listOf(text.paths)
    if (list.length > MAX_ITEMS) faults.paths = `At most ${MAX_ITEMS} in one rule.`
    else if (list.some((p) => p.startsWith('/')))
      faults.paths = 'A path starts at the top of the repository, with no /.'
    else if (list.some((p) => p.length > MAX_PATH)) faults.paths = `A path has at most ${MAX_PATH} characters.`
    else if (list.length) out.paths = list
    else delete out.paths
  }
  if (text.labels !== before?.labels) {
    const list = listOf(text.labels)
    if (list.length > MAX_ITEMS) faults.labels = `At most ${MAX_ITEMS} in one rule.`
    else if (list.some((l) => l.length > MAX_LABEL)) faults.labels = `A label has at most ${MAX_LABEL} characters.`
    else if (list.length) out.labels = list
    else delete out.labels
  }
  if (text.lines !== before?.lines) {
    const n = text.lines.trim() ? linesOf(text.lines) : 0
    if (typeof n === 'string') faults.lines = n
    else if (n) out.changedLinesOver = n
    else delete out.changedLinesOver
  }
  if (Object.keys(faults).length) return { faults }
  // Field by field as the API keeps them.
  const { paths: p, labels: l, changedLinesOver: c, require } = out
  return { rule: { ...(p && { paths: p }), ...(l && { labels: l }), ...(c && { changedLinesOver: c }), require } }
}
