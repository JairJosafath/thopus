// Demo mode's data source: the fixtures, kept "alive" by moving the heartbeat of
// Active sessions forward every 30 seconds, as a real Session client would. One
// project: the webshop. The story source also takes the UI's three writes in
// memory, so the Problem box and its Pause button work without a cluster.

import {
  adoptionManifest,
  problemManifest,
  type AskedRepository,
  type ProblemOptions,
  type ProblemSettings,
  type ProblemWriter,
  type TemplateAnswer,
} from '../k8s/problems'
import type { Credentials, CredentialSecret } from '../k8s/credentials'
import type { ModelServer, ModelServers, ModelServerStore, ServerSettings } from '../k8s/modelServers'
import type { FactoryHealth } from '../k8s/health'
import type { Connection, FactoryData, Snapshot, Source, StoryData } from '../k8s/sources'
import {
  SettingsError,
  type ConnectAgain,
  type EntryKind,
  type RemovedKind,
  type HouseRulesChange,
  type NewProject,
  type OwnAI,
  type Removing,
  type SettingsRights,
  type SettingsKind,
  type SettingsWriter,
  type Work,
  type ReleaseChoice,
} from '../k8s/settings'
import { leftOf, usesOf } from '../../settings-uses.mjs'
import { releaseOf } from '../model/agentSettings'
import { compareText } from '../model/order'
import { REMOVING } from '../model/removing'
import { sourceTitle, type Tracker } from '../model/requestSources'
import type {
  AlertSource,
  AlertTool,
  Agent,
  AgentExternal,
  ApprovalRule,
  Chat,
  Condition,
  Crew,
  ExternalRole,
  K8sObject,
  Problem,
  ProblemContextChange,
  ProblemRelease,
  ProblemRequestSource,
  ProblemRequestsMode,
  Project,
  Unit,
  ReleaseCadence,
} from '../k8s/types'
import type { SourceAnswer } from '../model/requests'
import { demoFactory, demoHealth } from './factoryFixture'
import { DEMO_KEYS_SECRET, demoStory } from './fixture'
import { PROBLEM_LIMITS, isProblemName } from './limits'

const DEMO_CONNECTION: Connection = { phase: 'demo', loaded: true, troubles: [] }
const HEARTBEAT_MS = 30_000
/** How long the demo takes to set up a new project. */
export const DEMO_SETUP_MS = 6000
/** When the demo's person has used the code of their own AI. */
export const DEMO_CONNECT_MS = 45_000

class StaticSource<T> implements Source<T> {
  protected snapshot: Snapshot<T>
  protected readonly listeners = new Set<() => void>()

  constructor(data: T) {
    this.snapshot = { data, connection: DEMO_CONNECTION }
  }

  subscribe(listener: () => void): () => void {
    this.listeners.add(listener)
    return () => this.listeners.delete(listener)
  }

  getSnapshot(): Snapshot<T> {
    return this.snapshot
  }

  start(): void {}

  stop(): void {}
}

export class DemoStorySource extends StaticSource<StoryData> implements ProblemWriter {
  private timer?: ReturnType<typeof setInterval>

  constructor(now = Date.now()) {
    super(demoStory(now))
  }

  start(): void {
    if (this.timer) return
    this.timer = setInterval(() => this.heartbeat(), HEARTBEAT_MS)
  }

  stop(): void {
    clearInterval(this.timer)
    this.timer = undefined
  }

  /**
   * A new Problem shows up as Pending, as the API would answer before the operator
   * picks it up; one the CRD would refuse is refused with a message like the API server's.
   */
  async create(namespace: string, name: string, idea: string, options?: ProblemOptions): Promise<void> {
    const data = this.snapshot.data
    const invalid = (detail: string) => new Error(`Problem.factory.thopus.io "${name}" is invalid: ${detail}`)
    if (!isProblemName(name))
      throw invalid(
        `metadata.name: Invalid value: "${name}": a lowercase RFC 1123 subdomain must consist of lower case alphanumeric characters, '-' or '.'`,
      )
    if (data.problems.some((b) => b.metadata.name === name))
      throw new Error(`problems.factory.thopus.io "${name}" already exists`)
    const { idea: ideaLimit } = PROBLEM_LIMITS
    if (idea.length < ideaLimit.min)
      throw invalid(`spec.idea: Invalid value: "": should be at least ${ideaLimit.min} chars long`)
    if (idea.length > ideaLimit.max) throw invalid(`spec.idea: Too long: may not be more than ${ideaLimit.max} bytes`)
    checkParallel(options?.parallel, invalid)
    const problem = problemManifest(namespace, name, idea, options)
    problem.metadata = { ...problem.metadata, uid: `demo-${name}`, creationTimestamp: new Date().toISOString() }
    problem.status = { phase: 'Pending' }
    this.update({ ...data, problems: [...data.problems, problem] })
  }

