import { describe, expect, it } from 'vitest'
import { REMOVAL_WAIT } from '../demo/setupFault'
import type { Problem, ProblemApp, ProblemFailedKind, ProblemPhase } from '../k8s/types'
import {
  AUTOPILOT_MODES,
  describeAutopilot,
  describeProblem,
  describeProblemApp,
  describeNextRelease,
  describeProblemPhase,
  describeCost,
  describeFailedIssue,
  describeUsage,
  formatCost,
  formatTokens,
  pauseAction,
  pauseRunsAction,
  sortProblems,
} from './problem'

function problem(name: string, created: string, extra: Partial<Problem> = {}): Problem {
  return { metadata: { name, creationTimestamp: created }, spec: { idea: `Idea ${name}` }, ...extra }
}

/** A Problem whose autopilot is Off: failed issues wait for a prompt. */
function off(name: string, created: string): Problem {
  return problem(name, created, { spec: { idea: `Idea ${name}`, autopilot: 'Off' } })
}

describe('describeProblemPhase', () => {
  it.each<[ProblemPhase | undefined, string, string]>([
    ['Pending', 'Pending', 'waiting'],
    ['Planning', 'Planning', 'progress'],
    ['Applying', 'Applying', 'progress'],
    ['Planned', 'Planned', 'ok'],
    ['NeedsInput', 'Needs your input', 'waiting'],
    ['Failed', 'Failed', 'error'],
    [undefined, 'No status yet', 'unknown'],
  ])('%s', (phase, label, tone) => {
    const info = describeProblemPhase(phase)
    expect(info).toMatchObject({ label, tone })
    expect(info.explanation).not.toBe('')
  })
})

