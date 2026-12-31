// The model servers a person adds (model-servers.mjs, #994): the server reads an entry as the model proxy
// does, writes one entry and its key as the person signed in, and says neither a key nor a broken entry's text.

import assert from 'node:assert/strict'
import { randomBytes } from 'node:crypto'
import { readFile } from 'node:fs/promises'
import { afterEach, beforeEach, describe, it } from 'node:test'
import { SECRET } from '../account.mjs'
import { keyFile, readEntry } from '../model-servers.mjs'
import { createServer, resolveUpstream } from '../server.mjs'
import { fakeApi, listen } from './fakeApi.mjs'

const HOME = 'thopus-system'
const KEYS = 'claude-credentials'
const OWNER = 'thopus:owner'
const LIST = `${HOME}/thopus-models`
const URL_1 = 'https://llm.example.com/v1'
const URL_2 = 'https://llm-2.example.com/v1'
const LOCAL = 'http://ollama.models.svc:11434/v1'
const made = () => randomBytes(18).toString('base64url')

// test/chart/model_servers_test.go holds the proxy's own reader to the same table.
it('reads an entry, and names its key, as the model proxy does', async () => {
  const table = JSON.parse(
    await readFile(new URL('../../test/chart/testdata/model-servers.json', import.meta.url), 'utf8'),
  )
  assert.ok(table.length > 40)
  for (const { why, name, entry, want } of table) {
    const got = readEntry(name, entry)
    if (!want) {
      assert.equal(got, undefined, why)
      continue
    }
    assert.ok(got, why)
    const { input: cacheRead, input: cacheWrite } = got.price ?? {}
    const price = got.price && { cacheRead, cacheWrite, ...got.price }
    assert.deepEqual({ ...got, price, keyFile: keyFile(name, got.url) }, want, why)
  }
})

