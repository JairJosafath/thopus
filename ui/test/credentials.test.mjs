// The model keys from the UI, write-only (credentials.mjs; #614): the server
// never returns a Secret's data, a write is made as the person signed in, and
// a person outside the credential groups is refused by the cluster's RBAC.

import assert from 'node:assert/strict'
import { randomBytes } from 'node:crypto'
import http from 'node:http'
import { after, before, beforeEach, describe, it } from 'node:test'
import { createCredentials, credentialsFromEnv, describeSecret, SET_BY_PREFIX } from '../credentials.mjs'
import { createServer, resolveUpstream } from '../server.mjs'

const NS = 'thopus-system'
const SECRETS = `/api/v1/namespaces/${NS}/secrets`
const SETTERS = 'oidc:key-setters'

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
 * A fake API server holding Secrets, with the RBAC the chart renders: the UI
 * (no impersonation) gets and creates; a person (impersonated) in SETTERS
 * patches the named Secrets and nothing else; anyone else is forbidden. Like
 * a careless API, it answers every read and write with the whole Secret, data
 * included, whatever Accept asked for.
 */
function fakeApi() {
  const secrets = new Map()
  const seen = []
  let clock = 0
  const server = http.createServer(async (req, res) => {
    let text = ''
    for await (const chunk of req) text += chunk
    const url = new URL(req.url, 'http://x')
    const as = req.headers['impersonate-user']
    const groups = req.headersDistinct['impersonate-group'] ?? []
    seen.push({
      method: req.method,
      path: url.pathname,
      as,
      groups,
      accept: req.headers.accept,
      body: text ? JSON.parse(text) : undefined,
    })
    const json = (status, value) => {
      res.writeHead(status, { 'content-type': 'application/json' })
      res.end(JSON.stringify(value))
    }
    const forbidden = (verb, name) =>
      json(403, {
        kind: 'Status',
        status: 'Failure',
        code: 403,
        reason: 'Forbidden',
        message: `secrets "${name}" is forbidden: User "${as ?? 'system:serviceaccount:thopus-system:thopus-ui'}" cannot ${verb} resource "secrets" in API group "" in the namespace "${NS}"`,
      })
    const now = () => new Date(Date.UTC(2026, 11, 9, 12, 0, clock++)).toISOString()
    const name = url.pathname.slice(SECRETS.length + 1)
    if (req.method === 'GET' && url.pathname.startsWith(`${SECRETS}/`)) {
      if (as) return forbidden('get', name)
      const s = secrets.get(name)
      return s
        ? json(200, s)
        : json(404, { kind: 'Status', code: 404, reason: 'NotFound', message: `secrets "${name}" not found` })
    }
    if (req.method === 'POST' && url.pathname === SECRETS) {
      if (as) return forbidden('create', '')
      const obj = JSON.parse(text)
      if (secrets.has(obj.metadata.name))
        return json(409, { kind: 'Status', code: 409, reason: 'AlreadyExists', message: 'exists' })
      const made = {
        ...obj,
        metadata: {
          ...obj.metadata,
          managedFields: [{ manager: 'thopus-ui', operation: 'Update', time: now(), fieldsV1: { 'f:type': {} } }],
        },
      }
      secrets.set(obj.metadata.name, made)
      return json(201, made)
    }
    if (req.method === 'PATCH' && url.pathname.startsWith(`${SECRETS}/`)) {
      if (as && groups.includes(SETTERS) && name === 'openai-credentials') {
        // What the API server answers a patch it finds invalid: the patch itself, in the message.
        return json(422, {
          kind: 'Status',
          status: 'Failure',
          code: 422,
          reason: 'Invalid',
          message: `"" is invalid: patch: Invalid value: ${JSON.stringify(text)}: illegal base64 data at input byte 24`,
        })
      }
      if (!as || !groups.includes(SETTERS) || name !== 'claude-credentials') return forbidden('patch', name)
      const s = secrets.get(name)
      if (!s)
        return json(404, { kind: 'Status', code: 404, reason: 'NotFound', message: `secrets "${name}" not found` })
      const patch = JSON.parse(text)
      s.data = { ...(s.data ?? {}), ...patch.data }
      s.metadata.annotations = { ...(s.metadata.annotations ?? {}), ...patch.metadata.annotations }
      const fields = Object.fromEntries(Object.keys(patch.data).map((k) => [`f:${k}`, {}]))
      s.metadata.managedFields = [
        ...s.metadata.managedFields.filter((m) => m.manager !== 'thopus-ui'),
        { manager: 'thopus-ui', operation: 'Update', time: now(), fieldsV1: { 'f:data': fields } },
      ]
      return json(200, s)
    }
    json(404, { kind: 'Status', code: 404, reason: 'NotFound', message: 'no route' })
  })
  return { server, secrets, seen }
}

