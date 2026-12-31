// The tools whose alerts a project takes (#994, settings-alerts.mjs), against a fake API that keeps the CRD's rules:
// each of the three connected in the order that leaves nothing half made, a new word for the one the page showed,
// two people at once, a write that fails halfway, a project that is being removed and a server without an
// address; and a word in no answer, no log line and no error. Words are made at run time.

import assert from 'node:assert/strict'
import { randomBytes } from 'node:crypto'
import { after, before, beforeEach, describe, it } from 'node:test'
import { SECRET } from '../account.mjs'
import { createServer, resolveUpstream } from '../server.mjs'
import { alertsURLFromEnv } from '../settings-alerts.mjs'
import { REMOVING } from '../settings-remove-project.mjs'
import { SECRET_NOTE_PREFIX } from '../settings.mjs'
import { fakeApi, listen } from './fakeApi.mjs'

const NS = 'webshop'
const ME = 'thopus:owner'
const GROUP = `/apis/factory.thopus.io/v1beta1/namespaces/${NS}`
const ALERTS = 'https://hooks.example.com/thopus'
/** A word as the page makes it, and a client secret as Sentry does. */
const word = () => randomBytes(32).toString('base64url')
const credential = (type) => (type === 'sentry' ? { secret: randomBytes(32).toString('hex') } : { token: word() })
const CONNECT = (type = 'alertmanager', name = type) => ({ name, type, credential: credential(type) })
/** What somebody wrote by hand, which has no form. */
const BY_HAND = {
  type: 'generic',
  secretRef: { name: 'pager' },
  unitLabel: 'service',
  routes: [{ unit: 'orders-api', namespace: 'shop' }],
  commentInterval: '30m0s',
  dailyLimit: 2,
}

