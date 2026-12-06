// The factory's health, for GET /factory/health: its components' pods, the
// nodes, live CPU and memory from metrics-server, and the agent sandboxes.
//
// The server reads pods, nodes and metrics itself and sends the browser only a
// summary (names, states, restarts, usage), never pod specs: those carry
// environment variables and arguments. Answers are cached for a few seconds, so
// several open pages cost the API server no more than one.
//
// No runtime dependencies: only Node's standard library.

/**
 * The factory's components: where their pods run and how to find them. Each
 * `selector` is a list of label=value pairs. Optional components may be absent
 * without the factory being unhealthy. Override with FACTORY_COMPONENTS (JSON).
 */
export const DEFAULT_COMPONENTS = [
  {
    key: 'operator',
    name: 'Operator',
    role: 'Scaffolds Containers and runs Tasks',
    namespace: 'thopus-system',
    selector: 'control-plane=controller-manager',
  },
  {
    key: 'gitea',
    name: 'Gitea',
    role: 'Git host: templates and Container repositories',
    namespace: 'gitea',
    selector: 'app.kubernetes.io/name=gitea',
  },
  {
    key: 'runner',
    name: 'CI runner',
    role: 'Runs make check on pull requests',
    namespace: 'gitea',
    selector: 'app.kubernetes.io/name=gitea-runner',
  },
  {
    key: 'runner-android',
    name: 'Release runner',
    role: 'Builds signed APKs',
    namespace: 'gitea',
    selector: 'app.kubernetes.io/name=gitea-runner-android',
    optional: true,
  },
  {
    key: 'agent-sandbox',
    name: 'Agent Sandbox',
    role: 'Runs the agents’ sandboxes',
    namespace: 'agent-sandbox-system',
    selector: 'app=agent-sandbox-controller',
  },
  {
    key: 'ui',
    name: 'UI',
    role: 'This page',
    namespace: 'thopus-ui',
    selector: 'app.kubernetes.io/name=thopus-ui',
    optional: true,
  },
  {
    key: 'dns',
    name: 'Cluster DNS',
    role: 'Name lookups inside the cluster',
    namespace: 'kube-system',
    selector: 'k8s-app=kube-dns',
  },
  {
    key: 'metrics-server',
    name: 'metrics-server',
    role: 'CPU and memory figures',
    namespace: 'kube-system',
    selector: 'k8s-app=metrics-server',
    optional: true,
  },
]

/** The label on every agent sandbox pod, and the one naming its Task (internal/controller/task_sandbox.go). */
export const SANDBOX_SELECTOR = 'factory.thopus.io/agent-sandbox=true'
const TASK_LABEL = 'factory.thopus.io/task'

/** The operator's --max-agent-sandboxes when its arguments don't say (cmd/main.go). */
export const DEFAULT_MAX_SANDBOXES = 1

/** A container that last restarted within this window counts as restarting. */
const RECENT_RESTART_MS = 15 * 60_000

const CACHE_MS = 5_000

/** Every Project, one per namespace: where the agent sandboxes run. */
const PROJECTS_PATH = '/apis/factory.thopus.io/v1beta1/projects'

const SUFFIXES = {
  n: 1e-9,
  u: 1e-6,
  m: 1e-3,
  k: 1e3,
  K: 1e3,
  M: 1e6,
  G: 1e9,
  T: 1e12,
  P: 1e15,
  E: 1e18,
  Ki: 2 ** 10,
  Mi: 2 ** 20,
  Gi: 2 ** 30,
  Ti: 2 ** 40,
  Pi: 2 ** 50,
  Ei: 2 ** 60,
}

/** Parses a Kubernetes quantity ("250m", "1Gi", "1084Mi", "163452n", "2") into a number, or undefined. */
export function parseQuantity(text) {
  if (typeof text === 'number') return text
  if (typeof text !== 'string') return undefined
  const match = /^([+-]?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?)(n|u|m|k|K|M|G|T|P|E|Ki|Mi|Gi|Ti|Pi|Ei)?$/.exec(text.trim())
  if (!match) return undefined
  return Number(match[1]) * (match[2] ? SUFFIXES[match[2]] : 1)
}

