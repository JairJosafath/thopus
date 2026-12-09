// The operator's homes' words (docs/plans/done/ui-v2-roles.md, step 5; #571).
// Health: a sentence first, then each stuck thing with its one fix in words, and
// everything healthy folded into one line (principle P9: a healthy idle
// factory shows almost nothing). Read only from /factory/health and the work
// every project watches. Kinds, nodes, pods, namespaces and condition reasons
// stay out of the words; `detail` holds what Advanced mode adds (D1).

import type { ComponentHealth, FactoryHealth } from '../k8s/health'
import type { FactoryData } from '../k8s/sources'
import type { Agent, Crew, Task, Unit } from '../k8s/types'
import { findCondition } from '../k8s/types'
import { API_STALL_MS, recentStall, STUCK_AFTER_MS } from './attention'
import { agentBackAt, factoryStats, runningTasks, slotQueue, time } from './factory'
import { formatClock, formatDuration } from './format'
import { compareText } from './order'
import { shareOf, WARN_SHARE, asPercent } from './factoryHealth'
import { totalTokens } from './tokens'
import { formatCost, formatTokens } from './problem'

/** What a stuck thing is about: the issue's list, and the factory's own services. */
export type StuckKind = 'credentials' | 'capacity' | 'git' | 'runners' | 'deploy' | 'agents' | 'factory'

export interface Stuck {
  /** Tells items apart, and orders those of one level. */
  key: string
  kind: StuckKind
  level: 'error' | 'warning'
  /** What is stuck, in words. */
  what: string
  /** Its one fix, in words. */
  fix: string
  /** What Advanced mode adds: the machine, the service's copies, the message as the cluster wrote it. */
  detail?: string
  /** The page that shows more, when one does. */
  page?: { ns: string; kind: string; name: string }
}

/** The agent slots in one number: how many are held, of how many, and who waits. */
export interface SlotCount {
  /** The Tasks have loaded. */
  loaded: boolean
  running: number
  /** How many may run at once; undefined before the health is read or with no limit. */
  max?: number
  unlimited: boolean
  queued: number
  /** How long the longest waiter has waited. */
  oldestWaitMs?: number
}

export interface HealthReport {
  tone: 'ok' | 'waiting' | 'error' | 'unknown'
  /** The page's first sentence: how many things are stuck, then the agents and their slots. */
  sentence: string
  /** Errors first, then warnings. */
  stuck: Stuck[]
  /** Everything healthy, in one line; undefined before the health is read. */
  healthy?: string
  slots: SlotCount
}

export interface HealthInput {
  health?: FactoryHealth
  /** The health has been read once. */
  healthLoaded: boolean
  tasks: Task[]
  /** The Tasks have loaded. */
  tasksLoaded: boolean
  units: Unit[]
  crews: Crew[]
  now: number
}

/** A credential refused: a host's 401 or 403, a token, a key or a credential named in a message. */
const REFUSED = /credential|token|api key|\b401\b|\b403\b|unauthori[sz]ed|forbidden|permission denied/i

/** "OOMKilled" and other last-restart reasons in words; undefined for one without. */
function restartWhy(reason: string | undefined): string | undefined {
  if (reason === 'OOMKilled') return 'it ran out of memory'
  if (reason === 'Error') return 'it stopped with an error'
  return undefined
}

function ago(iso: string | undefined, now: number): string {
  const t = time(iso)
  return t === undefined ? 'a while ago' : `${formatDuration(now - t)} ago`
}

/** What Advanced adds about a service: its copies' names, readiness and restarts. */
function copiesDetail(c: ComponentHealth): string {
  if (!c.pods.length) return `No pod in namespace ${c.namespace}.`
  return c.pods
    .map(
      (p) =>
        `${c.namespace}/${p.name}: ${p.ready ? 'ready' : 'not ready'}${p.restarts ? `, ${p.restarts} restart${p.restarts === 1 ? '' : 's'}` : ''}` +
        `${p.lastRestart ? ` (last ${p.lastRestart.reason}, exit ${p.lastRestart.exitCode})` : ''}` +
        `${p.waiting ? `, waiting: ${p.waiting}` : ''}`,
    )
    .join('; ')
}

