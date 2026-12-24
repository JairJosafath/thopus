// The Health home's sentence and stuck list per demo state (#571): the demo
// as it ships, a healthy idle factory, and one state per kind of stuck thing.
// Nothing is listed when the factory is healthy (principle P9).

import { describe, expect, it } from 'vitest'
import { demoFactory, demoHealth } from '../demo/factoryFixture'
import { demoStory } from '../demo/fixture'
import type { FactoryHealth } from '../k8s/health'
import type { Crew, Task, Unit } from '../k8s/types'
import { factoryStats } from './factory'
import {
  agentRows,
  agentsSentence,
  costSentence,
  healthReport,
  runsUsage,
  slotsNumber,
  slotsSentence,
  type HealthInput,
  type StuckKind,
} from './operatorHealth'

const NOW = Date.parse('2026-12-08T12:00:00Z')
const MIN = 60_000

/** The demo factory's work, as App hands it to the Health home. */
function demo(): HealthInput {
  const factory = demoFactory(NOW)
  return {
    health: demoHealth(NOW),
    healthLoaded: true,
    tasks: factory.tasks,
    tasksLoaded: true,
    units: factory.units,
    crews: factory.crews,
    now: NOW,
  }
}

/** A factory with nothing wrong: every service ready, no stall, no deploy, nothing running, one agent slot. */
function healthy(): HealthInput {
  const h = demoHealth(NOW)
  const health: FactoryHealth = {
    ...h,
    state: 'ok',
    components: h.components.map((c) => ({
      ...c,
      state: c.state === 'absent' ? 'absent' : 'ok',
      pods: c.pods.map((p) => ({ ...p, restartedRecently: false })),
    })),
    history: (h.history ?? []).map((s) => ({ ...s, apiMs: 40, apiFailed: false })),
    agents: { maxSandboxes: 1, sandboxes: [] },
  }
  return { health, healthLoaded: true, tasks: [], tasksLoaded: true, units: [], crews: [], now: NOW }
}

function withHealth(base: HealthInput, change: (h: FactoryHealth) => FactoryHealth): HealthInput {
  return { ...base, health: change(base.health!) }
}

function service(h: FactoryHealth, key: string, state: 'down' | 'degraded'): FactoryHealth {
  return { ...h, components: h.components.map((c) => (c.key === key ? { ...c, state } : c)) }
}

const ago = (m: number) => new Date(NOW - m * MIN).toISOString()

function waitingTask(name: string, minutes: number): Task {
  return {
    apiVersion: 'factory.thopus.io/v1beta1',
    kind: 'Task',
    metadata: { name, namespace: 'webshop', creationTimestamp: ago(minutes) },
    spec: { agentRef: { name: 'claude' }, goal: 'x' },
    status: { phase: 'Pending', slotWaitSince: ago(minutes) },
  } as Task
}

function runningTask(name: string): Task {
  return {
    apiVersion: 'factory.thopus.io/v1beta1',
    kind: 'Task',
    metadata: { name, namespace: 'webshop', creationTimestamp: ago(30) },
    spec: { agentRef: { name: 'claude' }, goal: 'x' },
    status: { phase: 'Implementing', startedAt: ago(30), round: 1, sandbox: `${name}-r1` },
  } as Task
}

function agentWaits(message: string): Task {
  return {
    ...runningTask('orders-api-30'),
    status: {
      phase: 'Implementing',
      startedAt: ago(30),
      round: 1,
      sandbox: 'orders-api-30-r1',
      agentBackAt: new Date(NOW + 20 * MIN).toISOString(),
      conditions: [
        { type: 'Progressing', status: 'True', reason: 'AgentUnavailable', message, lastTransitionTime: ago(1) },
      ],
    },
  } as Task
}

function crewPublishFailed(message: string): Crew {
  const crew = demoStory(NOW).crews.find((c) => c.status?.lastRelease?.publish)!
  return crew
    ? {
        ...crew,
        status: {
          ...crew.status,
          lastRelease: { ...crew.status!.lastRelease!, publish: { state: 'Failed', message } },
        },
      }
    : crew
}

function unitDeploy(phase: 'Failed' | 'Deployed', health?: 'Degraded' | 'Healthy'): Unit {
  return {
    apiVersion: 'factory.thopus.io/v1beta1',
    kind: 'Unit',
    metadata: { name: 'orders-api', namespace: 'webshop' },
    spec: {},
    status: { deploys: [{ target: 'staging', phase, health, version: 'v0.2.0', wantedVersion: 'v0.2.0' }] },
  } as unknown as Unit
}

