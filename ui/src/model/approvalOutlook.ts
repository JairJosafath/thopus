// What other approval rules do to the changes that wait for a person now (#994). Rules count at once: a change
// that no rule holds any more merges. The operator then asks the new rules about the change's files, its labels
// and its size, and the page has none of them: only which rule holds it and why, in the Task's status. So the
// answer is "merges", "waits" or, where that doesn't settle it, "maybe", and never one of the first two on a
// guess. approvalOutlook.test.ts tries that against the rules themselves (internal/model ApprovalFor).

import { sha256 } from '../lib/sha256'
import { LABEL_PROBLEM } from '../k8s/crews'
import {
  findCondition,
  LABEL_CREW,
  type ApprovalRule,
  type Crew,
  type Problem,
  type Task,
  type Unit,
} from '../k8s/types'
import { coversPaths, matchesPath } from './approvalRules'

/** A text as Go's %q writes it, or undefined for one with a character that Go escapes in a way of its own. */
function quoted(text: string): string | undefined {
  return /^[ \p{L}\p{M}\p{N}\p{P}\p{S}]*$/u.test(text) ? `"${text.replace(/[\\"]/g, '\\$&')}"` : undefined
}

/** The operator's name for a list of rules (internal/model ApprovalRulesKey); undefined when it can't be told. */
export function rulesKey(rules: ApprovalRule[]): string | undefined {
  if (!rules.length) return ''
  let text = ''
  for (const r of rules) {
    const lists = [r.paths ?? [], r.labels ?? []].map((list) => list.map(quoted))
    if (lists.flat().includes(undefined)) return undefined
    const [paths, labels] = lists.map((list) => `[${list.join(' ')}]`)
    text += `${paths} ${labels} ${r.changedLinesOver ?? 0} "${r.require}"\n`
  }
  return sha256(text).slice(0, 16)
}

/** A text's bytes, in an order that is theirs, as Go sorts. */
const bytes = (text: string) => String.fromCharCode(...new TextEncoder().encode(text))

/** The operator's name for the labels that go on asking for a person (HeldLabelsKey). */
export function heldKey(labels: string[]): string | undefined {
  if (!labels.length) return ''
  const all = [...labels].sort((a, b) => (bytes(a) < bytes(b) ? -1 : 1))
  const text = all.map(quoted)
  return text.includes(undefined) ? undefined : `+${sha256(text.join('')).slice(0, 16)}`
}

/** The labels the Task's condition says ask for a person; undefined when it can't be read. */
export function heldLabels(task: Task): string[] | undefined {
  const condition = findCondition(task.status?.conditions, 'LabelsAskForPerson')
  if (!condition) return []
  const list = condition.message?.match(/, seen on the issue: (.*)$/s)?.[1]
  try {
    return list ? (JSON.parse(`[${list}]`) as string[]) : undefined
  } catch {
    return undefined
  }
}

const RECORD = 'factory.thopus.io/problem-crew-defaults'

/**
 * Whether a crew takes its app's rules (NextCrewDefaults): it has none, or still those the app gave it. Any
 * other rules are its own. `unknown` when its rules can't be told from the app's here.
 */
export function followsApp(crew: Crew): 'follows' | 'own' | 'unknown' {
  const key = rulesKey(crew.spec.approval ?? [])
  if (key === '') return 'follows'
  let last: unknown
  try {
    last = (JSON.parse(crew.metadata.annotations?.[RECORD] ?? '{}') as { approval?: unknown } | null)?.approval
  } catch {
    // A record that can't be read records nothing: the rules are the crew's own.
  }
  if (!last) return 'own'
  if (key === undefined) return 'unknown'
  return key === last ? 'follows' : 'own'
}

/** The crews of an app's parts: those it made, which may follow its rules, and those with rules of their own. */
export function crewsOf(problem: Problem, units: Unit[], crews: Crew[]): Record<'follows' | 'own' | 'unknown', Crew[]> {
  const parts = units.filter((u) => u.spec.problemRef?.name === problem.metadata.name).map((u) => u.metadata.name)
  const out = { follows: [] as Crew[], own: [] as Crew[], unknown: [] as Crew[] }
  for (const crew of crews) {
    if (crew.metadata.labels?.[LABEL_PROBLEM] === problem.metadata.name) out[followsApp(crew)].push(crew)
    // One a person wrote for a part of it never gets the app's.
    else if (parts.includes(crew.spec.unitRef.name)) out.own.push(crew)
  }
  return out
}

