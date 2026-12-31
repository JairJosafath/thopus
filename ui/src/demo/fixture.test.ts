import { describe, expect, it } from 'vitest'
import { parse } from 'yaml'
// The CRD as `make manifests` wrote it.
import taskCRD from '../../../config/crd/bases/factory.thopus.io_tasks.yaml?raw'
import type { Condition, Task } from '../k8s/types'
import { isFinal, runningTasks, slotQueue } from '../model/factory'
import { demoFactory, demoHealth } from './factoryFixture'
import { demoStory } from './fixture'
import fixtureSource from './fixture.ts?raw'
import { OPERATOR_REASONS } from './operatorReasons'

const NOW = Date.parse('2026-12-08T12:00:00Z')

/** Every condition and history step under a value, with the object it is on and the condition's type, or history. */
function reasonsOf(value: unknown, on = ''): { on: string; type: string; reason: string }[] {
  if (Array.isArray(value)) return value.flatMap((v) => reasonsOf(v, on))
  if (typeof value !== 'object' || value === null) return []
  const o = value as Record<string, unknown>
  const name = (o.metadata as { name?: string } | undefined)?.name
  const here = name ? `${typeof o.kind === 'string' ? o.kind : 'Task'} ${name}` : on
  const status = o.status as { conditions?: Condition[]; history?: { reason?: string }[] } | undefined
  const said = typeof status === 'object' && status !== null ? status : undefined
  const own = [
    ...(said?.conditions ?? []).map((c) => ({ type: c.type, reason: c.reason })),
    ...(said?.history ?? []).map((h) => ({ type: 'history', reason: h.reason })),
  ].flatMap(({ type, reason }) => (reason ? [{ on: here, type, reason }] : []))
  return name ? own : Object.values(o).flatMap((v) => reasonsOf(v, here))
}

const progressing = (t: Task) => t.status?.conditions?.find((c) => c.type === 'Progressing')

/** Whether the operator says that an agent works on the Task now: its run started, or goes on. */
function saysAnAgentWorks(t: Task): boolean {
  const c = progressing(t)
  return (
    c?.reason === 'Running' || (c?.reason === 'Waiting' && /^The (agent|reviewer|verifier) is /.test(c.message ?? ''))
  )
}

/** The Task CRD's create-time rules on a whole spec: the ones that don't read the old object. */
function createRules(): { rule: string; message: string }[] {
  const version = parse(taskCRD).spec.versions.find((v: { name: string }) => v.name === 'v1beta1')
  const spec = version.schema.openAPIV3Schema.properties.spec
  return spec['x-kubernetes-validations'].filter((v: { rule: string }) => !v.rule.includes('oldSelf'))
}

/**
 * Whether a spec passes a create-time rule, which runs as JavaScript: has(), == and != between fields and
 * strings, and the boolean operators mean the same there. A rule with more than that is refused, not run.
 */
function passes(rule: string, spec: unknown): boolean {
  const rest = rule.replace(/'[^'\\]*'|\bhas(?=\()|\bself(?:\.\w+)*\b(?!\s*\()|[=!]=|&&|\|\||[!?:()\s]/g, '')
  if (rest)
    throw new Error(
      `This test can't run the Task CRD's rule "${rule}": it knows no "${rest}". ` +
        'Teach passes() what it means, or leave the rule out here if no Task of the demo is about it.',
    )
  return new Function('self', 'has', `return ${rule}`)(spec, (value: unknown) => value !== undefined)
}

