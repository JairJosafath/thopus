// The Work area's "Context per role" (docs/plans/done/harness-choice.md, step 10, #558).

import { describe, expect, it } from 'vitest'
import { demoStory } from '../demo/fixture'
import type { Task, TaskAgentRun } from '../k8s/types'
import { contextByRole } from './contextRoles'

const story = demoStory(Date.parse('2026-10-16T04:00:00Z'))

const task = (name: string, runs: TaskAgentRun[], extra: Partial<Task['spec']> = {}): Task => ({
  metadata: { name, namespace: 'shop' },
  spec: { unitRef: { name: 'api' }, agentRef: { name: 'impl' }, issue: 1, ...extra },
  status: { phase: 'Merged', runs },
})
const run = (role: string | undefined, first: number | undefined, more: Partial<TaskAgentRun> = {}): TaskAgentRun => ({
  round: 1,
  role,
  agent: 'impl',
  harness: 'claude-code',
  endedAt: '2026-10-01T00:00:00Z',
  ...(first === undefined ? {} : { context: { firstTurnTokens: first, promptBytes: 8_000 } }),
  ...more,
})

describe('Context per role', () => {
  it('takes the median first turn and overhead per role, harness and approach, in a Task’s order of roles', () => {
    const rows = contextByRole([
      task('a', [run('implement', 30_000), run('review', 28_000), run('implement', 32_000, { approach: 'lean' })]),
      task('b', [run('implement', 31_000, { approach: 'default' }), run('implement', 14_000, { approach: 'lean' })]),
      task('t', [run(undefined, 9_000)], { kind: 'Triage' }),
    ])
    expect(rows.map((r) => [r.role, r.harness, r.approach, r.runs, r.firstTurn, r.overhead])).toEqual([
      ['triage', 'claude-code', 'default', 1, 9_000, 7_000],
      // A run from before approaches ran the default way.
      ['implement', 'claude-code', 'default', 2, 30_500, 28_500],
      ['implement', 'claude-code', 'lean', 2, 23_000, 21_000],
      ['review', 'claude-code', 'default', 1, 28_000, 26_000],
    ])
  })

  it('leaves out a Benchmark’s runs, a run with no first turn, and one with no harness', () => {
    const benchmark = { benchmarkRef: { name: 'b' }, variant: 'lean', goal: 0, repetition: 1, base: 'x' }
    expect(
      contextByRole([
        task('bench', [run('implement', 14_000)], { benchmark }),
        task('none', [run('implement', undefined), run('implement', 0)]),
        task('who', [run('implement', 20_000, { harness: undefined })]),
      ]),
    ).toEqual([])
  })

  it('keeps one Agent’s runs when asked, in its namespace, with the newest harness version', () => {
    const rows = contextByRole(
      [
        task('a', [
          run('implement', 30_000, { context: { firstTurnTokens: 30_000, harnessVersion: '2.1.300' } }),
          run('implement', 30_000, {
            endedAt: '2026-10-02T00:00:00Z',
            context: { firstTurnTokens: 30_000, harnessVersion: '2.1.333' },
          }),
          run('review', 28_000, { agent: 'rev' }),
        ]),
        { ...task('elsewhere', [run('implement', 1_000)]), metadata: { name: 'elsewhere', namespace: 'other' } },
      ],
      { namespace: 'shop', name: 'impl' },
    )
    expect(rows.map((r) => [r.role, r.runs, r.harnessVersion])).toEqual([['implement', 2, '2.1.333']])
  })

  it('reads the demo’s real runs: the implementer and the reviewer, the default way', () => {
    expect(contextByRole(story.tasks).map((r) => [r.role, r.approach, r.runs, r.firstTurn, r.overhead])).toEqual([
      ['implement', 'default', 3, 31_600, 29_000],
      ['review', 'default', 3, 29_900, 28_250],
    ])
  })
})