  /** Makes an app from a repository; the demo has no Git host, so it waits for the file. */
  async adopt(namespace: string, name: string, asked: AskedRepository): Promise<void> {
    const data = this.snapshot.data
    if (data.problems.some((b) => b.metadata.name === name))
      throw new Error(`problems.factory.thopus.io "${name}" already exists`)
    const problem = adoptionManifest(namespace, name, asked)
    const at = new Date().toISOString()
    problem.metadata = { ...problem.metadata, uid: `demo-${name}`, creationTimestamp: at }
    problem.status = {
      phase: 'HandWritten',
      adoption: {
        repositoryURL: `https://gitea.example.com/${namespace}/${asked.repository}`,
        identity: `project: ${namespace}\nproblem: ${name}\nunit: ${asked.repository}\ntype: service\nscaffoldedFrom: []\n`,
      },
      conditions: [{ type: 'Adopted', status: 'False', reason: 'WaitingForFile', message: '', lastTransitionTime: at }],
    }
    this.update({ ...data, problems: [...data.problems, problem] })
  }

  async addPrompt(_namespace: string, name: string, prompt: string): Promise<void> {
    const data = this.snapshot.data
    const problem = data.problems.find((b) => b.metadata.name === name)
    if (!problem) throw new Error(`problems.factory.thopus.io "${name}" not found`)
    const invalid = (detail: string) => new Error(`Problem.factory.thopus.io "${name}" is invalid: ${detail}`)
    const prompts = problem.spec.prompts ?? []
    const at = `spec.prompts[${prompts.length}]`
    if (prompt.length < PROBLEM_LIMITS.prompt.min)
      throw invalid(`${at}: Invalid value: "": should be at least ${PROBLEM_LIMITS.prompt.min} chars long`)
    if (prompt.length > PROBLEM_LIMITS.prompt.max)
      throw invalid(`${at}: Too long: may not be more than ${PROBLEM_LIMITS.prompt.max} bytes`)
    if (prompts.length >= PROBLEM_LIMITS.prompts)
      throw invalid(
        `spec.prompts: Invalid value: a Problem lists at most ${PROBLEM_LIMITS.prompts} prompts: in the write that appends, drop the oldest prompts rounds have planned (status.promptsPlanned counts them) and raise promptsRetired by as many`,
      )
    const changed = { ...problem, spec: { ...problem.spec, prompts: [...prompts, prompt] } }
    this.update({ ...data, problems: data.problems.map((b) => (b === problem ? changed : b)) })
  }

  /**
   * Sets spec.paused and, as the operator would, the Paused condition; the
   * demo has no Task running. A resume unsets spec.pauseRuns too.
   */
  async setPaused(_namespace: string, name: string, paused: boolean): Promise<void> {
    this.pause(name, paused, paused ? undefined : false)
  }

  /** Sets spec.pauseRuns, and spec.paused when true, as the API would take them. */
  async setPauseRuns(_namespace: string, name: string, pauseRuns: boolean): Promise<void> {
    this.pause(name, pauseRuns ? true : undefined, pauseRuns)
  }

  /** Sets spec.paused and spec.pauseRuns where given, and the Paused condition as the operator would. */
  private pause(name: string, paused: boolean | undefined, pauseRuns: boolean | undefined) {
    const data = this.snapshot.data
    const problem = data.problems.find((b) => b.metadata.name === name)
    if (!problem) throw new Error(`problems.factory.thopus.io "${name}" not found`)
    const spec = { ...problem.spec }
    if (paused !== undefined) spec.paused = paused
    if (pauseRuns !== undefined) spec.pauseRuns = pauseRuns
    const condition: Condition = spec.paused
      ? { type: 'Paused', status: 'True', reason: 'Paused', message: 'Paused; nothing is running' }
      : { type: 'Paused', status: 'False', reason: 'Resumed', message: 'Not paused' }
    const conditions = [
      ...(problem.status?.conditions ?? []).filter((c) => c.type !== 'Paused'),
      { ...condition, lastTransitionTime: new Date().toISOString() },
    ]
    const changed = { ...problem, spec, status: { ...problem.status, conditions } }
    this.update({ ...data, problems: data.problems.map((b) => (b === problem ? changed : b)) })
  }

  /** Sets the settings given, refusing a parallel the CRD would; the demo has no operator to apply them. */
  async setSettings(_namespace: string, name: string, settings: ProblemSettings): Promise<void> {
    const data = this.snapshot.data
    const problem = data.problems.find((b) => b.metadata.name === name)
    if (!problem) throw new Error(`problems.factory.thopus.io "${name}" not found`)
    checkParallel(settings.parallel, (detail) => new Error(`Problem.factory.thopus.io "${name}" is invalid: ${detail}`))
    const spec = { ...problem.spec }
    if (settings.autopilot !== undefined) spec.autopilot = settings.autopilot
    if (settings.parallel !== undefined) spec.parallel = settings.parallel as number
    if (settings.dailyBudgetUSD !== undefined)
      spec.dailyBudgetUSD = (settings.dailyBudgetUSD as number | null) ?? undefined
    if (settings.releases !== undefined) spec.releases = settings.releases
    const changed = { ...problem, spec }
    this.update({ ...data, problems: data.problems.map((b) => (b === problem ? changed : b)) })
  }

