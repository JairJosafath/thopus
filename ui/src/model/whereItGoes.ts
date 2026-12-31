// Where an app goes (#994, docs/plans/done/everyday-settings-in-the-ui.md): one
// ordered list of environments for all its parts. No field holds it: it is
// what the parts' own lists agree on, and a part that differs is named. Pure;
// the CRD judges a list, and the operator ships.

import type { CatalogEntry, Crew, DeployTarget, Unit } from '../k8s/types'
import { choicesOf } from './choices'
import { memberOf, tierOf } from './deploys'
import { titleOf } from './describe'

/** One place in the list: at once, or after an earlier one runs the version. */
export interface Stop {
  target: string
  after?: string
}

/** The most places a list has: the CRD's cap. */
export const MAX_STOPS = 5

/** What a part's list is worked out against. */
export interface Places {
  targets: DeployTarget[]
  frameworks: CatalogEntry[]
}

export const stopsOf = (unit: Unit): Stop[] =>
  (unit.spec.deploy ?? []).map(({ target, after }) => (after ? { target, after } : { target }))

export const sameStops = (a: Stop[], b: Stop[]): boolean =>
  a.length === b.length && a.every((s, i) => s.target === b[i].target && s.after === b[i].after)

/** Whether each version waits for a person there: the environment's own setting, else its tier's (model.DeployApproval). */
export const asks = (target: DeployTarget): boolean =>
  target.spec.approval ? target.spec.approval === 'Required' : tierOf(target) === 'production'

/**
 * Why a part can't go to an environment (model.DeployMember's Needs), or
 * undefined. What can't be told yet, such as a bundle not looked up, is no
 * reason: the operator says it where it is one.
 */
export function whyNot(target: DeployTarget, unit: Unit, frameworks: CatalogEntry[]): string | undefined {
  const { member } = memberOf(target)
  const choices = choicesOf(unit)
  if (choices.bundle && !choices.framework) return undefined
  if (member === 'argoCD' && choices.deployment !== 'k8s-manifests') return 'it isn’t made to run in a cluster'
  if (member === 'cloudFormation') {
    const framework = frameworks.find((f) => f.metadata.name === choices.framework)
    if ((framework || !choices.framework) && !framework?.spec.deploysItself) return 'it isn’t made for AWS'
    if (choices.deployment !== 'gitea-release') return 'its releases don’t carry what AWS needs'
  }
  return undefined
}

/** A place a part is left out of, and why. */
export interface Left {
  target: string
  why: string
}

/**
 * The part of a list that a part can go: without the places it can't go to,
 * nor any that comes after one of those, or a version would reach production
 * that never ran in staging.
 */
export function reach(stops: Stop[], unit: Unit, { targets, frameworks }: Places): { stops: Stop[]; left: Left[] } {
  const out: Stop[] = []
  const left: Left[] = []
  for (const stop of stops) {
    const target = targets.find((t) => t.metadata.name === stop.target)
    const why = target && whyNot(target, unit, frameworks)
    if (why) left.push({ target: stop.target, why })
    else if (stop.after && left.some((l) => l.target === stop.after))
      left.push({ target: stop.target, why: `it comes after ${stop.after}` })
    else out.push(stop)
  }
  return { stops: out, left }
}

/** How a part's own list stands to the app's: the same, none yet, its own way, or no place of the app's it can go to. */
export type Standing = 'same' | 'nowhere' | 'differs' | 'cannot'

export interface PartRoute {
  unit: Unit
  title: string
  stops: Stop[]
  /** What of the app's list it can go to. */
  app: Stop[]
  left: Left[]
  standing: Standing
}

export interface AppRoute {
  /** What the parts agree on; empty while none goes anywhere. */
  stops: Stop[]
  parts: PartRoute[]
}

/** The list most parts have, as far as each can go; of two the longer, then the first part's. */
export function appRoute(units: Unit[], places: Places): AppRoute {
  let stops: Stop[] = []
  let most = 0
  for (const unit of units) {
    const candidate = stopsOf(unit)
    if (!candidate.length) continue
    const agree = units.filter((u) => {
      const own = stopsOf(u)
      return own.length > 0 && sameStops(own, reach(candidate, u, places).stops)
    }).length
    // A list with a place its own part can't go to agrees with nobody; it still is one.
    const score = Math.max(agree, 1)
    if (score > most || (score === most && candidate.length > stops.length)) [stops, most] = [candidate, score]
  }
  return { stops, parts: units.map((unit) => partRoute(unit, stops, places)) }
}

/** A part beside a list for the app. */
export function partRoute(unit: Unit, stops: Stop[], places: Places): PartRoute {
  const own = stopsOf(unit)
  const { stops: app, left } = reach(stops, unit, places)
  const standing = !sameStops(own, app)
    ? own.length
      ? 'differs'
      : 'nowhere'
    : stops.length && !app.length
      ? 'cannot'
      : 'same'
  return { unit, title: titleOf(unit), stops: own, app, left, standing }
}

