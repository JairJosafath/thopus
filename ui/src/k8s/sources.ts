// Sources of story data for the React app. A live source watches the cluster
// through the /k8s proxy; the demo source (src/demo) serves a fixture. Both have
// the same shape, so the views never know the difference.

import {
  RESOURCES,
  resourcePath,
  type Agent,
  type Benchmark,
  type Problem,
  type Bundle,
  type Chat,
  type Domain,
  type CatalogEntry,
  type Connector,
  type Unit,
  type Crew,
  type DeployTarget,
  type GitProvider,
  type K8sObject,
  type Project,
  type AlertSource,
  type Scorer,
  type Session,
  type Standard,
  type Task,
  type TestEnvironment,
} from './types'
import type { WatchMux } from './mux'
import { ApiError, ResourceWatcher, type WatchState } from './watch'

/** Everything the views need about one project (one namespace). */
export interface StoryData {
  namespace: string
  project?: Project
  /** What people want solved; each owns its Units. */
  problems: Problem[]
  units: Unit[]
  sessions: Session[]
  /** Catalog entries, used only for display names. Optional: may stay empty. */
  frameworks: CatalogEntry[]
  connectors: Connector[]
  /** The rest of the catalog and the Git hosts, for their pages. Optional: may stay empty. */
  standards: Standard[]
  computes: CatalogEntry[]
  deployments: CatalogEntry[]
  /** The entries teams picked together; a Unit names one instead of the four. Optional: may stay empty. */
  bundles: Bundle[]
  /** What the Problems are about, rendered into their Units at the scaffold. Optional: may stay empty. */
  domains: Domain[]
  gitProviders: GitProvider[]
  /** Where Units ship to, for their pages and the Unit's deploys. Optional: may stay empty. */
  deployTargets: DeployTarget[]
  /** Who works on each Unit's issues, with their Agents and Tasks. Optional: may stay empty. */
  crews: Crew[]
  agents: Agent[]
  tasks: Task[]
  /** Comparisons of Agent variants on the same goals, for their pages. Optional: may stay empty. */
  benchmarks: Benchmark[]
  /** The tools the agents' runs and CI lease, for the Project page and theirs. Optional: may stay empty. */
  testEnvironments: TestEnvironment[]
}

export interface Trouble {
  /** What could not be read, in plain words, such as "units". */
  what: string
  message: string
  code?: number
  /** The plural of the kind that could not be read, such as "standards". */
  resource?: string
}

export interface Connection {
  /** demo: fixture data; connecting: nothing loaded yet; live: all watches open. */
  phase: 'demo' | 'connecting' | 'live' | 'reconnecting'
  /** True once every required list has loaded at least once. */
  loaded: boolean
  /** True once every list, the optional ones too, has loaded or failed; unset where that is `loaded`. */
  settled?: boolean
  /** The plurals of the lists that have neither loaded nor failed yet; unset where that is every list until `loaded`. */
  waiting?: string[]
  troubles: Trouble[]
  /**
   * Optional reads that failed. They raise no banner; the panel that shows
   * the kind says it could not read it, so the failure is never hidden.
   */
  unread?: Trouble[]
  /** When the data last changed, in ms since the epoch; unset until it does, and for demo data. */
  updatedAt?: number
  /**
   * What the API server warned about the lists, each once: a read at a
   * deprecated version (#1618). The page shows them in a banner.
   */
  warnings?: string[]
  /**
   * While `reconnecting`: when the connection was lost, in ms since the epoch,
   * so the page can say "Offline since 14:02" once the loss lasts (R-044, #496).
   */
  lostAt?: number
}

/** The strings, each once, in first-seen order. */
function distinct(values: string[]): string[] {
  return [...new Set(values)]
}

/** The earlier of two times, either of which may be unset. */
function earliest(a: number | undefined, b: number | undefined): number | undefined {
  if (a === undefined) return b
  if (b === undefined) return a
  return Math.min(a, b)
}

/** Two sources shown as one: the less connected phase, and both sets of troubles. */
export function mergeConnections(a: Connection, b: Connection): Connection {
  const order: Connection['phase'][] = ['demo', 'live', 'reconnecting', 'connecting']
  return {
    phase: order[Math.max(order.indexOf(a.phase), order.indexOf(b.phase))],
    loaded: a.loaded && b.loaded,
    troubles: [...a.troubles, ...b.troubles],
    unread: [...(a.unread ?? []), ...(b.unread ?? [])],
    waiting: a.waiting && b.waiting ? [...a.waiting, ...b.waiting] : undefined,
    updatedAt: Math.max(a.updatedAt ?? 0, b.updatedAt ?? 0) || undefined,
    warnings: distinct([...(a.warnings ?? []), ...(b.warnings ?? [])]),
    lostAt: earliest(a.lostAt, b.lostAt),
  }
}

