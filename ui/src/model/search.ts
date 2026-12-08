// The command palette's entries and how a query finds them
// (docs/plans/done/ui-shell.md): the areas, the projects and every object the page
// watches, matched by kind, name and namespace, case-insensitive, by a
// substring or the query's letters in order.

import type { FactoryData, StoryData } from '../k8s/sources'
import type { K8sObject, Project } from '../k8s/types'
import type { UrlState } from '../lib/hooks'
import { AREAS, isAdvanced, type Area } from './areas'
import { titleOf, type Tone } from './describe'
import { hasPage, hasPhases, lifecycleOf } from './lifecycle'
import type { Need } from './needs'
import { compareText, compareTitle } from './order'

/** What an Action entry does that is not a place: open a form of the page. */
export type PaletteCommand = 'new-problem'

export interface PaletteItem {
  /** Unique among the entries. */
  key: string
  type: 'area' | 'project' | 'object' | 'action'
  /** What the entry shows, such as "Task orders-api-21". */
  label: string
  /** Its second line: what an area is about, or the namespace. */
  hint: string
  /** The kind of an object, for its badge. */
  kind?: string
  /** What else the query matches, such as an object's display name. */
  extra?: string
  /** Where picking it goes. */
  target: Partial<UrlState>
  /** The namespace an object or an action is in: what the palette's project scope keeps. */
  namespace?: string
  /** An object's phase, as its page's badge says it. */
  status?: { label: string; tone: Tone }
  /** An action that opens a form of the page instead of a place. */
  command?: PaletteCommand
}

/** What picking an area, a project or an object closes: the object open in the drawer. */
const NO_OBJECT: Partial<UrlState> = { ns: undefined, kind: undefined, name: undefined, full: undefined }

/** The kinds the page watches, where each one is in the data. */
export const STORY_LISTS: [string, (d: StoryData) => K8sObject[]][] = [
  ['Problem', (d) => d.problems],
  ['Unit', (d) => d.units],
  ['Crew', (d) => d.crews],
  ['Agent', (d) => d.agents],
  ['Task', (d) => d.tasks],
  ['Session', (d) => d.sessions],
  ['Standard', (d) => d.standards],
  ['Compute', (d) => d.computes],
  ['Deployment', (d) => d.deployments],
  ['Bundle', (d) => d.bundles],
  ['Domain', (d) => d.domains],
  ['GitProvider', (d) => d.gitProviders],
  ['DeployTarget', (d) => d.deployTargets],
  ['TestEnvironment', (d) => d.testEnvironments],
]
const FACTORY_LISTS: [string, (d: FactoryData) => K8sObject[]][] = [
  ['Problem', (d) => d.problems],
  ['Unit', (d) => d.units],
  ['Crew', (d) => d.crews],
  ['Agent', (d) => d.agents],
  ['Task', (d) => d.tasks],
  ['Session', (d) => d.sessions],
]

/**
 * Where an object goes: its page in the drawer, for a kind with one; any
 * other kind, such as a Connector, to its project's Overview; an Agent to Work,
 * where its Crew shows it.
 */
export function objectTarget(kind: string, name: string, ns: string): Partial<UrlState> {
  if (hasPage(kind)) return { ns, kind, name, full: undefined }
  if (kind === 'Agent') return { ...NO_OBJECT, area: 'work', tab: undefined }
  return { ...NO_OBJECT, area: 'overview', project: ns, tab: undefined }
}

