import { describe, expect, it } from 'vitest'
import type { Agent, AlertSource, Chat, DeployTarget, GitProvider, Problem, Project, Task, Unit } from '../k8s/types'
import {
  removeAgent,
  removeAlerts,
  removeApp,
  removeChat,
  removeEnvironment,
  removeGitHost,
  removeProject,
  usedAs,
  type Facts,
  type Removal,
} from './removal'

const metadata = { name: 'lab', namespace: 'webshop' }
const chat = (spec: object) =>
  ({ metadata, spec: { credentialsSecretRef: { name: 'c' }, ...spec }, status: {} }) as Chat
const place = (spec: object) => ({ metadata, spec }) as DeployTarget
const host = (spec: object) => ({ metadata, spec: { owner: 'shop', ...spec } }) as GitProvider
const agent = (spec: object) => ({ metadata, spec }) as Agent
const alerts = (spec: object) => ({ metadata, spec: { secretRef: { name: 'c' }, ...spec } }) as AlertSource
const fact = (removal: Removal, label: string) => removal.facts.find((f) => f.label === label)?.text

const EVERY: [string, Removal][] = [
  ['Slack', removeChat(chat({ host: 'slack', slack: { people: [{}, {}] } }), 'Webshop')],
  ['Matrix', removeChat(chat({ host: 'matrix', people: [{}] }), 'Webshop')],
  ['an empty chat', removeChat(chat({ host: 'matrix' }), 'Webshop')],
  ['GitHub releases', removeEnvironment(place({ github: { repository: 'shop/releases' } }))],
  ['AWS', removeEnvironment(place({ cloudFormation: { region: 'eu-west-1', account: '123456789012' } }))],
  ['a Git host', removeGitHost(host({ provider: 'gitlab', url: 'https://git.example.com' }), false)],
  ['an agent', removeAgent(agent({ harness: 'codex' }))],
  ['an outside agent', removeAgent(agent({ harness: 'external', external: { delegateOf: 'thopus:owner' } }))],
  ['Alertmanager', removeAlerts(alerts({ type: 'alertmanager' }))],
  ['Sentry', removeAlerts(alerts({ type: 'sentry', secretRef: { name: `ui-${'a'.repeat(20)}` } }))],
  [
    'a tool of theirs',
    removeAlerts(alerts({ type: 'generic', dailyLimit: 2, routes: [{ unit: 'a', namespace: 'b' }] })),
  ],
]

