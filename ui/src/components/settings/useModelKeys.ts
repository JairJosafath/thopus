// The model keys as the page knows them, read once for Set up and Model keys
// alike, so a key set in one shows in the other.

import { useCallback, useEffect, useState } from 'react'
import { fetchCredentials, setCredential, type Credentials, type CredentialSecret } from '../../k8s/credentials'

/** Where the keys are read and set: the UI server, or the demo's own memory. */
export interface KeyStore {
  load: () => Promise<Credentials>
  set: (secret: string, key: string, value: string) => Promise<CredentialSecret>
}

export const LIVE_KEYS: KeyStore = { load: () => fetchCredentials(), set: (s, k, v) => setCredential(s, k, v) }

export interface ModelKeysState {
  credentials?: Credentials
  trouble?: string
  set: (secret: string, key: string, value: string) => Promise<void>
}

/** Reads the keys while `store` is given; a read makes a missing Secret, so the page asks only when it needs them. */
export function useModelKeys(store: KeyStore | undefined): ModelKeysState {
  const [state, setState] = useState<{ store?: KeyStore; credentials?: Credentials; trouble?: string }>({})
  useEffect(() => {
    if (!store) return
    let live = true
    store.load().then(
      (credentials) => live && setState({ store, credentials }),
      (err: unknown) => live && setState({ store, trouble: err instanceof Error ? err.message : String(err) }),
    )
    return () => {
      live = false
    }
  }, [store])
  const set = useCallback(
    async (name: string, key: string, value: string) => {
      if (!store) return
      const secret = await store.set(name, key, value)
      setState((s) =>
        s.credentials
          ? {
              ...s,
              credentials: {
                ...s.credentials,
                secrets: s.credentials.secrets.map((x) => (x.name === secret.name ? secret : x)),
              },
            }
          : s,
      )
    },
    [store],
  )
  // Another store's answer, such as the demo's after leaving it, is not this one's.
  return state.store === store ? { credentials: state.credentials, trouble: state.trouble, set } : { set }
}
