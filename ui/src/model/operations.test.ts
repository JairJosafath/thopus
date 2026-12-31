import { describe, expect, it } from 'vitest'
import { parse } from 'yaml'
import unitCRD from '../../../config/crd/bases/factory.thopus.io_units.yaml?raw'
import type { CatalogEntry, Condition, DeployTarget, Operations, Unit } from '../k8s/types'
import {
  operationsOf,
  optionsOf,
  placeNotes,
  PROMISES,
  promisesOf,
  promisesPatch,
  promiseWords,
  timeWords,
  TYPED,
  whyNotTyped,
  type PromiseKey,
} from './operations'

const FULL: Operations = {
  backups: { retentionDays: 35, copyToRegion: '' },
  recovery: { rpo: '1h', rto: '4h' },
  alerts: { email: 'ops@example.com' },
}
const frameworks = [
  { metadata: { name: 'aws' }, spec: { readsOperations: true } },
  { metadata: { name: 'plain' }, spec: {} },
] as unknown as CatalogEntry[]

function unit(operations?: Operations, status: object = {}, spec: object = {}): Unit {
  return {
    metadata: { name: 'orders-api', namespace: 'webshop', generation: 2 },
    spec: { type: 'service', frameworkRef: { name: 'aws' }, operations, ...spec },
    status: { phase: 'Ready', operations: FULL, ...status },
  } as unknown as Unit
}
const applied = (status: string, reason: string, more: object = {}) =>
  ({ type: 'OperationsApplied', status, reason, message: 'in short', observedGeneration: 2, ...more }) as Condition
const see = (u: Unit) => operationsOf(u, frameworks)!
const row = (u: Unit, key: PromiseKey) => see(u).rows.find((r) => r.key === key)!

describe('the promises and the CRD (#994)', () => {
  const block = parse(unitCRD).spec.versions[0].schema.openAPIV3Schema.properties.spec.properties.operations.properties
  const field = (key: PromiseKey) => block[PROMISES[key].at[0]].properties[PROMISES[key].at[1]]

  it('are every field the CRD has, and no other', () => {
    const has = Object.keys(block).flatMap((part) => Object.keys(block[part].properties).map((f) => `${part}.${f}`))
    expect(
      Object.values(PROMISES)
        .map((p) => p.at.join('.'))
        .sort(),
    ).toEqual(has.sort())
  })

  it('offer only what the CRD takes', () => {
    const view = see(unit())
    const values = (key: 'rpo' | 'rto' | 'days') =>
      optionsOf(key, promisesOf(undefined), view)
        .map((o) => o.value)
        .filter(Boolean)
    for (const key of ['rpo', 'rto'] as const)
      for (const value of values(key)) expect(value).toMatch(new RegExp(field(key).pattern))
    for (const value of values('days')) {
      expect(Number(value)).toBeGreaterThanOrEqual(field('days').minimum)
      expect(Number(value)).toBeLessThanOrEqual(field('days').maximum)
    }
    for (const key of ['email', 'region'] as const)
      expect(TYPED[key]).toEqual({ pattern: field(key).pattern, long: field(key).maxLength })
  })
})

describe('the words', () => {
  it('say times and days as people do, and another shape as written', () => {
    expect([timeWords('15m'), timeWords('1h'), timeWords('2d'), timeWords('soon')]).toEqual([
      '15 minutes',
      '1 hour',
      '2 days',
      'soon',
    ])
    expect(['0', '1', '90', '365', '2555'].map((d) => promiseWords('days', d))).toEqual([
      'None',
      'Kept 1 day',
      'Kept 90 days',
      'Kept 1 year',
      'Kept 7 years',
    ])
    expect(promiseWords('email', '')).toBe('Nobody')
  })
})

