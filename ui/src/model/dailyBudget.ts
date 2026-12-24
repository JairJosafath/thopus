// An app's daily budget (docs/plans/done/daily-budget.md, #755): what its agent
// runs cost today, from the Problem's status, and when what waits goes on.

import type { Problem } from '../k8s/types'
import { formatCost } from './problem'

export interface TodaySpend {
  /** "$3.21 of $5.00", with the runs whose cost isn't known. */
  amount: string
  /** Whether it is spent, so no agent run starts. */
  spent: boolean
  /** When the next day starts: "2026-12-25 00:00 UTC". */
  goesOn: string
  /** In one line: "today $3.21 of $5.00", and when it is spent, until when nothing starts. */
  line: string
}

/** Today's spend of an app with a daily budget; undefined without one, or before the operator reports it. */
export function todaySpend(problem: Problem): TodaySpend | undefined {
  const budget = problem.spec.dailyBudgetUSD
  const spend = problem.status?.dailySpend
  if (!budget || !spend) return undefined
  const cost = spend.costMilliUSD ?? 0
  const spent = cost >= budget * 1000
  const unknown = spend.runsWithoutCost ?? 0
  const amount =
    `${formatCost(cost)} of ${formatCost(budget * 1000)}` +
    (unknown ? `, and ${unknown} run${unknown === 1 ? '' : 's'} of unknown cost` : '')
  const goesOn = `${spend.resetsAt.slice(0, 16).replace('T', ' ')} UTC`
  return { amount, spent, goesOn, line: spent ? `today ${amount}: no new work until ${goesOn}` : `today ${amount}` }
}
