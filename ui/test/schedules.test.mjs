// The writes of when work and releases come round (#994, schedules.mjs), against the fake API: how often an app's or
// a crew's releases go out, and one schedule of a crew changed or taken away. Each is exact, on what the page read,
// and one that somebody changed meanwhile is a Conflict that changes nothing.

import assert from 'node:assert/strict'
import { after, before, beforeEach, describe, it } from 'node:test'
import { changesSchedule, setsCadence } from '../schedules.mjs'
import { createServer, resolveUpstream } from '../server.mjs'
import { fakeApi, listen } from './fakeApi.mjs'

const NS = 'webshop'
const CADENCE = '/spec/releaseCadence'
const FIRST = '/spec/schedules/0'
const deps = { name: 'dependencies', cron: '0 6 * * 1', timeZone: 'Asia/Tokyo', goal: 'Update them.' }
const odd = { name: 'odd', cron: '*/20 8-10 1,15 * *', goal: 'Written by hand.' }
const daily = { every: 'Day', at: '18:00', timeZone: 'UTC' }
const weekly = { every: 'Week', at: '09:30', timeZone: 'Europe/Amsterdam', weekday: 'Monday' }
const test = (path, value) => ({ op: 'test', path, value })
const add = (path, value) => ({ op: 'add', path, value })
const replace = (path, value) => ({ op: 'replace', path, value })
const remove = (path) => ({ op: 'remove', path })

describe('the shape of a write of when things come round (#994)', () => {
  it('passes a cadence whole, on what was read', () => {
    for (const body of [
      [test(CADENCE, null), add(CADENCE, daily)],
      [test(CADENCE, daily), add(CADENCE, weekly)],
      [test(CADENCE, weekly), add(CADENCE, { every: 'Release' })],
    ])
      assert.equal(setsCadence(body), body)
  })

  it('passes one schedule changed or removed, on what was read', () => {
    for (const body of [
      [test(FIRST, deps), replace(FIRST, { ...deps, goal: 'Other words.' })],
      [test(FIRST, deps), remove(FIRST)],
      [test('/spec/schedules/7', odd), replace('/spec/schedules/7', { ...odd, timeZone: 'UTC' })],
    ])
      assert.equal(changesSchedule(body), body)
  })

  for (const [what, body] of [
    ['no list', { spec: { releaseCadence: daily } }],
    ['nothing', []],
    ['a cadence that nobody compares', [add(CADENCE, daily)]],
    ['a cadence compared elsewhere', [test('/spec/paused', null), add(CADENCE, daily)]],
    ['another field', [test(CADENCE, null), add('/spec/paused', true)]],
    ['a field of a cadence', [test(CADENCE, daily), add(`${CADENCE}/at`, '09:00')]],
    ['a cadence with another field', [test(CADENCE, null), add(CADENCE, { ...daily, paused: 'true' })]],
    ['a cadence without how often', [test(CADENCE, null), add(CADENCE, { at: '18:00' })]],
    ['a cadence with a number', [test(CADENCE, null), add(CADENCE, { every: 'Day', at: 18 })]],
    ['a cadence taken away', [test(CADENCE, daily), remove(CADENCE)]],
    ['the same cadence', [test(CADENCE, daily), add(CADENCE, { ...daily })]],
    ['a third operation', [test(CADENCE, null), add(CADENCE, daily), add('/spec/paused', true)]],
    ['a schedule that nobody compares', [replace(FIRST, deps)]],
    ['a schedule removed that nobody compares', [remove(FIRST)]],
    ['another schedule than was compared', [test(FIRST, deps), remove('/spec/schedules/1')]],
    ['every schedule', [test('/spec/schedules', [deps]), remove('/spec/schedules')]],
    ['the end of the list', [test('/spec/schedules/-', deps), replace('/spec/schedules/-', odd)]],
    ['a schedule by another name', [test(FIRST, deps), replace(FIRST, { ...deps, name: 'other' })]],
    ['a schedule without a goal', [test(FIRST, deps), replace(FIRST, { name: deps.name, cron: deps.cron })]],
    ['a schedule with another field', [test(FIRST, deps), replace(FIRST, { ...deps, image: 'x' })]],
    ['a goal alone', [test(`${FIRST}/goal`, 'a'), replace(`${FIRST}/goal`, 'b')]],
    ['the same schedule', [test(FIRST, deps), replace(FIRST, { ...deps })]],
    ['a removal with a value', [test(FIRST, deps), { ...remove(FIRST), value: deps }]],
  ])
    it(`refuses ${what}`, () => {
      assert.equal(setsCadence(body), undefined)
      assert.equal(changesSchedule(body), undefined)
    })
})