/** Parses "a=b,c=d" into pairs. */
function parseSelector(selector) {
  return selector
    .split(',')
    .map((part) => part.trim())
    .filter(Boolean)
    .map((part) => part.split('='))
}

export function matchesSelector(labels = {}, selector) {
  return parseSelector(selector).every(([key, value]) => labels[key] === value)
}

/** Reads flag `name` from a container's arguments: the last one given, as Go's flag package takes it. */
function flagFromArgs(args = [], name) {
  let value
  for (let i = 0; i < args.length; i++) {
    const arg = args[i]
    if (arg.startsWith(`--${name}=`) || arg.startsWith(`-${name}=`)) value = arg.slice(arg.indexOf('=') + 1)
    else if ((arg === `--${name}` || arg === `-${name}`) && i + 1 < args.length) value = args[i + 1]
  }
  return value
}

function countFlag(args, name) {
  const value = flagFromArgs(args, name)
  return value !== undefined && /^\d+$/.test(value) ? Number(value) : undefined
}

/** Reads --max-agent-sandboxes from a container's arguments. */
export function maxSandboxesFromArgs(args = []) {
  return countFlag(args, 'max-agent-sandboxes')
}

/**
 * The operator's agent slot settings from its arguments, or undefined when they name none (#123):
 * --max-agent-sandboxes, --agent-sandboxes-per-node and --sandbox-placement.
 */
export function slotSettingsFromArgs(args = []) {
  const max = maxSandboxesFromArgs(args)
  const perNode = countFlag(args, 'agent-sandboxes-per-node')
  if (max === undefined && perNode === undefined) return undefined
  let placement
  try {
    placement = JSON.parse(flagFromArgs(args, 'sandbox-placement') || '{}') ?? {}
  } catch {
    // The operator refuses to start on one it can't parse; count as if none.
    placement = {}
  }
  return { max: max ?? DEFAULT_MAX_SANDBOXES, perNode: perNode ?? 0, placement }
}

function tolerates(toleration, taint) {
  if (toleration.effect && toleration.effect !== taint.effect) return false
  if (toleration.operator === 'Exists') return !toleration.key || toleration.key === taint.key
  return toleration.key === taint.key && (toleration.value ?? '') === (taint.value ?? '')
}

/**
 * Whether an agent sandbox of this placement may run on node, as the operator counts its slots
 * (SandboxPlacement.fits): ready, not cordoned, with the nodeSelector's labels, tolerating its
 * NoSchedule and NoExecute taints.
 */
export function sandboxFits(node, placement = {}) {
  if (node.spec?.unschedulable) return false
  if (!(node.status?.conditions ?? []).some((c) => c.type === 'Ready' && c.status === 'True')) return false
  const labels = node.metadata?.labels ?? {}
  if (!Object.entries(placement.nodeSelector ?? {}).every(([k, v]) => labels[k] === v)) return false
  return (node.spec?.taints ?? [])
    .filter((t) => t.effect !== 'PreferNoSchedule')
    .every((taint) => (placement.tolerations ?? []).some((t) => tolerates(t, taint)))
}

/**
 * The agent slots for the health answer (#123), as the operator's TaskReconciler.agentSlots counts
 * them: maxSandboxes, and unlimited when neither flag limits them; with --agent-sandboxes-per-node,
 * perNode and the nodes a sandbox may run on, which make maxSandboxes (no node is no slot).
 */
export function slotsOf(settings, nodes = []) {
  if (settings === undefined) return { maxSandboxes: DEFAULT_MAX_SANDBOXES }
  if (!settings.perNode) {
    return settings.max > 0 ? { maxSandboxes: settings.max } : { maxSandboxes: 0, unlimited: true }
  }
  const fit = nodes.filter((n) => sandboxFits(n, settings.placement)).length
  const slots = settings.perNode * fit
  return {
    maxSandboxes: settings.max > 0 ? Math.min(slots, settings.max) : slots,
    perNode: settings.perNode,
    slotNodes: fit,
  }
}

