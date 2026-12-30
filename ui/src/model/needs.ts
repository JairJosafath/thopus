// What waits on a person, across projects, as Needs you lists it
// (docs/plans/done/ui-lifecycle.md, decision 5). Since #568 a view over the
// one list of decisions (decisions.ts): an item per Decision, in its order,
// with the resource it is about, what waits, why in the condition's own words
// and where it is done. Decisions, the sidebar's count and an app's card all
// count the same list.

import type { Crew, Problem, Project, StandardFile, Task, Unit } from '../k8s/types'
import type { Area } from './areas'
import { decisions, type Decision, type DecisionsInput } from './decisions'

export {
  approvalWaits,
  DEPLOY_HELD,
  MODULE_NOT_FETCHABLE,
  RELEASE_HELD_BY_PERSON,
  STANDARD_UPDATE_HELD,
  type AwaitingRow,
} from './decisions'

export type NeedKind = 'Problem' | 'Unit' | 'Task' | 'Crew' | 'Project'

/** A place in the UI, as the URL says it: an area, or an object's page. */
export type Place =
  { area: Area; project?: string; tab?: string } | { page: { ns: string; kind: string; name: string } }

export interface Need {
  /** Tells items apart: kind, namespace, name and what is asked; the Decision's key. */
  key: string
  kind: NeedKind
  namespace: string
  name: string
  /** What waits, in a few words, such as "needs your input". */
  title: string
  /** Why, verbatim from status: the condition's reason and message. */
  reason: string
  message: string
  /** Since when, from the condition; unset when status says no time. */
  since?: string
  /** Where it is seen in the UI. */
  place: { label: string; to: Place }
  /** Where it is done outside the UI: a pull request, an issue, a run. */
  links: { label: string; url: string }[]
  /** The command that does it, when no page can. */
  command?: string
  /**
   * The two answers to a Standard's files left out, at the Standard's ref the
   * Unit's status names: a button each with actions on, else their commands,
   * and the files left out with what the Standard changed in each.
   */
  standardAnswer?: { ref: string; take: string; keep: string; files: StandardFile[] }
  /** The decision it shows; unset only in a test's hand-made item. */
  decision?: Decision
}

export interface NeedsInput extends DecisionsInput {
  projects: Project[]
  problems: Problem[]
  units: Unit[]
  crews: Crew[]
  tasks: Task[]
}

/** A Decision as a Needs you item. */
export function needOf(d: Decision): Need {
  return {
    key: d.key,
    kind: d.subject.kind,
    namespace: d.namespace,
    name: d.subject.name,
    title: d.phrase,
    reason: d.advanced.reason,
    message: d.advanced.message,
    since: d.since,
    place: d.place,
    links: d.evidence.links,
    command: d.advanced.command,
    standardAnswer: d.standardAnswer,
    decision: d,
  }
}

/** Every item, grouped by namespace in name order, oldest first within each: one per decision. */
export function needs(input: NeedsInput): Need[] {
  return decisions(input).map(needOf)
}

/** The kinds an item can be of, in the order Needs you's filter chips show them. */
export const NEED_KINDS: NeedKind[] = ['Problem', 'Unit', 'Task', 'Crew', 'Project']

/** How many items there are of each kind that has any, in NEED_KINDS order: Needs you's filter chips. */
export function kindCounts(items: Need[]): { kind: NeedKind; count: number }[] {
  return NEED_KINDS.map((kind) => ({ kind, count: items.filter((i) => i.kind === kind).length })).filter(
    (k) => k.count > 0,
  )
}

/** The items by project, in the order needs() gives them, each with the Project's display name. */
export function byProject(items: Need[], projects: Project[]): { namespace: string; title: string; items: Need[] }[] {
  const groups: { namespace: string; title: string; items: Need[] }[] = []
  for (const item of items) {
    let group = groups.at(-1)
    if (group?.namespace !== item.namespace) {
      const project = projects.find((p) => p.metadata.namespace === item.namespace)
      group = { namespace: item.namespace, title: project?.spec?.displayName || item.namespace, items: [] }
      groups.push(group)
    }
    group.items.push(item)
  }
  return groups
}