describe('describeProblem', () => {
  it('splits the prompts into planned and waiting', () => {
    const view = describeProblem({
      ...problem('shop', '2026-01-01T00:00:00Z'),
      spec: { idea: 'A shop', prompts: ['Use Stripe', 'Add gift cards', 'Ship to Belgium'] },
      status: { phase: 'Planned', round: 2, promptsPlanned: 1, costMilliUSD: 1234 },
    })
    expect(view.prompts).toEqual([
      { text: 'Use Stripe', planned: true },
      { text: 'Add gift cards', planned: false },
      { text: 'Ship to Belgium', planned: false },
    ])
    expect(view).toMatchObject({ waitingPrompts: 2, round: 2, needsInput: undefined })
    expect(view.usage?.line).toBe('$1.23')
  })

  it('counts the retired prompts when it splits the rest', () => {
    const view = describeProblem({
      ...problem('shop', '2026-01-01T00:00:00Z'),
      spec: { idea: 'A shop', prompts: ['Add gift cards', 'Ship to Belgium'], promptsRetired: 11 },
      status: { phase: 'Planned', round: 9, promptsPlanned: 12 },
    })
    expect(view.prompts).toEqual([
      { text: 'Add gift cards', planned: true },
      { text: 'Ship to Belgium', planned: false },
    ])
    expect(view.waitingPrompts).toBe(1)
    expect(view.promptsWritten).toBe(13)
  })

  it('lists the reviewer suggestions and how many wait in all', () => {
    const view = describeProblem({
      ...problem('shop', ''),
      status: {
        phase: 'Planned',
        suggestions: [{ unit: 'api', number: 5, title: 'Escape input', url: 'http://g/5', criteria: true }],
        suggestionsWaiting: 60,
      },
    })
    expect(view.suggestions).toEqual([{ unit: 'api', number: 5, title: 'Escape input', url: 'http://g/5' }])
    expect(view.suggestionsWaiting).toBe(60)
    expect(view.phase.explanation).toBe(
      'The last round is done; 60 reviewer suggestions wait for your answer in a prompt.',
    )
  })

  it('counts the listed suggestions when no total is given, and has none by default', () => {
    const some = describeProblem({
      ...problem('shop', ''),
      status: { phase: 'Planned', suggestions: [{ unit: 'api', number: 5 }] },
    })
    expect(some.suggestionsWaiting).toBe(1)
    expect(some.phase.explanation).toContain('1 reviewer suggestion waits')
    const none = describeProblem({ ...problem('shop', ''), status: { phase: 'Planned' } })
    expect(none).toMatchObject({ suggestions: [], suggestionsWaiting: 0 })
    expect(none.phase.explanation).toBe('The last round is done and no prompt is waiting.')
  })

  it('lists the failed issues with their reasons and marks them in the issue list', () => {
    const view = describeProblem({
      ...off('lens', ''),
      status: {
        phase: 'Planned',
        issues: [
          { repository: 'lens/cel-lens-cli', number: 1, url: 'http://g/cli/1', title: 'CLI' },
          { repository: 'lens/cel-lens-core', number: 1, title: 'Checker' },
          { repository: 'lens/cel-lens-core', number: 2, title: 'Parser' },
        ],
        failed: [
          {
            unit: 'cel-lens-cli',
            number: 1,
            url: 'http://g/cli/1',
            title: 'CLI',
            kind: 'failed',
            reason: 'Task cel-lens-cli-1 failed: the agent made no changes',
            tries: 1,
          },
          { unit: 'cel-lens-core', number: 2, kind: 'exhausted', reason: '', tries: 3 },
        ],
        failedWaiting: 2,
      },
    })
    expect(view.failed).toEqual([
      {
        unit: 'cel-lens-cli',
        number: 1,
        url: 'http://g/cli/1',
        title: 'CLI',
        kind: 'failed',
        reason: 'Task cel-lens-cli-1 failed: the agent made no changes',
        tries: 1,
        note: undefined,
        asked: false,
      },
      {
        unit: 'cel-lens-core',
        number: 2,
        url: undefined,
        title: undefined,
        kind: 'exhausted',
        reason: 'Agents tried it as often as a Crew does.',
        tries: 3,
        note: 'It won’t be tried again as it is: it will be filed again, reworded or split.',
        asked: false,
      },
    ])
    expect(view.failedWaiting).toBe(2)
    expect(view.issues.map((i) => i.failed)).toEqual([true, false, true])
    expect(view.phase.explanation).toBe('The last round is done; 2 failed issues wait for your answer in a prompt.')
  })

  it('counts failed issues and suggestions together, and the listed ones when no total is given', () => {
    const view = describeProblem({
      ...off('lens', ''),
      status: {
        phase: 'Planned',
        failed: [{ unit: 'api', number: 3, kind: 'merged' }],
        suggestionsWaiting: 2,
      },
    })
    expect(view.failedWaiting).toBe(1)
    expect(view.failed[0]).toMatchObject({ reason: 'A Task merged it already.', tries: 0 })
    expect(view.failed[0].note).toContain('closed')
    expect(view.phase.explanation).toBe(
      'The last round is done; 1 failed issue and 2 reviewer suggestions wait for your answer in a prompt.',
    )
    const one = describeProblem({
      ...off('lens', ''),
      status: { phase: 'Planned', failed: [{ unit: 'api', number: 3, kind: 'person' }] },
    })
    expect(one.phase.explanation).toBe('The last round is done; 1 failed issue waits for your answer in a prompt.')
  })

  it('has no failed issues by default and marks none', () => {
    const none = describeProblem({
      ...problem('lens', ''),
      status: { phase: 'Planned', issues: [{ repository: 'lens/api', number: 1 }] },
    })
    expect(none).toMatchObject({ failed: [], failedWaiting: 0 })
    expect(none.issues[0].failed).toBe(false)
  })

  it.each<[ProblemFailedKind, string]>([
    ['unclear', 'It has no acceptance criteria.'],
    ['merged', 'A Task merged it already.'],
    ['exhausted', 'Agents tried it as often as a Crew does.'],
    ['failed', 'Its last Task failed.'],
    ['person', 'Handed back by a person; see the issue.'],
    ['byHand', 'Needs a person; see the issue.'],
  ])('gives a %s issue a reason when the operator gave none', (kind, reason) => {
    expect(describeFailedIssue({ unit: 'api', number: 1, kind, reason: '  ' }).reason).toBe(reason)
  })

  it('takes the NeedsInput sentence only while it is True', () => {
    const needs = (status: 'True' | 'False') =>
      describeProblem({
        ...problem('shop', ''),
        status: {
          phase: status === 'True' ? 'NeedsInput' : 'Planned',
          conditions: [{ type: 'NeedsInput', status, reason: 'PlannerNeedsInput', message: 'Which provider?' }],
        },
      }).needsInput
    expect(needs('True')).toBe('Which provider?')
    expect(needs('False')).toBeUndefined()
  })

  // The operator's own wait and the planner's question have the same phase: the condition's reason tells them apart.
  it('takes what the operator waits for as a setup fault, never as a question (#919)', () => {
    const view = (status: 'True' | 'False', reason: string) =>
      describeProblem({
        ...problem('shop', ''),
        status: {
          phase: status === 'True' ? 'NeedsInput' : 'Planned',
          conditions: [{ type: 'NeedsInput', status, reason, message: 'Agent planner is missing.' }],
        },
      })
    const fault = view('True', 'NotFound')
    expect(fault).toMatchObject({ needsInput: undefined, setupFault: 'Agent planner is missing.', needsYouWaiting: 1 })
    expect(fault.needsYou.map((n) => n.kind)).toEqual(['Setup'])
    expect(fault.phase.label).toBe('Needs a setup fix')
    const question = view('True', 'PlannerNeedsInput')
    expect(question).toMatchObject({ needsInput: 'Agent planner is missing.', setupFault: undefined })
    expect(question.phase.label).toBe('Needs your input')
    expect(view('False', 'Resolved')).toMatchObject({ needsInput: undefined, setupFault: undefined, needsYou: [] })
  })

  it('takes a wait that ends by itself as neither a question nor a setup fault, and counts nothing (#922)', () => {
    const view = (paused: boolean, reason: string) =>
      describeProblem({
        ...problem('shop', ''),
        spec: { idea: 'A shop.', paused },
        status: {
          phase: 'Planning',
          conditions: [{ type: 'NeedsInput', status: 'False', reason, message: REMOVAL_WAIT }],
        },
      })
    const wait = view(false, 'WaitsForRemoval')
    expect(wait).toMatchObject({ wait: REMOVAL_WAIT, needsInput: undefined, setupFault: undefined, needsYouWaiting: 0 })
    expect(wait.needsYou).toEqual([])
    expect(wait.phase).toMatchObject({ label: 'Planning', tone: 'progress', explanation: REMOVAL_WAIT })
    expect(view(false, 'Resolved').wait).toBeUndefined()
    // A paused one goes on when it is resumed, not by itself.
    expect(view(true, 'WaitsForRemoval').wait).toBeUndefined()
  })

  it('says why a failed round failed, from the Planned condition', () => {
    const view = describeProblem({
      ...problem('shop', ''),
      status: { phase: 'Failed', conditions: [{ type: 'Planned', status: 'False', message: 'The plan is invalid.' }] },
    })
    expect(view.failure).toBe('The plan is invalid.')
  })

  it('says what still runs while paused, from the Paused condition, and nothing once resumed', () => {
    const view = (paused: boolean, status?: 'True' | 'False', message = 'Paused; 1 Task still running: shop-api-4') =>
      describeProblem({
        ...problem('shop', ''),
        spec: { idea: 'Idea', paused },
        status: { conditions: status ? [{ type: 'Paused', status, reason: 'Paused', message }] : [] },
      })
    expect(view(true, 'True')).toMatchObject({ paused: true, pausedNote: 'Paused; 1 Task still running: shop-api-4' })
    expect(view(true, 'True', 'Paused; nothing is running').pausedNote).toBe('Paused; nothing is running')
    // Just paused: the operator has not set the condition yet, or still says Not paused.
    expect(view(true).pausedNote).toBe('Pausing; the factory has not said yet what still runs.')
    expect(view(true, 'False', 'Not paused').pausedNote).toBe('Pausing; the factory has not said yet what still runs.')
    expect(view(false, 'False', 'Not paused')).toMatchObject({ paused: false, pausedNote: undefined })
    expect(view(false, 'True')).toMatchObject({ paused: false, pausedNote: undefined })
  })

  it('copes with a Problem the factory has not reported on', () => {
    const view = describeProblem(problem('new', ''))
    expect(view).toMatchObject({
      phase: { label: 'No status yet' },
      prompts: [],
      choices: [],
      created: [],
      issues: [],
      round: 0,
      paused: false,
      pausedNote: undefined,
      usage: undefined,
      rounds: [],
    })
  })
})