interface Case {
  name: string
  input: () => HealthInput
  sentence: string
  kinds: StuckKind[]
  tone: 'ok' | 'waiting' | 'error' | 'unknown'
  healthy?: RegExp
}

const CASES: Case[] = [
  {
    name: 'the demo as it ships: a refused token, a model over its limit, the CI runner out of memory, a degraded deploy',
    input: demo,
    sentence: '4 things are stuck. 2 agents are working, no slot is free; 1 waits for one.',
    kinds: ['credentials', 'agents', 'runners', 'deploy'],
    tone: 'error',
    healthy: /^Everything else is healthy: 6 services, 1 machine and 1 deploy\.$/,
  },
  {
    name: 'healthy and idle: nothing listed',
    input: healthy,
    sentence: 'Nothing is stuck. No agent is working, 1 slot is free.',
    kinds: [],
    tone: 'ok',
    healthy: /^Everything is healthy: 7 services and 1 machine\.$/,
  },
  {
    name: 'healthy and busy, two slots of three held: nothing listed',
    input: () => {
      const h = healthy()
      return {
        ...withHealth(h, (x) => ({ ...x, agents: { ...x.agents, maxSandboxes: 3 } })),
        tasks: [runningTask('a'), runningTask('b')],
      }
    },
    sentence: 'Nothing is stuck. 2 agents are working, 1 slot is free.',
    kinds: [],
    tone: 'ok',
  },
  {
    name: 'the Git host is down',
    input: () => withHealth(healthy(), (h) => service(h, 'gitea', 'down')),
    sentence: '1 thing is stuck. No agent is working, 1 slot is free.',
    kinds: ['git'],
    tone: 'error',
    healthy: /^Everything else is healthy: 6 services and 1 machine\.$/,
  },
  {
    name: 'the CI runner is down',
    input: () => withHealth(healthy(), (h) => service(h, 'runner', 'down')),
    sentence: '1 thing is stuck. No agent is working, 1 slot is free.',
    kinds: ['runners'],
    tone: 'error',
  },
  {
    name: 'a machine short of memory, and a long queue for the slots',
    input: () => ({
      ...withHealth(healthy(), (h) => ({
        ...h,
        nodes: h.nodes.map((n) => ({
          ...n,
          pressure: ['MemoryPressure'],
          memoryBytes: n.memoryAllocatableBytes * 0.9,
        })),
      })),
      tasks: [runningTask('a'), waitingTask('b', 90), waitingTask('c', 20)],
    }),
    sentence: '3 things are stuck. 1 agent is working, no slot is free; 2 wait for one.',
    kinds: ['capacity', 'capacity', 'capacity'],
    tone: 'waiting',
  },
  {
    name: 'an agent’s model key refused',
    input: () => ({ ...healthy(), tasks: [agentWaits('anthropic: 401 invalid x-api-key')] }),
    sentence: '1 thing is stuck. 1 agent is working, no slot is free.',
    kinds: ['credentials'],
    tone: 'waiting',
  },
  {
    name: 'an agent’s model over its usage limit',
    input: () => ({ ...healthy(), tasks: [agentWaits('usage limit reached; back at 12:20')] }),
    sentence: '1 thing is stuck. 1 agent is working, no slot is free.',
    kinds: ['agents'],
    tone: 'waiting',
  },
  {
    name: 'a release the host refused the token for',
    input: () => ({ ...healthy(), crews: [crewPublishFailed('GitHub refused the token: 401 Bad credentials')] }),
    sentence: '1 thing is stuck. No agent is working, 1 slot is free.',
    kinds: ['credentials'],
    tone: 'error',
  },
  {
    name: 'a failed deploy',
    input: () => ({ ...healthy(), units: [unitDeploy('Failed')] }),
    sentence: '1 thing is stuck. No agent is working, 1 slot is free.',
    kinds: ['deploy'],
    tone: 'error',
    healthy: /^Everything else is healthy: 7 services, 1 machine and 0 deploys\.$/,
  },
  {
    name: 'a degraded deploy',
    input: () => ({ ...healthy(), units: [unitDeploy('Deployed', 'Degraded')] }),
    sentence: '1 thing is stuck. No agent is working, 1 slot is free.',
    kinds: ['deploy'],
    tone: 'waiting',
  },
  {
    name: 'a healthy deploy is not listed',
    input: () => ({ ...healthy(), units: [unitDeploy('Deployed', 'Healthy')] }),
    sentence: 'Nothing is stuck. No agent is working, 1 slot is free.',
    kinds: [],
    tone: 'ok',
    healthy: /^Everything is healthy: 7 services, 1 machine and 1 deploy\.$/,
  },
  {
    name: 'before the health is read',
    input: () => ({ ...healthy(), health: undefined, healthLoaded: false }),
    sentence: 'Checking the factory… No agent is working.',
    kinds: [],
    tone: 'unknown',
  },
]

