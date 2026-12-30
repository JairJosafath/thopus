// The demo with its project's daily budget spent (#943): the Project says so,
// and so does each Task named, whose app waits. The words are the operator's
// (internal/model/daily_budget.go).

import type { StoryData } from '../k8s/sources'
import type { Condition } from '../k8s/types'
import type { BudgetedProject } from '../model/dailyBudget'

export const PROJECT_DAY_SPENT =
  "The agents of project Webshop cost $51.30 today, at the project's daily budget of $50.00; " +
  "no run starts until 2026-12-25 00:00 UTC, or until you raise the project's budget"

/** Spends the day of the demo's project, with the Tasks named waiting for it. */
export function projectDaySpent(d: StoryData, tasks: string[]): void {
  const over = (type: string): Condition => ({
    type,
    status: 'False',
    reason: 'OverProjectDailyBudget',
    message: PROJECT_DAY_SPENT,
    lastTransitionTime: '2026-12-24T09:30:00Z',
  })
  const project = d.project as BudgetedProject
  project.spec = { ...project.spec, dailyBudgetUSD: 50 }
  project.status = {
    ...project.status,
    dailySpend: {
      day: '2026-12-24',
      resetsAt: '2026-12-25T00:00:00Z',
      costMilliUSD: 51_300,
      waitingTasks: tasks.length,
    },
    conditions: [...(project.status?.conditions ?? []), over('WithinDailyBudget')],
  }
  for (const t of d.tasks.filter((t) => tasks.includes(t.metadata.name)))
    t.status = {
      ...t.status,
      conditions: [...(t.status?.conditions ?? []).filter((c) => c.type !== 'Progressing'), over('Progressing')],
    }
}