function sum(values) {
  const known = values.filter((v) => v !== undefined)
  return known.length ? known.reduce((a, b) => a + b, 0) : undefined
}

/** CPU in millicores and memory in bytes of one pod, from its PodMetrics. */
function podUsage(metrics) {
  if (!metrics) return {}
  const containers = metrics.containers ?? []
  const cpu = sum(containers.map((c) => parseQuantity(c.usage?.cpu)))
  const memory = sum(containers.map((c) => parseQuantity(c.usage?.memory)))
  return { cpuMilli: cpu === undefined ? undefined : Math.round(cpu * 1000), memoryBytes: memory }
}

/** The pod's memory limit, when every container has one. */
function memoryLimit(pod) {
  const limits = (pod.spec?.containers ?? []).map((c) => parseQuantity(c.resources?.limits?.memory))
  return limits.length && limits.every((l) => l !== undefined) ? sum(limits) : undefined
}

/** One pod, as the browser sees it. */
export function summarizePod(pod, metrics, now = Date.now()) {
  const statuses = pod.status?.containerStatuses ?? []
  const restarts = statuses.reduce((n, s) => n + (s.restartCount ?? 0), 0)
  let lastRestart
  for (const s of statuses) {
    const t = s.lastState?.terminated
    if (t?.finishedAt && (!lastRestart || t.finishedAt > lastRestart.at)) {
      lastRestart = { at: t.finishedAt, reason: t.reason ?? '', exitCode: t.exitCode ?? 0 }
    }
  }
  const waiting = statuses.map((s) => s.state?.waiting?.reason).find(Boolean)
  const ready = statuses.length > 0 && statuses.every((s) => s.ready)
  const deleting = Boolean(pod.metadata?.deletionTimestamp)
  return {
    name: pod.metadata?.name ?? '',
    namespace: pod.metadata?.namespace ?? '',
    phase: deleting ? 'Terminating' : (pod.status?.phase ?? 'Unknown'),
    ready,
    restarts,
    restartedRecently: Boolean(lastRestart && now - Date.parse(lastRestart.at) < RECENT_RESTART_MS),
    ...(lastRestart ? { lastRestart } : {}),
    ...(waiting ? { waiting } : {}),
    ...(pod.status?.startTime ? { startedAt: pod.status.startTime } : {}),
    ...podUsage(metrics),
    ...(memoryLimit(pod) !== undefined ? { memoryLimitBytes: memoryLimit(pod) } : {}),
  }
}

/**
 * ok: every pod ready. degraded: some ready, or all ready but one restarted in
 * the last 15 minutes. down: none ready. absent: no pods (fine when optional).
 */
export function componentState(pods, optional) {
  if (!pods.length) return optional ? 'absent' : 'down'
  const ready = pods.filter((p) => p.ready).length
  if (ready === 0) return 'down'
  if (ready < pods.length || pods.some((p) => p.restartedRecently)) return 'degraded'
  return 'ok'
}

/** The worst of the required components' states. */
function overallState(components) {
  const order = ['ok', 'degraded', 'down']
  let worst = 'ok'
  for (const c of components) {
    const state = c.state === 'absent' ? (c.optional ? 'ok' : 'down') : c.state
    if (order.indexOf(state) > order.indexOf(worst)) worst = state
  }
  return worst
}

/**
 * Turns raw API lists into the health summary.
 * @param {{ components?: typeof DEFAULT_COMPONENTS, pods?: any[] | null, podMetrics?: any[] | null,
 *   nodes?: any[] | null, nodeMetrics?: any[] | null, now?: number, errors?: string[],
 *   unreadNamespaces?: string[] }} input
 *   pods and nodes are null when they could not be read (state unknown); podMetrics
 *   and nodeMetrics are null when metrics-server is not installed. A component in
 *   one of unreadNamespaces, whose pods could not be read, is unknown too.
 */
