// What a part promises (#994, Unit.spec.operations): how much data may be lost, how fast it must be back, who is
// told, and how long backups are kept and where they are copied. What the page shows is what the operator resolved:
// status.operations, the block infra/operations.ts was last rendered with, every field filled in; before the
// scaffold records it, the spec as written, with nothing filled in. The defaults are the operator's
// (model.ResolveOperations), and this keeps no copy of them (#1210). A change reaches the code by a pull request the
// operator opens and merges, and `standing` says where that is. Pure, and read only from the resources.

import type { CatalogEntry, Condition, DeployTarget, Operations, Unit } from '../k8s/types'
import { findCondition } from '../k8s/types'
import { choicesOf } from './choices'
import { tierOf } from './deploys'

export type PromiseKey = 'rpo' | 'rto' | 'email' | 'days' | 'region'

/** Each promise and its place in the spec. operations.test.ts holds them to the CRD. */
export const PROMISES = {
  rpo: { label: 'Data that may be lost', at: ['recovery', 'rpo'] },
  rto: { label: 'Back within', at: ['recovery', 'rto'] },
  email: { label: 'Who is told', at: ['alerts', 'email'] },
  days: { label: 'Daily backups', at: ['backups', 'retentionDays'] },
  region: { label: 'Copies elsewhere', at: ['backups', 'copyToRegion'] },
} as const satisfies Record<PromiseKey, { label: string; at: readonly [string, string] }>
const KEYS = Object.keys(PROMISES) as PromiseKey[]

/** A block's fields as text, '' for one left out: what the form holds. */
export type Promises = Record<PromiseKey, string>

export function promisesOf(block: Operations | undefined): Promises {
  return {
    rpo: block?.recovery?.rpo ?? '',
    rto: block?.recovery?.rto ?? '',
    email: block?.alerts?.email ?? '',
    days: String(block?.backups?.retentionDays ?? ''),
    region: block?.backups?.copyToRegion ?? '',
  }
}

const count = (n: number, one: string) => `${n} ${one}${n === 1 ? '' : 's'}`

/** "15 minutes" for 15m; a text of another shape as it is written. */
export function timeWords(time: string): string {
  const [, n, unit] = /^(\d+)([mhd])$/.exec(time) ?? []
  return unit ? count(Number(n), { m: 'minute', h: 'hour', d: 'day' }[unit]!) : time
}

/** How long, for a number of days: "90 days", "7 years" for whole ones. */
function daysWords(days: string): string {
  const n = Number(days)
  return n >= 365 && n % 365 === 0 ? count(n / 365, 'year') : count(n, 'day')
}

/** The words for a promise that is said; '' is one that isn't. */
export function promiseWords(key: PromiseKey, value: string): string {
  if (key === 'email') return value || 'Nobody'
  if (key === 'region') return value || 'None'
  if (!value) return 'As thopus sets it'
  if (key === 'days') return Number(value) ? `Kept ${daysWords(value)}` : 'None'
  return key === 'rpo' ? `At most ${timeWords(value)}` : timeWords(value)
}

export interface PromiseRow {
  key: PromiseKey
  label: string
  value: string
  /** True when the part leaves it out, so its value is the operator's default. */
  isDefault: boolean
  /** The words for what was asked since, while the code doesn't have it. */
  next?: string
}

/** Where the last change is on its way into the code. */
export interface Standing {
  text: string
  /** A person looks at it, or it is only on its way or there. */
  tone: 'fault' | 'way' | 'done'
  pullRequest?: { url: string; number?: number }
  /** The operator's own words, for Advanced. */
  detail?: string
}

export interface OperationsView {
  /** Whether the part's stack reads the block. A stack that doesn't has it only as somebody wrote it. */
  read: boolean
  /** Why the page can't change it, though the stack reads it. */
  fixed?: string
  rows: PromiseRow[]
  standing?: Standing
}

/**
 * Whether the part's code is rendered from the block: the operator records it for a stack that reads it. Until the
 * part is made, its stack says so.
 */
