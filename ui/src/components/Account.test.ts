// @vitest-environment happy-dom

import { createElement, type ReactNode } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import type { UiSession } from '../k8s/session'
import { SessionContext } from '../lib/hooks'
import { Account } from './Account'
import { Profile } from './account/Profile'
import { SignIn } from './SignIn'
import { SecretKeys } from './settings/ModelKeys'
import { FormError } from './problems/PromptForm'

const OIDC: UiSession = { actions: true, mode: 'oidc', user: null, login: '/ui/login', logout: '/ui/logout' }
const SIGNED_IN: UiSession = { ...OIDC, user: { name: 'ada@example.com', groups: ['factory-admins'] } }

/** `node` as HTML under `session`. */
function render(session: UiSession | undefined, node: ReactNode): string {
  return renderToStaticMarkup(createElement(SessionContext.Provider, { value: session }, node))
}

const account = createElement(Account)
const SIGN_IN = '<a class="account-signin" href="/ui/login?return=%2F">Sign in</a>'

describe('the account corner (#933)', () => {
  it('links to sign-in, and to the account, when OIDC is on and nobody is signed in', () => {
    const html = render(OIDC, account)
    expect(html).toContain(SIGN_IN)
    expect(html).toContain('href="/?area=account"')
  })

  it('shows a short name, the whole one in its title, and leads to Account settings', () => {
    const html = render({ ...SIGNED_IN, user: { name: 'oidc:ada@example.com', groups: [] } }, account)
    expect(html).toContain('<span class="account-name">ada</span>')
    expect(html).toContain('title="oidc:ada@example.com: Account settings"')
    expect(html).toContain('href="/?area=account"')
    expect(html).not.toContain('Sign in<')
  })

  it.each([
    ['actions are off', { actions: false, mode: 'off', user: null }],
    ['the UI acts as itself', { actions: true, mode: 'service-account', user: null }],
    ['the answer has not come', undefined],
  ] as [string, UiSession | undefined][])('still leads to the preferences when %s', (_, session) => {
    const html = render(session, account)
    expect(html).toContain('>Account</span>')
    expect(html).not.toContain('Sign in<')
  })
})

describe('Profile & sign-in (#933)', () => {
  const profile = createElement(Profile, { id: 'account-profile', onSignOut: async () => {} })

  it('says who the person is, in which groups, and signs out', () => {
    const html = render(SIGNED_IN, profile)
    expect(html).toContain('ada@example.com')
    expect(html).toContain('factory-admins')
    expect(html).toContain('>Sign out</button>')
  })

  it('offers Sign in while nobody is, and says so where nobody can', () => {
    expect(render(OIDC, profile)).toContain('href="/ui/login?return=%2F"')
    const none = render({ actions: true, mode: 'service-account', user: null }, profile)
    expect(none).toContain('signs nobody in')
    expect(none).not.toMatch(/<(button|a) /)
  })
})

describe('the built-in account (#934)', () => {
  const OUT: UiSession = { actions: true, mode: 'account', user: null, account: { state: 'claimed' } }
  const IN: UiSession = {
    ...OUT,
    user: { name: 'thopus:owner', groups: [] },
    logout: '/ui/account/signout',
    credentials: ['claude-credentials'],
    account: {
      state: 'claimed',
      passwordSetAt: new Date().toISOString(),
      expiresAt: new Date(Date.now() + 1000).toISOString(),
    },
  }
  const profile = createElement(Profile, { id: 'account-profile', onSignOut: async () => {} })
  const signIn = createElement(SignIn, { answered: true, onSignedIn: () => {} })

  it('signs in on a page of its own, and shows the owner in the corner', () => {
    expect(render(OUT, account)).toContain('href="/?area=signin"')
    expect(render(OUT, profile)).toContain('href="/?area=signin"')
    expect(render(IN, account)).toContain('<span class="account-name">Owner</span>')
  })

  it('offers a new password, and a sign-out here and everywhere', () => {
    const html = render(IN, profile)
    for (const text of [
      'The owner of this thopus',
      'thopus:owner',
      'Change password',
      'Sign out',
      'Sign out everywhere',
    ])
      expect(html).toContain(text)
    expect(html).not.toContain('Your groups')
  })

  it.each([
    ['unclaimed', 'Make this thopus yours', 3],
    ['expired', 'The setup code is too old', 0],
    ['claimed', '>Sign in</h1>', 1],
    ['missing', 'The account is not set up', 0],
    ['unavailable', 'Nobody can sign in right now', 0],
  ] as const)('asks for what the state %s takes, every field masked', (state, title, fields) => {
    const html = render({ ...OUT, account: { state } }, signIn)
    expect(html).toContain(title)
    expect(html.match(/type="password"/g)?.length ?? 0).toBe(fields)
  })

  it('offers no form without an answer, or where nobody signs in with a password', () => {
    for (const session of [undefined, OIDC, { actions: true, mode: 'service-account', user: null } as UiSession])
      expect(render(session, signIn)).not.toContain('<form')
  })
})

describe('model keys whose place is missing (#934)', () => {
  it('are said to be missing by name, with no form that could not work', () => {
    const session: UiSession = {
      actions: true,
      mode: 'account',
      user: { name: 'thopus:owner', groups: [] },
      credentials: ['claude-credentials'],
    }
    const secret = { name: 'claude-credentials', exists: false, keys: [] }
    const html = render(session, createElement(SecretKeys, { secret, onEdit: () => {} }))
    expect(html).toContain('claude-credentials')
    expect(html).toContain('Run the installer again')
    expect(html).not.toContain('<button')
  })
})

describe('a refused write', () => {
  const unauthorized = { message: 'Sign in to act: the UI makes writes only as a person signed in', signIn: true }

  it('links to sign-in when the refusal was a 401', () => {
    const html = render(OIDC, createElement(FormError, { error: unauthorized }))
    expect(html).toContain('Sign in to act')
    expect(html).toContain(SIGN_IN)
  })

  it('links to sign-in on a 401 even when the page thought a session was live', () => {
    expect(render(SIGNED_IN, createElement(FormError, { error: unauthorized }))).toContain(SIGN_IN)
  })

  it('has no link for any other refusal, or when the server signs nobody in', () => {
    const forbidden = { message: 'problems is forbidden', signIn: false }
    expect(render(OIDC, createElement(FormError, { error: forbidden }))).not.toContain('Sign in<')
    expect(render(undefined, createElement(FormError, { error: unauthorized }))).not.toContain('Sign in<')
  })
})
