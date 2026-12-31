// Removing a whole project (#994, settings-remove-project.mjs), against a fake API that keeps what has a
// finalizer and refuses the delete of a namespace not made in the UI: the order, one step after another;
// no namespace deleted while an app, part, test machine or outside agent is left, or none could be read;
// none without the label; and a removal that is cut short goes on, for anybody who may.

import assert from 'node:assert/strict'
import { randomBytes } from 'node:crypto'
import { after, before, beforeEach, describe, it } from 'node:test'
import { SECRET } from '../account.mjs'
import { createServer, resolveUpstream } from '../server.mjs'
import { fakeApi, listen } from './fakeApi.mjs'

const NS = 'shop'
const ME = 'thopus:owner'
const REMOVING = 'factory.thopus.io/removing'
const API = `/apis/factory.thopus.io/v1beta1/namespaces/${NS}`
const SPACE = `/api/v1/namespaces/${NS}`
const LEFT = ['problems', 'units', 'testenvironments', 'agents']

describe('removing a project (#994)', () => {
  let api
  let ui
  let base
  let session
  const logs = []

  before(async () => {
    api = fakeApi('webshop')
    ui = createServer({
      distDir: '/nonexistent',
      upstream: resolveUpstream({ K8S_API: await listen(api.server) }),
      log: (line) => logs.push(line),
      actions: 'account',
      account: { namespace: 'thopus-system' },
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
  })
  after(async () => {
    for (const server of [ui, api.server]) {
      server.closeAllConnections()
      await new Promise((r) => server.close(r))
    }
  })

  /** Puts an object there, made before the removal begins unless `more` says otherwise. */
  const add = (plural, name, spec = {}, more = {}) =>
    api.add(plural, {
      metadata: { name, namespace: NS, uid: `uid-${name}`, creationTimestamp: '2026-07-01T10:00:00Z', ...more },
      spec,
    })
  const things = () =>
    LEFT.flatMap((plural) => ['store', 'api', 'macs', 'laptop', 'late', 'fast'].map((n) => [plural, n]))
  beforeEach(() => {
    for (const [plural, name] of things()) if (api.get(plural, name, NS)) api.remove(plural, name, NS)
    api.grantSettings(ME)
    api.addSpace(NS, { labels: { 'factory.thopus.io/made-in': 'ui' }, open: true })
    add('projects', NS, { starter: 'Default' })
    api.writes.length = 0
    logs.length = 0
  })

  const send = async (step, body, headers = {}) => {
    const res = await fetch(`${base}/ui/settings/${NS}/${step}`, {
      method: 'POST',
      headers: { 'content-type': 'application/json', 'x-thopus-session': session, ...headers },
      body: JSON.stringify(body),
    })
    return { status: res.status, body: await res.json() }
  }
  const YES = { uid: `uid-${NS}`, name: NS, apps: [] }
  const begin = (apps = [], more) => send('remove', { ...YES, apps, ...more })
  const goOn = () => send('go-on', { uid: YES.uid })
  const project = () => api.get('projects', NS, NS)
  /** What was really deleted, in order. */
  const deleted = () =>
    api.writes.filter((w) => w.method === 'DELETE' && !w.body.dryRun).map((w) => w.path.replace(`${API}/`, ''))
  const refused = async (answer, code, words) => {
    const { status, body } = await answer
    assert.equal(status, code, body.message)
    assert.match(body.message, words)
    assert.deepEqual(deleted(), [])
    assert.ok(api.spaces.has(NS))
    return body
  }

  it('removes what the operator cleans up first, and the namespace once none is left', async () => {
    add('problems', 'store', { displayName: 'The store' })
    add(
      'units',
      'api',
      {},
      {
        ownerReferences: [{ uid: 'uid-store' }],
        finalizers: ['factory.thopus.io/unit-agents'],
      },
    )
    add('testenvironments', 'macs', {}, { finalizers: ['factory.thopus.io/test-environment-leases'] })
    add('agents', 'laptop', { harness: 'external' })
    add('agents', 'fast', { harness: 'codex' })

    const first = await begin(['uid-store'])
    assert.equal(first.status, 200, first.body.message)
    assert.equal(first.body.state, 'waiting')
    // A part goes with its app, an agent that works in thopus with the namespace.
    assert.deepEqual(deleted(), ['problems/store', 'testenvironments/macs', 'agents/laptop'])
    assert.ok(api.writes.every((w) => w.as === ME))
    assert.equal(api.writes[0].path, SPACE)
    assert.deepEqual(api.writes[0].body.dryRun, ['All'])
    assert.ok(Date.parse(project().metadata.annotations[REMOVING]))
    const app = api.writes.find((w) => w.path === `${API}/problems/store`)
    assert.equal(app.body.propagationPolicy, 'Foreground')
    assert.equal(app.body.preconditions.uid, 'uid-store')

    const second = await goOn()
    assert.deepEqual(
      second.body.left.map(({ what, title, waits, until }) => [what, title, waits, Boolean(until)]),
      [
        ['app', 'The store', undefined, false],
        ['part', 'api', 'git', true],
        ['machines', 'macs', 'machines', true],
      ],
    )
    // Nothing twice, and no namespace.
    assert.equal(deleted().length, 3)

    api.release('units', 'api', NS)
    assert.deepEqual(
      (await goOn()).body.left.map((l) => l.what),
      ['machines'],
    )
    assert.ok(api.spaces.has(NS))
    api.release('testenvironments', 'macs', NS)
    assert.deepEqual((await goOn()).body, { state: 'closing', left: [] })
    const last = api.writes.at(-1)
    assert.deepEqual(
      [last.path, last.as, last.body.preconditions],
      [SPACE, ME, { uid: `uid-of-${NS}`, resourceVersion: '1' }],
    )
    assert.equal(project(), undefined)
    assert.deepEqual((await goOn()).body, { state: 'gone', left: [] })
    assert.match(logs.at(-1), /remove namespace shop as thopus:owner/)
  })

  it('goes on where it was cut short, with nothing but what is there', async () => {
    add('problems', 'store')
    add('units', 'api')
    // The cluster refuses the second delete: the first app is gone, the rest stays.
    api.refuseWrite((w) => w.method === 'DELETE' && w.path.endsWith('/units/api'), 'not now')
    const cut = await begin(['uid-store'])
    assert.deepEqual([cut.status, cut.body.details.step], [403, 'remove'])
    assert.ok(api.spaces.has(NS) && project().metadata.annotations[REMOVING])
    assert.equal((await goOn()).body.state, 'waiting')
    assert.equal((await goOn()).body.state, 'closing')
    assert.equal(project(), undefined)
  })

  it('deletes no namespace while one of each is left', async () => {
    for (const [plural, name, spec] of [
      ['problems', 'store', {}],
      ['units', 'api', {}],
      ['testenvironments', 'macs', {}],
      ['agents', 'laptop', { harness: 'external' }],
    ]) {
      add('projects', NS, { starter: 'Default' })
      add(plural, name, spec, { finalizers: ['example.com/held'] })
      await begin([`uid-${name}`])
      const { body } = await goOn()
      assert.deepEqual([body.state, body.left.length], ['waiting', 1], plural)
      assert.ok(api.spaces.has(NS), plural)
      api.release(plural, name, NS)
    }
  })

  it('leaves what was made after the yes, and says so, until somebody begins again or keeps the project', async () => {
    await begin()
    // An empty project goes at once, so this one is marked by hand.
    add('projects', NS, { starter: 'Default' }, { annotations: { [REMOVING]: '2026-07-02T10:00:00Z' } })
    api.addSpace(NS, { labels: { 'factory.thopus.io/made-in': 'ui' }, open: true })
    api.writes.length = 0
    add('problems', 'late', {}, { creationTimestamp: '2026-07-02T10:00:01Z' })
    const { body } = await goOn()
    assert.deepEqual(
      [body.state, body.left],
      ['waiting', [{ what: 'app', uid: 'uid-late', title: 'late', fresh: true }]],
    )
    assert.deepEqual(deleted(), [])
    await refused(begin(), 409, /made the app late here meanwhile/)

    const kept = await send('keep', { uid: YES.uid })
    assert.equal(kept.status, 200)
    assert.equal(project().metadata.annotations?.[REMOVING], undefined)
    await refused(goOn(), 409, /isn’t being removed any more/)

    assert.equal((await begin(['uid-late'])).status, 200)
    assert.deepEqual(deleted(), ['problems/late'])
  })

  it('removes no namespace that wasn’t made for a project, and touches nothing in it', async () => {
    add('problems', 'store')
    api.addSpace(NS, { open: true })
    await refused(begin(['uid-store']), 403, /whoever runs the cluster removes it/)
    // Nor for somebody the policy lets pass.
    api.addSpace(NS, { open: true, admins: [ME] })
    await refused(begin(['uid-store']), 403, /whoever runs the cluster removes it/)
    assert.equal(project().metadata.annotations, undefined)
    // Nor when the label is lost on the way.
    add('projects', NS, { starter: 'Default' }, { annotations: { [REMOVING]: '2026-07-02T10:00:00Z' } })
    api.remove('problems', 'store', NS)
    await refused(goOn(), 403, /whoever runs the cluster removes it/)
  })

  it('keeps a project of the install, and one that isn’t what the page showed', async () => {
    add('problems', 'store')
    await refused(begin(), 409, /made the app store here meanwhile/)
    await refused(begin(['uid-store'], { uid: 'another' }), 409, /another project by now/)
    await refused(begin(['uid-store'], { name: 'shops' }), 422, /Type shop to remove it/)
    await refused(send('remove', { uid: YES.uid, name: NS }), 422, /./)
    await refused(begin(['uid-store'], { force: true }), 400, /nothing else/)
    await refused(goOn(), 409, /isn’t being removed/)
    add('projects', NS)
    await refused(begin(['uid-store']), 403, /wasn’t made on this page/)
  })

  it('takes it from nobody else', async () => {
    assert.equal((await send('remove', YES, { 'x-thopus-session': '' })).status, 401)
    assert.equal((await send('remove', YES, { origin: 'https://elsewhere.example.com' })).status, 403)
    api.grantSettings(ME, false)
    add('problems', 'store')
    const body = await refused(begin(['uid-store']), 403, /cannot delete/)
    assert.equal(body.details.step, 'remove')
    assert.equal(project().metadata.annotations, undefined)
  })

  // The last one: the fake API answers no list of units after it.
  it('counts a list it can’t read as something left', async () => {
    add('projects', NS, { starter: 'Default' }, { annotations: { [REMOVING]: '2026-07-02T10:00:00Z' } })
    add('problems', 'store')
    api.refuse('units')
    const body = await refused(goOn(), 403, /./)
    assert.equal(body.details.step, 'read')
  })
})