describe('healthReport (#571)', () => {
  it.each(CASES)('$name', ({ input, sentence, kinds, tone, healthy: line }) => {
    const report = healthReport(input())
    expect(report.sentence).toBe(sentence)
    expect(report.stuck.map((s) => s.kind).sort()).toEqual([...kinds].sort())
    expect(report.tone).toBe(tone)
    if (line) expect(report.healthy).toMatch(line)
  })

  it('lists errors before warnings, each with its one fix in words', () => {
    const report = healthReport(demo())
    const levels = report.stuck.map((s) => s.level)
    expect(levels).toEqual([...levels].sort((a, b) => (a === b ? 0 : a === 'error' ? -1 : 1)))
    for (const s of report.stuck) {
      expect(s.fix.length).toBeGreaterThan(10)
      expect(s.fix).toMatch(/[.:]$/)
    }
  })

  it('names no kind, machine, pod, namespace or condition reason outside Advanced (D1)', () => {
    const inputs = CASES.map((c) => c.input())
    for (const input of inputs) {
      const report = healthReport(input)
      const words = [report.sentence, report.healthy ?? '', ...report.stuck.flatMap((s) => [s.what, s.fix])].join('\n')
      expect(words).not.toMatch(/\b(Node|Pod|Namespace|Secret|Deployment|Task|Unit|Crew|kubectl)\b/)
      expect(words).not.toMatch(/OOMKilled|MemoryPressure|AgentUnavailable|thopus-system|kube-system|demo-node/)
      expect(words).not.toMatch(/spec\.|status\./)
    }
  })

  it('says what the runner restart was about in words: out of memory', () => {
    const runner = healthReport(demo()).stuck.find((s) => s.kind === 'runners')!
    expect(runner.what).toMatch(/^The CI runner restarted 4 min ago: it ran out of memory$/)
    expect(runner.fix).toBe('Give the runner more memory, or run fewer checks at once.')
    expect(runner.detail).toContain('OOMKilled')
  })
})

describe('slotsSentence', () => {
  it.each([
    [{ loaded: true, running: 0, max: 2, unlimited: false, queued: 0 }, 'No agent is working, 2 slots are free'],
    [
      { loaded: true, running: 2, max: 2, unlimited: false, queued: 1 },
      '2 agents are working, no slot is free; 1 waits for one',
    ],
    [{ loaded: true, running: 3, unlimited: true, queued: 0 }, '3 agents are working; no limit is set on agent slots'],
    [{ loaded: false, running: 0, max: 2, unlimited: false, queued: 0 }, undefined],
  ])('%o', (slots, text) => {
    expect(slotsSentence(slots, true)).toBe(text)
  })
})

describe('slotsNumber: the slots in one number (audit finding 5)', () => {
  it.each([
    [{ loaded: true, running: 1, max: 3, unlimited: false, queued: 0 }, '1 of 3 in use'],
    [{ loaded: true, running: 4, unlimited: true, queued: 0 }, '4 in use'],
    [{ loaded: true, running: 1, unlimited: false, queued: 0 }, '–'],
    [{ loaded: false, running: 0, max: 3, unlimited: false, queued: 0 }, '–'],
  ])('%o', (count, text) => expect(slotsNumber(count)).toBe(text))
})

describe('the Agents & models and Cost & performance sentences', () => {
  it('counts the demo’s agents, crews and models', () => {
    const f = demoFactory(NOW)
    expect(agentsSentence(agentRows(f.agents, f), f.crews.length)).toMatch(
      /^\d+ agents? in \d+ crews? runs? \d+ models?; (none is|1 is|\d+ are) working now\.$/,
    )
    expect(agentsSentence([], 0)).toBe('No agents yet: a project gets its own when it starts.')
  })

  it('says what merged, the lead time and what the runs used', () => {
    const f = demoFactory(NOW)
    expect(costSentence(factoryStats(f.tasks, NOW), runsUsage(f.tasks))).toMatch(/^\d+ merged, /)
    expect(costSentence(factoryStats([], NOW), runsUsage([]))).toBe(
      'Nothing has run yet: the numbers fill in as the agents work.',
    )
  })
})
