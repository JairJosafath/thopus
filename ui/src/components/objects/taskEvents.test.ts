import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import type { Task, TaskTransition } from '../../k8s/types'
import { TaskActivity } from './TaskActivity'
import {
  checksBadge,
  formatElapsed,
  RECENT_EVENTS,
  recentEvents,
  stepEvent,
  taskEvents,
  verdictBadge,
  type TaskEvent,
} from './taskEvents'

// #491: a Task's Activity is one timeline of Figma's Timeline events; a test
// per event type the resources produce (Tool call, Question, Result, Error,
// and the app's Step). Thought and Human message the Task never records.

const at = (min: number) => new Date(Date.UTC(2026, 11, 6, 10, min)).toISOString()
const step = (min: number, phase: TaskTransition['phase'], round?: number, reason?: string, message?: string) => ({
  at: at(min),
  phase,
  round,
  reason,
  message,
})

function task(status: Task['status'], spec: Partial<Task['spec']> = {}): Task {
  return {
    metadata: { name: 'shop-7', namespace: 'webshop' },
    spec: { agentRef: { name: 'impl' }, reviewerRef: { name: 'rev' }, unitRef: { name: 'shop' }, issue: 7, ...spec },
    status,
  }
}

const brief = (e: TaskEvent) => [e.type, e.label]
/** The page's text: tags dropped until none are left; no assertion needs an entity decoded. */
function text(html: string): string {
  let out = html
  for (let before = ''; before !== out;) {
    before = out
    out = out.replace(/<[^>]*>/g, '')
  }
  return out
}

describe('stepEvent: each history step as an event type', () => {
  it.each<[string, TaskTransition, TaskEvent['type'], string]>([
    ['a Step while its checks run', step(0, 'Checking', 1, 'Checking'), 'step', 'Checking'],
    ['a Question when it waits for approval', step(0, 'AwaitingApproval', 1), 'question', 'Waits for your approval'],
    ['a Question when Blocked on a Standard', step(0, 'Blocked', 1), 'question', 'Waits for a Standard change'],
    ['a Result when it merged', step(0, 'Merged', 2, 'Merged'), 'result', 'Merged'],
    ['a Result when a Benchmark run approved', step(0, 'Approved', 1), 'result', 'Approved, not merged'],
    ['an Error when it failed', step(0, 'Failed', 3, 'RoundsExhausted'), 'error', 'Failed'],
    [
      'an Error when a round was not accepted',
      step(0, 'Implementing', 3, 'NextRound'),
      'error',
      'Round 2 not accepted',
    ],
    ['a waiting Step', step(0, 'Implementing', 1, 'WaitingForSlot'), 'step', 'Implementing · waiting'],
    ['a Step for the rest', step(0, 'Pending'), 'step', 'Queued'],
  ])('%s', (_, h, type, label) => {
    const e = stepEvent(h, 0)
    expect(brief(e)).toEqual([type, label])
    expect(e.at).toBe(h.at)
  })

  it('keeps the phase, round and reason on their own line, and the message as the text', () => {
    const e = stepEvent(step(0, 'Failed', 3, 'RoundsExhausted', 'Failed after 3 rounds'), 4)
    expect(e).toMatchObject({
      key: 'step-4',
      step: 'Failed, round 3 · RoundsExhausted',
      message: 'Failed after 3 rounds',
    })
  })
})

describe('taskEvents', () => {
  it('makes a Tool call of each run the history started, in place of the step that started it', () => {
    const t = task({
      phase: 'Failed',
      history: [
        step(0, 'Pending'),
        step(1, 'Implementing', 1, 'Running', 'Starting round 1'),
        step(5, 'Checking', 1, 'Checking'),
        step(8, 'Reviewing', 1, 'Running'),
        step(12, 'Implementing', 2, 'NextRound', 'Round 1 was not accepted'),
        step(20, 'Failed', 2, 'RoundsExhausted'),
      ],
    })
    expect(taskEvents(t).map(brief)).toEqual([
      ['step', 'Queued'],
      ['tool', 'Ran implement'],
      ['step', 'Checking'],
      ['tool', 'Ran review'],
      // A NextRound step starts the round's run too, and stays: it says why.
      ['error', 'Round 1 not accepted'],
      ['tool', 'Ran implement'],
      ['error', 'Failed'],
    ])
  })

  it('puts a recorded run where it ended, after a step at the same moment, and the running one last', () => {
    const t = task({
      phase: 'Reviewing',
      round: 1,
      sandbox: 'shop-7-r1-review-a1',
      history: [step(0, 'Implementing', 1, 'Running'), step(10, 'Checking', 1, 'Checking'), step(12, 'Reviewing', 1)],
      runs: [
        { round: 1, role: 'implement', endedAt: at(10), model: 'sonnet', costMilliUSD: 840, tokens: { input: 212000 } },
      ],
    })
    expect(taskEvents(t).map(brief)).toEqual([
      ['step', 'Implementing'],
      ['step', 'Checking'],
      ['tool', 'Ran implement'],
      ['tool', 'Running review'],
    ])
    const running = taskEvents(t).at(-1)!
    expect(running.run).toMatchObject({ n: 2, current: true, at: at(12) })
  })

  it('shows the newest events and hides the earlier ones behind a count', () => {
    const many = Array.from({ length: RECENT_EVENTS + 5 }, (_, i) => stepEvent(step(i, 'Checking', 1), i))
    const recent = recentEvents(many, false)
    expect(recent.hidden).toBe(5)
    expect(recent.shown[0].key).toBe('step-5')
    expect(recentEvents(many, true)).toEqual({ shown: many, hidden: 0 })
  })
})