/** Which of the issue's kinds a service of the factory is. */
function serviceKind(c: ComponentHealth): StuckKind {
  // A runner first: the Git host's runners share its prefix.
  if (c.key.startsWith('runner') || /runner/i.test(c.name)) return 'runners'
  if (c.key.startsWith('git') || /git host/i.test(c.role)) return 'git'
  if (c.key === 'agent-sandbox') return 'agents'
  return 'factory'
}

/** A service that is down or unsteady, as a stuck thing; undefined for one that is fine or not installed. */
function serviceStuck(c: ComponentHealth, now: number): Stuck | undefined {
  if (c.state !== 'down' && c.state !== 'degraded') return undefined
  const kind = serviceKind(c)
  const down = c.state === 'down'
  const restarted = c.pods.find((p) => p.restartedRecently)
  const why = restartWhy(restarted?.lastRestart?.reason)
  const name = kind === 'git' ? 'The Git host' : `The ${c.name}`
  const what = down
    ? `${name} is down`
    : restarted
      ? `${name} restarted ${ago(restarted.lastRestart?.at, now)}${why ? `: ${why}` : ''}`
      : `${name} is unsteady: not all of it is ready`
  const FIX: Record<StuckKind, [down: string, unsteady: string]> = {
    git: [
      'Nothing can be pushed, reviewed or merged until it is back. Restart it; if it stops again, check that its disk has room.',
      'If it keeps restarting, give it more memory.',
    ],
    runners: [
      'No check runs until it is back, so nothing merges. Restart it.',
      why === 'it ran out of memory'
        ? 'Give the runner more memory, or run fewer checks at once.'
        : 'If it keeps restarting, look at its last check run.',
    ],
    agents: ['No agent can start until it is back. Restart it.', 'If it keeps restarting, give it more memory.'],
    factory: [
      `Restart it. ${c.role ? `Until then: ${c.role.charAt(0).toLowerCase()}${c.role.slice(1)} does not happen.` : ''}`.trim(),
      'If it keeps restarting, give it more memory.',
    ],
    credentials: ['', ''],
    capacity: ['', ''],
    deploy: ['', ''],
  }
  return {
    key: `service|${c.key}`,
    kind,
    level: down ? 'error' : 'warning',
    what,
    fix: FIX[kind][down ? 0 : 1],
    detail: copiesDetail(c),
  }
}

/** The machines, the API server and the slots: what limits how much runs. */
function capacityStuck(health: FactoryHealth, slots: SlotCount, now: number): Stuck[] {
  const out: Stuck[] = []
  for (const node of health.nodes) {
    if (!node.ready) {
      out.push({
        key: `node|${node.name}|ready`,
        kind: 'capacity',
        level: 'error',
        what: 'A machine of the factory is not ready',
        fix: 'Nothing new starts on it. Bring it back, or add another machine.',
        detail: `Node ${node.name} is not Ready.`,
      })
    }
    for (const p of node.pressure) {
      const short = /memory/i.test(p) ? 'memory' : /disk/i.test(p) ? 'disk space' : /pid/i.test(p) ? 'processes' : p
      out.push({
        key: `node|${node.name}|${p}`,
        kind: 'capacity',
        level: 'warning',
        what: `A machine is short of ${short}`,
        fix: 'Free room on it, or add a machine; what runs there may be stopped.',
        detail: `Node ${node.name} reports ${p}.`,
      })
    }
    const share = shareOf(node.memoryBytes, node.memoryAllocatableBytes)
    if (share !== undefined && share >= WARN_SHARE) {
      out.push({
        key: `node|${node.name}|memory`,
        kind: 'capacity',
        level: 'warning',
        what: `A machine’s memory is at ${asPercent(share)}`,
        fix: 'The next agent may not fit. Lower the agent slots, or give the machine more memory.',
        detail: `Node ${node.name}.`,
      })
    }
  }
  const stall = recentStall(health.history, now)
  if (stall) {
    out.push({
      key: 'api|stall',
      kind: 'capacity',
      level: 'warning',
      what: `The factory ${stall.failed ? 'stopped answering' : 'stalled'} for ${formatDuration(stall.apiMs)}, ${ago(stall.at, now)}`,
      fix: 'CI and an agent were busy at once. Give the machine more CPU, or run fewer agents at once.',
      detail: `The API server took ${formatDuration(stall.apiMs)} to list the nodes (a stall is ${formatDuration(API_STALL_MS)} or more).`,
    })
  }
  const full = slots.max !== undefined && slots.running >= slots.max
  if (full && slots.queued && slots.oldestWaitMs !== undefined && slots.oldestWaitMs > STUCK_AFTER_MS.slot) {
    out.push({
      key: 'slots|queue',
      kind: 'capacity',
      level: 'warning',
      what: `${slots.queued === 1 ? '1 waits' : `${slots.queued} wait`} for an agent slot, the longest for ${formatDuration(slots.oldestWaitMs)}`,
      fix: 'Raise the agent slots, or add a machine for them.',
    })
  }
  for (const error of health.errors) {
    out.push({
      key: `read|${error}`,
      kind: 'factory',
      level: 'warning',
      what: 'Part of the factory’s health could not be read',
      fix: 'Let the UI read it: the rest of this page may miss what is wrong there.',
      detail: error,
    })
  }
  return out
}

