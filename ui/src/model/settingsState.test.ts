import { describe, expect, it } from 'vitest'
import { SettingsError, type SettingsStep } from '../k8s/settings'
import type { Chat, Condition, DeployTarget, GitProvider } from '../k8s/types'
import { failureOf } from './settingsFailure'
import { chatState, environmentState, gitHostState, type EntryState } from './settingsState'
import { chatToken, gitHubApp, gitToken, placeToken } from './settingsTokens'

const metadata = { name: 'x', namespace: 'webshop', generation: 2 }
const cond = (type: string, status: Condition['status'], reason: string, observedGeneration = 2): Condition => ({
  type,
  status,
  reason,
  message: `Secret x of DeployTarget x: ${reason}`,
  observedGeneration,
})
const host = (login: string | undefined, ...conditions: Condition[]): GitProvider => ({
  metadata,
  spec: { provider: 'gitlab', url: 'https://git.example.com', owner: 'shop', credentialsSecretRef: { name: 'c' } },
  status: { operatorLogin: login, conditions },
})
const place = (...conditions: Condition[]) =>
  ({ metadata, spec: { github: { repository: 'a/b' } }, status: { conditions } }) as DeployTarget
const chat = (app: 'slack' | 'matrix', ...conditions: Condition[]) =>
  ({ metadata, spec: { host: app, credentialsSecretRef: { name: 'c' } }, status: { conditions } }) as Chat

/** The reasons of the operator (internal/model/deploy.go and chat.go, internal/adapters). */
const PLACE = ['SecretMissing', 'SecretIncomplete', 'CredentialRefused', 'Unreachable']
const CHAT = [...PLACE, 'HomeserverUnset', 'ScopeMissing', 'AliasTaken', 'Duplicate', 'HostNotSupported']
/** Those of a Git host's CredentialsValid (internal/model/git_credential.go, internal/adapters/github), #981. */
const TOKEN = ['SecretMissing', 'SecretIncomplete', 'CredentialRefused', 'GitHubAppRefused']
const HOST = ['NeedsGitHubApp', 'GitHubAppInvalid', 'NeedsProjectAccessTokens', 'CheckFailed']

describe('whether an entry works, in words (#940)', () => {
  const faults: [string, EntryState][] = [
    ...HOST.map((r): [string, EntryState] => [`host ${r}`, gitHostState(host('bot', cond('AgentAccess', 'False', r)))]),
    ...TOKEN.map((r): [string, EntryState] => [
      `host's token ${r}`,
      gitHostState(host('bot', cond('CredentialsValid', 'False', r), cond('AgentAccess', 'True', 'Available'))),
    ]),
    ...PLACE.map((r): [string, EntryState] => [`place ${r}`, environmentState(place(cond('Ready', 'False', r)))]),
    ...CHAT.flatMap((r): [string, EntryState][] => [
      [`slack ${r}`, chatState(chat('slack', cond('Ready', 'False', r)))],
      [`matrix ${r}`, chatState(chat('matrix', cond('Ready', 'False', r)))],
    ]),
  ]
  it.each(faults)('says what to do about %s, in no word of Kubernetes', (_, state) => {
    expect(state.works).toBe(false)
    expect(state.tone).toBe('error')
    expect(state.detail).toBeTruthy()
    expect(`${state.label} ${state.detail}`).not.toMatch(
      /Secret|DeployTarget|GitProvider|\bChat\b|spec\.|[a-z][A-Z][a-z]+ed\b/,
    )
  })
  it('has words of its own for each reason of a place', () =>
    expect(new Set(PLACE.map((r) => environmentState(place(cond('Ready', 'False', r))).detail)).size).toBe(4))

  it('has words of its own for each reason of a host’s token, before and after it answered (#981)', () => {
    const says = (login: string | undefined, r: string) =>
      gitHostState(host(login, cond('CredentialsValid', 'False', r))).detail
    expect(new Set(TOKEN.map((r) => says('bot', r))).size).toBe(4)
    for (const r of TOKEN) expect(says(undefined, r)).toBe(says('bot', r))
  })
  it('says that a host works again once it takes the token, and is being checked after a change (#981)', () => {
    const agents = cond('AgentAccess', 'True', 'Available')
    expect(gitHostState(host('bot', cond('CredentialsValid', 'True', 'Valid'), agents)).label).toBe('Working')
    const before = cond('CredentialsValid', 'False', 'CredentialRefused', 1)
    expect(gitHostState(host('bot', before, agents)).label).toBe('Being checked')
  })

  it.each([
    ['a host', gitHostState(host('bot', cond('AgentAccess', 'True', 'Available')))],
    ['a place', environmentState(place(cond('Ready', 'True', 'Ready')))],
    ['a chat', chatState(chat('slack', cond('Ready', 'True', 'Ready')))],
  ])('says that %s works, and no more', (_, state) => {
    expect([state.works, state.tone, state.detail]).toEqual([true, 'ok', undefined])
  })

  it.each([
    ['a host', gitHostState(host('bot', cond('AgentAccess', 'True', 'Available', 1)))],
    ['a place', environmentState(place(cond('Ready', 'True', 'Ready', 1)))],
    ['a chat', chatState(chat('slack', cond('Ready', 'True', 'Ready', 1)))],
  ])('says that %s is being checked while what is known is of before the change', (_, state) =>
    expect([state.label, state.tone]).toEqual(['Being checked', 'waiting']),
  )

  it('says that a host has not answered, and tells of one that answered once and refuses now', () => {
    expect(gitHostState(host(undefined)).label).toBe('Has not answered yet')
    const refused = gitHostState(
      host('bot', cond('AgentAccess', 'True', 'Available'), cond('Events', 'False', 'RegisterFailed')),
    )
    expect([refused.label, refused.tone]).toEqual(['Working, with a fault', 'waiting'])
    const polled = host('bot', cond('AgentAccess', 'True', 'Available'), cond('Events', 'False', 'Disabled'))
    expect(gitHostState(polled).label).toBe('Working')
  })
})

