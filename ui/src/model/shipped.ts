// What is live and what changed, for the idea owner (docs/plans/done/ui-v2-roles.md,
// step 7, #573; Figma page "UX v2 · Intent first", section 07, frame Shipped).
// An app's part is live where one of its deploys runs a version
// (docs/design.md, "Deploys: each release to its targets": status.deploys[]
// says the version running at each target, its health and its address). Each
// live version is told in words: where it runs, how it is doing there, what
// comes next there, and what changed in it.
//
// Only what the resources hold. A release keeps no notes, so "what changed"
// is, in this order: the requests a person asked for that the Problem filed in
// that release (status.requests[].release), in the requester's words; else,
// for the release a part's Crew cut last (whose time its status keeps), the
// issues its Tasks merged before the cut, newest first, by title; else
// nothing, and the release's own page, where the Git host lists it. Pure:
// never a kind name, a condition reason or a field (D1).

import type { Crew, DeployTarget, Problem, ProblemRequest, Task, Unit, UnitDeployStatus } from '../k8s/types'
import { deploysOf, memberOf, tierOf } from './deploys'
import { titleOf, type Tone } from './describe'
import { compareText, compareTitle } from './order'
import { unitsOf } from './units'

/** How many changes a live version lists before it counts the rest. */
export const CHANGES_SHOWN = 3

/** One place a version runs: a deploy target, in words. */
export interface LivePlace {
  /** The target's name, as whoever runs thopus called it: "staging", "prod". */
  target: string
  production: boolean
  /** How it is doing there, in words: "Healthy", "Reports trouble". */
  state: string
  tone: Tone
  /** Since when, as the deploy says. */
  since?: string
  /** Where it answers: the app, or its release's page. */
  url?: string
  /** The link's words: "Open the app" where the address is the app, "See the release" where it is a release's page. */
  open: string
  /** What comes next there, when a newer version is on its way or waits: "v0.2.0 waits for a person's approval". */
  next?: string
  nextTone?: Tone
  /** The version a person keeps it on: newer ones wait (#994). */
  kept?: string
  /** The bug filed for this version at this place, when its tool reported trouble. */
  bug?: { number: number; url?: string }
}

/** One change a live version holds: a request in its asker's words, or an issue by its title. */
export interface Change {
  title: string
  url?: string
  /** Who asked for it, for a request whose tracker names someone. */
  by?: string
}

/** Where a version's changes come from: the requests filed in it, the issues merged before its cut, or none kept. */
export type ChangesFrom = 'requests' | 'issues' | 'none'

/** A version of one of an app's parts that runs somewhere. */
export interface LiveRelease {
  key: string
  part: string
  /** The part's name as a person reads it: its display name, else its name. */
  partTitle: string
  version: string
  /** When it was cut, where its Crew or app still says (only the newest release's time is kept). */
  time?: string
  places: LivePlace[]
  changes: { from: ChangesFrom; items: Change[]; more: number }
  /** The release's page on the Git host, when known: it lists what the release holds. */
  releaseUrl?: string
}

/** An app and what of it is live, newest first. */
export interface ShippedApp {
  problem: Problem
  title: string
  releases: LiveRelease[]
  /** Whether a part of it ships anywhere: a deploy names a target, live yet or not. */
  ships: boolean
}

export interface ShippedInput {
  units: Unit[]
  crews: Crew[]
  tasks: Task[]
  deployTargets: DeployTarget[]
}

/** The app's live versions, newest first: those whose cut time is kept by time, then by version. */
export function liveReleases(problem: Problem, input: ShippedInput): LiveRelease[] {
  const ns = problem.metadata.namespace ?? ''
  const inNs = <T extends { metadata: { namespace?: string } }>(o: T) => (o.metadata.namespace ?? '') === ns
  const out: LiveRelease[] = []
  for (const part of unitsOf(problem, input.units.filter(inNs))) {
    const name = part.metadata.name
    const byVersion = new Map<string, LivePlace[]>()
    for (const d of deploysOf(part)) {
      const s = d.status
      if (!s?.version) continue
      const target = input.deployTargets.find((t) => inNs(t) && t.metadata.name === d.target)
      const places = byVersion.get(s.version) ?? []
      places.push({ ...placeOf(d.target, s, target), ...(d.pinned && { kept: d.pinned }) })
      byVersion.set(s.version, places)
    }
    if (!byVersion.size) continue
    const crew = input.crews.find((c) => inNs(c) && c.spec.unitRef.name === name)
    const app = problem.status?.apps?.find((a) => a.unit === name)
    for (const [version, places] of byVersion) {
      const cut = crew?.status?.lastRelease?.tag === version ? crew.status.lastRelease.time : undefined
      const appRelease = app?.lastRelease?.tag === version ? app.lastRelease : undefined
      const time = cut ?? appRelease?.time
      const pageOfRelease = places.find((p) => p.open === OPEN.release && p.url)?.url
      out.push({
        key: `${name}@${version}`,
        part: name,
        partTitle: titleOf(part),
        version,
        time,
        places,
        changes: changesOf(problem, name, version, time, input.tasks.filter(inNs)),
        releaseUrl: appRelease?.url ?? pageOfRelease,
      })
    }
  }
  return out.sort(newestFirst)
}

/** Every app with what of it is live: the apps with something live first, by their newest release, then the rest by title. */
export function shippedApps(problems: Problem[], input: ShippedInput): ShippedApp[] {
  const apps = problems.map((problem) => ({
    problem,
    title: titleOf(problem),
    releases: liveReleases(problem, input),
    ships: unitsOf(problem, input.units).some((u) => (u.spec.deploy ?? []).length > 0),
  }))
  return apps.sort(
    (a, b) =>
      Number(b.releases.length > 0) - Number(a.releases.length > 0) ||
      newestFirst(a.releases[0] ?? NONE, b.releases[0] ?? NONE) ||
      compareTitle(a.title, b.title),
  )
}

