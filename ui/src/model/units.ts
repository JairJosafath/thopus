// A Problem's Units, grouped by the repository they live in, with what each
// uses and who works on it (docs/plans/done/ontology.md, "The UI"); and the
// Sessions on one Unit. Pure functions, no React.

import { findCondition, type Condition, type Problem, type Session, type Unit, type UnitPhase } from '../k8s/types'
import { describeUnitType, titleOf } from './describe'
import { compareText, compareTitle } from './order'

/** Another Unit a Unit uses, and whether it ships inside this one's releases. */
export interface UnitUseRow {
  unit: string
  bundles: boolean
  /** Whether the used Unit is one of the same Problem's. */
  inProblem: boolean
}

/** One Unit of a Problem: what it is, where it lives, how far it got, and what it uses. */
export interface UnitRow {
  name: string
  title: string
  description?: string
  typeLabel: string
  phase?: UnitPhase
  /** Its folder in the repository; empty at the repository's root. */
  path: string
  /** The other Units it uses. */
  uses: UnitUseRow[]
  /** The Units of the Problem that use it. */
  usedBy: string[]
  /** spec.connectorRefs, by name. */
  connectors: string[]
  /** The Applied condition: whether its Connectors went into its scaffold. */
  applied?: Condition
  /** Its Sessions that are Active now. */
  working: number
  /** How many of the Problem's context files name it. */
  inContext: number
}

/** A repository and the Problem's Units in it. */
export interface RepositoryGroup {
  repository: string
  /** The repository's web address, once a Unit in it has one. */
  url?: string
  units: UnitRow[]
}

/** The repository a Unit lives in: spec.place.repository, else its own name. */
export function repositoryOf(unit: Unit): string {
  return unit.spec.place?.repository || unit.metadata.name
}

/** The folder a Unit lives in; empty at the repository's root. */
export function pathOf(unit: Unit): string {
  return unit.spec.place?.path ?? ''
}

/** The Units that name the Problem. */
export function unitsOf(problem: Problem, units: Unit[]): Unit[] {
  return units.filter((u) => u.spec.problemRef?.name === problem.metadata.name)
}

/**
 * The Problem's Units by repository: the repository holding the most of them
 * first, then by name; in each, the Unit at the root first, then by folder.
 */
export function repositoryGroups(problem: Problem, units: Unit[], sessions: Session[] = []): RepositoryGroup[] {
  const own = unitsOf(problem, units)
  const names = new Set(own.map((u) => u.metadata.name))
  const named = new Map<string, number>()
  for (const item of problem.status?.context ?? []) {
    for (const u of new Set(item.units ?? [])) named.set(u, (named.get(u) ?? 0) + 1)
  }
  const usedBy = new Map<string, string[]>()
  for (const u of own) {
    for (const use of u.spec.uses ?? []) {
      usedBy.set(use.unit, [...(usedBy.get(use.unit) ?? []), u.metadata.name])
    }
  }
  const groups = new Map<string, RepositoryGroup>()
  for (const u of own) {
    const repository = repositoryOf(u)
    const group = groups.get(repository) ?? { repository, units: [] }
    group.url ??= u.status?.repositoryURL
    group.units.push({
      name: u.metadata.name,
      title: titleOf(u),
      description: u.spec.description,
      typeLabel: describeUnitType(u.spec.type),
      phase: u.status?.phase,
      path: pathOf(u),
      uses: (u.spec.uses ?? []).map((use) => ({
        unit: use.unit,
        bundles: Boolean(use.bundles),
        inProblem: names.has(use.unit),
      })),
      usedBy: (usedBy.get(u.metadata.name) ?? []).sort(compareText),
      connectors: u.spec.connectorRefs ?? [],
      applied: findCondition(u.status?.conditions, 'Applied'),
      working: sessions.filter((s) => s.spec.unitRef?.name === u.metadata.name && s.status?.phase === 'Active').length,
      inContext: named.get(u.metadata.name) ?? 0,
    })
    groups.set(repository, group)
  }
  for (const g of groups.values()) {
    g.units.sort((a, b) => compareText(a.path, b.path) || compareTitle(a.title, b.title) || compareText(a.name, b.name))
  }
  return [...groups.values()].sort((a, b) => b.units.length - a.units.length || compareText(a.repository, b.repository))
}

/** Sessions on one Unit: Active first, then the most recent heartbeat. */
export function sessionsOf(sessions: Session[], unit: string): Session[] {
  const rank = (s: Session) => (s.status?.phase === 'Active' ? 0 : s.status?.phase ? 2 : 1)
  const beat = (s: Session) => Date.parse(s.status?.lastHeartbeat ?? s.metadata.creationTimestamp ?? '') || 0
  return sessions
    .filter((s) => s.spec.unitRef?.name === unit)
    .sort((a, b) => rank(a) - rank(b) || beat(b) - beat(a) || compareText(a.metadata.name, b.metadata.name))
}