/** Every entry: the areas, the projects, then each object of the story and the factory once. */
export function paletteItems(input: {
  projects: Project[]
  story?: StoryData
  factory?: FactoryData
  /** The area on screen: a project picked from an area of one project stays in it. */
  area: Area
  /** Advanced mode on: its areas, such as Kubernetes, are found too (D1). */
  advanced?: boolean
}): PaletteItem[] {
  const items: PaletteItem[] = AREAS.filter((a) => input.advanced || !isAdvanced(a.key)).map((a) => ({
    key: `area/${a.key}`,
    type: 'area',
    label: a.label,
    hint: a.about,
    target: { ...NO_OBJECT, area: a.key, tab: undefined },
  }))
  const projectArea: Area = input.area === 'loop' || input.area === 'problems' ? input.area : 'overview'
  for (const p of input.projects) {
    const ns = p.metadata.namespace ?? p.metadata.name
    items.push({
      key: `project/${ns}`,
      type: 'project',
      label: titleOf(p),
      hint: `Project · ${ns}`,
      extra: ns,
      target: { ...NO_OBJECT, area: projectArea, project: ns, tab: undefined },
    })
  }
  const seen = new Set<string>()
  const add = (kind: string, obj: K8sObject, fallbackNs: string) => {
    const name = obj.metadata.name
    const ns = obj.metadata.namespace ?? fallbackNs
    const key = `object/${kind}/${ns}/${name}`
    if (!name || seen.has(key)) return
    seen.add(key)
    const title = titleOf(obj)
    items.push({
      key,
      type: 'object',
      kind,
      label: `${kind} ${name}`,
      hint: ns,
      extra: title !== name ? title : undefined,
      target: objectTarget(kind, name, ns),
      namespace: ns,
      status: statusOf(kind, obj),
    })
  }
  if (input.story)
    for (const [kind, list] of STORY_LISTS) for (const o of list(input.story)) add(kind, o, input.story.namespace)
  if (input.factory) for (const [kind, list] of FACTORY_LISTS) for (const o of list(input.factory)) add(kind, o, '')
  return items
}

/** An object's phase as its page's badge says it; none for a kind without phases or before it reports one. */
export function statusOf(kind: string, obj: K8sObject): PaletteItem['status'] {
  if (!hasPage(kind) || !hasPhases(kind)) return undefined
  const phase = (obj as { status?: { phase?: string } }).status?.phase
  const current = phase ? lifecycleOf(kind, phase).current : undefined
  return current?.label ? { label: current.label, tone: current.tone } : undefined
}

/**
 * The Needs you items a page answers with a button while the UI server's
 * actions are on, and what the Action is called. Each opens the object's
 * page, where the button asks for its confirmation: the palette never writes.
 */
const ANSWERED_ON_A_PAGE: [(what: string) => boolean, string][] = [
  [(w) => w === 'Failed', 'Retry the scaffold'],
  [(w) => w === 'StandardFilesBehind', 'Answer the Standard’s files left out'],
  [(w) => w.startsWith('Approve|'), 'Approve the deploy'],
  [(w) => w === 'ReleaseRunFailed', 'Re-run the release'],
]

/**
 * The Actions: what the page can do here. New problem where a Project is open,
 * and, with the UI server's actions on, each write a page offers for an item
 * that waits on a person, which opens that page to confirm it.
 */
export function paletteActions(input: {
  newProblem?: { namespace: string }
  needs: Need[]
  acts: boolean
}): PaletteItem[] {
  const items: PaletteItem[] = []
  if (input.newProblem)
    items.push({
      key: 'action/new-problem',
      type: 'action',
      label: 'New problem',
      hint: 'Describe an app or a feature',
      namespace: input.newProblem.namespace,
      command: 'new-problem',
      target: {},
    })
  if (!input.acts) return items
  for (const need of input.needs) {
    if (need.kind !== 'Unit' && need.kind !== 'Crew') continue
    const what = need.key.split('|').slice(3).join('|')
    const label = ANSWERED_ON_A_PAGE.find(([is]) => is(what))?.[1]
    if (!label) continue
    items.push({
      key: `action/${need.key}`,
      type: 'action',
      label,
      hint: `${need.kind} ${need.name} ${need.title} · ${need.namespace} · opens its page to confirm`,
      namespace: need.namespace,
      target: objectTarget(need.kind, need.name, need.namespace),
    })
  }
  return items
}

