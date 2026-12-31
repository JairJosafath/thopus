// The built-in account (account.mjs; #934): on a port-forward, a setup code
// that works once, then a password, and no write without a sign-in. Each group
// names the threats of docs/plans/done/settings-in-the-ui.md ("What can go wrong")
// it covers. The server runs whole against a fake API that holds Secrets.
// Every code, password and key here is made at run time.

import assert from 'node:assert/strict'
import { createHmac, randomBytes } from 'node:crypto'
import http from 'node:http'
import { after, afterEach, before, beforeEach, describe, it } from 'node:test'
import { accountFromEnv, SECRET, SESSION_HEADER } from '../account.mjs'
import { oidcFromEnv } from '../oidc.mjs'
import { actionsFromEnv, createServer, resolveUpstream } from '../server.mjs'

const NS = 'thopus-system'
const SECRETS = `/api/v1/namespaces/${NS}/secrets`
const PROBLEM = '/apis/factory.thopus.io/v1beta1/namespaces/shop/problems/webshop'
const TASK = '/apis/factory.thopus.io/v1beta1/namespaces/shop/tasks/orders-4-spec'
const COMMIT = randomBytes(20).toString('hex')
const HOUR = 3600_000
const KEYS = 'claude-credentials'

const made = () => randomBytes(18).toString('base64url')
const b64 = (text) => Buffer.from(text).toString('base64')
const plain = (text) => Buffer.from(text ?? '', 'base64').toString()

function listen(server) {
  return new Promise((resolve) =>
    server.listen(0, '127.0.0.1', () => resolve(`http://127.0.0.1:${server.address().port}`)),
  )
}

function close(server) {
  return new Promise((resolve) => {
    server.closeAllConnections?.()
    server.close(() => resolve())
  })
}

/**
 * A fake API server: Secrets, with a resourceVersion that a patch may name
 * and that must then be the stored one, a Problem, a Task that waits for a
 * person, and a list of what it was asked. `down` makes it answer 500.
 */
function fakeApi() {
  const secrets = new Map()
  const seen = []
  const state = { down: false, hold: 0 }
  let held = []
  let rv = 100
  const server = http.createServer(async (req, res) => {
    let text = ''
    for await (const chunk of req) text += chunk
    const url = new URL(req.url, 'http://x')
    const body = text ? JSON.parse(text) : undefined
    seen.push({
      method: req.method,
      path: url.pathname,
      as: req.headers['impersonate-user'],
      headers: req.headers,
      body,
    })
    const json = (status, value) => {
      res.writeHead(status, { 'content-type': 'application/json' })
      res.end(JSON.stringify(value))
    }
    const refuse = (code, reason) => json(code, { kind: 'Status', status: 'Failure', code, reason, message: text })
    if (state.down) return refuse(500, 'InternalError')
    if (url.pathname === TASK && req.method === 'GET')
      return json(200, { status: { phase: 'AwaitingApproval', commit: COMMIT } })
    if (url.pathname.startsWith('/apis/')) return json(200, { spec: { prompts: [] }, items: [{}], metadata: {} })
    const name = url.pathname.slice(SECRETS.length + 1)
    // As RBAC does with step 5's roles: this server may make no Secret.
    if (req.method === 'POST' && url.pathname === SECRETS) return refuse(403, 'Forbidden')
    if (req.method === 'GET') return secrets.has(name) ? json(200, secrets.get(name)) : refuse(404, 'NotFound')
    if (req.method === 'PATCH') {
      if (state.hold > 0) {
        // Patches wait for each other, so each was worked out from the same Secret.
        await new Promise((go) => {
          held.push(go)
          if (held.length === state.hold) {
            state.hold = 0
            for (const h of held) h()
            held = []
          }
        })
      }
      const s = secrets.get(name)
      if (!s) return refuse(404, 'NotFound')
      const want = body.metadata?.resourceVersion
      if (want !== undefined && want !== s.metadata.resourceVersion) return refuse(409, 'Conflict')
      const data = { ...s.data }
      for (const [k, v] of Object.entries(body.data ?? {})) {
        if (v === null) delete data[k]
        else data[k] = v
      }
      const next = { ...s, data, metadata: { ...s.metadata, resourceVersion: `${++rv}` } }
      secrets.set(name, next)
      return json(200, next)
    }
    refuse(404, 'NotFound')
  })
  return {
    server,
    secrets,
    seen,
    state,
    /** Puts a Secret there as the install makes it: empty, of a type that never changes. */
    install(name = SECRET, more = {}) {
      const metadata = { name, namespace: NS, uid: randomBytes(16).toString('hex'), resourceVersion: `${++rv}` }
      secrets.set(name, { apiVersion: 'v1', kind: 'Secret', type: 'Opaque', metadata, ...more })
    },
    /** Empties the account's Secret, as the installer's --new-code does: the same Secret, with nothing in it. */
    empty() {
      const s = { ...secrets.get(SECRET) }
      delete s.data
      secrets.set(SECRET, { ...s, metadata: { ...s.metadata, resourceVersion: `${++rv}` } })
    },
    /** The account's Secret as it is stored, and its values decoded. */
    get: (key) => plain(secrets.get(SECRET)?.data?.[key]),
    has: (key) => Object.hasOwn(secrets.get(SECRET)?.data ?? {}, key),
    /** Changes the account's Secret by hand; undefined takes a key out. */
    edit(values) {
      const s = secrets.get(SECRET)
      const data = { ...s.data }
      for (const [k, v] of Object.entries(values)) {
        if (v === undefined) delete data[k]
        else data[k] = b64(v)
      }
      secrets.set(SECRET, { ...s, data, metadata: { ...s.metadata, resourceVersion: `${++rv}` } })
    },
    writes: () => seen.filter((r) => r.method !== 'GET'),
  }
}

