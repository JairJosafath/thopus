// What Settings writes (ui/settings.mjs, #940): which projects the person signed in may change and
// whether they may make one (#945), and the writes. A token goes out in the body of one request;
// no answer holds it.

import { signedFetch } from './account'
import type { Left } from '../../settings-uses.mjs'
import { seenOf, type Tracker } from '../model/requestSources'
import type {
  AlertSource,
  AlertTool,
  Agent,
  AgentExternal,
  ExternalRole,
  K8sObject,
  Layout,
  License,
  Problem,
  ProblemRelease,
  ProblemRequestSource,
  ProblemRequestsMode,
  Project,
} from './types'
import { ApiError } from './watch'

export type SettingsKind = 'git-hosts' | 'environments' | 'chats'
/** What is made and changed without a token: those three, agents thopus runs, and a person's own outside (#942). */
export type EntryKind = SettingsKind | 'agents' | 'outside-agents'
/** What is removed as an entry: those, and a tool whose alerts come in (#994), which is connected with a word of its own. */
export type RemovedKind = EntryKind | 'alerts'

/**
 * Where a write stopped: before anything was sent on (form, read, check), at one of its three steps, or at a
 * crew. A new project's are its place, thopus letting the person into it, and the project itself; `remove` is
 * the one step of a removal.
 */
export type SettingsStep =
  'form' | 'read' | 'check' | 'note' | 'token' | 'entry' | 'crew' | 'place' | 'opened' | 'project' | 'remove'

const STEPS: readonly string[] = [
  'form',
  'read',
  'check',
  'note',
  'token',
  'entry',
  'crew',
  'place',
  'opened',
  'project',
  'remove',
] satisfies SettingsStep[]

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

/** A person's own AI (#962): with a code thopus makes its account, without one the account is theirs. */
export interface OwnAI {
  name: string
  account: string
  roles: AgentExternal['roles']
  code?: string
}

/** Connecting it again: `seen` is the agent as the page showed it, and one connected otherwise since is refused. */
export interface ConnectAgain {
  seen: Agent
  code?: string
  account?: string
}

/**
 * What the person signed in may do: the projects whose settings they may change, those whose apps they may act on,
 * and whether they may make one.
 */
export interface SettingsRights {
  projects: string[]
  acts: string[]
  newProject: boolean
}

export interface NewProject {
  name: string
  displayName?: string
  dailyBudgetUSD?: number
}

/** The house rules of a project (#994), each as the page shows it: null is unset. */
export interface HouseRules {
  /** How code is written here, a sentence each. */
  preferences: string[] | null
  license: License | null
  layout: Layout | null
  templateDrafts: 'On' | 'Off' | null
}

/** Only the rules a person changed: as the page showed them, and as they are to be. */
export interface HouseRulesChange {
  seen: Partial<HouseRules>
  next: Partial<HouseRules>
}

/**
 * How far the removal of a project is: `waiting` for what is `left`; `closing`, with the project itself on its
 * way; or `gone`.
 */
export interface Removing {
  state: 'waiting' | 'closing' | 'gone'
  left: Left[]
}

/** Where a part's releases go, as a person chose it (#1046): an entry of the app without its token. */
export type ReleaseChoice = Omit<ProblemRelease, 'github'> & { repository: string }

/** Where the settings are written: the UI server, or the demo's own memory. */
export interface SettingsWriter {
  rights: () => Promise<SettingsRights>
  /** Resolves once the project is there; thopus sets it up after that. */
  makeProject: (project: NewProject) => Promise<void>
  /** What all its apps may cost a day; null is no limit. */
  setProjectBudget: (project: string, dailyBudgetUSD: number | null) => Promise<void>
  /** Changes house rules of the project the page showed: one that somebody changed since is refused. */
  setHouseRules: (project: Project, change: HouseRulesChange) => Promise<void>
  /** Sets it up again, after that failed. */
  retryProject: (project: string) => Promise<void>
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
  /** Both resolve to the name of the code's Secret, never the code: undefined where there was none. */
  connectAI: (project: string, ai: OwnAI) => Promise<string | undefined>
  connectAgain: (again: ConnectAgain) => Promise<string | undefined>
  /** Ends an outside agent's connection, whoever it acts for. */
  stopAI: (agent: Agent) => Promise<void>
  /** Removes the entry the page showed, for good: one that changed since, or that something uses, is refused. */
  remove: (kind: RemovedKind, entry: K8sObject) => Promise<void>
  /** Takes alerts from a tool. `word` is the one the page made, or the client secret Sentry did; no answer holds it. */
  connectAlerts: (project: string, name: string, type: AlertTool, word: string) => Promise<void>
  /** A new word for the one the page showed: one that somebody changed since keeps theirs, and refuses this. */
  replaceAlertsWord: (source: AlertSource, word: string) => Promise<void>
  /** Removes an app with its parts, for good. `typed` is the name as the person typed it. */
  removeApp: (app: Problem, typed: string) => Promise<void>
  /** Makes a team or a project, and a label, a source of the app's requests; each of them waits for a person at first. */
  connectRequests: (app: Problem, tracker: Tracker, at: Record<string, string>, key: Credential) => Promise<void>
  /** `source` is the one the page showed, here and below: one that reads elsewhere by now is refused. */
  replaceRequestsKey: (app: Problem, source: ProblemRequestSource, key: Credential) => Promise<void>
  setRequestsMode: (app: Problem, source: ProblemRequestSource, mode: ProblemRequestsMode) => Promise<void>
  stopRequests: (app: Problem, source: ProblemRequestSource) => Promise<void>
  /** Publishes a part's releases on GitHub, with a token for that repository. */
  publishReleases: (app: Problem, to: ReleaseChoice, token: string) => Promise<void>
  /** `release` is the one the page showed, here and below: one that goes elsewhere by now is refused. */
  replaceReleaseToken: (app: Problem, release: ProblemRelease, token: string) => Promise<void>
  /** Takes it from the part's crew, then from the app: a second try finishes one cut short. */
  stopReleases: (app: Problem, release: ProblemRelease) => Promise<void>
  /** Begins to remove a project with `apps`, those the page showed; another one there refuses it. */
  removeProject: (project: Project, typed: string, apps: Problem[]) => Promise<Removing>
  /** The next step of a removal that began, here or on another page. */
  goOnRemoving: (project: Project) => Promise<Removing>
  /** Ends a removal that began: what is gone stays gone. */
  keepProject: (project: Project) => Promise<void>
}