/** A live version in one sentence, for the app page: "Orders API v0.2.0 runs on staging, where it reports trouble." */
export function liveLine(r: LiveRelease): string {
  const where = r.places.map((p) => {
    const at = p.production ? `${p.target} (production)` : p.target
    if (p.tone === 'error') return `${at}, where it reports trouble`
    if (p.tone === 'progress') return `${at}, where it is starting`
    return at
  })
  return `${r.partTitle} ${r.version} runs on ${listed(where)}.`
}

const OPEN = { app: 'Open the app', release: 'See the release', other: 'Open it' } as const

/** A place's words: its state, what comes next there, and its link. */
function placeOf(target: string, s: UnitDeployStatus, deployTarget: DeployTarget | undefined): LivePlace {
  const member = deployTarget ? memberOf(deployTarget).member : undefined
  const open =
    member === 'github' || member === 'gitlab'
      ? OPEN.release
      : member === 'argoCD' || member === 'cloudFormation'
        ? OPEN.app
        : OPEN.other
  const place: LivePlace = {
    target,
    production: deployTarget ? tierOf(deployTarget) === 'production' : false,
    ...stateOf(s),
    since: s.since,
    url: s.url,
    open,
  }
  if (s.issue && s.issue.version === s.version) place.bug = { number: s.issue.number, url: s.issue.url }
  const wanted = s.wantedVersion
  if (wanted && wanted !== s.version) {
    if (s.reason === 'WaitingForApproval')
      Object.assign(place, { next: `${wanted} waits for a person’s approval to ship here`, nextTone: 'waiting' })
    else if (s.phase === 'Deploying') Object.assign(place, { next: `${wanted} is on its way`, nextTone: 'progress' })
    else if (s.phase === 'Failed') Object.assign(place, { next: `${wanted} failed to ship here`, nextTone: 'error' })
    else Object.assign(place, { next: `${wanted} comes next`, nextTone: 'waiting' })
  }
  return place
}

/** How a running version is doing, as its tool reports it. */
function stateOf(s: UnitDeployStatus): { state: string; tone: Tone } {
  switch (s.health) {
    case 'Healthy':
      return { state: 'Healthy', tone: 'ok' }
    case 'Degraded':
      return { state: 'Reports trouble', tone: 'error' }
    case 'Progressing':
      return { state: 'Starting', tone: 'progress' }
    default:
      return { state: 'Running, its health not reported', tone: 'unknown' }
  }
}

/** What changed in a version: the requests filed in it, else the issues merged before its cut, else none kept. */
function changesOf(
  problem: Problem,
  part: string,
  version: string,
  time: string | undefined,
  tasks: Task[],
): LiveRelease['changes'] {
  const asked = (problem.status?.requests ?? []).filter((r) => r.release === version && namesPart(r, part))
  if (asked.length) return cap('requests', asked.map(requestChange))
  if (time) {
    const merged = tasks
      .filter(
        (t) =>
          t.spec.unitRef?.name === part &&
          (t.spec.kind ?? 'Implement') === 'Implement' &&
          t.spec.issue !== undefined &&
          t.status?.phase === 'Merged' &&
          t.status.completedAt !== undefined &&
          compareText(t.status.completedAt, time) <= 0,
      )
      .sort((a, b) => compareText(b.status!.completedAt!, a.status!.completedAt!))
    if (merged.length)
      return cap(
        'issues',
        merged.map((t) => ({ title: t.status?.issueTitle || `Issue #${t.spec.issue}`, url: t.status?.issueURL })),
      )
  }
  return { from: 'none', items: [], more: 0 }
}

/** A request filed in a release names its part in its issues (unit#number); one that names none is the app's. */
function namesPart(r: ProblemRequest, part: string): boolean {
  return !r.issues?.length || r.issues.some((i) => i.split('#')[0] === part)
}

function requestChange(r: ProblemRequest): Change {
  return { title: r.title, url: r.url, by: r.author }
}

function cap(from: ChangesFrom, items: Change[]): LiveRelease['changes'] {
  return { from, items: items.slice(0, CHANGES_SHOWN), more: Math.max(0, items.length - CHANGES_SHOWN) }
}

const NONE = { part: '', version: '' } as LiveRelease

/** Newest first: a version whose cut time is kept by that time; then by version, highest first; then by part. */
function newestFirst(a: Pick<LiveRelease, 'time' | 'version' | 'part'>, b: typeof a): number {
  if (a.time && b.time) return compareText(b.time, a.time) || compareVersions(b.version, a.version)
  if (a.time || b.time) return a.time ? -1 : 1
  return compareVersions(b.version, a.version) || compareText(a.part, b.part)
}

/** Orders two release tags by their numbers, v0.10.0 after v0.9.0; tags with no numbers by their text. */
export function compareVersions(a: string, b: string): number {
  const nums = (v: string) => (v.match(/\d+/g) ?? []).map(Number)
  const x = nums(a)
  const y = nums(b)
  for (let i = 0; i < Math.max(x.length, y.length); i++) {
    const d = (x[i] ?? -1) - (y[i] ?? -1)
    if (d) return d
  }
  return compareText(a, b)
}

/** "a", "a and b", "a; b and c": a place may hold a comma of its own. */
function listed(items: string[]): string {
  if (items.length < 2) return items.join('')
  return `${items.slice(0, -1).join('; ')} and ${items[items.length - 1]}`
}