/** The changes of a crew that wait for a person, and that nobody approved yet. */
export const waitingOf = (crew: Crew, tasks: Task[]) =>
  tasks.filter(
    (t) =>
      t.status?.phase === 'AwaitingApproval' &&
      t.spec.kind !== 'Spec' &&
      !t.status.approval?.approvedBy &&
      t.metadata.labels?.[LABEL_CREW] === crew.metadata.name,
  )

export type Outcome = 'merges' | 'waits' | 'maybe'

/** What a new list of rules does to the changes that wait now. */
export interface Outlook {
  /** Those that merge, and those of which it isn't known. */
  merges: Task[]
  maybe: Task[]
  /** The changes that wait couldn't be read, and the new rules let some merge that the old ones hold. */
  unread: boolean
}

/** What `next` in place of an app's rules `was` does to the changes of its crews that wait. */
export function appOutlook(
  was: ApprovalRule[],
  next: ApprovalRule[],
  crews: Record<'follows' | 'unknown', Crew[]>,
  tasks: Task[] | undefined,
): Outlook {
  const out: Outlook = { merges: [], maybe: [], unread: !tasks && !holdsAll(was, next) }
  for (const crew of crews.follows)
    for (const task of waitingOf(crew, tasks ?? [])) {
      const outcome = outcomeOf(task, crew.spec.approval ?? [], next)
      if (outcome !== 'waits') out[outcome].push(task)
    }
  for (const crew of crews.unknown) out.maybe.push(...waitingOf(crew, tasks ?? []))
  return out
}

const person = (rule: ApprovalRule) => rule.require === 'Person'
const same = (a: ApprovalRule, b: ApprovalRule) => JSON.stringify(a) === JSON.stringify(b)

/**
 * Whether what the old rule at `at` held is held by the new rules for sure: the rule is still there, and before
 * it is no rule asking for less that wasn't before it already.
 */
function keepsRule(old: ApprovalRule[], at: number, next: ApprovalRule[]): boolean {
  const now = next.findIndex((r) => same(r, old[at]))
  const before = old.slice(0, at)
  return now >= 0 && next.slice(0, now).every((r) => person(r) || before.some((o) => same(o, r)))
}

/** Whether no change that the old rules hold can merge by the new ones, whatever it changes. */
export function holdsAll(old: ApprovalRule[], next: ApprovalRule[]): boolean {
  return old.every((r, i) => !person(r) || keepsRule(old, i, next))
}

/** What is known of a waiting change, from the rule that holds it and those before it that didn't. */
interface Facts {
  /** Whether the Git host listed its files: with too many, any rule that is for the change holds, in any order. */
  listed: boolean
  /** The file that waits, when the reason names it. */
  file?: string
  /** The file is under one of these; none is any file. */
  under: string[]
  /** The file is under none of these. */
  notUnder: string[]
  /** Whether a label is, or was, on its issue; undefined when that isn't known. */
  label: (label: string) => boolean | undefined
  /** It changes more lines than `over`, and at most `most`. */
  over: number
  most: number
}

const UNLISTED = /, and the pull request (?:lists no changed file|changes more files than the Git host lists)$/

/** Whether what the Task's status says is these rules' answer, with these labels held. */
function answers(task: Task, old: ApprovalRule[], held: string[]): boolean {
  const [rules, labels] = [rulesKey(old), heldKey(held)]
  return Boolean(rules) && labels !== undefined && task.status?.approval?.rules === `${rules}${labels}`
}