/** The agents that wait for their model, one item per agent: a refused key is credentials, else the model's service. */
function agentStuck(tasks: Task[], now: number): Stuck[] {
  const byAgent = new Map<string, Stuck>()
  for (const task of tasks) {
    const back = agentBackAt(task)
    if (back === undefined) continue
    const ns = task.metadata.namespace ?? ''
    const agent = task.spec.agentRef.name
    const key = `agent|${ns}/${agent}`
    if (byAgent.has(key)) continue
    const message = findCondition(task.status?.conditions, 'Progressing')?.message ?? ''
    const refused = REFUSED.test(message)
    byAgent.set(key, {
      key,
      kind: refused ? 'credentials' : 'agents',
      level: 'warning',
      what: refused
        ? `Agent ${agent}’s model refused its key; it tries again at ${formatClock(back, now)}`
        : `Agent ${agent}’s model is unavailable until ${formatClock(back, now)}`,
      fix: refused
        ? 'Give the agent a new model key.'
        : 'Nothing to do: it resumes by itself. If it keeps happening, move its crews to another model.',
      detail: message || undefined,
      page: { ns, kind: 'Agent', name: agent },
    })
  }
  return [...byAgent.values()]
}

/** A release that could not be published: a refused token is credentials, anything else a deploy. */
function releaseStuck(crews: Crew[]): Stuck[] {
  const out: Stuck[] = []
  for (const crew of crews) {
    const release = crew.status?.lastRelease
    if (release?.publish?.state !== 'Failed') continue
    const ns = crew.metadata.namespace ?? ''
    const unit = crew.spec.unitRef.name
    const refused = REFUSED.test(release.publish.message ?? '')
    out.push({
      key: `release|${ns}/${crew.metadata.name}|${release.tag}`,
      kind: refused ? 'credentials' : 'deploy',
      level: 'error',
      what: refused
        ? `Release ${release.tag} of ${unit} was not published: the host refused its token`
        : `Release ${release.tag} of ${unit} was not published`,
      fix: refused
        ? 'Give it a new token for the host it publishes to; the next release goes out with it.'
        : 'See why on its page, fix it, and release again.',
      detail: release.publish.message,
      page: { ns, kind: 'Crew', name: crew.metadata.name },
    })
  }
  return out
}

/** A deploy that failed, or whose tool reports what runs there degraded. */
function deployStuck(units: Unit[]): Stuck[] {
  const out: Stuck[] = []
  for (const unit of units) {
    const ns = unit.metadata.namespace ?? ''
    const name = unit.metadata.name
    for (const d of unit.status?.deploys ?? []) {
      const page = { ns, kind: 'Unit', name }
      if (d.phase === 'Failed') {
        out.push({
          key: `deploy|${ns}/${name}|${d.target}`,
          kind: 'deploy',
          level: 'error',
          what: `${name} failed to ship${d.wantedVersion ? ` ${d.wantedVersion}` : ''} to ${d.target}`,
          fix: d.issue
            ? 'Fix it in the bug filed in its repository, then release again.'
            : 'See why on its page, fix it, and release again.',
          detail: d.message,
          page,
        })
      } else if (d.health === 'Degraded') {
        out.push({
          key: `deploy|${ns}/${name}|${d.target}`,
          kind: 'deploy',
          level: 'warning',
          what: `${name}${d.version ? ` ${d.version}` : ''} runs on ${d.target}, but not well`,
          fix: d.issue
            ? 'A bug was filed in its repository: fix it, or pin the version before.'
            : 'Look at it where it runs, then fix it or pin the version before.',
          detail: d.message,
          page,
        })
      }
    }
  }
  return out
}

