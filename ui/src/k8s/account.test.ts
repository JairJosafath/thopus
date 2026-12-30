// @vitest-environment happy-dom

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  AccountError,
  changePassword,
  claimAccount,
  keepToken,
  sessionToken,
  setupCodeStore,
  signedFetch,
  signInWith,
  signOutEverywhere,
  takeSetupCode,
} from './account'

// Every code, password and token here is made at run time.
const made = () => crypto.randomUUID().replaceAll('-', '')
const answer = (status: number, body: unknown, headers: Record<string, string> = {}) =>
  new Response(JSON.stringify(body), { status, headers: { 'content-type': 'application/json', ...headers } })

beforeEach(() => {
  sessionStorage.clear()
  localStorage.clear()
  keepToken(undefined)
  setupCodeStore.forget()
})
afterEach(() => {
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

describe('the built-in account’s session token (#934)', () => {
  it('is kept for this tab alone: in sessionStorage, never in localStorage or a cookie', async () => {
    const token = made()
    await signInWith(made(), async () => answer(200, { token }))
    expect(sessionToken()).toBe(token)
    expect(Object.values(sessionStorage)).toEqual([token])
    expect(localStorage.length).toBe(0)
    expect(document.cookie).not.toContain(token)
  })

  it('lasts as long as the page where the browser keeps no storage', () => {
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new Error('blocked')
    })
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
      throw new Error('blocked')
    })
    const token = made()
    keepToken(token)
    expect(sessionToken()).toBe(token)
  })

  it('goes out in a header, to the UI server’s own paths and nowhere else', async () => {
    const token = made()
    const fetchMock = vi.fn(async () => answer(200, {}))
    vi.stubGlobal('fetch', fetchMock)
    const sent = async (url: string) => {
      fetchMock.mockClear()
      await signedFetch(url, { headers: { Accept: 'application/json' } })
      const [, init] = fetchMock.mock.calls[0] as unknown as [string, RequestInit]
      expect(new Headers(init.headers).get('accept')).toBe('application/json')
      return new Headers(init.headers).get('x-thopus-session')
    }
    expect(await sent('ui/session')).toBeNull()
    keepToken(token)
    for (const own of ['ui/session', '/ui/account/signout', 'k8s/apis/x']) expect(await sent(own)).toBe(token)
    for (const other of [
      'https://example.com/ui/session',
      '//example.com/ui/session',
      'http://localhost:9/k8s/x',
      'elsewhere/ui/',
    ])
      expect(await sent(other)).toBeNull()
  })

  it('is forgotten after a sign-out everywhere, and replaced by a new password', async () => {
    const token = made()
    await changePassword(made(), made(), async () => answer(200, { token }))
    expect(sessionToken()).toBe(token)
    await signOutEverywhere(async () => answer(200, { user: null }))
    expect(sessionToken()).toBeUndefined()
    expect(sessionStorage.length).toBe(0)
  })

  it('is not touched by a refusal, which says how long to wait', async () => {
    const password = made()
    const refused = signInWith(password, async () =>
      answer(429, { message: 'Too many tries.' }, { 'retry-after': '8' }),
    )
    await expect(refused).rejects.toMatchObject({ code: 429, waitSeconds: 8, message: 'Too many tries.' })
    await expect(refused).rejects.toBeInstanceOf(AccountError)
    await refused.catch((err: Error) => expect(String(err)).not.toContain(password))
    expect(sessionToken()).toBeUndefined()
    await expect(claimAccount(made(), made(), async () => answer(401, { message: 'no' }))).rejects.toMatchObject({
      code: 401,
      waitSeconds: undefined,
    })
  })
})

describe('the setup code of the installer’s link (#934)', () => {
  const at = (hash: string) => ({ hash, pathname: '/' }) as Location

  it('is taken out of the address at once, without a new history entry', () => {
    const code = made()
    const history = { replaceState: vi.fn(), pushState: vi.fn() }
    expect(takeSetupCode(at(`#setup=${code}`), history as unknown as History)).toBe(true)
    expect(history.replaceState).toHaveBeenCalledExactlyOnceWith(null, '', '/?area=signin')
    expect(setupCodeStore.get()).toBe(code)
    expect(sessionStorage.length + localStorage.length).toBe(0)
    setupCodeStore.forget()
    expect(setupCodeStore.get()).toBe('')
  })

  it('leaves any other address alone, and drops what is no code', () => {
    const history = { replaceState: vi.fn() } as unknown as History
    expect(takeSetupCode(at('#top'), history)).toBe(false)
    expect(history.replaceState).not.toHaveBeenCalled()
    expect(takeSetupCode(at('#setup=<b>x</b>'), history)).toBe(true)
    expect(setupCodeStore.get()).toBe('')
  })
})
