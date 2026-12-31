// Connecting a person's own AI (#962, settings-agents.mjs), against a fake API that keeps the policies: the
// writes and their order, what stops each, who may, and that the code is in one Secret and nowhere else.

import assert from 'node:assert/strict'
import { randomBytes } from 'node:crypto'
import { after, before, beforeEach, describe, it } from 'node:test'
import { SECRET } from '../account.mjs'
import { createServer, resolveUpstream } from '../server.mjs'
import { fakeApi, listen } from './fakeApi.mjs'

const NS = 'webshop'
const ME = 'thopus:owner'
const NOTE = 'ui-secrets.factory.thopus.io/'
/** A code as the page makes it, new each time. */
const newCode = () => randomBytes(24).toString('base64url')

describe('connecting an AI of one’s own (#962)', () => {
  let api
  let ui
  let base
  let session
  /** Every code a test sent, and every answer and log line since: none may hold one. */
  let codes = []
  let answers = []
  const logs = []

  before(async () => {
    api = fakeApi(NS)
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
    const setup = Buffer.from(api.secrets.get(`thopus-system/${SECRET}`).data['setup-code'], 'base64').toString()
    const claim = await fetch(`${base}/ui/account/claim`, {
      method: 'POST',
      headers: { 'content-type': 'application/json' },
      body: JSON.stringify({ code: setup, password: randomBytes(18).toString('base64url') }),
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

  const outside = (name, delegateOf, external = {}) => ({
    kind: 'Agent',
    metadata: { name, uid: `uid-${name}` },
    spec: {
      harness: 'external',
      external: { account: `shop-${name}`, roles: ['planner'], delegateOf, leaseMinutes: 45, ...external },
    },
  })

  beforeEach(() => {
    for (const name of ['my-ai', 'mine', 'theirs', 'inside']) if (api.get('agents', name)) api.remove('agents', name)
    if (api.get('problems', 'wishes')) api.remove('problems', 'wishes')
    api.add('projects', { kind: 'Project', metadata: { name: NS }, spec: {} })
    api.add('agents', outside('mine', ME, { codeSecretRef: { name: 'ui-0123456789' } }))
    api.add('agents', outside('theirs', 'oidc:bo'))
    api.add('agents', { kind: 'Agent', metadata: { name: 'inside' }, spec: { harness: 'claude-code' } })
    for (const key of [...api.secrets.keys()]) if (key.startsWith(`${NS}/`)) api.secrets.delete(key)
    api.writes.length = 0
    logs.length = 0
    codes = []
    answers = []
  })

  const post = async (path, body, headers = {}) => {
    if (body.code) codes.push(body.code)
    const res = await fetch(`${base}/ui/settings/${NS}/own-ai${path}`, {
      method: 'POST',
      headers: { 'content-type': 'application/json', 'x-thopus-session': session, ...headers },
      body: JSON.stringify(body),
    })
    const text = await res.text()
    answers.push(text, JSON.stringify([...res.headers]))
    return { status: res.status, body: JSON.parse(text) }
  }
  const agent = (name) => api.get('agents', name)
  const external = (name) => agent(name).spec.external
  const stored = () => [...api.secrets].filter(([key]) => key.startsWith(`${NS}/`))
  const CONNECT = { name: 'my-ai', account: 'my-ai-7k2', roles: ['planner'] }
  const seen = (name) => {
    const { account, codeSecretRef, stopped = false } = external(name)
    return { uid: agent(name).metadata.uid, account, code: codeSecretRef?.name ?? null, stopped }
  }
  /** What went to the cluster: the step's method and kind, and whether it was tried only. */
  const went = () =>
    api.writes.map((w) => `${w.dryRun ? 'try ' : ''}${w.method} ${w.path.split('/namespaces/webshop/')[1]}`)
  const nowhere = () => {
    assert.ok(codes.length)
    for (const code of codes)
      for (const form of [code, Buffer.from(code).toString('base64')])
        for (const text of [...answers, ...logs, JSON.stringify(agent('my-ai') ?? ''), JSON.stringify(agent('mine'))])
          assert.ok(!text.includes(form), 'a code is in an answer, a log line or an agent')
  }

  it('stores the code in a Secret of its own and names that alone', async () => {
    const code = newCode()
    const got = await post('', { ...CONNECT, code })
    assert.equal(got.status, 201, JSON.stringify(got.body))
    assert.deepEqual(went(), ['try POST agents', `PATCH projects/${NS}`, 'POST secrets', 'POST agents'])
    const [[key, secret]] = stored()
    const name = key.split('/')[1]
    assert.match(name, /^ui-[a-z0-9]{8,40}$/)
    assert.deepEqual(got.body, { name: 'my-ai', codeSecret: name })
    assert.deepEqual([secret.type, secret.immutable, Object.keys(secret.data)], ['Opaque', true, ['code']])
    assert.equal(Buffer.from(secret.data.code, 'base64').toString(), code)
    assert.equal(api.get('projects', NS).metadata.annotations[`${NOTE}${name}`], name)
    assert.deepEqual(agent('my-ai').spec, {
      harness: 'external',
      external: { account: 'my-ai-7k2', roles: ['planner'], delegateOf: ME, codeSecretRef: { name } },
    })
    assert.ok(api.writes.every((w) => w.as === ME))
    nowhere()
  })

  it('connects an account of the person’s own without a code, in one write', async () => {
    const got = await post('', CONNECT)
    assert.deepEqual([got.status, got.body], [201, { name: 'my-ai' }])
    assert.deepEqual(went(), ['POST agents'])
    assert.equal(external('my-ai').codeSecretRef, undefined)
  })

  it('takes only what it knows, and never says what came', async () => {
    const code = newCode()
    for (const [body, status] of [
      [{ ...CONNECT, code, delegateOf: 'oidc:bo' }, 400],
      [{ ...CONNECT, code, codeSecretRef: { name: 'ui-0123456789' } }, 400],
      [{ ...CONNECT, code: code.slice(0, 31) }, 422],
      [{ ...CONNECT, code: `${code} ` + code }, 422],
      [{ ...CONNECT, code: [code] }, 422],
      [{ ...CONNECT, code, roles: ['reviewer'] }, 422],
      [{ ...CONNECT, code, name: 'My AI' }, 422],
      [{ ...CONNECT, code, account: 'a b' }, 422],
      [{ code }, 422],
    ])
      assert.equal((await post('', body)).status, status, Object.keys(body).join())
    assert.deepEqual(api.writes, [])
    codes = [code]
    nowhere()
  })

  it('says where it stopped, with the cluster’s words but not the code', async () => {
    for (const [step, when] of [
      ['check', (w) => w.dryRun],
      ['note', (w) => w.path.endsWith(`/projects/${NS}`)],
      ['token', (w) => w.path.endsWith('/secrets')],
      ['entry', (w) => w.path.endsWith('/agents') && !w.dryRun],
    ]) {
      const code = newCode()
      api.refuseWrite(when, `no: ${step === 'token' ? Buffer.from(code).toString('base64') : step}`)
      const got = await post('', { ...CONNECT, code })
      assert.deepEqual([got.status, got.body.details.step], [403, step])
      assert.equal(agent('my-ai'), undefined)
      nowhere()
    }
    // Only the last step leaves one behind, which nothing names.
    assert.equal(stored().length, 1)
    // A second try is whole: another code, another Secret.
    assert.equal((await post('', { ...CONNECT, code: newCode() })).status, 201)
    assert.equal(stored().length, 2)
    nowhere()
  })

  it('refuses a name that is taken before it stores anything', async () => {
    const got = await post('', { ...CONNECT, name: 'mine', code: newCode() })
    assert.deepEqual([got.status, got.body.details.step], [409, 'check'])
    assert.deepEqual(stored(), [])
  })

  it('gives a new code, takes the stop away with it, and leaves the rest as it is', async () => {
    api.modify(
      'agents',
      outside('mine', ME, { codeSecretRef: { name: 'ui-0123456789' }, stopped: true, graceMinutes: 9 }),
    )
    const before = external('mine')
    const got = await post('/mine/again', { seen: seen('mine'), code: newCode() })
    assert.equal(got.status, 200, JSON.stringify(got.body))
    const { stopped, codeSecretRef, ...rest } = external('mine')
    assert.deepEqual([stopped, codeSecretRef.name], [undefined, got.body.codeSecret])
    assert.deepEqual({ ...rest, codeSecretRef: before.codeSecretRef, stopped: true }, before)
    assert.deepEqual(
      stored().map(([key]) => key),
      [`${NS}/${got.body.codeSecret}`],
    )
    nowhere()
  })

  it('takes another account along with the new code', async () => {
    const got = await post('/mine/again', { seen: seen('mine'), code: newCode(), account: 'my-ai-9qx' })
    assert.equal(got.status, 200)
    assert.equal(external('mine').account, 'my-ai-9qx')
  })

  it('lets an account of the person’s own in again without a code', async () => {
    api.modify('agents', outside('mine', ME, { stopped: true }))
    const got = await post('/mine/again', { seen: seen('mine') })
    assert.deepEqual([got.status, external('mine').stopped], [200, undefined])
    assert.deepEqual(went(), ['PATCH agents/mine'])
  })

  it('stores nothing for a page that shows an older connection', async () => {
    const old = seen('mine')
    // The other tab was first.
    assert.equal((await post('/mine/again', { seen: old, code: newCode() })).status, 200)
    const now = structuredClone(external('mine'))
    const held = stored().length
    const late = await post('/mine/again', { seen: old, code: newCode() })
    assert.deepEqual([late.status, late.body.details.step], [409, 'form'])
    assert.deepEqual([external('mine'), stored().length], [now, held])
    // Somebody stopped it: a new code would start it again unseen.
    const before = seen('mine')
    assert.equal((await post('/mine/end', {})).status, 200)
    assert.equal((await post('/mine/again', { seen: before, code: newCode() })).status, 409)
    assert.equal(external('mine').stopped, true)
    nowhere()
  })

  it('goes on when only the status moved, and not when a stop came in between', async () => {
    api.changeBeforeNextWrite('agents', 'mine')
    assert.equal((await post('/mine/again', { seen: seen('mine'), code: newCode() })).status, 200)
    const before = seen('mine')
    api.changeBeforeNextWrite('agents', 'mine', (a) => ({
      ...a,
      spec: { ...a.spec, external: { ...a.spec.external, stopped: true } },
    }))
    assert.equal((await post('/mine/again', { seen: before, code: newCode() })).status, 409)
    assert.equal(external('mine').stopped, true)
  })

  it('connects again only what acts for the person', async () => {
    for (const name of ['theirs', 'inside']) {
      const got = await post(`/${name}/again`, { seen: { uid: 'x' }, code: newCode() })
      assert.equal(got.status, 403, name)
    }
    assert.equal((await post('/nobody/again', { seen: {}, code: newCode() })).status, 404)
    assert.deepEqual([api.writes, stored()], [[], []])
  })

  it('stops one of the person’s and one of somebody else’s, with that field alone', async () => {
    for (const name of ['mine', 'theirs']) {
      const before = external(name)
      assert.equal((await post(`/${name}/end`, {})).status, 200)
      assert.deepEqual(external(name), { ...before, stopped: true })
      assert.deepEqual(api.writes.at(-1).body, { spec: { external: { stopped: true } } })
    }
    // Twice is once.
    api.writes.length = 0
    assert.equal((await post('/mine/end', {})).status, 200)
    assert.deepEqual(api.writes, [])
    assert.equal((await post('/mine/end', { stopped: false })).status, 400)
    assert.equal((await post('/inside/end', {})).status, 403)
  })

  it('writes for nobody who isn’t signed in or came from elsewhere', async () => {
    assert.equal((await post('', { ...CONNECT, code: newCode() }, { 'x-thopus-session': '' })).status, 401)
    assert.equal((await post('', { ...CONNECT, code: newCode() }, { origin: 'https://evil.example' })).status, 403)
    assert.deepEqual(api.writes, [])
    nowhere()
  })

  it('keeps the account a code made, and a planner an app still names, from a change of the rest', async () => {
    const change = async (fields) => {
      const res = await fetch(`${base}/ui/settings/${NS}/outside-agents/mine`, {
        method: 'PATCH',
        headers: { 'content-type': 'application/json', 'x-thopus-session': session },
        body: JSON.stringify({ version: agent('mine').metadata.resourceVersion, ...fields }),
      })
      return [res.status, (await res.json()).message]
    }
    assert.match((await change({ account: 'other' })).join(' '), /409 .*new code/)
    api.add('problems', {
      kind: 'Problem',
      metadata: { name: 'wishes' },
      spec: { agents: { planner: { name: 'mine' } } },
    })
    assert.match((await change({ roles: ['triager'] })).join(' '), /409 It plans the app wishes/)
    assert.equal((await change({ roles: ['triager', 'planner'] }))[0], 200)
    assert.deepEqual(external('mine').roles, ['triager', 'planner'])
  })
})
