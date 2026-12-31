import { describe, expect, it } from 'vitest'
import { emptyFactory } from '../k8s/sources'
import type { Agent, AgentExternal, AgentHarness, GitProvider, Problem } from '../k8s/types'
import { setupReport, setupTitle, type SetupInput, type SetupKey } from './setup'

// docs/plans/done/settings-in-the-ui.md, "What a fresh install says": each row, not
// done and done, and what its button is while it is not.

const ns = 'webshop'
const agent = (name: string, harness: AgentHarness = 'claude-code', spec: Partial<Agent['spec']> = {}): Agent => ({
  metadata: { name, namespace: ns },
  spec: { harness, ...(harness === 'stand-in' ? {} : { credentialsSecretRef: { name: 'keys' } }), ...spec },
})
const TEAM = [agent('planner'), agent('implementer'), agent('reviewer'), agent('stand-in', 'stand-in')]
const host = (status?: GitProvider['status'], provider = 'gitea'): GitProvider => ({
  metadata: { name: 'git', namespace: ns },
  spec: {
    provider,
    url: 'http://gitea.gitea.svc:3000',
    owner: ns,
    credentialsSecretRef: { name: 'gitea-credentials' },
  },
  status,
})
const WORKS = { operatorLogin: 'thopus' }
const app = (planner?: string): Problem => ({
  metadata: { name: 'shop', namespace: ns },
  spec: { idea: 'A shop', agents: planner ? { planner: { name: planner } } : undefined },
})
const secrets = (...keys: string[]) => [{ name: 'keys', exists: true, keys: keys.map((key) => ({ key })) }]

/** An install on which a signed-in person has nothing left but the key and the idea. */
const FRESH: SetupInput = {
  ...emptyFactory(),
  projects: [{ metadata: { name: ns, namespace: ns }, spec: { displayName: 'Webshop' } }],
  agents: TEAM,
  gitProviders: [host(WORKS)],
  signIn: 'in',
  secrets: secrets(),
}
const made = (status: 'True' | 'False', reason: string) => ({
  ...FRESH.projects[0],
  spec: { displayName: 'Webshop', starter: 'Default' as const },
  status: { conditions: [{ type: 'Started', status, reason }] },
})
const step = (key: SetupKey, more: Partial<SetupInput> = {}) =>
  setupReport({ ...FRESH, ...more }).steps.find((s) => s.key === key)!

/** An AI outside thopus that may plan, connected or not. */
const outsideAI = (status: 'True' | 'False', external: Partial<AgentExternal> = {}): Agent => ({
  metadata: { name: 'my-ai', namespace: ns },
  spec: { harness: 'external', external: { account: 'my-ai', roles: ['planner'], delegateOf: 'ada', ...external } },
  status: { conditions: [{ type: 'Connected', status }] },
})
const PAGE: Partial<SetupInput> = { settings: true, me: 'ada' }

describe('An AI for thopus, in Set up (#962)', () => {
  it.each<[string, Partial<SetupInput>, string, RegExp, string | undefined, string | undefined]>([
    ['nothing yet', {}, 'todo', /already use.* Or add a model key/, 'connect', 'section'],
    ['nobody signed in', { signIn: 'out' }, 'todo', /already use/, 'signIn', undefined],
    ['keys the page can’t take', { secrets: undefined }, 'todo', /ask whoever installed/, 'connect', undefined],
    ['a page without forms', { settings: false }, 'todo', /pay for/, 'section', undefined],
    ['no project to connect it to', { projects: [] }, 'todo', /pay for/, 'section', undefined],
    [
      'the person’s own, connected',
      { agents: [...TEAM, outsideAI('True')] },
      'done',
      /^Your AI is/,
      undefined,
      undefined,
    ],
    [
      'somebody else’s, connected',
      { agents: [...TEAM, outsideAI('True', { delegateOf: 'bo@example.com' })] },
      'done',
      /^bo’s AI is/,
      undefined,
      undefined,
    ],
    ['one that isn’t connected yet', { agents: [...TEAM, outsideAI('False')] }, 'todo', /Or add/, 'connect', 'section'],
    [
      'one that is stopped',
      { agents: [...TEAM, outsideAI('True', { stopped: true })] },
      'todo',
      /Or/,
      'connect',
      'section',
    ],
    [
      'one that may not plan',
      { agents: [...TEAM, outsideAI('True', { roles: ['triager'] })] },
      'todo',
      /Or/,
      'connect',
      'section',
    ],
    ['a key', { secrets: secrets('ANTHROPIC_API_KEY') }, 'done', /Anthropic API/, undefined, undefined],
  ])('%s', (_, more, state, detail, go, or) => {
    const got = step('key', { ...PAGE, ...more })
    expect([got.title, got.state, got.go?.to, got.or?.to]).toEqual(['Give thopus an AI', state, go, or])
    expect(got.detail).toMatch(detail)
  })

  it('lets the first idea in with an AI alone, and says that building still needs a key', () => {
    const ai = { ...FRESH, ...PAGE, agents: [...TEAM, outsideAI('True')] }
    const report = setupReport(ai)
    expect(report.steps.find((s) => s.key === 'idea')?.go?.to).toBe('idea')
    const review = (input: SetupInput) => setupReport(input).extras.find((e) => e.key === 'review')!
    expect(review(ai)).toMatchObject({ done: false, section: 'keys', label: 'Add a key' })
    expect(review(ai).detail).toMatch(/Your own AI can’t review/)
    expect(review({ ...ai, secrets: undefined }).label).toBeUndefined()
    expect(review({ ...ai, secrets: secrets('ANTHROPIC_API_KEY') }).done).toBe(true)
  })
})