  /** Sets the entry's accepted and declined, as the API would take the patch; the demo has no operator to act on them. */
  async addContextChange(_namespace: string, name: string, change: ProblemContextChange): Promise<void> {
    const data = this.snapshot.data
    const problem = data.problems.find((b) => b.metadata.name === name)
    if (!problem) throw new Error(`problems.factory.thopus.io "${name}" not found`)
    const contextChanges = [...(problem.spec.contextChanges ?? []), change]
    const changed = { ...problem, spec: { ...problem.spec, contextChanges } }
    this.update({ ...data, problems: data.problems.map((b) => (b === problem ? changed : b)) })
  }

  /** Sets the rules on the app; the demo has no operator to give them to its crews. */
  async setApproval(_namespace: string, name: string, _was: ApprovalRule[], rules: ApprovalRule[]): Promise<void> {
    const data = this.snapshot.data
    const problem = data.problems.find((b) => b.metadata.name === name)
    if (!problem) throw new Error(`problems.factory.thopus.io "${name}" not found`)
    const crewDefaults = { ...problem.spec.crewDefaults, approval: rules }
    const changed = { ...problem, spec: { ...problem.spec, crewDefaults } }
    this.update({ ...data, problems: data.problems.map((b) => (b === problem ? changed : b)) })
  }

  /** Names the planner; the demo has no operator to start the round again with it. */
  async setPlanner(_namespace: string, name: string, _was: string, planner: string): Promise<void> {
    const data = this.snapshot.data
    const problem = data.problems.find((b) => b.metadata.name === name)
    if (!problem) throw new Error(`problems.factory.thopus.io "${name}" not found`)
    const changed = {
      ...problem,
      spec: { ...problem.spec, agents: { ...problem.spec.agents, planner: { name: planner } } },
    }
    this.update({ ...data, problems: data.problems.map((b) => (b === problem ? changed : b)) })
  }

  /** Sets the limit, or takes it off; the demo has no operator to give it to its crews. */
  async setTaskBudget(_namespace: string, name: string, usd: number | string | null): Promise<void> {
    const data = this.snapshot.data
    const problem = data.problems.find((b) => b.metadata.name === name)
    if (!problem) throw new Error(`problems.factory.thopus.io "${name}" not found`)
    const crewDefaults = { ...problem.spec.crewDefaults, taskBudgetUSD: usd === null ? undefined : Number(usd) }
    const changed = { ...problem, spec: { ...problem.spec, crewDefaults } }
    this.update({ ...data, problems: data.problems.map((b) => (b === problem ? changed : b)) })
  }

  /** Sets when releases go out; the demo has no operator to give it to its crews. */
  async setCadence(
    _namespace: string,
    name: string,
    _was: ReleaseCadence | undefined,
    releaseCadence: ReleaseCadence,
  ): Promise<void> {
    const data = this.snapshot.data
    const problem = data.problems.find((b) => b.metadata.name === name)
    if (!problem) throw new Error(`problems.factory.thopus.io "${name}" not found`)
    const changed = { ...problem, spec: { ...problem.spec, releaseCadence } }
    this.update({ ...data, problems: data.problems.map((b) => (b === problem ? changed : b)) })
  }

  /** Sets the answer; the demo has no operator to install the template. */
  async answerTemplate(_namespace: string, name: string, digest: string, answer: TemplateAnswer): Promise<void> {
    const data = this.snapshot.data
    const problem = data.problems.find((b) => b.metadata.name === name)
    if (!problem) throw new Error(`problems.factory.thopus.io "${name}" not found`)
    const changed = { ...problem, spec: { ...problem.spec, templateAnswer: { digest, answer } } }
    this.update({ ...data, problems: data.problems.map((b) => (b === problem ? changed : b)) })
  }

  async answerSourceRequest(_namespace: string, name: string, answer: SourceAnswer): Promise<void> {
    const data = this.snapshot.data
    const problem = data.problems.find((b) => b.metadata.name === name)
    if (!problem) throw new Error(`problems.factory.thopus.io "${name}" not found`)
    const sources = problem.spec.requestSources ?? []
    if (sources[answer.index]?.name !== answer.entry.name) {
      throw new Error(`Problem.factory.thopus.io "${name}" changed since this page showed it, so nothing was saved`)
    }
    const entry = { ...sources[answer.index], accepted: answer.accepted, declined: answer.declined }
    if (!entry.accepted) delete entry.accepted
    if (!entry.declined) delete entry.declined
    const requestSources = sources.map((s, i) => (i === answer.index ? entry : s))
    const changed = { ...problem, spec: { ...problem.spec, requestSources } }
    this.update({ ...data, problems: data.problems.map((b) => (b === problem ? changed : b)) })
  }