/** Serves createCredentials alone, with `who` deciding who is signed in from the x-test-person header. */
function credentialsServer(upstreamUrl, logs, names = ['claude-credentials', 'openai-credentials']) {
  const upstream = resolveUpstream({ K8S_API: upstreamUrl })
  const people = {
    alice: { user: 'oidc:alice@example.com', groups: [SETTERS, 'oidc:everyone'] },
    bob: { user: 'oidc:bob@example.com', groups: ['oidc:everyone'] },
  }
  // The server's own requestJson is not exported; this is the same request, minimal.
  const request = (apiPath, { method = 'GET', search = '', contentType, body, as, accept } = {}) =>
    new Promise((resolve, reject) => {
      const headers = { accept: accept ?? 'application/json' }
      if (contentType) headers['content-type'] = contentType
      if (as) {
        headers['impersonate-user'] = as.user
        headers['impersonate-group'] = as.groups
      }
      const req = http.request(new URL(`${apiPath}${search}`, upstream.url), { method, headers }, (r) => {
        let t = ''
        r.on('data', (c) => (t += c))
        r.on('end', () => resolve({ status: r.statusCode, body: t ? JSON.parse(t) : undefined }))
      })
      req.on('error', reject)
      req.end(body === undefined ? undefined : JSON.stringify(body))
    })
  const send = (res, status, body, headers = {}) => {
    res.writeHead(status, { 'content-type': 'text/plain', ...headers })
    res.end(body)
  }
  const sendStatus = (res, code, reason, message, headers = {}) =>
    send(res, code, JSON.stringify({ kind: 'Status', code, reason, message }), {
      'content-type': 'application/json',
      ...headers,
    })
  const readBody = (req, limit) =>
    new Promise((resolve) => {
      let t = ''
      req.on('data', (c) => (t += c))
      req.on('end', () => resolve(Buffer.byteLength(t) > limit ? undefined : t))
    })
  const handle = createCredentials({
    names,
    namespace: NS,
    request,
    who: (req) => people[req.headers['x-test-person']],
    log: (line) => logs.push(line),
    send,
    sendStatus,
    isCrossSite: (req) => Boolean(req.headers.origin) && new URL(req.headers.origin).host !== req.headers.host,
    readBody,
  })
  return http.createServer((req, res) => {
    if (!handle(req, res, new URL(req.url, 'http://x'))) send(res, 404, 'not here')
  })
}

