// The command palette's entries and how a query finds them
// (docs/plans/done/ui-shell.md): the areas, the projects and every object the page
// watches, matched by kind, name and namespace, case-insensitive, by a
// substring or the query's letters in order.
//
// By role (docs/plans/done/ui-v2-roles.md, decisions 8 and 12; #575): with a role
// chosen, the places of every role's navigation stand in for the areas they
// open, the role's own first, and the role's objects and actions rank before
// the others'. Outside Advanced mode an object says its kind in the words of
// model/words.ts, and a kind without a word (a Standard, a Compute, ...) and
// Advanced's areas are not found at all (D1).

import type { FactoryData, StoryData } from '../k8s/sources'
import type { Condition, K8sObject, Project } from '../k8s/types'
import type { UrlState } from '../lib/hooks'
import { ACCOUNT_SECTIONS, AREAS, areaLabel, inNamespace, isAdvanced, SETTINGS_SECTIONS, type Area } from './areas'
import { titleOf, type Tone } from './describe'
import { hasPage, hasPhases, lifecycleOf } from './lifecycle'
import type { Decision } from './decisions'
import type { Need } from './needs'
import { compareText, compareTitle } from './order'
import { ROLES, navigationOf, type Place, type Role, type RoleChoice } from './roles'
import { capitalized, kindWord, WORDS } from './words'

/** What an Action entry does that is not a place: open a form of the page. */
export type PaletteCommand = 'new-problem'