describe('pauseAction', () => {
  it('pauses a running Problem and resumes a paused one', () => {
    expect(pauseAction({ paused: false })).toMatchObject({ label: 'Pause', paused: true })
    expect(pauseAction({ paused: true })).toMatchObject({ label: 'Resume', paused: false })
  })
})

describe('pauseRunsAction', () => {
  it('pauses running Tasks and resumes paused ones, from spec.pauseRuns (#1995)', () => {
    expect(pauseRunsAction(false, 'problem')).toMatchObject({ label: 'Pause runs', pauseRuns: true })
    expect(pauseRunsAction(true, 'crew')).toMatchObject({ label: 'Resume runs', pauseRuns: false })
  })

  it('reads spec.pauseRuns into the view', () => {
    const paused = problem('b', '2026-10-01T00:00:00Z', { spec: { idea: 'x', paused: true, pauseRuns: true } })
    expect(describeProblem(paused)).toMatchObject({ paused: true, pauseRuns: true })
    expect(describeProblem(problem('c', '2026-10-01T00:00:00Z')).pauseRuns).toBe(false)
  })
})

describe('formatCost', () => {
  it.each([
    [0, '$0.00'],
    [5, '<$0.01'],
    [10, '$0.01'],
    [420, '$0.42'],
    [12_345, '$12.35'],
  ])('%d', (milli, want) => {
    expect(formatCost(milli)).toBe(want)
  })

  // #143: a cost under zero, or one that is no number, is no cost. It shows as
  // none, as the report's page writes it, never as "$-1.50" or "$NaN".
  it.each([
    ['a cost under zero', -1500],
    ['a hair under zero', -0.001],
    ['a cost of NaN', NaN],
    ['an endless cost', Infinity],
    ['and its opposite', -Infinity],
  ])('#143: %s shows as no cost', (_, milli) => {
    expect(formatCost(milli)).toBe('–')
  })
})

describe('sortProblems', () => {
  it('puts the newest first, then by name', () => {
    const sorted = sortProblems([
      problem('old', '2026-01-01T00:00:00Z'),
      problem('b', '2026-02-01T00:00:00Z'),
      problem('a', '2026-02-01T00:00:00Z'),
      problem('pending', ''),
    ])
    expect(sorted.map((b) => b.metadata.name)).toEqual(['a', 'b', 'old', 'pending'])
  })

  it('orders one name and time in two namespaces by namespace, in either input order (#190)', () => {
    const in_ = (namespace: string): Problem => ({
      ...problem('same', '2026-02-01T00:00:00Z'),
      metadata: { name: 'same', namespace, creationTimestamp: '2026-02-01T00:00:00Z' },
    })
    const rows = [in_('zeta'), in_('apps'), in_('mid')]
    for (const input of [rows, [...rows].reverse()]) {
      expect(sortProblems(input).map((b) => b.metadata.namespace)).toEqual(['apps', 'mid', 'zeta'])
    }
  })
})

