import { describe, expect, it } from 'vitest'
import type { AgentSlots } from '../k8s/health'
import type { Task } from '../k8s/types'
import type { Need } from './needs'
import { projectNeeds, projectRuns, slotMeter } from './overview'

const NOW = Date.parse('2026-06-01T12:00:00Z')
const ago = (min: number) => new Date(NOW - min * 60_000).toISOString()

function need(key: string, namespace: string, since?: string): Need {
  return {
    key,
    kind: 'Task',
    namespace,
    name: key,
    title: 'failed',
    reason: '',
    message: '',
    since,
    place: { label: '', to: { area: 'agents' } },
    links: [],
  }
}

function task(name: string, status: Task['status'] = {}, ns = 'webshop'): Task {
  return {
    apiVersion: 'factory.thopus.io/v1beta1',
    kind: 'Task',
    metadata: { name, namespace: ns, creationTimestamp: ago(120) },
    spec: { agentRef: { name: 'implementer' } },
    status,
  } as Task
}

const SLOTS: AgentSlots = { maxSandboxes: 4, unlimited: false } as AgentSlots

describe('projectNeeds', () => {
  it("keeps the project's items, longest waiting first, one without a time last", () => {
    const items = [
      need('a', 'webshop', ago(5)),
      need('b', 'other', ago(50)),
      need('c', 'webshop'),
      need('d', 'webshop', ago(30)),
    ]
    expect(projectNeeds(items, 'webshop').map((i) => i.key)).toEqual(['d', 'a', 'c'])
  })

  it('keeps nothing without a project', () => {
    expect(projectNeeds([need('a', 'webshop', ago(5))], undefined)).toEqual([])
  })
})

describe('projectRuns', () => {
  it('lists the Tasks holding a slot, longest in their stage first, then those waiting in queue order', () => {
    const tasks = [
      task('new', { phase: 'Implementing', sandbox: 'sb-1', history: [{ phase: 'Implementing', at: ago(2) }] }),
      task('old', { phase: 'Reviewing', sandbox: 'sb-2', history: [{ phase: 'Reviewing', at: ago(40) }] }),
      task('queued-2', { phase: 'Pending', slotWaitSince: ago(1) }),
      task('queued-1', { phase: 'Pending', slotWaitSince: ago(9) }),
      task('done', { phase: 'Merged', sandbox: 'sb-3' }),
      task('idle', { phase: 'Pending' }),
    ]
    expect(projectRuns(tasks).map((r) => `${r.task.metadata.name}:${r.running}`)).toEqual([
      'old:true',
      'new:true',
      'queued-1:false',
      'queued-2:false',
    ])
  })
})

describe('slotMeter', () => {
  const all = [
    task('a', { phase: 'Implementing', sandbox: 'sb-a' }),
    task('b', { phase: 'Implementing', sandbox: 'sb-b' }, 'other'),
    task('c', { phase: 'Pending', slotWaitSince: ago(3) }),
    task('d', { phase: 'Pending', slotWaitSince: ago(1) }, 'other'),
  ]
  const here = all.filter((t) => t.metadata.namespace === 'webshop')

  it("counts the factory's busy slots and the project's waiters", () => {
    expect(slotMeter(SLOTS, all, here, NOW)).toEqual({
      busy: 2,
      max: 4,
      unlimited: false,
      share: 0.5,
      waitingHere: 1,
      longestWaitMs: 3 * 60_000,
    })
  })

  it('has no share before the health is read, or with no limit', () => {
    expect(slotMeter(undefined, all, here, NOW).share).toBeUndefined()
    const free = slotMeter({ ...SLOTS, unlimited: true }, all, here, NOW)
    expect([free.max, free.share, free.unlimited]).toEqual([undefined, undefined, true])
  })

  it('says no wait when nothing of the project waits', () => {
    expect(slotMeter(SLOTS, all, [], NOW)).toMatchObject({ waitingHere: 0, longestWaitMs: undefined })
  })
})
