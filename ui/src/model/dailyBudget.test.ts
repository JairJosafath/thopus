import { describe, expect, it } from 'vitest'
import type { Problem } from '../k8s/types'
import { todaySpend } from './dailyBudget'
import { describeCondition } from './describe'

// #755: what an app's page says of its daily budget.
const app = (dailyBudgetUSD?: number, spend?: NonNullable<Problem['status']>['dailySpend']): Problem => ({
  apiVersion: 'factory.thopus.io/v1beta1',
  kind: 'Problem',
  metadata: { name: 'shop' },
  spec: { dailyBudgetUSD },
  status: { dailySpend: spend },
})
const day = { day: '2026-12-24', resetsAt: '2026-12-25T00:00:00Z' }

describe('todaySpend', () => {
  it.each([
    ['below the budget', app(20, { ...day, costMilliUSD: 3210 }), false, 'today $3.21 of $20.00'],
    ['before any run', app(20, day), false, 'today $0.00 of $20.00'],
    [
      'with runs of unknown cost',
      app(20, { ...day, costMilliUSD: 3210, runsWithoutCost: 1 }),
      false,
      'today $3.21 of $20.00, and 1 run of unknown cost',
    ],
    [
      'at the budget',
      app(3, { ...day, costMilliUSD: 3000 }),
      true,
      'today $3.00 of $3.00: no new work until 2026-12-25 00:00 UTC',
    ],
    ['just raised', app(4, { ...day, costMilliUSD: 3000 }), false, 'today $3.00 of $4.00'],
  ])('%s', (_, problem, spent, line) => {
    expect(todaySpend(problem)).toMatchObject({ spent, line })
  })

  it('says nothing without a budget, or before the operator reports the day', () => {
    expect(todaySpend(app())).toBeUndefined()
    expect(todaySpend(app(20))).toBeUndefined()
  })

  it.each(['OverDailyBudget', 'OverProjectDailyBudget'])('a spent day waits, and is no error: %s', (reason) => {
    const cond = { type: 'WithinDailyBudget', status: 'False' as const, reason }
    expect(describeCondition(cond)).toMatchObject({
      tone: 'waiting',
      title: 'Today’s budget is spent, so no agent run starts until tomorrow',
    })
  })
})