export function readsOperations(unit: Unit, frameworks: CatalogEntry[]): boolean {
  if (unit.status?.operations) return true
  if (unit.status?.phase === 'Ready') return false
  const { framework } = choicesOf(unit)
  return Boolean(frameworks.find((f) => f.metadata.name === framework)?.spec.readsOperations)
}

/** What the part's page shows, or undefined where there is nothing to say: a stack that reads none of it. */
export function operationsOf(unit: Unit, frameworks: CatalogEntry[]): OperationsView | undefined {
  const asked = promisesOf(unit.spec.operations)
  const read = readsOperations(unit, frameworks)
  if (!read && KEYS.every((key) => !asked[key])) return undefined
  const now = unit.status?.operations
  const holds = promisesOf(now ?? unit.spec.operations)
  const applied = findCondition(unit.status?.conditions, 'OperationsApplied')
  const waits = applied?.status === 'False'
  const update = waits ? unit.status?.operationsUpdate : undefined
  const coming = promisesOf(update?.operations)
  // Changed a moment ago: what is left out now may hold what was asked before.
  const looked =
    applied?.observedGeneration === undefined || applied.observedGeneration >= (unit.metadata.generation ?? 0)
  const rows = KEYS.map((key): PromiseRow => {
    // One left out takes a default that only the operator knows; the update it opened has it.
    const wanted = asked[key] || coming[key]
    const moves = now && (asked[key] ? asked[key] !== holds[key] : waits && update && coming[key] !== holds[key])
    return {
      key,
      label: PROMISES[key].label,
      value: promiseWords(key, holds[key]),
      isDefault: !asked[key] && !moves && (!now || looked),
      ...(moves ? { next: promiseWords(key, wanted) } : {}),
    }
  })
  return {
    read,
    ...(read && unit.spec.adopt
      ? {
          fixed:
            'thopus didn’t make this part’s code, so it can’t put a change of this into it. Ask for it in words, as for any other change.',
        }
      : {}),
    rows,
    standing: read ? standingOf(unit, applied, rows) : undefined,
  }
}

const STANDS: Record<string, [text: string, tone: Standing['tone']]> = {
  Updating: ['The change is on its way: thopus merges it once its checks pass.', 'way'],
  ChecksFailed: [
    'The checks of the change failed, so it waits. It goes in once they pass. To drop it, close its pull request.',
    'fault',
  ],
  UpdateClosed: [
    'The pull request with the change was closed, so the change doesn’t count. Save another one to start again.',
    'fault',
  ],
  UpdateRefused: [
    'thopus doesn’t merge the change by itself, as its pull request holds more than thopus wrote. Look at it, and merge or close it.',
    'fault',
  ],
  AdoptedRepository: ['The change can’t go into code that thopus didn’t make.', 'fault'],
  ChangedAfterScaffold: [
    'thopus can’t put the change into this part’s code. Ask for it in words, as for any other change.',
    'fault',
  ],
}

function standingOf(unit: Unit, applied: Condition | undefined, rows: PromiseRow[]): Standing | undefined {
  const { phase, operationsUpdate: update } = unit.status ?? {}
  if (phase !== 'Ready') return { text: 'It goes into the code when the part is made.', tone: 'way' }
  const pullRequest = update?.pullRequestURL ? { url: update.pullRequestURL, number: update.pullRequest } : undefined
  if (applied?.status === 'False') {
    const [text, tone] = STANDS[applied.reason ?? ''] ?? ['The change isn’t in the code yet.', 'fault']
    return { text, tone, pullRequest, detail: [applied.reason, applied.message].filter(Boolean).join(': ') }
  }
  // Saved a moment ago: the operator hasn't looked yet.
  if (rows.some((row) => row.next)) return { text: 'Saved. thopus opens a pull request with it.', tone: 'way' }
  if (!pullRequest) return undefined
  return {
    text: 'The last change is in the code. It counts in production from the first version that ships there after it.',
    tone: 'done',
    pullRequest,
  }
}