export interface PaletteItem {
  /** Unique among the entries. */
  key: string
  type: 'area' | 'project' | 'object' | 'action'
  /** What the entry shows, such as "Task orders-api-21", or "Part orders-api" outside Advanced. */
  label: string
  /** Its second line: what an area is about, or the namespace. */
  hint: string
  /** The kind of an object, for its icon. */
  kind?: string
  /** What an object is called on its row: its kind in Advanced, else the kind's word, such as "Part". */
  noun?: string
  /** An object's name: the row's title. */
  name?: string
  /**
   * How the entry ranks for the role chosen: 0 for the role's own places,
   * objects and actions (and for every entry when no role is chosen), 1 for
   * the rest, which still match, a little behind.
   */
  rank?: 0 | 1
  /** What else the query matches, such as an object's display name. */
  extra?: string
  /** Where picking it goes. */
  target: Partial<UrlState>
  /** The namespace an object or an action is in: what the palette's project scope keeps. */
  namespace?: string
  /** An object's phase, as its page's badge says it. */
  status?: { label: string; tone: Tone }
  /** Found by a query only: an empty one, the start of every search, doesn't list it. */
  onQuery?: boolean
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
 * Where an object goes: its page in the drawer, for a kind with one, an Agent
 * among them; any other kind, such as a Connector, to its project's apps.
 */
export function objectTarget(kind: string, name: string, ns: string): Partial<UrlState> {
  if (hasPage(kind)) return { ns, kind, name, full: undefined }
  return { ...NO_OBJECT, area: 'problems', project: ns, tab: undefined }
}

/** The kinds that are each role's own: what it works on, ahead of the rest. */
const ROLE_KINDS: Record<Role, (kind: string) => boolean> = {
  owner: (k) => k === 'Problem' || k === 'Unit',
  // The approver's objects are those a decision is about (paletteItems' decisions).
  approver: () => false,
  operator: (k) => k !== 'Problem' && k !== 'Unit',
}

/** The key of an object a decision is about: kind, namespace and name. */
const subjectKey = (kind: string, ns: string, name: string) => `${kind}|${ns}|${name}`

/** The names of the areas the homes replaced (#569, #571), so an old habit still finds them. */
const FORMER_NAMES: Partial<Record<Area, string>> = {
  decisions: 'Needs you',
  // The Apps area was Problems until #572.
  problems: 'Problems',
  health: 'Factory',
  agents: 'Work',
  cost: 'Work',
}

/** The places of every role's navigation, the role's own first, each once. */
function placesFor(role: Role, advanced: boolean): { place: Place; rank: 0 | 1 }[] {
  const seen = new Set<string>()
  const out: { place: Place; rank: 0 | 1 }[] = []
  for (const r of [role, ...ROLES.filter((x) => x !== role)])
    for (const group of navigationOf(r, advanced))
      for (const place of group.places) {
        if (seen.has(place.key)) continue
        seen.add(place.key)
        out.push({ place, rank: r === role ? 0 : 1 })
      }
  return out
}

/**
 * Every entry: the areas (with a role, its places first, then every other
 * role's, then the areas no place opens), the projects, then each object of the
 * story and the factory once, the role's own first.
 */
export function paletteItems(input: {
  projects: Project[]
  story?: StoryData
  factory?: FactoryData
  /** The area on screen: a project picked from an area of one project stays in it. */
  area: Area
  /** Advanced mode on: its areas, such as Kubernetes, and every kind are found too (D1). */
  advanced?: boolean
  /** The role chosen in this browser: its places, objects and actions rank first. */
  role?: RoleChoice
  /** The decisions that wait on a person (model/decisions.ts): what they are about is the approver's. */
  decisions?: Pick<Decision, 'namespace' | 'subject'>[]
}): PaletteItem[] {
  const advanced = Boolean(input.advanced)
  const role = ROLES.includes(input.role as Role) ? (input.role as Role) : undefined
  const items: PaletteItem[] = []
  const placed = new Set<Area>()
  if (role)
    for (const { place, rank } of placesFor(role, advanced)) {
      if (!place.tab) placed.add(place.area)
      const area = AREAS.find((a) => a.key === place.area)!
      items.push({
        key: `place/${place.key}`,
        type: 'area',
        label: place.label,
        hint: place.about,
        // The old name of the area it opens finds it too: "needs", "problems", "factory", "work".
        extra:
          [area.label !== place.label ? area.label : undefined, FORMER_NAMES[place.area]].filter(Boolean).join(' ') ||
          undefined,
        target: { ...NO_OBJECT, area: place.area, tab: place.tab },
        rank,
      })
    }
  for (const a of AREAS) {
    // Signing in is on every page already, where there is such a thing.
    if (a.key === 'signin' || placed.has(a.key) || (!advanced && isAdvanced(a.key))) continue
    items.push({
      key: `area/${a.key}`,
      type: 'area',
      label: a.label,
      hint: a.about,
      target: { ...NO_OBJECT, area: a.key, tab: undefined },
      rank: role ? 1 : 0,
    })
  }
  // Each section of the two settings pages (#933), found once something is typed.
  for (const [area, sections] of [
    ['settings', SETTINGS_SECTIONS],
    ['account', ACCOUNT_SECTIONS],
  ] as const)
    for (const s of sections)
      items.push({
        key: `section/${area}/${s.key}`,
        type: 'area',
        label: s.label,
        hint: `${areaLabel(area)} · ${s.about}`,
        target: { ...NO_OBJECT, area, tab: s.key },
        rank: 1,
        onQuery: true,
      })
  const projectArea: Area = inNamespace(input.area) ? input.area : 'problems'
  for (const p of input.projects) {
    const ns = p.metadata.namespace ?? p.metadata.name
    items.push({
      key: `project/${ns}`,
      type: 'project',
      label: titleOf(p),
      hint: `Project · ${ns}`,
      extra: ns,
      target: { ...NO_OBJECT, area: projectArea, project: ns, tab: undefined },
      rank: 0,
    })
  }
  const waiting = new Set((input.decisions ?? []).map((d) => subjectKey(d.subject.kind, d.namespace, d.subject.name)))
  const mine = (kind: string, ns: string, name: string): boolean => {
    if (!role) return true
    if (role === 'approver') return waiting.has(subjectKey(kind, ns, name))
    return ROLE_KINDS[role](kind)
  }
  const objects: PaletteItem[] = []
  const seen = new Set<string>()
  const add = (kind: string, obj: K8sObject, fallbackNs: string) => {
    const name = obj.metadata.name
    const ns = obj.metadata.namespace ?? fallbackNs
    const key = `object/${kind}/${ns}/${name}`
    if (!name || seen.has(key)) return
    // Outside Advanced, a kind is said in the product's words, and one without a word is not found.
    const word = kindWord(kind)
    if (!advanced && !word) return
    seen.add(key)
    const noun = advanced ? kind : capitalized(word!)
    const title = titleOf(obj)
    objects.push({
      key,
      type: 'object',
      kind,
      noun,
      name,
      label: `${noun} ${name}`,
      hint: ns,
      extra: title !== name ? title : undefined,
      target: objectTarget(kind, name, ns),
      namespace: ns,
      status: statusOf(kind, obj),
      rank: mine(kind, ns, name) ? 0 : 1,
    })
  }
  if (input.story)
    for (const [kind, list] of STORY_LISTS) for (const o of list(input.story)) add(kind, o, input.story.namespace)
  if (input.factory) for (const [kind, list] of FACTORY_LISTS) for (const o of list(input.factory)) add(kind, o, '')
  // The role's own objects first, each keeping its order.
  items.push(...objects.filter((o) => !o.rank), ...objects.filter((o) => o.rank))
  return items
}

/** An object's phase as its page's badge says it; none for a kind without phases or before it reports one. */
export function statusOf(kind: string, obj: K8sObject): PaletteItem['status'] {
  if (!hasPage(kind) || !hasPhases(kind)) return undefined
  const status = (obj as { status?: { phase?: string; conditions?: Condition[] } }).status
  const current = status?.phase ? lifecycleOf(kind, status.phase, status.conditions).current : undefined
  return current?.label ? { label: current.label, tone: current.tone } : undefined
}

/**
 * The Needs you items a page answers with a button while the UI server's
 * actions are on, and what the Action is called. Each opens the object's
 * page, where the button asks for its confirmation: the palette never writes.
 */
const ANSWERED_ON_A_PAGE: [(what: string) => boolean, string, string?][] = [
  [(w) => w === 'Failed', 'Retry the scaffold'],
  // Outside Advanced, the Standard is the update it brought (D1).
  [(w) => w === 'StandardFilesBehind', 'Answer the Standard’s files left out', 'Answer the files an update left out'],
  [(w) => w.startsWith('Approve|'), 'Approve the deploy'],
  [(w) => w === 'ReleaseRunFailed', 'Re-run the release'],
]

/**
 * The Actions: what the page can do here. New app where a Project is open,
 * the idea owner's, and, with the UI server's actions on, each write a page
 * offers for an item that waits on a person, the approver's, which opens that
 * page to confirm it.
 */
export function paletteActions(input: {
  newProblem?: { namespace: string }
  needs: Need[]
  acts: boolean
  /** Advanced mode on: kinds are named as they are. */
  advanced?: boolean
  /** The role chosen in this browser: its actions rank first. */
  role?: RoleChoice
}): PaletteItem[] {
  const role = ROLES.includes(input.role as Role) ? (input.role as Role) : undefined
  const rank = (owner: Role): 0 | 1 => (!role || role === owner ? 0 : 1)
  const items: PaletteItem[] = []
  if (input.newProblem)
    items.push({
      key: 'action/new-problem',
      type: 'action',
      label: WORDS.newApp,
      hint: 'Describe an app or a feature',
      // Today's name finds it too.
      extra: 'New problem',
      namespace: input.newProblem.namespace,
      command: 'new-problem',
      target: {},
      rank: rank('owner'),
    })
  if (!input.acts) return items
  for (const need of input.needs) {
    if (need.kind !== 'Unit' && need.kind !== 'Crew') continue
    const what = need.key.split('|').slice(3).join('|')
    const answer = ANSWERED_ON_A_PAGE.find(([is]) => is(what))
    if (!answer) continue
    const label = input.advanced ? answer[1] : (answer[2] ?? answer[1])
    const noun = input.advanced ? need.kind : capitalized(kindWord(need.kind)!)
    items.push({
      key: `action/${need.key}`,
      type: 'action',
      label,
      hint: `${noun} ${need.name} ${need.title} · ${need.namespace} · opens its page to confirm`,
      namespace: need.namespace,
      target: objectTarget(need.kind, need.name, need.namespace),
      rank: rank('approver'),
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

/**
 * What an entry another role owns gives away to the role's own: less than one
 * step of wordScore, so the role's entry wins a tie of kind of match, and an
 * entry whose label starts with the query still beats the role's that only
 * contains it.
 */
export const OTHER_ROLE = 0.5

/**
 * The entries a query finds, best first; every word of it must match. An
 * empty query lists them in order, the role's own (rank 0) first.
 */
export function matchPalette(query: string, items: PaletteItem[], limit = 50): PaletteItem[] {
  const words = query.toLowerCase().split(/\s+/).filter(Boolean)
  if (!words.length) {
    const listed = items.filter((i) => !i.onQuery)
    return [...listed.filter((i) => !i.rank), ...listed.filter((i) => i.rank)].slice(0, limit)
  }
  const scored: { item: PaletteItem; score: number; name: string }[] = []
  for (const item of items) {
    const label = item.label.toLowerCase()
    // An object is found by what its row says: its noun, which is its kind only in Advanced (D1).
    const text = [item.label, item.hint, item.extra, item.noun ?? item.kind].filter(Boolean).join(' ').toLowerCase()
    // The name alone, too, so "orders" ranks "Task orders-api-21" by its name.
    const name = item.name?.toLowerCase() ?? label
    let score = item.rank ? OTHER_ROLE : 0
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

/** The groups the palette shows its entries in, in this order, before a role is chosen. */
export const PALETTE_GROUPS: { type: PaletteItem['type']; label: string }[] = [
  { type: 'area', label: 'Areas' },
  { type: 'project', label: 'Projects' },
  { type: 'object', label: 'Objects' },
  { type: 'action', label: 'Actions' },
]

/**
 * Each role's order of the groups, after its places: the idea owner's apps
 * and parts, the approver's decisions to act on, the operator's crews,
 * agents and tasks; the projects last, where the switcher also is.
 */
const ROLE_GROUP_ORDER: Record<Role, PaletteItem['type'][]> = {
  owner: ['area', 'object', 'action', 'project'],
  approver: ['area', 'action', 'object', 'project'],
  operator: ['area', 'object', 'action', 'project'],
}

/** The groups for a role and Advanced mode: their order, and their names in the product's words. */
export function paletteGroups(role?: RoleChoice, advanced = false): { type: PaletteItem['type']; label: string }[] {
  const chosen = ROLES.includes(role as Role) ? (role as Role) : undefined
  const label: Record<PaletteItem['type'], string> = {
    area: chosen ? 'Places' : 'Areas',
    project: 'Projects',
    object: advanced ? 'Objects' : `${capitalized(kindWord('Problem', 2)!)}, ${kindWord('Unit', 2)} and work`,
    action: 'Actions',
  }
  const order = chosen ? ROLE_GROUP_ORDER[chosen] : PALETTE_GROUPS.map((g) => g.type)
  return order.map((type) => ({ type, label: label[type] }))
}

/** What the palette's box searches, its groups in their order, for its placeholder: "places, apps, parts and work, …". */
export function paletteSearches(role?: RoleChoice, advanced = false): string {
  return paletteGroups(role, advanced)
    .map((g) => g.label.toLowerCase())
    .join(', ')
}

/** The entries in their groups, each keeping the order it came in; groups with none are left out. */
export function groupPalette(
  items: PaletteItem[],
  groups = PALETTE_GROUPS,
): { type: PaletteItem['type']; label: string; items: PaletteItem[] }[] {
  return groups.map((g) => ({ ...g, items: items.filter((i) => i.type === g.type) })).filter((g) => g.items.length > 0)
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