export function summarizeHealth({
  components = DEFAULT_COMPONENTS,
  pods = [],
  podMetrics = null,
  nodes = [],
  nodeMetrics = null,
  now = Date.now(),
  errors = [],
  unreadNamespaces = [],
}) {
  const metricsByPod = new Map((podMetrics ?? []).map((m) => [`${m.metadata?.namespace}/${m.metadata?.name}`, m]))
  const metricsFor = (pod) => metricsByPod.get(`${pod.metadata?.namespace}/${pod.metadata?.name}`)
  const podsKnown = pods !== null
  const nodesKnown = nodes !== null
  pods ??= []
  nodes ??= []
  const live = (pod) => pod.status?.phase !== 'Succeeded' && pod.status?.phase !== 'Failed'

  let slotSettings
  const summarized = components.map((component) => {
    const matching = pods.filter(
      (p) => p.metadata?.namespace === component.namespace && matchesSelector(p.metadata?.labels, component.selector),
    )
    if (component.key === 'operator') {
      for (const pod of matching) {
        for (const c of pod.spec?.containers ?? []) slotSettings ??= slotSettingsFromArgs(c.args)
      }
    }
    const podSummaries = matching.filter(live).map((p) => summarizePod(p, metricsFor(p), now))
    return {
      key: component.key,
      name: component.name,
      role: component.role ?? '',
      namespace: component.namespace,
      optional: Boolean(component.optional),
      state:
        podsKnown && !unreadNamespaces.includes(component.namespace)
          ? componentState(podSummaries, component.optional)
          : 'unknown',
      pods: podSummaries,
    }
  })

  const sandboxes = pods
    .filter((p) => matchesSelector(p.metadata?.labels, SANDBOX_SELECTOR))
    .map((p) => ({ ...summarizePod(p, metricsFor(p), now), task: p.metadata?.labels?.[TASK_LABEL] ?? '' }))

  const usageByNode = new Map((nodeMetrics ?? []).map((m) => [m.metadata?.name, m.usage ?? {}]))
  const nodeSummaries = nodes.map((node) => {
    const usage = usageByNode.get(node.metadata?.name)
    const cpu = parseQuantity(usage?.cpu)
    const conditions = node.status?.conditions ?? []
    return {
      name: node.metadata?.name ?? '',
      ready: conditions.some((c) => c.type === 'Ready' && c.status === 'True'),
      pressure: conditions
        .filter((c) => c.type !== 'Ready' && c.status === 'True')
        .map((c) => c.type)
        .sort(),
      cpuAllocatableMilli: Math.round((parseQuantity(node.status?.allocatable?.cpu) ?? 0) * 1000),
      memoryAllocatableBytes: parseQuantity(node.status?.allocatable?.memory) ?? 0,
      ...(cpu !== undefined ? { cpuMilli: Math.round(cpu * 1000) } : {}),
      ...(usage?.memory !== undefined ? { memoryBytes: parseQuantity(usage.memory) } : {}),
    }
  })

  return {
    generatedAt: new Date(now).toISOString(),
    state:
      !podsKnown || !nodesKnown || summarized.some((c) => c.state === 'unknown')
        ? 'unknown'
        : nodeSummaries.length && nodeSummaries.every((n) => n.ready)
          ? overallState(summarized)
          : 'down',
    metrics: podMetrics !== null,
    nodes: nodeSummaries,
    components: summarized,
    agents: {
      ...slotsOf(slotSettings, nodes),
      sandboxes,
    },
    errors,
  }
}