/** What the environments of the part make of its promises: who else is told there, and that no backup is made yet. */
export function placeNotes(unit: Unit, targets: DeployTarget[]): string[] {
  const stops = (unit.spec.deploy ?? []).map((d) => targets.find((t) => t.metadata.name === d.target))
  const known = stops.filter((t) => t !== undefined)
  const notes = known
    .filter((t) => Object.hasOwn(t.spec.parameters ?? {}, 'AlertEmail'))
    .map(
      (t) =>
        `In ${t.metadata.name} the environment itself says who is told: ${t.spec.parameters!.AlertEmail || 'nobody'}.`,
    )
  // Not said while one can't be read.
  if (known.length === stops.length && !known.some((t) => tierOf(t) === 'production'))
    notes.unshift('Data is kept and backed up in production only, and this part goes to no production yet.')
  return notes
}

/** The times to choose from, and for how long backups are kept, in days. */
const TIMES = ['5m', '15m', '30m', '1h', '2h', '4h', '8h', '12h', '1d', '2d', '3d', '7d']
const DAYS = ['0', '35', '90', '180', '365', '730', '1825', '2555', '3650']

/**
 * The choices for one promise: leaving it to thopus, with what that is where it is known, the usual ones, and the
 * one it has now where somebody wrote another by hand.
 */
export function optionsOf(
  key: 'rpo' | 'rto' | 'days',
  was: Promises,
  view: OperationsView,
): { value: string; label: string }[] {
  const words = (value: string) =>
    key === 'days' ? (Number(value) ? daysWords(value) : 'No daily backups') : timeWords(value)
  const minutes = (value: string) => Number.parseInt(value) * ({ m: 1, h: 60, d: 1440 }[value.slice(-1)] ?? 1)
  const usual = key === 'days' ? DAYS : TIMES
  const all = !was[key] || usual.includes(was[key]) ? usual : [...usual, was[key]]
  const row = view.rows.find((r) => r.key === key)
  const known = row?.isDefault && row.value !== promiseWords(key, '')
  return [
    { value: '', label: `As thopus sets it${known ? ` (${row.value.replace(/^At most |^Kept /, '')})` : ''}` },
    ...[...all].sort((a, b) => minutes(a) - minutes(b)).map((value) => ({ value, label: words(value) })),
  ]
}

/** What the CRD takes of the two that are typed. operations.test.ts holds them to it. */
export const TYPED = {
  email: { pattern: '^([^@\\s]+@[^@\\s]+)?$', long: 254 },
  region: { pattern: '^([a-z]{2}(-[a-z]+)+-[0-9]+)?$', long: 32 },
}

/** Why what is typed can't be saved, in words. */
export function whyNotTyped(key: keyof typeof TYPED, value: string): string | undefined {
  const { pattern, long } = TYPED[key]
  if (new RegExp(pattern).test(value) && [...value].length <= long) return undefined
  return key === 'email'
    ? 'Write one email address, such as ops@example.com.'
    : 'Write a region as AWS does, such as eu-central-1.'
}

export type PromiseOp =
  | { op: 'test'; path: string; value: string | number | null }
  | { op: 'add'; path: string; value: string | number }
  | { op: 'remove'; path: string }

/**
 * The one write: only what the form changed, each with what the page read, so that nobody undoes what somebody else
 * set meanwhile and a value written by hand stays. Empty for nothing new.
 */
export function promisesPatch(was: Promises, next: Promises): PromiseOp[] {
  const changed = KEYS.filter((key) => was[key] !== next[key].trim())
  const path = (key: PromiseKey) => `/spec/operations/${PROMISES[key].at.join('/')}`
  const typed = (key: PromiseKey, value: string) => (key === 'days' ? Number(value) : value)
  return [
    ...changed.map((key): PromiseOp => ({
      op: 'test',
      path: path(key),
      value: was[key] ? typed(key, was[key]) : null,
    })),
    ...changed.map((key): PromiseOp => {
      const value = next[key].trim()
      return value ? { op: 'add', path: path(key), value: typed(key, value) } : { op: 'remove', path: path(key) }
    }),
  ]
}