/** When a connection in `phase` lost the cluster, given the snapshot before: kept while it stays lost. */
export function lostSince(phase: Connection['phase'], before: Connection, now: number): number | undefined {
  if (phase !== 'reconnecting') return undefined
  return before.phase === 'reconnecting' && before.lostAt !== undefined ? before.lostAt : now
}

export interface Snapshot<T> {
  data: T
  connection: Connection
}

export interface Source<T> {
  subscribe(listener: () => void): () => void
  getSnapshot(): Snapshot<T>
  start(): void
  stop(): void
}

export function emptyStory(namespace: string): StoryData {
  return {
    namespace,
    problems: [],
    units: [],
    sessions: [],
    frameworks: [],
    connectors: [],
    standards: [],
    computes: [],
    deployments: [],
    bundles: [],
    domains: [],
    gitProviders: [],
    deployTargets: [],
    crews: [],
    agents: [],
    tasks: [],
    benchmarks: [],
    testEnvironments: [],
  }
}

/** Combines the state of several watchers into one connection state. */
export function combineConnection(
  states: { what: string; state: WatchState<unknown>; optional?: boolean; resource?: string }[],
): Connection {
  const required = states.filter((s) => !s.optional)
  const troubles: Trouble[] = []
  const unread: Trouble[] = []
  for (const { what, state, optional, resource } of states) {
    if (!state.error) continue
    const trouble = {
      what,
      message: state.error.message,
      code: state.error instanceof ApiError ? state.error.code : undefined,
      resource,
    }
    // Optional kinds (the catalog, Agents, Crews) only add details, so a
    // failure there raises no banner: the panel that shows the kind says it.
    if (optional) unread.push(trouble)
    else troubles.push(trouble)
  }
  const loaded = required.every((s) => s.state.loaded)
  let phase: Connection['phase'] = 'live'
  if (!loaded) phase = 'connecting'
  else if (required.some((s) => s.state.phase !== 'live' || s.state.error)) phase = 'reconnecting'
  const settled = states.every((s) => s.state.loaded || Boolean(s.state.error))
  const waiting = states.filter((s) => !s.state.loaded && !s.state.error && s.resource).map((s) => s.resource!)
  const warnings = distinct(states.map((s) => s.state.warning ?? '').filter(Boolean))
  return { phase, loaded, settled, troubles, unread, waiting, warnings }
}

/** The failed optional read of this kind, by its plural, if it failed. */
export function unreadOf(connection: Connection, resource: string): Trouble | undefined {
  return connection.unread?.find((p) => p.resource === resource)
}

/**
 * Whether the lists of these kinds, by their plurals, have each loaded or
 * failed: a panel showing only them need not wait for the others.
 */
export function readOf(connection: Connection, ...resources: string[]): boolean {
  if (!connection.waiting) return connection.loaded
  return !connection.waiting.some((r) => resources.includes(r))
}

/** The failed reads, required or optional, of these kinds by their plurals: what a panel showing them says. */
export function troublesOf(connection: Connection, ...resources: string[]): Trouble[] {
  return [...connection.troubles, ...(connection.unread ?? [])].filter(
    (p) => p.resource !== undefined && resources.includes(p.resource),
  )
}

type Watched = { what: string; watcher: ResourceWatcher<K8sObject>; optional?: boolean; resource?: string }

/** Base class: owns a set of watchers and rebuilds a cached snapshot on change. */
abstract class WatchingSource<T> implements Source<T> {
  private readonly listeners = new Set<() => void>()
  private readonly unsubscribers: (() => void)[] = []
  private snapshot: Snapshot<T>
  protected readonly watched: Watched[]

  protected constructor(watched: Watched[], initial: T) {
    this.watched = watched
    this.snapshot = { data: initial, connection: { phase: 'connecting', loaded: false, troubles: [] } }
  }

  protected abstract build(): T

  subscribe(listener: () => void): () => void {
    this.listeners.add(listener)
    return () => this.listeners.delete(listener)
  }

  getSnapshot(): Snapshot<T> {
    return this.snapshot
  }

  start(): void {
    for (const { watcher } of this.watched) {
      this.unsubscribers.push(watcher.subscribe(() => this.changed()))
      watcher.start()
    }
  }

  stop(): void {
    for (const unsubscribe of this.unsubscribers.splice(0)) unsubscribe()
    for (const { watcher } of this.watched) watcher.stop()
  }