describe('the model servers of Settings (#994)', () => {
  let api
  let ui
  let base
  let session
  let logs
  let answers
  let keys

  beforeEach(async () => {
    api = fakeApi()
    api.grantSettings(OWNER)
    api.addSecret(HOME, SECRET)
    api.addSecret(HOME, KEYS)
    api.addConfigMap(HOME, 'thopus-models')
    logs = []
    answers = []
    keys = []
    ui = createServer({
      distDir: '/nowhere',
      upstream: resolveUpstream({ K8S_API: await listen(api.server) }),
      log: (line) => logs.push(line),
      actions: 'account',
      account: { namespace: HOME },
      credentials: { names: [KEYS], namespace: HOME },
    })
    base = (await listen(ui)).replace('127.0.0.1', 'localhost')
    await fetch(`${base}/ui/session`)
    const code = Buffer.from(api.secrets.get(`${HOME}/${SECRET}`).data['setup-code'], 'base64').toString()
    const res = await fetch(`${base}/ui/account/claim`, {
      method: 'POST',
      headers: { 'content-type': 'application/json' },
      body: JSON.stringify({ code, password: made() }),
    })
    session = (await res.json()).token
  })
  afterEach(async () => {
    for (const server of [ui, api.server]) {
      server.closeAllConnections()
      await new Promise((r) => server.close(r))
    }
    const said = [...logs, ...answers].join('\n')
    for (const key of keys) {
      assert.ok(!said.includes(key), 'a key is in an answer or the log')
      assert.ok(!said.includes(Buffer.from(key).toString('base64')), 'a key is in an answer or the log')
    }
  })

  async function call(path = '', body, headers = {}) {
    const res = await fetch(`${base}/ui/model-servers${path}`, {
      method: body === undefined ? 'GET' : 'POST',
      headers: { 'x-thopus-session': session, 'content-type': 'application/json', ...headers },
      body: body === undefined ? undefined : JSON.stringify(body),
    })
    const text = await res.text()
    answers.push(text)
    return { status: res.status, body: JSON.parse(text) }
  }
  const key = () => {
    keys.push(made())
    return keys.at(-1)
  }
  const add = (name, more = {}) => call('', { name, url: URL_1, auth: 'none', price: null, ...more })
  const list = async () => (await call()).body
  const one = async (name) => (await list()).servers.find((s) => s.name === name)
  const entry = (name) => JSON.parse(api.configMaps.get(LIST).data[name])
  const held = () => Object.keys(api.secrets.get(`${HOME}/${KEYS}`).data ?? {}).sort()
  const stored = (file) => Buffer.from(api.secrets.get(`${HOME}/${KEYS}`).data[file], 'base64').toString()
  const proxyPod = (args, secretName = KEYS) =>
    api.pods.push({
      metadata: { name: 'c4-model-proxy-1' },
      spec: { containers: [{ args }], volumes: [{ name: 'credentials', secret: { secretName } }] },
    })

  it('adds a server without a key and one with, as the person signed in', async () => {
    assert.deepEqual(await list(), { servers: [], old: [], takesKeys: true })
    assert.deepEqual(await add('local', { url: LOCAL }), { status: 200, body: {} })
    const price = { input: 1.25, output: 10 }
    assert.equal((await add('llm', { auth: 'bearer', price, key: ` ${key()}\n` })).status, 200)
    assert.deepEqual(entry('local'), { url: LOCAL, auth: 'none', price: null })
    assert.deepEqual(entry('llm'), { url: URL_1, auth: 'bearer', price })
    assert.deepEqual(held(), [keyFile('llm', URL_1)])
    assert.equal(stored(keyFile('llm', URL_1)), keys[0])
    const { servers, old } = await list()
    assert.deepEqual(old, [])
    assert.deepEqual(
      servers.map(({ name, url, auth, price, key }) => ({ name, url, auth, price, by: key?.setBy })),
      [
        { name: 'llm', url: URL_1, auth: 'bearer', price, by: OWNER },
        { name: 'local', url: LOCAL, auth: 'none', price: undefined, by: undefined },
      ],
    )
    const writes = api.writes.filter((w) => w.path.includes('configmaps'))
    assert.ok(writes.length === 2 && writes.every((w) => w.as === OWNER))
  })

  it('asks for the key again when the address changes, and takes the old key away', async () => {
    await add('llm', { auth: 'bearer', key: key() })
    const { version } = await one('llm')
    const to = { version, url: URL_2, auth: 'bearer', price: null }
    const refused = await call('/llm/change', to)
    assert.equal(refused.status, 422)
    assert.match(refused.body.message, /needs its key/)
    assert.equal(entry('llm').url, URL_1)
    assert.deepEqual(held(), [keyFile('llm', URL_1)])

    assert.deepEqual(await call('/llm/change', { ...to, key: key() }), { status: 200, body: {} })
    assert.deepEqual(held(), [keyFile('llm', URL_2)])
    assert.equal(stored(keyFile('llm', URL_2)), keys[1])
  })

  it('changes a price without the key, and takes the key away when none is asked for any more', async () => {
    await add('llm', { auth: 'bearer', key: key() })
    const free = { input: 0, output: 0 }
    const before = await one('llm')
    const same = { version: before.version, url: URL_1, auth: 'bearer', price: free }
    assert.equal((await call('/llm/change', same)).status, 200)
    const now = await one('llm')
    assert.deepEqual(now.price, free)
    assert.ok(now.key)
    assert.equal((await call('/llm/change', { ...same, version: now.version, auth: 'none' })).status, 200)
    assert.deepEqual(held(), [])
    const none = await one('llm')
    const back = await call('/llm/change', { ...same, version: none.version })
    assert.equal(back.status, 422, 'a server that asked for no key needs one now')
  })

  it('refuses a change of an entry that is not the one the page showed', async () => {
    await add('llm')
    const { version } = await one('llm')
    const change = { version, url: URL_2, auth: 'none', price: null }
    assert.equal((await call('/llm/change', change)).status, 200)
    const late = await call('/llm/change', { ...change, url: LOCAL })
    assert.equal(late.status, 409)
    assert.equal(entry('llm').url, URL_2)
    assert.equal((await call('/llm/remove', { version, agents: [] })).status, 409)
    assert.equal((await call('/gone/change', change)).status, 409)
    assert.equal((await call('/gone/remove', { version, agents: [] })).status, 404)
  })

  it('takes two servers added at once, and one of two with the same name', async () => {
    const both = await Promise.all([add('one'), add('two')])
    assert.deepEqual(
      both.map((r) => r.status),
      [200, 200],
    )
    assert.deepEqual(Object.keys(api.configMaps.get(LIST).data).sort(), ['one', 'two'])
    const same = await Promise.all([add('three', { url: LOCAL }), add('three')])
    assert.deepEqual(same.map((r) => r.status).sort(), [200, 409])
  })

  it('names a broken entry and never says what is in it', async () => {
    const pasted = key()
    api.addConfigMap(HOME, 'thopus-models', { llm: `${URL_1} ${pasted}`, constructor: '{}' })
    api.secrets.get(`${HOME}/${KEYS}`).data = {}
    const { servers } = await list()
    assert.deepEqual(
      servers.map(({ name, broken }) => ({ name, broken })),
      [
        { name: 'constructor', broken: true },
        { name: 'llm', broken: true },
      ],
    )
    const [, { version }] = servers
    const mended = { version, url: URL_1, auth: 'bearer', price: null }
    assert.equal((await call('/llm/forget', {})).status, 409)
    assert.equal((await call('/llm/change', mended)).status, 422)
    assert.equal((await call('/llm/change', { ...mended, key: key() })).status, 200)
    assert.equal((await one('llm')).url, URL_1)
  })

  it('removes a server with its key, and not one that an agent uses which the page did not show', async () => {
    await add('llm', { auth: 'bearer', key: key() })
    const { version } = await one('llm')
    api.add('agents', { metadata: { name: 'coder', namespace: 'shop' }, spec: { upstream: 'llm' } })
    const refused = await call('/llm/remove', { version, agents: [] })
    assert.equal(refused.status, 409)
    assert.match(refused.body.message, /coder uses this server/)
    assert.equal((await call('/llm/remove', { version, agents: ['shop/coder'] })).status, 200)
    assert.deepEqual((await list()).servers, [])
    assert.deepEqual(held(), [])
    api.refuse('agents')
    await add('llm')
    const unread = await call('/llm/remove', { version: (await one('llm')).version, agents: [] })
    assert.equal(unread.status, 502)
    assert.ok(await one('llm'))
  })

  it('says when a key was not stored or an old one is left, which can then be deleted', async () => {
    const refuse = () => api.refuseWriteOfSecret(KEYS)
    refuse()
    assert.deepEqual((await add('llm', { auth: 'bearer', key: key() })).body, { trouble: 'key' })
    const added = await one('llm')
    assert.equal(added.key, undefined)
    const change = { version: added.version, url: URL_1, auth: 'bearer', price: null, key: key() }
    assert.deepEqual((await call('/llm/change', change)).body, {})
    const { version } = await one('llm')
    refuse()
    assert.deepEqual((await call('/llm/remove', { version, agents: [] })).body, { trouble: 'old' })
    assert.deepEqual((await list()).old, ['llm'])
    assert.equal((await call('/llm/forget', {})).status, 200)
    assert.deepEqual((await list()).old, [])
    assert.deepEqual(held(), [])
  })

  it('leaves the other keys alone, those of a server with a longer name too', async () => {
    api.secrets.get(`${HOME}/${KEYS}`).data = { OPENAI_API_KEY: Buffer.from(key()).toString('base64') }
    await add('llm', { auth: 'bearer', key: key() })
    await add('llm-2', { auth: 'bearer', key: key() })
    await call('/llm/remove', { version: (await one('llm')).version, agents: [] })
    assert.deepEqual(held(), ['OPENAI_API_KEY', keyFile('llm-2', URL_1)])
  })

  it('knows the servers and private addresses of the install, from how the model proxy was started', async () => {
    proxyPod([
      '--upstream=https://api.anthropic.com',
      `--named-upstream=openai=${URL_1},auth=bearer`,
      '--allow-private=10.0.0.0/8',
    ])
    assert.deepEqual((await list()).install, { names: ['openai'], private: ['10.0.0.0/8'] })
    const taken = await add('openai')
    assert.equal(taken.status, 409)
    assert.match(taken.body.message, /Whoever installed thopus has a server with that name/)
  })

  it('takes no key where the model proxy reads another Secret', async () => {
    proxyPod([], 'somewhere-else')
    assert.equal((await list()).takesKeys, false)
    assert.equal((await add('llm', { auth: 'bearer', key: key() })).status, 422)
    assert.equal((await add('local', { url: LOCAL })).status, 200)
  })

  it('refuses what the model proxy would, and never says what was sent', async () => {
    const secret = key()
    const cases = [
      { url: `https://somebody:${secret}@llm.example.com` },
      { url: `${URL_1}?key=${secret}` },
      { url: `ftp://${secret}` },
      { url: `https://llm.example.com:99999` },
      { auth: `header:${secret} ` + 'x' },
      { auth: 'bearer' },
      { auth: 'none', key: secret },
      { auth: 'bearer', key: `${secret}\n${secret}` },
      { price: { input: 1 } },
      { price: { input: -1, output: 1 } },
      { price: { input: '1', output: 1 } },
      { price: { input: 1, output: 1, [secret]: 1 } },
      { name: 'Has Capitals' },
      { name: 'constructor.' },
    ]
    for (const body of cases) assert.equal((await add('llm', body)).status, 422, JSON.stringify(Object.keys(body)))
    assert.equal((await add('llm', { [secret]: 1 })).status, 400)
    assert.equal(
      (await call('', { name: 'llm', url: URL_1, auth: 'none' })).status,
      422,
      'no price is said, not left out',
    )
    assert.equal(api.configMaps.get(LIST).data, undefined)
  })

  it('answers only a person signed in who may, and only the page itself', async () => {
    assert.equal((await call('', undefined, { 'x-thopus-session': '' })).status, 401)
    const from = await call('', { name: 'llm' }, { origin: 'https://elsewhere.example.com' })
    assert.equal(from.status, 403)
    api.grantSettings(OWNER, false)
    for (const res of [await call(), await add('llm', { auth: 'bearer', key: key() })]) {
      assert.equal(res.status, 403)
      assert.doesNotMatch(res.body.message, /configmaps|resource/)
    }
    assert.deepEqual(held(), [])
    assert.equal((await call('/llm/read', {})).status, 404)
    assert.equal((await call('/llm/constructor', {})).status, 404)
    assert.equal((await call('/llm/change')).status, 405)
  })
})
