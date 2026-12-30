import { describe, expect, it } from 'vitest'
import { demoStory } from '../demo/fixture'
import { PROJECT_DAY_SPENT, projectDaySpent } from '../demo/projectBudget'
import { removalWait, SETUP_FAULTS, setupFault } from '../demo/setupFault'
import type { StoryData } from '../k8s/sources'
import type { Problem, ProblemPhase } from '../k8s/types'
import { decisions } from './decisions'
import { appCostMilliUSD, appStory, costLine, type AppStory } from './story'

const NOW = Date.parse('2026-12-08T12:00:00Z')

/** The demo project, changed by `change` on a fresh copy. */
function demo(change?: (d: StoryData) => void): StoryData {
  const d = demoStory(NOW)
  change?.(d)
  return d
}

const problem = (d: StoryData, name: string): Problem => d.problems.find((p) => p.metadata.name === name)!

function storyOf(d: StoryData, name: string, quiet = false): AppStory {
  return appStory(problem(d, name), { decisions: quiet ? [] : decisions(d), units: d.units, tasks: d.tasks })
}

/** A demo app put in another phase, with nothing waiting on a person. */
function inPhase(name: string, phase: ProblemPhase, round = 2): (d: StoryData) => void {
  return (d) => {
    const p = problem(d, name)
    p.status = { ...p.status, phase, round, needsYou: [], conditions: [], failed: [], suggestions: [] }
    p.spec = { ...p.spec, paused: false }
  }
}

/** Kind names and fields that never show outside Advanced (D1). */
const KUBERNETES = /\b(Problem|Unit|Task|Crew|NeedsInput|kubectl|spec\.|status\.)\b/

describe('appStory: an app’s story per phase, from the demo (#570)', () => {
  const cases: {
    name: string
    data: () => StoryData
    app: string
    want: Partial<AppStory>
    /** A part of what comes next, when it isn't exact. */
    next?: RegExp
    /** Nothing waits on a person anywhere in the project. */
    quiet?: boolean
  }[] = [
    {
      name: 'hand-written: no planner, nothing waits',
      data: () => demo(),
      app: 'stock',
      want: { now: 'Written by hand.', tone: 'ok', yours: false, steerable: false, waiting: 0 },
    },
    {
      name: 'pending: the first round starts by itself',
      data: () => demo(inPhase('returns', 'Pending', 0)),
      app: 'returns',
      want: {
        now: 'Waiting for its first round.',
        next: 'Nothing to do: the first round starts by itself.',
        tone: 'progress',
        yours: false,
      },
    },
    {
      name: 'planning: the planner works on its round',
      data: () => demo(),
      app: 'returns',
      want: {
        now: 'The planner is working on round 1.',
        means: 'It turns your idea and what you asked for into a plan.',
        tone: 'progress',
        yours: false,
        waiting: 0,
      },
    },
    {
      name: 'applying: thopus sets up what the round planned',
      data: () => demo(inPhase('returns', 'Applying', 1)),
      app: 'returns',
      want: { now: 'thopus is setting up what round 1 planned.', tone: 'progress', yours: false },
    },
    {
      name: 'needs input: the planner’s question, pinned, is what comes next',
      data: () => demo(),
      app: 'loyalty-points',
      want: {
        now: 'The planner has a question for you.',
        means:
          'Which payment provider pays out redeemed points, the existing one or a new one? Add a prompt that says which.',
        next: 'Answer it: your answer starts round 2.',
        tone: 'waiting',
        yours: true,
        waiting: 1,
        cost: '$0.10 so far',
      },
    },
    ...SETUP_FAULTS.map((fault) => ({
      name: `needs input, but the planner asked nothing (#919): ${fault}`,
      data: () => demo((d) => setupFault(d, 'loyalty-points', fault)),
      app: 'loyalty-points',
      want: {
        now: 'It can’t go on: its setup needs a fix.',
        means: fault,
        next: 'Whoever runs thopus fixes it; then the app goes on by itself.',
        tone: 'waiting' as const,
        yours: true,
        waiting: 1,
        setupFault: true,
      },
    })),
    {
      name: 'waits for a name to be freed, which asks nobody (#922)',
      data: () => demo((d) => removalWait(d, 'loyalty-points')),
      app: 'loyalty-points',
      want: {
        now: 'Waiting for thopus to finish removing something.',
        means: 'What had a name this app needs is still going away, which mostly takes seconds.',
        next: 'Nothing to do: it goes on by itself.',
        tone: 'progress',
        yours: false,
        waiting: 0,
        setupFault: false,
      },
    },
    {
      name: 'failed: ask for a change to try again',
      data: () => demo(inPhase('returns', 'Failed', 1)),
      app: 'returns',
      want: { now: 'Round 1 failed.', next: 'Ask for a change to try again.', tone: 'error', yours: true },
    },
    {
      name: 'planned, a prompt waiting: the next round takes it by itself',
      data: () => demo(inPhase('webshop', 'Planned', 3)),
      app: 'webshop',
      want: {
        now: 'Round 3 is planned: 1 of 4 parts ready.',
        means: 'What you asked for last waits for round 4, which starts by itself.',
        next: 'Nothing to do: round 4 starts by itself.',
        tone: 'ok',
        yours: false,
      },
      quiet: true,
    },
    {
      name: 'planned, nothing waiting: what the crews do',
      data: () => demo(inPhase('product-feedback', 'Planned', 2)),
      app: 'product-feedback',
      want: {
        now: 'Round 2 is planned: no parts yet.',
        means: 'The crews build it, issue by issue, and ship what passes review.',
        next: 'Nothing waits on you. Ask for a change any time.',
        tone: 'ok',
        yours: false,
      },
      quiet: true,
    },
    {
      name: 'planned, decisions waiting: the oldest is what comes next, the rest counted',
      data: () => demo(),
      app: 'webshop',
      want: { tone: 'waiting', yours: true },
      next: /, and \d+ more decisions\.$/,
    },
    {
      name: 'paused: resume it, then the decision it holds',
      data: () => demo(),
      app: 'gift-cards',
      want: { now: 'Paused.', means: 'It starts nothing new; work already running finishes.', tone: 'waiting' },
      next: /^Resume it when you are ready\./,
    },
  ]
  for (const c of cases) {
    it(c.name, () => {
      const story = storyOf(c.data(), c.app, c.quiet)
      expect(story).toMatchObject(c.want)
      if (c.next) expect(story.next).toMatch(c.next)
      // Never a kind name, a condition reason or a field outside Advanced (D1).
      for (const line of [story.now, story.means, story.next, story.cost, ...story.rounds.map((r) => r.line)]) {
        expect(line).not.toMatch(KUBERNETES)
      }
    })
  }

  it('pins the planner’s question first, from the one list of decisions (#568)', () => {
    const story = storyOf(demo(), 'loyalty-points')
    expect(story.pinned).toMatchObject({ kind: 'question', verb: 'Answer', app: 'loyalty-points' })
  })

  it('counts what waits on the owner as Decisions counts it for the app', () => {
    const d = demo()
    const all = decisions(d).filter((x) => x.app === 'webshop').length
    expect(all).toBeGreaterThan(1)
    expect(storyOf(d, 'webshop')).toMatchObject({ waiting: all, pinned: { app: 'webshop' } })
  })

  it('tells its rounds in words, newest first', () => {
    const story = storyOf(demo(), 'loyalty-points')
    expect(story.rounds).toEqual([
      { round: 1, line: 'Round 1 asked you a question: Asked how points are paid out', tone: 'waiting' },
    ])
  })

  it('says pausing stops running work too when its runs are paused', () => {
    const story = storyOf(
      demo((d) => {
        problem(d, 'gift-cards').spec.pauseRuns = true
      }),
      'gift-cards',
    )
    expect(story.means).toBe('It starts nothing new, and its running work is paused too.')
  })
})