/** The environments of each kind, for "staging, then production". */
export function tiers(targets: DeployTarget[]): { first: DeployTarget[]; last: DeployTarget[] } {
  return {
    first: targets.filter((t) => tierOf(t) === 'development'),
    last: targets.filter((t) => tierOf(t) === 'production'),
  }
}

export const stagingThenProduction = (first: string, last: string): Stop[] => [
  { target: first },
  { target: last, after: first },
]

/** Whether a list is one development environment and then one production one. */
export function isStagingThenProduction(stops: Stop[], targets: DeployTarget[]): boolean {
  const { first, last } = tiers(targets)
  const among = (list: DeployTarget[], s: Stop) => list.some((t) => t.metadata.name === s.target)
  return (
    stops.length === 2 &&
    !stops[0].after &&
    stops[1].after === stops[0].target &&
    among(first, stops[0]) &&
    among(last, stops[1])
  )
}

/**
 * Two places of a list that one Argo CD serves. It keeps one entry for a part,
 * so what goes to one would replace what runs at the other, with no yes asked.
 */
export function clashOf(stops: Stop[], targets: DeployTarget[]): [string, string] | undefined {
  const seen = new Map<string, string>()
  for (const { target: name } of stops) {
    const target = targets.find((t) => t.metadata.name === name)
    if (!target?.spec.argoCD) continue
    const where = `${target.spec.credentialsSecretRef?.name ?? ''}/${target.spec.argoCD.namespace ?? 'argocd'}`
    const other = seen.get(where)
    if (other) return [other, name]
    seen.set(where, name)
  }
  return undefined
}

/** The list with one more place, after the last one. */
export function addStop(stops: Stop[], target: string): Stop[] {
  const last = stops.at(-1)?.target
  return [...stops, last ? { target, after: last } : { target }]
}

/** The list with another environment at `index`; what came after the old one comes after the new. */
export function changeStop(stops: Stop[], index: number, target: string): Stop[] {
  const old = stops[index].target
  return stops.map((s, i) => (i === index ? { ...s, target } : s.after === old ? { ...s, after: target } : s))
}

/** The list without the place at `index`; what came after it comes after what it came after. */
export function takeOut(stops: Stop[], index: number): Stop[] {
  const { target, after } = stops[index]
  return stops
    .filter((_, i) => i !== index)
    .map((s) => (s.after !== target ? s : after ? { target: s.target, after } : { target: s.target }))
}

/** The list with the place at `index` going at once, or after an earlier one. */
export const setAfter = (stops: Stop[], index: number, after: string): Stop[] =>
  stops.map((s, i) => (i !== index ? s : after ? { target: s.target, after } : { target: s.target }))

/** The list in words: "staging, then production". */
export function inWords(stops: Stop[]): string {
  return stops
    .map((s, i) => {
      if (!i) return s.target
      if (!s.after) return `, ${s.target} at the same time`
      return s.after === stops[i - 1].target ? `, then ${s.target}` : `, ${s.target} after ${s.after}`
    })
    .join('')
}

/** "a, b and c". */
export function listed(names: string[]): string {
  return names.length < 2 ? (names[0] ?? '') : `${names.slice(0, -1).join(', ')} and ${names.at(-1)}`
}

/** Who lets a version in, place by place: "staging: by itself. production: after your yes." */
export function whoLetsIn(stops: Stop[], targets: DeployTarget[]): string {
  return stops
    .flatMap(({ target }) => {
      const t = targets.find((x) => x.metadata.name === target)
      return t ? [`${target} ${asks(t) ? 'waits for your yes' : 'gets each version by itself'}`] : []
    })
    .join(', ')
}

/** Where what runs in an environment is stopped, as thopus never does. */
export function whereToStop(target: DeployTarget | undefined): string {
  if (!target) return 'where it runs'
  const { member, where } = memberOf(target)
  if (member === 'argoCD') return 'in Argo CD'
  if (member === 'cloudFormation') return `in the AWS console, under CloudFormation, ${where}`
  return `on the releases page of ${where}`
}

/** What a new list takes parts out of, place by place, with what runs there now. */
export interface TakenOut {
  target: string
  parts: { title: string; version?: string }[]
}

/** The places that `changes` take parts out of. */
export function takenOut(changes: { unit: Unit; stops: Stop[] }[]): TakenOut[] {
  const out = new Map<string, TakenOut>()
  for (const { unit, stops } of changes) {
    for (const { target } of stopsOf(unit)) {
      if (stops.some((s) => s.target === target)) continue
      const version = unit.status?.deploys?.find((d) => d.target === target)?.version
      const place = out.get(target) ?? { target, parts: [] }
      place.parts.push(version ? { title: titleOf(unit), version } : { title: titleOf(unit) })
      out.set(target, place)
    }
  }
  return [...out.values()]
}

/** The crews of these parts that make no releases, so nothing of them ships. */
export function withoutReleases(units: Unit[], crews: Crew[]): { unit: Unit; crew: Crew }[] {
  return units.flatMap((unit) => {
    const crew = crews.find((c) => c.spec.unitRef.name === unit.metadata.name)
    return crew && !crew.spec.tagReleases ? [{ unit, crew }] : []
  })
}