describe('describeCost', () => {
  it.each([
    [undefined, undefined, undefined],
    [1234, 0, '$1.23'],
    [0, 2, 'cost not reported by the agent'],
    [1234, 1, '$1.23, plus 1 run whose cost the agent didn’t report'],
    [1234, 3, '$1.23, plus 3 runs whose cost the agent didn’t report'],
  ])('%s with %s runs not reported is %s', (milli, without, want) => {
    expect(describeCost(milli, without)).toBe(want)
  })

  it('says how many runs had their cost estimated from their tokens (#58)', () => {
    expect(describeCost(2000, 0, 1)).toBe('$2.00 (1 run estimated from tokens)')
    expect(describeCost(2000, 1, 2)).toBe(
      '$2.00 (2 runs estimated from tokens), plus 1 run whose cost the agent didn’t report',
    )
  })

  it('says on the Problem when the agent reported no cost', () => {
    const view = describeProblem({
      ...problem('shop', '2026-01-01T00:00:00Z'),
      status: { phase: 'Planned', round: 1, runsWithoutCost: 1 },
    })
    expect(view.usage?.line).toBe('cost not reported by the agent')
  })
})

describe('formatTokens', () => {
  it.each([
    [0, '0'],
    [950, '950'],
    [1_000, '1k'],
    [9_500, '9.5k'],
    [9_960, '10k'],
    [142_000, '142k'],
    [999_499, '999k'],
    [999_500, '1M'],
    [1_400_000, '1.4M'],
    [12_300_000, '12M'],
  ])('%d', (n, want) => {
    expect(formatTokens(n)).toBe(want)
  })
})

describe('describeUsage', () => {
  it('shows the cost, the tokens with their cache reads, and the largest agent run', () => {
    const usage = describeUsage(6_120, 0, {
      input: 40_000,
      output: 160_000,
      cacheRead: 1_100_000,
      cacheWrite: 100_000,
      largestSession: 112_000,
    })
    expect(usage).toEqual({
      cost: '$6.12',
      tokens: '1.4M tokens, 1.1M of them cache reads',
      largestRun: 'largest run 112k',
      pastLimit: false,
      line: '$6.12 · 1.4M tokens, 1.1M of them cache reads · largest run 112k',
    })
  })

  it('marks a largest agent run past the Agent’s limit, and none when the limit is unknown', () => {
    const usage = describeUsage(6_120, 0, { output: 1_400_000, largestSession: 142_000 }, 120_000)
    expect(usage?.pastLimit).toBe(true)
    expect(usage?.largestRun).toBe('largest run 142k, past the 120k limit')
    expect(describeUsage(6_120, 0, { output: 1_400_000, largestSession: 120_000 }, 120_000)?.pastLimit).toBe(false)
    expect(describeUsage(6_120, 0, { output: 1_400_000, largestSession: 142_000 }, 200_000)?.pastLimit).toBe(false)
    expect(describeUsage(6_120, 0, { output: 1_400_000, largestSession: 942_000 })).toMatchObject({
      pastLimit: false,
      largestRun: 'largest run 942k',
    })
  })

  it('says how often an agent run handed off, and nothing when none did', () => {
    const usage = describeUsage(6_120, 0, { output: 1_400_000, largestSession: 142_000, sessionHandoffs: 2 }, 120_000)
    expect(usage?.handoffs).toBe('handed off 2×')
    expect(usage?.line).toBe('$6.12 · 1.4M tokens · largest run 142k, past the 120k limit · handed off 2×')
    const none = describeUsage(6_120, 0, { output: 1_400_000, largestSession: 112_000, sessionHandoffs: 0 })
    expect(none?.handoffs).toBeUndefined()
    expect(none?.line).toBe('$6.12 · 1.4M tokens · largest run 112k')
  })

  it.each([
    ['no run yet', 0, 0, {}, undefined],
    ['a run before the operator counted tokens', 420, 0, undefined, '$0.42'],
    ['every run without tokens', 420, 0, { runsWithout: 2 }, '$0.42 · tokens not reported by the agent'],
    [
      'some runs without tokens',
      420,
      0,
      { output: 2_000, runsWithout: 1 },
      '$0.42 · 2k tokens, plus 1 run whose tokens the agent didn’t report',
    ],
    ['runs without cost or tokens', 0, 2, { runsWithout: 2 }, 'cost and tokens not reported by the agent'],
  ])('%s', (_, milli, without, tokens, want) => {
    expect(describeUsage(milli, without, tokens)?.line).toBe(want)
  })

  it('shows each round of a Problem, newest first, with what its planner used', () => {
    const view = describeProblem({
      ...problem('shop', '2026-01-01T00:00:00Z'),
      status: {
        phase: 'NeedsInput',
        round: 2,
        history: [
          {
            round: 1,
            summary: ' Planned the shop ',
            outcome: 'Applied',
            costMilliUSD: 312,
            tokens: { cacheRead: 486_000, output: 14_000, largestSession: 150_000 },
          },
          { round: 2, outcome: 'PlannerNeedsInput', tokens: { runsWithout: 1, sessionHandoffs: 1 } },
        ],
      },
    })
    expect(view.rounds).toEqual([
      {
        round: 2,
        summary: undefined,
        outcome: 'Asked you',
        ending: 'PlannerNeedsInput',
        question: undefined,
        usage: {
          cost: undefined,
          tokens: 'tokens not reported by the agent',
          largestRun: undefined,
          pastLimit: false,
          handoffs: 'handed off 1×',
          line: 'tokens not reported by the agent · handed off 1×',
        },
      },
      {
        round: 1,
        summary: 'Planned the shop',
        outcome: 'Applied',
        ending: 'Applied',
        question: undefined,
        usage: expect.objectContaining({
          line: '$0.31 · 500k tokens, 486k of them cache reads · largest run 150k',
          pastLimit: false,
          handoffs: undefined,
        }),
      },
    ])
  })

  it('shows under a round’s summary the suggestions a prompt named that it couldn’t answer', () => {
    const line = 'A prompt named cel-lens-vscode#385, which no longer waits for an answer: it is closed.'
    const view = describeProblem({
      ...problem('cel-lens', '2026-01-01T00:00:00Z'),
      status: {
        history: [
          { round: 93, outcome: 'Applied', unanswered: [] },
          { round: 94, summary: 'Took 2 suggestions', outcome: 'Applied', unanswered: [line] },
        ],
      },
    })
    expect(view.rounds.map((r) => [r.round, r.unanswered])).toEqual([
      [94, [line]],
      [93, undefined],
    ])
  })

  it('marks a round past its planner Agent’s limit when it is known', () => {
    const view = describeProblem(
      {
        ...problem('shop', '2026-01-01T00:00:00Z'),
        status: { history: [{ round: 1, outcome: 'Applied', tokens: { output: 14_000, largestSession: 150_000 } }] },
      },
      120_000,
    )
    expect(view.rounds[0].usage).toMatchObject({ pastLimit: true, largestRun: 'largest run 150k, past the 120k limit' })
  })
})

