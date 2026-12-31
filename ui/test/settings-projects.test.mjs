// The projects of Settings (#945, settings-projects.mjs), against a fake API that keeps the
// policies: what a new one writes and in which order, a name that is taken, the cluster's or
// somebody else's, a second try after a first that stopped half way, the daily budget
// and another try of the setup; and that nothing else of a project or a namespace is reached.

import assert from 'node:assert/strict'
import { randomBytes } from 'node:crypto'
import { after, before, beforeEach, describe, it } from 'node:test'
import { SECRET } from '../account.mjs'
import { createServer, resolveUpstream } from '../server.mjs'
import { fakeApi, listen } from './fakeApi.mjs'

const NS = 'webshop'
const ME = 'thopus:owner'
const LABELS = { 'factory.thopus.io/made-in': 'ui', 'factory.thopus.io/shared-secrets': 'true' }
const RETRY = 'factory.thopus.io/retry'

describe('projects in Settings (#945)', () => {
  let api
  let ui
  let base
  let session
  const logs = []

  before(async () => {
    api = fakeApi(NS)
    ui = createServer({
      distDir: '/nonexistent',
      upstream: resolveUpstream({ K8S_API: await listen(api.server) }),
      log: (line) => logs.push(line),
      actions: 'account',
      account: { namespace: 'thopus-system' },
      settingsWait: { made: 200, there: 100, every: 10 },
    })
    base = (await listen(ui)).replace('127.0.0.1', 'localhost')
    api.addSecret('thopus-system', SECRET)
    await fetch(`${base}/ui/session`)
    const code = Buffer.from(api.secrets.get(`thopus-system/${SECRET}`).data['setup-code'], 'base64').toString()
    const claim = await fetch(`${base}/ui/account/claim`, {
      method: 'POST',
      headers: { 'content-type': 'application/json' },
      body: JSON.stringify({ code, password: randomBytes(18).toString('base64url') }),
    })
    session = (await claim.json()).token
    api.grantSettings(ME)
  })
  after(async () => {
    for (const server of [ui, api.server]) {
      server.closeAllConnections()
      await new Promise((r) => server.close(r))
    }
  })
  beforeEach(() => {
    if (api.get('projects', 'shop', 'shop')) api.remove('projects', 'shop', 'shop')
    api.spaces.clear()
    api.holdNamespaces(false)
    api.grantSettings(ME)
    api.add('projects', { kind: 'Project', metadata: { name: NS, namespace: NS }, spec: {} })
    api.writes.length = 0
    logs.length = 0
  })

  const send = async (method, path, body, headers = {}) => {
    const res = await fetch(`${base}/ui/settings${path}`, {
      method,
      headers: { 'content-type': 'application/json', 'x-thopus-session': session, ...headers },
      body: JSON.stringify(body),
    })
    const text = await res.text()
    return { status: res.status, text, body: text ? JSON.parse(text) : undefined }
  }
  const make = (body, headers) => send('POST', '', body, headers)
  const shop = () => api.get('projects', 'shop', 'shop')
  const refused = async (body, code, step, words) => {
    const got = await make(body)
    assert.deepEqual([got.status, got.body.details?.step], [code, step], got.text)
    assert.match(got.body.message, words)
    assert.equal(shop(), undefined)
  }

  it('makes a namespace with both labels, then a project with the starter, as the person', async () => {
    const got = await make({ name: 'shop', displayName: 'The shop', dailyBudgetUSD: 20 })
    assert.equal(got.status, 201, got.text)
    assert.deepEqual(got.body, { name: 'shop' })
    assert.deepEqual(
      api.writes.map((w) => [w.method, w.path, w.as]),
      [
        ['POST', '/api/v1/namespaces', ME],
        ['POST', '/apis/factory.thopus.io/v1beta1/namespaces/shop/projects', ME],
      ],
    )
    assert.deepEqual(api.writes[0].body.metadata, { name: 'shop', labels: LABELS })
    assert.deepEqual(shop().spec, { displayName: 'The shop', dailyBudgetUSD: 20, starter: 'Default' })
  })

  it('leaves out what was not given', async () => {
    assert.equal((await make({ name: 'shop' })).status, 201)
    assert.deepEqual(shop().spec, { starter: 'Default' })
  })

  it('refuses a name in a sentence before anything is made', async () => {
    for (const [name, words] of [
      ['Shop!', /small letters/],
      ['-shop', /starts and ends/],
      ['a'.repeat(41), /at most 40/],
      ['my--shop', /two - in a row/],
      ['kube-shop', /cluster keeps the name kube-shop/],
      ['openshift-shop', /cluster keeps/],
      ['default', /cluster keeps/],
    ])
      await refused({ name }, 422, 'form', words)
    await refused({ displayName: 'Shop' }, 422, 'form', /needs name/)
    assert.equal(api.writes.length, 0)
  })

  it('takes no field but its own, and only whole dollars', async () => {
    for (const more of [{ starter: 'Default' }, { labels: {} }, { namespace: 'x' }, { spec: {} }])
      await refused({ name: 'shop', ...more }, 400, 'form', /nothing else/)
    for (const dailyBudgetUSD of [0, -1, 1.5, '20', null, 1e9])
      await refused({ name: 'shop', dailyBudgetUSD }, 422, 'form', /whole US dollars/)
    assert.equal(api.writes.length, 0)
  })

  it('says whose project has the name', async () => {
    const got = await make({ name: NS })
    assert.equal(got.status, 409)
    assert.match(got.body.message, /There is a project webshop already.*in the list/)
    api.add('projects', { kind: 'Project', metadata: { name: 'theirs', namespace: 'theirs' }, spec: {} })
    api.keepProject('theirs')
    const other = await make({ name: 'theirs' })
    assert.equal(other.status, 409)
    assert.match(other.body.message, /Somebody else’s project has the name theirs/)
    assert.equal(api.writes.length, 0)
  })

  it('makes no project in a namespace that something else has', async () => {
    api.addSpace('shop')
    await refused({ name: 'shop' }, 409, 'form', /Something else on this cluster has the name shop.*Choose another/)
    // Who runs the cluster may write everywhere, and sees what it is.
    api.addSpace('shop', { open: true, readers: [ME] })
    await refused({ name: 'shop' }, 409, 'form', /^Something else on this cluster has the name shop\. Choose another$/)
    api.addSpace('shop', { labels: LABELS, open: true, readers: [ME], metadata: { deletionTimestamp: 'now' } })
    await refused({ name: 'shop' }, 409, 'form', /still going away/)
    assert.ok(api.writes.every((w) => w.path === '/api/v1/namespaces'))
  })

  it('waits until the operator let the person in', async () => {
    api.holdNamespaces()
    const going = make({ name: 'shop' })
    setTimeout(() => api.letIn('shop'), 60)
    assert.equal((await going).status, 201)
    assert.ok(shop())
  })

  it('says when the operator never did, and the same name goes on from there', async () => {
    api.holdNamespaces()
    await refused({ name: 'shop' }, 504, 'opened', /no right in shop/)
    assert.ok(api.spaces.has('shop'))
    // Still closed: this could be somebody else's, so it says both.
    await refused({ name: 'shop' }, 409, 'form', /If you made shop here a moment ago/)
    api.letIn('shop')
    assert.equal((await make({ name: 'shop' })).status, 201)
  })

  it('goes on after a refusal at either step', async () => {
    api.refuseWrite((w) => w.path === '/api/v1/namespaces', 'no')
    await refused({ name: 'shop' }, 403, 'place', /^no$/)
    assert.equal(api.spaces.size, 0)
    api.refuseWrite((w) => w.path.endsWith('/projects'), 'no')
    await refused({ name: 'shop' }, 403, 'project', /^no$/)
    assert.ok(api.spaces.has('shop'))
    assert.equal((await make({ name: 'shop' })).status, 201)
    // A third press finds the project.
    assert.equal((await make({ name: 'shop' })).status, 409)
  })

  it('makes nothing for who may not', async () => {
    api.grantSettings(ME, false)
    await refused({ name: 'shop' }, 403, 'place', /cannot create/)
    const out = await make({ name: 'shop' }, { 'x-thopus-session': '' })
    assert.equal(out.status, 401)
    assert.equal((await make({ name: 'shop' }, { origin: 'https://evil.example' })).status, 403)
    assert.equal(api.spaces.size, 0)
  })

  it('sets the daily budget and takes it away, and nothing else of a project', async () => {
    const budget = (body) => send('PATCH', `/${NS}`, body)
    assert.equal((await budget({ dailyBudgetUSD: 25 })).status, 200)
    assert.deepEqual(api.writes[0].body, { spec: { dailyBudgetUSD: 25 } })
    assert.equal(api.get('projects', NS).spec.dailyBudgetUSD, 25)
    assert.equal((await budget({ dailyBudgetUSD: null })).status, 200)
    assert.equal(api.get('projects', NS).spec.dailyBudgetUSD, undefined)
    api.writes.length = 0
    for (const body of [{}, { dailyBudgetUSD: 0 }, { dailyBudgetUSD: '5' }])
      assert.equal((await budget(body)).status, 422)
    assert.equal((await budget({ dailyBudgetUSD: 5, starter: 'Default' })).status, 400)
    assert.equal(api.writes.length, 0)
    api.grantSettings(ME, false)
    const no = await budget({ dailyBudgetUSD: 5 })
    assert.deepEqual([no.status, no.body.details], [403, { step: 'entry' }])
  })

  describe('the house rules (#994)', () => {
    const RULES = { preferences: ['Keep it small', 'By hand,\nover two lines'], license: 'MIT', layout: 'monorepo' }
    const rules = (seen, next, more = {}) => send('POST', `/${NS}/house-rules`, { uid: 'u1', seen, next, ...more })
    const spec = () => api.get('projects', NS).spec
    const start = (metadata = {}) =>
      api.add('projects', {
        kind: 'Project',
        metadata: { name: NS, namespace: NS, uid: 'u1', ...metadata },
        spec: { ...RULES, displayName: 'Webshop', dailyBudgetUSD: 20 },
      })
    beforeEach(() => start())

    it('changes each of the four, and leaves the rest of the project', async () => {
      const next = {
        preferences: ['Test first', RULES.preferences[1]],
        license: 'Apache-2.0',
        layout: 'multirepo',
        templateDrafts: 'Off',
      }
      const got = await rules({ ...RULES, templateDrafts: null }, next)
      assert.equal(got.status, 200, got.text)
      assert.deepEqual(spec(), { ...next, displayName: 'Webshop', dailyBudgetUSD: 20 })
      assert.equal(api.writes.length, 1)
      assert.equal(api.writes[0].as, ME)
      assert.deepEqual(api.writes[0].body.spec, next)
      const away = { preferences: [], license: null, layout: null, templateDrafts: null }
      assert.equal((await rules(next, away)).status, 200)
      assert.deepEqual(spec(), { displayName: 'Webshop', dailyBudgetUSD: 20 })
      // None is none, however it is written.
      assert.equal((await rules({ preferences: null }, { preferences: ['One'] })).status, 200)
    })

    it('takes no other field, and no request that isn’t whole', async () => {
      const seen = { license: 'MIT' }
      const next = { license: 'ISC' }
      for (const [body, code] of [
        [[seen, { ...next, dailyBudgetUSD: 5 }], 400],
        [
          [
            { ...seen, starter: null },
            { ...next, starter: 'Default' },
          ],
          400,
        ],
        [[seen, next, { spec: {} }], 400],
        [[seen, next, { uid: undefined }], 422],
        [[seen, {}], 422],
        [[{}, next], 422],
        [[{ ...seen, layout: 'monorepo' }, next], 422],
        [[seen, { license: 'not a licence' }], 422],
        [[seen, { license: 7 }], 422],
        [[{ layout: 'monorepo' }, { layout: 'both' }], 422],
        [[{ templateDrafts: null }, { templateDrafts: true }], 422],
      ])
        assert.equal((await rules(...body)).status, code, JSON.stringify(body))
      assert.equal(api.writes.length, 0)
    })

    it('takes 20 lines of 300 characters, each on one line', async () => {
      const to = (preferences) => rules({ preferences: RULES.preferences }, { preferences })
      for (const list of [
        Array(21).fill('x'),
        ['x'.repeat(301)],
        ['  '],
        [''],
        [7],
        'one',
        ['two\nlines of my own'],
        ['By hand,\nover three lines'],
      ])
        assert.equal((await to(list)).status, 422, JSON.stringify(list).slice(0, 60))
      assert.equal(api.writes.length, 0)
      // As the cluster counts: 300 characters, each of them two in JavaScript.
      assert.equal((await to(Array(20).fill('🌱'.repeat(300)))).status, 200)
    })

    it('lets nobody undo what somebody else set meanwhile', async () => {
      // Two people, each another rule: both stay.
      assert.equal((await rules({ license: 'MIT' }, { license: 'ISC' })).status, 200)
      assert.equal((await rules({ layout: 'monorepo' }, { layout: 'multirepo' })).status, 200)
      assert.deepEqual([spec().license, spec().layout], ['ISC', 'multirepo'])
      // The same rule: the second hears of it, and none of theirs is written.
      const late = await rules({ license: 'MIT', layout: 'multirepo' }, { license: 'GPL-3.0-only', layout: 'monorepo' })
      assert.deepEqual([late.status, late.body.details], [409, { step: 'form' }])
      assert.match(late.body.message, /Somebody changed the licence while this was open, so nothing was saved/)
      assert.deepEqual([spec().license, spec().layout], ['ISC', 'multirepo'])
    })

    it('looks again when something is written in between', async () => {
      // A status, which is no reason to refuse a person.
      api.changeBeforeNextWrite('projects', NS)
      assert.equal((await rules({ license: 'MIT' }, { license: 'ISC' })).status, 200)
      assert.equal(spec().license, 'ISC')
      // The same rule, a moment before the write.
      api.changeBeforeNextWrite('projects', NS, (p) => ({ ...p, spec: { ...p.spec, license: 'Unlicense' } }))
      const late = await rules({ license: 'ISC' }, { license: 'MIT' })
      assert.equal(late.status, 409)
      assert.equal(spec().license, 'Unlicense')
    })

    it('changes nothing of a project that is being removed, is gone or is another', async () => {
      const change = () => rules({ license: 'MIT' }, { license: 'ISC' })
      start({ annotations: { 'factory.thopus.io/removing': '2026-12-30T10:00:00Z' } })
      const going = await change()
      assert.equal(going.status, 409)
      assert.match(going.body.message, /is being removed, so nothing was saved/)
      start({ deletionTimestamp: '2026-12-30T10:00:00Z' })
      assert.equal((await change()).status, 409)
      start({ uid: 'u2' })
      assert.match((await change()).body.message, /is another project by now/)
      assert.equal(
        (await send('POST', '/nowhere/house-rules', { uid: 'u', seen: { layout: null }, next: { layout: null } }))
          .status,
        404,
      )
      assert.equal(api.writes.length, 0)
    })

    it('is for who may change settings alone, from the page itself', async () => {
      const body = { uid: 'u1', seen: { license: 'MIT' }, next: { license: 'ISC' } }
      const out = await send('POST', `/${NS}/house-rules`, body, { 'x-thopus-session': '' })
      assert.equal(out.status, 401)
      assert.equal((await send('POST', `/${NS}/house-rules`, body, { origin: 'https://evil.example' })).status, 403)
      assert.equal((await send('PATCH', `/${NS}/house-rules`, body)).status, 405)
      api.grantSettings(ME, false)
      const no = await send('POST', `/${NS}/house-rules`, body)
      assert.deepEqual([no.status, no.body.details], [403, { step: 'entry' }])
      assert.equal(spec().license, 'MIT')
    })
  })

  it('tries the setup again after a failure alone, with a new value each time', async () => {
    const again = (body = {}) => send('POST', `/${NS}/retry`, body)
    const started = (status, reason) =>
      api.modify('projects', {
        ...api.get('projects', NS),
        status: { conditions: [{ type: 'Started', status, reason }] },
      })
    for (const args of [[], ['False', 'Starting'], ['True', 'Started']]) {
      if (args.length) started(...args)
      assert.equal((await again()).status, 409)
    }
    assert.equal(api.writes.length, 0)
    const seen = new Set()
    for (const args of [
      ['False', 'StartFailed'],
      ['True', 'UpdateFailed'],
    ]) {
      started(...args)
      assert.equal((await again()).status, 200)
      seen.add(api.get('projects', NS).metadata.annotations[RETRY])
      await new Promise((r) => setTimeout(r, 2))
    }
    assert.equal(seen.size, 2)
    assert.equal((await again({ value: 'x' })).status, 400)
    assert.equal((await send('POST', '/nowhere/retry', {})).status, 404)
  })
})