async function send(method: string, path: string, body?: object, fetchImpl: typeof fetch = signedFetch) {
  const res = await fetchImpl(`ui/settings${path}`, {
    method,
    headers: { Accept: 'application/json', ...(body ? { 'Content-Type': 'application/json' } : {}) },
    cache: 'no-store',
    body: body && JSON.stringify(body),
  })
  const answer = (await res.json().catch(() => undefined)) as
    | {
        message?: string
        details?: { step?: string; done?: string[] }
        projects?: string[]
        acts?: string[]
        newProject?: boolean
        state?: Removing['state']
        left?: Left[]
        codeSecret?: string
      }
    | undefined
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

const place = ({ metadata: { namespace, name } }: Project) => namespace ?? name
const removing = (answer: Awaited<ReturnType<typeof send>>): Removing => ({
  state: answer?.state ?? 'waiting',
  left: answer?.left ?? [],
})

/** A write on the app the page showed: its request sources (ui/settings-requests.mjs) or releases (settings-releases.mjs). */
const onApp = async ({ metadata: { namespace = '', name, uid } }: Problem, verb: string, body: object) =>
  void (await send('POST', at(namespace, 'apps', name, verb), { uid, ...body }))
/** A word by the name the server takes it under (ui/settings-alerts.mjs). */
const wordOf = (type: AlertTool, word: string): Credential => (type === 'sentry' ? { secret: word } : { token: word })
const published = ({ unit, github }: ProblemRelease) => ({ unit, seen: github.repository })
const shown = (source: ProblemRequestSource) => ({ name: source.name, seen: seenOf(source) })

export const LIVE_SETTINGS: SettingsWriter = {
  rights: async () => {
    const answer = await send('GET', '')
    return { projects: answer?.projects ?? [], acts: answer?.acts ?? [], newProject: answer?.newProject === true }
  },
  makeProject: async (project) => void (await send('POST', '', project)),
  setProjectBudget: async (project, dailyBudgetUSD) => void (await send('PATCH', at(project), { dailyBudgetUSD })),
  setHouseRules: async (project, change) =>
    void (await send('POST', at(place(project), 'house-rules'), { uid: project.metadata.uid, ...change })),
  retryProject: async (project) => void (await send('POST', at(project, 'retry'), {})),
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
  connectAI: async (project, ai) => (await send('POST', at(project, 'own-ai'), ai))?.codeSecret,
  connectAgain: async ({ seen: { metadata, spec }, ...given }) => {
    const { account, codeSecretRef, stopped = false } = spec.external ?? {}
    const seen = { uid: metadata.uid, account, code: codeSecretRef?.name ?? null, stopped }
    return (await send('POST', at(metadata.namespace ?? '', 'own-ai', metadata.name, 'again'), { seen, ...given }))
      ?.codeSecret
  },
  stopAI: async ({ metadata: { namespace = '', name } }) =>
    void (await send('POST', at(namespace, 'own-ai', name, 'end'), {})),
  remove: async (kind, { metadata: { namespace = '', name, uid, generation } }) =>
    void (await send('POST', at(namespace, kind, name, 'remove'), { uid, generation })),
  connectAlerts: async (project, name, type, word) =>
    void (await send('POST', at(project, 'alerts'), { name, type, credential: wordOf(type, word) })),
  replaceAlertsWord: async ({ metadata: { namespace = '', name, uid, generation }, spec: { type } }, word) =>
    void (await send('POST', at(namespace, 'alerts', name, 'word'), {
      uid,
      generation,
      credential: wordOf(type, word),
    })),
  removeApp: async ({ metadata: { namespace = '', name, uid } }, typed) =>
    void (await send('POST', at(namespace, 'apps', name, 'remove'), { uid, name: typed })),
  connectRequests: (app, tracker, place, credential) => onApp(app, 'requests', { [tracker]: place, credential }),
  replaceRequestsKey: (app, source, credential) => onApp(app, 'requests-key', { ...shown(source), credential }),
  setRequestsMode: (app, source, mode) =>
    onApp(app, 'requests-mode', { ...shown(source), was: source.mode ?? 'Ask', mode }),
  stopRequests: (app, source) => onApp(app, 'requests-stop', shown(source)),
  publishReleases: (app, to, token) => onApp(app, 'releases', { ...to, credential: { token } }),
  replaceReleaseToken: (app, release, token) =>
    onApp(app, 'releases-token', { ...published(release), credential: { token } }),
  stopReleases: (app, release) => onApp(app, 'releases-stop', published(release)),
  removeProject: async (project, typed, apps) =>
    removing(
      await send('POST', at(place(project), 'remove'), {
        uid: project.metadata.uid,
        name: typed,
        apps: apps.map((a) => a.metadata.uid),
      }),
    ),
  goOnRemoving: async (project) =>
    removing(await send('POST', at(place(project), 'go-on'), { uid: project.metadata.uid })),
  keepProject: async (project) => void (await send('POST', at(place(project), 'keep'), { uid: project.metadata.uid })),
}
