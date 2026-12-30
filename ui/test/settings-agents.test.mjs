// The agents of Settings and Account settings (#942, settings-agents.mjs), against a fake API
// that keeps the policies: whom an outside agent acts for comes from the sign-in
// alone, and nobody reaches another person's, another project's or another kind of agent; what a
// change, a step back to the release, a crew's work and a stop write, and nothing else.

import assert from 'node:assert/strict'
import { randomBytes } from 'node:crypto'
import { after, before, beforeEach, describe, it } from 'node:test'
import { createServer, resolveUpstream } from '../server.mjs'
import { SECRET } from '../account.mjs'
import { fakeApi, listen } from './fakeApi.mjs'

const NS = 'webshop'
const ME = 'thopus:owner'
const RELEASE = 'factory.thopus.io/release-spec'

const BUILDER = {
  harness: 'claude-code',
  image: 'thopus/agent:1',
  model: 'claude-sonnet-5-5',
  approach: 'lean',
  credentialsSecretRef: { name: 'claude-credentials' },
  maxRounds: 3,
  timeoutMinutes: 90,
}

describe('agents in Settings (#942)', () => {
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

  const outside = (name, delegateOf, roles = ['implementer', 'triager', 'specWriter']) => ({
    kind: 'Agent',
    metadata: { name },
    spec: { harness: 'external', external: { account: `${name}-bot`, roles, delegateOf, leaseMinutes: 60 } },
  })
  const crew = (name, spec = {}) => ({
    kind: 'Crew',
    metadata: { name },
    spec: { unitRef: { name }, implementer: { name: 'builder' }, reviewer: { name: 'reviewer' }, ...spec },
  })

  beforeEach(() => {
    for (const plural of ['agents', 'crews'])
      for (const name of ['fast', 'laptop', 'mine', 'theirs', 'orders', 'shop', 'own'])
        if (api.get(plural, name)) api.remove(plural, name)
    api.add('agents', {
      kind: 'Agent',
      metadata: { name: 'builder', annotations: { [RELEASE]: JSON.stringify(BUILDER) } },
      spec: structuredClone(BUILDER),
    })
    api.add('agents', { kind: 'Agent', metadata: { name: 'scripted' }, spec: { harness: 'stand-in' } })
    api.add('agents', { kind: 'Agent', metadata: { name: 'own' }, spec: { harness: 'claude-code', image: 'x/y:1' } })
    api.add('agents', outside('mine', ME))
    api.add('agents', outside('theirs', 'oidc:bo'))
    api.add('crews', crew('orders'))
    api.writes.length = 0
    logs.length = 0
  })

  const send = async (method, path, body, headers = {}) => {
    const res = await fetch(`${base}/ui/settings/${path}`, {
      method,
      headers: { 'content-type': 'application/json', 'x-thopus-session': session, ...headers },
      body: JSON.stringify(body),
    })
    const text = await res.text()
    return { status: res.status, text, body: text ? JSON.parse(text) : undefined }
  }
  const post = (path, body, headers) => send('POST', `${NS}/${path}`, body, headers)
  const patch = (path, body) => send('PATCH', `${NS}/${path}`, body)
  const agent = (name) => api.get('agents', name)
  const version = (name) => agent(name).metadata.resourceVersion
  const REGISTER = { name: 'laptop', account: 'jane-agent', roles: ['triager', 'implementer'], leaseMinutes: 30 }

  it('makes an agent on the shared key, with no image', async () => {
    const got = await post('agents', { name: 'fast', harness: 'codex', model: 'gpt-6', maxRounds: 5 })
    assert.equal(got.status, 201, got.text)
    assert.deepEqual(agent('fast').spec, {
      harness: 'codex',
      model: 'gpt-6',
      maxRounds: 5,
      credentialsSecretRef: { name: 'claude-credentials' },
    })
    assert.equal(api.writes[0].as, ME)
    const again = await post('agents', { name: 'fast', harness: 'codex' })
    assert.deepEqual([again.status, again.body.details], [409, { step: 'check' }])
  })

  it('changes the tool with what goes with it, and leaves the image', async () => {
    const got = await patch('agents/builder', {
      version: version('builder'),
      harness: 'gemini-cli',
      timeoutMinutes: 60,
    })
    assert.equal(got.status, 200, got.text)
    const { spec } = agent('builder')
    assert.deepEqual(
      [spec.harness, spec.model, spec.approach, spec.timeoutMinutes, spec.image, spec.maxRounds],
      ['gemini-cli', undefined, 'default', 60, 'thopus/agent:1', 3],
    )
  })

  it('sends only what differs, and nothing when nothing does', async () => {
    const same = { version: version('builder'), harness: 'claude-code', model: BUILDER.model, maxRounds: 4 }
    assert.equal((await patch('agents/builder', same)).status, 200)
    assert.deepEqual(api.writes[0].body.spec, { maxRounds: 4 })
    const none = await patch('agents/builder', { version: version('builder'), maxRounds: 4 })
    assert.equal(none.status, 422)
  })

  it('refuses a form filled in for an older version, before and at the write', async () => {
    const old = version('builder')
    api.modify('agents', structuredClone(agent('builder')))
    const got = await patch('agents/builder', { version: old, maxRounds: 4 })
    assert.equal(got.status, 409)
    assert.equal(api.writes.length, 0)
    api.changeBeforeNextWrite('agents', 'builder')
    const raced = await patch('agents/builder', { version: version('builder'), maxRounds: 4 })
    assert.deepEqual([raced.status, raced.body.details], [409, { step: 'entry' }])
    assert.equal(agent('builder').spec.maxRounds, 3)
  })

  it('lets go of all that goes with the tool, though the tool is the release’s (#941)', async () => {
    // An upgrade leaves the four alone while the UI holds one, so none may be left behind.
    await patch('agents/builder', { version: version('builder'), model: 'claude-opus-5-5', upstream: 'local' })
    const got = await post('agents/builder/release', { version: version('builder'), fields: ['model'] })
    assert.equal(got.status, 200)
    const { spec, metadata } = api.get('agents', 'builder')
    assert.equal(spec.upstream, undefined)
    assert.ok(!JSON.stringify(metadata.managedFields.filter((m) => m.manager === 'thopus-ui')).includes('f:upstream'))
  })

  it('goes back to the release’s choice, and lets go of the fields', async () => {
    await patch('agents/builder', { version: version('builder'), harness: 'codex', model: 'gpt-6', maxRounds: 5 })
    const held = () => agent('builder').metadata.managedFields.find((e) => e.manager === 'thopus-ui')
    assert.ok(held().fieldsV1['f:spec']['f:model'])
    // What goes with the tool goes back with it.
    const got = await post('agents/builder/release', { version: version('builder'), fields: ['model'] })
    assert.equal(got.status, 200, got.text)
    const { spec } = agent('builder')
    assert.deepEqual(
      [spec.harness, spec.model, spec.approach, spec.maxRounds],
      ['claude-code', BUILDER.model, 'lean', 5],
    )
    assert.deepEqual(Object.keys(held().fieldsV1['f:spec']), ['f:maxRounds'])
    await post('agents/builder/release', { version: version('builder'), fields: ['maxRounds'] })
    assert.equal(held(), undefined)
    assert.deepEqual(agent('builder').spec, BUILDER)
  })

  it('takes nothing back that the form hasn’t, whatever the annotation says', async () => {
    for (const fields of [['image'], ['env'], ['credentialsSecretRef'], ['external'], []]) {
      const got = await post('agents/builder/release', { version: version('builder'), fields })
      assert.equal(got.status, 422)
    }
    assert.equal((await post('agents/own/release', { version: version('own'), fields: ['model'] })).status, 409)
    assert.equal(api.writes.length, 0)
  })

  it('refuses what an upgrade would undo, and a tool for a scripted agent', async () => {
    const cleared = await patch('agents/builder', { version: version('builder'), model: null })
    assert.equal(cleared.status, 422)
    assert.match(cleared.body.message, /release/)
    assert.equal((await patch('agents/scripted', { version: version('scripted'), harness: 'codex' })).status, 403)
    assert.equal((await patch('agents/builder', { version: version('builder'), harness: 'opencode' })).status, 422)
    assert.equal(api.writes.length, 0)
  })

  it('refuses every other field and a value out of range before the API', async () => {
    const make = { name: 'fast', harness: 'codex' }
    for (const field of ['image', 'env', 'credentialsSecretRef', 'external', 'nodeSelector', 'approach', 'spec']) {
      assert.equal((await post('agents', { ...make, [field]: 'x' })).status, 400, field)
      assert.equal((await patch('agents/builder', { version: version('builder'), [field]: 'x' })).status, 400, field)
    }
    for (const bad of [
      { harness: 'external' },
      { harness: 'stand-in' },
      { model: 'a b' },
      { upstream: 'Local' },
      { maxRounds: 11 },
      { timeoutMinutes: 4 },
      { sessionTokenLimit: 1.5 },
      { name: 'Not A Name' },
    ])
      assert.equal((await post('agents', { ...make, ...bad })).status, 422, JSON.stringify(bad))
    assert.equal(api.writes.length, 0)
  })

  it('registers an outside agent for the person signed in, and nobody else', async () => {
    const got = await post('outside-agents', REGISTER)
    assert.equal(got.status, 201, got.text)
    assert.deepEqual(agent('laptop').spec, {
      harness: 'external',
      external: { account: 'jane-agent', roles: ['implementer', 'triager'], leaseMinutes: 30, delegateOf: ME },
    })
    api.remove('agents', 'laptop')
    api.writes.length = 0
    // Another person's name is refused wherever it is put, and never written.
    for (const body of [
      { ...REGISTER, delegateOf: 'oidc:bo' },
      { ...REGISTER, delegateOf: ME },
      { ...REGISTER, external: { delegateOf: 'oidc:bo' } },
    ])
      assert.equal((await post('outside-agents', body)).status, 400)
    assert.equal((await patch('outside-agents/mine', { version: version('mine'), delegateOf: 'oidc:bo' })).status, 400)
    assert.equal((await post('outside-agents', REGISTER, { 'impersonate-user': 'oidc:bo' })).status, 201)
    assert.equal(agent('laptop').spec.external.delegateOf, ME)
  })

  it('leaves another person’s agent, another project’s and one inside alone', async () => {
    api.add('crews', crew('shop', { routes: [{ label: 'bo', implementer: { name: 'theirs' } }] }))
    const asks = (name) => [
      ['PATCH', `outside-agents/${name}`, { version: '1', account: 'evil' }],
      ['POST', `outside-agents/${name}/work`, { crew: 'orders', job: 'implementer', label: 'x' }],
      ['POST', `outside-agents/${name}/stop`, {}],
    ]
    for (const name of ['theirs', 'builder'])
      for (const [method, path, body] of asks(name)) {
        const got = await send(method, `${NS}/${path}`, body)
        assert.equal(got.status, 403, `${path}: ${got.text}`)
        assert.ok(!got.text.includes('oidc:bo'), 'whose it is isn’t said')
      }
    // The same name in another project is another agent.
    for (const [method, path, body] of asks('mine'))
      assert.equal((await send(method, `other/${path}`, body)).status, 404)
    // An outside agent isn't changed as if it were one of thopus's own, one's own neither.
    for (const name of ['mine', 'theirs']) {
      assert.equal((await patch(`agents/${name}`, { version: version(name), model: 'x' })).status, 403)
      assert.equal((await post(`agents/${name}/release`, { version: version(name), fields: ['model'] })).status, 403)
    }
    assert.equal(api.writes.length, 0)
  })

  it('gives work of a crew, beside what the crew sends elsewhere', async () => {
    const docs = { label: 'docs', reviewer: { name: 'reviewer' } }
    const web = { label: 'web', implementer: { name: 'builder' } }
    api.add('crews', crew('shop', { routes: [docs, web], triager: { name: 'builder' } }))
    const work = (body) => post('outside-agents/mine/work', { crew: 'shop', ...body })
    assert.equal((await work({ job: 'implementer', label: 'jane' })).status, 200)
    assert.equal((await work({ job: 'implementer', label: 'docs' })).status, 200)
    assert.deepEqual(api.get('crews', 'shop').spec.routes, [
      { ...docs, implementer: { name: 'mine' } },
      web,
      { label: 'jane', implementer: { name: 'mine' } },
    ])
    assert.equal((await work({ job: 'implementer', label: 'web' })).status, 409)
    assert.equal((await work({ job: 'implementer' })).status, 422)
    // Whoever has the job now is named, or nothing changes.
    assert.equal((await work({ job: 'triager' })).status, 409)
    assert.equal((await work({ job: 'triager', replaces: 'builder' })).status, 200)
    assert.equal((await work({ job: 'specWriter' })).status, 200)
    const { spec } = api.get('crews', 'shop')
    assert.deepEqual([spec.triager, spec.specWriter], [{ name: 'mine' }, { name: 'mine' }])
    const less = await patch('outside-agents/mine', { version: version('mine'), roles: ['implementer'] })
    assert.equal(less.status, 409)
    api.changeBeforeNextWrite('crews', 'orders')
    const raced = await post('outside-agents/mine/work', { crew: 'orders', job: 'triager' })
    assert.deepEqual([raced.status, raced.body.details], [409, { step: 'crew' }])
  })

  it('stops its work: off every crew that names it, and the rest of each crew stays', async () => {
    const docs = { label: 'docs', reviewer: { name: 'reviewer' }, implementer: { name: 'mine' } }
    const theirs = { label: 'bo', implementer: { name: 'theirs' } }
    api.add('crews', crew('shop', { routes: [docs, { label: 'jane', implementer: { name: 'mine' } }, theirs] }))
    api.add(
      'crews',
      crew('own', { implementer: { name: 'mine' }, specWriter: { name: 'mine' }, triager: { name: 'mine' } }),
    )
    const stop = (instead) => post('outside-agents/mine/stop', instead ? { instead } : {})
    // Nobody would build in the second crew, so neither changes.
    assert.equal((await stop()).status, 422)
    assert.equal((await stop({ implementer: 'theirs' })).status, 422)
    assert.equal((await stop({ implementer: 'nobody' })).status, 404)
    assert.equal(api.writes.length, 0)
    const got = await stop({ implementer: 'builder' })
    assert.deepEqual([got.status, got.body.crews.sort()], [200, ['own', 'shop']])
    assert.deepEqual(api.get('crews', 'shop').spec.routes, [{ label: 'docs', reviewer: { name: 'reviewer' } }, theirs])
    const { spec } = api.get('crews', 'own')
    assert.deepEqual([spec.implementer, spec.specWriter, spec.triager], [{ name: 'builder' }, undefined, undefined])
    assert.equal(agent('mine').spec.external.delegateOf, ME)
    const again = await stop()
    assert.deepEqual([again.status, again.body.crews], [200, []])
  })

  it('changes no crew when one would be refused, and says which are done when cut short', async () => {
    const jane = { routes: [{ label: 'jane', implementer: { name: 'mine' } }] }
    api.add('crews', crew('shop', jane))
    api.add('crews', crew('own', jane))
    api.refuseWrite((w) => w.path.endsWith('/crews/own') && w.dryRun, 'no')
    const refused = await post('outside-agents/mine/stop', {})
    assert.deepEqual([refused.status, refused.body.details], [403, { step: 'crew' }])
    assert.deepEqual(api.get('crews', 'shop').spec.routes, jane.routes)
    api.refuseWrite((w) => w.path.endsWith('/crews/own') && !w.dryRun, 'no')
    const cut = await post('outside-agents/mine/stop', {})
    assert.deepEqual([cut.status, cut.body.details], [403, { step: 'crew', done: ['shop'] }])
    assert.deepEqual((await post('outside-agents/mine/stop', {})).body.crews, ['own'])
  })

  it('writes for nobody without the right, a sign-in or this page', async () => {
    api.grantSettings(ME, false)
    try {
      assert.equal((await post('outside-agents', REGISTER)).status, 403)
      assert.equal((await post('agents', { name: 'fast', harness: 'codex' })).status, 403)
    } finally {
      api.grantSettings(ME)
    }
    api.writes.length = 0
    assert.equal((await post('outside-agents', REGISTER, { 'x-thopus-session': '' })).status, 401)
    assert.equal((await post('outside-agents', REGISTER, { origin: 'https://evil.example' })).status, 403)
    for (const [method, path, code] of [
      ['DELETE', 'agents/builder', 405],
      ['POST', 'agents/builder', 405],
      ['POST', 'agents/builder/new', 404],
      ['POST', 'agents/builder/one', 404],
      ['POST', 'agents/builder/stop', 404],
      ['POST', 'outside-agents/mine/release', 404],
      ['POST', 'outside-agents/mine/constructor', 404],
      ['POST', 'outside-agents/mine/stop/more', 404],
    ])
      assert.equal((await send(method, `${NS}/${path}`, {})).status, code, `${method} ${path}`)
    assert.equal(api.writes.length, 0)
  })
})
