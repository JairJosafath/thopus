import { describe, expect, it } from 'vitest'
import { parse } from 'yaml'
// The CRD as `make manifests` wrote it.
import taskCRD from '../../../config/crd/bases/factory.thopus.io_tasks.yaml?raw'
import type { Condition, Task } from '../k8s/types'
import { isFinal, runningTasks, slotQueue } from '../model/factory'
import { demoFactory, demoHealth } from './factoryFixture'
import { demoStory } from './fixture'

// What writes the statuses: the operator's own sources.
const OPERATOR = import.meta.glob<string>(
  [
    '../../../api/v1beta1/*.go',
    '../../../internal/controller/*.go',
    '../../../internal/engine/*.go',
    '../../../internal/model/*.go',
    '!**/*_test.go',
  ],
  { query: '?raw', import: 'default', eager: true },
)

const NOW = Date.parse('2026-12-08T12:00:00Z')

/**
 * Every reason the operator can write on a condition: its constants for them,
 * and the words it passes beside a condition's status or as a Task's end. A
 * phase's constant is no reason, so a phase written as one is found.
 */
function operatorReasons(): Set<string> {
  const family = String.raw`\w*[rR]eason\w*|(?:Benchmark|Chat|Deploy|Publish|TestEnv)\w+|Crew(?:Idle|Working)`
  const patterns = [
    new RegExp(String.raw`\b(?:${family})\s*:?=\s*"([A-Z]\w+)"`, 'g'),
    /metav1\.Condition(?:True|False|Unknown),\s*"([A-Z]\w+)"/g,
    /\bReason:\s*"([A-Z]\w+)"/g,
  ]
  const source = Object.values(OPERATOR).join('\n')
  return new Set(patterns.flatMap((p) => [...source.matchAll(p)].map((m) => m[1])))
}

/** Every condition and history step under a value, with the object it is on. */
function reasonsOf(value: unknown, on = ''): { on: string; reason: string }[] {
  if (Array.isArray(value)) return value.flatMap((v) => reasonsOf(v, on))
  if (typeof value !== 'object' || value === null) return []
  const o = value as Record<string, unknown>
  const name = (o.metadata as { name?: string } | undefined)?.name
  const here = name ? `${typeof o.kind === 'string' ? o.kind : 'Task'} ${name}` : on
  const status = o.status as { conditions?: Condition[]; history?: { reason?: string }[] } | undefined
  const said = typeof status === 'object' && status !== null ? status : undefined
  const own = [...(said?.conditions ?? []), ...(said?.history ?? [])]
    .filter((c) => c.reason)
    .map((c) => ({ on: `${here}${'type' in c ? ` ${c.type}` : ' history'}`, reason: c.reason! }))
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

describe('the demo factory', () => {
  it('has only Tasks the Task CRD accepts: a Triage Task has no reviewer', () => {
    const rules = createRules()
    expect(rules.map((r) => r.message)).toContain('a Triage Task has no reviewerRef and no allowedProtectedPaths')
    // These rules use only has(), comparisons and boolean operators, which read the same in JavaScript.
    const has = (value: unknown) => value !== undefined
    const refused = demoFactory(NOW).tasks.flatMap((task) =>
      rules
        .filter(({ rule }) => !new Function('self', 'has', `return ${rule}`)(task.spec, has))
        .map(({ message }) => `${task.metadata.name}: ${message}`),
    )
    expect(refused).toEqual([])
  })

  it('has no more agents at work than slots, no free slot while a Task waits for one, and a sandbox per agent', () => {
    const { tasks } = demoFactory(NOW)
    const { maxSandboxes, sandboxes } = demoHealth(NOW).agents
    const running = runningTasks(tasks)
    expect(running.length).toBeLessThanOrEqual(maxSandboxes)
    if (slotQueue(tasks).length) expect(running.length).toBe(maxSandboxes)
    expect(sandboxes.map((s) => s.name).sort()).toEqual(running.map((t) => t.status?.sandbox).sort())
  })

  it('gives only reasons that the operator writes, in every condition and history', () => {
    const known = operatorReasons()
    for (const r of ['Running', 'Failed', 'Resolved', 'WaitingForApproval', 'NextRound']) expect(known).toContain(r)
    // What the demo once said: phases, and words of its own.
    for (const r of ['RoundsExhausted', 'Triaging', 'Writing', 'NothingAsked', 'Reviewing', 'AwaitingApproval'])
      expect(known).not.toContain(r)
    const used = reasonsOf([demoFactory(NOW), demoStory(NOW)])
    expect(used.length).toBeGreaterThan(100)
    expect(used.filter((u) => !known.has(u.reason)).map((u) => `${u.on}: ${u.reason}`)).toEqual([])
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

  it('names a Crew’s Tasks as the operator does, and calls an issue what its Task calls it', () => {
    const { tasks, problems = [] } = demoFactory(NOW)
    const ofIssues = tasks.filter((t) => t.spec.issue)
    for (const t of ofIssues) {
      const kind = { Spec: '-spec', Triage: '-triage' }[t.spec.kind as string] ?? ''
      expect(t.metadata.name).toMatch(new RegExp(`^${t.spec.unitRef?.name}-${t.spec.issue}${kind}(-\\d+)?$`))
    }
    for (const issue of problems.flatMap((p) => p.status?.issues ?? [])) {
      const task = ofIssues.find((t) => t.status?.issueURL === issue.url)
      if (task) expect(task.status?.issueTitle).toBe(issue.title)
    }
  })
})