  /** Changes where an app's requests come from (#994), as DemoSettings does in the factory's data. */
  setSources(name: string, next: (sources: ProblemRequestSource[]) => ProblemRequestSource[]): void {
    const { data } = this.snapshot
    this.update({ ...data, problems: data.problems.map((b) => (b.metadata.name === name ? withSources(b, next) : b)) })
  }

  setReleases(name: string, next: (releases: ProblemRelease[]) => ProblemRelease[]): void {
    const { data } = this.snapshot
    this.update({ ...data, problems: data.problems.map((b) => (b.metadata.name === name ? withReleases(b, next) : b)) })
  }

  /** Takes an app away with its parts; the demo has no Git host to end any access on. */
  removeApp(name: string): void {
    const { data } = this.snapshot
    this.update({
      ...data,
      problems: data.problems.filter((b) => b.metadata.name !== name),
      units: data.units.filter((u) => u.spec.problemRef?.name !== name),
    })
  }

  private update(data: StoryData): void {
    this.snapshot = { ...this.snapshot, data }
    for (const listener of this.listeners) listener()
  }

  private heartbeat(): void {
    const at = new Date().toISOString()
    const data = this.snapshot.data
    this.update({
      ...data,
      sessions: data.sessions.map((s) =>
        s.status?.phase === 'Active' ? { ...s, status: { ...s.status, lastHeartbeat: at } } : s,
      ),
    })
  }
}

export class DemoProjectsSource extends StaticSource<Project[]> {
  constructor(now = Date.now()) {
    super([demoStory(now).project].filter((p): p is Project => Boolean(p)))
  }
}

export class DemoFactorySource extends StaticSource<FactoryData> {
  constructor(now = Date.now()) {
    super(demoFactory(now))
  }

  /** Changes what the page shows; nothing is kept past the page. */
  change(next: (data: FactoryData) => FactoryData): void {
    this.snapshot = { ...this.snapshot, data: next(this.snapshot.data) }
    for (const listener of this.listeners) listener()
  }
}

export class DemoHealthSource extends StaticSource<FactoryHealth | undefined> {
  constructor(now = Date.now()) {
    super(demoHealth(now))
  }
}

/** The person the demo shows signed in. */
const DEMO_PERSON = 'ada@example.com'

/**
 * The demo's model keys, in memory: which one is set, when and by whom, as the
 * UI server answers. A key typed into the demo is forgotten at once.
 */
export class DemoKeyStore {
  private secret: CredentialSecret = {
    name: DEMO_KEYS_SECRET,
    exists: true,
    keys: [
      {
        key: 'CLAUDE_CODE_OAUTH_TOKEN',
        setAt: new Date(Date.now() - 26 * 3600 * 1000).toISOString(),
        setBy: DEMO_PERSON,
      },
    ],
  }

  load = async (): Promise<Credentials> => ({ namespace: 'thopus-system', secrets: [this.secret] })

  set = async (_secret: string, key: string): Promise<CredentialSecret> => {
    const others = this.secret.keys.filter((k) => k.key !== key)
    this.secret = { ...this.secret, keys: [...others, { key, setAt: new Date().toISOString(), setBy: DEMO_PERSON }] }
    return this.secret
  }
}

/** The model servers in the demo, in memory: a key is dropped where it arrives. */
export class DemoModelServers implements ModelServerStore {
  private turn = 0
  private servers: ModelServer[] = [
    {
      name: 'local',
      version: '0',
      url: 'http://ollama.models.svc:11434/v1',
      auth: 'none',
      price: { input: 0, output: 0 },
    },
    { name: 'webshop-openai', version: '0', url: 'https://api.openai.com/v1', auth: 'bearer', key: this.key() },
  ]

  private key() {
    return { setAt: new Date(Date.now() - 26 * 3600 * 1000).toISOString(), setBy: DEMO_PERSON }
  }

  load = async (): Promise<ModelServers> => ({
    servers: this.servers,
    old: [],
    takesKeys: true,
    install: { names: ['openai', 'gemini'], private: ['*.models.svc'] },
  })

  add = async (name: string, server: ServerSettings, key?: string) => {
    if (this.servers.some((s) => s.name === name))
      throw new SettingsError(409, 'There is one with that name already. Choose another name', 'form')
    return this.put(name, server, key)
  }

  change = async ({ name }: ModelServer, server: ServerSettings, key?: string) => this.put(name, server, key)

  remove = async ({ name }: ModelServer) => {
    this.servers = this.servers.filter((s) => s.name !== name)
    return undefined
  }

  forget = async () => {}

  private put(name: string, { price, ...server }: ServerSettings, key?: string) {
    const was = this.servers.find((s) => s.name === name)
    const kept = key ? { setAt: new Date().toISOString(), setBy: DEMO_PERSON } : was?.key
    this.servers = [
      ...this.servers.filter((s) => s !== was),
      {
        name,
        version: String(++this.turn),
        ...server,
        ...(price ? { price } : {}),
        ...(server.auth !== 'none' && kept ? { key: kept } : {}),
      },
    ].sort((a, b) => compareText(a.name, b.name))
    return undefined
  }
}

