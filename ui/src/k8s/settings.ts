// The Git hosts, environments and chats that Settings writes (ui/settings.mjs, #940): which
// projects the person signed in may change, and the five writes. A token goes out in
// the body of one request; no answer holds it.

import { signedFetch } from './account'
import type { ExternalRole } from './types'
import { ApiError } from './watch'

export type SettingsKind = 'git-hosts' | 'environments' | 'chats'
/** What is made and changed without a token: those three, agents thopus runs, and a person's own outside (#942). */
export type EntryKind = SettingsKind | 'agents' | 'outside-agents'

/** Where a write stopped: before anything was sent on (form, read, check), at one of its three steps, or at a crew. */
export type SettingsStep = 'form' | 'read' | 'check' | 'note' | 'token' | 'entry' | 'crew'

const STEPS: readonly string[] = ['form', 'read', 'check', 'note', 'token', 'entry', 'crew'] satisfies SettingsStep[]

/** A refused write, with the step it stopped at when the server said. */
export class SettingsError extends ApiError {
  readonly step?: SettingsStep
  /** The crews that were changed before it stopped. */
  readonly done: string[]
  constructor(code: number, message: string, step?: SettingsStep, done: string[] = []) {
    super(code, message)
    this.name = 'SettingsError'
    this.step = step
    this.done = done
  }
}

/** What a token's form sends, by the names the server takes. */
export type Credential = Record<string, string>

/** A job of a crew: building the issues with a label, or another job whole, from whoever has it. */
export interface Work {
  crew: string
  job: ExternalRole
  label?: string
  replaces?: string
}

/** Where the settings are written: the UI server, or the demo's own memory. */
export interface SettingsWriter {
  /** The projects whose settings the person signed in may change. */
  projects: () => Promise<string[]>
  connect: (project: string, kind: EntryKind, body: Record<string, unknown>) => Promise<void>
  /** `seen` is the address the page showed: the token is stored for that one or not at all. */
  replaceToken: (project: string, kind: SettingsKind, name: string, seen: object, token: Credential) => Promise<void>
  changeAddress: (project: string, kind: SettingsKind, name: string, to: object, token: Credential) => Promise<void>
  change: (project: string, kind: EntryKind, name: string, fields: Record<string, unknown>) => Promise<void>
  /** The person's own entry among a chat's people; without an ID it is taken out. */
  setMe: (project: string, chat: string, id?: string) => Promise<void>
  /** `version` is the one the page showed: an agent that changed since is refused. */
  backToRelease: (project: string, agent: string, version: string, fields: string[]) => Promise<void>
  /** Gives an outside agent of the person's a job of a crew. */
  giveWork: (project: string, agent: string, work: Work) => Promise<void>
  /** Takes it off every crew of the project; `instead` says who does a job that a crew can't go without. */
  stopWork: (project: string, agent: string, instead: Partial<Record<ExternalRole, string>>) => Promise<void>
}

async function send(method: string, path: string, body?: object, fetchImpl: typeof fetch = signedFetch) {
  const res = await fetchImpl(`ui/settings${path}`, {
    method,
    headers: { Accept: 'application/json', ...(body ? { 'Content-Type': 'application/json' } : {}) },
    cache: 'no-store',
    body: body && JSON.stringify(body),
  })
  const answer = (await res.json().catch(() => undefined)) as
    { message?: string; details?: { step?: string; done?: string[] }; projects?: string[] } | undefined
  if (res.ok) return answer
  const step = answer?.details?.step
  throw new SettingsError(
    res.status,
    answer?.message ?? `The server answered ${res.status}`,
    step && STEPS.includes(step) ? (step as SettingsStep) : undefined,
    answer?.details?.done,
  )
}

const at = (...parts: string[]) => parts.map((p) => `/${encodeURIComponent(p)}`).join('')

export const LIVE_SETTINGS: SettingsWriter = {
  projects: async () => (await send('GET', ''))?.projects ?? [],
  connect: async (project, kind, body) => void (await send('POST', at(project, kind), body)),
  replaceToken: async (project, kind, name, seen, credential) =>
    void (await send('POST', at(project, kind, name, 'token'), { seen, credential })),
  changeAddress: async (project, kind, name, to, credential) =>
    void (await send('POST', at(project, kind, name, 'address'), { to, credential })),
  change: async (project, kind, name, fields) => void (await send('PATCH', at(project, kind, name), fields)),
  setMe: async (project, chat, id) => void (await send('POST', at(project, 'chats', chat, 'me'), id ? { id } : {})),
  backToRelease: async (project, agent, version, fields) =>
    void (await send('POST', at(project, 'agents', agent, 'release'), { version, fields })),
  giveWork: async (project, agent, work) =>
    void (await send('POST', at(project, 'outside-agents', agent, 'work'), work)),
  stopWork: async (project, agent, instead) =>
    void (await send('POST', at(project, 'outside-agents', agent, 'stop'), { instead })),
}
