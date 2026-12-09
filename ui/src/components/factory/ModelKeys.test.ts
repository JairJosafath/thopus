import { createElement, type ReactNode } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import type { UiSession } from '../../k8s/session'
import { SessionContext } from '../../lib/hooks'
import { SecretKeys } from './ModelKeys'

const OIDC: UiSession = {
  actions: true,
  mode: 'oidc',
  user: null,
  login: '/ui/login',
  credentials: ['claude-credentials'],
}
const SIGNED_IN: UiSession = { ...OIDC, user: { name: 'oidc:ada@example.com', groups: ['oidc:key-setters'] } }

function render(session: UiSession, node: ReactNode): string {
  return renderToStaticMarkup(createElement(SessionContext.Provider, { value: session }, node))
}

const secret = createElement(SecretKeys, {
  secret: {
    name: 'claude-credentials',
    exists: true,
    keys: [{ key: 'CLAUDE_CODE_OAUTH_TOKEN', setAt: '2026-12-01T10:00:00Z', setBy: 'oidc:ada@example.com' }],
  },
  onSet: () => {},
})

describe('the Model keys tab (#614)', () => {
  it('shows each key set or not, and by whom, with no value', () => {
    const html = render(SIGNED_IN, secret)
    expect(html).toContain('The agents use CLAUDE_CODE_OAUTH_TOKEN.')
    expect(html).toContain('oidc:ada@example.com')
    expect(html).toMatch(/ANTHROPIC_API_KEY<\/th><td data-label="Set"><span class="muted">Not set/)
  })

  it('takes a new value in a password field when signed in, and asks to sign in otherwise', () => {
    expect(render(SIGNED_IN, secret)).toContain('type="password"')
    const out = render(OIDC, secret)
    expect(out).not.toContain('type="password"')
    expect(out).toContain('to set a key.')
  })
})