/** Reads FACTORY_COMPONENTS, falling back to the defaults on anything malformed. */
export function componentsFromEnv(env = process.env, log = () => {}) {
  if (!env.FACTORY_COMPONENTS) return DEFAULT_COMPONENTS
  try {
    const parsed = JSON.parse(env.FACTORY_COMPONENTS)
    const valid =
      Array.isArray(parsed) &&
      parsed.every(
        (c) =>
          c &&
          typeof c.key === 'string' &&
          typeof c.name === 'string' &&
          typeof c.namespace === 'string' &&
          typeof c.selector === 'string',
      )
    if (valid) return parsed
  } catch {
    // fall through
  }
  log('FACTORY_COMPONENTS is not a JSON list of {key, name, namespace, selector}; using the defaults')
  return DEFAULT_COMPONENTS
}

/** How long the history reaches back, and the least time between two samples. */
export const HISTORY_MS = 60 * 60_000
export const SAMPLE_GAP_MS = 14_000

/**
 * The nodes that have a figure of `used` and something to allocate, as one:
 * what they used and what they could allocate together, and the fullest of
 * them by its share of its own allocatable. A node without the figure (not
 * ready, or new to metrics-server) is in none of the three, so the sum is
 * never drawn against room it didn't count; nor is a node that reports
 * nothing to allocate, so no usage is counted that has no room (#141). On a
 * tie the fullest is the first by name (node names are DNS names, so `<`
 * orders them by code point): the same node from one sample to the next,
 * whatever order the API lists them in.
 */
function nodesTogether(nodes, used, allocatable) {
  const counted = nodes.filter((node) => node[used] !== undefined && node[allocatable] > 0)
  if (!counted.length) return {}
  let fullest
  for (const node of counted) {
    const share = node[used] / node[allocatable]
    if (!fullest || share > fullest.share || (share === fullest.share && node.name < fullest.node)) {
      fullest = { node: node.name, share }
    }
  }
  return {
    used: sum(counted.map((node) => node[used])),
    allocatable: sum(counted.map((node) => node[allocatable])),
    // Four decimals: a hundredth of a percent, and a short number in the answer.
    ...(fullest ? { fullest: { node: fullest.node, share: Math.round(fullest.share * 10_000) / 10_000 } } : {}),
  }
}

/**
 * One point of the factory's recent history: how long the API server took to
 * answer (a stalling API server is what restarts controllers on a small
 * cluster), the cluster's CPU and memory, and what CI and the agents used.
 *
 * The cluster's figures are every node's, added up (#122): CI's and the
 * agents' pods run on any node, so only the nodes' total belongs on one scale
 * with them. A node without figures (not ready, or new to metrics-server)
 * adds nothing, and neither does one that reports nothing to allocate; the
 * sample has no figure only when no node is left.
 *
 * The sample carries its own scale (#141): what the nodes it added up could
 * allocate at that moment, so a node that joins or leaves later moves no
 * earlier point, and the fullest node's share of its own CPU and of its own
 * memory with that node's name, since one full node among idle ones is a
 * small part of the sum.
 */
export function sampleOf(health, apiMs, apiFailed) {
  const runner = health.components.find((c) => c.key === 'runner')
  const total = (items, field) => sum(items.map((item) => item[field]))
  const cpu = nodesTogether(health.nodes, 'cpuMilli', 'cpuAllocatableMilli')
  const memory = nodesTogether(health.nodes, 'memoryBytes', 'memoryAllocatableBytes')
  const ciCpuMilli = runner ? total(runner.pods, 'cpuMilli') : undefined
  const agentCpuMilli = total(health.agents.sandboxes, 'cpuMilli')
  return {
    at: health.generatedAt,
    apiMs: Math.round(apiMs),
    ...(apiFailed ? { apiFailed: true } : {}),
    ...(cpu.used !== undefined ? { cpuMilli: cpu.used } : {}),
    ...(cpu.allocatable > 0 ? { cpuAllocatableMilli: cpu.allocatable } : {}),
    ...(cpu.fullest ? { cpuFullest: cpu.fullest } : {}),
    ...(memory.used !== undefined ? { memoryBytes: memory.used } : {}),
    ...(memory.allocatable > 0 ? { memoryAllocatableBytes: memory.allocatable } : {}),
    ...(memory.fullest ? { memoryFullest: memory.fullest } : {}),
    ...(ciCpuMilli !== undefined ? { ciCpuMilli } : {}),
    ...(agentCpuMilli !== undefined ? { agentCpuMilli } : {}),
  }
}