describe('describeNextRelease', () => {
  const next = { tag: 'v0.15.0', time: '2026-11-06T18:00:00Z', timeZone: 'UTC', merged: 4 }

  it('says what the next cut ships and when, as the operator does', () => {
    expect(describeNextRelease(next, new Date('2026-11-06T10:00:00Z'))).toBe(
      'next release v0.15.0 at 18:00 UTC, 4 merged',
    )
  })

  it('names the day of a cut that is not today in its time zone', () => {
    expect(describeNextRelease({ ...next, merged: 0 }, new Date('2026-11-05T19:00:00Z'))).toBe(
      'next release v0.15.0 at 18:00 UTC on Friday, none merged yet',
    )
  })

  it('says the time in the cadence’s time zone, whatever the browser’s', () => {
    // 17:00 UTC is 18:00 in Amsterdam in November.
    expect(
      describeNextRelease(
        { ...next, time: '2026-11-06T17:00:00Z', timeZone: 'Europe/Amsterdam' },
        new Date('2026-11-06T10:00:00Z'),
      ),
    ).toBe('next release v0.15.0 at 18:00 Europe/Amsterdam, 4 merged')
  })

  it('falls back to UTC for a time zone the browser doesn’t know', () => {
    expect(describeNextRelease({ ...next, timeZone: 'Mars/Olympus' }, new Date('2026-11-06T10:00:00Z'))).toBe(
      'next release v0.15.0 at 18:00 UTC, 4 merged',
    )
  })

  it('keeps the next release on the app view', () => {
    expect(describeProblemApp({ unit: 'api', releases: 'On', nextRelease: next }).nextRelease).toEqual(next)
    expect(describeProblemApp({ unit: 'api', releases: 'On' }).nextRelease).toBeUndefined()
  })
})