  protected items<K extends K8sObject>(index: number): K[] {
    return this.watched[index].watcher.getState().items as K[]
  }

  private changed(): void {
    const connection = combineConnection(
      this.watched.map(({ what, watcher, optional, resource }) => ({
        what,
        state: watcher.getState(),
        optional,
        resource,
      })),
    )
    // Only news from a live connection counts as an update; a retry is none.
    const live = connection.phase === 'live' && !connection.troubles.length
    const now = Date.now()
    this.snapshot = {
      data: this.build(),
      connection: {
        ...connection,
        updatedAt: live ? now : this.snapshot.connection.updatedAt,
        lostAt: lostSince(connection.phase, this.snapshot.connection, now),
      },
    }
    for (const listener of this.listeners) listener()
  }
}

/** Where the live sources read from: the /k8s proxy, and optionally a WatchMux for watches. */
export interface Api {
  baseUrl: string
  mux?: WatchMux
}

function watcher(api: Api, plural: string, namespace?: string): ResourceWatcher<K8sObject> {
  const mux = api.mux
  return new ResourceWatcher<K8sObject>({
    baseUrl: api.baseUrl,
    path: resourcePath(plural, namespace),
    openWatch: mux ? (path, rv, timeout, signal) => mux.watch(path, rv, timeout, signal) : undefined,
  })
}

/** The kinds only object pages read, in words. */
const READ_NAMES = {
  standards: 'standards',
  computes: 'computes',
  deployments: 'deployments',
  bundles: 'bundles',
  domains: 'domains',
  gitProviders: 'Git providers',
  deployTargets: 'deploy targets',
  benchmarks: 'benchmarks',
  testEnvironments: 'test environments',
} as const

/** Watches every story kind in one project namespace. */
export class LiveStorySource extends WatchingSource<StoryData> {
  private readonly namespace: string

  constructor(namespace: string, api: Api) {
    super(
      [
        { what: 'the project', watcher: watcher(api, RESOURCES.projects, namespace), resource: RESOURCES.projects },
        { what: 'problems', watcher: watcher(api, RESOURCES.problems, namespace), resource: RESOURCES.problems },
        { what: 'units', watcher: watcher(api, RESOURCES.units, namespace), resource: RESOURCES.units },
        { what: 'sessions', watcher: watcher(api, RESOURCES.sessions, namespace), resource: RESOURCES.sessions },
        {
          what: 'frameworks',
          watcher: watcher(api, RESOURCES.frameworks, namespace),
          optional: true,
          resource: RESOURCES.frameworks,
        },
        {
          what: 'connectors',
          watcher: watcher(api, RESOURCES.connectors, namespace),
          optional: true,
          resource: RESOURCES.connectors,
        },
        { what: 'crews', watcher: watcher(api, RESOURCES.crews, namespace), optional: true, resource: RESOURCES.crews },
        {
          what: 'agents',
          watcher: watcher(api, RESOURCES.agents, namespace),
          optional: true,
          resource: RESOURCES.agents,
        },
        { what: 'tasks', watcher: watcher(api, RESOURCES.tasks, namespace), optional: true, resource: RESOURCES.tasks },
        // Only their pages read them; a refused read shows there.
        ...(
          [
            'standards',
            'computes',
            'deployments',
            'gitProviders',
            'deployTargets',
            'bundles',
            'domains',
            'benchmarks',
            'testEnvironments',
          ] as const
        ).map((k) => ({
          what: READ_NAMES[k],
          watcher: watcher(api, RESOURCES[k], namespace),
          optional: true,
          resource: RESOURCES[k],
        })),
      ],
      emptyStory(namespace),
    )
    this.namespace = namespace
  }

  protected build(): StoryData {
    const projects = this.items<Project>(0)
    return {
      namespace: this.namespace,
      // One Project per namespace, named after it.
      project: projects.find((p) => p.metadata.name === this.namespace) ?? projects[0],
      problems: this.items<Problem>(1),
      units: this.items<Unit>(2),
      sessions: this.items<Session>(3),
      frameworks: this.items<CatalogEntry>(4),
      connectors: this.items<Connector>(5),
      crews: this.items<Crew>(6),
      agents: this.items<Agent>(7),
      tasks: this.items<Task>(8),
      standards: this.items<Standard>(9),
      computes: this.items<CatalogEntry>(10),
      deployments: this.items<CatalogEntry>(11),
      gitProviders: this.items<GitProvider>(12),
      deployTargets: this.items<DeployTarget>(13),
      bundles: this.items<Bundle>(14),
      domains: this.items<Domain>(15),
      benchmarks: this.items<Benchmark>(16),
      testEnvironments: this.items<TestEnvironment>(17),
    }
  }
}