/** Throws as the API server would for a parallel out of the CRD's range; unset passes. */
function checkParallel(parallel: number | string | undefined, invalid: (detail: string) => Error): void {
  const { min, max } = PROBLEM_LIMITS.parallel
  if (
    parallel !== undefined &&
    !(typeof parallel === 'number' && Number.isInteger(parallel) && parallel >= min && parallel <= max)
  )
    throw invalid(
      `spec.parallel: Invalid value: ${JSON.stringify(parallel)}: should be a whole number from ${min} to ${max}`,
    )
}

/** An app with other request sources, not looked at since. */
function withSources(app: Problem, next: (sources: ProblemRequestSource[]) => ProblemRequestSource[]): Problem {
  const requestSources = next(app.spec.requestSources ?? [])
  return {
    ...app,
    metadata: { ...app.metadata, generation: (app.metadata.generation ?? 1) + 1 },
    spec: { ...app.spec, requestSources: requestSources.length ? requestSources : undefined },
  }
}

function withReleases(app: Problem, next: (releases: ProblemRelease[]) => ProblemRelease[]): Problem {
  const releases = next(app.spec.releases ?? [])
  return {
    ...app,
    metadata: { ...app.metadata, generation: (app.metadata.generation ?? 1) + 1 },
    spec: { ...app.spec, releases: releases.length ? releases : undefined },
  }
}

/** Each settings kind's list in the factory's data. */
const DEMO_LISTS = {
  'git-hosts': 'gitProviders',
  environments: 'deployTargets',
  chats: 'chats',
  agents: 'agents',
  'outside-agents': 'agents',
  alerts: 'alertSources',
} as const

/**
 * What Settings changes in the demo, in memory: an entry shows as it does on a cluster before the
 * operator has looked at it. A token is dropped where it arrives.
 */
export class DemoSettings implements SettingsWriter {
  constructor(
    private readonly factory: DemoFactorySource,
    private readonly story?: DemoStorySource,
  ) {}

  async rights(): Promise<SettingsRights> {
    const projects = this.factory.getSnapshot().data.projects.map((p) => p.metadata.namespace ?? p.metadata.name)
    return { projects, acts: projects, newProject: true }
  }

  async makeProject({ name, displayName, dailyBudgetUSD }: NewProject): Promise<void> {
    if ((await this.rights()).projects.includes(name))
      throw new SettingsError(409, `There is a project ${name} already. Choose another name`, 'form')
    const made: Project = {
      metadata: { name, namespace: name, uid: `demo-project-${name}`, generation: 1 },
      spec: { displayName, dailyBudgetUSD, starter: 'Default' },
    }
    this.factory.change((data) => ({ ...data, projects: [...data.projects, made] }))
    this.setUp(name)
  }

  async setProjectBudget(project: string, dailyBudgetUSD: number | null): Promise<void> {
    this.project(project, (p) => ({ ...p, spec: { ...p.spec, dailyBudgetUSD: dailyBudgetUSD ?? undefined } }))
  }

  async setHouseRules({ metadata: { namespace = '' } }: Project, { next }: HouseRulesChange): Promise<void> {
    const set = Object.fromEntries(Object.entries(next).map(([key, value]) => [key, value ?? undefined]))
    this.project(namespace, (p) => ({ ...p, spec: { ...p.spec, ...set } }))
  }

  async retryProject(project: string): Promise<void> {
    this.setUp(project)
  }

  /** What the operator does for a new project: at work first, and then there with the agents and the Git host of the first. */
  private setUp(name: string): void {
    const started = (status: 'True' | 'False', reason: string) =>
      this.project(name, (p) => ({
        ...p,
        status: { ...p.status, conditions: [{ type: 'Started', status, reason, message: '' }] },
      }))
    started('False', 'Starting')
    setTimeout(() => {
      this.factory.change((data) => {
        const first = data.projects[0]?.metadata.namespace
        const copy = <T extends K8sObject>(list: T[]): T[] => [
          ...list,
          ...list
            .filter((o) => o.metadata.namespace === first && !list.some((x) => x.metadata.namespace === name))
            .map((o) => ({ ...o, metadata: { ...o.metadata, namespace: name, uid: `${o.metadata.uid}-${name}` } })),
        ]
        return { ...data, agents: copy(data.agents), gitProviders: copy(data.gitProviders) }
      })
      started('True', 'Started')
    }, DEMO_SETUP_MS)
  }

  private project(name: string, next: (project: Project) => Project): void {
    this.factory.change((data) => ({
      ...data,
      projects: data.projects.map((p) => (p.metadata.namespace === name ? next(p) : p)),
    }))
  }