describe('describeProblemApp', () => {
  const released: ProblemApp = {
    unit: 'api',
    crew: 'api',
    releases: 'On',
    publishTo: 'acme/api',
    lastRelease: {
      tag: 'v1.0.0',
      url: 'http://g/acme/api/releases/tag/v1.0.0',
      time: '2026-01-01T00:00:00Z',
      run: 'Succeeded',
      publishState: 'Published',
      publishedURL: 'https://github.com/acme/api/releases/tag/v1.0.0',
    },
    message: 'Released v1.0.0 and published it to acme/api.',
  }

  it('links a released and published app to both releases', () => {
    expect(describeProblemApp(released)).toEqual({
      unit: 'api',
      releasesOn: true,
      label: 'Releases on',
      tone: 'ok',
      message: 'Released v1.0.0 and published it to acme/api.',
      release: { tag: 'v1.0.0', url: 'http://g/acme/api/releases/tag/v1.0.0', time: '2026-01-01T00:00:00Z' },
      publishTo: 'acme/api',
      publishedURL: 'https://github.com/acme/api/releases/tag/v1.0.0',
    })
  })

  it('shows an app with releases off, muted, with its message', () => {
    const view = describeProblemApp({ unit: 'web', crew: 'web', releases: 'Off', message: 'Releases are off.' })
    expect(view).toMatchObject({
      releasesOn: false,
      label: 'Releases off',
      tone: 'unknown',
      message: 'Releases are off.',
    })
    expect(view.release).toBeUndefined()
    expect(view.publishTo).toBeUndefined()
  })

  it.each<[string, Partial<NonNullable<ProblemApp['lastRelease']>> | undefined, string]>([
    ['no release yet', undefined, 'waiting'],
    ['CI running', { run: 'Running', publishState: undefined }, 'progress'],
    ['CI failed', { run: 'Failed', publishState: undefined }, 'error'],
    ['publishing', { publishState: 'Publishing', publishedURL: undefined }, 'progress'],
    ['publish failed', { publishState: 'Failed', publishedURL: undefined }, 'error'],
    ['released, not published', { publishState: undefined, publishedURL: undefined }, 'ok'],
    ['a module Go can’t fetch', { moduleState: 'NotFetchable' }, 'error'],
    ['an invalid module', { moduleState: 'Invalid' }, 'error'],
    ['a module waiting for its source tag', { moduleState: 'Waiting' }, 'ok'],
  ])('tones %s as %s', (_, change, tone) => {
    const lastRelease = change && { ...released.lastRelease!, ...change }
    expect(describeProblemApp({ ...released, lastRelease }).tone).toBe(tone)
  })

  it('shows the module’s state, path and message, and nothing for an app that isn’t Go', () => {
    const lastRelease = {
      ...released.lastRelease!,
      publishState: 'Failed' as const,
      moduleState: 'Waiting' as const,
      modulePath: 'github.com/acme/api',
      moduleMessage: 'Waits for the tag v1.0.0 on acme/api: Unauthorized',
    }
    expect(describeProblemApp({ ...released, lastRelease }).module).toEqual({
      state: 'Waiting',
      path: 'github.com/acme/api',
      message: 'Waits for the tag v1.0.0 on acme/api: Unauthorized',
      tone: 'progress',
    })
    expect(
      describeProblemApp({ ...released, lastRelease: { ...lastRelease, moduleState: 'NotFetchable' } }).module?.tone,
    ).toBe('error')
    expect(
      describeProblemApp({ ...released, lastRelease: { ...lastRelease, moduleState: 'NotGo' } }).module,
    ).toBeUndefined()
    expect(describeProblemApp(released).module).toBeUndefined()
  })

  it('links the published release only once it is published', () => {
    const view = describeProblemApp({
      ...released,
      lastRelease: { ...released.lastRelease!, publishState: 'Publishing' },
    })
    expect(view.publishedURL).toBeUndefined()
    expect(view.publishTo).toBe('acme/api')
  })

  it('is listed on the Problem, in order', () => {
    const view = describeProblem({
      ...problem('shop', '2026-01-01T00:00:00Z'),
      status: { apps: [released, { unit: 'web', releases: 'Off' }] },
    })
    expect(view.apps.map((a) => [a.unit, a.label, a.message])).toEqual([
      ['api', 'Releases on', 'Released v1.0.0 and published it to acme/api.'],
      ['web', 'Releases off', 'Releases are off.'],
    ])
    expect(describeProblem(problem('none', '2026-01-01T00:00:00Z')).apps).toEqual([])
  })
})

