// Demo mode's data source: the fixtures, kept "alive" by moving the heartbeat of
// Active sessions forward every 30 seconds, as a real Session client would. One
// project: the webshop. The story source also takes the UI's three writes in
// memory, so the Problem box and its Pause button work without a cluster.

import {
  problemManifest,
  type ProblemOptions,
  type ProblemSettings,
  type ProblemWriter,
  type TemplateAnswer,
} from '../k8s/problems'
import type { Credentials, CredentialSecret } from '../k8s/credentials'
import type { FactoryHealth } from '../k8s/health'
import type { Connection, FactoryData, Snapshot, Source, StoryData } from '../k8s/sources'
import { SettingsError, type SettingsKind, type SettingsWriter } from '../k8s/settings'
import type { Chat, Condition, K8sObject, ProblemContextChange, Project } from '../k8s/types'
import type { SourceAnswer } from '../model/requests'
import { demoFactory, demoHealth } from './factoryFixture'
import { DEMO_KEYS_SECRET, demoStory } from './fixture'
import { PROBLEM_LIMITS, isProblemName } from './limits'

const DEMO_CONNECTION: Connection = { phase: 'demo', loaded: true, troubles: [] }
const HEARTBEAT_MS = 30_000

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

/** Each settings kind's list in the factory's data. */
const DEMO_LISTS = { 'git-hosts': 'gitProviders', environments: 'deployTargets', chats: 'chats' } as const

/**
 * What Settings changes in the demo, in memory: an entry shows as it does on a cluster before the
 * operator has looked at it. A token is dropped where it arrives.
 */
export class DemoSettings implements SettingsWriter {
  constructor(private readonly factory: DemoFactorySource) {}

  async projects(): Promise<string[]> {
    return this.factory.getSnapshot().data.projects.map((p) => p.metadata.namespace ?? p.metadata.name)
  }

  async connect(project: string, kind: SettingsKind, body: Record<string, unknown>): Promise<void> {
    const { name = 'chat', at, me, ...rest } = body
    delete rest.credential
    const spec: Record<string, unknown> = { ...rest, ...(at as object), credentialsSecretRef: { name: 'ui-demo' } }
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

  async replaceToken(project: string, kind: SettingsKind, name: string): Promise<void> {
    this.edit(project, kind, name, (spec) => spec)
  }

  async changeAddress(project: string, kind: SettingsKind, name: string, to: object): Promise<void> {
    this.edit(project, kind, name, (spec) => ({ ...spec, url: undefined, homeserver: undefined, ...to }))
  }

  async change(project: string, kind: SettingsKind, name: string, fields: Record<string, unknown>): Promise<void> {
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

  private edit(
    project: string,
    kind: SettingsKind,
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
