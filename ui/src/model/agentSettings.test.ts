import { describe, expect, it } from 'vitest'
import { SettingsError } from '../k8s/settings'
import type { Agent, Crew, Task } from '../k8s/types'
import { changedFrom, handOvers, heldByRelease, RELEASE_SPEC, underWay, workOf, workText } from './agentSettings'
import { failureOf } from './settingsFailure'

const ns = 'webshop'
const release: Agent['spec'] = { harness: 'claude-code', model: 'claude-sonnet-5-5', timeoutMinutes: 90 }
const agent = (spec: Partial<Agent['spec']>, made = true): Agent => ({
  metadata: { name: 'a', namespace: ns, annotations: made ? { [RELEASE_SPEC]: JSON.stringify(release) } : {} },
  // As the API server fills them in.
  spec: { ...release, approach: 'default', maxRounds: 3, sessionTokenLimit: 130_000, ...spec },
})

describe('an agent beside the release’s choice (#942)', () => {
  it('is unchanged with what the API server fills in', () => expect(changedFrom(agent({}))).toEqual([]))

  it('names each field that differs', () =>
    expect(changedFrom(agent({ model: undefined, maxRounds: 5 }))).toEqual([
      { field: 'harness', label: 'Model', now: 'the tool’s own choice', release: 'claude-sonnet-5-5' },
      { field: 'maxRounds', label: 'Rounds', now: '5', release: 'the usual' },
    ]))

  it('takes what goes with another tool as one', () =>
    expect(changedFrom(agent({ harness: 'codex', model: 'gpt-6' }))).toEqual([
      { field: 'harness', label: 'Tool and model', now: 'Codex, gpt-6', release: 'Claude Code, claude-sonnet-5-5' },
    ]))

  it('has nothing for an agent a person made, or a release it can’t read', () => {
    expect(changedFrom(agent({ maxRounds: 5 }, false))).toEqual([])
    const odd = agent({ maxRounds: 5 })
    odd.metadata.annotations = { [RELEASE_SPEC]: '[' }
    expect(changedFrom(odd)).toEqual([])
  })

  it('holds a field the release would fill in again, but not the model of another tool', () => {
    expect(heldByRelease(agent({}), 'model', 'claude-code')).toBe('claude-sonnet-5-5')
    expect(heldByRelease(agent({}), 'model', 'codex')).toBeUndefined()
    expect(heldByRelease(agent({}), 'timeoutMinutes', 'codex')).toBe('90')
    expect(heldByRelease(agent({}), 'maxRounds', 'claude-code')).toBeUndefined()
  })
})

describe('the work of an outside agent (#942)', () => {
  const crew = (name: string, spec: Partial<Crew['spec']>, namespace = ns): Crew => ({
    metadata: { name, namespace },
    spec: { unitRef: { name }, implementer: { name: 'b' }, reviewer: { name: 'r' }, ...spec },
  })
  const me = { name: 'a' }

  it('is every job and label of its project’s crews, with who must take it over', () => {
    const crews = [
      crew('one', {
        triager: me,
        routes: [
          { label: 'jane', implementer: me },
          { label: 'x', reviewer: me },
        ],
      }),
      crew('two', { specWriter: me, specApproval: 'Person' as never }),
      crew('two', { implementer: me }, 'elsewhere'),
    ]
    const work = workOf(agent({}), crews)
    expect(work.map((w) => `${w.crew.metadata.name}: ${workText(w)}`)).toEqual([
      'one: Triages',
      'one: Builds issues labelled jane',
      'two: Writes specs',
    ])
    expect(handOvers(work)).toEqual([
      { job: 'specWriter', needed: true },
      { job: 'triager', needed: false },
    ])
    expect(handOvers(workOf(agent({}), [crew('one', { implementer: me })]))).toEqual([
      { job: 'implementer', needed: true },
    ])
  })

  it('is under way until its end', () => {
    const task = (name: string, phase?: string, by = 'a') =>
      ({ metadata: { name, namespace: ns }, spec: { agentRef: { name: by } }, status: { phase } }) as Task
    const tasks = [task('t1', 'Implementing'), task('t2', 'Failed'), task('t3', 'Implementing', 'b'), task('t4')]
    expect(underWay(agent({}), tasks).map((t) => t.metadata.name)).toEqual(['t1', 't4'])
  })

  it.each([
    [409, [], /changed at the same time\. Nothing was changed\. Try again/],
    [403, ['one'], /may not change that crew\. It is off one already/],
    [502, ['one', 'two'], /off one and two already/],
  ])('says after a stop cut short with %i what is done', (code, done, words) =>
    expect(failureOf(new SettingsError(code, 'no', 'crew', done), false).message).toMatch(words),
  )
})