/** Adds a sample unless the last one is too recent, and drops those older than HISTORY_MS. */
export function addSample(history, sample, { keepMs = HISTORY_MS, gapMs = SAMPLE_GAP_MS } = {}) {
  const at = Date.parse(sample.at)
  const last = history[history.length - 1]
  if (last && at - Date.parse(last.at) < gapMs) return history
  return [...history.filter((s) => at - Date.parse(s.at) <= keepMs), sample]
}

/**
 * Answers GET /factory/health. getJson(path) reads one API path and resolves to
 * { status, body }. With sampleEveryMs, it also reads the health in the
 * background, so the history covers the time nobody was looking.
 */
export function createHealthHandler({
  getJson,
  components = DEFAULT_COMPONENTS,
  cacheMs = CACHE_MS,
  now = Date.now,
  sampleEveryMs = 0,
}) {
  let cached = { at: -Infinity, value: undefined }
  let inFlight
  let history = []

  async function load() {
    const errors = []
    let apiMs = 0
    let apiFailed = false
    const list = async (path, { optional = false, timed = false } = {}) => {
      const started = performance.now()
      try {
        const { status, body } = await getJson(path)
        if (timed) apiMs = performance.now() - started
        if (status === 200) return body?.items ?? []
        // metrics.k8s.io answers 404 or 503 when metrics-server is missing or starting.
        if (!optional) errors.push(`${path}: ${status} ${body?.message ?? ''}`.trim())
      } catch (err) {
        if (timed) {
          apiMs = performance.now() - started
          apiFailed = true
        }
        if (!optional) errors.push(`${path}: ${err.message}`)
      }
      return null
    }
    // Pods only where the factory runs (#1080): the components' namespaces, where
    // the chart lets the UI read them, and the Projects', where the operator does.
    const [nodes, nodeMetrics, projects] = await Promise.all([
      // The node list is small and served by the API server itself: its time is the API's latency.
      list('/api/v1/nodes', { timed: true }),
      list('/apis/metrics.k8s.io/v1beta1/nodes', { optional: true }),
      list(PROJECTS_PATH),
    ])
    const namespaces = [
      ...new Set([...components.map((c) => c.namespace), ...(projects ?? []).map((p) => p.metadata?.namespace)]),
    ]
      .filter(Boolean)
      .sort()
    const [podLists, metricsLists] = await Promise.all([
      Promise.all(namespaces.map((ns) => list(`/api/v1/namespaces/${encodeURIComponent(ns)}/pods`))),
      Promise.all(
        namespaces.map((ns) =>
          list(`/apis/metrics.k8s.io/v1beta1/namespaces/${encodeURIComponent(ns)}/pods`, { optional: true }),
        ),
      ),
    ])
    // null when nothing could be read, as one cluster-wide list would be.
    const joined = (lists) => (lists.length && lists.every((l) => l === null) ? null : lists.flatMap((l) => l ?? []))
    const pods = joined(podLists)
    const podMetrics = joined(metricsLists)
    const unreadNamespaces = namespaces.filter((_, i) => podLists[i] === null)
    const health = summarizeHealth({
      components,
      pods,
      nodes,
      podMetrics,
      nodeMetrics,
      now: now(),
      errors,
      unreadNamespaces,
    })
    history = addSample(history, sampleOf(health, apiMs, apiFailed))
    return { ...health, history }
  }

  async function health() {
    if (now() - cached.at < cacheMs) return cached.value
    inFlight ??= load().finally(() => {
      inFlight = undefined
    })
    const value = await inFlight
    cached = { at: now(), value }
    return value
  }

  if (sampleEveryMs > 0) {
    // unref: the sampler never keeps the process alive on its own.
    setInterval(() => health().catch(() => {}), sampleEveryMs).unref()
  }
  return health
}
