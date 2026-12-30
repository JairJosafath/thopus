import { describe, expect, it } from 'vitest'
import type { Agent, GitProvider, Problem, Project } from '../k8s/types'
import { gitHostName } from './gitHost'
import { accessRows, delegatesOf, limitsOf, projectRow, spotsOf, toolOf } from './settings'
import { gitHostState } from './settingsState'

const ns = 'webshop'
const host = (spec: Partial<GitProvider['spec']>, status?: GitProvider['status']): GitProvider => ({
  metadata: { name: 'git', namespace: ns },
  spec: { provider: 'gitea', url: 'https://git.example.com', owner: ns, credentialsSecretRef: { name: 'c' }, ...spec },
  status,
})
const agent = (spec: Partial<Agent['spec']>): Agent => ({
  metadata: { name: 'a', namespace: ns },
  spec: { harness: 'claude-code', ...spec },
})

describe('what Settings says of a Git host (#933)', () => {
  it.each<[string, Partial<GitProvider['spec']>]>([
    ['GitHub', { provider: 'github', url: 'https://github.com' }],
    ['GitLab', { provider: 'gitlab', url: 'https://gitlab.com' }],
    ['Built-in Git host', { url: 'http://gitea-http.gitea.svc.cluster.local:3000' }],
    ['Gitea', {}],
  ])('calls it %s', (name, spec) => expect(gitHostName(host(spec))).toBe(name))

  it.each<[string, GitProvider['status'], boolean]>([
    ['nothing yet', undefined, false],
    ['its login', { operatorLogin: 'thopus' }, true],
    ['no way in for agents', { operatorLogin: 't', conditions: [{ type: 'AgentAccess', status: 'False' }] }, false],
    ['a way in for agents', { operatorLogin: 't', conditions: [{ type: 'AgentAccess', status: 'True' }] }, true],
  ])('works out whether it works from %s', (_, status, works) =>
    expect(gitHostState(host({}, status)).works).toBe(works),
  )
})

describe('what Settings says of a project and its agents (#933)', () => {
  const project: Project = { metadata: { name: ns, namespace: ns }, spec: { displayName: 'Webshop' } }
  const app = (budget?: number, costMilliUSD?: number): Problem => ({
    metadata: { name: 'x', namespace: ns },
    spec: { dailyBudgetUSD: budget },
    status: costMilliUSD === undefined ? undefined : ({ dailySpend: { costMilliUSD } } as Problem['status']),
  })
  const row = (...problems: Problem[]) =>
    projectRow(project, { problems, agents: [agent({})], gitProviders: [host({ provider: 'github' })] })

  it('counts what is in it, and says what only some apps have a limit for', () => {
    expect(row()).toMatchObject({ title: 'Webshop', about: '1 agent, GitHub', apps: 0, limit: 'No limit' })
    expect(row(app())).toMatchObject({ spent: 'Not counted', limit: 'No limit' })
    expect(row(app(20, 1500), app(5))).toMatchObject({ spent: '$1.50', limit: '$25.00' })
    expect(row(app(20, 1500), app())).toMatchObject({
      spent: '$1.50 by 1 app',
      limit: '$20.00 for 1 app; no limit for the other',
    })
  })

  it('shows the project’s own budget before what its apps’ add up to (#945)', () => {
    const own = (costMilliUSD?: number, runsWithoutCost?: number): Project => ({
      ...project,
      spec: { dailyBudgetUSD: 10 },
      status:
        costMilliUSD === undefined
          ? undefined
          : { dailySpend: { day: '2026-12-30', resetsAt: '2026-12-31T00:00:00Z', costMilliUSD, runsWithoutCost } },
    })
    const cells = (p: Project) => projectRow(p, { problems: [app(20, 1500)], agents: [], gitProviders: [] })
    expect(cells(own())).toMatchObject({ spent: 'Not counted yet', limit: '$10.00', note: undefined })
    expect(cells(own(2500, 1))).toMatchObject({ spent: '$2.50, and 1 run of unknown cost', note: undefined })
    expect(cells(own(10000)).note).toMatch(/no new work until 2026-12-31 00:00 UTC/)
  })

  it('names an agent’s tool and limits in words', () => {
    expect([toolOf(agent({})), limitsOf(agent({ maxRounds: 1, timeoutMinutes: 90 }))]).toEqual([
      'Claude Code',
      '1 round, 90 minutes a run',
    ])
    expect(limitsOf(agent({}))).toBe('The usual')
    expect([toolOf(agent({ harness: 'external' })), limitsOf(agent({ harness: 'external' }))]).toEqual([
      'Outside thopus',
      'Its own',
    ])
  })

  it('finds the outside agents of the person signed in, by the whole name', () => {
    const mine = agent({
      harness: 'external',
      external: { account: 'ada-bot', delegateOf: 'oidc:ada@example.com', roles: ['implementer', 'triager'] },
    })
    expect(delegatesOf([mine, agent({})], 'oidc:ada@example.com')).toEqual([mine])
    expect(delegatesOf([mine], 'ada@example.com')).toEqual([])
    expect(delegatesOf([mine, agent({})], undefined)).toEqual([])
    expect(spotsOf(mine)).toBe('Build changes, Triage')
  })
})

describe('Access (#933)', () => {
  const texts = (s: Parameters<typeof accessRows>[0]) => Object.fromEntries(accessRows(s).map((r) => [r.key, r.text]))
  it('says that whoever reaches the address may change things where nobody signs in', () => {
    const open = texts({ signIn: 'none', actions: true, keys: false })
    expect(open.signIn).toMatch(/^Nobody signs in/)
    expect(open.actions).toMatch(/^Whoever can open this address/)
    expect(open.keys).toMatch(/not from this page/)
  })
  it('says that it takes a person where they sign in', () => {
    const closed = texts({ signIn: 'out', actions: true, keys: true })
    expect(closed.actions).toMatch(/signed in and in a group/)
    expect(closed.keys).toMatch(/signed in and in a group/)
    expect(texts({ signIn: 'in', actions: false, keys: true }).actions).toBe('Turned off here.')
  })
  it('says that a built-in account guards changes, and not reads (#934)', () => {
    const said = Object.values(texts({ signIn: 'out', builtIn: true, actions: true, keys: true })).join(' ')
    expect(said).toContain('can open this address can read everything')
    expect(said).not.toMatch(/group|provider/)
  })
})