describe('the Activity tab', () => {
  it('draws each event with its label, and a run with its round, Agent and what it used', () => {
    const t = task({
      phase: 'Merged',
      round: 1,
      branch: 'task/shop-7',
      pullRequest: 12,
      pullRequestURL: 'https://git.example/shop/pulls/12',
      pullRequestSize: { additions: 40, deletions: 3 },
      checks: { state: 'success', commit: '0c9d3be1234', url: 'https://ci.example/1' },
      review: { verdict: 'approve', summary: 'Every criterion is met.' },
      followUps: ['https://git.example/shop/issues/15'],
      history: [step(0, 'Implementing', 1, 'Running'), step(30, 'Merged', 1, 'Merged', 'Merged pull request #12')],
      runs: [
        { round: 1, role: 'implement', endedAt: at(20), model: 'sonnet', costMilliUSD: 840, tokens: { input: 212000 } },
      ],
    })
    const html = renderToStaticMarkup(createElement(TaskActivity, { task: t, agents: [] }))
    const words = text(html)
    expect(html).toContain('task-event-result')
    expect(words).toContain('Merged pull request #12')
    expect(words).toContain('Ran implementrun 1')
    expect(words).toContain('round 1, implement by impl · ended')
    expect(words).toContain('sonnet · 212k tokens · $0.84')
    // Checks, review and evidence beside it.
    expect(words).toContain('ChecksPassed')
    expect(words).toContain('On commit 0c9d3be')
    expect(words).toContain('ReviewApproved')
    expect(words).toContain('task/shop-7')
    expect(words).toContain('PR #12 · +40 −3')
    expect(words).toContain('Filed #15')
  })

  // #558: each run's approach and context, its overhead an estimate the page says "about" of.
  it('shows a run’s approach and its first turn, about how much of it was the harness’s own', () => {
    const t = task({
      phase: 'Merged',
      round: 1,
      history: [step(0, 'Implementing', 1, 'Running'), step(30, 'Merged', 1, 'Merged')],
      runs: [
        {
          round: 1,
          role: 'implement',
          endedAt: at(20),
          model: 'sonnet',
          approach: 'lean',
          context: { firstTurnTokens: 14_300, promptBytes: 22_400, tools: 7, harnessVersion: '2.1.333' },
        },
        { round: 1, role: 'review', endedAt: at(25), model: 'opus', approach: 'default' },
      ],
    })
    const words = text(renderToStaticMarkup(createElement(TaskActivity, { task: t, agents: [] })))
    expect(words).toContain('sonnet · lean approach')
    expect(words).toContain(
      'Context: first turn 14,300 tokens, about 8,700 of them the harness’s own · 7 tools, 0 MCP servers · version 2.1.333',
    )
    // A run that reported no context says none; the approach still shows.
    expect(words).toContain('opus · default approach')
    expect(words.match(/Context:/g)).toHaveLength(1)
  })

  it('says a verifier that has not run as status text, not a link (UX review)', () => {
    const t = task({ phase: 'Reviewing', round: 1 }, { verifierRef: { name: 'checker' } })
    const html = renderToStaticMarkup(createElement(TaskActivity, { task: t, agents: [] }))
    expect(text(html)).toContain('Verifier checker: runs once the reviewer approves')
    expect(html).not.toMatch(/<a[^>]*>[^<]*Verifier/)
    expect(text(html)).toContain('No checks reported yet')
    expect(text(html)).toContain('No branch or pull request yet.')
  })

  it('shows how long the running run has run', () => {
    expect(formatElapsed(42_000)).toBe('0:42')
    expect(formatElapsed(3_725_000)).toBe('1:02:05')
    expect(formatElapsed(-5)).toBe('0:00')
  })

  it.each([
    ['success', 'ok', 'Passed'],
    ['failure', 'error', 'Failed'],
    ['pending', 'progress', 'Running'],
    [undefined, 'neutral', 'Not reported'],
  ])('reads checks %s as a %s badge', (state, tone, label) => {
    expect(checksBadge(state)).toEqual({ tone, label })
  })

  it.each([
    ['approve', 'ok', 'Approved'],
    ['changes', 'error', 'Changes asked'],
    [undefined, 'neutral', 'No verdict yet'],
  ])('reads a review verdict %s as a %s badge', (verdict, tone, label) => {
    expect(verdictBadge(verdict)).toEqual({ tone, label })
  })
})
