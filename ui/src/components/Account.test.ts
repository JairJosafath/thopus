// @vitest-environment happy-dom

import { createElement, type ReactNode } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import type { UiSession } from '../k8s/session'
import { SessionContext } from '../lib/hooks'
import { Account } from './Account'
import { Profile } from './account/Profile'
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
