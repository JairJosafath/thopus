import { describe, expect, it } from 'vitest'
import { SettingsError, type SettingsStep } from '../k8s/settings'
import type { Agent, AgentExternal, GitProvider } from '../k8s/types'
import {
  AI_TOOLS,
  clock,
  codeStands,
  connectFailure,
  connectHost,
  connectLine,
  connectState,
  disconnectLine,
  newCode,
  newName,
  replaced,
  type ConnectStage,
} from './connect'

// Connecting a person's own AI (#962, step 10 of docs/plans/done/plan-with-your-own-ai.md).

const ns = 'webshop'
const NOW = Date.parse('2026-12-30T12:00:00Z')
const at = (minutes: number) => new Date(NOW + minutes * 60_000).toISOString()

const ai = (
  reason: string | undefined,
  external: Partial<AgentExternal> = {},
  said: NonNullable<Agent['status']>['external'] = { accountMade: true },
  observedGeneration = 2,
): Agent => ({
  metadata: { name: 'my-ai', namespace: ns, uid: 'u', generation: 2 },
  spec: {
    harness: 'external',
    external: {
      account: 'shop-my-ai',
      roles: ['planner'],
      delegateOf: 'ada',
      codeSecretRef: { name: 'ui-one' },
      ...external,
    },
  },
  status: reason
    ? {
        external: said,
        conditions: [
          { type: 'Connected', status: reason === 'Connected' ? 'True' : 'False', reason, observedGeneration },
        ],
      }
    : undefined,
})
const OWN = { codeSecretRef: undefined }

describe('What the page says of a connection', () => {
  it.each<[string, Agent, ConnectStage, RegExp]>([
    ['nothing said yet', ai(undefined), 'asked', /making its account/],
    ['said of the agent before its last change', ai('CodeExpired', {}, {}, 1), 'asked', /making its account/],
    ['an account still being made', ai('WaitingForCode', {}, { codeExpiresAt: at(60) }), 'asked', /making/],
    [
      'a code nobody used yet',
      ai('WaitingForCode', {}, { accountMade: true, codeExpiresAt: at(30) }),
      'waiting',
      /Nobody has used the code yet. After \d\d:\d\d, ask/,
    ],
    [
      'a code whose hour ended a moment ago',
      ai('WaitingForCode', {}, { accountMade: true, codeExpiresAt: at(0) }),
      'over',
      /new code/,
    ],
    ['a code that is over', ai('CodeExpired'), 'over', /new code/],
    ['a code thopus couldn’t use', ai('CodeRefused'), 'over', /couldn’t use the code/],
    ['an account it doesn’t take', ai('AccountRefused'), 'over', /comes with a new name/],
    ['connected, and nothing done', ai('Connected'), 'connected', /no sign of work yet/],
    ['connected, with a sign', ai('Connected', {}, { lastSignAt: at(-3) }), 'connected', /3 min ago/],
    ['an account of one’s own, silent', ai('WaitingForSign', OWN, {}), 'unseen', /first work/],
    ['a Git host that doesn’t answer', ai('HostNotReached'), 'unreached', /tries again by itself/],
    ['stopped, the login ended', ai('Stopped', { stopped: true }), 'stopped', /login on the Git host is ended/],
    ['stopped, on an account of one’s own', ai('Stopped', { ...OWN, stopped: true }, {}), 'stopped', /end its token/],
    ['stopped a moment ago', ai('Connected', { stopped: true }, {}, 1), 'stopped', /ending its access/],
    ['stopped, the Git host silent', ai('HostNotReached', { stopped: true }), 'stopped', /may still work/],
    ['a word this page doesn’t know', ai('Later'), 'unreached', /nothing of it/],
  ])('%s', (_, agent, stage, detail) => {
    const got = connectState(agent, NOW)
    expect(got.stage).toBe(stage)
    expect(got.detail).toMatch(detail)
    expect(got.works).toBe(stage === 'connected')
    // The API's own words are for Advanced.
    expect(`${got.label} ${got.detail}`).not.toMatch(/[a-z][A-Z]|Secret|Agent\b/)
  })

  it('asks for another account only where thopus doesn’t take this one', () => {
    expect(connectState(ai('AccountRefused'), NOW).otherAccount).toBe(true)
    expect(connectState(ai('CodeExpired'), NOW).otherAccount).toBeUndefined()
  })

  it('names the day of a time that isn’t today', () => {
    expect(clock(NOW, NOW)).toMatch(/^\d\d:\d\d$/)
    expect(clock(NOW - 3 * 86_400_000, NOW)).toMatch(/^27 December, \d\d:\d\d$/)
  })
})

