// What still uses an entry of Settings, and which entries are no one's to remove from a page
// (#983, #994; docs/plans/done/everyday-settings-in-the-ui.md, Remove). The server asks before it removes
// (settings-remove.mjs) and the page before it offers to, so both read it here. So they do what a removal
// under way still waits for (leftOf), which settings-remove-project.mjs asks.
//
// It is a help and no guard: two people can still cross, and then the part or crew says what it misses.

/** What the release sets of one of its own agents (#941). */
const RELEASE_SPEC = 'factory.thopus.io/release-spec'
/** Who writes what the install made, at each upgrade (hack/seed/catalog.sh). */
const INSTALL_MANAGER = 'thopus-chart'

/** The phases a task ends in. */
const ENDED = ['Merged', 'Failed', 'Approved']
/** What a comparison says once it starts no more runs: done, out of money, or its part is gone. */
const STOPPED = ['Finished', 'OverBudget', 'UnitNotFound']

/** A crew's jobs, and what an agent does in each. */
const JOBS = {
  implementer: 'builds',
  reviewer: 'reviews',
  specWriter: 'writes plans',
  triager: 'sorts new issues',
  verifier: 'tries the result',
}

/** What each kind of entry can be used by: the lists usesOf() reads. */
export const USED_BY = {
  chats: [],
  alerts: [],
  environments: ['units'],
  'git-hosts': ['problems', 'units'],
  agents: ['problems', 'crews', 'benchmarks', 'scorers', 'tasks'],
}

const use = (kind, what, object, as = []) => ({
  kind,
  what,
  name: object.metadata.name,
  title: object.spec.displayName || object.metadata.name,
  as: [...new Set(as)],
})

/** The jobs in which `spec` names the agent. */
const jobsOf = (spec, name) => Object.keys(JOBS).flatMap((job) => (spec?.[job]?.name === name ? [JOBS[job]] : []))

/** The apps, crews, comparisons, Scorers and tasks that name an agent; a comparison or task that is over doesn't count. */
function agentUses(name, { problems, crews, benchmarks, scorers, tasks }) {
  const open = benchmarks.filter(
    (b) =>
      !b.status?.conditions?.some((c) => c.type === 'Done' && STOPPED.includes(c.reason)) &&
      b.spec.variants?.some((v) => [v.implementerRef, v.reviewerRef, v.verifierRef].some((r) => r?.name === name)),
  )
  const named = (object, kind, what, as) => (as.length ? [use(kind, what, object, as)] : [])
  return [
    ...problems.flatMap((p) => {
      const agents = p.spec.agents
      return named(p, 'Problem', 'app', [...(agents?.planner?.name === name ? ['plans'] : []), ...jobsOf(agents, name)])
    }),
    ...crews.flatMap((c) =>
      named(c, 'Crew', 'crew', [
        ...jobsOf(c.spec, name),
        ...(c.spec.routes ?? []).flatMap((r) => (jobsOf(r, name).length ? [`has the issues labelled ${r.label}`] : [])),
      ]),
    ),
    ...open.map((b) => use('Benchmark', 'comparison', b)),
    ...scorers
      .filter((s) => s.spec.judgeRef?.name === name)
      .map((s) => use('Scorer', 'Scorer', s, ['judges finished work'])),
    ...tasks
      .filter((t) => !ENDED.includes(t.status?.phase))
      .filter((t) => [t.spec.agentRef, t.spec.reviewerRef, t.spec.verifierRef].some((r) => r?.name === name))
      // The runs of a comparison that goes on are said with it.
      .filter((t) => !open.some((b) => b.metadata.name === t.spec.benchmark?.benchmarkRef?.name))
      .map((t) => use('Task', 'task', t)),
  ]
}

/**
 * What uses the entry `name` of `kind` in `namespace`, by name. `lists` are the lists USED_BY names, of
 * any namespaces; one that is missing counts as empty.
 */
export function usesOf(kind, namespace, name, lists) {
  const near = Object.fromEntries(
    USED_BY[kind].map((key) => [key, (lists[key] ?? []).filter((o) => o.metadata.namespace === namespace)]),
  )
  if (kind === 'environments')
    return near.units.filter((u) => u.spec.deploy?.some((d) => d.target === name)).map((u) => use('Unit', 'part', u))
  if (kind === 'git-hosts') {
    const on = (o) => o.spec.gitProviderRef?.name === name
    return [
      ...near.problems.filter(on).map((p) => use('Problem', 'app', p)),
      ...near.units.filter(on).map((u) => use('Unit', 'part', u)),
    ]
  }
  return kind === 'agents' ? agentUses(name, near) : []
}

const inCluster = (url) => {
  try {
    return /[.]svc([.]|$)/.test(new URL(url).hostname)
  } catch {
    return false
  }
}

/** Why an entry is not removed from the page, in a sentence without its end; undefined for one that is. */
export function whyKept(kind, { metadata, spec }) {
  // What sets a project up in the UI writes some of the same things, so a project is known by its starter.
  if (kind === 'projects')
    return spec?.starter
      ? undefined
      : 'It wasn’t made on this page. Whoever installed thopus removes it, or an upgrade may bring it back'
  if (
    metadata.annotations?.[RELEASE_SPEC] ||
    metadata.managedFields?.some((entry) => entry.manager === INSTALL_MANAGER) ||
    (kind === 'git-hosts' && (spec.provider ?? 'gitea') === 'gitea' && inCluster(spec.url))
  )
    return 'It came with thopus, and the next upgrade would bring it back. Whoever installed thopus can leave it out'
  if (kind === 'git-hosts' && (spec.ci || spec.packages))
    return 'Whoever runs the cluster set its CI and packages, which this page can’t bring back, so they remove it'
  if (kind === 'environments' && spec.argoCD) return 'Whoever runs the cluster sets this environment, and removes it'
  return undefined
}

/** How long the operator tries to reach a Git host for something that is going (10 minutes), and to hand machines back. */
const GIT_WAIT = 10 * 60_000
const MACHINE_WAIT = 15 * 60_000
const MAC_WAIT = 24 * 60 * 60_000

/** What holds an object that is going until its part outside the cluster is done, by the finalizer's name. */
const HOLDS = {
  'factory.thopus.io/problem-bot': 'git',
  'factory.thopus.io/unit-agents': 'git',
  'factory.thopus.io/outside-access': 'git',
  'factory.thopus.io/outside-account': 'git',
  'factory.thopus.io/test-environment-leases': 'machines',
}

/**
 * One thing that a removal still waits for: what it is, since when it goes, what it waits for outside (its
 * Git host, or the provider of its machines) and until when at most. Without `since` it hasn't begun to go.
 */
export function leftOf(what, { metadata, spec }) {
  const { name, uid = name, deletionTimestamp: since, finalizers = [] } = metadata
  const waits = since && finalizers.map((f) => HOLDS[f]).find(Boolean)
  const mac = spec?.aws?.instanceType?.startsWith('mac')
  const most = waits === 'git' ? GIT_WAIT : MACHINE_WAIT + (mac ? MAC_WAIT : 0)
  return {
    what,
    uid,
    title: spec?.displayName || name,
    ...(since ? { since } : {}),
    ...(waits ? { waits, until: new Date(Date.parse(since) + most).toISOString() } : {}),
  }
}