/** Watches Projects across all namespaces, for the project picker. */
export class LiveProjectsSource extends WatchingSource<Project[]> {
  constructor(api: Api) {
    super([{ what: 'projects', watcher: watcher(api, RESOURCES.projects), resource: RESOURCES.projects }], [])
  }

  protected build(): Project[] {
    return this.items<Project>(0)
  }
}

/** Everything the Needs you, Work and Factory areas need, across all projects. */
export interface FactoryData {
  projects: Project[]
  tasks: Task[]
  agents: Agent[]
  units: Unit[]
  sessions: Session[]
  crews: Crew[]
  /** To name the Problem that watches an item on the Needs a look list. */
  problems: Problem[]
  /** Each project's Chat, for About and Settings. Optional: may stay empty. */
  chats: Chat[]
  /** Where Units ship to: a deploy to a production one is a production decision (#568). Optional: may stay empty. */
  deployTargets: DeployTarget[]
  /** Each project's Git hosts, for Settings and what is missing (model/setup.ts). Optional: may stay empty. */
  gitProviders: GitProvider[]
  /** Whose judge an agent is, for its removal in Settings. Optional: may stay empty. */
  scorers: Scorer[]
  /** The tools whose alerts each project takes, for Settings. Optional: may stay empty. */
  alertSources: AlertSource[]
}

export function emptyFactory(): FactoryData {
  return {
    projects: [],
    tasks: [],
    agents: [],
    units: [],
    sessions: [],
    crews: [],
    problems: [],
    chats: [],
    deployTargets: [],
    gitProviders: [],
    scorers: [],
    alertSources: [],
  }
}

/** Watches the work of the factory in every namespace: Tasks, Agents, Units, Sessions, Crews, Problems and Chats. */
export class LiveFactorySource extends WatchingSource<FactoryData> {
  constructor(api: Api) {
    super(
      [
        { what: 'projects', watcher: watcher(api, RESOURCES.projects), resource: RESOURCES.projects },
        { what: 'tasks', watcher: watcher(api, RESOURCES.tasks), resource: RESOURCES.tasks },
        { what: 'agents', watcher: watcher(api, RESOURCES.agents), optional: true, resource: RESOURCES.agents },
        { what: 'units', watcher: watcher(api, RESOURCES.units), resource: RESOURCES.units },
        { what: 'sessions', watcher: watcher(api, RESOURCES.sessions), resource: RESOURCES.sessions },
        // Optional, so a cluster without the Crew kind still shows its Tasks.
        { what: 'crews', watcher: watcher(api, RESOURCES.crews), optional: true, resource: RESOURCES.crews },
        { what: 'problems', watcher: watcher(api, RESOURCES.problems), optional: true, resource: RESOURCES.problems },
        // Optional, so a cluster without the Chat kind, or a UI not let read it, shows the rest.
        { what: 'chats', watcher: watcher(api, RESOURCES.chats), optional: true, resource: RESOURCES.chats },
        // Optional: without them a deploy waiting for approval counts as a production one (decisions.ts).
        {
          what: 'deployTargets',
          watcher: watcher(api, RESOURCES.deployTargets),
          optional: true,
          resource: RESOURCES.deployTargets,
        },
        // Optional: what is missing for a first app is worked out from them (setup.ts).
        {
          what: READ_NAMES.gitProviders,
          watcher: watcher(api, RESOURCES.gitProviders),
          optional: true,
          resource: RESOURCES.gitProviders,
        },
        // Optional: without them the server still refuses to remove a Scorer's judge (settings-remove.mjs).
        { what: 'Scorers', watcher: watcher(api, RESOURCES.scorers), optional: true, resource: RESOURCES.scorers },
        // Optional, so a cluster without the kind, or a UI not let read it, shows the rest.
        {
          what: 'alerts',
          watcher: watcher(api, RESOURCES.alertSources),
          optional: true,
          resource: RESOURCES.alertSources,
        },
      ],
      emptyFactory(),
    )
  }

  protected build(): FactoryData {
    return {
      projects: this.items<Project>(0),
      tasks: this.items<Task>(1),
      agents: this.items<Agent>(2),
      units: this.items<Unit>(3),
      sessions: this.items<Session>(4),
      crews: this.items<Crew>(5),
      problems: this.items<Problem>(6),
      chats: this.items<Chat>(7),
      deployTargets: this.items<DeployTarget>(8),
      gitProviders: this.items<GitProvider>(9),
      scorers: this.items<Scorer>(10),
      alertSources: this.items<AlertSource>(11),
    }
  }
}
