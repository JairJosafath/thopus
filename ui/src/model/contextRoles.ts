// The Work area's "Context per role" (docs/plans/done/harness-choice.md, step 10,
// decision 7): what each role's first session held before its agent did
// anything, by role, harness and approach, over the factory's real runs. A
// Benchmark compares the roles its Tasks run (implement, review, verify); the
// triager's, spec writer's and planner's first turns are read here. A
// Benchmark's own runs are left out: they are the Benchmark page's. Plain
// functions over Tasks, tested without React.

import type { Task } from '../k8s/types'
import { median } from './factory'
import { compareText } from './order'
import { contextOverhead } from './tokens'

/** One role, harness and approach: its runs that reported a first turn, with the medians. */
export interface ContextRole {
  /** role/harness/approach. */
  key: string
  role: string
  harness: string
  /** default for a run from before approaches, which ran that way. */
  approach: string
  /** Its runs that reported a first turn: the medians' whole. */
  runs: number
  /** The median first turn, in tokens: measured. */
  firstTurn: number
  /** About how much of the median first turn was the harness's own: an estimate. */
  overhead: number
  /** The newest harness version its runs reported, when one did. */
  harnessVersion?: string
}

/** The order roles show in: a Task's own order, from the triage to the judge; any other after, by name. */
const ROLE_ORDER = ['triage', 'spec', 'plan', 'implement', 'review', 'verify', 'score']

/** A run's role, as context rows name it: its recorded role, else its Task's kind's. */
function roleOf(task: Task, role: string | undefined): string {
  if (role) return role
  switch (task.spec.kind) {
    case 'Plan':
      return 'plan'
    case 'Triage':
      return 'triage'
    case 'Score':
      return 'score'
    default:
      return 'implement'
  }
}

/**
 * The median first turn and overhead per role, harness and approach, over the
 * runs of tasks that reported a first turn (a run's first main session; a run
 * outside the cluster or of Codex reports none). A Benchmark's runs, and a run
 * with no harness recorded, are left out. agent, when given, keeps that
 * Agent's runs only.
 */
export function contextByRole(tasks: Task[], agent?: { namespace: string; name: string }): ContextRole[] {
  const groups = new Map<
    string,
    {
      role: string
      harness: string
      approach: string
      firsts: number[]
      overheads: number[]
      version?: string
      at: number
    }
  >()
  for (const t of tasks) {
    if (t.spec.benchmark) continue
    if (agent && (t.metadata.namespace ?? '') !== agent.namespace) continue
    for (const run of t.status?.runs ?? []) {
      const overhead = contextOverhead(run.context)
      if (overhead === undefined || !run.harness) continue
      if (agent && run.agent !== agent.name) continue
      const role = roleOf(t, run.role)
      const approach = run.approach || 'default'
      const key = `${role}/${run.harness}/${approach}`
      const g = groups.get(key) ?? { role, harness: run.harness, approach, firsts: [], overheads: [], at: -Infinity }
      g.firsts.push(run.context?.firstTurnTokens ?? 0)
      g.overheads.push(overhead)
      const at = Date.parse(run.endedAt)
      if (run.context?.harnessVersion && !(at < g.at)) {
        g.version = run.context.harnessVersion
        g.at = at
      }
      groups.set(key, g)
    }
  }
  const rank = (role: string) => {
    const i = ROLE_ORDER.indexOf(role)
    return i < 0 ? ROLE_ORDER.length : i
  }
  return [...groups.entries()]
    .map(([key, g]) => ({
      key,
      role: g.role,
      harness: g.harness,
      approach: g.approach,
      runs: g.firsts.length,
      firstTurn: Math.round(median(g.firsts) ?? 0),
      overhead: Math.round(median(g.overheads) ?? 0),
      ...(g.version ? { harnessVersion: g.version } : {}),
    }))
    .sort(
      (a, b) =>
        rank(a.role) - rank(b.role) ||
        compareText(a.role, b.role) ||
        compareText(a.harness, b.harness) ||
        compareText(a.approach, b.approach),
    )
}
