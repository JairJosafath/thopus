// The approver's Decisions, as a model (#569): one primary action per kind of
// decision, named for what it does, at most one secondary, and where it is
// done; the queue's groups by app and its filters by kind of decision.

import { describe, expect, it } from 'vitest'
import { demoFactory } from '../demo/factoryFixture'
import { demoStory } from '../demo/fixture'
import { decisions, DECISION_KINDS, type Decision, type DecisionKind } from './decisions'
import type { UiSession } from '../k8s/session'
import {
  actionsOf,
  byApp,
  inPlaceOf,
  kindFilters,
  kindLabel,
  placeLabel,
  runningSentence,
  toneOf,
} from './decisionView'

const NOW = Date.parse('2026-06-01T12:00:00Z')

/** A decision of `kind`, as decisions.ts makes one, with only what the view reads. */
function decision(kind: DecisionKind, over: Partial<Decision> = {}): Decision {
  return {
    key: `k|${kind}`,
    kind,
    namespace: 'shop',
    app: 'store',
    subject: { kind: 'Task', name: 'orders-9' },
    title: 'A title',
    phrase: 'waits',
    risk: 'routine',
    evidence: { links: [{ label: 'Its pull request #9', url: 'https://git.example/pulls/9' }], fields: [] },
    verb: 'Fix',
    done: { elsewhere: 'On the Git host' },
    place: { label: 'Open the Task', to: { page: { ns: 'shop', kind: 'Task', name: 'orders-9' } } },
    advanced: { reason: 'R', message: '' },
    ...over,
  }
}

const IN_A_PROMPT: Decision['done'] = { inUI: { label: 'Answer', needsActions: false }, elsewhere: 'In a prompt' }

describe('actionsOf: one primary action, at most one secondary, and where (#569)', () => {
  it.each<[string, Decision, string, string | undefined, 'url' | 'place']>([
    ['a question', decision('question', { done: IN_A_PROMPT }), 'Answer', undefined, 'place'],
    ['a spec', decision('specReview'), 'Approve spec', 'Ask for changes', 'url'],
    ['a held change', decision('heldChange'), 'Approve change', 'Ask for changes', 'url'],
    [
      'a production deploy',
      decision('deploy', { risk: 'production', done: { inUI: { label: 'x', needsActions: true }, elsewhere: 'x' } }),
      'Release to production',
      'Not yet',
      'place',
    ],
    ['a routine deploy', decision('deploy', { risk: 'routine' }), 'Approve deploy', 'Not yet', 'url'],
    ['a suggestion', decision('suggestion', { done: IN_A_PROMPT }), 'Take', 'Skip', 'place'],
    ['a failed issue', decision('failedIssue', { done: IN_A_PROMPT }), 'Retry', 'Close', 'place'],
    ['a preference', decision('preference', { done: IN_A_PROMPT }), 'Yes', 'Not yet', 'place'],
    ['a reshape', decision('reshape', { done: IN_A_PROMPT }), 'Yes', 'Not yet', 'place'],
    ['a drafted template', decision('template'), 'Read it', undefined, 'url'],
    ['a request', decision('request', { done: IN_A_PROMPT }), 'Accept', 'Decline', 'place'],
    ['another question', decision('problemItem', { done: IN_A_PROMPT }), 'Answer', undefined, 'place'],
    ['trouble, by its verb', decision('trouble', { verb: 'Re-run' }), 'Re-run', undefined, 'url'],
    [
      'trouble with no link: its page',
      decision('trouble', { evidence: { links: [], fields: [] } }),
      'Fix',
      undefined,
      'place',
    ],
  ])('%s', (_, d, primary, secondary, target) => {
    const a = actionsOf(d)
    expect(a.primary).toBe(primary)
    expect(a.secondary).toBe(secondary)
    expect(target in a.target).toBe(true)
    if ('url' in a.target) expect(a.target.url).toBe(d.evidence.links[0].url)
    expect(a.where).toBe(d.done.elsewhere)
  })

  it('names every kind of decision and an action for each, in product words', () => {
    for (const kind of DECISION_KINDS) {
      expect(kindLabel(kind)).toBeTruthy()
      expect(actionsOf(decision(kind)).primary).toMatch(/^[A-Z]/)
    }
  })

  it('looks different for production and trouble (principle P10)', () => {
    expect(toneOf(decision('deploy', { risk: 'production' }))).toBe('error')
    expect(toneOf(decision('trouble'))).toBe('error')
    expect(toneOf(decision('specReview'))).toBe('waiting')
  })

  it('opens the page in product words, never a kind name', () => {
    expect(placeLabel(decision('question', { subject: { kind: 'Problem', name: 'store' } }))).toBe('Open the app')
    expect(placeLabel(decision('trouble', { subject: { kind: 'Unit', name: 'api' } }))).toBe('Open the part')
    expect(placeLabel(decision('trouble', { subject: { kind: 'Crew', name: 'api' } }))).toBe('Open the crew')
    expect(placeLabel(decision('specReview'))).toBe('Open the work')
  })
})