describe('What a fresh install says (#933)', () => {
  it.each<[string, SetupKey, Partial<SetupInput>, string, RegExp, string | undefined]>([
    ['nobody has signed in', 'signIn', { signIn: 'out' }, 'todo', /takes a person/, 'signIn'],
    ['someone is signed in', 'signIn', {}, 'done', /made as you/, undefined],
    ['nobody signs in here', 'signIn', { signIn: 'none' }, 'none', /signs nobody in/, undefined],
    [
      'nobody signed in with the built-in account',
      'signIn',
      { signIn: 'out', builtIn: true },
      'todo',
      /person/,
      'signIn',
    ],
    ['someone made an app before', 'signIn', { signIn: 'out', problems: [app()] }, 'done', /under way/, undefined],

    ['no project', 'project', { projects: [] }, 'todo', /no project yet/, 'projects'],
    ['no Git host', 'project', { gitProviders: [] }, 'todo', /has no Git host/, 'git'],
    ['a silent Git host', 'project', { gitProviders: [host()] }, 'todo', /has not answered/, 'git'],
    [
      'a Git host that lets no agent in',
      'project',
      { gitProviders: [host({ ...WORKS, conditions: [{ type: 'AgentAccess', status: 'False' }] })] },
      'todo',
      /no way in for agents/,
      'git',
    ],
    ['a role missing', 'project', { agents: TEAM.slice(0, 2) }, 'todo', /has no reviewer that/, 'agents'],
    [
      'only scripted agents',
      'project',
      { agents: ['planner', 'implementer', 'reviewer'].map((r) => agent(r, 'stand-in')) },
      'todo',
      /no planner, implementer or reviewer/,
      'agents',
    ],
    ['all of it there', 'project', {}, 'done', /^Webshop is ready/, undefined],
    ['Git hosts the page may not read', 'project', { gitProviders: undefined }, 'done', /ready/, undefined],
    [
      'agents by other names, which an app names',
      'project',
      {
        agents: [agent('ada'), agent('bob'), agent('cyn')],
        problems: [
          {
            ...app(),
            spec: { agents: { planner: { name: 'ada' }, implementer: { name: 'bob' }, reviewer: { name: 'cyn' } } },
          },
        ],
      },
      'done',
      /ready/,
      undefined,
    ],

    ['no key', 'key', {}, 'todo', /a model you pay for/, 'keys'],
    ['no key and nobody signed in', 'key', { signIn: 'out' }, 'todo', /pay for/, 'signIn'],
    ['a Claude key', 'key', { secrets: secrets('ANTHROPIC_API_KEY') }, 'done', /Anthropic API/, undefined],
    ['a key its tools do not use', 'key', { secrets: secrets('OPENAI_API_KEY') }, 'todo', /pay for/, 'keys'],
    [
      'a reviewer on another tool, its key missing',
      'key',
      { agents: [...TEAM.slice(0, 2), agent('reviewer', 'codex')], secrets: secrets('ANTHROPIC_API_KEY') },
      'todo',
      /need the OpenAI key/,
      'keys',
    ],
    [
      'agents on a model without a key',
      'key',
      { agents: TEAM.map((a) => agent(a.metadata.name, 'codex', { upstream: 'local' })) },
      'done',
      /need none/,
      undefined,
    ],
    ['keys the page can’t see', 'key', { secrets: undefined }, 'todo', /whoever installed thopus/, undefined],
    [
      'keys it can’t see, and an agent that has worked',
      'key',
      {
        secrets: undefined,
        tasks: [{ metadata: { name: 't', namespace: ns }, status: { tokens: { input: 5 } } }] as never,
      },
      'done',
      /have worked/,
      undefined,
    ],

    [
      'no project, where the page makes one',
      'project',
      { projects: [], settings: true },
      'todo',
      /One holds/,
      'projects',
    ],
    [
      'no project, and nobody signed in to make one',
      'project',
      { projects: [], settings: true, signIn: 'out' },
      'todo',
      /One holds/,
      'signIn',
    ],
    [
      'a project being set up',
      'project',
      { projects: [made('False', 'Starting')] },
      'todo',
      /being set up/,
      'projects',
    ],
    ['one that failed', 'project', { projects: [made('False', 'StartFailed')] }, 'todo', /couldn’t be/, 'projects'],
    ['one without updates', 'project', { projects: [made('True', 'NoUpdates')] }, 'done', /ready/, undefined],
    [
      'one that needs a Git host',
      'project',
      { projects: [made('True', 'NeedsGitHost')], gitProviders: [] },
      'todo',
      /has no Git host/,
      'git',
    ],

    ['no budget', 'budget', {}, 'todo', /a day/, 'projects'],
    ['no budget and nobody signed in', 'budget', { signIn: 'out' }, 'todo', /a day/, 'signIn'],
    ['no project for a budget', 'budget', { projects: [] }, 'todo', /after the project/, undefined],
    [
      'a budget',
      'budget',
      { projects: [{ ...FRESH.projects[0], spec: { dailyBudgetUSD: 20 } }] },
      'done',
      /\$20/,
      undefined,
    ],
    ['no limit, by choice', 'budget', { noLimit: new Set([ns]) }, 'done', /said no limit/, undefined],
    ['no limit for another project', 'budget', { noLimit: new Set(['x']) }, 'todo', /a day/, 'projects'],
    ['an app that did without', 'budget', { problems: [app()] }, 'none', /a day/, 'projects'],
    ['a page that sets none', 'budget', { signIn: 'none' }, 'none', /a day/, undefined],

    ['no project for an idea', 'idea', { projects: [] }, 'todo', /after the project/, undefined],
    ['no key for an idea', 'idea', {}, 'todo', /after the AI/, undefined],
    ['all but the idea', 'idea', { secrets: secrets('ANTHROPIC_API_KEY') }, 'todo', /Three sentences/, 'idea'],
    ['a key the page can’t see', 'idea', { secrets: undefined }, 'todo', /Three sentences/, 'idea'],
    ['only the scripted demo app', 'idea', { problems: [app('stand-in')] }, 'todo', /after/, undefined],
    ['a real app', 'idea', { problems: [app('stand-in'), app()] }, 'done', /under way/, undefined],
  ])('%s: %s', (_, key, more, state, detail, go) => {
    const got = step(key, more)
    expect(got.state).toBe(state)
    expect(got.detail).toMatch(detail)
    expect(got.go && (got.go.to === 'section' ? got.go.section : got.go.to)).toBe(go)
  })

  it('counts what is left, and names the first step that can be done now', () => {
    const fresh = setupReport(FRESH)
    expect([fresh.left, fresh.next?.key]).toEqual([3, 'key'])
    // Nobody signs in here: that is no step, so it isn't counted.
    expect(setupReport({ ...FRESH, signIn: 'none', secrets: undefined }).left).toBe(2)
    const done = setupReport({ ...FRESH, secrets: secrets('ANTHROPIC_API_KEY'), problems: [app()] })
    expect([done.left, done.next]).toEqual([0, undefined])
    expect([setupTitle(2), setupTitle(1), setupTitle(0)]).toEqual([
      '2 steps to your first real app',
      '1 step to your first real app',
      'Ready for real apps',
    ])
  })

  it('takes a project that is ready over the open one that is not', () => {
    const empty = { metadata: { name: 'lens', namespace: 'lens' } }
    expect(step('project', { projects: [empty, ...FRESH.projects], namespace: 'lens' }).state).toBe('done')
  })

  it('lists what can wait, done once it is there, and never counts it', () => {
    const extras = (more: Partial<SetupInput>) =>
      setupReport({ ...FRESH, ...more })
        .extras.filter((e) => e.done)
        .map((e) => e.key)
    expect(extras({ signIn: 'none' })).toEqual([])
    // The built-in account is one person's: more people still take a provider (#934).
    expect(extras({ signIn: 'in', builtIn: true })).toEqual([])
    expect(
      extras({
        gitProviders: [host(WORKS, 'github')],
        deployTargets: [{ metadata: { name: 'staging', namespace: ns }, spec: {} }],
        chats: [{ metadata: { name: 'c', namespace: ns }, spec: { credentialsSecretRef: { name: 'c' } } }],
      }),
    ).toEqual(['git', 'environments', 'chat', 'people'])
  })
})