describe('the model keys, write-only (#614)', () => {
  let api
  let apiUrl
  let ui
  let base
  const logs = []

  before(async () => {
    api = fakeApi()
    apiUrl = await listen(api.server)
    ui = credentialsServer(apiUrl, logs)
    base = await listen(ui)
  })
  after(async () => {
    await close(ui)
    await close(api.server)
  })
  beforeEach(() => {
    api.seen.length = 0
    logs.length = 0
  })

  const set = (person, name, body, headers = {}) =>
    fetch(`${base}/ui/credentials/${name}`, {
      method: 'POST',
      headers: { 'content-type': 'application/json', ...(person ? { 'x-test-person': person } : {}), ...headers },
      body: typeof body === 'string' ? body : JSON.stringify(body),
    })

  it('makes each missing Secret, empty, as the UI, and shows no key set', async () => {
    const res = await fetch(`${base}/ui/credentials`)
    assert.equal(res.status, 200)
    assert.deepEqual(await res.json(), {
      namespace: NS,
      secrets: [
        { name: 'claude-credentials', exists: true, keys: [] },
        { name: 'openai-credentials', exists: true, keys: [] },
      ],
    })
    const creates = api.seen.filter((r) => r.method === 'POST')
    assert.deepEqual(
      creates.map((r) => [r.as, r.body.metadata.name, r.body.data]),
      [
        [undefined, 'claude-credentials', undefined],
        [undefined, 'openai-credentials', undefined],
      ],
      'made by the UI itself, with no data',
    )
    assert.ok(
      api.seen.every((r) => r.accept.startsWith('application/json;as=PartialObjectMetadata')),
      'every request asks for metadata only',
    )
  })

  it("sets a key as the person signed in, and never returns or logs the Secret's data", async () => {
    const token = randomBytes(24).toString('base64url')
    const encoded = Buffer.from(token).toString('base64')
    const other = randomBytes(24).toString('base64url')
    api.secrets.get('claude-credentials').data = { ANTHROPIC_API_KEY: Buffer.from(other).toString('base64') }

    const res = await set('alice', 'claude-credentials', { key: 'CLAUDE_CODE_OAUTH_TOKEN', value: `  ${token}\n` })
    const text = await res.text()
    assert.equal(res.status, 200, text)
    const patch = api.seen.find((r) => r.method === 'PATCH')
    assert.equal(patch.as, 'oidc:alice@example.com')
    assert.deepEqual(patch.groups, [SETTERS, 'oidc:everyone'])
    assert.deepEqual(patch.body, {
      metadata: { annotations: { [`${SET_BY_PREFIX}CLAUDE_CODE_OAUTH_TOKEN`]: 'oidc:alice@example.com' } },
      data: { CLAUDE_CODE_OAUTH_TOKEN: encoded },
    })
    assert.deepEqual(
      api.secrets.get('claude-credentials').data,
      { ANTHROPIC_API_KEY: Buffer.from(other).toString('base64'), CLAUDE_CODE_OAUTH_TOKEN: encoded },
      'a merge patch keeps the other keys',
    )
    const answer = JSON.parse(text)
    assert.equal(answer.name, 'claude-credentials')
    assert.deepEqual(
      answer.keys.map((k) => [k.key, k.setBy, typeof k.setAt]),
      [['CLAUDE_CODE_OAUTH_TOKEN', 'oidc:alice@example.com', 'string']],
    )

    const listed = await (await fetch(`${base}/ui/credentials`)).text()
    for (const [what, body] of [
      ['the write', text],
      ['the list', listed],
      ['the log', logs.join('\n')],
    ]) {
      for (const secret of [token, encoded, other, Buffer.from(other).toString('base64')]) {
        assert.ok(!body.includes(secret), `${what} holds a key's value`)
      }
      assert.ok(!/"data"/.test(body), `${what} holds a data field`)
    }
    assert.deepEqual(logs, [
      `UI action: set CLAUDE_CODE_OAUTH_TOKEN in Secret ${NS}/claude-credentials as oidc:alice@example.com`,
    ])
  })

  it("refuses a person outside the credential groups, with the API's word and nothing set", async () => {
    const before = JSON.stringify(api.secrets.get('claude-credentials').data)
    const res = await set('bob', 'claude-credentials', {
      key: 'CLAUDE_CODE_OAUTH_TOKEN',
      value: randomBytes(12).toString('hex'),
    })
    assert.equal(res.status, 403)
    const body = await res.json()
    assert.equal(body.reason, 'Forbidden')
    assert.match(body.message, /User "oidc:bob@example\.com" cannot patch resource "secrets"/)
    assert.equal(api.seen.find((r) => r.method === 'PATCH').as, 'oidc:bob@example.com')
    assert.equal(JSON.stringify(api.secrets.get('claude-credentials').data), before)
  })

  it('refuses a write with nobody signed in, from another site, or to a Secret not listed, before the API', async () => {
    const value = { key: 'CLAUDE_CODE_OAUTH_TOKEN', value: 'x' }
    for (const [why, res, code] of [
      ['nobody signed in', await set(undefined, 'claude-credentials', value), 401],
      ['another site', await set('alice', 'claude-credentials', value, { origin: 'https://evil.example' }), 403],
      ['a Secret not listed', await set('alice', 'webhook-cert', value), 404],
      ['not JSON', await set('alice', 'claude-credentials', value, { 'content-type': 'text/plain' }), 415],
      ['more fields', await set('alice', 'claude-credentials', { ...value, stringData: {} }), 400],
      ['a bad key', await set('alice', 'claude-credentials', { key: '../x', value: 'x' }), 422],
      ['an empty value', await set('alice', 'claude-credentials', { key: 'K', value: ' \n ' }), 422],
      ['a line break inside', await set('alice', 'claude-credentials', { key: 'K', value: 'a\nb' }), 422],
    ]) {
      assert.equal(res.status, code, why)
    }
    assert.equal(api.seen.length, 0, 'nothing reached the API')
  })

  it("never passes on an API message that echoes the key's patch", async () => {
    const token = randomBytes(24).toString('base64url')
    const res = await set('alice', 'openai-credentials', { key: 'OPENAI_API_KEY', value: token })
    const text = await res.text()
    assert.equal(res.status, 422)
    assert.ok(!text.includes(token) && !text.includes(Buffer.from(token).toString('base64')), text)
    assert.match(JSON.parse(text).message, /refused OPENAI_API_KEY in Secret openai-credentials \(Invalid\)/)
    assert.ok(!logs.join('\n').includes(token))
  })

  it('reads nothing back: GET of one Secret is not a route', async () => {
    const res = await fetch(`${base}/ui/credentials/claude-credentials`)
    assert.equal(res.status, 405)
    assert.equal(res.headers.get('allow'), 'POST')
    assert.equal(api.seen.length, 0)
  })

  it('makes a Secret deleted since again, as the UI, then writes as the person', async () => {
    api.secrets.delete('claude-credentials')
    const res = await set('alice', 'claude-credentials', {
      key: 'ANTHROPIC_API_KEY',
      value: randomBytes(12).toString('hex'),
    })
    assert.equal(res.status, 200)
    assert.deepEqual(
      api.seen.map((r) => [r.method, r.as]),
      [
        ['PATCH', 'oidc:alice@example.com'],
        ['GET', undefined],
        ['POST', undefined],
        ['PATCH', 'oidc:alice@example.com'],
      ],
    )
  })
})

