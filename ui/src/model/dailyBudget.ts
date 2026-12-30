// The daily budget of an app (docs/plans/done/daily-budget.md, #755) and of a
// whole project (#943): what the agent runs cost today, from the Problem's or
// the Project's status, and when what waits goes on.

import { findCondition, type Problem, type Project, type Task } from '../k8s/types'
import { formatCost } from './problem'

type DailySpend = NonNullable<NonNullable<Problem['status']>['dailySpend']>

/** A Project with its daily budget and what its apps' runs cost today (#943). */
export type BudgetedProject = Project & {
  spec?: { dailyBudgetUSD?: number }
  status?: { dailySpend?: DailySpend }
}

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
  return spendOf(problem.spec.dailyBudgetUSD, problem.status?.dailySpend)
}

/** Today's spend of a whole project with a daily budget, all its apps together (#943). */
export function projectTodaySpend(project: BudgetedProject): TodaySpend | undefined {
  return spendOf(project.spec?.dailyBudgetUSD, project.status?.dailySpend)
}

/**
 * What a Task that waits for its project's budget says: the project, the amount
 * and the hour it goes on. Undefined for any other Task.
 */
export function waitsForProjectBudget(task: Task): string | undefined {
  const cond = findCondition(task.status?.conditions, 'Progressing')
  return cond?.reason === 'OverProjectDailyBudget' ? (cond.message ?? '') : undefined
}

function spendOf(budget: number | undefined, spend: DailySpend | undefined): TodaySpend | undefined {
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