describe('alerts in Settings (#994)', () => {
  let api
  let bare
  let base
  let ui
  let session
  const logs = []

  before(async () => {
    api = fakeApi(NS)
    const upstream = resolveUpstream({ K8S_API: await listen(api.server) })
    const serve = (alertsURL) =>
      createServer({
        distDir: '/nonexistent',
        upstream,
        log: (line) => logs.push(line),
        actions: 'account',
        account: { namespace: 'thopus-system' },
        alertsURL,
      })
    ui = serve(ALERTS)
    bare = serve(undefined)
    base = (await listen(ui)).replace('127.0.0.1', 'localhost')
    api.addSecret('thopus-system', SECRET)
    await fetch(`${base}/ui/session`)
    const code = Buffer.from(api.secrets.get(`thopus-system/${SECRET}`).data['setup-code'], 'base64').toString()
    const claim = await fetch(`${base}/ui/account/claim`, {
      method: 'POST',
      headers: { 'content-type': 'application/json' },
      body: JSON.stringify({ code, password: word() }),
    })
    session = (await claim.json()).token
  })
  after(async () => {
    for (const server of [ui, bare, api.server]) {
      server.closeAllConnections()
      await new Promise((r) => server.close(r))
    }
  })
  const project = (annotations = {}) =>
    api.add('projects', { kind: 'Project', metadata: { name: NS, namespace: NS, annotations }, spec: {} })
  const byHand = (metadata = {}) =>
    api.add('alertsources', {
      kind: 'AlertSource',
      metadata: { name: 'pager', namespace: NS, uid: 'pager-1', ...metadata },
      spec: structuredClone(BY_HAND),
    })
  beforeEach(() => {
    api.grantSettings(ME)
    for (const key of api.secrets.keys()) if (key.startsWith(`${NS}/`)) api.secrets.delete(key)
    for (const name of ['alertmanager', 'sentry', 'generic', 'pager'])
      if (api.get('alertsources', name)) api.remove('alertsources', name)
    project()
    api.writes.length = 0
    logs.length = 0
  })

  const post = async (path, body, { headers = {}, at = base } = {}) => {
    const res = await fetch(`${at}/ui/settings/${NS}/${path}`, {
      method: 'POST',
      headers: { 'content-type': 'application/json', 'x-thopus-session': session, ...headers },
      body: JSON.stringify(body),
    })
    const text = await res.text()
    return { status: res.status, text, body: JSON.parse(text) }
  }
  const source = (name) => api.get('alertsources', name)
  const stored = () => [...api.secrets].filter(([key]) => key.startsWith(`${NS}/`)).map(([, s]) => s)
  const nowhere = (given, ...texts) => {
    const objects = ['alertmanager', 'sentry', 'generic', 'pager'].map((name) => JSON.stringify(source(name) ?? {}))
    for (const value of Object.values(given).filter((v) => v.trim()))
      for (const text of [...texts, ...logs, ...objects, JSON.stringify(api.get('projects', NS))])
        for (const form of [value, value.slice(0, 8), Buffer.from(value).toString('base64')])
          assert.ok(!text.includes(form), `the word is in ${text}`)
  }

  for (const [type, key] of [
    ['alertmanager', 'token'],
    ['sentry', 'secret'],
    ['generic', 'token'],
  ])
    it(`connects ${type}: a dry run, the note, the word, then the entry, each as the person`, async () => {
      const body = CONNECT(type)
      const got = await post('alerts', body)
      assert.equal(got.status, 201, got.text)
      assert.deepEqual(got.body, { name: type })
      assert.deepEqual(
        api.writes.map((w) => [w.method, w.path, Boolean(w.dryRun), w.as]),
        [
          ['POST', `${GROUP}/alertsources`, true, ME],
          ['PATCH', `${GROUP}/projects/${NS}`, false, ME],
          ['POST', `/api/v1/namespaces/${NS}/secrets`, false, ME],
          ['POST', `${GROUP}/alertsources`, false, ME],
        ],
      )
      const [secret] = stored()
      // For no address, so that nothing that sends a token to one can name it.
      assert.match(secret.metadata.name, /^ui-[a-f0-9]{20}$/)
      assert.deepEqual(Object.keys(secret.data), [key])
      assert.equal(Buffer.from(secret.data[key], 'base64').toString(), body.credential[key])
      assert.deepEqual(source(type).spec, { type, secretRef: { name: secret.metadata.name } })
      const notes = api.get('projects', NS).metadata.annotations
      assert.equal(notes[`${SECRET_NOTE_PREFIX}${secret.metadata.name}`], secret.metadata.name)
      nowhere(body.credential, got.text)
      assert.equal(logs.length, 1)
    })

  it('takes the fields it knows, a word only as the page makes it, and nothing else', async () => {
    for (const [body, status] of [
      [{ ...CONNECT(), routes: [] }, 400],
      [{ ...CONNECT(), type: 'pagerduty' }, 422],
      [{ ...CONNECT(), name: 'Alert Manager' }, 422],
      [{ ...CONNECT(), name: '../projects' }, 422],
      [{ ...CONNECT(), name: undefined }, 422],
      [{ ...CONNECT(), credential: undefined }, 422],
      [{ ...CONNECT(), credential: { token: word().slice(0, 12) } }, 422],
      [{ ...CONNECT(), credential: { token: `${word()} ${word()}` } }, 422],
      [{ ...CONNECT(), credential: { secret: word() } }, 400],
      [{ ...CONNECT('sentry'), credential: { token: word() } }, 400],
      [{ ...CONNECT('sentry'), credential: { secret: ' ' } }, 422],
    ]) {
      const got = await post('alerts', body)
      assert.equal(got.status, status, got.text)
      nowhere(body.credential ?? {}, got.text)
    }
    assert.equal(api.writes.length, 0)
    assert.equal((await post('alerts/pager/routes', {})).status, 404)
    assert.equal((await post('alerts', CONNECT(), { headers: { origin: 'https://evil.example' } })).status, 403)
    assert.equal((await post('alerts', CONNECT(), { headers: { 'x-thopus-session': '' } })).status, 401)
  })

  it('stores nothing for a name that is taken, or for a person without the right', async () => {
    byHand()
    const body = CONNECT('alertmanager', 'pager')
    const taken = await post('alerts', body)
    assert.deepEqual([taken.status, taken.body.details], [409, { step: 'check' }])
    nowhere(body.credential, taken.text)
    api.grantSettings(ME, false)
    const got = await post('alerts', CONNECT())
    assert.deepEqual([got.status, got.body.details], [403, { step: 'check' }])
    assert.deepEqual(source('pager').spec, BY_HAND)
    assert.equal(stored().length, 0)
  })

  it('gives a new word, and leaves what somebody wrote by hand as it is', async () => {
    byHand()
    const given = { token: word() }
    const got = await post('alerts/pager/word', { uid: 'pager-1', generation: 1, credential: given })
    assert.equal(got.status, 200, got.text)
    const [secret] = stored()
    assert.deepEqual(source('pager').spec, { ...BY_HAND, secretRef: { name: secret.metadata.name } })
    assert.equal(Buffer.from(secret.data.token, 'base64').toString(), given.token)
    nowhere(given, got.text)
  })

  it('gives no word to one that somebody else changed: two people at once don’t undo each other', async () => {
    byHand()
    const first = await post('alerts/pager/word', { uid: 'pager-1', generation: 1, credential: { token: word() } })
    assert.equal(first.status, 200, first.text)
    const kept = source('pager').spec.secretRef.name
    const second = await post('alerts/pager/word', { uid: 'pager-1', generation: 1, credential: { token: word() } })
    assert.deepEqual([second.status, second.body.details], [409, { step: 'form' }])
    assert.match(second.body.message, /^Somebody changed it while this was open/)
    assert.equal(stored().length, 1)

    // In between, after the dry run passed: the other one's word stays, and the page says so.
    const { uid, generation } = source('pager').metadata
    let n = 0
    api.refuseWrite(({ path, dryRun }) => {
      if (path.endsWith('/alertsources/pager') && !dryRun && !n++) {
        const now = structuredClone(source('pager'))
        now.metadata.generation++
        api.modify('alertsources', { ...now, spec: { ...now.spec, dailyLimit: 1 } })
      }
      return false
    }, 'unused')
    const given = { token: word() }
    const late = await post('alerts/pager/word', { uid, generation, credential: given })
    assert.equal(late.status, 409, late.text)
    assert.match(late.body.message, /Somebody changed it.*removes the word after a day/)
    assert.deepEqual(source('pager').spec, { ...BY_HAND, dailyLimit: 1, secretRef: { name: kept } })
    nowhere(given, late.text)

    // Another one of the same name, and none at all.
    assert.equal((await post('alerts/pager/word', { uid: 'other', generation, credential: given })).status, 409)
    api.remove('alertsources', 'pager')
    assert.equal((await post('alerts/pager/word', { uid, generation, credential: given })).status, 404)
  })

  it('says at which step it stopped, and a second try makes another word', async () => {
    let n = 0
    api.refuseWrite(({ path, dryRun }) => path.endsWith('/alertsources') && !dryRun && !n++, 'not now')
    const body = CONNECT()
    const got = await post('alerts', body)
    assert.deepEqual([got.status, got.body.details], [403, { step: 'entry' }])
    nowhere(body.credential, got.text)
    assert.equal(source('alertmanager'), undefined)
    assert.equal((await post('alerts', CONNECT())).status, 201)
    assert.equal(stored().length, 2)
  })

  it('saves nothing in a project that is being removed', async () => {
    project({ [REMOVING]: new Date().toISOString() })
    byHand()
    for (const [path, body] of [
      ['alerts', CONNECT()],
      ['alerts/pager/word', { uid: 'pager-1', generation: 1, credential: { token: word() } }],
    ]) {
      const got = await post(path, body)
      assert.equal(got.status, 409, got.text)
      assert.match(got.body.message, /^webshop is being removed, so nothing was saved/)
    }
    assert.deepEqual([api.writes.length, stored().length], [0, 0])
  })

  it('connects nothing without an address, and says the address to who is signed in alone', async () => {
    const at = (await listen(bare)).replace('127.0.0.1', 'localhost')
    const said = async (origin, headers) => (await (await fetch(`${origin}/ui/session`, { headers })).json()).alertsURL
    const mine = { 'x-thopus-session': session }
    assert.deepEqual(
      [await said(base, mine), await said(base, {}), await said(at, mine)],
      [ALERTS, undefined, undefined],
    )
    byHand()
    for (const [path, body] of [
      ['alerts', CONNECT()],
      ['alerts/pager/word', { uid: 'pager-1', generation: 1, credential: { token: word() } }],
    ]) {
      const got = await post(path, body, { at })
      assert.equal(got.status, 409, got.text)
      assert.match(got.body.message, /no address that a tool can send alerts to/)
    }
    assert.equal(api.writes.length, 0)
    // One can still be removed.
    assert.equal((await post('alerts/pager/remove', { uid: 'pager-1', generation: 1 }, { at })).status, 200)
  })

  it('reads the address from UI_ALERTS_URL', () => {
    const said = []
    const read = (url) => alertsURLFromEnv({ UI_ALERTS_URL: url }, (line) => said.push(line))
    assert.deepEqual(['https://hooks.example.com/', ' http://hooks.example.com:8080/a/ ', '', undefined].map(read), [
      'https://hooks.example.com',
      'http://hooks.example.com:8080/a',
      undefined,
      undefined,
    ])
    assert.equal(said.length, 0)
    for (const url of ['hooks.example.com', 'ftp://a.example', 'https://a.example/?x=1'])
      assert.equal(read(url), undefined)
    assert.equal(said.length, 3)
  })
})