  async connect(project: string, kind: EntryKind, body: Record<string, unknown>): Promise<void> {
    const { name = 'chat', at, me, ...rest } = body
    delete rest.credential
    const spec: Record<string, unknown> =
      kind === 'outside-agents'
        ? { harness: 'external', external: { ...rest, delegateOf: DEMO_PERSON } }
        : kind === 'agents'
          ? { ...rest, credentialsSecretRef: { name: DEMO_KEYS_SECRET } }
          : { ...rest, ...(at as object), credentialsSecretRef: { name: 'ui-demo' } }
    const list = this.factory.getSnapshot().data[DEMO_LISTS[kind]] as K8sObject[]
    if (list.some((o) => o.metadata.namespace === project && o.metadata.name === name))
      throw new SettingsError(409, `${kind} "${String(name)}" already exists`, 'check')
    const made = {
      metadata: { name, namespace: project, uid: `demo-${kind}-${String(name)}`, generation: 1 },
      spec,
    } as K8sObject
    this.factory.change((data) => ({ ...data, [DEMO_LISTS[kind]]: [...data[DEMO_LISTS[kind]], made] }))
    if (typeof me === 'string') await this.setMe(project, String(name), me)
  }

  /** The demo drops the word where it arrives, as every token. */
  async connectAlerts(project: string, name: string, type: AlertTool): Promise<void> {
    const { alertSources } = this.factory.getSnapshot().data
    if (alertSources.some((s) => s.metadata.namespace === project && s.metadata.name === name))
      throw new SettingsError(409, `alertsources "${name}" already exists`, 'check')
    const made: AlertSource = {
      metadata: { name, namespace: project, uid: `demo-alerts-${name}`, generation: 1 },
      spec: { type, secretRef: { name: 'ui-demo' } },
    }
    this.factory.change((d) => ({ ...d, alertSources: [...d.alertSources, made] }))
  }

  async replaceAlertsWord({ metadata: { namespace = '', name } }: AlertSource): Promise<void> {
    this.edit(namespace, 'alerts', name, (spec) => spec)
  }

  /** A person's own AI, with what the operator and then the person's machine do, a moment later each. */
  async connectAI(project: string, { name, account, roles, code }: OwnAI): Promise<string | undefined> {
    await this.connect(project, 'outside-agents', { name, account, roles })
    return this.takeUp(project, name, account, Boolean(code))
  }

  async connectAgain({ seen, code, account }: ConnectAgain): Promise<string | undefined> {
    const { namespace = '', name } = seen.metadata
    return this.takeUp(namespace, name, account ?? seen.spec.external?.account ?? '', Boolean(code))
  }

  async stopAI({ metadata: { namespace = '', name } }: Agent): Promise<void> {
    this.outside(namespace, name, { stopped: true })
    this.says(namespace, name, 'Stopped', { accountMade: true })
  }

  private takeUp(project: string, name: string, account: string, coded: boolean): string | undefined {
    const codeSecret = coded ? `ui-demo${Date.now().toString(36)}` : undefined
    this.outside(project, name, {
      ...{ account, stopped: undefined },
      codeSecretRef: codeSecret ? { name: codeSecret } : undefined,
    })
    const still = () =>
      this.factory.getSnapshot().data.agents.some((a) => {
        const { stopped, codeSecretRef } = a.spec.external ?? {}
        return (
          a.metadata.namespace === project && a.metadata.name === name && !stopped && codeSecretRef?.name === codeSecret
        )
      })
    const later = (ms: number, reason: string, external: () => object) =>
      setTimeout(() => still() && this.says(project, name, reason, external()), ms)
    if (!coded) later(DEMO_SETUP_MS, 'WaitingForSign', () => ({ account }))
    else {
      const made = { account, accountMade: true, codeSecret }
      later(DEMO_SETUP_MS, 'WaitingForCode', () => ({
        ...made,
        codeExpiresAt: new Date(Date.now() + 60 * 60_000).toISOString(),
      }))
      later(DEMO_CONNECT_MS, 'Connected', () => ({ ...made, connectedAt: new Date().toISOString() }))
    }
    return codeSecret
  }

  private outside(project: string, name: string, next: Partial<AgentExternal>): void {
    this.edit(project, 'outside-agents', name, (spec) => ({
      ...spec,
      external: { ...(spec.external as object), ...next },
    }))
  }

  /** The operator's word on a connection, about the agent as it is now. */
  private says(project: string, name: string, reason: string, external: object): void {
    this.factory.change((data) => ({
      ...data,
      agents: data.agents.map((a) => {
        if (a.metadata.namespace !== project || a.metadata.name !== name) return a
        const condition: Condition = {
          type: 'Connected',
          status: reason === 'Connected' ? 'True' : 'False',
          reason,
          observedGeneration: a.metadata.generation,
        }
        return { ...a, status: { ...a.status, external, conditions: [condition] } }
      }),
    }))
  }

