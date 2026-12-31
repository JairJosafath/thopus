import { describe, expect, it } from 'vitest'
import type { Condition, Problem, Unit } from '../k8s/types'
import { adoptionStage, adoptionWords, awaitsPerson, type AdoptionStage } from './adoption'
import { decisions } from './decisions'
import { problemNextStep } from './lifecycle'
import { describeProblem } from './problem'
import { appStory } from './story'

const cond = (type: string, status: 'True' | 'False', reason: string): Condition => ({
  type,
  status,
  reason,
  message: 'Name them in the Unit’s spec.checkContexts',
  lastTransitionTime: '2026-06-01T12:00:00Z',
})
const PROPOSED = ['ci / test*', 'ci / lint*']

/** An app from the repository orders, as the operator says it stands. */
const app = (conditions: Condition[], proposed?: string[]): Problem => ({
  metadata: { name: 'my-orders', namespace: 'shop' },
  spec: { adopt: { repository: 'orders' } },
  status: {
    phase: 'HandWritten',
    conditions,
    adoption: {
      repositoryURL: 'https://git.example.com/shop/orders',
      identity: 'project: shop\n',
      checkContexts: proposed,
    },
  },
})
const part = (checkContexts?: string[], guarded = false): Unit => ({
  metadata: { name: 'orders', namespace: 'shop' },
  spec: {
    problemRef: { name: 'my-orders' },
    type: 'service',
    gitProviderRef: { name: 'gitea' },
    adopt: true,
    checkContexts,
  },
  status: {
    phase: 'Ready',
    conditions: [guarded ? cond('Protected', 'True', 'Protected') : cond('Protected', 'False', 'NoMatchingCheck')],
  },
})
const adopted = cond('Adopted', 'True', 'Adopted')

const STATES: [AdoptionStage, Problem, Unit | undefined][] = [
  ['starting', { ...app([]), status: undefined }, undefined],
  ['starting', app([cond('Adopted', 'False', 'Adopting')]), undefined],
  ['file', app([cond('Adopted', 'False', 'WaitingForFile')]), undefined],
  ['taken', app([cond('Adopted', 'False', 'NameTaken')]), undefined],
  ['removed', app([cond('Adopted', 'False', 'UnitDeleted')]), undefined],
  ['stuck', app([cond('Adopted', 'False', 'GitHostUnavailable')]), undefined],
  ['looking', app([adopted]), part()],
  ['choose', app([adopted, cond('ChecksProposed', 'True', 'ChecksProposed')], PROPOSED), part()],
  ['choose', app([adopted, cond('ChecksProposed', 'True', 'ChecksProposed')], PROPOSED), part(['build'])],
  ['saving', app([adopted, cond('ChecksProposed', 'True', 'ChecksProposed')], PROPOSED), part([PROPOSED[1]])],
  ['noChecks', app([adopted, cond('ChecksProposed', 'False', 'NoChecksToPropose')]), part()],
  ['works', app([adopted, cond('ChecksProposed', 'False', 'ChecksFound')]), part(undefined, true)],
]

/** Kind names, fields and commands, which the page never says. */
const KUBERNETES = /\b(Problem|Unit|Crew|kubectl|spec\.|status\.|WaitingForFile|NameTaken)\b/

describe('an app from a repository that was there (#994)', () => {
  it.each(STATES)('is at %s', (stage, problem, unit) => expect(adoptionStage(problem, unit)).toBe(stage))

  it('is none for an app of another kind', () => {
    expect(adoptionStage({ metadata: { name: 'a' }, spec: { idea: 'An app' } })).toBeUndefined()
  })

  it.each(STATES)('says at %s what is, what it means and what to do next, in plain words', (stage, problem) => {
    const { label, now, means, next } = adoptionWords(problem, stage)
    for (const said of [label, now, means, next]) {
      expect(said).not.toBe('')
      expect(said).not.toMatch(KUBERNETES)
    }
  })

  it('doesn’t claim to know why the file isn’t seen', () => {
    const problem = app([cond('Adopted', 'False', 'WaitingForFile')])
    const { now, means } = adoptionWords(problem, 'file')
    expect(`${now} ${means}`).not.toMatch(/missing|empty|doesn’t exist|another project/)
    expect(means).toMatch(/writes nothing there/)
  })

  it.each(STATES)('at %s tells the same story on the app’s page and its card', (stage, problem, unit) => {
    const units = unit ? [unit] : []
    const items = decisions({ problems: [problem], units, crews: [], tasks: [] })
    const story = appStory(problem, { decisions: items, units, tasks: [] })
    const words = adoptionWords(problem, stage)
    expect(story.now).toBe(words.now)
    expect(story.next).toBe(words.next)
    expect(story.yours).toBe(awaitsPerson(stage))
    expect(`${story.now} ${story.means}`).not.toMatch(/by hand/)
    expect(describeProblem(problem).phase.label).not.toBe('Hand-written')
  })

  it.each(STATES)('at %s is one decision when it waits on a person, and none when not', (stage, problem, unit) => {
    const items = decisions({ problems: [problem], units: unit ? [unit] : [], crews: [], tasks: [] })
    expect(items.map((d) => [d.subject.kind, d.subject.name])).toEqual(
      awaitsPerson(stage) ? [['Problem', 'my-orders']] : [],
    )
    for (const d of items) {
      expect(d.title).not.toMatch(KUBERNETES)
      expect(d.done.at).toEqual({ page: { ns: 'shop', kind: 'Problem', name: 'my-orders' } })
    }
  })

  it('asks for nothing once it is being removed', () => {
    const problem = app([cond('Adopted', 'False', 'WaitingForFile')])
    problem.metadata.deletionTimestamp = '2026-06-01T12:00:00Z'
    expect(decisions({ problems: [problem], units: [], crews: [], tasks: [] })).toEqual([])
  })

  it('still asks for the checks of a repository adopted without this form (#95)', () => {
    const problem: Problem = { metadata: { name: 'my-orders', namespace: 'shop' }, spec: {} }
    const items = decisions({ problems: [problem], units: [part()], crews: [], tasks: [] })
    expect(items.map((d) => d.subject.kind)).toEqual(['Unit'])
  })

  it('sends who looks at the whole app to the page where it is done', () => {
    const problem = app([cond('Adopted', 'False', 'WaitingForFile')])
    expect(problemNextStep(problem)).toMatchObject({ page: { kind: 'Problem', name: 'my-orders', tab: 'overview' } })
    const works = app([adopted, cond('ChecksProposed', 'False', 'ChecksFound')])
    expect(problemNextStep(works, [part(undefined, true)])).toMatchObject({ rest: true })
  })
})