describe('what a write that failed left behind (#940)', () => {
  const at = (step: SettingsStep | undefined, code: number, token = true) =>
    failureOf(new SettingsError(code, 'gitproviders.factory.thopus.io "x" is forbidden', step), token)
  it.each([
    ['check', 403, /nothing was stored/],
    ['check', 409, /Choose another name/],
    ['check', 422, /nothing was stored/],
    ['note', 500, /before the token was stored/],
    ['token', 403, /Nothing uses it/],
    ['entry', 403, /as it was.*removes the unused token after a day/],
    ['entry', 502, /may have been made. Look at the list/],
    ['read', 500, /nothing was changed/],
    [undefined, 502, /may or may not have been made/],
  ] as [SettingsStep | undefined, number, RegExp][])('at %s with %s', (step, code, words) => {
    const got = at(step, code)
    expect(got.message).toMatch(words)
    expect(got.message).toMatch(/type the token once more/)
    expect(got.message).not.toMatch(/forbidden|factory\.thopus/)
    expect(got.detail).toMatch(/forbidden/)
  })
  it('says the server’s own sentence about a field, and asks for no token where none was sent', () => {
    expect(failureOf(new SettingsError(422, 'The region is an AWS region', 'form'), false)).toEqual({
      message: 'The region is an AWS region.',
      detail: undefined,
      signIn: false,
    })
    expect(at('entry', 409, false).message).toBe(
      'Someone else changed it at the same time, so nothing was saved. Try again.',
    )
    expect(at(undefined, 401)).toMatchObject({ signIn: true })
  })
})

describe('the rights a token needs (#940)', () => {
  const guides = import.meta.glob<string>('../../../docs/guides/*.md', {
    query: '?raw',
    import: 'default',
    eager: true,
  })
  const guide = (name: string) => {
    const text = guides[`../../../docs/guides/${name}.md`]
    if (!text) throw new Error(`no guide ${name}`)
    return text.replace(/\s+/g, ' ')
  }
  /** Every right the form names stands in the guide, so that the two can't part. */
  it.each([
    ['github', gitToken('github').needs, ['repo', 'workflow', 'write:packages', 'admin:org', 'admin:org_hook']],
    ['github', gitToken('gitlab').needs, ['api', 'write_registry']],
    ['deploys', placeToken('github', {}).needs, ['Contents: read and write']],
    ['deploys', placeToken('gitlab', {}).needs, ['Maintainer', 'api']],
    [
      'matrix',
      chatToken('slack').needs,
      [
        'connections:write',
        'groups:write',
        'groups:read',
        'groups:history',
        'chat:write',
        'reactions:write',
        'message.groups',
      ],
    ],
  ])('says what %s.md says', (name, needs, rights) => {
    for (const right of rights) {
      expect(needs.join(' ')).toContain(right)
      expect(guide(name)).toContain(right)
    }
  })
  it('opens the App’s page of the guide, with the organization filled in', () => {
    const [{ href }] = gitHubApp('shop').links
    const inGuide = guide('github').match(/https:\/\/github\.com\/organizations\/YOUR-ORG\/\S+/)![0]
    expect(href).toBe(inGuide.replaceAll('YOUR-ORG', 'shop'))
    expect(gitHubApp('a/../b').links).toEqual([])
  })
  it('links to the host typed, and to nothing that is not a web address', () => {
    expect(gitToken('gitlab', 'https://git.example.com/gl/').links[0].href).toMatch(
      /^https:\/\/git\.example\.com\/gl\/-\//,
    )
    for (const url of ['javascript:alert(1)', 'https://ada@git.example.com', 'git', ''])
      expect(gitToken('gitea', url).links).toEqual([])
  })
})
