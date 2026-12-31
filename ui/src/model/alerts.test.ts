import { describe, expect, it } from 'vitest'
import { SettingsError } from '../k8s/settings'
import type { AlertSource, AlertTool, Crew } from '../k8s/types'
import {
  alertsAddress,
  alertsFailure,
  alertsName,
  alertState,
  makeWord,
  received,
  setByHand,
  toCopy,
  whatAnAlertDoes,
} from './alerts'

const source = (spec: object = {}, status?: object, metadata: object = {}) =>
  ({
    metadata: { name: 'alertmanager', namespace: 'webshop', generation: 1, ...metadata },
    spec: { type: 'alertmanager', secretRef: { name: 'c' }, ...spec },
    status,
  }) as AlertSource
const ready = (status: string, reason: string, more: object = {}) => ({
  conditions: [{ type: 'Ready', status, reason, ...more }],
})
const crew = (name: string, spec: object = {}, namespace = 'webshop') =>
  ({ metadata: { name, namespace }, spec }) as Crew

describe('the tools whose alerts a project takes (#994)', () => {
  it('makes a word nobody can guess, another one each time', () => {
    const words = Array.from({ length: 50 }, makeWord)
    for (const word of words) expect(word).toMatch(/^[A-Za-z0-9_-]{43}$/)
    expect(new Set(words).size).toBe(50)
  })

  it('names a new one for its tool, and past the ones of the same project', () => {
    const there = [source(), source({}, undefined, { name: 'alertmanager-2' })]
    expect(alertsName('alertmanager', 'webshop', there)).toBe('alertmanager-3')
    expect(alertsName('alertmanager', 'books', there)).toBe('alertmanager')
    expect(alertsName('generic', 'webshop', there)).toBe('alerts')
    expect(alertsAddress('https://a.example/x', 'webshop', 'alerts')).toBe('https://a.example/x/alerts/webshop/alerts')
  })

  it.each([
    [undefined, 'Not checked yet', /within about a minute/],
    [ready('True', 'Receiving'), 'Nothing has come in yet', /Send a test from Alertmanager.*the word is wrong/],
    [{ ...ready('True', 'Receiving'), deliveries: 2 }, 'Alerts come in', undefined],
    [ready('False', 'SecretMissing'), 'Takes no alerts', /Its word is gone.*Make a new word/],
    [ready('False', 'ReceiverOff'), 'Takes no alerts', /Whoever installed it turns that on/],
    [ready('False', 'Other'), 'Takes no alerts', /checks again by itself/],
  ])('says whether anything has come in: %j', (status, label, detail) => {
    const state = alertState(source({}, status))
    expect(state.label).toBe(label)
    if (detail) expect(state.detail).toMatch(detail)
    else expect(state.detail).toBeUndefined()
  })

  it('says of one that just changed that it is being checked, and of Sentry’s its own word', () => {
    const changed = source({}, ready('True', 'Receiving', { observedGeneration: 1 }), { generation: 2 })
    expect(alertState(changed).label).toBe('Being checked')
    expect(alertState(source({ type: 'sentry' }, ready('False', 'SecretMissing'))).detail).toMatch(/client secret/)
  })

  it('counts what came in, what named no part and what was not read', () => {
    const ago = (iso: string) => `at ${iso}`
    expect(received(source(), ago)).toEqual([])
    expect(
      received(
        source(
          {},
          { deliveries: 2, lastDeliveryTime: 'noon', unmatched: { count: 1, message: 'x' }, unread: { count: 3 } },
        ),
        ago,
      ),
    ).toEqual([
      'Something came in twice, the last at noon.',
      '1 alert named no part that thopus knows, so no issue came of it.',
      '3 alerts came with too many others at once and were not read.',
    ])
  })

  it('says what somebody set by hand, and nothing of what the cluster fills in', () => {
    const usual = { unitLabel: 'thopus_unit', namespaceLabel: 'namespace', commentInterval: '1h0m0s', dailyLimit: 5 }
    expect(setByHand(source(usual))).toEqual([])
    expect(
      setByHand(
        source({
          unitLabel: 'service',
          namespaceLabel: 'ns',
          commentInterval: '30m0s',
          dailyLimit: 1,
          routes: [{ unit: 'a' }, { unit: 'b' }],
        }),
      ),
    ).toEqual([
      'the label service names the part',
      'the label ns says where in the cluster it happened',
      '2 rules that say which part gets which alerts',
      'an alert that keeps coming is said on its issue every 30m',
      'at most 1 new issue a day for each part',
    ])
  })

  it('says before a tool is connected whether agents may start by themselves, and who pays', () => {
    const waits = whatAnAlertDoes('webshop', [crew('api'), crew('web', { triager: { name: 't' } }, 'books')]).join(' ')
    expect(waits).toMatch(/waits until a person accepts it/)
    const sorted = whatAnAlertDoes('webshop', [crew('web', { triager: { name: 't' } }), crew('api', { triager: {} })])
    expect(sorted.join(' ')).toMatch(/for api and web, so there agents can start on a fix without asking you/)
    for (const text of [waits, sorted.join(' ')]) expect(text).toMatch(/model keys.*pays.*daily budget.*At most 5/)
  })

  it('gives the tool’s settings with the address, and without a word', () => {
    expect(toCopy('alertmanager', 'https://a.example/alerts/w/x')).toMatch(
      /- url: https:\/\/a\.example\/alerts\/w\/x\n/,
    )
    expect(toCopy('generic', 'https://a.example/alerts/w/x')).toMatch(/^POST \/alerts\/w\/x\nHost: a\.example\n/)
    expect(toCopy('sentry', 'https://a.example/alerts/w/x')).toBeUndefined()
  })

  it.each<[number, string | undefined, AlertTool, boolean, RegExp]>([
    [409, 'check', 'alertmanager', true, /with that name already/],
    [403, 'note', 'alertmanager', true, /before the word was stored.*makes another word/],
    [403, 'token', 'sentry', true, /client secret was being stored.*paste the client secret once more/],
    [403, 'entry', 'alertmanager', true, /removes the unused word after a day/],
    [409, 'entry', 'generic', true, /Somebody connected one with that name.*theirs stays/],
    [409, 'entry', 'generic', false, /Somebody changed it.*theirs stays/],
    [502, 'entry', 'alertmanager', true, /a word that nobody has seen.*make a new word for it/],
    [502, undefined, 'alertmanager', false, /nobody has seen.*make a new word again/],
    [502, 'entry', 'sentry', true, /Look at the list first.*paste/],
    [502, 'entry', 'sentry', false, /may be in use or not/],
  ])('says what a write stopped with %i at %s left of %s', (code, step, type, making, words) => {
    const failure = alertsFailure(new SettingsError(code, 'Secret x', step as never), type, making)
    expect(failure.message).toMatch(words)
    expect(failure.message).not.toMatch(/token|Secret|type it/)
    expect(failure.signIn).toBe(false)
  })

  it('asks to sign in again, and gives the server’s own words for what it refused', () => {
    expect(alertsFailure(new SettingsError(401, 'x'), 'sentry', true).signIn).toBe(true)
    const said = alertsFailure(
      new SettingsError(409, 'webshop is being removed, so nothing was saved', 'form'),
      'generic',
      true,
    )
    expect(said.message).toBe('webshop is being removed, so nothing was saved.')
  })
})
