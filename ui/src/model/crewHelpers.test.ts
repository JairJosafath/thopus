import { describe, expect, it } from 'vitest'
import type { Agent, ApprovalRule, Crew, CrewRoute, Task } from '../k8s/types'
import { rulesKey } from './approvalOutlook'
import {
  AS_IS,
  agentsFor,
  crewOutlook,
  crewRules,
  EMPTY_ROW,
  hasOwnBudget,
  helpersChange,
  helpersOf,
  NOBODY,
  otherTables,
  plansLetGo,
  rowFault,
  routesOf,
  rowsOf,
} from './crewHelpers'

const crew = (name: string, spec: Partial<Crew['spec']> = {}, record?: object): Crew => ({
  metadata: {
    name,
    namespace: 'web',
    labels: { 'factory.thopus.io/problem': 'shop' },
    annotations: record && { 'factory.thopus.io/problem-crew-defaults': JSON.stringify(record) },
  },
  spec: { unitRef: { name }, implementer: { name: 'i' }, reviewer: { name: 'r' }, ...spec },
})
const ada = { name: 'ada' }
const bob = { name: 'bob' }

describe('which agents can have a job', () => {
  const agent = (name: string, spec: object = {}, namespace = 'web') =>
    ({ metadata: { name, namespace }, spec }) as unknown as Agent
  const agents = [
    agent('b'),
    agent('a'),
    agent('far', {}, 'other'),
    agent('laptop', { harness: 'external', external: { account: 'x', roles: ['triager'] } }),
  ]
  const names = (job: Parameters<typeof agentsFor>[2]) => agentsFor(agents, 'web', job).map((a) => a.metadata.name)

  it('offers those of the project, and one outside only for what it is let', () => {
    expect(names('triager')).toEqual(['a', 'b', 'laptop'])
    for (const job of ['specWriter', 'reviewer', 'verifier', 'implementer'] as const)
      expect(names(job)).toEqual(['a', 'b'])
  })
})

describe('the form of who helps', () => {
  it('opens on what a crew has, a person approving a plan where nothing is said', () => {
    expect(helpersOf([crew('a', { specWriter: ada })])).toEqual({
      triager: NOBODY,
      specWriter: 'ada',
      specApproval: 'Person',
      verifier: NOBODY,
    })
  })

  it('leaves what differs over crews as it is, until it is chosen', () => {
    const was = helpersOf([crew('a', { triager: ada }), crew('b')])
    expect(was.triager).toBe(AS_IS)
    expect(helpersChange(was, was)).toEqual({})
    expect(helpersChange(was, { ...was, triager: NOBODY, verifier: 'bob' })).toEqual({ triager: null, verifier: bob })
  })

  it('asks for the reviewer’s word in so many words, and takes it away for yours', () => {
    const was = helpersOf([crew('a', { specWriter: ada })])
    expect(helpersChange(was, { ...was, specApproval: 'Reviewer' })).toEqual({ specApproval: 'Reviewer' })
    const other = { ...was, specApproval: 'Reviewer' }
    expect(helpersChange(other, was)).toEqual({ specApproval: null })
    expect(helpersChange(other, { ...was, specWriter: NOBODY })).toEqual({ specWriter: null })
  })

  it('counts the plans that go ahead without a person', () => {
    const task = (name: string, of: string, kind: string, phase: string) =>
      ({
        metadata: { name, labels: { 'factory.thopus.io/crew': of } },
        spec: { kind },
        status: { phase },
      }) as unknown as Task
    const tasks = [
      task('waits', 'a', 'Spec', 'AwaitingApproval'),
      task('runs', 'a', 'Spec', 'Reviewing'),
      task('change', 'a', 'Implement', 'AwaitingApproval'),
      task('elsewhere', 'c', 'Spec', 'AwaitingApproval'),
    ]
    const goes = (change: object) =>
      plansLetGo([crew('a', { specWriter: ada })], change, tasks).map((t) => t.metadata.name)
    expect(goes({ specApproval: 'Reviewer' })).toEqual(['waits'])
    expect(goes({ specApproval: null })).toEqual([])
  })
})

describe('the table of labels', () => {
  const routes: CrewRoute[] = [
    { label: 'kind/docs', implementer: ada },
    { label: 'kind/ui', reviewer: ada, verifier: bob },
  ]
  it('comes back as it was, in its order', () => {
    expect(routesOf(rowsOf(routes))).toEqual(routes)
    expect(routesOf([])).toBeNull()
  })

  it('says what is wrong with a line', () => {
    const row = { ...EMPTY_ROW, label: 'x', implementer: 'ada' }
    expect(rowFault([row], 0)).toBeUndefined()
    expect(rowFault([{ ...row, label: ' ' }], 0)).toMatch(/which label/)
    expect(rowFault([{ ...row, label: 'x'.repeat(101) }], 0)).toMatch(/at most 100/)
    expect(rowFault([row, { ...row, label: ' x' }], 1)).toMatch(/already/)
    expect(rowFault([{ ...EMPTY_ROW, label: 'x' }], 0)).toMatch(/Choose an agent/)
  })

  it('names the crews whose own table one for all replaces', () => {
    const crews = [crew('a', { routes }), crew('b'), crew('c', { routes: [routes[0]] })]
    expect(otherTables(crews, rowsOf(routes)).map((c) => c.metadata.name)).toEqual(['c'])
  })
})

describe('a crew’s own rules beside its app’s', () => {
  const person: ApprovalRule = { require: 'Person' }
  it('says in one rule that the reviewer is enough, where none would mean the app’s', () => {
    expect(crewRules([], [person])).toEqual([{ require: 'Reviewer' }])
    expect(crewRules([], [])).toEqual([])
    expect(crewRules([person], [])).toEqual([person])
  })

  it('tells what the app’s let go of what waits by its own', () => {
    const waits = {
      metadata: { name: 't', labels: { 'factory.thopus.io/crew': 'a' } },
      spec: { kind: 'Implement', issue: 3 },
      status: {
        phase: 'AwaitingApproval',
        approval: {
          require: 'Person',
          rule: 1,
          reason: 'approval rule 1 asks for a person',
          rules: rulesKey([person]),
        },
      },
    } as unknown as Task
    const own = crew('a', { approval: [person] })
    expect(crewOutlook(own, [], [waits]).merges).toEqual([waits])
    expect(crewOutlook(own, [person], [waits]).merges).toEqual([])
    expect(crewOutlook(own, [], undefined).unread).toBe(true)
  })
})

describe('whether a crew’s limit is its own', () => {
  it.each([
    ['none', undefined, { taskBudgetUSD: 5 }, false],
    ['the app’s', 5, { taskBudgetUSD: 5 }, false],
    ['another', 9, { taskBudgetUSD: 5 }, true],
    ['one no app gave', 5, undefined, true],
  ])('%s', (_, taskBudgetUSD, record, own) => {
    expect(hasOwnBudget(crew('a', { taskBudgetUSD }, record))).toBe(own)
  })
})