describe('describeSecret', () => {
  it("takes the keys and times from managedFields and who from the UI's annotations, never data", () => {
    const got = describeSecret('claude-credentials', {
      annotations: { [`${SET_BY_PREFIX}OPENAI_API_KEY`]: 'oidc:carol@example.com' },
      managedFields: [
        {
          manager: 'kubectl-create',
          time: '2026-12-01T00:00:00Z',
          fieldsV1: { 'f:data': { 'f:CLAUDE_CODE_OAUTH_TOKEN': {}, '.': {} } },
        },
        { manager: 'thopus-ui', time: '2026-12-02T00:00:00Z', fieldsV1: { 'f:data': { 'f:OPENAI_API_KEY': {} } } },
        { manager: 'thopus-ui', time: '2026-12-03T00:00:00Z', fieldsV1: { 'f:metadata': {} } },
      ],
      data: { CLAUDE_CODE_OAUTH_TOKEN: 'c2VjcmV0' },
    })
    assert.deepEqual(got, {
      name: 'claude-credentials',
      exists: true,
      keys: [
        { key: 'CLAUDE_CODE_OAUTH_TOKEN', setAt: '2026-12-01T00:00:00Z' },
        { key: 'OPENAI_API_KEY', setAt: '2026-12-02T00:00:00Z', setBy: 'oidc:carol@example.com' },
      ],
    })
  })
})

describe('credentialsFromEnv', () => {
  it('is off without UI_CREDENTIALS, and needs the namespace with it', () => {
    assert.equal(credentialsFromEnv({}), undefined)
    assert.deepEqual(
      credentialsFromEnv({ UI_CREDENTIALS: 'claude-credentials, claude-credentials,x', UI_CREDENTIALS_NAMESPACE: NS }),
      {
        names: ['claude-credentials', 'x'],
        namespace: NS,
      },
    )
    assert.throws(() => credentialsFromEnv({ UI_CREDENTIALS: 'claude-credentials' }), /UI_CREDENTIALS_NAMESPACE/)
    assert.throws(
      () => credentialsFromEnv({ UI_CREDENTIALS: 'Bad_Name', UI_CREDENTIALS_NAMESPACE: NS }),
      /not a Secret's name/,
    )
  })
})

describe('the server with the model keys', () => {
  let api
  let server
  let base
  before(async () => {
    api = fakeApi()
    const apiUrl = await listen(api.server)
    const options = { upstream: resolveUpstream({ K8S_API: apiUrl }), log: () => {}, distDir: '/nonexistent' }
    server = createServer({
      ...options,
      actions: 'oidc',
      oidc: undefined,
      credentials: { names: ['claude-credentials'], namespace: NS },
    })
    base = await listen(server)
  })
  after(async () => {
    await close(server)
    await close(api.server)
  })

  it('names the Secrets on /ui/session, lists them, and takes no write with nobody signed in', async () => {
    const session = await (await fetch(`${base}/ui/session`)).json()
    assert.deepEqual(session.credentials, ['claude-credentials'])
    assert.equal((await fetch(`${base}/ui/credentials`)).status, 200)
    const res = await fetch(`${base}/ui/credentials/claude-credentials`, {
      method: 'POST',
      headers: { 'content-type': 'application/json' },
      body: JSON.stringify({ key: 'CLAUDE_CODE_OAUTH_TOKEN', value: 'x' }),
    })
    assert.equal(res.status, 401)
  })

  it('takes no model key without OIDC, whatever UI_CREDENTIALS says', async () => {
    const off = createServer({
      upstream: resolveUpstream({ K8S_API: 'http://127.0.0.1:1' }),
      log: () => {},
      distDir: '/nonexistent',
      actions: 'service-account',
      credentials: { names: ['claude-credentials'], namespace: NS },
    })
    const offBase = await listen(off)
    try {
      assert.equal((await (await fetch(`${offBase}/ui/session`)).json()).credentials, undefined)
      const res = await fetch(`${offBase}/ui/credentials`)
      assert.equal(res.status, 404)
    } finally {
      await close(off)
    }
  })
})
