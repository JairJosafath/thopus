// A Benchmark's page's model (docs/plans/done/measure-and-improve.md, step 7):
// its runs and its rates as words; each variant's minutes, cost and tokens with
// their intervals, and a table per role of its first turn, overhead and tokens
// (docs/plans/done/harness-choice.md, step 10).

import type { Benchmark, BenchmarkMedian, BenchmarkRate, BenchmarkRole, Task } from '../k8s/types'
import { configKey } from './metrics'
import { compareText } from './order'
import { formatCost, formatTokens } from './problem'

/** One variant of a Benchmark's status. */
export type BenchmarkVariant = NonNullable<NonNullable<Benchmark['status']>['variants']>[number]

/** "67% (2 of 3; 21 to 94%)", or "–" with none finished. */
export function describeBenchmarkRate(r: BenchmarkRate | undefined): string {
  if (!r?.of) return '–'
  return `${r.percent ?? 0}% (${Math.round(((r.percent ?? 0) * r.of) / 100)} of ${r.of}; ${r.low ?? 0} to ${r.high ?? 100}%)`
}

/** The Benchmark's runs, its Tasks, in the order it made them. */
export function benchmarkRuns(bench: Benchmark, tasks: Task[]): Task[] {
  return tasks
    .filter(
      (t) =>
        t.spec.benchmark?.benchmarkRef.name === bench.metadata.name &&
        (t.metadata.namespace ?? '') === (bench.metadata.namespace ?? ''),
    )
    .sort(
      (a, b) =>
        (a.spec.benchmark?.repetition ?? 0) - (b.spec.benchmark?.repetition ?? 0) ||
        (a.spec.benchmark?.goal ?? 0) - (b.spec.benchmark?.goal ?? 0) ||
        compareText(a.metadata.name, b.metadata.name),
    )
}

/** Below this many values a median's interval is the whole range, and no comparison rests on it (model.MedianMinRuns). */
export const MEDIAN_MIN_RUNS = 6

/**
 * A median with its 95% interval (docs/plans/done/harness-choice.md, decision 8):
 * "31 min (24 to 40, of 6)"; below six values the interval is the whole range,
 * and says so: "31 min (24 to 40, the whole range of 4)". "–" with no value.
 */
export function describeMedian(m: BenchmarkMedian | undefined, format: (n: number) => string): string {
  if (!m?.of) return '–'
  const range = `${format(m.low ?? 0)} to ${format(m.high ?? 0)}`
  const of = m.of < MEDIAN_MIN_RUNS ? `the whole range of ${m.of}` : `of ${m.of}`
  return `${format(m.median ?? 0)} (${range}, ${of})`
}

export const formatMinutes = (n: number) => `${n} min`

/**
 * A first turn, in tokens, in full: "14,300". formatTokens' "14k" would hide
 * the interval of a measure that moves by hundreds.
 */
export const formatFirstTurn = (n: number) => Math.round(n).toLocaleString('en-US')

/**
 * A variant's minutes, from minutes, or from the superseded medianMinutes a
 * status from before intervals still holds (with no interval to show).
 */
export function variantMinutes(v: BenchmarkVariant): string {
  if (v.minutes?.of) return describeMedian(v.minutes, formatMinutes)
  return v.medianMinutes ? formatMinutes(v.medianMinutes) : '–'
}

/** A variant's cost a Task, as variantMinutes reads its minutes. */
export function variantCost(v: BenchmarkVariant): string {
  if (v.costMilliUSD?.of) return describeMedian(v.costMilliUSD, formatCost)
  return v.medianCostMilliUSD ? formatCost(v.medianCostMilliUSD) : '–'
}

/** The roles a Benchmark's Tasks run, in the order a Task runs them. */
export const BENCHMARK_ROLES: { key: string; label: string }[] = [
  { key: 'implement', label: 'Implementer' },
  { key: 'review', label: 'Reviewer' },
  { key: 'verify', label: 'Verifier' },
]

/** One variant's row in a role's table. */
export interface RoleRow {
  variant: string
  /** The Agent, and what it ran on: "implementer-lean: claude-code · sonnet · lean". */
  ranOn: string
  runs: number
  firstTurn: string
  /** "about 18,000", an estimate; "–" with no first turn. */
  overhead: string
  tokens: string
}

/**
 * A table per role the variants' Tasks ran (decision 9): each variant's
 * Agent, harness, model and approach, its runs, its median first turn and
 * tokens with their intervals, and about how much of the first turn was the
 * harness's own. A role no variant ran has no table.
 */
export function benchmarkRoleTables(variants: BenchmarkVariant[]): { role: string; label: string; rows: RoleRow[] }[] {
  const known = new Set(BENCHMARK_ROLES.map((r) => r.key))
  const others = [
    ...new Set(variants.flatMap((v) => (v.roles ?? []).map((r) => r.role)).filter((r) => !known.has(r))),
  ].sort(compareText)
  return [...BENCHMARK_ROLES, ...others.map((key) => ({ key, label: key }))]
    .map(({ key, label }) => ({
      role: key,
      label,
      rows: variants.flatMap((v) => {
        const r = v.roles?.find((x) => x.role === key)
        return r ? [roleRow(v.name, r)] : []
      }),
    }))
    .filter((t) => t.rows.length > 0)
}

function roleRow(variant: string, r: BenchmarkRole): RoleRow {
  const config = r.harness
    ? configKey({ harness: r.harness, model: r.model ?? '', approach: r.approach ?? '' })
    : 'not recorded'
  return {
    variant,
    ranOn: r.agent ? `${r.agent}: ${config}` : config,
    runs: r.runs ?? 0,
    firstTurn: describeMedian(r.firstTurnTokens, formatFirstTurn),
    overhead: r.firstTurnTokens?.of ? `about ${formatFirstTurn(r.overheadTokens ?? 0)}` : '–',
    tokens: describeMedian(r.tokens, formatTokens),
  }
}