describe('costLine: one cost line per app', () => {
  it('adds what its work’s agent runs cost to what planning cost', () => {
    const d = demo()
    const webshop = problem(d, 'webshop')
    const planning = webshop.status?.costMilliUSD ?? 0
    const total = appCostMilliUSD(webshop, d.units, d.tasks)
    expect(total).toBeGreaterThan(planning)
    expect(costLine(webshop, d.units, d.tasks)).toMatch(/^\$\d+\.\d\d so far · today \$13\.73 of \$20\.00$/)
    webshop.spec.dailyBudgetUSD = undefined
    expect(costLine(webshop, d.units, d.tasks)).toMatch(/^\$\d+\.\d\d so far$/)
  })

  it('says nothing was spent before any run', () => {
    const d = demo()
    expect(costLine(problem(d, 'stock'), [], [])).toBe('Nothing spent yet')
  })

  it('counts only the work of its own project', () => {
    const d = demo()
    const webshop = problem(d, 'webshop')
    const elsewhere = d.tasks.map((t) => ({ ...t, metadata: { ...t.metadata, namespace: 'other' } }))
    expect(appCostMilliUSD(webshop, d.units, elsewhere)).toBe(webshop.status?.costMilliUSD ?? 0)
  })
})

describe('an app whose project spent its daily budget (#943)', () => {
  const spent = (name: string, task: string, phase: ProblemPhase = 'Planning') =>
    storyOf(
      demo((d) => {
        inPhase(name, phase)(d)
        projectDaySpent(d, [task])
      }),
      name,
      true,
    )

  it('says what it waits for, how much and until when, and asks nothing of its own', () => {
    expect(spent('webshop', 'orders-api-13')).toMatchObject({
      now: 'Waiting: today’s budget of its project is spent.',
      means: `${PROJECT_DAY_SPENT}.`,
      next: 'Nothing to do: it goes on by itself then.',
      yours: false,
      tone: 'waiting',
    })
  })

  it('leaves an app none of whose work waits, and one that failed, as they are', () => {
    expect(spent('loyalty-points', 'orders-api-13').now).not.toMatch(/budget/)
    expect(spent('webshop', 'orders-api-13', 'Failed').now).not.toMatch(/budget/)
  })
})