/** The slots in one number, from the health's limit and the Tasks. */
export function slotCount(
  health: FactoryHealth | undefined,
  tasks: Task[],
  tasksLoaded: boolean,
  now: number,
): SlotCount {
  const queue = slotQueue(tasks)
  const oldest = queue.reduce<number | undefined>((most, t) => {
    const since = Date.parse(t.status?.slotWaitSince ?? '')
    return Number.isNaN(since) ? most : Math.max(most ?? 0, now - since)
  }, undefined)
  const unlimited = Boolean(health?.agents.unlimited)
  return {
    loaded: tasksLoaded,
    running: runningTasks(tasks).length,
    max: health && !unlimited ? health.agents.maxSandboxes : undefined,
    unlimited,
    queued: queue.length,
    oldestWaitMs: oldest,
  }
}

const count = (n: number, one: string, many: string) => (n === 1 ? `1 ${one}` : `${n} ${many}`)

/** "2 agents are working, 1 slot is free" and its kin; undefined before the Tasks or the limit are known. */
export function slotsSentence(slots: SlotCount, healthLoaded: boolean): string | undefined {
  if (!slots.loaded) return undefined
  const working =
    slots.running === 0 ? 'No agent is working' : `${count(slots.running, 'agent is', 'agents are')} working`
  const waits = slots.queued ? `; ${count(slots.queued, 'waits', 'wait')} for one` : ''
  if (slots.unlimited)
    return `${working}; no limit is set on agent slots${waits ? `${waits.replace('one', 'a slot')}` : ''}`
  if (!healthLoaded || slots.max === undefined) return working
  const free = Math.max(0, slots.max - slots.running)
  const freeText = free === 0 ? 'no slot is free' : `${count(free, 'slot is', 'slots are')} free`
  return `${working}, ${freeText}${waits}`
}

/**
 * The Health home: the sentence, the stuck things worst first, and what is
 * healthy in one line. Before the health is read it says so, and lists only
 * what the work it watches says.
 */
export function healthReport(input: HealthInput): HealthReport {
  const { health, healthLoaded, tasks, tasksLoaded, units, crews, now } = input
  const slots = slotCount(health, tasks, tasksLoaded, now)
  const services = health ? health.components.map((c) => serviceStuck(c, now)).filter((s): s is Stuck => !!s) : []
  const stuck = [
    ...services,
    ...(health ? capacityStuck(health, slots, now) : []),
    ...agentStuck(tasks, now),
    ...releaseStuck(crews),
    ...deployStuck(units),
  ].sort((a, b) => (a.level === b.level ? compareText(a.key, b.key) : a.level === 'error' ? -1 : 1))

  const agents = slotsSentence(slots, healthLoaded)
  const known = healthLoaded && health
  const lead = !known
    ? stuck.length
      ? `${count(stuck.length, 'thing is', 'things are')} stuck; checking the rest of the factory…`
      : 'Checking the factory…'
    : stuck.length
      ? `${count(stuck.length, 'thing is', 'things are')} stuck.`
      : 'Nothing is stuck.'
  const sentence = agents ? `${lead} ${agents}.` : lead
  const tone: HealthReport['tone'] = stuck.some((s) => s.level === 'error')
    ? 'error'
    : stuck.length
      ? 'waiting'
      : known
        ? 'ok'
        : 'unknown'
  return { tone, sentence, stuck, healthy: known ? healthyLine(health, stuck, units) : undefined, slots }
}

/** Everything healthy in one line: the services, the machines and the deploys not on the stuck list. */
function healthyLine(health: FactoryHealth, stuck: Stuck[], units: Unit[]): string {
  const stuckServices = new Set(stuck.filter((s) => s.key.startsWith('service|')).map((s) => s.key.slice(8)))
  const services = health.components.filter((c) => c.state === 'ok' && !stuckServices.has(c.key)).length
  const machinesFine = health.nodes.filter((n) => n.ready && !n.pressure.length).length
  const deploys = units.flatMap((u) => u.status?.deploys ?? [])
  const deploysFine = deploys.filter((d) => d.phase !== 'Failed' && d.health !== 'Degraded').length
  const parts = [
    count(services, 'service', 'services'),
    count(machinesFine, 'machine', 'machines'),
    ...(deploys.length ? [count(deploysFine, 'deploy', 'deploys')] : []),
  ]
  const list = parts.length > 1 ? `${parts.slice(0, -1).join(', ')} and ${parts.at(-1)}` : parts[0]
  return `${stuck.length ? 'Everything else is healthy' : 'Everything is healthy'}: ${list}.`
}