describe('the Needs you box', () => {
  const needsInput = {
    type: 'NeedsInput',
    status: 'True' as const,
    reason: 'PlannerNeedsInput',
    message: 'Which payment provider?',
  }

  it('lists what the Problem waits for first, then each item with its recommendation and why', () => {
    const view = describeProblem({
      ...problem('lens', '2026-01-01T00:00:00Z'),
      spec: { idea: 'A lens', autopilot: 'Ask' },
      status: {
        phase: 'NeedsInput',
        failed: [{ unit: 'cli', number: 3, url: 'http://git/cli/issues/3', kind: 'failed' }],
        needsYou: [
          {
            kind: 'Issue',
            name: 'cli#3',
            question: 'Its Task failed twice on the checker. ',
            recommend: 'Try it again once core#8 merges.',
            why: 'core#8 adds the checker.',
            since: '2026-01-02T00:00:00Z',
          },
          {
            kind: 'Task',
            name: 'core-8',
            question: 'It has waited 26h for Standard change #27.',
            recommend: 'Review or close it.',
          },
        ],
        needsYouWaiting: 4,
        conditions: [needsInput],
      },
    })
    expect(view.needsYou).toEqual([
      { kind: 'Input', label: 'The Problem', question: 'Which payment provider?' },
      {
        kind: 'Issue',
        label: 'cli #3',
        url: 'http://git/cli/issues/3',
        issue: { unit: 'cli', number: 3 },
        question: 'Its Task failed twice on the checker.',
        recommend: 'Try it again once core#8 merges.',
        why: 'core#8 adds the checker.',
        since: '2026-01-02T00:00:00Z',
      },
      {
        kind: 'Task',
        label: 'Task core-8',
        url: undefined,
        question: 'It has waited 26h for Standard change #27.',
        recommend: 'Review or close it.',
        why: undefined,
        since: undefined,
      },
    ])
    // The four the operator counts, and the Problem's own input.
    expect(view.needsYouWaiting).toBe(5)
    expect(view.needsInput).toBe('Which payment provider?')
  })

  it("links a failed issue's url only when it is http or https (#272)", () => {
    const linked = (url: string) =>
      describeProblem({
        ...problem('lens', '2026-01-01T00:00:00Z'),
        spec: { idea: 'A lens', autopilot: 'Ask' },
        status: {
          phase: 'Planned',
          failed: [{ unit: 'cli', number: 3, url, kind: 'failed' }],
          needsYou: [{ kind: 'Issue', name: 'cli#3', question: 'Issue cli#3 needs you.' }],
        },
      }).needsYou[0].url
    for (const url of ['javascript:alert(1)', 'data:text/html,<b>x</b>', '//host/cli/issues/3', 'ftp://git/cli/3']) {
      expect(linked(url), url).toBeUndefined()
    }
    expect(linked('https://git/cli/issues/3')).toBe('https://git/cli/issues/3')
    expect(linked('HTTP://git/cli/issues/3')).toBe('HTTP://git/cli/issues/3')
  })

  it('names the issue to answer, its title, and the answer the asking round would give', () => {
    const view = describeProblem({
      ...problem('lens', '2026-01-01T00:00:00Z'),
      spec: { idea: 'A lens', autopilot: 'Ask' },
      status: {
        phase: 'Planned',
        issues: [{ repository: 'shop/cli', number: 3, title: 'Add a CLI' }],
        failed: [
          { unit: 'cli', number: 3, kind: 'failed' },
          { unit: 'core', number: 9, kind: 'exhausted', title: 'Parse filters' },
        ],
        tended: [
          { unit: 'cli', number: 3, answer: 'ask', recommend: { answer: 'retry' }, at: 'x', round: 2 },
          { unit: 'cli', number: 3, answer: 'ask', recommend: { answer: 'wait' }, at: 'y', round: 3 },
          { unit: 'core', number: 9, answer: 'retry', at: 'y', round: 3 },
        ],
        needsYou: [
          { kind: 'Issue', name: 'cli#3', question: 'Try it again?' },
          { kind: 'Crew', name: 'cli', question: 'Its Agent is missing.' },
        ],
      },
    })
    expect(view.needsYou.map((n) => [n.issue, n.recommended])).toEqual([
      [{ unit: 'cli', number: 3, title: 'Add a CLI' }, 'wait'],
      [undefined, undefined],
    ])
    // cli#3 is answered under Needs you; core#9 only in the failed list.
    expect(view.failed.map((f) => [f.number, f.asked])).toEqual([
      [3, true],
      [9, false],
    ])
  })

  it('is empty when nothing needs the person', () => {
    const view = describeProblem({ ...problem('lens', '2026-01-01T00:00:00Z'), status: { phase: 'Planned' } })
    expect(view.needsYou).toEqual([])
    expect(view.needsYouWaiting).toBe(0)
  })

  it('holds NeedsInput alone while autopilot is off', () => {
    const view = describeProblem({
      ...off('lens', '2026-01-01T00:00:00Z'),
      status: { phase: 'NeedsInput', conditions: [needsInput] },
    })
    expect(view.needsYou.map((n) => n.kind)).toEqual(['Input'])
    expect(view.needsYouWaiting).toBe(1)
  })

  it('counts the items in the phase explanation', () => {
    const view = describeProblem({
      ...off('lens', '2026-01-01T00:00:00Z'),
      status: {
        phase: 'Planned',
        needsYou: [{ kind: 'Crew', name: 'cli', question: 'Its Agent is missing.' }],
        failedWaiting: 2,
      },
    })
    expect(view.phase.explanation).toBe(
      'The last round is done; 1 item under Needs you and 2 failed issues wait for your answer in a prompt.',
    )
  })

  it('doesn’t count a failed issue twice once the Problem tends them', () => {
    const view = describeProblem({
      ...problem('lens', '2026-01-01T00:00:00Z'),
      spec: { idea: 'A lens', autopilot: 'Ask' },
      status: {
        phase: 'Planned',
        failed: [{ unit: 'cli', number: 3, kind: 'failed' }],
        failedWaiting: 1,
        needsYou: [{ kind: 'Issue', name: 'cli#3', question: 'Issue cli#3 needs you.' }],
      },
    })
    expect(view.phase.explanation).toBe(
      'The last round is done; 1 item under Needs you waits for your answer in a prompt.',
    )
  })

  it('with the factory’s default mode, claims no failed issue waits and says how to answer them', () => {
    const view = describeProblem({
      ...problem('lens', '2026-01-01T00:00:00Z'),
      spec: { idea: 'A lens' },
      status: {
        phase: 'Planned',
        failed: [
          { unit: 'cli', number: 3, kind: 'failed' },
          { unit: 'cli', number: 4, kind: 'failed' },
        ],
        failedWaiting: 2,
        needsYou: [{ kind: 'Issue', name: 'cli#3', question: 'Issue cli#3 needs you.' }],
      },
    })
    expect(view.phase.explanation).toBe(
      'The last round is done; 1 item under Needs you waits for your answer in a prompt.',
    )
    expect(view.failedHint).toMatch(/^The Problem asks you under Needs you about those it can’t decide/)
  })

  // #750: the operator reports the mode in effect for a Problem that sets none.
  it.each<['Off' | 'Ask' | 'On', string, RegExp]>([
    ['Off', 'The last round is done; 2 failed issues wait for your answer in a prompt.', /^Say in a prompt/],
    [
      'Ask',
      'The last round is done; 1 item under Needs you waits for your answer in a prompt.',
      /^The Problem decides these and asks you/,
    ],
    [
      'On',
      'The last round is done; 1 item under Needs you waits for your answer in a prompt.',
      /^The Problem decides these by itself/,
    ],
  ])('with the reported default %s, counts and hints as when the Problem sets it', (autopilot, explanation, hint) => {
    const view = describeProblem({
      ...problem('lens', '2026-01-01T00:00:00Z'),
      spec: { idea: 'A lens' },
      status: {
        phase: 'Planned',
        autopilot,
        failed: [
          { unit: 'cli', number: 3, kind: 'failed' },
          { unit: 'cli', number: 4, kind: 'failed' },
        ],
        failedWaiting: 2,
        needsYou: autopilot === 'Off' ? [] : [{ kind: 'Issue', name: 'cli#3', question: 'Issue cli#3 needs you.' }],
      },
    })
    expect(view.autopilot).toMatchObject({ mode: autopilot, isDefault: true })
    expect(view.phase.explanation).toBe(explanation)
    expect(view.failedHint).toMatch(hint)
  })
})