/**
 * How well one word of a query matches: lower is better, undefined is no
 * match. The label starting with it, then a word of the entry starting with
 * it, then anywhere in it, then its letters in order in the label (not in a
 * long hint, where nearly any letters are).
 */
export function wordScore(word: string, label: string, text: string): number | undefined {
  if (label.startsWith(word)) return 0
  if (text.split(/[\s\-_./·]+/).some((w) => w.startsWith(word))) return 1
  if (text.includes(word)) return 2
  // Its letters in order, the closer together the better.
  let at = -1
  let first = -1
  for (const ch of word) {
    at = label.indexOf(ch, at + 1)
    if (at < 0) return undefined
    if (first < 0) first = at
  }
  return 3 + (at - first + 1 - word.length) / Math.max(label.length, 1)
}

const TYPE_ORDER = { area: 0, project: 1, object: 2, action: 3 }

/** The entries a query finds, best first; every word of it must match. An empty query lists them in order. */
export function matchPalette(query: string, items: PaletteItem[], limit = 50): PaletteItem[] {
  const words = query.toLowerCase().split(/\s+/).filter(Boolean)
  if (!words.length) return items.slice(0, limit)
  const scored: { item: PaletteItem; score: number; name: string }[] = []
  for (const item of items) {
    const label = item.label.toLowerCase()
    const text = [item.label, item.hint, item.extra, item.kind].filter(Boolean).join(' ').toLowerCase()
    // The name alone, too, so "orders" ranks "Task orders-api-21" by its name.
    const name = item.type === 'object' && item.kind ? label.slice(item.kind.length + 1) : label
    let score = 0
    for (const w of words) {
      const s = Math.min(wordScore(w, label, text) ?? Infinity, wordScore(w, name, text) ?? Infinity)
      if (s === Infinity) {
        score = Infinity
        break
      }
      score += s
    }
    if (score !== Infinity) scored.push({ item, score, name })
  }
  scored.sort(
    (a, b) =>
      a.score - b.score ||
      TYPE_ORDER[a.item.type] - TYPE_ORDER[b.item.type] ||
      // The shorter name is the closer match: orders-api before orders-api-21.
      a.name.length - b.name.length ||
      compareTitle(a.item.label, b.item.label) ||
      // Two objects of one kind and name in two projects share a label (#175).
      compareText(a.item.key, b.item.key),
  )
  return scored.slice(0, limit).map((s) => s.item)
}

/** The groups the palette shows its entries in, in this order. */
export const PALETTE_GROUPS: { type: PaletteItem['type']; label: string }[] = [
  { type: 'area', label: 'Areas' },
  { type: 'project', label: 'Projects' },
  { type: 'object', label: 'Objects' },
  { type: 'action', label: 'Actions' },
]

/** The entries in their groups, each keeping the order it came in; groups with none are left out. */
export function groupPalette(
  items: PaletteItem[],
): { type: PaletteItem['type']; label: string; items: PaletteItem[] }[] {
  return PALETTE_GROUPS.map((g) => ({ ...g, items: items.filter((i) => i.type === g.type) })).filter(
    (g) => g.items.length > 0,
  )
}

/**
 * Where a query's words appear in a text, case-insensitive, as [start, end)
 * ranges in order and merged: what the palette highlights, in a row's title
 * and its description alike. Letters matched only in order are not marked.
 */
export function matchRanges(text: string, query: string): [number, number][] {
  const lower = text.toLowerCase()
  const ranges: [number, number][] = []
  for (const word of query.toLowerCase().split(/\s+/).filter(Boolean)) {
    for (let at = lower.indexOf(word); at >= 0; at = lower.indexOf(word, at + word.length))
      ranges.push([at, at + word.length])
  }
  ranges.sort((a, b) => a[0] - b[0] || b[1] - a[1])
  const merged: [number, number][] = []
  for (const r of ranges) {
    const last = merged.at(-1)
    if (last && r[0] <= last[1]) last[1] = Math.max(last[1], r[1])
    else merged.push([r[0], r[1]])
  }
  return merged
}