/** A request with exactly these headers, a list of [name, value] pairs: fetch would mend them. */
function raw(base, method, path, headers, body) {
  const { hostname, port } = new URL(base)
  return new Promise((resolve, reject) => {
    const req = http.request({ hostname, port, method, path, setHost: false }, (res) => {
      let text = ''
      res.on('data', (c) => (text += c))
      res.on('end', () => resolve({ status: res.statusCode, headers: res.headers, text }))
    })
    const names = [...new Set(headers.map(([n]) => n))]
    for (const n of names) {
      const values = headers.filter(([m]) => m === n).map(([, v]) => v)
      req.setHeader(n, values.length > 1 ? values : values[0])
    }
    req.on('error', reject)
    req.end(body)
  })
}

describe('the built-in account (#934)', () => {
  let api
  let apiUrl
  let ui
  let base
  let clock
  let password
  const logs = []
  const answers = []

  const options = (more = {}) => ({
    upstream: resolveUpstream({ K8S_API: apiUrl }),
    log: (line) => logs.push(line),
    actions: 'account',
    account: { namespace: NS, now: () => clock },
    credentials: { names: [KEYS], namespace: NS },
    oidc: undefined,
    ...more,
  })

  before(async () => {
    api = fakeApi()
    apiUrl = await listen(api.server)
  })
  after(() => close(api.server))
  beforeEach(async () => {
    api.secrets.clear()
    api.install()
    api.install(KEYS)
    api.seen.length = 0
    Object.assign(api.state, { down: false, hold: 0 })
    logs.length = 0
    answers.length = 0
    clock = Date.now()
    password = made()
    ui = createServer(options())
    base = await listen(ui)
  })
  afterEach(async () => {
    await close(ui)
    // The right to create Secrets can't be narrowed, and is a way to any token in the namespace.
    assert.ok(!api.seen.some((r) => r.method !== 'GET' && r.path === SECRETS), 'it tried to make a Secret')
  })

  /** POSTs to an account route; the answer's body is parsed, and kept for the test of what answers say. */
  async function post(route, body, { token, headers = {}, at = base } = {}) {
    const res = await fetch(`${at}/ui/account/${route}`, {
      method: 'POST',
      headers: { 'content-type': 'application/json', ...(token ? { [SESSION_HEADER]: token } : {}), ...headers },
      body: typeof body === 'string' ? body : JSON.stringify(body ?? {}),
    })
    const text = await res.text()
    answers.push(text + JSON.stringify([...res.headers]))
    let parsed
    try {
      parsed = JSON.parse(text)
    } catch {
      parsed = undefined
    }
    return { status: res.status, headers: res.headers, body: parsed, text }
  }
  async function session(token, at = base) {
    const res = await fetch(`${at}/ui/session`, { headers: token ? { [SESSION_HEADER]: token } : {} })
    const text = await res.text()
    answers.push(text)
    assert.equal(res.status, 200)
    return JSON.parse(text)
  }
  /** Pauses the webshop: a write that every mode takes. */
  const pause = (token, { headers = {}, at = base } = {}) =>
    fetch(`${at}/k8s${PROBLEM}`, {
      method: 'PATCH',
      headers: {
        'content-type': 'application/json-patch+json',
        ...(token ? { [SESSION_HEADER]: token } : {}),
        ...headers,
      },
      body: JSON.stringify([{ op: 'add', path: '/spec/paused', value: true }]),
    })
  /** The setup code, which only the Secret holds. */
  async function code() {
    await session()
    return api.get('setup-code')
  }
  /** Claims the account; resolves to a session's token. */
  async function claim() {
    const { status, body } = await post('claim', { code: await code(), password })
    assert.equal(status, 200)
    return body.token
  }

  describe('the code and the claim (T1, T2, T5)', () => {
    it('fills the empty Secret, with a code of 128 bits or more, and says only that nobody has claimed it', async () => {
      const answer = await session()
      assert.deepEqual([answer.mode, answer.actions, answer.user], ['account', true, null])
      assert.deepEqual(answer.account, { state: 'unclaimed' })
      assert.ok(Buffer.from(api.get('setup-code'), 'base64url').length >= 16)
      assert.ok(Buffer.from(api.get('signing-key'), 'base64url').length >= 32)
      assert.ok(!api.has('password-hash'))
    })

    it('fills it by itself too, without a visitor, and again once it is emptied', async () => {
      const stop = new AbortController()
      createServer(options({ account: { namespace: NS, everyMs: 10, signal: stop.signal } }))
      try {
        const until = async (test) => {
          for (let i = 0; i < 200 && !test(); i++) await new Promise((r) => setTimeout(r, 10))
          assert.ok(test())
        }
        await until(() => api.has('setup-code'))
        const first = api.get('setup-code')
        api.empty()
        await until(() => api.has('setup-code'))
        assert.notEqual(api.get('setup-code'), first)
      } finally {
        stop.abort()
        // A look already under way still ends: the next test begins once it has.
        for (let seen = -1; seen !== api.seen.length; await new Promise((r) => setTimeout(r, 50)))
          seen = api.seen.length
      }
    })

    it('lets one of two servers that find it empty fill it, and both go on with that code', async () => {
      const other = createServer(options())
      const at = await listen(other)
      try {
        api.state.hold = 2
        const got = await Promise.all([session(), session(undefined, at)])
        assert.deepEqual(
          got.map((s) => s.account),
          [{ state: 'unclaimed' }, { state: 'unclaimed' }],
        )
        assert.equal(api.writes().length, 2)
        assert.equal(logs.filter((l) => l.startsWith('Filled Secret')).length, 1)
        // The one that lost takes the winner's code.
        for (const w of api.writes()) assert.ok(w.body.metadata.resourceVersion)
        const lost = api.writes().find((w) => plain(w.body.data['setup-code']) !== api.get('setup-code'))
        for (const to of [base, at]) {
          const { status } = await post('claim', { code: plain(lost.body.data['setup-code']), password }, { at: to })
          assert.equal(status, 401)
        }
        assert.equal((await post('claim', { code: api.get('setup-code'), password }, { at })).status, 200)
      } finally {
        await close(other)
      }
    })

    it('stays closed, and says what is missing, without the Secret or with one of another type', async () => {
      const type = 'kubernetes.io/service-account-token'
      const filled = { data: { token: b64(made()) } }
      for (const [state, put, said] of [
        ['missing', () => api.secrets.delete(SECRET), /thopus-system\/thopus-ui-account is missing/],
        ['unavailable', () => api.install(SECRET, { type }), /is not of type Opaque/],
        ['unavailable', () => api.install(SECRET, { type, ...filled }), /is not of type Opaque/],
        ['unavailable', () => api.install(SECRET, { type: undefined }), /is not of type Opaque/],
      ]) {
        put()
        logs.length = 0
        assert.deepEqual((await session()).account, { state })
        assert.ok(logs.some((l) => said.test(l)))
        for (const [route, body] of [
          ['claim', { code: '', password }],
          ['signin', { password }],
        ])
          assert.equal((await post(route, body)).status, 503)
        assert.equal((await pause(undefined)).status, 401)
      }
      assert.deepEqual(api.writes(), [])
    })

    it('sets the password for the right code, and signs in', async () => {
      const right = await code()
      const { status, body } = await post('claim', { code: right, password })
      assert.equal(status, 200)
      assert.deepEqual(Object.keys(body).sort(), ['expiresAt', 'token'])
      const now = await session(body.token)
      assert.deepEqual(now.user, { name: 'thopus:owner', groups: [] })
      assert.equal(now.account.state, 'claimed')
      assert.ok(!api.has('setup-code'), 'the code is gone')
      assert.match(api.get('password-hash'), /^scrypt:32768:8:3:/)
    })

    it('makes another signing key at the claim, so who read the Secret for the code holds none that counts', async () => {
      await session()
      const old = api.get('signing-key')
      await claim()
      assert.notEqual(api.get('signing-key'), old)
    })

    it('refuses a wrong code, however many, and still takes the right one at once', async () => {
      const right = await code()
      for (let i = 0; i < 12; i++) assert.equal((await post('claim', { code: made(), password })).status, 401)
      assert.equal((await post('claim', { code: `${right}x`, password })).status, 401)
      assert.equal((await post('claim', { code: '', password })).status, 401)
      assert.equal(api.writes().length, 1, 'only the empty Secret was filled')
      assert.equal((await post('claim', { code: right, password })).status, 200)
    })

    it('refuses a code used once', async () => {
      const right = await code()
      assert.equal((await post('claim', { code: right, password })).status, 200)
      const hash = api.get('password-hash')
      const again = await post('claim', { code: right, password: made() })
      assert.equal(again.status, 409)
      assert.match(again.body.message, /--new-code/)
      assert.equal(api.get('password-hash'), hash)
    })

    it('refuses a code a day old, and says so', async () => {
      const right = await code()
      clock += 24 * HOUR + 1
      assert.equal((await session()).account.state, 'expired')
      const { status, body } = await post('claim', { code: right, password })
      assert.equal(status, 410)
      assert.match(body.message, /--new-code/)
      assert.ok(!api.has('password-hash'))
    })

    it('refuses a code with no time, or one from the future', async () => {
      const right = await code()
      for (const at of [undefined, 'soon', new Date(clock + HOUR).toISOString()]) {
        api.edit({ 'created-at': at })
        assert.notEqual((await post('claim', { code: right, password })).status, 200, String(at))
        assert.ok(!api.has('password-hash'))
      }
    })

    it('lets one of two claims win, and tells the other that it lost', async () => {
      const right = await code()
      const other = createServer(options())
      const at = await listen(other)
      try {
        api.state.hold = 2
        const mine = [password, made()]
        const got = await Promise.all([
          post('claim', { code: right, password: mine[0] }),
          post('claim', { code: right, password: mine[1] }, { at }),
        ])
        assert.deepEqual(got.map((r) => r.status).sort(), [200, 409])
        const lost = got.find((r) => r.status === 409)
        assert.match(lost.body.message, /[Ss]omeone else/)
        const winner = got.findIndex((r) => r.status === 200)
        assert.equal((await post('signin', { password: mine[winner] })).status, 200)
        assert.equal((await post('signin', { password: mine[1 - winner] })).status, 401)
      } finally {
        await close(other)
      }
    })

    it('lets one of many claims at one server win', async () => {
      const right = await code()
      const got = await Promise.all(Array.from({ length: 6 }, () => post('claim', { code: right, password: made() })))
      assert.equal(got.filter((r) => r.status === 200).length, 1)
      assert.equal(api.writes().filter((w) => w.body.data?.['password-hash']).length, 1)
    })

    it('takes a password of 12 to 1024 characters, and never the code', async () => {
      const right = await code()
      const eleven = made().slice(0, 11)
      for (const bad of [
        eleven,
        '',
        randomBytes(520).toString('hex'),
        right,
        `${right}!`,
        `${eleven}\ud800`,
        ' '.repeat(12),
      ]) {
        assert.equal((await post('claim', { code: right, password: bad })).status, 422, JSON.stringify(bad.length))
      }
      for (const bad of [{ code: right }, { code: right, password: 7 }, { code: [right], password }, [], 'x', null]) {
        assert.equal((await post('claim', bad)).status, 400)
      }
      assert.equal((await post('claim', { code: right, password, more: 1 })).status, 400)
      assert.ok(!api.has('password-hash'))
    })

    it('takes the same password however a keyboard composes it, and no other that looks alike', async () => {
      const word = made()
      assert.equal((await post('claim', { code: await code(), password: `${word}\u00e9` })).status, 200)
      assert.equal((await post('signin', { password: `${word}e\u0301` })).status, 200)
      const wide = String.fromCodePoint(word.codePointAt(0) + 0xfee0)
      assert.equal((await post('signin', { password: `${wide}${word.slice(1)}\u00e9` })).status, 401)
    })
  })

  describe('no write without a sign-in (T1, T2)', () => {
    const wrong = () => [
      ['none', undefined],
      ['a made-up token', `v1.${made()}.${made()}`],
      ['a word', made()],
    ]

    it('refuses every write of the table, a new app and a pause too, whether or not it is claimed', async () => {
      for (const step of ['unclaimed', 'claimed']) {
        if (step === 'claimed') await claim()
        for (const [what, token] of wrong()) {
          api.seen.length = 0
          assert.equal((await pause(token)).status, 401, `${step}: ${what}`)
          const create = await fetch(`${base}/k8s/apis/factory.thopus.io/v1beta1/namespaces/shop/problems`, {
            method: 'POST',
            headers: { 'content-type': 'application/json', ...(token ? { [SESSION_HEADER]: token } : {}) },
            body: JSON.stringify({ apiVersion: 'factory.thopus.io/v1beta1', kind: 'Problem', metadata: {}, spec: {} }),
          })
          assert.equal(create.status, 401)
          const key = await fetch(`${base}/ui/credentials/${KEYS}`, {
            method: 'POST',
            headers: { 'content-type': 'application/json', ...(token ? { [SESSION_HEADER]: token } : {}) },
            body: JSON.stringify({ key: 'K', value: made() }),
          })
          assert.equal(key.status, 401)
          assert.equal((await post('password', { current: password, password: made() }, { token })).status, 401)
          assert.equal((await post('signout-everywhere', {}, { token })).status, 401)
          assert.deepEqual(api.writes(), [])
        }
      }
    })

    it('writes as thopus:owner once signed in, an approval and a model key too', async () => {
      const token = await claim()
      api.seen.length = 0
      assert.equal((await pause(token)).status, 200)
      const approve = await fetch(`${base}/k8s${TASK}`, {
        method: 'PATCH',
        headers: { 'content-type': 'application/merge-patch+json', [SESSION_HEADER]: token },
        body: JSON.stringify({ metadata: { annotations: { 'factory.thopus.io/approve-spec': COMMIT } } }),
      })
      assert.equal(approve.status, 200)
      const key = await fetch(`${base}/ui/credentials/${KEYS}`, {
        method: 'POST',
        headers: { 'content-type': 'application/json', [SESSION_HEADER]: token },
        body: JSON.stringify({ key: 'K', value: made() }),
      })
      assert.equal(key.status, 200)
      const patches = api.writes().filter((w) => w.method === 'PATCH')
      assert.ok(patches.length >= 3)
      assert.ok(patches.every((w) => w.as === 'thopus:owner'))
      assert.equal(
        patches.find((w) => w.path === TASK).body.metadata.annotations['factory.thopus.io/approve-spec-by'],
        'thopus:owner',
      )
    })

    it('never sends the session, or a name the browser gives, to the API', async () => {
      const token = await claim()
      api.seen.length = 0
      await pause(token, { headers: { 'impersonate-user': 'system:admin', 'impersonate-group': 'system:masters' } })
      const write = api.writes()[0]
      assert.equal(write.as, 'thopus:owner')
      assert.equal(write.headers['impersonate-group'], undefined)
      assert.ok(!JSON.stringify(api.seen.map((r) => r.headers)).includes(token))
    })

    it('reads without a sign-in, as today, and makes no Secret for a model key, signed in or not', async () => {
      api.secrets.delete(KEYS)
      assert.equal((await fetch(`${base}/k8s${PROBLEM}`)).status, 200)
      const keys = await fetch(`${base}/ui/credentials`)
      assert.equal(keys.status, 200)
      assert.deepEqual((await keys.json()).secrets, [{ name: KEYS, exists: false, keys: [] }])
      assert.ok(!api.secrets.has(KEYS))
      const token = await claim()
      const headers = { 'content-type': 'application/json', [SESSION_HEADER]: token }
      const again = await (await fetch(`${base}/ui/credentials`, { headers })).json()
      assert.deepEqual(again.secrets, [{ name: KEYS, exists: false, keys: [] }])
      const set = await fetch(`${base}/ui/credentials/${KEYS}`, {
        method: 'POST',
        headers,
        body: JSON.stringify({ key: 'K', value: made() }),
      })
      assert.equal(set.status, 404)
      assert.match((await set.json()).message, /claude-credentials is missing/)
      assert.ok(!api.secrets.has(KEYS))
    })
  })

  describe('another page or another name (T2, T3)', () => {
    const json = ['content-type', 'application/json']

    it('refuses a wrong Origin on every route that changes something, the right code and session given', async () => {
      const right = await code()
      for (const origin of ['http://evil.example', 'null', 'http://127.0.0.1:1', 'http://localhost'])
        assert.equal((await post('claim', { code: right, password }, { headers: { origin } })).status, 403, origin)
      const token = await claim()
      const headers = { origin: 'http://evil.example' }
      assert.equal((await post('signin', { password }, { headers })).status, 403)
      assert.equal((await post('password', { current: password, password: made() }, { token, headers })).status, 403)
      assert.equal((await post('signout', {}, { token, headers })).status, 403)
      assert.equal((await post('signout-everywhere', {}, { token, headers })).status, 403)
      assert.equal((await pause(token, { headers })).status, 403)
      assert.equal((await pause(token)).status, 200, 'the session still stands')
    })

    it('takes its own Origin', async () => {
      assert.equal((await post('claim', { code: await code(), password }, { headers: { origin: base } })).status, 200)
    })

    it('answers no other Host, and no doubled one', async () => {
      const right = await code()
      const body = JSON.stringify({ code: right, password })
      const { port } = new URL(base)
      for (const hosts of [
        ['evil.example'],
        [`evil.example:${port}`],
        ['thopus-ui.thopus-system.svc'],
        ['localhost.evil.example'],
        ['localhost', 'evil.example'],
        ['localhost', 'localhost'],
      ]) {
        const res = await raw(base, 'POST', '/ui/account/claim', [json, ...hosts.map((h) => ['host', h])], body)
        assert.ok([400, 421].includes(res.status), `${hosts}: ${res.status}`)
      }
      assert.ok(!api.has('password-hash'))
      const ok = await raw(base, 'POST', '/ui/account/claim', [json, ['host', `localhost:${port}`]], body)
      assert.equal(ok.status, 200)
    })

    it('takes a session from one header alone', async () => {
      const token = await claim()
      const { host } = new URL(base)
      const patch = JSON.stringify([{ op: 'add', path: '/spec/paused', value: true }])
      const type = ['content-type', 'application/json-patch+json']
      const send = (...more) => raw(base, 'PATCH', `/k8s${PROBLEM}`, [['host', host], type, ...more], patch)
      assert.equal((await send([SESSION_HEADER, token])).status, 200)
      assert.equal((await send([SESSION_HEADER, token], [SESSION_HEADER, token])).status, 401)
      assert.equal((await send([SESSION_HEADER, `${token}, x`])).status, 401)
      assert.equal((await send([SESSION_HEADER, ''])).status, 401)
      assert.equal((await send(['cookie', `${SESSION_HEADER}=${token}`])).status, 401)
      assert.equal((await send(['authorization', `Bearer ${token}`])).status, 401)
      const query = await raw(base, 'PATCH', `/k8s${PROBLEM}?${SESSION_HEADER}=${token}`, [['host', host], type], patch)
      assert.equal(query.status, 401)
    })

    it('takes JSON alone, small, by POST, and lets no other origin in', async () => {
      const right = await code()
      const text = JSON.stringify({ code: right, password })
      for (const type of ['text/plain', 'application/x-www-form-urlencoded', ''])
        assert.equal((await post('claim', text, { headers: { 'content-type': type } })).status, 415, type)
      assert.equal((await post('claim', '{')).status, 400)
      assert.equal((await post('claim', { code: right, password: 'x'.repeat(2_000_000) })).status, 413)
      assert.equal((await fetch(`${base}/ui/account/claim`)).status, 405)
      const pre = await fetch(`${base}/ui/account/claim`, {
        method: 'OPTIONS',
        headers: { origin: 'http://evil.example' },
      })
      assert.equal(pre.status, 405)
      assert.equal(pre.headers.get('access-control-allow-origin'), null)
      assert.equal((await post('elsewhere', {})).status, 404)
      assert.ok(!api.has('password-hash'))
    })
  })

  describe('the session (T4)', () => {
    it('sets no cookie, ever', async () => {
      const token = await claim()
      await post('signin', { password })
      await post('signin', { password: made() })
      await post('password', { current: password, password: made() }, { token })
      await post('signout', {}, { token })
      assert.ok(answers.length >= 5)
      assert.ok(!answers.some((a) => /set-cookie/i.test(a)))
    })

    it('ends after 12 hours', async () => {
      const token = await claim()
      clock += 12 * HOUR - 1000
      assert.equal((await pause(token)).status, 200)
      clock += 2000
      assert.equal((await pause(token)).status, 401)
      assert.equal((await session(token)).user, null)
    })

    it('counts no changed token, nor one signed with another key', async () => {
      const token = await claim()
      const [v, payload, sig] = token.split('.')
      const claims = JSON.parse(Buffer.from(payload, 'base64url').toString())
      const enc = (o) => Buffer.from(JSON.stringify(o)).toString('base64url')
      const longer = enc({ ...claims, exp: claims.exp + HOUR })
      const forge = (key, p) => `${v}.${p}.${createHmac('sha256', key).update(`${v}.${p}`).digest('base64url')}`
      for (const bad of [
        `${v}.${longer}.${sig}`,
        `${v}.${payload}.`,
        `${v}.${payload}`,
        `${v}.${payload}.${sig.slice(0, -2)}`,
        `${v}.${payload}.${sig}=`,
        `${v}.${payload}.${sig}.${sig}`,
        `v2.${payload}.${sig}`,
        forge('', longer),
        forge(made(), longer),
        token + 'A'.repeat(9_000),
      ])
        assert.ok([401, 431].includes((await pause(bad)).status), bad.slice(0, 40))
      assert.equal((await pause(token)).status, 200)
    })

    it('ends when the Secret is emptied, which keeps its uid', async () => {
      const token = await claim()
      const { uid } = api.secrets.get(SECRET).metadata
      api.empty()
      assert.equal((await pause(token)).status, 401, 'while it is empty')
      const now = await session(token)
      assert.deepEqual([now.user, now.account.state], [null, 'unclaimed'])
      assert.equal(api.secrets.get(SECRET).metadata.uid, uid)
      assert.equal((await pause(token)).status, 401, 'once it is filled again')
      assert.equal((await post('signin', { password })).status, 409, 'the old password is gone too')
    })

    it('ends when the Secret is deleted, even one made again with the same key', async () => {
      const token = await claim()
      const old = structuredClone(api.secrets.get(SECRET))
      api.secrets.delete(SECRET)
      assert.equal((await pause(token)).status, 401)
      assert.equal((await session(token)).user, null)
      api.secrets.set(SECRET, { ...old, metadata: { ...old.metadata, uid: made() } })
      assert.equal((await pause(token)).status, 401)
    })

    it('ends when the signing key is changed by hand, and none counts with a key that is empty or short', async () => {
      const token = await claim()
      const [v, payload] = token.split('.')
      for (const key of ['', 'x', randomBytes(8).toString('base64url'), undefined]) {
        api.edit({ 'signing-key': key })
        assert.notEqual((await pause(token)).status, 200)
        const secret = Buffer.from(key ?? '', 'base64url')
        const forged = `${v}.${payload}.${createHmac('sha256', secret).update(`${v}.${payload}`).digest('base64url')}`
        assert.notEqual((await pause(forged)).status, 200)
        assert.notEqual((await post('signin', { password })).status, 200)
        assert.equal((await session(forged)).account.state, 'unavailable')
      }
    })

    it('ends with a sign-out, here and nowhere else', async () => {
      const here = await claim()
      const there = (await post('signin', { password })).body.token
      assert.equal((await post('signout', {}, { token: here })).status, 200)
      assert.equal((await pause(here)).status, 401)
      assert.equal((await pause(there)).status, 200)
    })

    it('ends everywhere with a sign-out everywhere, and the password stays', async () => {
      const here = await claim()
      const there = (await post('signin', { password })).body.token
      assert.equal((await post('signout-everywhere', {}, { token: here })).status, 200)
      for (const t of [here, there]) assert.equal((await pause(t)).status, 401)
      assert.equal((await post('signin', { password })).status, 200)
    })

    it('ends everywhere with a new password, but for a new one here', async () => {
      const here = await claim()
      const there = (await post('signin', { password })).body.token
      const next = made()
      assert.equal((await post('password', { current: made(), password: next }, { token: here })).status, 403)
      assert.equal((await post('password', { current: password, password: 'short' }, { token: here })).status, 422)
      const { status, body } = await post('password', { current: password, password: next }, { token: here })
      assert.equal(status, 200)
      for (const t of [here, there]) assert.equal((await pause(t)).status, 401)
      assert.equal((await pause(body.token)).status, 200)
      assert.equal((await post('signin', { password })).status, 401)
      assert.equal((await post('signin', { password: next })).status, 200)
    })

    it('writes no password over one that was set meanwhile', async () => {
      const token = await claim()
      const other = createServer(options())
      const at = await listen(other)
      try {
        api.state.hold = 2
        const got = await Promise.all([
          post('password', { current: password, password: made() }, { token }),
          post('password', { current: password, password: made() }, { token, at }),
        ])
        assert.deepEqual(got.map((r) => r.status).sort(), [200, 409])
      } finally {
        await close(other)
      }
    })
  })

  describe('guessing (T6)', () => {
    const fail = () => post('signin', { password: made() })

    it('pauses after five wrong passwords, longer each time up to 30 seconds, the right one refused meanwhile', async () => {
      await claim()
      for (let i = 0; i < 5; i++) assert.equal((await fail()).status, 401)
      for (const seconds of [1, 2, 4, 8, 16, 30, 30]) {
        const wait = await post('signin', { password })
        assert.equal(wait.status, 429)
        assert.equal(Number(wait.headers.get('retry-after')), seconds)
        clock += seconds * 1000
        assert.equal((await fail()).status, 401)
      }
      clock += 30_000
      assert.equal((await post('signin', { password })).status, 200)
      assert.equal((await fail()).status, 401, 'the count starts again')
      assert.equal((await fail()).status, 401)
    })

    it('checks one at a time, however many come at once', async () => {
      await claim()
      const got = await Promise.all(Array.from({ length: 40 }, fail))
      const by = (s) => got.filter((r) => r.status === s).length
      assert.equal(by(401) + by(429), 40)
      assert.ok(by(401) <= 5, `${by(401)} were checked`)
    })

    it('leaves a session that is open alone, and its new password too', async () => {
      const token = await claim()
      for (let i = 0; i < 8; i++) await fail()
      assert.equal((await fail()).status, 429)
      assert.equal((await pause(token)).status, 200)
      assert.equal((await post('password', { current: password, password: made() }, { token })).status, 200)
    })

    it('forgets old failures', async () => {
      await claim()
      for (let i = 0; i < 9; i++) {
        await fail()
        clock += 30_000
      }
      clock += 15 * 60_000
      assert.equal((await fail()).status, 401)
      assert.equal((await fail()).status, 401)
    })

    it('slows guesses of the current password by who holds a session', async () => {
      const token = await claim()
      for (let i = 0; i < 5; i++)
        assert.equal((await post('password', { current: made(), password: made() }, { token })).status, 403)
      assert.equal((await post('password', { current: password, password: made() }, { token })).status, 429)
    })

    it('hashes no password that is too long', async () => {
      await claim()
      assert.equal((await post('signin', { password: 'x'.repeat(5000) })).status, 422)
      assert.equal((await post('signin', { password: 'x'.repeat(2_000_000) })).status, 413)
    })
  })

  describe('closed when something fails', () => {
    it('writes nothing and signs nobody in while the API does not answer', async () => {
      const token = await claim()
      api.state.down = true
      const now = await session(token)
      assert.deepEqual([now.mode, now.user, now.account], ['account', null, { state: 'unavailable' }])
      assert.ok((await pause(token)).status >= 500)
      assert.equal((await post('signin', { password })).status, 503)
      assert.equal((await post('claim', { code: made(), password })).status, 503)
      api.state.down = false
      assert.equal((await pause(token)).status, 200, 'the session goes on')
    })

    it('takes no password and no code from a Secret it cannot read, and does not write over it', async () => {
      await claim()
      const good = api.get('password-hash')
      for (const hash of ['', 'x', undefined, good.replace(':32768:', ':2:'), good.replace(/:[^:]*$/, ':')]) {
        api.edit({ 'password-hash': hash, 'setup-code': undefined })
        api.seen.length = 0
        assert.equal((await session()).account.state, 'unavailable', String(hash))
        assert.notEqual((await post('signin', { password })).status, 200)
        assert.notEqual((await post('claim', { code: '', password })).status, 200)
        assert.deepEqual(api.writes(), [])
      }
    })

    it('fills only one that has none of its keys: a lost hash or key brings no new code', async () => {
      await claim()
      const all = structuredClone(api.secrets.get(SECRET).data)
      for (const key of Object.keys(all)) {
        api.install(SECRET, { data: { [key]: all[key] } })
        api.seen.length = 0
        assert.equal((await session()).account.state, 'unavailable', key)
        assert.deepEqual(api.writes(), [])
      }
    })

    it('takes no code while a password is set, even one put back by hand', async () => {
      const right = await code()
      await claim()
      api.edit({ 'setup-code': right, 'created-at': new Date(clock).toISOString() })
      assert.equal((await post('claim', { code: right, password: made() })).status, 409)
      assert.equal((await post('signin', { password })).status, 200)
    })
  })

  describe('what it says (T5, T7)', () => {
    it('puts no code, password, hash or key in an answer or a log line', async () => {
      const secrets = [password]
      const keep = () => {
        for (const key of ['setup-code', 'signing-key', 'password-hash']) if (api.has(key)) secrets.push(api.get(key))
      }
      const right = await code()
      keep()
      const wrong = made()
      const next = made()
      const value = made()
      secrets.push(wrong, next, value)
      await post('claim', { code: wrong, password })
      await post('claim', `{"code": "${right}", "password": ${password}`)
      const { token } = (await post('claim', { code: right, password })).body
      keep()
      const own = answers.length
      await post('claim', { code: right, password })
      await post('signin', { password: wrong })
      await session(token)
      const set = await fetch(`${base}/ui/credentials/${KEYS}`, {
        method: 'POST',
        headers: { 'content-type': 'application/json', [SESSION_HEADER]: token },
        body: JSON.stringify({ key: 'K', value }),
      })
      answers.push(await set.text())
      answers.push(await (await fetch(`${base}/ui/credentials`, { headers: { [SESSION_HEADER]: token } })).text())
      api.state.down = true
      await post('signin', { password })
      await session(token)
      api.state.down = false
      const fresh = (await post('password', { current: password, password: next }, { token })).body.token
      keep()
      await post('signout-everywhere', {}, { token: fresh })
      keep()
      const said = answers.join('\n')
      const logged = logs.join('\n')
      assert.ok(secrets.length > 9 && own > 3 && logs.length > 3)
      for (const s of secrets) {
        for (const form of [s, b64(s), encodeURIComponent(s)]) {
          assert.ok(!said.includes(form), 'an answer holds a secret')
          assert.ok(!logged.includes(form), 'a log line holds a secret')
        }
      }
      for (const t of [token, fresh]) assert.ok(!logged.includes(t), 'a log line holds a session')
    })

    it('serves the Secret by no path', async () => {
      const token = await claim()
      const headers = { [SESSION_HEADER]: token }
      for (const p of [
        `/k8s${SECRETS}/${SECRET}`,
        `/ui/credentials/${SECRET}`,
        `/k8s/apis/factory.thopus.io/../..${SECRETS}/${SECRET}`,
      ]) {
        const res = await fetch(`${base}${p}`, { headers })
        assert.ok([403, 404, 405].includes(res.status), `${p}: ${res.status}`)
      }
      const set = await fetch(`${base}/ui/credentials/${SECRET}`, {
        method: 'POST',
        headers: { 'content-type': 'application/json', ...headers },
        body: JSON.stringify({ key: 'signing-key', value: made() }),
      })
      assert.equal(set.status, 404)
    })
  })

  describe('only where it belongs (T9)', () => {
    it('is off unless the environment turns it on', () => {
      assert.equal(actionsFromEnv({}), false)
      assert.equal(actionsFromEnv({ UI_ACCOUNT_NAMESPACE: NS }), false)
      assert.equal(actionsFromEnv({ UI_ACTIONS: 'service-account', UI_ACCOUNT_NAMESPACE: NS }), 'service-account')
      assert.equal(actionsFromEnv({ UI_ACTIONS: 'account' }), 'account')
    })

    it('does not exist in any other mode: no route, no Secret, no word of it', async () => {
      const oidc = oidcFromEnv({ OIDC_ISSUER_URL: 'http://127.0.0.1:1', OIDC_CLIENT_ID: 'ui' })
      for (const actions of [false, 'service-account', 'oidc']) {
        api.seen.length = 0
        const other = createServer(options({ actions, oidc: actions === 'oidc' ? oidc : undefined }))
        const at = await listen(other)
        try {
          for (const route of ['claim', 'signin', 'password', 'signout', 'signout-everywhere'])
            assert.equal((await post(route, { code: made(), password }, { at })).status, 405, `${actions} ${route}`)
          assert.equal((await fetch(`${at}/ui/account/claim`)).status, 404)
          const now = await session(undefined, at)
          assert.equal(now.mode, actions || 'off')
          assert.ok(!('account' in now))
          assert.deepEqual(api.seen, [])
          // As before: over a port-forward the UI writes as itself, with OIDC only as a person.
          assert.equal((await pause(undefined, { at })).status, actions === 'oidc' ? 401 : 200)
          assert.ok(api.writes().every((w) => w.as === undefined))
        } finally {
          await close(other)
        }
      }
    })

    it('refuses to start beside OIDC or a host name, or without its namespace', () => {
      const env = { UI_ACTIONS: 'account', UI_ACCOUNT_NAMESPACE: NS }
      assert.deepEqual(accountFromEnv(env), { namespace: NS })
      assert.throws(() => accountFromEnv({ ...env, OIDC_ISSUER_URL: 'https://id.example.com' }), /OIDC_ISSUER_URL/)
      assert.throws(() => accountFromEnv({ ...env, UI_ALLOWED_HOSTS: 'ui.example.com' }), /UI_ALLOWED_HOSTS/)
      assert.throws(() => accountFromEnv({ UI_ACTIONS: 'account' }), /UI_ACCOUNT_NAMESPACE/)
      assert.throws(() => accountFromEnv({ ...env, UI_ACCOUNT_NAMESPACE: '../x' }), /UI_ACCOUNT_NAMESPACE/)
      assert.throws(() => createServer(options({ account: undefined })), /UI_ACCOUNT_NAMESPACE/)
      assert.throws(() => createServer(options({ allowedHosts: new Set(['localhost', 'ui.example.com']) })), /host/)
      const oidc = oidcFromEnv({ OIDC_ISSUER_URL: 'https://id.example.com' })
      assert.throws(() => createServer(options({ oidc })), /OIDC/)
    })
  })
})
