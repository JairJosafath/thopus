// @vitest-environment happy-dom

import { act, createElement } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { keepToken, sessionToken } from '../k8s/account'
import { useSession } from './useSession'

const made = () => crypto.randomUUID()
const out = { actions: true, mode: 'account', user: null, account: { state: 'claimed' } }

afterEach(() => {
  vi.unstubAllGlobals()
  keepToken(undefined)
})

/** Renders the hook with a server that answers when `answer` is called; the last thing it returned is in `now`. */
async function start() {
  vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true)
  let answer: (body: unknown) => void = () => {}
  const fetchMock = () =>
    new Promise<Response>((resolve, reject) => {
      answer = (body) => (body instanceof Error ? reject(body) : resolve(new Response(JSON.stringify(body))))
    })
  vi.stubGlobal('fetch', fetchMock)
  const got: { now?: ReturnType<typeof useSession> } = {}
  const Probe = () => {
    got.now = useSession(false)
    return null
  }
  const root = createRoot(document.createElement('div'))
  await act(async () => root.render(createElement(Probe)))
  return { got, say: (body: unknown) => act(async () => answer(body)) }
}

describe('the session of the built-in account (#934)', () => {
  it('forgets a token that the server no longer takes', async () => {
    keepToken(made())
    const { say } = await start()
    await say(out)
    expect(sessionToken()).toBeUndefined()
  })

  it('keeps a newer token than the one it asked with', async () => {
    keepToken(made())
    const { say } = await start()
    const newer = made()
    keepToken(newer)
    await say(out)
    expect(sessionToken()).toBe(newer)
  })

  it('keeps the token, and offers no write, while the server can’t tell or doesn’t answer', async () => {
    const token = made()
    keepToken(token)
    const { got, say } = await start()
    await say({ ...out, user: { name: 'thopus:owner', groups: [] } })
    expect(got.now?.session?.user?.name).toBe('thopus:owner')
    await act(async () => got.now?.refresh())
    await say(new Error('network'))
    expect(got.now?.session).toMatchObject({ mode: 'account', user: null, account: { state: 'unavailable' } })
    await act(async () => got.now?.refresh())
    await say({ ...out, account: { state: 'unavailable' } })
    expect(sessionToken()).toBe(token)
  })
})
