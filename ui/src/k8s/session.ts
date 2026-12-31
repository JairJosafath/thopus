// Who the UI acts as, from GET ui/session (see server.mjs), and signing out.
// With OIDC on, every write needs a person signed in at /ui/login; with the
// built-in account (#934), one signed in on the page area=signin.

import type { GitLink } from '../lib/gitLinks'
import { signedFetch } from './account'
import { ApiError, errorFromResponse } from './watch'

/** How the UI server acts: off (Problems only), as its service account, or as the person signed in, with OIDC or with the built-in account. */
export type ActionsMode = 'off' | 'service-account' | 'oidc' | 'account'

/** What the built-in account's sign-in page needs to know (ui/account.mjs, #934). */
export interface BuiltInAccount {
  /** Nobody has set a password yet; the code for it is too old; someone has; its place was never made; or the server can't tell. It signs nobody in with the last two. */
  state: 'unclaimed' | 'expired' | 'claimed' | 'missing' | 'unavailable'
  /** When the password was set, and when this session ends; only for who is signed in. */
  passwordSetAt?: string
  expiresAt?: string
}

/** What GET ui/session answers. Never a token. */
export interface UiSession {
  actions: boolean
  mode: ActionsMode
  /** The person signed in; null when nobody is. */
  user: { name: string; groups: string[] } | null
  /** Where to sign in and out; set only with OIDC. */
  login?: string
  logout?: string
  /** Set only with the built-in account. */
  account?: BuiltInAccount
  /** Where the Git hosts' in-cluster addresses open from a browser (GIT_PUBLIC_URLS, #121). */
  gitLinks?: GitLink[]
  /** The Secrets whose model keys the page takes, write-only (ui.credentials, #614); only where people sign in. */
  credentials?: string[]
  /** Where tools send their alerts (UI_ALERTS_URL, #994); only for who is signed in, and unset where the server has no such address. */
  alertsURL?: string
  /** Set where people sign in: the server takes Git hosts, environments and chats (ui/settings.mjs, #940). */
  settings?: boolean
}

/**
 * Whether anyone signs in here: `none` where the UI server signs nobody in (or
 * hasn't answered), `out` where it does and nobody is, `in` with a person.
 * Everything that asks "is somebody signed in?" asks this.
 */
export type SignInState = 'none' | 'out' | 'in'

export function signInState(session: UiSession | undefined): SignInState {
  if (session?.mode !== 'oidc' && session?.mode !== 'account') return 'none'
  return session.user ? 'in' : 'out'
}

/** What to go on with when the server didn't answer: with the built-in account nobody is signed in then, never less than that. */
export function withoutAnswer(last: UiSession | undefined): UiSession | undefined {
  return last?.mode === 'account' ? { ...last, user: null, account: { state: 'unavailable' } } : undefined
}

/** The built-in account's one person. */
const OWNER = 'thopus:owner'

/** A person's name as the top bar has room for it: "ada" of "oidc:ada@example.com". */
export function shortName(name: string): string {
  if (name === OWNER) return 'Owner'
  return name.slice(name.lastIndexOf(':') + 1).split('@')[0] || name
}

/** The UI server's session answer; rejects with the server's message when it refuses. */
export async function fetchSession(fetchImpl: typeof fetch = signedFetch): Promise<UiSession> {
  const res = await fetchImpl('ui/session', { headers: { Accept: 'application/json' }, cache: 'no-store' })
  if (!res.ok) throw await errorFromResponse(res)
  return (await res.json()) as UiSession
}

/** Ends the session at its logout route; rejects with the server's message when it refuses. */
export async function signOut(logout: string, fetchImpl: typeof fetch = signedFetch): Promise<void> {
  const res = await fetchImpl(logout, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
    body: '{}',
  })
  if (!res.ok) throw await errorFromResponse(res)
}

/** The sign-in link that comes back to `here`, a path on this site, once the person is signed in. */
export function signInHref(login: string, here: string): string {
  return `${login}?${new URLSearchParams({ return: here })}`
}

/** Whether a write was refused because nobody is signed in (the UI server's 401 "Sign in to act"). */
export function needsSignIn(err: unknown): boolean {
  return err instanceof ApiError && err.code === 401
}

/**
 * Whether the page can make a write: `act`; `signIn` where people sign in and
 * nobody is; `off` for a setting while actions are off. A prompt is one of the
 * writes the UI always makes, so it needs only a person signed in where people sign in.
 * Without a session answer (demo mode, or the server didn't say) the page
 * offers prompts only; the server decides either way.
 */
export function canWrite(session: UiSession | undefined, write: 'prompt' | 'setting'): 'act' | 'signIn' | 'off' {
  if (signInState(session) === 'out') return 'signIn'
  if (write === 'prompt') return 'act'
  return session?.actions ? 'act' : 'off'
}

/**
 * Whether the page can set a model key: only a person signed in does, and only
 * where the server takes keys (ui.credentials). `off` where it takes none.
 */
export function canSetKeys(session: UiSession | undefined): 'act' | 'signIn' | 'off' {
  if (!session?.credentials?.length) return 'off'
  return signInState(session) === 'in' ? 'act' : 'signIn'
}