  async remove(kind: RemovedKind, { metadata: { namespace, name } }: K8sObject): Promise<void> {
    const { data } = this.factory.getSnapshot()
    if (usesOf(kind === 'outside-agents' ? 'agents' : kind, namespace, name, data).length)
      throw new SettingsError(409, `Nothing was removed: ${name} is still used`, 'form')
    const list = DEMO_LISTS[kind]
    const stays = (o: K8sObject) => o.metadata.namespace !== namespace || o.metadata.name !== name
    this.factory.change((d) => ({ ...d, [list]: (d[list] as K8sObject[]).filter(stays) }))
  }

  async removeApp({ metadata: { namespace, name } }: Problem): Promise<void> {
    this.story?.removeApp(name)
    this.dropApps((app) => app.metadata.namespace === namespace && app.metadata.name === name)
  }

  async connectRequests(app: Problem, tracker: Tracker, at: Record<string, string>): Promise<void> {
    const short = tracker === 'jira' ? at.project : at.team
    const made = {
      name: `${tracker}-${short}`.toLowerCase().replaceAll('_', '-'),
      [tracker]: at,
      credentialsSecretRef: { name: 'ui-demo' },
      mode: 'Ask',
    } as ProblemRequestSource
    if (app.spec.requestSources?.some((s) => sourceTitle(s).toLowerCase() === sourceTitle(made).toLowerCase()))
      throw new SettingsError(409, `This app takes requests from ${short} already`, 'form')
    this.sources(app, (sources) => [...sources, made])
  }

  /** The demo drops the key where it arrives, as every token. */
  async replaceRequestsKey(app: Problem): Promise<void> {
    this.sources(app, (sources) => sources)
  }

  async setRequestsMode(app: Problem, { name }: ProblemRequestSource, mode: ProblemRequestsMode): Promise<void> {
    this.sources(app, (sources) => sources.map((s) => (s.name === name ? { ...s, mode } : s)))
  }

  async stopRequests(app: Problem, { name }: ProblemRequestSource): Promise<void> {
    this.sources(app, (sources) => sources.filter((s) => s.name !== name))
  }

  async publishReleases(app: Problem, { repository, ...to }: ReleaseChoice): Promise<void> {
    const [owner, name, ...rest] = repository.split('/')
    if (!owner || !name || rest.length)
      throw new SettingsError(422, 'The repository is its owner and name on GitHub, owner/name', 'form')
    this.releases(app, (releases) => [
      ...releases,
      { ...to, github: { repository, tokenSecretRef: { name: 'ui-demo' } } },
    ])
  }

  /** The demo drops the token where it arrives, as every token. */
  async replaceReleaseToken(app: Problem): Promise<void> {
    this.releases(app, (releases) => releases)
  }

  async stopReleases(app: Problem, { unit }: ProblemRelease): Promise<void> {
    this.releases(app, (releases) => releases.filter((r) => r.unit !== unit))
  }

  private releases(app: Problem, next: (releases: ProblemRelease[]) => ProblemRelease[]): void {
    const { namespace, name } = app.metadata
    this.story?.setReleases(name, next)
    this.factory.change((d) => ({
      ...d,
      problems: d.problems.map((b) =>
        b.metadata.namespace === namespace && b.metadata.name === name ? withReleases(b, next) : b,
      ),
    }))
  }

  private sources(
    { metadata: { namespace, name } }: Problem,
    next: (sources: ProblemRequestSource[]) => ProblemRequestSource[],
  ): void {
    this.story?.setSources(name, next)
    this.factory.change((d) => ({
      ...d,
      problems: d.problems.map((b) =>
        b.metadata.namespace === namespace && b.metadata.name === name ? withSources(b, next) : b,
      ),
    }))
  }

  private dropApps(goes: (app: Problem) => boolean): void {
    this.factory.change((d) => {
      const apps = d.problems.filter(goes)
      const its = (u: Unit) =>
        apps.some((a) => a.metadata.namespace === u.metadata.namespace && a.metadata.name === u.spec.problemRef?.name)
      return {
        ...d,
        problems: d.problems.filter((app) => !goes(app)),
        units: d.units.filter((u) => !its(u)),
      }
    })
  }

  async removeProject(project: Project): Promise<Removing> {
    this.mark(project, new Date().toISOString())
    return this.goOnRemoving(project)
  }

  /** One step a call, as on a cluster: the apps, then the project with all the rest. */
  async goOnRemoving({ metadata: { namespace } }: Project): Promise<Removing> {
    const here = (o: K8sObject) => o.metadata.namespace === namespace
    const left = this.factory.getSnapshot().data.problems.filter(here)
    if (left.length) {
      this.dropApps(here)
      return { state: 'waiting', left: left.map((app) => leftOf('app', app)) }
    }
    this.factory.change((d) => {
      const lists = Object.entries(d).map(([key, list]) => [key, (list as K8sObject[]).filter((o) => !here(o))])
      return Object.fromEntries(lists) as FactoryData
    })
    return { state: 'gone', left: [] }
  }

