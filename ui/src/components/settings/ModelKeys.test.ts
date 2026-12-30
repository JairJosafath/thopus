// @vitest-environment happy-dom

import { act, createElement, type ReactNode } from 'react'
import { createRoot } from 'react-dom/client'
import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it, vi } from 'vitest'
import type { UiSession } from '../../k8s/session'
import { SessionContext } from '../../lib/hooks'
import { ModelKeys, SecretKeys } from './ModelKeys'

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

const SECRET = {
  name: 'claude-credentials',
  exists: true,
  keys: [{ key: 'CLAUDE_CODE_OAUTH_TOKEN', setAt: '2026-12-01T10:00:00Z', setBy: 'oidc:ada@example.com' }],
}
const secret = createElement(SecretKeys, { secret: SECRET, onEdit: () => {} })

declare global {
  var IS_REACT_ACT_ENVIRONMENT: boolean
}
globalThis.IS_REACT_ACT_ENVIRONMENT = true

describe('Settings, Model keys (#614, #933)', () => {
  it('shows each key set or not, and by whom, with no value', () => {
    const html = render({ ...SIGNED_IN, user: { name: 'oidc:bob@example.com', groups: [] } }, secret)
    expect(html).toContain('Agents on Claude use the Claude subscription key.')
    expect(html).toContain('oidc:ada@example.com')
    expect(html).toMatch(/Anthropic API<\/th><td data-label="State"><span class="muted">Not set/)
    expect(render(SIGNED_IN, secret)).toContain('<td data-label="Set by">you</td>')
  })

  it('offers Add and Replace when signed in, and Sign in in their place otherwise', () => {
    const html = render(SIGNED_IN, secret)
    expect(html.match(/>Replace</g)).toHaveLength(1)
    expect(html.match(/>Add</g)).toHaveLength(3)
    const out = render(OIDC, secret)
    expect(out).not.toContain('<button')
    expect(out).toContain('to add or replace a key.')
  })

  it('takes the new key in a password field, forgets it, and says it is set', async () => {
    // Made here, so no key stands in a file.
    const typed = crypto.randomUUID()
    const set = vi.fn(async () => {})
    const host = document.createElement('div')
    document.body.append(host)
    const root = createRoot(host)
    const keys = { credentials: { namespace: 'thopus-system', secrets: [SECRET] }, set }
    await act(async () =>
      root.render(createElement(SessionContext.Provider, { value: SIGNED_IN }, createElement(ModelKeys, { keys }))),
    )
    const button = (text: string) => [...host.querySelectorAll('button')].find((b) => b.textContent === text)!
    await act(async () => button('Add the OpenAI key').click())
    const input = host.querySelector<HTMLInputElement>('input[type="password"]')!
    expect(document.activeElement).toBe(input)
    await act(async () => {
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(input, typed)
      input.dispatchEvent(new Event('input', { bubbles: true }))
    })
    await act(async () => button('Set key').click())
    expect(set).toHaveBeenCalledWith('claude-credentials', 'OPENAI_API_KEY', typed)
    expect(host.querySelector('input')).toBeNull()
    expect(host.querySelector('.form-done')!.textContent).toContain('The OpenAI key is set.')
    expect(host.innerHTML).not.toContain(typed)
    await act(async () => root.unmount())
    host.remove()
  })

  it('says who sets the keys where the page takes none', () => {
    const html = render(
      { actions: true, mode: 'service-account', user: null },
      createElement(ModelKeys, { keys: { set: async () => {} } }),
    )
    expect(html).toContain('Whoever installed thopus sets them.')
    expect(html).not.toContain('<button')
  })
})
