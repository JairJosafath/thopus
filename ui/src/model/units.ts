// The namespace's Problems, each with its Units, as the Story area lists them;
// and who works on each Unit. Pure functions, no React.

import type { StoryData } from '../k8s/sources'
import { findCondition, type Condition, type Crew, type Session, type UnitPhase } from '../k8s/types'
import { describeUnitType, titleOf, type PhaseInfo } from './describe'
import { activeCrewTasks } from './crews'
import { describeProblemPhase } from './problem'
import { compareText, compareTitle } from './order'

/** One Unit in the list: what it is, how far it got, and what it uses. */
export interface UnitRow {
  name: string
  title: string
  description?: string
  typeLabel: string
  phase?: UnitPhase
  /** The other Units it uses, each "name" or "name (bundled)". */
  uses: string[]
  /** spec.connectorRefs, by name. */
  connectors: string[]
  /** The Applied condition: whether its Connectors went into its scaffold. */
  applied?: Condition
}

/** A Problem and its Units; a group without a Problem holds the Units whose Problem is missing. */
export interface ProblemGroup {
  /** The Problem's name; unset for the Units whose Problem is missing. */
  name?: string
  title: string
  description?: string
  /** No idea: no planner runs, its Units are written by hand. */
  handWritten: boolean
  phase?: PhaseInfo
  units: UnitRow[]
}

function unitRow(unit: StoryData['units'][number]): UnitRow {
  return {
    name: unit.metadata.name,
    title: titleOf(unit),
    description: unit.spec.description,
    typeLabel: describeUnitType(unit.spec.type),
    phase: unit.status?.phase,
    uses: (unit.spec.uses ?? []).map((u) => (u.bundles ? `${u.unit} (bundled)` : u.unit)),
    connectors: unit.spec.connectorRefs ?? [],
    applied: findCondition(unit.status?.conditions, 'Applied'),
  }
}

const byTitle = (a: { title: string; name?: string }, b: { title: string; name?: string }) =>
  compareTitle(a.title, b.title) || compareText(a.name ?? '', b.name ?? '')

/**
 * The namespace's Problems by title, each with its Units by title; then, last,
 * the Units that name a Problem the namespace doesn't hold.
 */
export function problemGroups(data: Pick<StoryData, 'problems' | 'units'>): ProblemGroup[] {
  const names = new Set(data.problems.map((p) => p.metadata.name))
  const groups: ProblemGroup[] = data.problems
    .map((p) => ({
      name: p.metadata.name,
      title: titleOf(p),
      description: p.spec.description || p.spec.idea,
      handWritten: !p.spec.idea,
      phase: describeProblemPhase(p.status?.phase ?? (p.spec.idea ? undefined : 'HandWritten')),
      units: data.units
        .filter((u) => u.spec.problemRef?.name === p.metadata.name)
        .map(unitRow)
        .sort(byTitle),
    }))
    .sort(byTitle)
  const orphans = data.units.filter((u) => !names.has(u.spec.problemRef?.name)).map(unitRow)
  if (orphans.length) {
    groups.push({ title: 'Units without their Problem', handWritten: false, units: orphans.sort(byTitle) })
  }
  return groups
}

/** A Unit for the sessions panel: who works on it now. */
export interface UnitCard {
  name: string
  title: string
  phase?: UnitPhase
  /** Sessions on this Unit: Active first, then most recent heartbeat. */
  sessions: Session[]
}

/** Every Unit of the project, by title, with its Sessions. */
export function unitCards(data: Pick<StoryData, 'units' | 'sessions'>): UnitCard[] {
  return data.units
    .map((u) => ({
      name: u.metadata.name,
      title: titleOf(u),
      phase: u.status?.phase,
      sessions: sessionsOf(data.sessions, u.metadata.name),
    }))
    .sort(byTitle)
}

/** The Crew of one Unit; should there be several, the first by name. */
export function crewOf(crews: Crew[], unit: string): Crew | undefined {
  return crews
    .filter((c) => c.spec.unitRef?.name === unit)
    .sort((a, b) => compareText(a.metadata.name, b.metadata.name))[0]
}

/** How many work on the project now: active Sessions, and the Tasks its Crews are on. */
export function workingNow(data: StoryData): number {
  const sessions = data.sessions.filter((s) => s.status?.phase === 'Active').length
  const units = data.units.map((c) => c.metadata.name)
  return sessions + activeCrewTasks(data.crews, data.tasks, data.agents, units).length
}

/** Sessions on one Unit: Active first, then the most recent heartbeat. */
export function sessionsOf(sessions: Session[], unit: string): Session[] {
  const rank = (s: Session) => (s.status?.phase === 'Active' ? 0 : s.status?.phase ? 2 : 1)
  const beat = (s: Session) => Date.parse(s.status?.lastHeartbeat ?? s.metadata.creationTimestamp ?? '') || 0
  return sessions
    .filter((s) => s.spec.unitRef?.name === unit)
    .sort((a, b) => rank(a) - rank(b) || beat(b) - beat(a) || compareText(a.metadata.name, b.metadata.name))
}