  async keepProject(project: Project): Promise<void> {
    this.mark(project, undefined)
  }

  private mark({ metadata: { namespace = '' } }: Project, since: string | undefined): void {
    this.project(namespace, (p) => {
      const annotations = { ...p.metadata.annotations }
      if (since) annotations[REMOVING] = since
      else delete annotations[REMOVING]
      return { ...p, metadata: { ...p.metadata, annotations } }
    })
  }

  async replaceToken(project: string, kind: SettingsKind, name: string): Promise<void> {
    this.edit(project, kind, name, (spec) => spec)
  }

  async changeAddress(project: string, kind: SettingsKind, name: string, to: object): Promise<void> {
    this.edit(project, kind, name, (spec) => ({ ...spec, url: undefined, homeserver: undefined, ...to }))
  }

  async change(project: string, kind: EntryKind, name: string, fields: Record<string, unknown>): Promise<void> {
    if (kind === 'outside-agents' || kind === 'agents') {
      const given = Object.entries(fields).filter(([key]) => key !== 'version')
      const next = Object.fromEntries(given.map(([key, value]) => [key, value ?? undefined]))
      return this.edit(project, kind, name, (spec) =>
        kind === 'agents' ? { ...spec, ...next } : { ...spec, external: { ...(spec.external as object), ...next } },
      )
    }
    const { approval, ...rest } = fields
    this.edit(project, kind, name, (spec) => ({
      ...spec,
      ...rest,
      ...(approval ? { approval: approval === 'Default' ? undefined : approval } : {}),
    }))
  }

  async setMe(project: string, chat: string, id?: string): Promise<void> {
    this.edit(project, 'chats', chat, (spec) => {
      const slack = spec.host === 'slack'
      const people = ((slack ? (spec.slack as Chat['spec']['slack'])?.people : spec.people) ?? []) as { user: string }[]
      const others = people.filter((p) => p.user !== DEMO_PERSON)
      const next = id ? [...others, { [slack ? 'slackID' : 'matrixID']: id, user: DEMO_PERSON }] : others
      return slack ? { ...spec, slack: { people: next } } : { ...spec, people: next }
    })
  }

  async backToRelease(project: string, name: string, _version: string, fields: string[]): Promise<void> {
    const agent = this.factory.getSnapshot().data.agents.find((a) => a.metadata.name === name)
    const release = (agent && releaseOf(agent)) as Record<string, unknown> | undefined
    const all = fields.includes('harness') ? ['harness', 'model', 'upstream', 'approach', ...fields] : fields
    this.edit(project, 'agents', name, (spec) => ({
      ...spec,
      ...Object.fromEntries(all.map((f) => [f, release?.[f]])),
    }))
  }

  async giveWork(project: string, agent: string, { crew, job, label }: Work): Promise<void> {
    this.crews(project, (c) => {
      if (c.metadata.name !== crew) return c.spec
      if (job !== 'implementer' || !label) return { ...c.spec, [job]: { name: agent } }
      const others = (c.spec.routes ?? []).filter((r) => r.label !== label)
      return { ...c.spec, routes: [...others, { label, implementer: { name: agent } }] }
    })
  }

  async stopWork(project: string, agent: string, instead: Partial<Record<ExternalRole, string>>): Promise<void> {
    this.crews(project, ({ spec }) => {
      const other = (job: ExternalRole) =>
        spec[job]?.name !== agent ? spec[job] : instead[job] ? { name: instead[job] } : undefined
      return {
        ...spec,
        implementer: other('implementer') ?? spec.implementer,
        specWriter: other('specWriter'),
        triager: other('triager'),
        routes: spec.routes?.filter((r) => r.implementer?.name !== agent),
      }
    })
  }

  private crews(project: string, next: (crew: Crew) => Crew['spec']): void {
    this.factory.change((data) => ({
      ...data,
      crews: data.crews.map((c) => (c.metadata.namespace === project ? { ...c, spec: next(c) } : c)),
    }))
  }

  private edit(
    project: string,
    kind: RemovedKind,
    name: string,
    next: (spec: Record<string, unknown>) => Record<string, unknown>,
  ): void {
    const move = (o: K8sObject) => {
      if (o.metadata.namespace !== project || o.metadata.name !== name) return o
      const { spec, status } = o as K8sObject & { spec: Record<string, unknown>; status?: { conditions?: Condition[] } }
      const generation = (o.metadata.generation ?? 1) + 1
      return {
        ...o,
        metadata: { ...o.metadata, generation },
        spec: next(spec),
        // What was checked is the entry before this change.
        status: status && {
          ...status,
          conditions: status.conditions?.map((c) => ({ ...c, observedGeneration: c.observedGeneration ?? 1 })),
        },
      }
    }
    this.factory.change((data) => ({ ...data, [DEMO_LISTS[kind]]: (data[DEMO_LISTS[kind]] as K8sObject[]).map(move) }))
  }
}