/** What every recorded agent run used, added up: its tokens, its cost where known, and how many runs. */
export interface RunsUsage {
  runs: number
  tokens: number
  /** Thousandths of a US dollar, over the runs that said; undefined when none did. */
  costMilliUSD?: number
}

export function runsUsage(tasks: Task[]): RunsUsage {
  let runs = 0
  let tokens = 0
  let cost: number | undefined
  for (const task of tasks) {
    for (const run of task.status?.runs ?? []) {
      runs++
      tokens += totalTokens(run.tokens) ?? 0
      if (run.costMilliUSD !== undefined) cost = (cost ?? 0) + run.costMilliUSD
    }
  }
  return { runs, tokens, costMilliUSD: cost }
}

/** The one number of the agent slots: "2 of 3 in use", "2 in use" without a limit, "–" before it is known. */
export function slotsNumber(count: SlotCount): string {
  if (!count.loaded) return '–'
  if (count.unlimited) return `${count.running} in use`
  if (count.max === undefined) return '–'
  return `${count.running} of ${count.max} in use`
}

/* Agents & models, and Cost & performance. */

export interface AgentRow {
  key: string
  agent: Agent
  model: string
  crews: number
  working: number
}

export function agentRows(agents: Agent[], data: Pick<FactoryData, 'tasks' | 'crews'>): AgentRow[] {
  const running = runningTasks(data.tasks)
  return agents
    .map((agent) => {
      const ns = agent.metadata.namespace ?? ''
      const name = agent.metadata.name
      const mine = (ref?: { name: string }) => ref?.name === name
      return {
        key: `${ns}/${name}`,
        agent,
        model: agent.spec.model || 'its program’s default',
        crews: data.crews.filter(
          (c) => (c.metadata.namespace ?? '') === ns && (mine(c.spec.implementer) || mine(c.spec.reviewer)),
        ).length,
        working: running.filter((t) => (t.metadata.namespace ?? '') === ns && mine(t.spec.agentRef)).length,
      }
    })
    .sort((a, b) => b.working - a.working || compareText(a.key, b.key))
}

/** "3 agents in 2 crews run 2 models; 1 is working now." */
export function agentsSentence(rows: AgentRow[], crews: number): string {
  if (!rows.length) return 'No agents yet: a project gets its own when it starts.'
  const models = new Set(rows.map((r) => r.agent.spec.model || '')).size
  const working = rows.reduce((n, r) => n + r.working, 0)
  const agents = rows.length === 1 ? '1 agent' : `${rows.length} agents`
  const inCrews = crews === 1 ? '1 crew' : `${crews} crews`
  const run = models === 1 ? 'run 1 model' : `run ${models} models`
  const now = working === 0 ? 'none is working now' : working === 1 ? '1 is working now' : `${working} are working now`
  return `${agents} in ${inCrews} ${rows.length === 1 ? run.replace('run', 'runs') : run}; ${now}.`
}

/** "8 merged, 80% of what finished; median lead time 2 h; 12 agent runs used 1.2M tokens, $4.10." */
export function costSentence(stats: ReturnType<typeof factoryStats>, usage: RunsUsage): string {
  if (!stats.total) return 'Nothing has run yet: the numbers fill in as the agents work.'
  const merged =
    stats.successRate === undefined
      ? `${stats.merged} merged, nothing finished yet`
      : `${stats.merged} merged, ${Math.round(stats.successRate * 100)}% of what finished`
  const lead = stats.medianLeadMs === undefined ? '' : `; median lead time ${formatDuration(stats.medianLeadMs)}`
  const runs = usage.runs
    ? `; ${usage.runs === 1 ? '1 agent run' : `${usage.runs} agent runs`} used ${formatTokens(usage.tokens)} tokens` +
      (usage.costMilliUSD !== undefined ? `, ${formatCost(usage.costMilliUSD)}` : '')
    : ''
  return `${merged}${lead}${runs}.`
}
