// What a Problem made, for its page's side column and its Related tab.

import type { Problem, Unit } from '../../k8s/types'
import { plural } from '../../model/describe'

export interface MadeRow {
  kind: string
  name: string
  /** A Unit's own, to draw its phase. */
  unit?: Unit
}

/** Its Units first, then whatever else its rounds made (Crews, and Units since gone). */
export function madeBy(problem: Problem, units: Unit[]): MadeRow[] {
  const own = units.filter((u) => u.spec.problemRef?.name === problem.metadata.name)
  return [
    ...own.map((u) => ({ kind: 'Unit', name: u.metadata.name, unit: u })),
    ...(problem.status?.created ?? []).filter(
      (c) => !(c.kind === 'Unit' && own.some((u) => u.metadata.name === c.name)),
    ),
  ]
}

/** "2 Units · 1 Crew": how many of each kind, in the order they come. */
export function madeSummary(made: MadeRow[]): string {
  const counts = new Map<string, number>()
  for (const m of made) counts.set(m.kind, (counts.get(m.kind) ?? 0) + 1)
  return [...counts].map(([kind, n]) => plural(n, kind)).join(' · ')
}