describe('the demo factory', () => {
  it('has only Tasks the Task CRD accepts: a Triage Task has no reviewer', () => {
    const rules = createRules()
    expect(rules.map((r) => r.message)).toContain('a Triage Task has no reviewerRef and no allowedProtectedPaths')
    const refused = demoFactory(NOW).tasks.flatMap((task) =>
      rules.filter(({ rule }) => !passes(rule, task.spec)).map(({ message }) => `${task.metadata.name}: ${message}`),
    )
    expect(refused).toEqual([])
  })

  it('refuses to run a rule of the CRD that JavaScript would read otherwise', () => {
    for (const rule of ['size(self.goal) > 0', "self.goal.startsWith('a')", "self.kind in ['Plan']"])
      expect(() => passes(rule, { goal: 'a', kind: 'Plan' })).toThrow("This test can't run")
  })

  it('has no more agents at work than slots, no free slot while a Task waits for one, and a sandbox per agent', () => {
    const { tasks } = demoFactory(NOW)
    const { maxSandboxes, sandboxes } = demoHealth(NOW).agents
    const running = runningTasks(tasks)
    expect(running.length).toBeLessThanOrEqual(maxSandboxes)
    if (slotQueue(tasks).length) expect(running.length).toBe(maxSandboxes)
    expect(sandboxes.map((s) => s.name).sort()).toEqual(running.map((t) => t.status?.sandbox).sort())
  })

  it('gives only the reasons listed as the operator’s, each on its condition, and lists no other', () => {
    const used = reasonsOf([demoFactory(NOW), demoStory(NOW)])
    expect(used.length).toBeGreaterThan(100)
    // Not in the list: look it up in the operator's code, as operatorReasons.ts says.
    const unlisted = used.filter((u) => !OPERATOR_REASONS[u.type]?.includes(u.reason))
    expect(unlisted.map((u) => `${u.on} ${u.type}: ${u.reason}`)).toEqual([])
    // In the list, but no longer in the demo: take it out, as nothing holds it to the operator.
    const listed = Object.entries(OPERATOR_REASONS).flatMap(([type, reasons]) => reasons.map((r) => `${type}: ${r}`))
    const given = new Set(used.map((u) => `${u.type}: ${u.reason}`))
    expect(listed.filter((r) => !given.has(r))).toEqual([])
  })

  it('has an agent in a sandbox for each Task that says one works, and for no other', () => {
    const { tasks } = demoFactory(NOW)
    const names = (list: Task[]) => list.map((t) => t.metadata.name).sort()
    expect(names(tasks.filter((t) => !isFinal(t.status?.phase) && saysAnAgentWorks(t)))).toEqual(
      names(runningTasks(tasks)),
    )
    // A Task shown in an agent's phase has that agent at work, unless it says what it waits for.
    const idle = tasks.filter(
      (t) =>
        ['Implementing', 'Reviewing', 'Verifying'].includes(t.status?.phase ?? '') &&
        !t.status?.sandbox &&
        !['AgentUnavailable', 'WaitingForSlot', 'WaitingForEnvironment'].includes(progressing(t)?.reason ?? ''),
    )
    expect(names(idle)).toEqual([])
    // A Task that waits for its first slot has not started its first round.
    for (const t of slotQueue(tasks)) {
      expect(progressing(t)?.reason).toBe('WaitingForSlot')
      if (!t.status?.round) expect(t.status?.phase).toBe('Pending')
    }
  })

  it('ends each history where the Task stands', () => {
    for (const t of demoFactory(NOW).tasks) {
      const last = t.status?.history?.at(-1)
      if (!last) continue
      const { phase, round } = t.status!
      expect([t.metadata.name, last.phase, last.round]).toEqual([t.metadata.name, phase, round ?? 0])
      if (!isFinal(phase)) expect([t.metadata.name, last.reason]).toEqual([t.metadata.name, progressing(t)?.reason])
    }
  })

  it('has Crews that name every Task at work on their Unit, and no more of them than they may run', () => {
    const { tasks, crews } = demoFactory(NOW)
    for (const crew of crews) {
      const unit = crew.spec.unitRef.name
      const active = tasks.filter((t) => t.spec.unitRef?.name === unit && !isFinal(t.status?.phase))
      const triages = active.filter((t) => t.spec.kind === 'Triage')
      const names = (list: Task[]) => list.map((t) => t.metadata.name).sort()
      if (crew.status?.phase !== 'Waiting')
        expect(crew.status?.activeTasks ?? []).toEqual([
          ...names(active.filter((t) => !triages.includes(t))),
          ...names(triages),
        ])
      // A triage and a Task that waits for a Standard change take no place.
      const placed = active.filter((t) => t.spec.kind !== 'Triage' && t.status?.phase !== 'Blocked')
      expect(placed.length).toBeLessThanOrEqual(crew.spec.parallel ?? 1)
      // An issue waits for a place only while there is none.
      if (crew.status?.phase === 'Working' && crew.status.ready?.length)
        expect(placed).toHaveLength(crew.spec.parallel ?? 1)
      if (triages.length) expect(crew.spec.triager).toBeDefined()
      if (active.some((t) => t.spec.kind === 'Spec')) expect(crew.spec.specWriter).toBeDefined()
    }
  })

  it('reports each deploy as the operator does: what the target runs, or the first thing it waits for', () => {
    // NextDeploy in internal/model/deploy_ship.go: an entry after another waits until that one runs the
    // version and isn't unhealthy with it, and only then for a person.
    let waiting = 0
    for (const unit of demoStory(NOW).units)
      for (const d of unit.status?.deploys ?? []) {
        const entry = unit.spec.deploy?.find((e) => e.target === d.target)
        expect(entry).toBeDefined()
        const before = unit.status?.deploys?.find((s) => s.target === entry?.after)
        const held =
          !!entry?.after &&
          !entry.version &&
          !(
            before?.phase === 'Deployed' &&
            before.version === d.wantedVersion &&
            ['Healthy', 'Unknown', undefined].includes(before.health)
          )
        if (d.phase === 'Deployed') expect(d.message).toBe(`${d.target} runs ${d.version}`)
        if (d.phase !== 'Waiting') continue
        expect([d.target, d.reason]).toEqual([d.target, held ? 'WaitingForPrevious' : 'WaitingForApproval'])
        waiting++
        expect(unit.status?.conditions).toContainEqual(
          expect.objectContaining({ type: 'Deployed', status: 'False', reason: d.reason, message: d.message }),
        )
      }
    expect(waiting).toBe(1)
  })

  it('says what a Benchmark found in the operator’s words, on the status and on Done', () => {
    // CompareBenchmark in internal/model/benchmark_compare.go.
    const { benchmarks = [] } = demoStory(NOW)
    expect(benchmarks.length).toBeGreaterThan(1)
    for (const { status } of benchmarks) {
      const runs = (status?.variants ?? []).reduce((n, v) => n + (v.finished ?? 0), 0)
      const found = status?.comparison ?? ''
      if (found.startsWith('No clear'))
        expect(found).toBe(`No clear difference at ${runs} finished runs: the 95% intervals overlap.`)
      else
        expect(found).toMatch(
          / is (ahead of|faster than|cheaper than|leaner than|smaller than) .*, their 95% intervals apart\.$/,
        )
      expect(status?.conditions?.find((c) => c.type === 'Done')?.message).toBe(found)
    }
  })

  it('names a Crew’s Tasks as the operator does, and calls an issue what its Task calls it', () => {
    const { tasks, problems = [] } = demoFactory(NOW)
    const ofIssues = tasks.filter((t) => t.spec.issue && t.spec.unitRef)
    for (const t of ofIssues) {
      const kind = { Spec: '-spec', Triage: '-triage' }[t.spec.kind as string] ?? ''
      expect(t.metadata.name).toMatch(new RegExp(`^${t.spec.unitRef?.name}-${t.spec.issue}${kind}(-\\d+)?$`))
    }
    for (const issue of problems.flatMap((p) => p.status?.issues ?? [])) {
      const task = ofIssues.find((t) => t.status?.issueURL === issue.url)
      if (task) expect(task.status?.issueTitle).toBe(issue.title)
    }
  })

  // docs/drawings and the guides draw the same notes, and count what each Unit's agents get of them.
  it('knows the shop of the docs: its nine notes, their links and whose agents get them (#708)', () => {
    const webshop = demoStory(NOW).problems.find((p) => p.metadata.name === 'webshop')
    const notes = (webshop?.status?.context ?? []).map((note) =>
      [
        `${note.kind} ${note.name}`,
        (note.links ?? []).map((l) => `${l.to} ${l.as}`).join(', '),
        (note.units ?? []).join(', '),
      ].join(' | '),
    )
    expect(notes).toEqual([
      'Actor customer | cart fills, storefront browses | ',
      'Concept cart | stock reserves, orders-api built-by | orders-api, storefront',
      'Concept stock | warehouse counted-in | catalog-api',
      'Concept past-order | cart refills | orders-api',
      'ExternalSystem payment-provider | orders-api charges-for | orders-api, payments-worker',
      'ExternalSystem warehouse |  | ',
      'Decision todays-prices | past-order about, storefront shown-in | storefront, orders-api',
      'Lesson cart-api-first | todays-prices learned-from | storefront',
      'Regulation gdpr | customer protects | orders-api',
    ])
    expect(webshop?.status?.contextFiles).toBe(notes.length)
    expect(fixtureSource).not.toMatch(/order-worker|one-click-reorder|'payments'/)
  })
})
