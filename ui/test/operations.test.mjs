// What a part promises (#994, spec.operations): the one write behind Backups and recovery, against the fake API.

import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { after, before, beforeEach, describe, it } from 'node:test'
import { parse } from 'yaml'
import { createServer, resolveUpstream } from '../server.mjs'
import { fakeApi, listen } from './fakeApi.mjs'

const NS = 'webshop'
const PATH = `/apis/factory.thopus.io/v1beta1/namespaces/${NS}/units/receipts`
const JSON_PATCH = 'application/json-patch+json'
const at = (path) => `/spec/operations/${path}`
const test = (path, value) => ({ op: 'test', path: at(path), value })
const add = (path, value) => ({ op: 'add', path: at(path), value })
const remove = (path) => ({ op: 'remove', path: at(path) })

describe('what a part promises (#994)', () => {
  let api
  let ui
  let base
  const log = []

  before(async () => {
    api = fakeApi(NS)
    ui = createServer({
      distDir: '.',
      upstream: resolveUpstream({ K8S_API: await listen(api.server) }),
      log: (line) => log.push(line),
      actions: 'service-account',
    })
    base = await listen(ui)
  })
  after(async () => {
    for (const server of [ui, api.server]) {
      server.closeAllConnections()
      await new Promise((r) => server.close(r))
    }
  })
  beforeEach(() => {
    api.writes.length = 0
    log.length = 0
  })

  const store = (operations, metadata = {}) =>
    api.add('units', {
      kind: 'Unit',
      metadata: { name: 'receipts', namespace: NS, generation: 3, ...metadata },
      spec: { type: 'service', deploy: [{ target: 'prod' }], ...(operations && { operations }) },
    })
  const now = () => api.get('units', 'receipts').spec
  const put = (body, { type = JSON_PATCH, query = '' } = {}) =>
    fetch(`${base}/k8s${PATH}${query}`, {
      method: 'PATCH',
      headers: { 'content-type': type },
      body: JSON.stringify(body),
    })

  it('sets the first promise of a part, and changes only what the page changed', async () => {
    store()
    assert.equal((await put([test('recovery/rpo', null), add('recovery/rpo', '15m')])).status, 200)
    assert.deepEqual(now().operations, { recovery: { rpo: '15m' } })
    // Written by hand beside it, one as the page has no choice for it.
    store({ backups: { retentionDays: 41, copyToRegion: '' }, recovery: { rpo: '90m', rto: '36h' } })
    const body = [
      test('recovery/rto', '36h'),
      test('alerts/email', null),
      add('recovery/rto', '1d'),
      add('alerts/email', 'ops@webshop.example'),
    ]
    assert.equal((await put(body)).status, 200)
    assert.deepEqual(now(), {
      type: 'service',
      deploy: [{ target: 'prod' }],
      operations: {
        backups: { retentionDays: 41, copyToRegion: '' },
        recovery: { rpo: '90m', rto: '1d' },
        alerts: { email: 'ops@webshop.example' },
      },
    })
    assert.deepEqual(api.writes.at(-1).body[0], { op: 'test', path: '/metadata/generation', value: 3 })
    assert.ok(!log.join().includes('ops@'), 'no address in the log')
  })

  it('takes one away, and the whole block with the last', async () => {
    store({ backups: { retentionDays: 0 }, recovery: { rpo: '15m' } })
    assert.equal((await put([test('backups/retentionDays', 0), remove('backups/retentionDays')])).status, 200)
    assert.deepEqual(now().operations, { recovery: { rpo: '15m' } })
    assert.equal((await put([test('recovery/rpo', '15m'), remove('recovery/rpo')])).status, 200)
    assert.ok(!('operations' in now()))
  })

  it('reads an empty text written by hand as none', async () => {
    store({ alerts: { email: '' } })
    assert.equal((await put([test('alerts/email', null), add('alerts/email', 'a@b')])).status, 200)
    assert.deepEqual(now().operations, { alerts: { email: 'a@b' } })
  })

  it('never undoes what somebody else set, before the write or during it, and keeps another promise', async () => {
    const body = [test('recovery/rpo', '1h'), add('recovery/rpo', '15m')]
    store({ recovery: { rpo: '4h' } })
    const res = await put(body)
    assert.equal(res.status, 409)
    assert.match((await res.json()).message, /What receipts promises changed since this page showed it/)
    assert.equal(api.writes.length, 0)

    const during = async (operations) => {
      store({ recovery: { rpo: '1h' } })
      api.changeBeforeNextWrite('units', 'receipts', (unit) => {
        unit.metadata.generation++
        unit.spec.operations = operations
        return unit
      })
      return (await put(body)).status
    }
    assert.equal(await during({ recovery: { rpo: '2h' } }), 409)
    assert.deepEqual(now().operations, { recovery: { rpo: '2h' } })
    assert.equal(await during({ recovery: { rpo: '1h', rto: '8h' } }), 200)
    assert.deepEqual(now().operations, { recovery: { rpo: '15m', rto: '8h' } })
  })

  it('takes no change of a part that is being removed', async () => {
    store({}, { deletionTimestamp: '2026-06-01T12:00:00Z' })
    const res = await put([test('recovery/rpo', null), add('recovery/rpo', '15m')])
    assert.equal(res.status, 409)
    assert.match((await res.json()).message, /is being removed, so nothing was saved/)
    assert.equal(api.writes.length, 0)
  })

  it('passes each field the CRD has, and refuses every other field, value, shape and path, unwritten', async () => {
    const crd = parse(
      readFileSync(new URL('../../config/crd/bases/factory.thopus.io_units.yaml', import.meta.url), 'utf8'),
    )
    const version = crd.spec.versions.find((v) => v.name === 'v1beta1')
    const groups = version.schema.openAPIV3Schema.properties.spec.properties.operations.properties
    for (const [group, { properties }] of Object.entries(groups))
      for (const [field, { type }] of Object.entries(properties)) {
        store()
        const value = type === 'integer' ? 90 : 'x'
        const path = `${group}/${field}`
        assert.equal((await put([test(path, null), add(path, value)])).status, 200, path)
      }

    const rpo = 'recovery/rpo'
    const days = 'backups/retentionDays'
    for (const [why, body, options, code = 403] of [
      ['no test', [add(rpo, '1h')]],
      ['the test last', [add(rpo, '1h'), test(rpo, null)]],
      ['another path tested', [test('recovery/rto', null), add(rpo, '1h')]],
      ['the same path twice', [test(rpo, null), test(rpo, null), add(rpo, '1h'), add(rpo, '1h')]],
      ['the whole block', [test('', null), add('', {})]],
      ['a whole group', [test('recovery', null), add('recovery', { rpo: '1h' })]],
      ['a field the CRD lacks', [test('recovery/drill', null), add('recovery/drill', '1h')]],
      ['a field of every object', [test('constructor/name', null), add('constructor/name', 'x')]],
      ['nothing new', [test(rpo, '1h'), add(rpo, '1h')]],
      ['a remove of nothing', [test(rpo, null), remove(rpo)]],
      ['an empty text', [test(rpo, null), add(rpo, '')]],
      ['a time as a number', [test(rpo, null), add(rpo, 60)]],
      ['days as text', [test(days, null), add(days, '90')]],
      ['half a day', [test(days, null), add(days, 1.5)]],
      ['a replace', [test(rpo, '1h'), { op: 'replace', path: at(rpo), value: '2h' }]],
      [
        'where it goes among them',
        [test(rpo, null), { op: 'test', path: '/spec/deploy', value: [] }, add(rpo, '1h'), add(rpo, '1h')],
      ],
      ['a merge patch', { spec: { operations: {} } }, { type: 'application/merge-patch+json' }],
      ['a dry run', [test(rpo, null), add(rpo, '1h')], { query: '?dryRun=All' }, 400],
    ]) {
      store()
      api.writes.length = 0
      assert.equal((await put(body, options)).status, code, why)
      assert.equal(api.writes.length, 0, why)
    }
  })
})
