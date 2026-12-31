// The model servers a person adds (ui/model-servers.mjs, #994): GET ui/model-servers lists them, never with
// a key or the text of an entry that can't be read; the POSTs change one, as the person signed in.

import { signedFetch } from './account'
import { SettingsError } from './settings'

/** What a server's tokens cost, in US dollars a million; cached ones cost what the input does unless it says so. */
export interface ServerPrice {
  input: number
  output: number
  cacheRead?: number
  cacheWrite?: number
}

/** How a server is reached: `auth` is none, bearer or header:<its name>. */
export interface ServerSettings {
  url: string
  auth: string
  /** Null is not known, which is not free. */
  price: ServerPrice | null
}

export interface ModelServer {
  name: string
  /** Which entry this is: a change says it, so one that somebody else changed since is refused. */
  version: string
  /** thopus can't read the entry, and says nothing of what is in it. */
  broken?: boolean
  url?: string
  auth?: string
  price?: ServerPrice
  /** Its key, when one is stored for its address. */
  key?: { setAt?: string; setBy?: string }
}

export interface ModelServers {
  servers: ModelServer[]
  /** The names under which a key is stored that no server uses any more. */
  old: string[]
  /** Whether a key can be stored from here. */
  takesKeys: boolean
  /** What the installer set, where the server can see it: its own servers, and the private addresses it allows. */
  install?: { names: string[]; private: string[] }
}

/** What a saved change left undone: `key`, the new key isn't stored; `old`, an old one still is. */
export type KeyTrouble = 'key' | 'old'

/** Where the model servers are read and written: the UI server, or the demo's own memory. */
export interface ModelServerStore {
  load: () => Promise<ModelServers>
  add: (name: string, server: ServerSettings, key?: string) => Promise<KeyTrouble | undefined>
  change: (seen: ModelServer, server: ServerSettings, key?: string) => Promise<KeyTrouble | undefined>
  /** `agents` are those the page showed, as project/name: another one that uses it refuses this. */
  remove: (seen: ModelServer, agents: string[]) => Promise<KeyTrouble | undefined>
  /** Deletes the stored keys of that name which no server uses. */
  forget: (name: string) => Promise<void>
}

async function call<T>(path: string, body?: object): Promise<T> {
  const res = await signedFetch(`ui/model-servers${path}`, {
    method: body ? 'POST' : 'GET',
    headers: { Accept: 'application/json', ...(body ? { 'Content-Type': 'application/json' } : {}) },
    cache: 'no-store',
    body: body && JSON.stringify(body),
  })
  const answer = (await res.json().catch(() => undefined)) as (T & { message?: string }) | undefined
  if (res.ok && answer) return answer
  // The server's refusals are whole sentences of its own (step form).
  throw new SettingsError(res.status, answer?.message ?? `The server answered ${res.status}`, 'form')
}

const write = async (path: string, body: object) => (await call<{ trouble?: KeyTrouble }>(path, body)).trouble
const at = (name: string, act: string) => `/${encodeURIComponent(name)}/${act}`

export const LIVE_SERVERS: ModelServerStore = {
  load: () => call(''),
  add: (name, server, key) => write('', { name, ...server, key }),
  change: ({ name, version }, server, key) => write(at(name, 'change'), { version, ...server, key }),
  remove: ({ name, version }, agents) => write(at(name, 'remove'), { version, agents }),
  forget: async (name) => void (await write(at(name, 'forget'), {})),
}