function factsOf(task: Task, old: ApprovalRule[], held: string[]): Facts | undefined {
  const approval = task.status?.approval
  const at = (approval?.rule ?? 0) - 1
  if (!old[at] || !person(old[at])) return undefined
  const rule = old[at]
  const reason = approval?.reason ?? ''
  const listed = !UNLISTED.test(reason)
  // The labels the operator watches: the rest it doesn't name. The status/ ones it moves itself.
  const watched = new Set(old.filter(person).flatMap((r) => r.labels ?? []))
  const label = (l: string) =>
    held.includes(l) ? true : watched.has(l) && !l.startsWith('status/') ? false : undefined
  const on = (r: ApprovalRule) => !r.labels?.length || r.labels.some((l) => label(l))
  const facts: Facts = { listed, under: [], notUnder: [], label, over: rule.changedLinesOver ?? 0, most: Infinity }
  if (listed && rule.paths?.length) {
    facts.under = rule.paths
    const tail = reason.split(' asks for a person for ')
    const file = tail.length === 2 && reason.length < 1000 && !/; |, as the issue had /.test(tail[1]) ? tail[1] : ''
    if (file && rule.paths.some((p) => matchesPath(p, file))) facts.file = file
  }
  for (const r of old.slice(0, at)) {
    // One asking for less that is for the change by its label may have been passed over: it says nothing.
    if (!person(r) && (!listed || r.labels?.length)) continue
    if (!on(r)) continue
    const lines = r.changedLinesOver ?? 0
    if (lines <= facts.over) {
      if (listed) facts.notUnder.push(...(r.paths ?? []))
    } else if (!listed || !r.paths?.length || r.paths.some((p) => facts.file && matchesPath(p, facts.file)))
      facts.most = Math.min(facts.most, lines)
  }
  return facts
}

/** Whether a rule is for the change; undefined when that isn't known. */
function isFor(rule: ApprovalRule, facts: Facts): boolean | undefined {
  const lines = rule.changedLinesOver ?? 0
  const size = lines <= facts.over ? true : lines >= facts.most ? false : undefined
  const by = (rule.labels ?? []).map(facts.label)
  const label = !by.length || by.includes(true) ? true : by.includes(undefined) ? undefined : false
  return size === false || label === false ? false : size && label
}

/** Whether a rule matches the file that waits. */
function matches(rule: ApprovalRule, facts: Facts): boolean | undefined {
  const { paths = [] } = rule
  if (!paths.length) return true
  if (facts.file) return paths.some((p) => matchesPath(p, facts.file!))
  if (facts.under.length && coversPaths(paths, facts.under)) return true
  return facts.notUnder.length && coversPaths(facts.notUnder, paths) ? false : undefined
}

/** What a waiting change does once `next` are its crew's rules instead of `old`. */
export function outcomeOf(task: Task, old: ApprovalRule[], next: ApprovalRule[]): Outcome {
  if (!next.length) return 'merges'
  // The first rule, for every file of every change: nothing makes an exception of it.
  if (person(next[0]) && !next[0].paths?.length && !next[0].labels?.length && !next[0].changedLinesOver) return 'waits'
  // An answer of other rules or labels, which the operator is about to ask again, says nothing.
  const held = heldLabels(task)
  if (!held || !answers(task, old, held)) return 'maybe'
  if (task.status?.approval?.raisedByReviewer) return raisedOutcome(old, next)
  const facts = factsOf(task, old, held)
  if (!facts) return 'maybe'
  if (keepsRule(old, task.status!.approval!.rule! - 1, next)) return 'waits'
  let ends = false
  for (const rule of next) {
    const applies = isFor(rule, facts)
    if (applies === false) continue
    if (person(rule)) {
      if (applies && !ends && (!facts.listed || matches(rule, facts))) return 'waits'
      continue
    }
    if (facts.listed && matches(rule, facts) !== false) ends = true
  }
  // Any file of the change may be under any path, so only a rule that isn't for the change is out of the way.
  for (const rule of next) {
    if (!person(rule)) {
      if (facts.listed && !rule.labels?.length && !rule.paths?.length && isFor(rule, facts)) return 'merges'
    } else if (isFor(rule, facts) !== false) return 'maybe'
  }
  return 'merges'
}

/**
 * A change its rules left to the reviewer, who called it high-risk. It goes on waiting while the rules leave it
 * to the reviewer or to a person, and merges when they ask for nobody: only a rule that asks for nobody and that
 * wasn't there, or that another one kept from counting, can do that.
 */
function raisedOutcome(old: ApprovalRule[], next: ApprovalRule[]): Outcome {
  const spares = next.filter((r) => r.require === 'None')
  if (!spares.length) return 'waits'
  const reached = !old.some((r) => r.require === 'Reviewer')
  return reached && spares.every((r) => old.some((o) => same(o, r))) ? 'waits' : 'maybe'
}
