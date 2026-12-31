// Which rules hold for a change, whoever started the work (#994): the first table is internal/model TestRulesFor's.

import { describe, expect, it } from 'vitest'
import type { ApprovalRule, Crew, Task, Unit } from '../k8s/types'
import { crewsOf, rulesKey } from './approvalOutlook'
import { appOutlook, crewOutlook, rulesFor, verifierOutlook, waitingIn } from './changeRules'

const app: ApprovalRule[] = [{ require: 'Person' }]
const own: ApprovalRule[] = [{ paths: ['docs/'], require: 'None' }]
const enough: ApprovalRule[] = [{ require: 'Reviewer' }]
const ref = (name?: string) => (name ? { name } : undefined)

const crew = (name: string, approval?: ApprovalRule[], verifier?: string, unit = 'part', record?: ApprovalRule[]) =>
  ({
    metadata: {
      name,
      annotations: record && {
        'factory.thopus.io/problem-crew-defaults': JSON.stringify({ approval: rulesKey(record) }),
      },
    },
    spec: { unitRef: { name: unit }, reviewer: { name: 'opus' }, verifier: ref(verifier), approval },
  }) as unknown as Crew
/** A change that waits by the first of `rules`; `by` started it, a person where it is undefined. */
const task = (by: string | undefined, rules = app, reviewer = 'opus', verifier?: string) =>
  ({
    metadata: { name: `t-${by}`, labels: by && { 'factory.thopus.io/crew': by } },
    spec: {
      kind: 'Implement',
      unitRef: { name: 'part' },
      agentRef: { name: 'sonnet' },
      reviewerRef: { name: reviewer },
      verifierRef: ref(verifier),
    },
    status: { phase: 'AwaitingApproval', approval: { require: 'Person', rule: 1, reason: '', rules: rulesKey(rules) } },
  }) as unknown as Task

describe('which rules hold', () => {
  it.each<[string, Task, Crew[], ApprovalRule[], ApprovalRule[], boolean]>([
    ['no crew: the app’s', task(undefined, app, 'any'), [], app, app, false],
    ['no crew and no app rules', task(undefined, app, 'any'), [], [], [], false],
    ['the crew that started it is gone: the app’s', task('gone'), [], app, app, false],
    ['a crew’s own work: its rules', task('web'), [crew('web', own)], app, own, false],
    ['a crew without rules: the app’s', task('web'), [crew('web')], app, app, false],
    ['a crew’s own work keeps its judges', task('web', app, 'route'), [crew('web', [], 'tester')], [], [], false],
    ['a crew’s own beside another crew', task('web'), [crew('docs', app), crew('web', own)], [], own, false],
    ['by hand: the crew’s', task(undefined), [crew('web', own)], app, own, false],
    [
      'by hand, with another part’s crew',
      task('other'),
      [crew('web', app), crew('other', own, '', 'x')],
      [],
      app,
      false,
    ],
    ['by hand, with its judges', task(undefined, app, 'opus', 'tester'), [crew('web', [], 'tester')], [], [], false],
    ['by hand, with another reviewer', task(undefined, app, 'haiku'), [crew('web', own)], [], own, true],
    ['by hand, without its verifier', task(undefined), [crew('web', [], 'tester')], [], [], true],
    ['by hand, with one crew’s judges', task(undefined), [crew('docs', [], 'tester'), crew('web')], [], [], false],
    ['by hand, where two crews differ', task(undefined), [crew('docs', own), crew('web')], [], [], true],
  ])('%s', (_, t, crews, apps, rules, person) => expect(rulesFor(t, { crews, app: apps })).toEqual({ rules, person }))

  it('counts the part’s changes that nobody approved, and no plan', () => {
    const waits = task(undefined)
    const change = (over: (t: Task) => void) => {
      const other = structuredClone(waits)
      over(other)
      return other
    }
    const others = [
      change((t) => (t.spec.unitRef = { name: 'other' })),
      change((t) => (t.spec.kind = 'Spec')),
      change((t) => (t.status!.approval!.approvedBy = 'ada')),
      change((t) => (t.status!.phase = 'Reviewing')),
    ]
    expect(waitingIn(['part'], [waits, ...others])).toEqual([waits])
  })
})

describe('what another choice lets go', () => {
  it('promises no merge in a part that has rules from a split beside its own', () => {
    const has = crew('web', app)
    const waits = [task('web')]
    const after = (c: Crew) => crewOutlook(c, enough, { crews: [c], app: [] }, waits)
    expect(after(has)).toMatchObject({ merges: waits, maybe: [] })
    const split = { ...has, spec: { ...has.spec, inheritedApproval: [{ crew: 'shop', approval: app }] } }
    expect(after(split)).toMatchObject({ merges: [], maybe: waits })
  })

  const byHand = task(undefined)
  const its = task('web')
  const unit = { metadata: { name: 'part' }, spec: { problemRef: { name: 'shop' } } } as unknown as Unit
  const shop = { metadata: { name: 'shop' } } as Parameters<typeof crewsOf>[0]
  const without = (crews: Crew[], next: ApprovalRule[] = []) =>
    appOutlook(app, next, [unit], crewsOf(shop, [unit], crews), [byHand, its]).merges

  it('counts work a person started, and a part without a crew, by the app’s rules', () => {
    expect(without([crew('web')])).toEqual([byHand, its])
    expect(without([])).toEqual([byHand, its])
  })

  it('leaves a crew somebody wrote its own rules, and gives it the app’s where it has none', () => {
    const groups = crewsOf(shop, [unit], [crew('a', own), crew('b')])
    expect([groups.own, groups.follows].map((g) => g.map((c) => c.metadata.name))).toEqual([['a'], ['b']])
    expect(without([crew('web', app)])).toEqual([])
  })

  it('lets go of nothing that a person judges anyway', () => {
    const other = task(undefined, app, 'haiku')
    const groups = crewsOf(shop, [unit], [crew('web')])
    expect(appOutlook(app, [], [unit], groups, [other])).toEqual({ merges: [], maybe: [], unread: false })
    expect(appOutlook(app, [{ require: 'None' }], [unit], groups, [other]).maybe).toEqual([other])
  })

  it('says what a crew’s own rules let go, and what the app’s do once they are taken away', () => {
    const has = crew('web', app)
    const tell = (next: ApprovalRule[], apps: ApprovalRule[], tasks?: Task[]) =>
      crewOutlook(has, next, { crews: [has], app: apps }, tasks)
    expect(tell(enough, [], [byHand, its]).maybe.length + tell(enough, [], [byHand, its]).merges.length).toBe(2)
    expect(tell([], [], [byHand, its]).merges).toEqual([byHand, its])
    expect(tell([], app, [byHand, its])).toEqual({ merges: [], maybe: [], unread: false })
    expect(tell([], []).unread).toBe(true)
    expect(tell([], app).unread).toBe(false)
  })

  it('names work a person started that waits only as nobody tries the result', () => {
    const has = crew('web', [], 'tester')
    const guard = { crews: [has], app: [] }
    expect(verifierOutlook([has], { verifier: null }, guard, [byHand, its]).merges).toEqual([byHand])
    expect(verifierOutlook([has], { verifier: { name: 'other' } }, guard, [byHand]).merges).toEqual([])
    expect(verifierOutlook([has], { triager: null }, guard, undefined).unread).toBe(false)
    expect(verifierOutlook([has], { verifier: null }, guard, undefined).unread).toBe(true)
  })
})
