// The model keys, write-only (ui/credentials.mjs, #614): GET ui/credentials says
// which keys each Secret holds and when each was set, never a value; POST
// ui/credentials/<name> sets one key, as the person signed in.

import { signedFetch } from './account'
import { errorFromResponse } from './watch'

/** One key a Secret holds: its name, when it was last set, and by whom when the UI set it. */
export interface CredentialKey {
  key: string
  setAt?: string
  setBy?: string
}

/** One Secret of ui.credentials, as the UI server describes it: never a value. */
export interface CredentialSecret {
  name: string
  exists: boolean
  keys: CredentialKey[]
}

/** What GET ui/credentials answers. */
export interface Credentials {
  namespace: string
  secrets: CredentialSecret[]
}

/** The Secrets and their keys; rejects with the server's message when it refuses. */
export async function fetchCredentials(fetchImpl: typeof fetch = signedFetch): Promise<Credentials> {
  const res = await fetchImpl('ui/credentials', { headers: { Accept: 'application/json' }, cache: 'no-store' })
  if (!res.ok) throw await errorFromResponse(res)
  return (await res.json()) as Credentials
}

/** Sets `key` in Secret `name` to `value`; resolves to the Secret as the server now describes it. */
export async function setCredential(
  name: string,
  key: string,
  value: string,
  fetchImpl: typeof fetch = signedFetch,
): Promise<CredentialSecret> {
  const res = await fetchImpl(`ui/credentials/${encodeURIComponent(name)}`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
    body: JSON.stringify({ key, value }),
  })
  if (!res.ok) throw await errorFromResponse(res)
  return (await res.json()) as CredentialSecret
}