describe('setting when things come round (#994)', () => {
  let api
  let upstream
  let base
  const servers = []
  const serve = async (actions) => {
    const server = createServer({
      distDir: '/nonexistent',
      upstream,
      log: () => {},
      actions,
    })
    servers.push(server)
    return listen(server)
  }

  before(async () => {
    api = fakeApi(NS)
    upstream = resolveUpstream({ K8S_API: await listen(api.server) })
    base = await serve('service-account')
  })
  after(async () => {
    for (const server of [...servers, api.server]) {
      server.closeAllConnections()
      await new Promise((r) => server.close(r))
    }
  })
  beforeEach(() => {
    const metadata = { namespace: NS }
    api.add('problems', { metadata: { ...metadata, name: 'shop' }, spec: { idea: 'A shop', paused: false } })
    api.add('crews', { metadata: { ...metadata, name: 'orders' }, spec: { parallel: 2, schedules: [odd, deps] } })
    api.writes.length = 0
  })

  const write = async (path, body, at = base) => {
    const res = await fetch(`${at}/k8s/apis/factory.thopus.io/v1beta1/namespaces/${NS}/${path}`, {
      method: 'PATCH',
      headers: { 'content-type': 'application/json-patch+json' },
      body: JSON.stringify(body),
    })
    return { status: res.status, body: await res.json() }
  }

  it('sets it on an app and on a crew, and nothing else of them', async () => {
    assert.equal((await write('problems/shop', [test(CADENCE, null), add(CADENCE, weekly)])).status, 200)
    assert.deepEqual(api.get('problems', 'shop').spec, { idea: 'A shop', paused: false, releaseCadence: weekly })
    assert.equal((await write('crews/orders', [test(CADENCE, null), add(CADENCE, daily)])).status, 200)
    assert.equal((await write('crews/orders', [test(CADENCE, daily), add(CADENCE, { every: 'Release' })])).status, 200)
    assert.deepEqual(api.get('crews', 'orders').spec, {
      parallel: 2,
      schedules: [odd, deps],
      releaseCadence: { every: 'Release' },
    })
  })

  it('changes or removes one schedule and leaves the others as they are written', async () => {
    const at = '/spec/schedules/1'
    const next = { ...deps, goal: 'Other words.' }
    assert.equal((await write('crews/orders', [test(at, deps), replace(at, next)])).status, 200)
    assert.deepEqual(api.get('crews', 'orders').spec, { parallel: 2, schedules: [odd, next] })
    assert.equal((await write('crews/orders', [test(at, next), remove(at)])).status, 200)
    assert.deepEqual(api.get('crews', 'orders').spec, { parallel: 2, schedules: [odd] })
  })

  it('changes nothing when somebody else did meanwhile, and says so', async () => {
    for (const [path, body] of [
      ['problems/shop', [test(CADENCE, daily), add(CADENCE, weekly)]],
      ['crews/orders', [test(CADENCE, daily), add(CADENCE, weekly)]],
      // The list moved up: this place holds another schedule now.
      ['crews/orders', [test(FIRST, deps), remove(FIRST)]],
      ['crews/orders', [test('/spec/schedules/5', deps), remove('/spec/schedules/5')]],
    ]) {
      const { status, body: answer } = await write(path, body)
      assert.equal(status, 409)
      assert.match(answer.message, /changed since this page showed it, so nothing was saved/)
    }
    assert.deepEqual(api.get('crews', 'orders').spec, { parallel: 2, schedules: [odd, deps] })
    assert.equal(api.get('problems', 'shop').spec.releaseCadence, undefined)
  })

  it('never removes another schedule than was read when the list moves just before the write', async () => {
    api.changeBeforeNextWrite('crews', 'orders', (crew) => {
      const generation = crew.metadata.generation + 1
      return { ...crew, metadata: { ...crew.metadata, generation }, spec: { ...crew.spec, schedules: [deps] } }
    })
    const { status } = await write('crews/orders', [test(FIRST, odd), remove(FIRST)])
    assert.equal(status, 409)
    assert.deepEqual(api.get('crews', 'orders').spec.schedules, [deps])
  })

  it('passes none of it where changes are off, or nobody is signed in', async () => {
    for (const actions of [undefined, 'oidc']) {
      const at = await serve(actions)
      for (const [path, body] of [
        ['problems/shop', [test(CADENCE, null), add(CADENCE, weekly)]],
        ['crews/orders', [test(CADENCE, null), add(CADENCE, weekly)]],
        ['crews/orders', [test(FIRST, odd), remove(FIRST)]],
      ])
        assert.ok([401, 403, 405].includes((await write(path, body, at)).status), `${actions} ${path}`)
    }
    assert.deepEqual(api.writes, [])
  })

  it('passes none of it on another kind of thing', async () => {
    assert.equal((await write('problems/shop', [test(FIRST, deps), remove(FIRST)])).status, 403)
    assert.equal((await write('units/orders', [test(CADENCE, null), add(CADENCE, daily)])).status, 403)
  })
})
