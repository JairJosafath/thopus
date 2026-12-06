import { describe, expect, it } from 'vitest'
import type { Task } from '../../k8s/types'
import { cardMeta, cardStatus, overflowLabel, overflowOf, type ColumnBox } from './board'

// Five 280px columns 12px apart, as the board lays them out (#490).
const columns: ColumnBox[] = ['Queued', 'Implementing', 'Reviewing', 'Verifying', 'Done'].map((label, i) => ({
  key: label.toLowerCase(),
  label,
  count: i + 1,
  left: i * 292,
  width: 280,
}))

const keys = (cs: ColumnBox[]) => cs.map((c) => c.key)

describe('overflowOf', () => {
  it.each([
    // [what, scrollLeft, viewWidth, before, after]
    ['all fit: no cue', 0, 1500, [], []],
    ['the last two past the right edge', 0, 900, [], ['verifying', 'done']],
    ['a column mostly in view counts as shown', 0, 1040, [], ['done']],
    ['a column mostly out of view counts as hidden', 0, 1000, [], ['verifying', 'done']],
    ['scrolled to the end: the first ones on the left', 560, 900, ['queued', 'implementing'], []],
    ['scrolled to the middle: both sides', 300, 600, ['queued'], ['verifying', 'done']],
  ])('%s', (_what, scrollLeft, viewWidth, before, after) => {
    const o = overflowOf(columns, scrollLeft, viewWidth)
    expect(keys(o.before)).toEqual(before)
    expect(keys(o.after)).toEqual(after)
  })
})

describe('overflowLabel', () => {
  it('names each hidden stage with its count', () => {
    expect(overflowLabel(columns.slice(3))).toBe('Verifying 4 · Done 5')
    expect(overflowLabel([])).toBe('')
  })
})

const NOW = Date.parse('2026-06-01T12:00:00Z')
const task = (status: Record<string, unknown>) =>
  ({ metadata: { name: 't', namespace: 'ns' }, spec: { agentRef: { name: 'a' } }, status }) as unknown as Task

describe('cardStatus', () => {
  it.each([
    // [what, status, column, label, tone, actor]
    ['merged', { phase: 'Merged' }, 'done', 'Merged', 'ok', undefined],
    ['failed', { phase: 'Failed' }, 'done', 'Failed', 'error', undefined],
    ['a spec waiting for a person', { phase: 'Reviewing' }, 'approval', 'Needs you', 'waiting', 'human'],
    [
      'an agent whose service is away',
      {
        phase: 'Implementing',
        agentBackAt: '2026-06-01T12:38:00Z',
        conditions: [{ type: 'Progressing', status: 'True', reason: 'AgentUnavailable' }],
      },
      'implement',
      'Agent back',
      'waiting',
      'agent',
    ],
    ['queued', { phase: 'Pending' }, 'queued', 'Queued', 'neutral', undefined],
    [
      'waiting for a slot',
      { phase: 'Pending', slotWaitSince: '2026-06-01T11:00:00Z' },
      'slot',
      'Waiting',
      'waiting',
      undefined,
    ],
    ['CI failed', { phase: 'Checking', checks: { state: 'failure' } }, 'checks', 'CI failed', 'error', undefined],
    ['CI running', { phase: 'Checking', checks: { state: 'pending' } }, 'checks', 'CI running', 'progress', undefined],
    ['an agent at work', { phase: 'Implementing' }, 'implement', 'Running', 'progress', 'agent'],
  ] as const)('%s', (_what, status, column, label, tone, actor) => {
    const s = cardStatus(task(status), column, NOW)
    expect(s.label.startsWith(label)).toBe(true)
    expect([s.tone, s.actor]).toEqual([tone, actor])
  })
})

describe('cardMeta', () => {
  it('says the round of its most, CI and the verdict while it runs', () => {
    const t = task({
      phase: 'Reviewing',
      round: 2,
      checks: { state: 'success' },
      review: { verdict: 'request-changes' },
    })
    expect(cardMeta(t, 'review', 3)).toEqual(['round 2/3', 'CI passed', 'changes asked'])
  })
  it('leaves CI out in the CI column, whose status says it', () => {
    expect(cardMeta(task({ phase: 'Checking', round: 1, checks: { state: 'pending' } }), 'checks')).toEqual(['round 1'])
  })
  it('says only the round of an ended Task', () => {
    expect(cardMeta(task({ phase: 'Merged', round: 1, checks: { state: 'success' } }), 'done', 3)).toEqual([
      'round 1/3',
    ])
  })
})
