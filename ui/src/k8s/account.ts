// The built-in account from the browser's side (ui/account.mjs, #934): its
// requests, the session's token, and the setup code of the installer's link.
//
// The token is kept in sessionStorage, which belongs to one origin, port
// included, and ends with the tab; and it goes out in a header, never a cookie, so
// neither another program on localhost nor another page gets to use it.

import { ApiError, errorFromResponse } from './watch'

/** The header the UI server takes a session from. */
const SESSION_HEADER = 'x-thopus-session'
const STORAGE_KEY = 'thopus.session'

/** The token where the browser keeps no storage: for as long as the page is open. */
let inMemory: string | undefined

function storage(): Storage | undefined {
  try {
    return globalThis.sessionStorage
  } catch {
    return undefined
  }
}

/** The session's token, if this tab has one. */
export function sessionToken(): string | undefined {
  try {
    return storage()?.getItem(STORAGE_KEY) ?? inMemory
  } catch {
    return inMemory
  }
}

/** Keeps the token for this tab; without one, forgets it. */
export function keepToken(token: string | undefined): void {
  inMemory = token
  try {
    if (token) storage()?.setItem(STORAGE_KEY, token)
    else storage()?.removeItem(STORAGE_KEY)
  } catch {
    // Kept in memory alone.
  }
}

/** The addresses the token may go to: the UI server's own, as paths. */
const OWN = /^\/?(ui|k8s)\//

/** fetch, with the session's token where there is one: every write of the page goes through it. */
export const signedFetch: typeof fetch = (input, init) => {
  const token = sessionToken()
  if (!token || typeof input !== 'string' || !OWN.test(input)) return fetch(input, init)
  const headers = new Headers(init?.headers)
  headers.set(SESSION_HEADER, token)
  return fetch(input, { ...init, headers })
}

/** A sign-in the server refused; `waitSeconds` when it takes no more tries until then. */
export class AccountError extends ApiError {
  readonly waitSeconds?: number
  constructor(code: number, message: string, waitSeconds?: number) {
    super(code, message)
    this.name = 'AccountError'
    this.waitSeconds = waitSeconds
  }
}

async function post(route: string, body: Record<string, string>, fetchImpl: typeof fetch): Promise<{ token?: string }> {
  const res = await fetchImpl(`ui/account/${route}`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
    body: JSON.stringify(body),
  })
  if (!res.ok) {
    const wait = res.status === 429 ? Number(res.headers.get('retry-after')) || 1 : undefined
    throw new AccountError(res.status, (await errorFromResponse(res)).message, wait)
  }
  return (await res.json()) as { token?: string }
}

/** The first sign-in: sets the password with the setup code. */
export async function claimAccount(code: string, password: string, fetchImpl = signedFetch): Promise<void> {
  keepToken((await post('claim', { code, password }, fetchImpl)).token)
}

export async function signInWith(password: string, fetchImpl = signedFetch): Promise<void> {
  keepToken((await post('signin', { password }, fetchImpl)).token)
}

/** Sets a new password. Every other session ends, and this one goes on with a new token. */
export async function changePassword(current: string, password: string, fetchImpl = signedFetch): Promise<void> {
  keepToken((await post('password', { current, password }, fetchImpl)).token)
}

/** Ends every session, this one too. */
export async function signOutEverywhere(fetchImpl = signedFetch): Promise<void> {
  await post('signout-everywhere', {}, fetchImpl)
  keepToken(undefined)
}

/* The setup code of the installer's link, http://localhost:8080/#setup=<code>. */

const SETUP = /^#setup=([\w-]{1,200})$/

let setupCode = ''
const listeners = new Set<() => void>()

/**
 * Takes the setup code out of the page's address, before anything else reads it,
 * and keeps it for the sign-in page, which the address then names. What follows
 * the # never went to a server. False when there is none.
 */
export function takeSetupCode(location = window.location, history = window.history): boolean {
  if (!location.hash.startsWith('#setup=')) return false
  setupCode = SETUP.exec(location.hash)?.[1] ?? ''
  history.replaceState(null, '', `${location.pathname}?area=signin`)
  for (const l of listeners) l()
  return true
}

export const setupCodeStore = {
  subscribe(listener: () => void): () => void {
    listeners.add(listener)
    return () => {
      listeners.delete(listener)
    }
  },
  get: () => setupCode,
  /** Once it is used, or is of no use. */
  forget() {
    setupCode = ''
    for (const l of listeners) l()
  },
}