describe('the queue: by app, filtered by kind of decision (#569)', () => {
  const story = demoStory(NOW)
  const items = decisions(story)
  const projects = story.project ? [story.project] : []

  it('groups by app in the order the decisions come, each with its app and project names', () => {
    const groups = byApp(items, story.problems, projects)
    expect(groups.flatMap((g) => g.items)).toHaveLength(items.length)
    expect(groups[0]).toMatchObject({ namespace: 'webshop', app: 'webshop', title: 'Webshop', project: 'Webshop' })
    expect(new Set(groups.map((g) => g.key)).size).toBe(groups.length)
  })

  it('puts a decision of no app in a group of its own', () => {
    const [g] = byApp([decision('trouble', { app: undefined })], [], [])
    expect(g).toMatchObject({ title: 'Not in an app', project: 'shop' })
  })

  it('puts the cluster’s trouble in a group of its own, under no project’s name (#778)', () => {
    const cluster = decision('trouble', { app: undefined, subject: { kind: 'Project', name: 'shop' } })
    const groups = byApp([cluster, decision('trouble', { key: 'other', app: undefined })], [], [])
    expect(groups.map((g) => [g.title, g.project])).toEqual([
      ['Your cluster', 'Your cluster'],
      ['Not in an app', 'shop'],
    ])
  })

  it('puts a project’s spent day in a group of its own, for every app of it (#943)', () => {
    const day = decision('problemItem', {
      app: undefined,
      subject: { kind: 'Project', name: 'shop' },
      verb: 'Raise the budget',
    })
    const groups = byApp([day, decision('trouble', { key: 'other', app: undefined })], [], [])
    expect(groups.map((g) => [g.title, g.project])).toEqual([
      ['Every app', 'shop'],
      ['Not in an app', 'shop'],
    ])
    expect(actionsOf(day).primary).toBe('Raise the budget')
  })

  it('filters by kind of decision, with counts, in the order of DECISION_KINDS', () => {
    const filters = kindFilters(items)
    expect(filters.map((f) => f.kind)).toEqual(DECISION_KINDS.filter((k) => items.some((d) => d.kind === k)))
    expect(filters.reduce((n, f) => n + f.count, 0)).toBe(items.length)
    expect(filters.find((f) => f.kind === 'trouble')!.label).toBe('To fix')
  })

  it('says how much runs without a kind name', () => {
    const factory = demoFactory(NOW)
    expect(runningSentence([], [])).toBe('Nothing runs right now.')
    expect(runningSentence(factory.tasks, factory.crews)).not.toMatch(/\b(Task|Crew)s?\b/)
  })
})

describe('inPlaceOf: a spec or a held change is decided in place only by a person signed in (#574, #934)', () => {
  const AT = '9c1f0d7e4b2a5c8d3e6f1a0b7c4d2e9f8a5b3c1d'
  const off = { actions: false, mode: 'off', user: null } as UiSession
  const serviceAccount: UiSession = { actions: true, mode: 'service-account', user: null }
  const signedOut: UiSession = { actions: true, mode: 'oidc', user: null, login: '/ui/login' }
  const signedIn: UiSession = { actions: true, mode: 'oidc', user: { name: 'oidc:ada@example.com', groups: [] } }
  const owner: UiSession = { actions: true, mode: 'account', user: { name: 'thopus:owner', groups: [] } }
  it.each<[string, Decision, UiSession | undefined, 'decide' | 'signIn' | 'link']>([
    ['a spec, signed in', decision('specReview', { awaitsAt: AT }), signedIn, 'decide'],
    ['a held change, signed in', decision('heldChange', { awaitsAt: AT }), signedIn, 'decide'],
    ['a spec, nobody signed in', decision('specReview', { awaitsAt: AT }), signedOut, 'signIn'],
    ['a spec, signed in with the built-in account', decision('specReview', { awaitsAt: AT }), owner, 'decide'],
    ['a spec, not signed in with it', decision('specReview', { awaitsAt: AT }), { ...owner, user: null }, 'signIn'],
    ['a spec, actions as the ServiceAccount', decision('specReview', { awaitsAt: AT }), serviceAccount, 'link'],
    ['a spec, actions off', decision('specReview', { awaitsAt: AT }), off, 'link'],
    ['a spec, no session answer', decision('specReview', { awaitsAt: AT }), undefined, 'link'],
    ['a spec whose commit status names not', decision('specReview'), signedIn, 'link'],
    ['a deploy, signed in', decision('deploy', { awaitsAt: AT }), signedIn, 'link'],
    ['a question, signed in', decision('question', { awaitsAt: AT }), signedIn, 'link'],
  ])('%s', (_, d, session, want) => {
    expect(inPlaceOf(d, session)).toBe(want)
  })

  it('takes the commit a waiting spec is at from its status', () => {
    const spec = decisions(demoStory(NOW)).find((d) => d.kind === 'specReview')
    expect(spec?.awaitsAt).toBe(AT)
  })
})
