import { describe, expect, it } from 'vitest'
import type { StoryData } from '../k8s/sources'
import type { Problem, Unit, Crew, CrewRelease, Task } from '../k8s/types'
import { crewReleases } from './releases'
import { storyline, type StoryStep } from './storyline'

const empty = (): StoryData => ({
  namespace: 'shop',
  units: [],
  sessions: [],
  frameworks: [],
  connectors: [],
  standards: [],
  computes: [],
  deployments: [],
  gitProviders: [],
  deployTargets: [],
  bundles: [],
  domains: [],
  crews: [],
  agents: [],
  tasks: [],
  problems: [],
  benchmarks: [],
  testEnvironments: [],
})

const problem = (name: string, status: Problem['status']): Problem => ({
  metadata: { name, namespace: 'shop' },
  spec: { idea: 'A shop' },
  status,
})

const unit = (name: string, status: Unit['status']): Unit => ({
  metadata: { name, namespace: 'shop' },
  spec: {
    problemRef: { name: 'store' },
    type: 'service',
    gitProviderRef: { name: 'gitea' },
    frameworkRef: { name: 'go' },
  },
  status,
})

const task = (name: string, phase: NonNullable<Task['status']>['phase']): Task => ({
  metadata: { name, namespace: 'shop' },
  spec: { unitRef: { name: 'api' }, agentRef: { name: 'claude' }, issue: 1 },
  status: { phase },
})

const release = (tag: string, time: string, run?: CrewRelease['run']): CrewRelease => ({
  tag,
  commit: 'abc',
  time,
  run,
})

const crew = (name: string, lastRelease?: CrewRelease, ns = 'shop'): Crew => ({
  metadata: { name, namespace: ns },
  spec: { unitRef: { name }, implementer: { name: 'claude' }, reviewer: { name: 'claude' } },
  status: { lastRelease },
})

const step = (data: StoryData, key: StoryStep['key']) => storyline(data).find((s) => s.key === key)!

describe('storyline', () => {
  it('names every step in order, each with nothing there yet', () => {
    const steps = storyline(empty())
    expect(steps.map((s) => s.key)).toEqual(['problems', 'plan', 'model', 'repos', 'tasks', 'releases'])
    expect(steps.map((s) => s.value)).toEqual([
      'No Problem yet',
      'Not planned yet',
      'No unit yet',
      'No unit yet',
      'No Task yet',
      'No release yet',
    ])
    expect(steps.every((s) => s.tone === 'unknown')).toBe(true)
  })

  it('counts the Problems by phase, and opens the one Problem', () => {
    const data = { ...empty(), problems: [problem('idea', { phase: 'Planned' })] }
    expect(step(data, 'problems')).toMatchObject({
      value: '1 Problem',
      detail: '1 Planned',
      tone: 'ok',
      to: { kind: 'Problem', name: 'idea' },
    })
    const two = { ...data, problems: [...data.problems, problem('other', { phase: 'NeedsInput' })] }
    expect(step(two, 'problems')).toMatchObject({
      detail: '1 Planned, 1 NeedsInput',
      tone: 'waiting',
      to: { area: 'problems' },
    })
  })

  it('counts applied rounds and filed issues, and says when a Problem waits for an answer', () => {
    const planned = problem('idea', {
      phase: 'Planned',
      history: [
        { round: 1, outcome: 'Applied' },
        { round: 2, outcome: 'RoundFailed' },
        { round: 3, outcome: 'Tended' },
      ],
      issues: [
        { repository: 'api', number: 1 },
        { repository: 'api', number: 2 },
      ],
    })
    expect(step({ ...empty(), problems: [planned] }, 'plan')).toMatchObject({
      value: '2 rounds applied',
      detail: '2 issues filed',
      tone: 'ok',
    })
    const asking = problem('other', { phase: 'NeedsInput' })
    expect(step({ ...empty(), problems: [planned, asking] }, 'plan')).toMatchObject({
      detail: '1 Problem waits for your answer',
      tone: 'waiting',
    })
  })

  it('counts the Units, what they use and their Connectors, and points at the Story (#499)', () => {
    const api = unit('api', {})
    api.spec.connectorRefs = ['postgres', 'redis']
    const web = unit('web', {})
    web.spec.uses = [{ unit: 'api' }]
    web.spec.connectorRefs = ['postgres']
    expect(step({ ...empty(), units: [api, web] }, 'model')).toMatchObject({
      value: '2 units',
      detail: '1 use between them, 2 connectors',
      to: { area: 'story' },
    })
    expect(step(empty(), 'model')).toMatchObject({ value: 'No unit yet', tone: 'unknown' })
  })

  it('counts repositories from status, failed ones first', () => {
    const data = {
      ...empty(),
      units: [unit('api', { phase: 'Ready', repositoryURL: 'http://git/api' }), unit('web', { phase: 'Failed' })],
    }
    expect(step(data, 'repos')).toMatchObject({
      value: '1 of 2 units',
      detail: '1 Failed',
      tone: 'error',
      to: { area: 'story' },
    })
    const one = { ...empty(), units: [unit('api', { phase: 'Ready', repositoryURL: 'http://git/api' })] }
    expect(step(one, 'repos')).toMatchObject({ detail: '0 without one yet', to: { kind: 'Unit', name: 'api' } })
  })

  it('counts Tasks by phase', () => {
    const data = {
      ...empty(),
      tasks: [task('a', 'Implementing'), task('b', 'Merged'), task('c', 'Blocked'), task('d', 'Failed')],
    }
    expect(step(data, 'tasks')).toMatchObject({
      value: '1 active',
      detail: '1 merged, 1 blocked, 1 failed',
      tone: 'waiting',
      to: { area: 'work' },
    })
  })

  it('names the newest release, and a failed run', () => {
    const data = {
      ...empty(),
      crews: [
        crew('api', release('v0.1.0', '2026-06-01T10:00:00Z', 'Succeeded')),
        crew('web', release('v0.3.0', '2026-06-02T10:00:00Z', 'Failed')),
        crew('worker'),
      ],
    }
    expect(step(data, 'releases')).toMatchObject({
      value: 'v0.3.0',
      detail: '2 of 3 Crews released',
      tone: 'error',
      to: { area: 'work' },
    })
    const one = { ...empty(), crews: [crew('api', release('v0.1.0', '2026-06-01T10:00:00Z'))] }
    expect(step(one, 'releases').to).toEqual({ kind: 'Crew', name: 'api' })
    const unpublished = {
      ...release('v0.1.0', '2026-06-01T10:00:00Z', 'Succeeded'),
      publish: { state: 'Failed' as const },
    }
    expect(step({ ...empty(), crews: [crew('api', unpublished)] }, 'releases').tone).toBe('error')
  })
})

describe('crewReleases', () => {
  it('lists each Crew’s last release, newest first, and skips Crews without one', () => {
    const rows = crewReleases([
      crew('api', release('v0.1.0', '2026-06-01T10:00:00Z'), 'a'),
      crew('none', undefined, 'a'),
      crew('web', release('v0.2.0', '2026-06-03T10:00:00Z'), 'b'),
    ])
    expect(rows.map((r) => [r.key, r.release.tag, r.unit])).toEqual([
      ['b/web', 'v0.2.0', 'web'],
      ['a/api', 'v0.1.0', 'api'],
    ])
  })
})