describe('The code', () => {
  it('is 32 characters, and new each time', () => {
    const codes = Array.from({ length: 50 }, newCode)
    for (const code of codes) expect(code).toMatch(/^[A-Za-z0-9_-]{32}$/)
    expect(new Set(codes).size).toBe(50)
  })

  it('is of use until it is used, over, stopped or replaced', () => {
    const made = { value: newCode(), secret: 'ui-one', before: 'ui-old' }
    const stands = (agent: Agent | undefined) => codeStands(made, agent, agent && connectState(agent, NOW))
    const waiting = { accountMade: true, codeExpiresAt: at(30) }
    expect(stands(undefined)).toBe(true)
    // The page still shows the agent as it was before the new code.
    expect(stands(ai('CodeExpired', { codeSecretRef: { name: 'ui-old' } }))).toBe(true)
    expect(stands(ai('CodeExpired', {}, {}, 1))).toBe(true)
    expect(stands(ai('WaitingForCode', {}, waiting))).toBe(true)
    expect(stands(ai('HostNotReached'))).toBe(true)
    expect(stands(ai('Connected'))).toBe(false)
    expect(stands(ai('CodeExpired'))).toBe(false)
    expect(stands(ai('WaitingForCode', { stopped: true }, waiting))).toBe(false)
    const other = ai('WaitingForCode', { codeSecretRef: { name: 'ui-two' } }, waiting)
    expect(stands(other)).toBe(false)
    expect([replaced(made, other), replaced(made, ai('Connected')), replaced(made, undefined)]).toEqual([
      true,
      false,
      false,
    ])
  })
})

describe('The names', () => {
  it('are free, fit an account and are new each time', () => {
    for (const project of [
      'webshop',
      'a',
      'a-very-long-name-of-a-project-that-goes-on-and-on',
      `${'x'.repeat(27)}-y`,
    ]) {
      const names = Array.from({ length: 40 }, () => newName(project, []))
      for (const name of names) {
        expect(name).toMatch(/^[a-z0-9]([a-z0-9-]*[a-z0-9])?$/)
        expect(name).not.toMatch(/--|-agent$/)
        expect(name.length).toBeLessThanOrEqual(40)
      }
      expect(new Set(names).size).toBe(40)
    }
  })
})

describe('The lines to copy', () => {
  const host = (
    spec: Partial<GitProvider['spec']>,
    name = 'git',
    made = at(0),
    operatorLogin = 'thopus',
  ): GitProvider => ({
    metadata: { name, namespace: ns, creationTimestamp: made },
    spec: { owner: 'shop', credentialsSecretRef: { name: 'git' }, ...spec },
    status: { operatorLogin },
  })
  it.each<[string, Partial<GitProvider['spec']>, string, boolean, string]>([
    ['the built-in host', {}, 'http://localhost:3000/', true, 'http://localhost:3000 my-ai --operator thopus'],
    [
      'an account of one’s own there',
      { provider: 'gitea' },
      'https://git.example.com',
      false,
      'https://git.example.com my-ai --operator thopus -token',
    ],
    ['GitHub', { provider: 'github' }, 'https://github.com', false, 'https://github.com my-ai --operator thopus'],
    [
      'a GitHub of one’s own',
      { provider: 'github' },
      'https://gh.example.com',
      false,
      'https://gh.example.com my-ai --operator thopus -provider github',
    ],
    [
      'a GitLab of one’s own',
      { provider: 'gitlab' },
      'https://gl.example.com/x/',
      false,
      'https://gl.example.com/x my-ai --operator thopus -provider gitlab',
    ],
  ])('%s', (_, spec, address, coded, line) => {
    expect(connectLine(host(spec), new URL(address), 'my-ai', coded)).toBe(`thopus connect ${line}`)
  })

  it('hold what the Git host says as text', () => {
    const odd = host({}, 'git', at(0), "x'; rm -rf ~")
    expect(connectLine(odd, new URL('http://localhost:3000'), 'my-ai', true)).toMatch(/--operator 'x'\\''; rm -rf ~'$/)
    expect(disconnectLine('my-ai')).toBe('thopus disconnect my-ai')
    for (const { line } of AI_TOOLS) expect(line).toMatch(/thopus mcp$/)
  })

  it('go to the host that makes accounts, the oldest of them, as thopus picks it', () => {
    const [gh, second, first] = [
      host({ provider: 'github' }, 'gh', at(-90)),
      host({}, 'second', at(-10)),
      host({ provider: 'gitea' }, 'first', at(-20)),
    ]
    expect(connectHost([gh, second, first], ns)).toEqual({ host: first, makes: true })
    expect(connectHost([gh], ns)).toEqual({ host: gh, makes: false })
    expect(connectHost([gh], 'other')).toBeUndefined()
  })
})

describe('A refusal', () => {
  it.each<[SettingsStep, number, RegExp]>([
    ['form', 409, /changed since this page/],
    ['check', 409, /Choose another name/],
    ['check', 403, /You may not/],
    ['note', 403, /before the code was stored/],
    ['token', 403, /Try again: you get a new one/],
    ['entry', 409, /opens nothing/],
    ['entry', 502, /may have been made/],
    ['entry', 401, /not signed in/],
  ])('at %s with %i', (step, code, words) => {
    const got = connectFailure(new SettingsError(code, 'It changed since this page showed it', step))
    expect(got.message).toMatch(words)
    // A code is never typed again: the page makes another one.
    expect(got.message).not.toMatch(/token|type/)
  })
})