describe('what a person reads before they remove an entry (#983)', () => {
  it.each(EVERY)('%s: what stops, what is lost and what stays, without Kubernetes', (_, removal) => {
    for (const label of ['Stops now', 'Is lost', 'Stays']) expect(fact(removal, label)).toMatch(/[.]$/)
    expect(JSON.stringify(removal)).not.toMatch(/kubectl|namespace|secret|resource|undefined|deploytarget|unit\b/i)
  })

  it('says how many people a chat loses, in its host’s words', () => {
    const [slack, matrix, empty] = EVERY.map(([, r]) => r)
    expect(fact(slack, 'Is lost')).toMatch(/2 people/)
    expect(fact(slack, 'Stops now')).toMatch(/channels/)
    expect(fact(matrix, 'Is lost')).toMatch(/one person/)
    expect(fact(matrix, 'Stays')).toMatch(/rooms.*Matrix.*Decisions/)
    expect(fact(empty, 'Is lost')).toMatch(/^Nothing/)
  })

  it('says that what runs in the cloud goes on, and costs', () => {
    expect(fact(EVERY[4][1], 'Stays')).toMatch(/keeps running, and costs/)
  })

  it('says of the project’s only Git host that no app can start', () => {
    expect(fact(removeGitHost(host({ provider: 'github' }), true), 'Stops now')).toMatch(/its only one/)
    expect(fact(EVERY[5][1], 'Stops now')).not.toMatch(/its only one/)
  })

  it('says what becomes of a token by who stored it', () => {
    const token = (name: string) =>
      fact(removeChat(chat({ host: 'slack', credentialsSecretRef: { name } }), 'W'), 'Its token')
    expect(token(`ui-${'a'.repeat(12)}.https.443.slack.com`)).toMatch(/deletes its copy about a day later/)
    expect(token('slack-credentials')).toMatch(/Whoever installed thopus stored it/)
    expect(fact(removeEnvironment(place({ github: {} })), 'Its token')).toBeUndefined()
  })

  it('says of alerts what somebody set by hand, and whose copy of the word stays (#994)', () => {
    const [manager, sentry, own] = EVERY.slice(8).map(([, r]) => r)
    expect(fact(own, 'Is lost')).toMatch(/can’t bring back: 1 rule that says which part.*; at most 2 new issues a day/)
    expect(fact(manager, 'Is lost')).not.toMatch(/by hand/)
    expect(fact(manager, 'Its word')).toMatch(/Whoever installed thopus stored it.*Take it out of Alertmanager too/)
    expect(fact(sentry, 'Its word')).toMatch(/deletes its copy about a day later.*Remove the integration in Sentry too/)
  })

  it('removes an outside agent as one, for the person it acts for', () => {
    expect([EVERY[6][1].kind, EVERY[7][1].kind]).toEqual(['agents', 'outside-agents'])
  })

  it('names an agent as the list does', () => {
    expect(removeAgent(agent({ harness: 'codex', displayName: 'Codex, fast' })).title).toBe('Remove Codex, fast')
  })

  it('says what an agent does where it is used', () => {
    const use = (...as: string[]) => usedAs({ kind: 'Crew', what: 'crew', name: 'api', title: 'api', as })
    expect(use()).toEqual({ before: 'The crew ', after: '' })
    expect(use('builds').after).toBe(': it builds there')
    expect(use('plans', 'builds', 'reviews').after).toBe(': it plans, builds and reviews there')
    // The Scorer whose judge it is, which no page changes.
    const as = ['judges finished work']
    expect(usedAs({ kind: 'Scorer', what: 'Scorer', name: 'tests', title: 'tests', as })).toEqual({
      before: 'The Scorer ',
      after: ': it judges finished work. Whoever runs the cluster names another judge',
    })
  })
})

describe('what a person reads before they remove an app or a project (#994)', () => {
  const app = (name: string, displayName?: string) =>
    ({ metadata: { name, namespace: 'webshop', uid: name }, spec: { displayName } }) as Problem
  const part = { metadata: { name: 'api', namespace: 'webshop' }, spec: { problemRef: { name: 'shop' } } } as Unit
  const task = (name: string, phase: string) =>
    ({ metadata: { name, namespace: 'webshop' }, spec: { unitRef: { name: 'api' } }, status: { phase } }) as Task
  const project = { metadata: { name: 'webshop', namespace: 'webshop' }, spec: { displayName: 'The shop' } } as Project
  const said = (facts: Facts, label: string) => facts.facts.find((f) => f.label === label)?.text

  it('says what stops, what is lost and what stays, without Kubernetes', () => {
    for (const facts of [
      removeApp(app('shop'), [part], []),
      removeProject(project, [app('shop')], [part], []),
      removeProject(project, [], [], []),
    ]) {
      for (const label of ['Stops now', 'Is lost', 'Stays']) expect(said(facts, label)).toMatch(/[.]$/)
      expect(said(facts, 'Stays')).toMatch(/Every repository/)
      expect(JSON.stringify(facts)).not.toMatch(/kubectl|namespace|secret|resource|undefined|\bunit\b|problem/i)
    }
  })

  it('counts the issues being worked on, and none that are over', () => {
    const tasks = [task('a', 'Working'), task('b', 'Reviewing'), task('c', 'Merged')]
    expect(said(removeApp(app('shop'), [part], tasks), 'Stops now')).toMatch(/2 issues are being worked on/)
    expect(said(removeApp(app('other'), [part], tasks), 'Stops now')).toMatch(/work on nothing now/)
  })

  it('names the apps that go with a project', () => {
    expect(said(removeProject(project, [app('shop', 'Orders'), app('blog')], [], []), 'Go first')).toMatch(
      /2 apps.*Orders, blog/,
    )
    expect(said(removeProject(project, [], [], []), 'Go first')).toBeUndefined()
  })
})