describe('what the Problem did by itself', () => {
  it('lists its tending rounds newest first, with each answer and why', () => {
    const view = describeProblem({
      ...problem('lens', '2026-01-01T00:00:00Z'),
      spec: { idea: 'A lens', autopilot: 'On' },
      status: {
        failed: [{ unit: 'cli', number: 1, url: 'http://git/cli/issues/1', kind: 'failed' }],
        history: [
          { round: 1, outcome: 'Applied', summary: 'Planned the lens' },
          { round: 2, outcome: 'Tended', summary: 'Retried the CLI issue ' },
          { round: 3, outcome: 'Applied' },
          { round: 4, outcome: 'Tended' },
        ],
        tended: [
          { unit: 'cli', number: 1, answer: 'retry', why: 'The checker is merged now.', at: 'x', round: 2 },
          { unit: 'core', number: 2, answer: 'close', at: 'x', round: 2 },
          {
            unit: 'core',
            number: 5,
            answer: 'ask',
            why: 'It needs a paid API key.',
            recommend: { answer: 'close' },
            at: 'x',
            round: 4,
          },
          { unit: 'core', number: 6, answer: 'wait', why: 'No engine release yet.', at: 'x', round: 4 },
        ],
      },
    })
    expect(view.tended).toEqual([
      {
        round: 4,
        summary: undefined,
        answers: [
          { label: 'core #5', url: undefined, text: 'Asked you; it would close it: It needs a paid API key.' },
          { label: 'core #6', url: undefined, text: 'Waits: No engine release yet.' },
        ],
      },
      {
        round: 2,
        summary: 'Retried the CLI issue',
        answers: [
          { label: 'cli #1', url: 'http://git/cli/issues/1', text: 'Tried again: The checker is merged now.' },
          { label: 'core #2', url: undefined, text: 'Closed' },
        ],
      },
    ])
  })

  it('is empty before any tending round', () => {
    expect(describeProblem(problem('lens', '2026-01-01T00:00:00Z')).tended).toEqual([])
  })
})

describe('describeAutopilot', () => {
  it.each<['Off' | 'Ask' | 'On', string]>([
    ['Off', 'Autopilot off'],
    ['Ask', 'Autopilot asks'],
    ['On', 'Autopilot on'],
  ])('%s', (mode, label) => {
    expect(describeAutopilot(mode)).toMatchObject({ mode, isDefault: false, label })
  })

  it('says the factory’s default applies, naming no mode', () => {
    const info = describeAutopilot(undefined)
    expect(info).toEqual({
      isDefault: true,
      label: 'Autopilot: factory default',
      explanation: 'The factory’s default mode decides whether it tends its failed issues by itself.',
    })
  })

  // #750: unset, the mode the operator reports is the one in effect.
  it.each<['Off' | 'Ask' | 'On', string]>([
    ['Off', 'Autopilot off (factory default)'],
    ['Ask', 'Autopilot asks (factory default)'],
    ['On', 'Autopilot on (factory default)'],
  ])('names the reported default %s', (reported, label) => {
    expect(describeAutopilot(undefined, reported)).toEqual({
      mode: reported,
      isDefault: true,
      label,
      explanation: AUTOPILOT_MODES[reported].explanation,
    })
  })

  it('takes the mode the Problem sets over the one status still reports', () => {
    expect(describeAutopilot('On', 'Ask')).toMatchObject({ mode: 'On', isDefault: false, label: 'Autopilot on' })
  })

  it('points failed issues at a prompt only while it is off', () => {
    const failed = { failed: [{ unit: 'cli', number: 1, kind: 'failed' as const }] }
    const hint = (autopilot?: 'Off' | 'Ask' | 'On') =>
      describeProblem({ ...problem('lens', '2026-01-01T00:00:00Z'), spec: { idea: 'x', autopilot }, status: failed })
        .failedHint
    expect(hint('Off')).toMatch(/^Say in a prompt whether to try again/)
    expect(hint()).toMatch(/Needs you/)
    expect(hint('Ask')).toMatch(/Needs you/)
    expect(hint('On')).toMatch(/by itself; a prompt overrules it/)
  })
})