describe('operationsOf', () => {
  it('has nothing for a stack that reads none of it, and shows what somebody wrote there', () => {
    const plain = { frameworkRef: { name: 'plain' } }
    expect(operationsOf(unit(undefined, { operations: undefined }, plain), frameworks)).toBeUndefined()
    const view = see(unit({ recovery: { rpo: '15m' } }, { operations: undefined }, plain))
    expect(view.read).toBe(false)
    expect(view.standing).toBeUndefined()
  })

  it('asks the stack until the part is made, and shows no default it can’t know (#1210)', () => {
    const view = see(unit(undefined, { phase: 'Pending', operations: undefined }))
    expect(view.read).toBe(true)
    expect(view.rows.map((r) => r.value)).toEqual([
      'As thopus sets it',
      'As thopus sets it',
      'Nobody',
      'As thopus sets it',
      'None',
    ])
    expect(view.standing?.text).toBe('It goes into the code when the part is made.')
  })

  it('shows what the code holds, and which of it is the default', () => {
    const u = unit({ recovery: { rpo: '1h' } }, { conditions: [applied('True', 'UpToDate')] })
    expect(row(u, 'rpo')).toMatchObject({ value: 'At most 1 hour', isDefault: false })
    expect(row(u, 'rto')).toMatchObject({ value: '4 hours', isDefault: true })
    expect(see(u).standing).toBeUndefined()
  })

  it('shows what is asked beside what holds, while the change is on its way', () => {
    const u = unit(
      { recovery: { rpo: '15m' } },
      {
        conditions: [applied('False', 'Updating')],
        operationsUpdate: {
          operations: { ...FULL, recovery: { rpo: '15m', rto: '8h' } },
          pullRequest: 7,
          pullRequestURL: 'https://git.example/7',
        },
      },
    )
    expect(row(u, 'rpo')).toMatchObject({ value: 'At most 1 hour', next: 'At most 15 minutes' })
    expect(row(u, 'rto')).toMatchObject({ value: '4 hours', next: '8 hours', isDefault: false })
    expect(see(u).standing).toMatchObject({ tone: 'way', pullRequest: { url: 'https://git.example/7', number: 7 } })
  })

  it('says a save of a moment ago is saved, and calls nothing a default before the operator looked', () => {
    const conditions = [applied('True', 'UpToDate', { observedGeneration: 1 })]
    const u = unit({ recovery: { rpo: '15m' } }, { conditions })
    expect(see(u).standing?.text).toBe('Saved. thopus opens a pull request with it.')
    expect(row(u, 'rto').isDefault).toBe(false)
  })

  it.each([
    ['ChecksFailed', 'checks of the change failed'],
    ['UpdateClosed', 'was closed'],
    ['UpdateRefused', 'holds more than thopus wrote'],
    ['ChangedAfterScaffold', 'Ask for it in words'],
    ['GitError', 'isn’t in the code yet'],
  ])('says what %s means, with the operator’s words apart', (reason, words) => {
    const { standing } = see(unit({ recovery: { rpo: '15m' } }, { conditions: [applied('False', reason)] }))
    expect(standing).toMatchObject({ tone: 'fault', detail: `${reason}: in short` })
    expect(standing!.text).toContain(words)
  })

  it('can’t change a part whose code thopus didn’t make', () => {
    expect(see(unit(undefined, {}, { adopt: { repository: 'a/b' } })).fixed).toContain('thopus didn’t make')
    expect(see(unit()).fixed).toBeUndefined()
  })
})

describe('placeNotes', () => {
  const place = (name: string, tier: string, parameters?: object) =>
    ({ metadata: { name }, spec: { github: { repository: 'a/b' }, tier, parameters } }) as unknown as DeployTarget
  const to = (...names: string[]) => unit(undefined, {}, { deploy: names.map((target) => ({ target })) })

  it('says that no backup is made without a production, but not of a place it can’t read', () => {
    const targets = [place('staging', 'development'), place('prod', 'production')]
    expect(placeNotes(to('staging'), targets)[0]).toContain('goes to no production yet')
    expect(placeNotes(to('staging', 'prod'), targets)).toEqual([])
    expect(placeNotes(to('staging', 'gone'), targets)).toEqual([])
  })

  it('names an environment that says itself who is told', () => {
    const targets = [place('prod', 'production', { AlertEmail: 'x@example.com' })]
    expect(placeNotes(to('prod'), targets)).toEqual(['In prod the environment itself says who is told: x@example.com.'])
  })
})

describe('the form', () => {
  it('names the default where it is known, and offers what somebody wrote by hand', () => {
    const u = unit({ recovery: { rpo: '90m' }, backups: { retentionDays: 41 } })
    const was = promisesOf(u.spec.operations)
    const labels = (key: 'rpo' | 'rto' | 'days') => optionsOf(key, was, see(u)).map((o) => o.label)
    expect(labels('rto')[0]).toBe('As thopus sets it (4 hours)')
    expect(labels('rpo')[0]).toBe('As thopus sets it')
    expect(labels('rpo').slice(4, 7)).toEqual(['1 hour', '90 minutes', '2 hours'])
    expect(labels('days').slice(1, 5)).toEqual(['No daily backups', '35 days', '41 days', '90 days'])
  })

  it('says what is wrong with an address or a region', () => {
    expect(whyNotTyped('email', 'ops@example.com')).toBeUndefined()
    expect(whyNotTyped('email', '')).toBeUndefined()
    expect(whyNotTyped('email', 'ops')).toContain('one email address')
    expect(whyNotTyped('email', `${'a'.repeat(250)}@b.nl`)).toContain('one email address')
    expect(whyNotTyped('region', 'Frankfurt')).toContain('as AWS does')
  })

  it('sends only what changed, each with what was read', () => {
    const was = promisesOf({ recovery: { rpo: '90m', rto: '4h' }, alerts: { email: 'a@example.com' } })
    expect(promisesPatch(was, was)).toEqual([])
    expect(promisesPatch(was, { ...was, email: '', days: '90', region: ' ' })).toEqual([
      { op: 'test', path: '/spec/operations/alerts/email', value: 'a@example.com' },
      { op: 'test', path: '/spec/operations/backups/retentionDays', value: null },
      { op: 'remove', path: '/spec/operations/alerts/email' },
      { op: 'add', path: '/spec/operations/backups/retentionDays', value: 90 },
    ])
  })
})
