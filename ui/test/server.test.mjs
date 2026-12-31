// Tests for server.mjs against a fake Kubernetes API: the proxy is GET-only,
// strips client credentials, streams watches, and serves the built files.
// Run with: node --test test/server.test.mjs

import assert from 'node:assert/strict'
import { createHash, generateKeyPairSync, randomBytes, sign } from 'node:crypto'
import { mkdtemp, mkdir, rm, writeFile } from 'node:fs/promises'
import http from 'node:http'
import { tmpdir } from 'node:os'
import path from 'node:path'
import { after, before, describe, it } from 'node:test'
import { DEFAULT_COMPONENTS } from '../health.mjs'
import { identity, oidcFromEnv } from '../oidc.mjs'
import { actionsFromEnv, allowedHostsFromEnv, createServer, gitLinksFromEnv, resolveUpstream } from '../server.mjs'
import { fakeApi, listen as listenFake } from './fakeApi.mjs'

// The SHA256SUMS ui/Dockerfile writes next to the Session client binaries, in
// sha256sum's format, over the fixtures below (#1175).
const SUMS = ['amd64', 'arm64']
  .map((arch) => `${createHash('sha256').update(`ELF ${arch}`).digest('hex')}  thopus-session-linux-${arch}\n`)
  .join('')

/** Starts a server on a free port and returns its base URL. */
function listen(server) {
  return new Promise((resolve) => {
    server.listen(0, '127.0.0.1', () => resolve(`http://127.0.0.1:${server.address().port}`))
  })
}

/** Sends one request with the given Host header, which fetch() won't set. */
function request(base, method, p, host, body) {
  return new Promise((resolve, reject) => {
    const headers = { host }
    if (body !== undefined) headers['content-type'] = 'application/json'
    const req = http.request(`${base}${p}`, { method, headers }, (res) => {
      let text = ''
      res.on('data', (chunk) => (text += chunk))
      res.on('end', () => resolve({ status: res.statusCode, text }))
    })
    req.on('error', reject)
    req.end(body === undefined ? undefined : JSON.stringify(body))
  })
}

function close(server) {
  server.closeAllConnections?.()
  return new Promise((resolve) => server.close(() => resolve()))
}

/** A credential the browser sends; the server never passes it on. */
const browserToken = randomBytes(18).toString('base64url')

/** The request sources of the fake API's Problem "sourced" (made-up names and keys). */
const SOURCES = [
  {
    name: 'product',
    linear: { team: 'ENG', label: 'factory' },
    credentialsSecretRef: { name: 'product-linear' },
    mode: 'Ask',
    accepted: [412],
    declined: [415],
  },
  {
    name: 'support',
    jira: { site: 'https://acme.example', cloudID: 'c1', project: 'SHOP', label: 'factory' },
    credentialsSecretRef: { name: 'acme-jira' },
  },
]

/**
 * A source whose free text holds what Go's JSON encoder escapes (`&`, `<`, `>`,
 * U+2028) and this server's does not (#163): made-up values.
 */
const TEXTY = {
  name: 'rnd',
  linear: { team: 'R&D<ops>', label: 'R&D \u2028 <b>' },
  credentialsSecretRef: { name: 'rnd-linear' },
  mode: 'Ask',
  accepted: [3],
}

/** The entry of the fake API's Problem "odd", which a test sets to one the CRD would refuse. */
const odd = { entry: {} }

/** The commit the fake API's waiting Task is at (#574). */
const WAITING_AT = '0123456789abcdef0123456789abcdef01234567'

/** The digest of the template the fake API's Problem "templated" waits with (#935). */
const DRAFT = `sha256:${'0a1b2c3d'.repeat(8)}`

/** What the Problem steered lists in spec.contextChanges (#808). */
const CONTEXT_CHANGES = ['ch-1', 'ch-2'].map((id) => ({
  id,
  read: '0123456789abcdef0123456789abcdef01234567',
  text: '- {remove: gift-wrap, why: "no longer offered"}',
}))

/** Where the fake's Units ship: one entry pinned, one approved (#994). */
const SHIPS = [
  { target: 'staging', version: 'v1.2.0' },
  { target: 'prod', after: 'staging', approved: 'v1.1.0' },
]

/** Where the fake API's Crew orders-api and its app's entry send their releases, by a made-up Secret's name. */
const GITHUB = { repository: 'webshop-co/orders-api', tokenSecretRef: { name: 'orders-api-github' } }

describe('server.mjs', () => {
  /** Requests the fake API server has seen. */
  const seen = []
  /** Watch responses still open, so the test can write to them. */
  const watches = []
  let upstream
  let upstreamUrl
  let server
  let base
  let dist
  // Counts the reads of an object named "moving": its resourceVersion.
  let moves = 0
  /** The app whose approval rules are written (#994), and what the person may not: `meanwhile` lands before a patch. */
  let ruled

  before(async () => {
    upstream = http.createServer(async (req, res) => {
      let text = ''
      for await (const chunk of req) text += chunk
      seen.push({
        method: req.method,
        url: req.url,
        headers: req.headers,
        groups: req.headersDistinct['impersonate-group'],
        body: text ? JSON.parse(text) : undefined,
      })
      const url = new URL(req.url, 'http://x')
      const json = (status, value) => {
        res.writeHead(status, { 'content-type': 'application/json' })
        res.end(JSON.stringify(value))
      }
      const units = '/apis/factory.thopus.io/v1beta1/namespaces/webshop/units/'
      if (req.method === 'GET' && ['shipping', 'moving', 'denied'].some((n) => url.pathname === units + n)) {
        // Units that ship (#994); "moving" gets a new spec between the page's read and its patch.
        const name = url.pathname.slice(units.length)
        const generation = name === 'moving' && seen.some((r) => r.method === 'PATCH') ? 8 : 7
        return json(200, { kind: 'Unit', metadata: { name, generation }, spec: { deploy: SHIPS } })
      }
      if (url.pathname === '/apis/authorization.k8s.io/v1/selfsubjectaccessreviews') {
        const { group, resource, verb } = seen.at(-1).body.spec.resourceAttributes
        return json(201, { status: { allowed: !ruled.mayNot.includes(`${group}/${resource}/${verb}`) } })
      }
      if (url.pathname.endsWith('/problems/ruled')) {
        const stored = () => ({
          kind: 'Problem',
          metadata: { name: 'ruled', generation: ruled.generation },
          spec: ruled.spec,
        })
        if (req.method === 'GET') return json(200, stored())
        ruled.meanwhile?.()
        const [test, set] = seen.at(-1).body
        if (ruled.refuses || test.value !== ruled.generation)
          return json(422, {
            kind: 'Status',
            code: 422,
            reason: 'Invalid',
            message: ruled.refuses ?? 'rejected our request',
          })
        ruled.set = set
        return json(200, stored())
      }
      if (url.pathname.endsWith('/crews/ruled')) {
        const stored = () => ({
          kind: 'Crew',
          metadata: { name: 'ruled', generation: ruled.generation },
          spec: ruled.spec,
        })
        if (req.method === 'GET') return json(200, stored())
        ruled.meanwhile?.()
        const [test, ...set] = seen.at(-1).body
        if (ruled.refuses || test.value !== ruled.generation)
          return json(422, { kind: 'Status', code: 422, reason: 'Invalid', message: ruled.refuses ?? 'rejected' })
        ruled.set = set
        return json(200, stored())
      }
      if ((req.method === 'POST' || req.method === 'PATCH') && url.pathname.endsWith('/denied')) {
        return json(422, { kind: 'Status', code: 422, reason: 'Invalid', message: 'spec.parallel: must be at least 1' })
      }
      if (req.method === 'PATCH' && url.pathname.endsWith('/moving')) {
        // What the API server answers a JSON patch whose test fails: no word of the object having changed.
        return json(422, {
          kind: 'Status',
          status: 'Failure',
          code: 422,
          reason: 'Invalid',
          message: 'the server rejected our request due to an error in our request',
          details: {},
        })
      }
      if (req.method === 'POST' || req.method === 'PATCH') {
        return json(req.method === 'POST' ? 201 : 200, { kind: 'Problem', metadata: { name: 'echo' } })
      }
      if (url.pathname.endsWith('/moving')) {
        // An object with no list yet that something else writes between any two reads.
        moves += 1
        return json(200, { metadata: { name: 'moving', resourceVersion: String(moves) }, spec: {} })
      }
      const problems = '/apis/factory.thopus.io/v1beta1/namespaces/webshop/problems/'
      if (url.pathname === '/apis/factory.thopus.io/v1beta1/namespaces/webshop/projects') {
        return json(200, { kind: 'ProjectList', metadata: {}, items: [{ metadata: { name: 'webshop' } }] })
      }
      if (url.pathname === '/apis/factory.thopus.io/v1beta1/namespaces/webshop/gitproviders') {
        return json(200, { kind: 'GitProviderList', metadata: {}, items: [{ metadata: { name: 'forge' } }] })
      }
      if (url.pathname === '/apis/factory.thopus.io/v1beta1/namespaces/webshop/agents') {
        // Those that can plan, and one of each that can't (#962).
        const outside = (name, external, reason) => ({
          metadata: { name },
          spec: { harness: 'external', external: { account: `webshop-${name}`, roles: ['planner'], ...external } },
          status: { conditions: reason ? [{ type: 'Connected', status: 'False', reason }] : [] },
        })
        return json(200, {
          kind: 'AgentList',
          metadata: {},
          items: [
            { metadata: { name: 'planner' }, spec: {} },
            outside('my-ai'),
            outside('soon', {}, 'WaitingForSignIn'),
            outside('builder', { roles: ['implementer'] }),
            outside('halted', { stopped: true }),
            outside('refused', {}, 'AccountRefused'),
          ],
        })
      }
      if (url.pathname === `${problems}lens`) {
        return json(200, {
          kind: 'Problem',
          metadata: { name: 'lens', resourceVersion: '7' },
          spec: { prompts: ['a'], releases: [{ unit: 'orders-api', github: GITHUB }] },
        })
      }
      if (url.pathname === `${problems}full`) {
        const prompts = Array.from({ length: 50 }, (_, i) => `p${i + 1}`)
        return json(200, {
          kind: 'Problem',
          metadata: { name: 'full', resourceVersion: '9' },
          spec: { prompts },
          status: { promptsPlanned: 49 },
        })
      }
      if (url.pathname === `${problems}steered`) {
        // Two changes of its context sent: the operator answered the first (#808).
        return json(200, {
          kind: 'Problem',
          metadata: { name: 'steered', resourceVersion: '15' },
          spec: { idea: 'x', contextChanges: CONTEXT_CHANGES },
          status: { contextChanges: [{ id: CONTEXT_CHANGES[0].id, state: 'Applied' }] },
        })
      }
      if (url.pathname === `${problems}sourced`) {
        const spec = { idea: 'x', requestSources: SOURCES }
        return json(200, { kind: 'Problem', metadata: { name: 'sourced', resourceVersion: '12', generation: 3 }, spec })
      }
      if (url.pathname === `${problems}texty`) {
        const spec = { idea: 'x', requestSources: [TEXTY] }
        return json(200, { kind: 'Problem', metadata: { name: 'texty', resourceVersion: '13', generation: 4 }, spec })
      }
      if (url.pathname === `${problems}odd`) {
        const spec = { idea: 'x', requestSources: [odd.entry] }
        const generation = odd.generation === undefined ? 2 : odd.generation
        return json(200, { kind: 'Problem', metadata: { name: 'odd', resourceVersion: '14', generation }, spec })
      }
      if (url.pathname.startsWith(`${problems}templated`)) {
        // Templates that agents drafted: templated waits, templated-declined was told No, templated-accepted Yes (#935).
        const state = { '-declined': 'Declined', '-accepted': 'Accepted' }[url.pathname.split('templated')[1]]
        return json(200, {
          kind: 'Problem',
          metadata: { name: 'templated', resourceVersion: '16' },
          spec: { idea: 'x' },
          status: { draft: { framework: 'hono', state: state ?? 'Waiting', digest: DRAFT } },
        })
      }
      if (url.pathname === `${problems}fresh`) {
        return json(200, { kind: 'Problem', metadata: { name: 'fresh', resourceVersion: '8' }, spec: { idea: 'x' } })
      }
      const tasks = '/apis/factory.thopus.io/v1beta1/namespaces/webshop/tasks/'
      if (req.method === 'GET' && url.pathname === `${tasks}orders-api-4-spec`) {
        // A spec at its review point, waiting for a person at WAITING_AT (#574).
        const status = { phase: 'AwaitingApproval', commit: WAITING_AT }
        return json(200, { kind: 'Task', metadata: { name: 'orders-api-4-spec', resourceVersion: '21' }, status })
      }
      if (req.method === 'GET' && url.pathname === `${tasks}orders-api-5`) {
        // A change that waited, now in its next round.
        const status = { phase: 'Running', commit: WAITING_AT }
        return json(200, { kind: 'Task', metadata: { name: 'orders-api-5', resourceVersion: '22' }, status })
      }
      if (url.pathname === '/apis/factory.thopus.io/v1beta1/namespaces/webshop/crews/orders-api') {
        const spec = { publishReleases: { github: GITHUB } }
        return json(200, { kind: 'Crew', metadata: { name: 'orders-api', resourceVersion: '7' }, spec })
      }
      if (url.pathname === '/apis/factory.thopus.io/v1beta1/namespaces/webshop/crews/timed') {
        const schedules = [{ name: 'flakes', cron: '0 2 * * *', timeZone: 'UTC', goal: 'Find the flaky tests.' }]
        return json(200, { kind: 'Crew', metadata: { name: 'timed', resourceVersion: '4' }, spec: { schedules } })
      }
      if (url.pathname === `${problems}gone`) {
        return json(404, { kind: 'Status', code: 404, reason: 'NotFound', message: 'problems "gone" not found' })
      }
      if (url.pathname === '/apis/factory.thopus.io/v1beta1/namespaces/webshop/crews/gone') {
        return json(404, { kind: 'Status', code: 404, reason: 'NotFound', message: 'crews "gone" not found' })
      }
      if (url.searchParams.get('watch') === '1' && url.searchParams.get('resourceVersion') === 'old') {
        res.writeHead(410, { 'content-type': 'application/json' })
        return res.end(
          JSON.stringify({ kind: 'Status', code: 410, reason: 'Expired', message: 'too old resource version' }),
        )
      }
      if (url.searchParams.get('watch') === '1') {
        res.writeHead(200, { 'content-type': 'application/json', 'transfer-encoding': 'chunked' })
        res.write('{"type":"ADDED","object":{"metadata":{"name":"a","resourceVersion":"2"}}}\n')
        watches.push(res)
        return
      }
      const headers = { 'content-type': 'application/json', 'set-cookie': 'upstream=1', 'www-authenticate': 'x' }
      if (url.pathname.includes('/v1alpha1/')) {
        // What the API server adds to a response at a deprecated version.
        headers.warning =
          '299 - "factory.thopus.io/v1alpha1 is deprecated since v0.30.0; use factory.thopus.io/v1beta1."'
      }
      res.writeHead(200, headers)
      res.end(JSON.stringify({ kind: 'UnitList', metadata: { resourceVersion: '1' }, items: [] }))
    })
    upstreamUrl = await listen(upstream)

    dist = await mkdtemp(path.join(tmpdir(), 'c4ui-dist-'))
    await mkdir(path.join(dist, 'assets'))
    await writeFile(path.join(dist, 'index.html'), '<!doctype html><title>thopus</title>')
    await writeFile(path.join(dist, 'assets', 'app-123.js'), 'console.log(1)')
    await writeFile(path.join(path.dirname(dist), 'c4ui-secret.txt'), 'outside dist')
    await mkdir(path.join(dist, 'downloads'))
    await writeFile(path.join(dist, 'downloads', 'thopus-session-linux-amd64'), 'ELF amd64')
    await writeFile(path.join(dist, 'downloads', 'thopus-session-linux-arm64'), 'ELF arm64')
    await writeFile(path.join(dist, 'downloads', 'SHA256SUMS'), SUMS)
    await writeFile(path.join(dist, 'downloads', 'notes.txt'), 'not a download')

    server = createServer({
      distDir: dist,
      downloadsDir: path.join(dist, 'downloads'),
      upstream: resolveUpstream({ K8S_API: upstreamUrl }),
      log: () => {},
    })
    base = await listen(server)
  })

  after(async () => {
    for (const res of watches) res.end()
    await close(server)
    await close(upstream)
    await rm(dist, { recursive: true, force: true })
    await rm(path.join(path.dirname(dist), 'c4ui-secret.txt'), { force: true })
  })

  it('answers /healthz', async () => {
    const res = await fetch(`${base}/healthz`)
    assert.equal(res.status, 200)
    assert.equal(await res.text(), 'ok\n')
  })

  it('answers /factory/health with a summary read by the server itself', async () => {
    seen.length = 0
    const res = await fetch(`${base}/factory/health`, { headers: { authorization: `Bearer ${browserToken}` } })
    assert.equal(res.status, 200)
    const health = await res.json()
    assert.ok(Array.isArray(health.components) && health.components.length > 0)
    assert.equal(typeof health.agents.maxSandboxes, 'number')
    // Pods only in the components' and the Projects' namespaces, never cluster-wide (#1080).
    const namespaces = [...new Set(DEFAULT_COMPONENTS.map((c) => c.namespace))]
    assert.deepEqual(
      seen.map((r) => r.url).sort(),
      [
        '/api/v1/nodes',
        '/apis/factory.thopus.io/v1beta1/projects',
        '/apis/metrics.k8s.io/v1beta1/nodes',
        ...namespaces.map((ns) => `/api/v1/namespaces/${ns}/pods`),
        ...namespaces.map((ns) => `/apis/metrics.k8s.io/v1beta1/namespaces/${ns}/pods`),
      ].sort(),
    )
    assert.ok(seen.every((r) => r.method === 'GET' && !r.headers.authorization))
  })

  it('refuses other methods on /factory/health', async () => {
    const res = await fetch(`${base}/factory/health`, { method: 'POST' })
    assert.equal(res.status, 405)
  })

  it('proxies GET to the API with path and query, and without client credentials', async () => {
    seen.length = 0
    const res = await fetch(`${base}/k8s/apis/factory.thopus.io/v1beta1/namespaces/webshop/units?limit=5`, {
      headers: {
        authorization: `Bearer ${browserToken}`,
        cookie: `session=${browserToken}`,
        'impersonate-user': 'system:admin',
        'x-remote-user': 'admin',
        accept: 'application/json',
      },
    })
    assert.equal(res.status, 200)
    assert.equal((await res.json()).kind, 'UnitList')
    assert.equal(seen.length, 1)
    const [req] = seen
    assert.equal(req.method, 'GET')
    assert.equal(req.url, '/apis/factory.thopus.io/v1beta1/namespaces/webshop/units?limit=5')
    assert.equal(req.headers.authorization, undefined)
    assert.equal(req.headers.cookie, undefined)
    assert.equal(req.headers['impersonate-user'], undefined)
    assert.equal(req.headers['x-remote-user'], undefined)
    assert.equal(req.headers.accept, 'application/json')
    // Nothing from the API that could set state in the browser comes back.
    assert.equal(res.headers.get('set-cookie'), null)
    assert.equal(res.headers.get('www-authenticate'), null)
  })

  it('passes the deprecation Warning header of a response at a deprecated version to the browser (#1618)', async () => {
    const res = await fetch(`${base}/k8s/apis/factory.thopus.io/v1alpha1/namespaces/webshop/units`)
    assert.equal(res.status, 200)
    assert.equal(
      res.headers.get('warning'),
      '299 - "factory.thopus.io/v1alpha1 is deprecated since v0.30.0; use factory.thopus.io/v1beta1."',
    )
    // A response at the current version carries none.
    const current = await fetch(`${base}/k8s/apis/factory.thopus.io/v1beta1/namespaces/webshop/units`)
    assert.equal(current.headers.get('warning'), null)
  })

  it('reads the factory kinds across namespaces: Tasks, Agents and Crews', async () => {
    for (const plural of ['tasks', 'agents', 'crews']) {
      seen.length = 0
      const res = await fetch(`${base}/k8s/apis/factory.thopus.io/v1beta1/${plural}`)
      assert.equal(res.status, 200)
      assert.deepEqual(
        seen.map((r) => [r.method, r.url]),
        [['GET', `/apis/factory.thopus.io/v1beta1/${plural}`]],
      )
    }
  })

  for (const method of ['POST', 'PUT', 'PATCH', 'DELETE', 'HEAD', 'OPTIONS']) {
    it(`rejects ${method} under /k8s/ with 405 and never calls the API`, async () => {
      seen.length = 0
      const res = await fetch(`${base}/k8s/apis/factory.thopus.io/v1beta1/namespaces/webshop/units/orders-api`, {
        method,
        body: method === 'POST' || method === 'PUT' || method === 'PATCH' ? '{}' : undefined,
      })
      assert.equal(res.status, 405)
      assert.equal(res.headers.get('allow'), 'GET')
      assert.equal(seen.length, 0)
    })
  }

  describe('the three writes', () => {
    const problemsPath = '/k8s/apis/factory.thopus.io/v1beta1/namespaces/webshop/problems'
    const problem = {
      apiVersion: 'factory.thopus.io/v1beta1',
      kind: 'Problem',
      metadata: { name: 'lens', namespace: 'webshop', labels: { x: 'y' }, finalizers: ['f'] },
      spec: { idea: 'A camera app that reads labels aloud' },
    }
    const prompt = (value = 'Add a dark mode') => [{ op: 'add', path: '/spec/prompts/-', value }]
    const write = (
      method,
      p,
      body,
      type = method === 'PATCH' ? 'application/json-patch+json' : 'application/json',
      headers = {},
    ) =>
      fetch(`${base}${p}`, {
        method,
        headers: { 'content-type': type, authorization: `Bearer ${browserToken}`, ...headers },
        body: typeof body === 'string' ? body : JSON.stringify(body),
      })

    it('creates a Problem: only its name and spec go upstream, after checking the namespace holds a Project', async () => {
      seen.length = 0
      const res = await write('POST', problemsPath, problem)
      assert.equal(res.status, 201)
      assert.equal((await res.json()).kind, 'Problem')
      assert.deepEqual(
        seen.map((r) => [r.method, r.url]),
        [
          ['GET', '/apis/factory.thopus.io/v1beta1/namespaces/webshop/projects'],
          ['POST', '/apis/factory.thopus.io/v1beta1/namespaces/webshop/problems?fieldManager=thopus-ui'],
        ],
      )
      const post = seen[1]
      assert.equal(post.headers['content-type'], 'application/json')
      assert.equal(post.headers.authorization, undefined)
      assert.deepEqual(post.body, {
        apiVersion: 'factory.thopus.io/v1beta1',
        kind: 'Problem',
        metadata: { name: 'lens', namespace: 'webshop' },
        spec: { idea: 'A camera app that reads labels aloud' },
      })
    })

    it("takes a new app's Git host only when it is one of the project's (#982)", async () => {
      const on = (gitProviderRef) =>
        write('POST', problemsPath, { ...problem, spec: { ...problem.spec, gitProviderRef } })
      seen.length = 0
      assert.equal((await on({ name: 'forge' })).status, 201)
      assert.deepEqual(
        seen.map((r) => `${r.method} ${r.url.split('/').at(-1)}`),
        ['GET projects', 'GET gitproviders', 'POST problems?fieldManager=thopus-ui'],
      )
      assert.deepEqual(seen[2].body.spec.gitProviderRef, { name: 'forge' })
      for (const ref of [{ name: 'elsewhere' }, { name: 'forge', namespace: 'other' }, {}, 'forge', null]) {
        seen.length = 0
        const res = await on(ref)
        assert.equal(res.status, 422, JSON.stringify(ref))
        assert.match((await res.json()).message, /^Project webshop has no Git host .* nothing was made/)
        assert.ok(seen.every((r) => r.method === 'GET'))
      }
    })

    it('takes a new app’s planner only when the project has it and it can plan (#962)', async () => {
      const by = (planner) =>
        write('POST', problemsPath, { ...problem, spec: { ...problem.spec, agents: { planner } } })
      for (const name of ['planner', 'my-ai', 'soon']) {
        seen.length = 0
        assert.equal((await by({ name })).status, 201, name)
        assert.deepEqual(seen.at(-1).body.spec.agents, { planner: { name } })
      }
      for (const [ref, words] of [
        [{ name: 'nobody' }, /^Project webshop has no agent named nobody/],
        [{ name: 'builder' }, /^Agent builder works outside thopus and isn’t let to plan/],
        [{ name: 'halted' }, /^Agent halted is not connected any more/],
        [{ name: 'refused' }, /^Agent refused is not connected any more/],
        [{ name: 'planner', namespace: 'other' }, /has no agent/],
        ['planner', /has no agent/],
        [null, /has no agent/],
      ]) {
        seen.length = 0
        const res = await by(ref)
        assert.equal(res.status, 422, JSON.stringify(ref))
        const { message } = await res.json()
        assert.match(message, words)
        assert.match(message, /so nothing was made/)
        assert.ok(seen.every((r) => r.method === 'GET'))
      }
    })

    it('adds a prompt to a Problem with exactly the patch it was sent', async () => {
      seen.length = 0
      const res = await write('PATCH', `${problemsPath}/lens`, prompt())
      assert.equal(res.status, 200)
      assert.deepEqual(
        seen.map((r) => [r.method, r.url]),
        [
          ['GET', '/apis/factory.thopus.io/v1beta1/namespaces/webshop/problems/lens'],
          ['PATCH', '/apis/factory.thopus.io/v1beta1/namespaces/webshop/problems/lens?fieldManager=thopus-ui'],
        ],
      )
      assert.equal(seen[1].headers['content-type'], 'application/json-patch+json')
      assert.deepEqual(seen[1].body, prompt())
    })

    it('adds the list for the first prompt, guarded by the resourceVersion it read', async () => {
      seen.length = 0
      const res = await write('PATCH', `${problemsPath}/fresh`, prompt('First'))
      assert.equal(res.status, 200)
      assert.deepEqual(seen[1].body, [
        { op: 'test', path: '/metadata/resourceVersion', value: '8' },
        { op: 'add', path: '/spec/prompts', value: ['First'] },
      ])
    })

    it('answers a Problem that changed while its first prompt was added as a Conflict that says so (#72)', async () => {
      seen.length = 0
      const res = await write('PATCH', `${problemsPath}/moving`, prompt('First'))
      assert.equal(res.status, 409)
      const answer = await res.json()
      assert.equal(answer.reason, 'Conflict')
      assert.equal(
        answer.message,
        'Problem webshop/moving changed while its first prompt was being added, so nothing was saved: ' +
          'adding it again the same way works',
      )
      assert.deepEqual(
        seen.map((r) => r.method),
        ['GET', 'PATCH', 'GET'],
      )
    })

    it('retires the planned prompts past the newest ten when it appends to a full list, in the same patch', async () => {
      seen.length = 0
      const res = await write('PATCH', `${problemsPath}/full`, prompt('p51'))
      assert.equal(res.status, 200)
      const numbered = (from, to) => Array.from({ length: to - from + 1 }, (_, i) => `p${from + i}`)
      assert.deepEqual(seen[1].body, [
        { op: 'test', path: '/spec/prompts', value: numbered(1, 50) },
        { op: 'replace', path: '/spec/prompts', value: numbered(40, 51) },
        { op: 'add', path: '/spec/promptsRetired', value: 39 },
      ])
    })

    it('pauses and resumes a Problem with exactly the patch it was sent', async () => {
      for (const value of [true, false]) {
        seen.length = 0
        const res = await write('PATCH', `${problemsPath}/lens`, [{ op: 'add', path: '/spec/paused', value }])
        assert.equal(res.status, 200)
        assert.deepEqual(
          seen.map((r) => [r.method, r.url]),
          [['PATCH', '/apis/factory.thopus.io/v1beta1/namespaces/webshop/problems/lens?fieldManager=thopus-ui']],
        )
        assert.deepEqual(seen[0].body, [{ op: 'add', path: '/spec/paused', value }])
      }
    })

    it("pauses and resumes a Problem's running Tasks with exactly the patch it was sent (#1995)", async () => {
      const pauseRuns = [
        { op: 'add', path: '/spec/paused', value: true },
        { op: 'add', path: '/spec/pauseRuns', value: true },
      ]
      const resumeRuns = [{ op: 'add', path: '/spec/pauseRuns', value: false }]
      const resumeAll = [
        { op: 'add', path: '/spec/paused', value: false },
        { op: 'add', path: '/spec/pauseRuns', value: false },
      ]
      for (const body of [pauseRuns, resumeRuns, resumeAll]) {
        seen.length = 0
        const res = await write('PATCH', `${problemsPath}/lens`, body)
        assert.equal(res.status, 200)
        assert.deepEqual(seen[0].body, body)
      }
    })

    it("passes the API's refusal back, such as a Problem that isn't there", async () => {
      seen.length = 0
      const res = await write('PATCH', `${problemsPath}/gone`, prompt())
      assert.equal(res.status, 404)
      assert.equal((await res.json()).reason, 'NotFound')
      assert.deepEqual(
        seen.map((r) => r.method),
        ['GET'],
      )
    })

    const refused = [
      [
        'a patch of another path',
        'PATCH',
        `${problemsPath}/lens`,
        [{ op: 'add', path: '/spec/idea', value: 'x' }],
        403,
      ],
      [
        'a patch replacing a prompt',
        'PATCH',
        `${problemsPath}/lens`,
        [{ op: 'replace', path: '/spec/prompts/0', value: 'x' }],
        403,
      ],
      ['a patch removing prompts', 'PATCH', `${problemsPath}/lens`, [{ op: 'remove', path: '/spec/prompts' }], 403],
      ['a patch with a second operation', 'PATCH', `${problemsPath}/lens`, [...prompt(), ...prompt()], 403],
      [
        'a patch pausing with a string',
        'PATCH',
        `${problemsPath}/lens`,
        [{ op: 'add', path: '/spec/paused', value: 'true' }],
        403,
      ],
      ['a patch removing paused', 'PATCH', `${problemsPath}/lens`, [{ op: 'remove', path: '/spec/paused' }], 403],
      [
        'a patch pausing runs with a string',
        'PATCH',
        `${problemsPath}/lens`,
        [{ op: 'add', path: '/spec/pauseRuns', value: 'true' }],
        403,
      ],
      ['a patch removing pauseRuns', 'PATCH', `${problemsPath}/lens`, [{ op: 'remove', path: '/spec/pauseRuns' }], 403],
      [
        'a pause with a prompt',
        'PATCH',
        `${problemsPath}/lens`,
        [{ op: 'add', path: '/spec/paused', value: true }, ...prompt()],
        403,
      ],

      [
        'a patch adding a list as the prompt',
        'PATCH',
        `${problemsPath}/lens`,
        [{ op: 'add', path: '/spec/prompts/-', value: ['x'] }],
        403,
      ],
      ['a patch with an extra field', 'PATCH', `${problemsPath}/lens`, [{ ...prompt()[0], from: '/spec/idea' }], 403],
      ['a patch of the status', 'PATCH', `${problemsPath}/lens/status`, prompt(), 405],
      [
        'a patch of another kind',
        'PATCH',
        '/k8s/apis/factory.thopus.io/v1beta1/namespaces/webshop/units/orders-api',
        prompt(),
        405,
      ],
      [
        'a context change, which takes actions on (#808)',
        'PATCH',
        '/k8s/apis/factory.thopus.io/v1beta1/namespaces/webshop/problems/steered',
        [{ op: 'add', path: '/spec/contextChanges/-', value: { ...CONTEXT_CHANGES[0], id: 'ch-3' } }],
        403,
      ],
      [
        'a schedule added to a Crew, which takes actions on (#72)',
        'PATCH',
        '/k8s/apis/factory.thopus.io/v1beta1/namespaces/webshop/crews/orders-api',
        [
          {
            op: 'add',
            path: '/spec/schedules/-',
            value: { name: 'dependencies', cron: '0 6 * * 1', timeZone: 'UTC', goal: 'Update them.' },
          },
        ],
        405,
      ],
      ['a patch of the Problem list', 'PATCH', problemsPath, prompt(), 403],
      [
        'a merge patch',
        'PATCH',
        `${problemsPath}/lens`,
        { spec: { prompts: ['x'] } },
        415,
        'application/merge-patch+json',
      ],
      ['a server-side apply', 'PATCH', `${problemsPath}/lens`, problem, 415, 'application/apply-patch+yaml'],
      ['a POST of another kind to the Problem path', 'POST', problemsPath, { ...problem, kind: 'Unit' }, 403],
      ['a POST of another API version', 'POST', problemsPath, { ...problem, apiVersion: 'factory.thopus.io/v2' }, 403],
      [
        'a POST of another kind',
        'POST',
        '/k8s/apis/factory.thopus.io/v1beta1/namespaces/webshop/units',
        { ...problem, kind: 'Unit' },
        405,
      ],
      [
        'a POST naming another namespace',
        'POST',
        problemsPath,
        { ...problem, metadata: { name: 'lens', namespace: 'kube-system' } },
        403,
      ],
      [
        'a POST to a namespace without a Project',
        'POST',
        '/k8s/apis/factory.thopus.io/v1beta1/namespaces/empty/problems',
        problem,
        403,
      ],
      ['a POST to one Problem', 'POST', `${problemsPath}/lens`, problem, 403],
      ['a POST of something else than JSON', 'POST', problemsPath, 'idea=x', 415, 'application/x-www-form-urlencoded'],
      ['a POST of malformed JSON', 'POST', problemsPath, '{', 403],
      [
        'a POST from another site',
        'POST',
        problemsPath,
        problem,
        403,
        'application/json',
        { origin: 'https://evil.example' },
      ],
      ['a POST too big', 'POST', problemsPath, { ...problem, spec: { idea: 'x'.repeat(70_000) } }, 413],
      [
        'an approval of a spec, which only a person signed in with OIDC makes (#574)',
        'PATCH',
        '/k8s/apis/factory.thopus.io/v1beta1/namespaces/webshop/tasks/orders-api-4-spec',
        { metadata: { annotations: { 'factory.thopus.io/approve-spec': WAITING_AT } } },
        405,
        'application/merge-patch+json',
      ],
      [
        'an answer about a template, which only a person signed in gives (#935)',
        'PATCH',
        `${problemsPath}/templated`,
        { spec: { templateAnswer: { digest: DRAFT, answer: 'Yes' } } },
        415,
        'application/merge-patch+json',
      ],
      [
        'what waits for a person, which only a person signed in says (#994)',
        'PATCH',
        `${problemsPath}/lens`,
        [
          { op: 'test', path: '/spec/crewDefaults/approval', value: [] },
          { op: 'add', path: '/spec/crewDefaults/approval', value: [{ require: 'Person' }] },
        ],
        403,
      ],
      ['a PUT of a Problem', 'PUT', `${problemsPath}/lens`, problem, 405],
      ['a DELETE of a Problem', 'DELETE', `${problemsPath}/lens`, undefined, 405],
      ['a DELETE of the Problem list', 'DELETE', problemsPath, undefined, 405],
    ]
    for (const [what, method, p, body, status, type, headers] of refused) {
      it(`refuses ${what} with ${status}, and only reads upstream`, async () => {
        seen.length = 0
        const res =
          body === undefined ? await fetch(`${base}${p}`, { method }) : await write(method, p, body, type, headers)
        assert.equal(res.status, status)
        assert.equal((await res.json()).kind, 'Status')
        assert.ok(
          seen.every((r) => r.method === 'GET'),
          `${what}: ${seen.map((r) => r.method).join()}`,
        )
      })
    }
  })

  it('says on /ui/session that actions are off, and lists the three writes', async () => {
    const res = await fetch(`${base}/ui/session`)
    assert.equal(res.status, 200)
    const answer = await res.json()
    assert.equal(answer.actions, false)
    assert.equal(answer.mode, 'off')
    assert.equal(answer.user, null)
    assert.equal(answer.writes.length, 3)
    assert.deepEqual(answer.gitLinks, [])
    assert.equal((await fetch(`${base}/ui/session`, { method: 'POST' })).status, 405)
  })

  // #121: the chart's Gitea at an address outside the cluster.
  describe('GIT_PUBLIC_URLS, where the Git hosts open from a browser', () => {
    it('reads in-cluster=public pairs, without trailing slashes', () => {
      const logged = []
      const links = gitLinksFromEnv(
        {
          GIT_PUBLIC_URLS:
            ' http://gitea.gitea.svc.cluster.local:3000=https://git.example.com/ ,,http://git.lab:3000=http://10.0.0.5:30300',
        },
        (msg) => logged.push(msg),
      )
      assert.deepEqual(links, [
        { from: 'http://gitea.gitea.svc.cluster.local:3000', to: 'https://git.example.com' },
        { from: 'http://git.lab:3000', to: 'http://10.0.0.5:30300' },
      ])
      assert.deepEqual(logged, [])
    })

    it('leaves out, and says so, what is not two http(s) addresses', () => {
      const logged = []
      const links = gitLinksFromEnv(
        {
          GIT_PUBLIC_URLS:
            'https://git.example.com,http://a:3000=javascript:alert(1),http://a:3000=https://b/path,http://a=https://b=https://c',
        },
        (msg) => logged.push(msg),
      )
      assert.deepEqual(links, [])
      assert.equal(logged.length, 4)
    })

    it('is empty when unset', () => {
      assert.deepEqual(gitLinksFromEnv({}), [])
    })

    it('is in the /ui/session answer', async () => {
      const links = [{ from: 'http://gitea.gitea.svc.cluster.local:3000', to: 'https://git.example.com' }]
      const linked = createServer({
        distDir: dist,
        upstream: resolveUpstream({ K8S_API: upstreamUrl }),
        log: () => {},
        gitLinks: links,
      })
      const linkedBase = await listen(linked)
      try {
        assert.deepEqual((await (await fetch(`${linkedBase}/ui/session`)).json()).gitLinks, links)
      } finally {
        await close(linked)
      }
    })
  })

  describe('the action table, over port-forward (UI_ACTIONS=service-account)', () => {
    let actionServer
    let actionBase
    const api = '/apis/factory.thopus.io/v1beta1/namespaces/webshop'
    const write = (method, p, body, type, headers = {}) =>
      fetch(`${actionBase}/k8s${api}${p}`, {
        method,
        headers: { 'content-type': type, authorization: `Bearer ${browserToken}`, ...headers },
        body: typeof body === 'string' ? body : JSON.stringify(body),
      })
    const JP = 'application/json-patch+json'
    const MP = 'application/merge-patch+json'
    const add = (p, value) => ({ op: 'add', path: p, value })
    const task = {
      apiVersion: 'factory.thopus.io/v1beta1',
      kind: 'Task',
      metadata: { generateName: 'orders-api-', labels: { x: 'y' } },
      spec: {
        kind: 'Implement',
        unitRef: { name: 'orders-api' },
        agentRef: { name: 'claude' },
        reviewerRef: { name: 'reviewer' },
        goal: 'Add pagination',
      },
    }
    // A Benchmark as the Unit page's form makes it (#559): two variants of picked Agents, a goal and an issue.
    const bench = {
      apiVersion: 'factory.thopus.io/v1beta1',
      kind: 'Benchmark',
      metadata: { generateName: 'orders-api-', labels: { x: 'y' } },
      spec: {
        unitRef: { name: 'orders-api' },
        base: '0123456789abcdef0123456789abcdef01234567',
        goals: [{ goal: 'Add pagination' }, { issue: 12 }],
        variants: [
          { name: 'claude', implementerRef: { name: 'claude' } },
          {
            name: 'claude-lean',
            implementerRef: { name: 'claude-lean' },
            reviewerRef: { name: 'reviewer-lean' },
            verifierRef: { name: 'verifier' },
          },
        ],
        repetitions: 3,
        parallel: 2,
        budgetUSD: 20,
      },
    }
    const minimalBench = {
      unitRef: { name: 'orders-api' },
      base: bench.spec.base,
      goals: [{ goal: 'x' }],
      variants: [
        { name: 'a', implementerRef: { name: 'a' } },
        { name: 'b', implementerRef: { name: 'b' } },
      ],
      budgetUSD: 5,
    }
    const benchSpec = (spec) => ({ ...bench, spec: { ...bench.spec, ...spec } })
    const variant2 = (v) => benchSpec({ variants: [bench.spec.variants[0], { ...bench.spec.variants[1], ...v }] })

    before(async () => {
      actionServer = createServer({
        distDir: dist,
        upstream: resolveUpstream({ K8S_API: upstreamUrl }),
        log: () => {},
        actions: 'service-account',
      })
      actionBase = await listen(actionServer)
    })
    after(() => close(actionServer))

    it('says on /ui/session that actions are on, made as the ServiceAccount, with every write', async () => {
      const answer = await (await fetch(`${actionBase}/ui/session`)).json()
      assert.deepEqual([answer.actions, answer.mode, answer.user], [true, 'service-account', null])
      assert.equal(answer.writes.length, 25)
      assert.ok(!JSON.stringify(answer).includes(browserToken))
    })

    // [what, method, path, content type, body, what goes upstream (when not the body)]
    const accepted = [
      [
        "a Problem's settings",
        'PATCH',
        '/problems/lens',
        JP,
        [add('/spec/paused', true), add('/spec/autopilot', 'Suggest'), add('/spec/parallel', 2)],
      ],
      ["a Problem's daily budget (#755)", 'PATCH', '/problems/lens', JP, [add('/spec/dailyBudgetUSD', 40)]],
      [
        "a Problem's daily budget taken off (#755)",
        'PATCH',
        '/problems/lens',
        JP,
        [{ op: 'remove', path: '/spec/dailyBudgetUSD' }],
      ],
      [
        'what an attempt may cost in all of a Problem’s Crews (#994)',
        'PATCH',
        '/problems/lens',
        MP,
        { spec: { crewDefaults: { taskBudgetUSD: 20 } } },
      ],
      [
        'that limit taken off (#994)',
        'PATCH',
        '/problems/lens',
        MP,
        { spec: { crewDefaults: { taskBudgetUSD: null } } },
      ],
      [
        'what an attempt may cost in one Crew (#994)',
        'PATCH',
        '/crews/orders-api',
        MP,
        { spec: { taskBudgetUSD: 20 } },
      ],
      ['a Crew’s own limit taken away (#994)', 'PATCH', '/crews/orders-api', MP, { spec: { taskBudgetUSD: null } }],
      ['a Problem pause alone', 'PATCH', '/problems/lens', JP, [add('/spec/paused', false)]],
      [
        'a Problem runs pause',
        'PATCH',
        '/problems/lens',
        JP,
        [add('/spec/paused', true), add('/spec/pauseRuns', true)],
      ],
      [
        "a Crew's runs pause",
        'PATCH',
        '/crews/orders-api',
        JP,
        [add('/spec/paused', true), add('/spec/pauseRuns', true)],
      ],
      ["a Crew's runs resume", 'PATCH', '/crews/orders-api', JP, [add('/spec/pauseRuns', false)]],
      [
        "a Crew's settings",
        'PATCH',
        '/crews/orders-api',
        JP,
        [
          add('/spec/paused', true),
          add('/spec/parallel', 3),
          add('/spec/tagReleases', true),
          add('/spec/prepareReleases', false),
        ],
      ],
      [
        "a Crew's release re-run",
        'PATCH',
        '/crews/orders-api',
        MP,
        { metadata: { annotations: { 'factory.thopus.io/rerun-release': '2026-10-09T01:00:00Z' } } },
      ],
      [
        "a Crew's schedule run now (#72)",
        'PATCH',
        '/crews/orders-api',
        MP,
        { metadata: { annotations: { 'factory.thopus.io/run-schedule': 'dependencies' } } },
      ],
      [
        "a Unit's scaffold retry",
        'PATCH',
        '/units/orders-api',
        MP,
        { metadata: { annotations: { 'factory.thopus.io/retry': '1' } } },
      ],
      ["a Unit's checks", 'PATCH', '/units/orders-api', JP, [add('/spec/checks', 'BeforeRelease')]],
      [
        "a Unit's first approval at one deploy target, after a test of the whole entry as read (#1163, #1461)",
        'PATCH',
        '/units/orders-api',
        JP,
        [
          { op: 'test', path: '/spec/deploy/1/target', value: 'prod' },
          { op: 'test', path: '/spec/deploy/1', value: { target: 'prod', after: 'staging', version: 'v1.3.0' } },
          add('/spec/deploy/1/approved', 'v1.3.0'),
        ],
      ],
      [
        "a Unit's approval after a test of the approval it replaces (#1163)",
        'PATCH',
        '/units/orders-api',
        JP,
        [
          { op: 'test', path: '/spec/deploy/1/target', value: 'prod' },
          { op: 'test', path: '/spec/deploy/1/approved', value: 'v1.2.0' },
          add('/spec/deploy/1/approved', 'v1.3.0'),
        ],
      ],
      [
        "a Unit's take of its Standard's files left out",
        'PATCH',
        '/units/orders-api',
        MP,
        { metadata: { annotations: { 'factory.thopus.io/standard-take': 'v1.4.0' } } },
      ],
      [
        "a Unit's keep of its Standard's files left out",
        'PATCH',
        '/units/orders-api',
        MP,
        { metadata: { annotations: { 'factory.thopus.io/standard-keep': 'v1.4.0' } } },
      ],
      [
        'a Task from a goal, with only its name and spec',
        'POST',
        '/tasks',
        'application/json',
        task,
        { ...task, metadata: { generateName: 'orders-api-', namespace: 'webshop' } },
      ],
      ["a Standard's ref", 'PATCH', '/standards/go-service', JP, [add('/spec/template/ref', 'v1.4.0')]],
      [
        'a Benchmark from the form, with only its name and spec (#559)',
        'POST',
        '/benchmarks',
        'application/json',
        bench,
        { ...bench, metadata: { generateName: 'orders-api-', namespace: 'webshop' } },
      ],
      [
        'a Benchmark with only what it needs: no repetitions, parallel, reviewer or verifier (#559)',
        'POST',
        '/benchmarks',
        'application/json',
        {
          ...bench,
          metadata: { generateName: 'orders-api-' },
          spec: minimalBench,
        },
        { ...bench, metadata: { generateName: 'orders-api-', namespace: 'webshop' }, spec: minimalBench },
      ],
    ]
    for (const [what, method, p, type, body, sent = body] of accepted) {
      it(`takes ${what}, and sends exactly that as the UI`, async () => {
        seen.length = 0
        const res = await write(method, p, body, type)
        assert.equal(res.status, method === 'POST' ? 201 : 200)
        assert.deepEqual(
          seen.map((r) => [r.method, r.url]),
          [[method, `${api}${p}?fieldManager=thopus-ui`]],
        )
        assert.equal(seen[0].headers['content-type'], type)
        assert.equal(seen[0].headers.authorization, undefined)
        assert.deepEqual(seen[0].body, sent)
      })
    }

    describe('where a Unit ships (#994)', () => {
      const goes = (value, generation = 7) => [
        { op: 'test', path: '/metadata/generation', value: generation },
        add('/spec/deploy', value),
      ]
      const both = [{ target: 'staging' }, { target: 'prod', after: 'staging' }]

      it('writes the whole list after a test of the generation, with each entry’s pin and approval kept', async () => {
        seen.length = 0
        const res = await write(
          'PATCH',
          '/units/shipping',
          goes([{ target: 'prod' }, { target: 'eu', after: 'prod' }]),
          JP,
        )
        assert.equal(res.status, 200)
        assert.deepEqual(
          seen.map((r) => [r.method, r.url]),
          [
            ['GET', `${api}/units/shipping`],
            ['PATCH', `${api}/units/shipping?fieldManager=thopus-ui`],
          ],
        )
        assert.deepEqual(
          seen[1].body,
          goes([
            { target: 'prod', approved: 'v1.1.0' },
            { target: 'eu', after: 'prod' },
          ]),
        )
      })

      it('asks the API server for a dry run, which keeps nothing', async () => {
        seen.length = 0
        assert.equal((await write('PATCH', '/units/shipping?dryRun=All', goes(both), JP)).status, 200)
        assert.equal(seen[1].url, `${api}/units/shipping?fieldManager=thopus-ui&dryRun=All`)
      })

      it('refuses a dry run no write takes, rather than write', async () => {
        for (const [p, body] of [
          ['/units/shipping?dryRun=Some', goes(both)],
          ['/units/shipping?dryRun', goes(both)],
          ['/units/shipping?dryRun=All', [add('/spec/checks', 'BeforeRelease')]],
          ['/crews/orders-api?dryRun=All', [add('/spec/paused', true)]],
        ]) {
          seen.length = 0
          assert.equal((await write('PATCH', p, body, JP)).status, 400, p)
          assert.equal(seen.length, 0)
        }
      })

      it('says the Unit changed: before the write, and when the API server’s test fails', async () => {
        for (const [p, body, methods] of [
          ['/units/shipping', goes(both, 6), ['GET']],
          ['/units/moving', goes(both), ['GET', 'PATCH', 'GET']],
        ]) {
          seen.length = 0
          const res = await write('PATCH', p, body, JP)
          assert.equal(res.status, 409)
          assert.match((await res.json()).message, /changed since this page showed it, so nothing was saved/)
          assert.deepEqual(
            seen.map((r) => r.method),
            methods,
          )
        }
      })

      it('passes on the CRD’s refusal', async () => {
        const res = await write('PATCH', '/units/denied', goes(both), JP)
        assert.equal(res.status, 422)
        assert.match((await res.json()).message, /must be at least 1/)
      })

      it('refuses anything but a target and an after, unread', async () => {
        const [first, second] = goes(both)
        for (const [what, body] of [
          ['an approval', goes([{ target: 'prod', approved: 'v9' }])],
          ['a pin', goes([{ target: 'prod', version: 'v9' }])],
          ['an entry without a target', goes([{ after: 'staging' }])],
          ['an entry that is no object', goes(['prod'])],
          ['a target that is no string', goes([{ target: 1 }])],
          ['six entries', goes(['a', 'b', 'c', 'd', 'e', 'f'].map((target) => ({ target })))],
          ['no test', [second]],
          ['the test last', [second, first]],
          ['a test of the resourceVersion', [{ ...first, path: '/metadata/resourceVersion', value: '7' }, second]],
          ['a generation as text', goes(both, '7')],
          ['a third operation', [first, second, add('/spec/checks', 'BeforeRelease')]],
          ['an extra key', [first, { ...second, from: '/x' }]],
          ['a remove', [first, { op: 'remove', path: '/spec/deploy' }]],
        ]) {
          seen.length = 0
          assert.equal((await write('PATCH', '/units/shipping', body, JP)).status, 403, what)
          assert.equal(seen.length, 0, what)
        }
      })
    })

    describe('going back to a version (#994)', () => {
      const entry = { target: 'prod', after: 'staging', approved: 'v0.4.0' }
      const kept = { ...entry, version: 'v0.3.1', approved: 'v0.3.1' }
      const test = (value, n = 1) => ({ op: 'test', path: `/spec/deploy/${n}`, value })
      const version = add('/spec/deploy/1/version', 'v0.3.1')
      const approved = add('/spec/deploy/1/approved', 'v0.3.1')
      const gone = { op: 'remove', path: '/spec/deploy/1/version' }

      it('passes on a version with its approval, and new versions followed again, each after its test', async () => {
        for (const body of [
          [test(entry), version, approved],
          [test(kept), gone],
        ]) {
          seen.length = 0
          assert.equal((await write('PATCH', '/units/orders-api', body, JP)).status, 200)
          assert.deepEqual(
            seen.map((r) => [r.method, r.body]),
            [['PATCH', body]],
          )
        }
      })

      it('refuses anything else, unread', async () => {
        for (const [what, body] of [
          ['a version without a test', [version, approved]],
          ['a version without its approval', [test(entry), version]],
          ['an approval alone', [test(entry), approved]],
          ['an approval of another version', [test(entry), version, { ...approved, value: 'v0.4.0' }]],
          ['the approval first', [test(entry), approved, version]],
          ['a test of the target alone', [{ ...test('prod'), path: '/spec/deploy/1/target' }, version, approved]],
          ['a test of another entry', [test(entry, 0), version, approved]],
          ['an approval of another entry', [test(entry), version, { ...approved, path: '/spec/deploy/0/approved' }]],
          ['a test of an entry without a target', [test({ version: 'v1' }), version, approved]],
          ['a test of an unknown field', [test({ ...entry, x: 'y' }), version, approved]],
          ['a test of no entry', [test([entry]), version, approved]],
          ['a leading zero', [{ ...test(entry), path: '/spec/deploy/01' }, version, approved]],
          ['a version that is no string', [test(entry), { ...version, value: 1 }, { ...approved, value: 1 }]],
          ['an empty version', [test(entry), { ...version, value: '' }, { ...approved, value: '' }]],
          ['an extra key', [test(entry), { ...version, from: '/x' }, approved]],
          ['a fourth operation', [test(entry), version, approved, add('/spec/checks', 'BeforeRelease')]],
          ['a remove without a test', [gone]],
          ['a remove where no version was kept', [test(entry), gone]],
          ['a remove of the approval', [test(kept), { ...gone, path: '/spec/deploy/1/approved' }]],
          ['a remove of the entry', [test(kept), { ...gone, path: '/spec/deploy/1' }]],
          ['a remove and an approval of a new version', [test(kept), gone, add('/spec/deploy/1/approved', 'v0.5.0')]],
        ]) {
          seen.length = 0
          assert.equal((await write('PATCH', '/units/orders-api', body, JP)).status, 403, what)
          assert.equal(seen.length, 0, what)
        }
        assert.equal(
          (await write('PATCH', '/units/orders-api?dryRun=All', [test(entry), version, approved], JP)).status,
          400,
        )
        assert.equal((await write('PATCH', '/crews/orders-api', [test(entry), version, approved], JP)).status, 403)
      })
    })

    it('still creates a Problem and adds a prompt as with actions off', async () => {
      seen.length = 0
      const problem = {
        apiVersion: 'factory.thopus.io/v1beta1',
        kind: 'Problem',
        metadata: { name: 'b' },
        spec: { idea: 'x' },
      }
      assert.equal((await write('POST', '/problems', problem, 'application/json')).status, 201)
      assert.equal((await write('PATCH', '/problems/lens', [add('/spec/prompts/-', 'More')], JP)).status, 200)
      assert.deepEqual(
        seen.map((r) => r.method),
        ['GET', 'POST', 'GET', 'PATCH'],
      )
    })

    const tested = (rv) => ({ op: 'test', path: '/metadata/resourceVersion', value: rv })
    const releases = add('/spec/releases', [{ unit: 'storefront' }])

    it("sets a Problem's releases worked out from the Problem as it is, test and all", async () => {
      seen.length = 0
      const body = [tested('7'), add('/spec/paused', true), releases]
      const res = await write('PATCH', '/problems/lens', body, JP)
      assert.equal(res.status, 200)
      assert.deepEqual(
        seen.map((r) => [r.method, r.url]),
        [
          ['GET', `${api}/problems/lens`],
          ['PATCH', `${api}/problems/lens?fieldManager=thopus-ui`],
        ],
      )
      assert.deepEqual(seen[1].body, body)
    })

    it("refuses a Problem's releases worked out from a stale Problem as a Conflict, and writes nothing", async () => {
      seen.length = 0
      const res = await write('PATCH', '/problems/lens', [tested('6'), releases], JP)
      assert.equal(res.status, 409)
      const answer = await res.json()
      assert.equal(answer.reason, 'Conflict')
      assert.match(answer.message, /^Problem webshop\/lens changed since this page showed it, so nothing was saved/)
      assert.deepEqual(
        seen.map((r) => r.method),
        ['GET'],
      )
    })

    // Answering an item of a request source (#163): a test of the whole entry as read, then its accepted and declined.
    const SRC = '/spec/requestSources'
    const testEntry = (i, value = SOURCES[i]) => ({ op: 'test', path: `${SRC}/${i}`, value })
    const answer = [testEntry(0), add(`${SRC}/0/accepted`, [412, 413]), { op: 'remove', path: `${SRC}/0/declined` }]
    // What goes upstream for a page's answer (#163): a test of the stored entry's name and of each list it has,
    // of the Problem's generation when the answer adds a list the entry has not (#272), then the writes.
    const forwarded = (body) => {
      const i = Number(body[0].path.split('/').pop())
      const entry = SOURCES[i]
      const lists = ['accepted', 'declined'].filter((f) => entry[f] !== undefined)
      const first = body.slice(1).some((op) => op.op === 'add' && entry[op.path.split('/').pop()] === undefined)
      return [
        { op: 'test', path: `${SRC}/${i}/name`, value: entry.name },
        ...lists.map((f) => ({ op: 'test', path: `${SRC}/${i}/${f}`, value: entry[f] })),
        ...(first ? [{ op: 'test', path: '/metadata/generation', value: 3 }] : []),
        ...body.slice(1),
      ]
    }
    const getAndPatch = () => seen.map((r) => [r.method, r.url])

    it("sets one request source's accepted and declined, after a test of the entry as the Problem holds it (#163)", async () => {
      for (const body of [
        answer,
        [testEntry(0), add(`${SRC}/0/declined`, [415, 413]), { op: 'remove', path: `${SRC}/0/accepted` }],
        [testEntry(0), add(`${SRC}/0/accepted`, [412, 413])],
        // The second entry has neither list: the first answer adds one.
        [testEntry(1), add(`${SRC}/1/declined`, [7])],
      ]) {
        seen.length = 0
        const res = await write('PATCH', '/problems/sourced', body, JP)
        assert.equal(res.status, 200)
        assert.deepEqual(getAndPatch(), [
          ['GET', `${api}/problems/sourced`],
          ['PATCH', `${api}/problems/sourced?fieldManager=thopus-ui`],
        ])
        assert.deepEqual(seen[1].body, forwarded(body))
      }
    })

    it('sends upstream no free text of the entry, only its name and numbers, so the API server’s test can match (#163)', async () => {
      const body = [testEntry(0, TEXTY), add(`${SRC}/0/declined`, [4]), add(`${SRC}/0/accepted`, [3, 5])]
      seen.length = 0
      const res = await write('PATCH', '/problems/texty', body, JP)
      assert.equal(res.status, 200)
      assert.deepEqual(getAndPatch(), [
        ['GET', `${api}/problems/texty`],
        ['PATCH', `${api}/problems/texty?fieldManager=thopus-ui`],
      ])
      assert.deepEqual(seen[1].body, [
        { op: 'test', path: `${SRC}/0/name`, value: 'rnd' },
        { op: 'test', path: `${SRC}/0/accepted`, value: [3] },
        { op: 'test', path: '/metadata/generation', value: 4 },
        add(`${SRC}/0/declined`, [4]),
        add(`${SRC}/0/accepted`, [3, 5]),
      ])
      // The bytes sent: none of the entry's strings but its name, whatever the characters.
      const sent = JSON.stringify(seen[1].body)
      for (const text of ['R&D', '<', '>', '&', '\u2028', 'ops', 'label', 'team', 'rnd-linear', 'credentials', 'Ask']) {
        assert.ok(!sent.includes(text), `${JSON.stringify(text)} in ${sent}`)
      }
      assert.deepEqual(sent.match(/"value":"[^"]*"/g), ['"value":"rnd"'], 'the only string value sent is the name')
    })

    it('still refuses an answer whose test of free text is not the stored entry’s, and writes nothing (#163)', async () => {
      for (const entry of [
        { ...TEXTY, linear: { ...TEXTY.linear, label: 'R&amp;D' } },
        { ...TEXTY, linear: { ...TEXTY.linear, team: 'R&D&lt;ops&gt;' } },
        { ...TEXTY, linear: { team: 'R&D<ops>' } },
      ]) {
        seen.length = 0
        const res = await write('PATCH', '/problems/texty', [testEntry(0, entry), add(`${SRC}/0/accepted`, [1])], JP)
        assert.equal(res.status, 409, JSON.stringify(entry))
        assert.deepEqual(
          seen.map((r) => r.method),
          ['GET'],
        )
      }
    })

    it('tests each list of the stored entry upstream, so a change to accepted or declined after the read is refused there (#163)', async () => {
      // The fake API does not run a test: this shows what the real one is given to run.
      seen.length = 0
      const res = await write('PATCH', '/problems/sourced', answer, JP)
      assert.equal(res.status, 200)
      assert.deepEqual(seen[1].body.slice(0, 3), [
        { op: 'test', path: `${SRC}/0/name`, value: 'product' },
        { op: 'test', path: `${SRC}/0/accepted`, value: [412] },
        { op: 'test', path: `${SRC}/0/declined`, value: [415] },
      ])
    })

    it('tests the Problem’s generation only when the answer adds a list the entry has not (#272)', async () => {
      for (const [body, tested] of [
        // Entry 0 has both lists: no generation test.
        [answer, false],
        [[testEntry(0), add(`${SRC}/0/accepted`, [412, 413])], false],
        // Entry 1 has neither: its first accepted or declined tests it.
        [[testEntry(1), add(`${SRC}/1/declined`, [7])], true],
        [[testEntry(1), add(`${SRC}/1/accepted`, [7]), add(`${SRC}/1/declined`, [8])], true],
      ]) {
        seen.length = 0
        const res = await write('PATCH', '/problems/sourced', body, JP)
        assert.equal(res.status, 200)
        const generation = seen[1].body.filter((op) => op.path === '/metadata/generation')
        assert.deepEqual(generation, tested ? [{ op: 'test', path: '/metadata/generation', value: 3 }] : [])
        // The tests all come before the first write.
        const firstWrite = seen[1].body.findIndex((op) => op.op !== 'test')
        assert.ok(seen[1].body.slice(firstWrite).every((op) => op.op !== 'test'))
      }
    })

    it('refuses a first answer to a Problem without a generation, fail closed (#272)', async () => {
      odd.entry = { name: 'rnd', credentialsSecretRef: { name: 'x' } }
      odd.generation = null
      try {
        seen.length = 0
        const res = await write('PATCH', '/problems/odd', [testEntry(0, odd.entry), add(`${SRC}/0/accepted`, [1])], JP)
        assert.equal(res.status, 403)
        assert.deepEqual(
          seen.map((r) => r.method),
          ['GET'],
        )
      } finally {
        delete odd.generation
      }
    })

    it('refuses an answer when the stored lists changed since the page read them, before any write (#163)', async () => {
      // The page read accepted [412] and declined [415]; another person has since answered 500.
      for (const stale of [
        { ...SOURCES[0], accepted: [412, 500] },
        { ...SOURCES[0], declined: [415, 500] },
        { ...SOURCES[0], accepted: [] },
      ]) {
        seen.length = 0
        const res = await write('PATCH', '/problems/sourced', [testEntry(0, stale), add(`${SRC}/0/accepted`, [1])], JP)
        assert.equal(res.status, 409, JSON.stringify(stale))
        assert.deepEqual(
          seen.map((r) => r.method),
          ['GET'],
        )
      }
    })

    it('refuses an entry that is not as the CRD holds it, fail closed (#163)', async () => {
      for (const entry of [
        { name: 'R&D', credentialsSecretRef: { name: 'x' } },
        { name: 'Upper', credentialsSecretRef: { name: 'x' } },
        { name: 'rnd', accepted: ['3'] },
        { name: 'rnd', declined: 'all' },
      ]) {
        odd.entry = entry
        seen.length = 0
        const res = await write('PATCH', '/problems/odd', [testEntry(0, entry), add(`${SRC}/0/accepted`, [1])], JP)
        assert.equal(res.status, 403, JSON.stringify(entry))
        assert.match((await res.json()).message, /cannot test safely, so nothing was saved/)
        assert.deepEqual(
          seen.map((r) => r.method),
          ['GET'],
        )
      }
    })

    it('refuses an answer of more numbers than the CRD holds, and says how many it takes (#163)', async () => {
      const big = Array.from({ length: 201 }, (_, i) => i + 1)
      seen.length = 0
      const res = await write('PATCH', '/problems/sourced', [testEntry(0), add(`${SRC}/0/accepted`, big)], JP)
      assert.equal(res.status, 403)
      assert.match((await res.json()).message, /each an add of 1 to 200 different numbers/)
      assert.equal(seen.length, 0)
    })

    it('refuses a request source answer worked out from an entry that has changed, and writes nothing (#163)', async () => {
      const changed = { ...SOURCES[0], accepted: [412, 500] }
      seen.length = 0
      const res = await write('PATCH', '/problems/sourced', [testEntry(0, changed), add(`${SRC}/0/accepted`, [1])], JP)
      assert.equal(res.status, 409)
      const body = await res.json()
      assert.equal(body.reason, 'Conflict')
      assert.match(body.message, /^Problem webshop\/sourced's request source "product" is not as this page showed it/)
      assert.deepEqual(
        seen.map((r) => r.method),
        ['GET'],
      )
    })

    it('refuses a request source answer whose index is another entry than the one tested, and writes nothing (#163)', async () => {
      for (const body of [
        // Entry 1 tested at place 0, and the other way round.
        [testEntry(0, SOURCES[1]), add(`${SRC}/0/accepted`, [1])],
        [testEntry(1, SOURCES[0]), add(`${SRC}/1/accepted`, [1])],
        // An entry the Problem does not have, and one with the name only.
        [testEntry(5, { ...SOURCES[0], name: 'ghost' }), add(`${SRC}/5/accepted`, [1])],
        [testEntry(0, { name: 'product' }), add(`${SRC}/0/accepted`, [1])],
      ]) {
        seen.length = 0
        const res = await write('PATCH', '/problems/sourced', body, JP)
        assert.equal(res.status, 409, JSON.stringify(body))
        assert.deepEqual(
          seen.map((r) => r.method),
          ['GET'],
        )
      }
    })

    it('passes on the API server’s answer to a request source answer for a Problem it cannot read, writing nothing (#163)', async () => {
      seen.length = 0
      const res = await write('PATCH', '/problems/gone', [testEntry(0), add(`${SRC}/0/accepted`, [1])], JP)
      assert.equal(res.status, 404)
      assert.deepEqual(
        seen.map((r) => r.method),
        ['GET'],
      )
    })

    const publish = add('/spec/publishReleases', { github: GITHUB, tagPrefix: 'api-' })

    it("sets a Crew's publishing worked out from the Crew as it is, test and all", async () => {
      for (const body of [
        [tested('7'), add('/spec/tagReleases', true), publish],
        [tested('7'), { op: 'remove', path: '/spec/publishReleases' }, add('/spec/tagReleases', false)],
      ]) {
        seen.length = 0
        const res = await write('PATCH', '/crews/orders-api', body, JP)
        assert.equal(res.status, 200)
        assert.deepEqual(
          seen.map((r) => [r.method, r.url]),
          [
            ['GET', `${api}/crews/orders-api`],
            ['PATCH', `${api}/crews/orders-api?fieldManager=thopus-ui`],
          ],
        )
        assert.deepEqual(seen[1].body, body)
      }
    })

    it('sends no token anywhere new where nobody signs in, and says so', async () => {
      seen.length = 0
      const body = [
        tested('7'),
        add('/spec/publishReleases', { github: { ...GITHUB, repository: 'webshop-co/other' } }),
      ]
      const res = await write('PATCH', '/crews/orders-api', body, JP)
      assert.equal(res.status, 403)
      assert.equal((await res.json()).message, 'Only a person signed in says where releases go')
      assert.deepEqual(
        seen.map((r) => r.method),
        ['GET'],
      )
    })

    it("refuses a Crew's publishing worked out from a stale Crew as a Conflict, and writes nothing", async () => {
      seen.length = 0
      const res = await write('PATCH', '/crews/orders-api', [tested('6'), publish], JP)
      assert.equal(res.status, 409)
      const answer = await res.json()
      assert.equal(answer.reason, 'Conflict')
      assert.match(answer.message, /^Crew webshop\/orders-api changed since this page showed it, so nothing was saved/)
      assert.deepEqual(
        seen.map((r) => r.method),
        ['GET'],
      )
    })

    // #808: a person changes the open context by asking the operator, the only writer it has.
    const change = { ...CONTEXT_CHANGES[0], id: 'ch-3' }

    it("adds a Problem's first context change, guarded by the resourceVersion it read (#808)", async () => {
      seen.length = 0
      const res = await write('PATCH', '/problems/fresh', [add('/spec/contextChanges/-', change)], JP)
      assert.equal(res.status, 200)
      assert.deepEqual(
        seen.map((r) => [r.method, r.url]),
        [
          ['GET', `${api}/problems/fresh`],
          ['PATCH', `${api}/problems/fresh?fieldManager=thopus-ui`],
        ],
        'the Problem alone is written, and no Git host',
      )
      assert.deepEqual(seen[1].body, [tested('8'), add('/spec/contextChanges', [change])])
    })

    it('drops the answered context changes when it appends one, and keeps those that wait (#808)', async () => {
      seen.length = 0
      const res = await write('PATCH', '/problems/steered', [add('/spec/contextChanges/-', change)], JP)
      assert.equal(res.status, 200)
      assert.deepEqual(seen[1].body, [
        { op: 'test', path: '/spec/contextChanges', value: CONTEXT_CHANGES },
        { op: 'replace', path: '/spec/contextChanges', value: [CONTEXT_CHANGES[1], change] },
      ])
    })

    // #72, step 6: a Standard's proposal, taken, is one schedule appended to the Crew.
    const schedule = { name: 'dependencies', cron: '0 6 * * 1', timeZone: 'Europe/Amsterdam', goal: 'Update them.' }

    it('adds a schedule to a Crew that has some with exactly the append it was sent', async () => {
      seen.length = 0
      const body = [add('/spec/schedules/-', schedule)]
      const res = await write('PATCH', '/crews/timed', body, JP)
      assert.equal(res.status, 200)
      assert.deepEqual(
        seen.map((r) => [r.method, r.url]),
        [
          ['GET', `${api}/crews/timed`],
          ['PATCH', `${api}/crews/timed?fieldManager=thopus-ui`],
        ],
      )
      assert.equal(seen[1].headers['content-type'], JP)
      assert.deepEqual(seen[1].body, body)
    })

    it("adds the list for a Crew's first schedule, guarded by the resourceVersion it read", async () => {
      seen.length = 0
      const res = await write('PATCH', '/crews/orders-api', [add('/spec/schedules/-', schedule)], JP)
      assert.equal(res.status, 200)
      assert.deepEqual(seen[1].body, [tested('7'), add('/spec/schedules', [schedule])])
    })

    it("passes back the API's refusal of a schedule for a Crew that isn't there, and writes nothing (#72)", async () => {
      seen.length = 0
      const res = await write('PATCH', '/crews/gone', [add('/spec/schedules/-', schedule)], JP)
      assert.equal(res.status, 404)
      assert.equal((await res.json()).reason, 'NotFound')
      assert.deepEqual(
        seen.map((r) => r.method),
        ['GET'],
      )
    })

    it('answers a Crew that changed while its first schedule was added as a Conflict that says so (#72)', async () => {
      seen.length = 0
      const res = await write('PATCH', '/crews/moving', [add('/spec/schedules/-', schedule)], JP)
      assert.equal(res.status, 409)
      const answer = await res.json()
      assert.equal(answer.reason, 'Conflict')
      assert.equal(
        answer.message,
        'Crew webshop/moving changed while its first schedule was being added, so nothing was saved: ' +
          'adding it again the same way works',
      )
      assert.deepEqual(
        seen.map((r) => [r.method, r.url]),
        [
          ['GET', `${api}/crews/moving`],
          ['PATCH', `${api}/crews/moving?fieldManager=thopus-ui`],
          ['GET', `${api}/crews/moving`],
        ],
      )
    })

    it("passes back the API's refusal of a first schedule for a Crew that has not changed (#72)", async () => {
      seen.length = 0
      // The fake API refuses every write to "denied", and reads it at one resourceVersion.
      const res = await write('PATCH', '/crews/denied', [add('/spec/schedules/-', schedule)], JP)
      assert.equal(res.status, 422)
      assert.equal((await res.json()).message, 'spec.parallel: must be at least 1')
      assert.deepEqual(
        seen.map((r) => r.method),
        ['GET', 'PATCH', 'GET'],
      )
    })

    it("passes the API server's refusal back as-is", async () => {
      seen.length = 0
      const res = await write('PATCH', '/crews/denied', [add('/spec/parallel', 0)], JP)
      assert.equal(res.status, 422)
      assert.deepEqual(await res.json(), {
        kind: 'Status',
        code: 422,
        reason: 'Invalid',
        message: 'spec.parallel: must be at least 1',
      })
      assert.deepEqual(
        seen.map((r) => r.method),
        ['PATCH'],
      )
    })

    const crewAnn = (key, value = 'x') => ({ metadata: { annotations: { [key]: value } } })
    const taken = { name: 'dependencies', cron: '0 6 * * 1', timeZone: 'UTC', goal: 'Update them.' }
    // [what, method, path, content type, body, status]
    const refused = [
      // Other paths.
      ['a patch of a Problem status', 'PATCH', '/problems/lens/status', JP, [add('/spec/paused', true)], 405],
      ['a patch of a Crew list', 'PATCH', '/crews', JP, [add('/spec/paused', true)], 405],
      ['a patch of a Unit list', 'PATCH', '/units', MP, crewAnn('factory.thopus.io/retry'), 405],
      ['a patch of one Task', 'PATCH', '/tasks/t1', JP, [add('/spec/goal', 'x')], 405],
      // A spec or a held change is approved by a person, never the ServiceAccount (#574).
      [
        'an approval of a spec',
        'PATCH',
        '/tasks/orders-api-4-spec',
        MP,
        crewAnn('factory.thopus.io/approve-spec'),
        405,
      ],
      [
        'changes asked of a spec',
        'PATCH',
        '/tasks/orders-api-4-spec',
        MP,
        crewAnn('factory.thopus.io/spec-changes'),
        405,
      ],
      // Nor is a template that agents drafted accepted by one (#935).
      [
        'an answer about a template',
        'PATCH',
        '/problems/templated',
        MP,
        { spec: { templateAnswer: { digest: DRAFT, answer: 'Yes' } } },
        403,
      ],
      [
        'what waits for a person, which only a person signed in says (#994)',
        'PATCH',
        '/problems/lens',
        JP,
        [
          { op: 'test', path: '/spec/crewDefaults/approval', value: [] },
          { op: 'add', path: '/spec/crewDefaults/approval', value: [{ require: 'Person' }] },
        ],
        403,
      ],
      [
        'what waits for a person in a Crew, by the same rule (#994)',
        'PATCH',
        '/crews/orders-api',
        JP,
        [
          { op: 'test', path: '/spec/approval', value: [] },
          { op: 'add', path: '/spec/approval', value: [{ require: 'Person' }] },
        ],
        403,
      ],
      [
        'who helps a Crew, by the same rule (#994)',
        'PATCH',
        '/crews/orders-api',
        JP,
        [
          { op: 'test', path: '/spec/triager', value: null },
          { op: 'add', path: '/spec/triager', value: { name: 'claude' } },
        ],
        403,
      ],
      ...[
        ['a limit that is text', '/crews/orders-api', { taskBudgetUSD: '20' }],
        ['half a dollar', '/crews/orders-api', { taskBudgetUSD: 1.5 }],
        ['a limit and another field', '/crews/orders-api', { taskBudgetUSD: 5, triager: { name: 'x' } }],
        ['rules beside an app’s limit', '/problems/lens', { crewDefaults: { taskBudgetUSD: 5, approval: null } }],
        ['a limit where the app has none', '/problems/lens', { taskBudgetUSD: 5 }],
        ['all that a crew starts with', '/problems/lens', { crewDefaults: null }],
      ].map(([what, path, spec]) => [`${what} (#994)`, 'PATCH', path, MP, { spec }, 403]),
      ['a patch of a Connector', 'PATCH', '/connectors/shop', JP, [add('/spec/x', 1)], 405],
      ['a patch of an Agent', 'PATCH', '/agents/claude', JP, [add('/spec/model', 'x')], 405],
      ['a POST of a Crew', 'POST', '/crews', 'application/json', { kind: 'Crew' }, 405],
      // Other methods on a path the table writes.
      ['a POST to one Crew', 'POST', '/crews/orders-api', 'application/json', {}, 403],
      ['a POST to one Unit', 'POST', '/units/orders-api', MP, crewAnn('factory.thopus.io/retry'), 403],
      ['a PATCH of the Task list', 'PATCH', '/tasks', JP, [add('/spec/goal', 'x')], 403],
      ['a PUT of a Crew', 'PUT', '/crews/orders-api', 'application/json', {}, 405],
      ['a DELETE of a Unit', 'DELETE', '/units/orders-api', 'application/json', {}, 405],
      ['a DELETE of a Task', 'DELETE', '/tasks/t1', 'application/json', {}, 405],
      // Other content types.
      ['a merge patch of a Crew setting', 'PATCH', '/crews/orders-api', MP, { spec: { paused: true } }, 403],
      [
        'a JSON patch of a Unit annotation',
        'PATCH',
        '/units/orders-api',
        JP,
        [add('/metadata/annotations/x', 'y')],
        403,
      ],
      ['a merge patch of a Standard', 'PATCH', '/standards/go-service', MP, { spec: { template: { ref: 'v2' } } }, 415],
      ['a server-side apply of a Crew', 'PATCH', '/crews/orders-api', 'application/apply-patch+yaml', {}, 415],
      ['a Task as a form', 'POST', '/tasks', 'application/x-www-form-urlencoded', 'goal=x', 415],
      // Other fields.
      ["a Problem's idea", 'PATCH', '/problems/lens', JP, [add('/spec/idea', 'x')], 403],
      ["a Problem's agents", 'PATCH', '/problems/lens', JP, [add('/spec/agents', {})], 403],
      ["a Problem's releases with no test of its resourceVersion", 'PATCH', '/problems/lens', JP, [releases], 403],
      [
        'a test of a Problem field other than its resourceVersion',
        'PATCH',
        '/problems/lens',
        JP,
        [{ op: 'test', path: '/spec/idea', value: 'x' }, releases],
        403,
      ],
      ['a test of an empty resourceVersion', 'PATCH', '/problems/lens', JP, [tested(''), releases], 403],
      ['a test alone', 'PATCH', '/problems/lens', JP, [tested('7')], 403],
      ["a Crew's publishing with no test of its resourceVersion", 'PATCH', '/crews/orders-api', JP, [publish], 403],
      [
        "a Crew's publishing removed with no test of its resourceVersion",
        'PATCH',
        '/crews/orders-api',
        JP,
        [{ op: 'remove', path: '/spec/publishReleases' }],
        403,
      ],
      ['a test of a Crew alone', 'PATCH', '/crews/orders-api', JP, [tested('7')], 403],
      [
        'a Problem setting with a prompt',
        'PATCH',
        '/problems/lens',
        JP,
        [add('/spec/paused', true), add('/spec/prompts/-', 'x')],
        403,
      ],
      [
        'a context change that names its sender',
        'PATCH',
        '/problems/lens',
        JP,
        [add('/spec/contextChanges/-', { ...change, by: 'someone else' })],
        403,
      ],
      [
        'a context change with no commit it was read at',
        'PATCH',
        '/problems/lens',
        JP,
        [add('/spec/contextChanges/-', { id: change.id, text: change.text })],
        403,
      ],
      ["a Problem's context changes set whole", 'PATCH', '/problems/lens', JP, [add('/spec/contextChanges', [])], 403],
      ["a Problem's context itself", 'PATCH', '/problems/lens', JP, [add('/status/context', [])], 403],
      ["a Crew's implementer", 'PATCH', '/crews/orders-api', JP, [add('/spec/implementer', { name: 'x' })], 403],
      // #72: the UI adds one schedule to a Crew; it changes or removes one only with a test of it (schedules.test.mjs).
      ["a Crew's schedules set whole", 'PATCH', '/crews/timed', JP, [add('/spec/schedules', [taken])], 403],
      [
        "a Crew's schedules set whole after a test of its resourceVersion",
        'PATCH',
        '/crews/timed',
        JP,
        [{ op: 'test', path: '/metadata/resourceVersion', value: '4' }, add('/spec/schedules', [taken])],
        403,
      ],
      ["one of a Crew's schedules set", 'PATCH', '/crews/timed', JP, [add('/spec/schedules/0', taken)], 403],
      ["a Crew's schedule's goal", 'PATCH', '/crews/timed', JP, [add('/spec/schedules/0/goal', 'x')], 403],
      [
        "one of a Crew's schedules replaced",
        'PATCH',
        '/crews/timed',
        JP,
        [{ op: 'replace', path: '/spec/schedules/-', value: taken }],
        403,
      ],
      ["a Crew's schedule removed", 'PATCH', '/crews/timed', JP, [{ op: 'remove', path: '/spec/schedules/0' }], 403],
      ["a Crew's schedules removed", 'PATCH', '/crews/timed', JP, [{ op: 'remove', path: '/spec/schedules' }], 403],
      [
        'two schedules in one patch',
        'PATCH',
        '/crews/timed',
        JP,
        [add('/spec/schedules/-', taken), add('/spec/schedules/-', { ...taken, name: 'b' })],
        403,
      ],
      [
        'a schedule with a setting beside it',
        'PATCH',
        '/crews/timed',
        JP,
        [add('/spec/schedules/-', taken), add('/spec/paused', false)],
        403,
      ],
      ['a schedule as a string', 'PATCH', '/crews/timed', JP, [add('/spec/schedules/-', 'dependencies')], 403],
      ['a schedule as a list', 'PATCH', '/crews/timed', JP, [add('/spec/schedules/-', [taken])], 403],
      [
        'a schedule with a field that is none of a schedule’s',
        'PATCH',
        '/crews/timed',
        JP,
        [add('/spec/schedules/-', { ...taken, paused: 'true' })],
        403,
      ],
      [
        'a schedule whose cron is not a string',
        'PATCH',
        '/crews/timed',
        JP,
        [add('/spec/schedules/-', { ...taken, cron: 6 })],
        403,
      ],
      ['a schedule added to a Problem', 'PATCH', '/problems/lens', JP, [add('/spec/schedules/-', taken)], 403],
      ['a schedule added to a Standard', 'PATCH', '/standards/go-service', JP, [add('/spec/schedules/-', taken)], 403],
      ["a Crew's paused as a string", 'PATCH', '/crews/orders-api', JP, [add('/spec/paused', 'true')], 403],
      ["a Problem's parallel removed", 'PATCH', '/problems/lens', JP, [{ op: 'remove', path: '/spec/parallel' }], 403],
      ['a daily budget as text (#755)', 'PATCH', '/problems/lens', JP, [add('/spec/dailyBudgetUSD', '40')], 403],
      ['a daily budget on a Crew (#755)', 'PATCH', '/crews/orders-api', JP, [add('/spec/dailyBudgetUSD', 40)], 403],
      ["a Crew's parallel as a fraction", 'PATCH', '/crews/orders-api', JP, [add('/spec/parallel', 1.5)], 403],
      [
        "a Crew's paused twice",
        'PATCH',
        '/crews/orders-api',
        JP,
        [add('/spec/paused', true), add('/spec/paused', false)],
        403,
      ],
      ['an empty patch', 'PATCH', '/crews/orders-api', JP, [], 403],
      ["a Standard's template url", 'PATCH', '/standards/go-service', JP, [add('/spec/template/url', 'x')], 403],
      [
        "a Standard's whole template",
        'PATCH',
        '/standards/go-service',
        JP,
        [add('/spec/template', { ref: 'v2' })],
        403,
      ],
      ['another Crew annotation', 'PATCH', '/crews/orders-api', MP, crewAnn('factory.thopus.io/paused-by'), 403],
      ['the retry annotation on a Crew', 'PATCH', '/crews/orders-api', MP, crewAnn('factory.thopus.io/retry'), 403],
      [
        'the run-schedule annotation on a Unit',
        'PATCH',
        '/units/orders-api',
        MP,
        crewAnn('factory.thopus.io/run-schedule'),
        403,
      ],
      [
        'the run-schedule annotation with another beside it',
        'PATCH',
        '/crews/orders-api',
        MP,
        { metadata: { annotations: { 'factory.thopus.io/run-schedule': 'x', 'factory.thopus.io/paused-by': 'me' } } },
        403,
      ],
      [
        'the re-run annotation on a Unit',
        'PATCH',
        '/units/orders-api',
        MP,
        crewAnn('factory.thopus.io/rerun-release'),
        403,
      ],
      ['a retry annotation removed', 'PATCH', '/units/orders-api', MP, crewAnn('factory.thopus.io/retry', null), 403],
      [
        'a retry with a label',
        'PATCH',
        '/units/orders-api',
        MP,
        { metadata: { annotations: { 'factory.thopus.io/retry': '1' }, labels: { a: 'b' } } },
        403,
      ],
      [
        'a retry with a spec change',
        'PATCH',
        '/units/orders-api',
        MP,
        { ...crewAnn('factory.thopus.io/retry'), spec: { x: 1 } },
        403,
      ],
      ['a retry as null', 'PATCH', '/units/orders-api', MP, 'null', 403],
      ["a Unit's checks as a merge patch", 'PATCH', '/units/orders-api', MP, { spec: { checks: 'x' } }, 403],
      ["a Unit's checks as a boolean", 'PATCH', '/units/orders-api', JP, [add('/spec/checks', true)], 403],
      ["a Unit's checks removed", 'PATCH', '/units/orders-api', JP, [{ op: 'remove', path: '/spec/checks' }], 403],
      ["a Unit's Standard", 'PATCH', '/units/orders-api', JP, [add('/spec/standardRef', { name: 'x' })], 403],
      // The approval of a deploy: one entry's approved, after a test of that entry's target and of the approval the page showed, and nothing else (#1163, #1461).
      ...[
        ['an approval without the test of its target', [add('/spec/deploy/1/approved', 'v1')]],
        [
          // A stale page that showed no approval would overwrite a newer first one (#1461).
          'a first approval tested by its target alone',
          [{ op: 'test', path: '/spec/deploy/1/target', value: 'prod' }, add('/spec/deploy/1/approved', 'v1')],
        ],
        [
          'a first approval after a test of an entry with an approval',
          [
            { op: 'test', path: '/spec/deploy/1/target', value: 'prod' },
            { op: 'test', path: '/spec/deploy/1', value: { target: 'prod', approved: 'v0' } },
            add('/spec/deploy/1/approved', 'v1'),
          ],
        ],
        [
          'a first approval after a test of an entry without a target',
          [
            { op: 'test', path: '/spec/deploy/1/target', value: 'prod' },
            { op: 'test', path: '/spec/deploy/1', value: { version: 'v1' } },
            add('/spec/deploy/1/approved', 'v1'),
          ],
        ],
        [
          'a first approval after a test of an entry with a field not a string',
          [
            { op: 'test', path: '/spec/deploy/1/target', value: 'prod' },
            { op: 'test', path: '/spec/deploy/1', value: { target: 'prod', after: 1 } },
            add('/spec/deploy/1/approved', 'v1'),
          ],
        ],
        [
          'a first approval after a test of another entry',
          [
            { op: 'test', path: '/spec/deploy/1/target', value: 'prod' },
            { op: 'test', path: '/spec/deploy/0', value: { target: 'prod' } },
            add('/spec/deploy/1/approved', 'v1'),
          ],
        ],
        [
          'a test of the whole deploy list',
          [
            { op: 'test', path: '/spec/deploy/1/target', value: 'prod' },
            { op: 'test', path: '/spec/deploy', value: [{ target: 'prod' }] },
            add('/spec/deploy/1/approved', 'v1'),
          ],
        ],
        [
          'an approval at another entry than the one tested',
          [{ op: 'test', path: '/spec/deploy/1/target', value: 'prod' }, add('/spec/deploy/0/approved', 'v1')],
        ],
        [
          'an approval after a test of another field',
          [{ op: 'test', path: '/spec/deploy/1/version', value: 'v1' }, add('/spec/deploy/1/approved', 'v1')],
        ],
        [
          'an approval before its test',
          [add('/spec/deploy/1/approved', 'v1'), { op: 'test', path: '/spec/deploy/1/target', value: 'prod' }],
        ],
        [
          'an approval as a number',
          [{ op: 'test', path: '/spec/deploy/1/target', value: 'prod' }, add('/spec/deploy/1/approved', 1)],
        ],
        [
          'an approval removed',
          [
            { op: 'test', path: '/spec/deploy/1/target', value: 'prod' },
            { op: 'remove', path: '/spec/deploy/1/approved' },
          ],
        ],
        [
          'a pinned version in place of an approval',
          [{ op: 'test', path: '/spec/deploy/1/target', value: 'prod' }, add('/spec/deploy/1/version', 'v1')],
        ],
        [
          'a whole deploy entry',
          [
            { op: 'test', path: '/spec/deploy/1/target', value: 'prod' },
            add('/spec/deploy/1', { target: 'prod', approved: 'v1' }),
          ],
        ],
        ['the whole deploy list', [add('/spec/deploy', [{ target: 'prod', approved: 'v1' }])]],
        [
          'an approval with a second write',
          [
            { op: 'test', path: '/spec/deploy/1/target', value: 'prod' },
            add('/spec/deploy/1/approved', 'v1'),
            add('/spec/checks', 'BeforeRelease'),
          ],
        ],
        [
          'an approval at an index with a leading zero',
          [{ op: 'test', path: '/spec/deploy/1/target', value: 'prod' }, add('/spec/deploy/01/approved', 'v1')],
        ],
        [
          'an approval at the end of the list',
          [{ op: 'test', path: '/spec/deploy/-/target', value: 'prod' }, add('/spec/deploy/-/approved', 'v1')],
        ],
        [
          'an approval tested with a number',
          [{ op: 'test', path: '/spec/deploy/1/target', value: 1 }, add('/spec/deploy/1/approved', 'v1')],
        ],
        [
          'an approval after a test of another entry’s approval',
          [
            { op: 'test', path: '/spec/deploy/1/target', value: 'prod' },
            { op: 'test', path: '/spec/deploy/0/approved', value: 'v1' },
            add('/spec/deploy/1/approved', 'v2'),
          ],
        ],
        [
          'an approval with two writes of it',
          [
            { op: 'test', path: '/spec/deploy/1/target', value: 'prod' },
            add('/spec/deploy/1/approved', 'v1'),
            add('/spec/deploy/1/approved', 'v2'),
          ],
        ],
        [
          'an approval with an extra key',
          [
            { op: 'test', path: '/spec/deploy/1/target', value: 'prod' },
            { ...add('/spec/deploy/1/approved', 'v1'), from: '/x' },
          ],
        ],
      ].map(([what, body]) => [what, 'PATCH', '/units/orders-api', JP, body, 403]),
      [
        'an approval as a merge patch',
        'PATCH',
        '/units/orders-api',
        MP,
        { spec: { deploy: [{ target: 'prod', approved: 'v1' }] } },
        403,
      ],
      [
        'an approval on a Crew',
        'PATCH',
        '/crews/orders-api',
        JP,
        [{ op: 'test', path: '/spec/deploy/1/target', value: 'prod' }, add('/spec/deploy/1/approved', 'v1')],
        403,
      ],
      [
        "a Unit's checks with another field",
        'PATCH',
        '/units/orders-api',
        JP,
        [add('/spec/checks', 'BeforeRelease'), add('/spec/type', 'worker')],
        403,
      ],
      [
        'a take and a keep at once',
        'PATCH',
        '/units/orders-api',
        MP,
        {
          metadata: {
            annotations: { 'factory.thopus.io/standard-take': 'v1', 'factory.thopus.io/standard-keep': 'v1' },
          },
        },
        403,
      ],
      [
        'a take with a retry',
        'PATCH',
        '/units/orders-api',
        MP,
        { metadata: { annotations: { 'factory.thopus.io/standard-take': 'v1', 'factory.thopus.io/retry': '1' } } },
        403,
      ],
      ['another Unit annotation', 'PATCH', '/units/orders-api', MP, crewAnn('factory.thopus.io/standard'), 403],
      ['a take as a number', 'PATCH', '/units/orders-api', MP, crewAnn('factory.thopus.io/standard-take', 1), 403],
      ['a keep removed', 'PATCH', '/units/orders-api', MP, crewAnn('factory.thopus.io/standard-keep', null), 403],
      [
        'the take annotation on a Crew',
        'PATCH',
        '/crews/orders-api',
        MP,
        crewAnn('factory.thopus.io/standard-take'),
        403,
      ],
      [
        'a Task of kind Plan',
        'POST',
        '/tasks',
        'application/json',
        { ...task, spec: { ...task.spec, kind: 'Plan' } },
        403,
      ],
      [
        'a Task without a kind',
        'POST',
        '/tasks',
        'application/json',
        { ...task, spec: { ...task.spec, kind: undefined } },
        403,
      ],
      [
        'a Task with a Problem',
        'POST',
        '/tasks',
        'application/json',
        { ...task, spec: { ...task.spec, problemRef: { name: 'b' } } },
        403,
      ],
      [
        'a Task with protected paths',
        'POST',
        '/tasks',
        'application/json',
        { ...task, spec: { ...task.spec, allowedProtectedPaths: ['x'] } },
        403,
      ],
      [
        'a Task in another namespace',
        'POST',
        '/tasks',
        'application/json',
        { ...task, metadata: { namespace: 'kube-system' } },
        403,
      ],
      // A Benchmark: the form's fields only, a full commit as base and a budget, always (#559).
      ...[
        ['with no budget', benchSpec({ budgetUSD: undefined })],
        ['with a budget as a string', benchSpec({ budgetUSD: '20' })],
        ['with a budget of 2.5', benchSpec({ budgetUSD: 2.5 })],
        ['with a branch as base', benchSpec({ base: 'main' })],
        ['with a tag as base', benchSpec({ base: 'v1.2.0' })],
        ['with a short commit as base', benchSpec({ base: '0123456' })],
        ['with an upper-case commit as base', benchSpec({ base: 'ABCDEF0123456789ABCDEF0123456789ABCDEF01' })],
        ['with no base', benchSpec({ base: undefined })],
        ['with scorers', benchSpec({ scorerRefs: [{ name: 'quality' }] })],
        ['with another spec field', benchSpec({ agent: { harness: 'codex' } })],
        ['with a unitRef carrying more', benchSpec({ unitRef: { name: 'orders-api', namespace: 'x' } })],
        ['with goals not a list', benchSpec({ goals: { goal: 'x' } })],
        ['with a goal and an issue in one', benchSpec({ goals: [{ goal: 'x', issue: 1 }] })],
        ['with a goal of another field', benchSpec({ goals: [{ prompt: 'x' }] })],
        ['with an issue as a string', benchSpec({ goals: [{ issue: '12' }] })],
        ['with variants not a list', benchSpec({ variants: { a: {} } })],
        ['with a variant of another field', variant2({ agent: { image: 'evil' } })],
        ['with a variant without an implementer', variant2({ implementerRef: undefined })],
        ['with a variant whose implementer is a whole Agent', variant2({ implementerRef: { name: 'x', image: 'y' } })],
        ['with a variant whose reviewer is a string', variant2({ reviewerRef: 'reviewer' })],
        ['with a variant without a name', variant2({ name: undefined })],
        ['with repetitions as a string', benchSpec({ repetitions: '3' })],
        ['with parallel as a number with a fraction', benchSpec({ parallel: 1.5 })],
        ['in another namespace', { ...bench, metadata: { namespace: 'kube-system' } }],
        ['of another kind', { ...bench, kind: 'Agent' }],
      ].map(([how, body]) => [`a Benchmark ${how}`, 'POST', '/benchmarks', 'application/json', body, 403]),
      ['a Benchmark as a merge patch', 'PATCH', '/benchmarks/b1', MP, { spec: { budgetUSD: 1 } }, 405],
      ['a Crew posted as a Task', 'POST', '/tasks', 'application/json', { ...task, kind: 'Crew' }, 403],
      // Other patch operations.
      [
        "a Crew's paused replaced",
        'PATCH',
        '/crews/orders-api',
        JP,
        [{ op: 'replace', path: '/spec/paused', value: true }],
        403,
      ],
      ["a Crew's paused removed", 'PATCH', '/crews/orders-api', JP, [{ op: 'remove', path: '/spec/paused' }], 403],
      [
        "a Crew's publishing removed with a value",
        'PATCH',
        '/crews/orders-api',
        JP,
        [{ op: 'remove', path: '/spec/publishReleases', value: {} }],
        403,
      ],
      [
        "a Crew's publishing removed twice",
        'PATCH',
        '/crews/orders-api',
        JP,
        [
          { op: 'remove', path: '/spec/publishReleases' },
          { op: 'remove', path: '/spec/publishReleases' },
        ],
        403,
      ],
      [
        "a Standard's ref moved",
        'PATCH',
        '/standards/go-service',
        JP,
        [{ op: 'move', from: '/spec/template/url', path: '/spec/template/ref' }],
        403,
      ],
      [
        "a Problem's prompt replaced",
        'PATCH',
        '/problems/lens',
        JP,
        [{ op: 'replace', path: '/spec/prompts/0', value: 'x' }],
        403,
      ],
      ['a test operation', 'PATCH', '/crews/orders-api', JP, [{ op: 'test', path: '/spec/paused', value: true }], 403],
      [
        'an operation with an extra field',
        'PATCH',
        '/crews/orders-api',
        JP,
        [{ ...add('/spec/paused', true), from: '/x' }],
        403,
      ],
      [
        'a patch whose path is not a string',
        'PATCH',
        '/crews/orders-api',
        JP,
        [{ op: 'add', path: ['/spec/paused'], value: true }],
        403,
      ],
      // A request source answer: one entry's accepted and declined after a test of the entry, and nothing else (#163).
      ...(() => {
        const ok = add(`${SRC}/0/accepted`, [412, 413])
        const big = Array.from({ length: 201 }, (_, i) => i + 1)
        const cases = [
          // Another field of an entry, or the entry itself.
          ['a source entry’s mode', [testEntry(0), add(`${SRC}/0/mode`, 'On')]],
          ['a source entry’s mode beside an answer', [testEntry(0), ok, add(`${SRC}/0/mode`, 'On')]],
          ['a source entry’s team', [testEntry(0), add(`${SRC}/0/linear/team`, 'OPS')]],
          ['a source entry’s credentials', [testEntry(0), add(`${SRC}/0/credentialsSecretRef`, { name: 'other' })]],
          ['a source entry’s name', [testEntry(0), add(`${SRC}/0/name`, 'support')]],
          ['a whole source entry', [testEntry(0), add(`${SRC}/0`, { ...SOURCES[0], accepted: [1] })]],
          ['the whole source list', [testEntry(0), add(SRC, [])]],
          ['the whole source list with an answer', [testEntry(0), ok, add(SRC, SOURCES)]],
          // Entries added, removed, reordered.
          ['a source entry added at the end', [testEntry(0), add(`${SRC}/-`, SOURCES[1])]],
          ['a source entry added at an index', [testEntry(0), add(`${SRC}/2`, SOURCES[1])]],
          ['a source entry removed', [testEntry(1), { op: 'remove', path: `${SRC}/1` }]],
          ['a source entry removed with an answer', [testEntry(0), ok, { op: 'remove', path: `${SRC}/1` }]],
          ['a source entry moved', [testEntry(0), { op: 'move', from: `${SRC}/0`, path: `${SRC}/1` }]],
          ['a source entry copied', [testEntry(0), { op: 'copy', from: `${SRC}/0`, path: `${SRC}/1` }]],
          [
            'a list moved over another',
            [testEntry(0), { op: 'move', from: `${SRC}/1/accepted`, path: `${SRC}/0/accepted` }],
          ],
          [
            'a list copied from another entry',
            [testEntry(0), { op: 'copy', from: `${SRC}/1/accepted`, path: `${SRC}/0/accepted` }],
          ],
          // Operations on the lists that are not the add and the remove.
          ['a list replaced', [testEntry(0), { op: 'replace', path: `${SRC}/0/accepted`, value: [1] }]],
          ['a number appended to a list', [testEntry(0), add(`${SRC}/0/accepted/-`, 1)]],
          ['a number added at an index of a list', [testEntry(0), add(`${SRC}/0/accepted/0`, 1)]],
          ['a list with a from', [testEntry(0), { ...ok, from: '/x' }]],
          ['a list removed with a value', [testEntry(0), { op: 'remove', path: `${SRC}/0/accepted`, value: [] }]],
          ['a list removed that the tested entry lacks', [testEntry(1), { op: 'remove', path: `${SRC}/1/accepted` }]],
          // The test.
          ['an answer with no test', [ok]],
          ['an answer with two writes and no test', [ok, add(`${SRC}/0/declined`, [1])]],
          ['a test alone', [testEntry(0)]],
          ['an add of the entry where the test goes', [add(`${SRC}/0`, SOURCES[0]), ok]],
          ['a replace of the entry where the test goes', [{ op: 'replace', path: `${SRC}/0`, value: SOURCES[0] }, ok]],
          ['a replace of the entry with other fields', [{ op: 'replace', path: `${SRC}/0`, value: { name: 'x' } }, ok]],
          ['an unknown op where the test goes', [{ op: 'bogus', path: `${SRC}/0`, value: SOURCES[0] }, ok]],
          ['a test after the write', [ok, testEntry(0)]],
          ['two tests', [testEntry(0), testEntry(0), ok]],
          ['a test of the resourceVersion and an answer', [tested('12'), ok]],
          ['a test of the entry’s name only', [{ op: 'test', path: `${SRC}/0/name`, value: 'product' }, ok]],
          ['a test of the list’s item only', [{ op: 'test', path: `${SRC}/0/accepted`, value: [412] }, ok]],
          ['a test with a from', [{ ...testEntry(0), from: '/x' }, ok]],
          ['a test of a value that is no object', [testEntry(0, 'product'), ok]],
          ['a test of an array', [testEntry(0, [SOURCES[0]]), ok]],
          ['a test of null', [testEntry(0, null), ok]],
          ['a test of an entry with no name', [testEntry(0, { mode: 'Ask' }), ok]],
          ['a test of an entry whose name is no string', [testEntry(0, { name: 7 }), ok]],
          ['a test of an empty list', [testEntry(0, {}), ok]],
          // An index that does not match the entry written.
          ['a test of entry 0 and a write of entry 1', [testEntry(0), add(`${SRC}/1/accepted`, [1])]],
          ['a test of entry 1 and a write of entry 0', [testEntry(1), ok]],
          ['a test of entry 0 and writes of both entries', [testEntry(0), ok, add(`${SRC}/1/accepted`, [1])]],
          // Paths that are not the canonical one: escapes, `-`, other spellings of an index.
          ['an escaped list name (~0)', [testEntry(0), add(`${SRC}/0/accepted~0`, [1])]],
          ['an escaped separator (~1)', [testEntry(0), add(`${SRC}/0~1accepted`, [1])]],
          ['an escaped source list (~1)', [testEntry(0), add('~1spec~1requestSources/0/accepted', [1])]],
          ['an escaped index (~0)', [testEntry(0), add(`${SRC}/~00/accepted`, [1])]],
          ['an index of -', [{ op: 'test', path: `${SRC}/-`, value: SOURCES[0] }, add(`${SRC}/-/accepted`, [1])]],
          ...['00', '01', '+0', ' 0', '0 ', '0x0', '1e0', '0.0', '-0', '10', '99', '1%30', '٠'].map((i) => [
            `a non-canonical index ${JSON.stringify(i)}`,
            [{ op: 'test', path: `${SRC}/${i}`, value: SOURCES[0] }, add(`${SRC}/${i}/accepted`, [1])],
          ]),
          [
            'an index in a test only that is not canonical',
            [{ op: 'test', path: `${SRC}/00`, value: SOURCES[0] }, add(`${SRC}/0/accepted`, [1])],
          ],
          ['a trailing slash', [testEntry(0), add(`${SRC}/0/accepted/`, [1])]],
          ['a path in other case', [testEntry(0), add(`${SRC}/0/Accepted`, [1])]],
          ['a path that is no string', [testEntry(0), { op: 'add', path: [`${SRC}/0/accepted`], value: [1] }]],
          ['an operation that is no string', [testEntry(0), { op: ['add'], path: `${SRC}/0/accepted`, value: [1] }]],
          // Extra operations beside the allowed ones.
          ['an answer with the same list twice', [testEntry(0), ok, add(`${SRC}/0/accepted`, [1])]],
          [
            'an answer with three writes',
            [testEntry(0), ok, add(`${SRC}/0/declined`, [1]), add(`${SRC}/0/declined`, [2])],
          ],
          ['an answer with a write of another spec field', [testEntry(0), ok, add('/spec/paused', true)]],
          ['an answer with a write of the idea', [testEntry(0), add('/spec/idea', 'x')]],
          ['an answer with a prompt', [testEntry(0), ok, add('/spec/prompts/-', 'x')]],
          ['an answer with a write of the releases', [testEntry(0), ok, add('/spec/releases', [])]],
          ['an answer with a status write', [testEntry(0), add('/status/phase', 'Planned')]],
          ['an answer with a metadata write', [testEntry(0), ok, add('/metadata/labels/x', 'y')]],
          ['an answer with a finalizer', [testEntry(0), add('/metadata/finalizers', [])]],
          ['an answer with an op that is no object', [testEntry(0), ok, 'add']],
          ['an answer with a null op', [testEntry(0), ok, null]],
          [
            'an answer after a test with an unknown op',
            [testEntry(0), { op: 'bogus', path: `${SRC}/0/accepted`, value: [1] }],
          ],
          // Values of the wrong type or size.
          ...[
            ['a string', '412'],
            ['an object', { 0: 412 }],
            ['null', null],
            ['a number', 412],
            ['a boolean', true],
            ['an empty list', []],
            ['a list of strings', ['412']],
            ['a list of floats', [1.5]],
            ['a list with a zero', [0]],
            ['a list with a negative number', [-1]],
            ['a list with a number over int32', [2147483648]],
            ['a list of booleans', [true]],
            ['a list of null', [null]],
            ['a list of lists', [[1]]],
            ['a list with a duplicate', [412, 412]],
            ['a list with a duplicate spelled 1 and 1.0', [1, 1.0]],
            ['a list of 201 numbers', big],
            ['a list of 5000 numbers', Array.from({ length: 5000 }, (_, i) => i + 1)],
          ].flatMap(([what, value]) =>
            ['accepted', 'declined'].map((f) => [`${what} as ${f}`, [testEntry(0), add(`${SRC}/0/${f}`, value)]]),
          ),
          ['an add with no value', [testEntry(0), { op: 'add', path: `${SRC}/0/accepted` }]],
        ]
        return cases.map(([what, body]) => [
          `${what} in a request source patch (#163)`,
          'PATCH',
          '/problems/sourced',
          JP,
          body,
          403,
        ])
      })(),
      [
        'a request source answer as a merge patch',
        'PATCH',
        '/problems/sourced',
        MP,
        { spec: { requestSources: [] } },
        403,
      ],
      [
        'a request source answer on a Crew',
        'PATCH',
        '/crews/orders-api',
        JP,
        [testEntry(0), add(`${SRC}/0/accepted`, [1])],
        403,
      ],
      [
        'a request source answer on a Unit',
        'PATCH',
        '/units/orders-api',
        JP,
        [testEntry(0), add(`${SRC}/0/accepted`, [1])],
        403,
      ],
      ['a request source answer as a POST', 'POST', '/problems/sourced', 'application/json', {}, 403],
      [
        'a request source answer as an object',
        'PATCH',
        '/problems/sourced',
        JP,
        { op: 'add', path: `${SRC}/0/accepted`, value: [1] },
        403,
      ],
      ['a request source answer as a string', 'PATCH', '/problems/sourced', JP, 'not a patch', 403],
      ['an empty patch of a Problem with a request source', 'PATCH', '/problems/sourced', JP, [], 403],
      [
        'a request source answer from another site',
        'PATCH',
        '/problems/sourced',
        JP,
        [testEntry(0), add(`${SRC}/0/accepted`, [1])],
        403,
        { origin: 'https://evil.example' },
      ],
      // Other origins.
      [
        'a write from another site',
        'PATCH',
        '/crews/orders-api',
        JP,
        [add('/spec/paused', true)],
        403,
        { origin: 'https://evil.example' },
      ],
    ]
    for (const [what, method, p, type, body, status, headers] of refused) {
      it(`refuses ${what} with ${status}, and writes nothing upstream`, async () => {
        seen.length = 0
        const res = await write(method, p, body, type, headers)
        assert.equal(res.status, status)
        const answer = await res.json()
        assert.equal(answer.kind, 'Status')
        if (status === 403 && !headers) assert.match(answer.message, /The thopus UI writes/)
        assert.equal(seen.length, 0, `${what}: ${seen.map((r) => r.method).join()}`)
      })
    }
  })

  describe('the action table behind an Ingress (UI_ACTIONS=oidc), as the person signed in', () => {
    const clientID = 'thopus-ui'
    /** The client secret only the UI server and the issuer know. */
    const clientSecret = randomBytes(18).toString('base64url')
    const rsa = generateKeyPairSync('rsa', { modulusLength: 2048 })
    const ec = generateKeyPairSync('ec', { namedCurve: 'P-256' })
    const stranger = generateKeyPairSync('rsa', { modulusLength: 2048 })
    /** Codes the fake issuer has handed out: the PKCE challenge and the ID token each one buys. */
    const codes = new Map()
    let issuerServer
    let issuer
    let oidcServer
    let oidcBase
    let bare
    let bareBase
    const api = '/k8s/apis/factory.thopus.io/v1beta1/namespaces/webshop'
    const pause = [{ op: 'add', path: '/spec/paused', value: true }]

    before(async () => {
      issuerServer = http.createServer(async (req, res) => {
        let text = ''
        for await (const chunk of req) text += chunk
        const json = (status, value) => {
          res.writeHead(status, { 'content-type': 'application/json' })
          res.end(JSON.stringify(value))
        }
        if (req.url === '/.well-known/openid-configuration') {
          return json(200, {
            issuer,
            authorization_endpoint: `${issuer}/authorize`,
            token_endpoint: `${issuer}/token`,
            jwks_uri: `${issuer}/keys`,
          })
        }
        if (req.url === '/keys') {
          return json(200, {
            keys: [
              { ...rsa.publicKey.export({ format: 'jwk' }), kid: 'rsa-1', alg: 'RS256', use: 'sig' },
              { ...ec.publicKey.export({ format: 'jwk' }), kid: 'ec-1', alg: 'ES256', use: 'sig' },
            ],
          })
        }
        if (req.url === '/token' && req.method === 'POST') {
          const form = new URLSearchParams(text)
          const grant = codes.get(form.get('code'))
          codes.delete(form.get('code'))
          const verifier = form.get('code_verifier') ?? ''
          const basic = `Basic ${Buffer.from(`${clientID}:${clientSecret}`).toString('base64')}`
          if (req.headers.authorization !== basic) return json(401, { error: 'invalid_client' })
          if (
            !grant ||
            form.get('grant_type') !== 'authorization_code' ||
            form.get('redirect_uri') !== grant.redirectURI ||
            createHash('sha256').update(verifier).digest('base64url') !== grant.challenge
          ) {
            return json(400, { error: 'invalid_grant' })
          }
          return json(200, { access_token: 'opaque', token_type: 'Bearer', id_token: grant.idToken })
        }
        json(404, { error: 'not_found' })
      })
      issuer = await listen(issuerServer)
      const options = {
        distDir: dist,
        upstream: resolveUpstream({ K8S_API: upstreamUrl }),
        log: () => {},
        actions: 'oidc',
      }
      oidcServer = createServer({
        ...options,
        oidc: oidcFromEnv({
          OIDC_ISSUER_URL: issuer,
          OIDC_CLIENT_ID: clientID,
          OIDC_CLIENT_SECRET: clientSecret,
        }),
      })
      oidcBase = await listen(oidcServer)
      bare = createServer({ ...options, oidc: undefined })
      bareBase = await listen(bare)
    })
    after(async () => {
      await close(oidcServer)
      await close(bare)
      await close(issuerServer)
    })

    /** An ID token signed with `key` (the issuer's RSA key unless given). */
    function idToken(claims, { key = rsa.privateKey, alg = 'RS256', kid = 'rsa-1' } = {}) {
      const part = (value) => Buffer.from(JSON.stringify(value)).toString('base64url')
      const data = `${part({ alg, kid, typ: 'JWT' })}.${part(claims)}`
      const options = alg === 'ES256' ? { key, dsaEncoding: 'ieee-p1363' } : key
      return `${data}.${sign('sha256', Buffer.from(data), options).toString('base64url')}`
    }

    /**
     * Signs in as the fake issuer's alice: starts at /ui/login, has the issuer
     * hand out a code for an ID token with `claims` (changed by `change`), and
     * answers /ui/callback. Returns the callback's answer and the session cookie.
     */
    async function signIn({ change = {}, token = {}, returnTo = '/crews/webshop/builders' } = {}) {
      return finishSignIn(await startSignIn(returnTo), { change, token })
    }

    /** Starts a sign-in at /ui/login: the issuer's query and the login cookie the browser keeps. */
    async function startSignIn(returnTo = '/crews/webshop/builders') {
      const start = await fetch(`${oidcBase}/ui/login?return=${encodeURIComponent(returnTo)}`, { redirect: 'manual' })
      assert.equal(start.status, 302)
      const to = new URL(start.headers.get('location'))
      assert.equal(`${to.origin}${to.pathname}`, `${issuer}/authorize`)
      const q = to.searchParams
      assert.deepEqual(
        [q.get('response_type'), q.get('client_id'), q.get('code_challenge_method'), q.get('scope')],
        ['code', clientID, 'S256', 'openid email profile'],
      )
      const [loginCookie] = start.headers.getSetCookie()
      assert.match(
        loginCookie,
        /^__Host-c4ui_login_[\w-]+=[\w-]+; Path=\/; Max-Age=600; HttpOnly; Secure; SameSite=Lax$/,
      )
      return { q, cookie: loginCookie.split(';')[0] }
    }

    /** Answers /ui/callback for a sign-in startSignIn started, sending `cookie` (all the browser holds). */
    async function finishSignIn({ q, cookie }, { change = {}, token = {} } = {}) {
      const now = Math.floor(Date.now() / 1000)
      const claims = {
        iss: issuer,
        aud: clientID,
        sub: 'alice-1',
        email: 'alice@example.com',
        email_verified: true,
        groups: ['factory-actors', 'system:masters'],
        nonce: q.get('nonce'),
        iat: now,
        exp: now + 3600,
        ...change,
      }
      const code = randomBytes(9).toString('base64url')
      codes.set(code, {
        challenge: q.get('code_challenge'),
        redirectURI: q.get('redirect_uri'),
        idToken: idToken(claims, token),
      })
      const url = `${oidcBase}/ui/callback?code=${code}&state=${q.get('state')}`
      const back = await fetch(url, { redirect: 'manual', headers: { cookie } })
      const session = back.headers.getSetCookie().find((c) => /^__Host-c4ui_session=[^;]/.test(c))
      return { back, session, cookie: session?.split(';')[0], url }
    }

    it('says on /ui/session that actions need a person, nobody is signed in, and where to sign in', async () => {
      const answer = await (await fetch(`${oidcBase}/ui/session`)).json()
      assert.deepEqual([answer.actions, answer.mode, answer.user], [true, 'oidc', null])
      assert.deepEqual([answer.login, answer.logout], ['/ui/login', '/ui/logout'])
    })

    it('signs in with a code and PKCE, back to the page, behind an HttpOnly, Secure, SameSite=Lax cookie', async () => {
      const { back, session, cookie } = await signIn()
      assert.equal(back.status, 302)
      assert.equal(back.headers.get('location'), '/crews/webshop/builders')
      assert.match(session, /; HttpOnly; Secure; SameSite=Lax$/)
      const res = await fetch(`${oidcBase}/ui/session`, { headers: { cookie } })
      const text = await res.text()
      // The prefix keeps the token's system:masters from being the cluster's.
      assert.deepEqual(JSON.parse(text).user, {
        name: 'oidc:alice@example.com',
        groups: ['oidc:factory-actors', 'oidc:system:masters'],
      })
      assert.ok(!text.includes(clientSecret) && !text.includes('eyJ'), 'the session answer holds no secret or token')
    })

    it('returns only to a path on this site', async () => {
      for (const returnTo of [
        '//evil.example/x',
        'https://evil.example/',
        '/\\evil.example',
        '/é',
        '/\u0001',
        `/${'x'.repeat(512)}`,
      ]) {
        const { back } = await signIn({ returnTo })
        assert.equal(back.headers.get('location'), '/', returnTo)
      }
    })

    it('makes a write as the person: the prefixed user and groups, the browser naming no one', async () => {
      const { cookie } = await signIn()
      seen.length = 0
      const res = await fetch(`${oidcBase}${api}/crews/builders`, {
        method: 'PATCH',
        headers: {
          cookie,
          'content-type': 'application/json-patch+json',
          'impersonate-user': 'system:admin',
          'impersonate-group': 'system:masters',
        },
        body: JSON.stringify(pause),
      })
      assert.equal(res.status, 200)
      assert.equal(seen.length, 1)
      assert.equal(seen[0].headers['impersonate-user'], 'oidc:alice@example.com')
      assert.deepEqual(seen[0].groups, ['oidc:factory-actors', 'oidc:system:masters'])
      assert.equal(seen[0].headers.cookie, undefined)
    })

    it('names the person who sends a context change (#808)', async () => {
      const { cookie } = await signIn()
      seen.length = 0
      const change = { ...CONTEXT_CHANGES[0], id: 'ch-3' }
      const res = await fetch(`${oidcBase}${api}/problems/steered`, {
        method: 'PATCH',
        headers: { cookie, 'content-type': 'application/json-patch+json' },
        body: JSON.stringify([{ op: 'add', path: '/spec/contextChanges/-', value: change }]),
      })
      assert.equal(res.status, 200)
      assert.deepEqual(seen.at(-1).body[1].value.at(-1), { ...change, by: 'oidc:alice@example.com' })
    })

    it('reads as the UI itself, even for a write that reads first', async () => {
      const { cookie } = await signIn({ change: { groups: ['factory-actors', 'leads'] } })
      seen.length = 0
      assert.equal((await fetch(`${oidcBase}${api}/crews`, { headers: { cookie } })).status, 200)
      const res = await fetch(`${oidcBase}${api}/problems`, {
        method: 'POST',
        headers: { cookie, 'content-type': 'application/json' },
        body: JSON.stringify({ apiVersion: 'factory.thopus.io/v1beta1', kind: 'Problem', spec: { idea: 'x' } }),
      })
      assert.equal(res.status, 201)
      assert.deepEqual(
        seen.map((r) => [r.method, r.headers['impersonate-user'], r.groups]),
        [
          ['GET', undefined, undefined],
          ['GET', undefined, undefined],
          ['POST', 'oidc:alice@example.com', ['oidc:factory-actors', 'oidc:leads']],
        ],
      )
    })

    it('refuses a write with no session, or an unknown one, with 401 and a message to sign in', async () => {
      for (const cookie of [undefined, '__Host-c4ui_session=made-up']) {
        seen.length = 0
        const res = await fetch(`${oidcBase}${api}/problems/lens`, {
          method: 'PATCH',
          headers: { 'content-type': 'application/json-patch+json', ...(cookie ? { cookie } : {}) },
          body: JSON.stringify(pause),
        })
        assert.equal(res.status, 401)
        assert.match((await res.json()).message, /^Sign in to act/)
        assert.equal(seen.length, 0)
      }
    })

    describe("a person's word on a Task that waits for them (#574)", () => {
      const MP = 'application/merge-patch+json'
      const word = (annotations) => ({ metadata: { annotations } })
      const approve = 'factory.thopus.io/approve-spec'
      const changes = 'factory.thopus.io/spec-changes'
      const say = (cookie, body, { name = 'orders-api-4-spec', type = MP, base = oidcBase } = {}) =>
        fetch(`${base}${api}/tasks/${name}`, {
          method: 'PATCH',
          headers: { 'content-type': type, ...(cookie ? { cookie } : {}) },
          body: typeof body === 'string' ? body : JSON.stringify(body),
        })

      it('approves the commit the Task waits at, as the person, naming them in its -by', async () => {
        const { cookie } = await signIn()
        seen.length = 0
        const res = await say(cookie, word({ [approve]: WAITING_AT }))
        assert.equal(res.status, 200)
        assert.deepEqual(
          seen.map((r) => [r.method, r.headers['impersonate-user']]),
          [
            ['GET', undefined],
            ['PATCH', 'oidc:alice@example.com'],
          ],
          'the Task is read as the UI, then the word written as the person',
        )
        assert.equal(seen[1].headers['content-type'], MP)
        assert.deepEqual(seen[1].body, word({ [approve]: WAITING_AT, [`${approve}-by`]: 'oidc:alice@example.com' }))
      })

      it('asks for changes to that commit, as the person', async () => {
        const { cookie } = await signIn()
        seen.length = 0
        const value = `${WAITING_AT} Name the tokens.\nAnd keep the old column.`
        const res = await say(cookie, word({ [changes]: value }))
        assert.equal(res.status, 200)
        assert.deepEqual(seen.at(-1).body, word({ [changes]: value, [`${changes}-by`]: 'oidc:alice@example.com' }))
        assert.equal(seen.at(-1).headers['impersonate-user'], 'oidc:alice@example.com')
      })

      it('refuses it with nobody signed in, or no sign-in set up', async () => {
        for (const [why, cookie, base] of [
          ['no session', undefined, oidcBase],
          ['a made-up session', '__Host-c4ui_session=made-up', oidcBase],
          ['no OIDC settings', undefined, bareBase],
        ]) {
          seen.length = 0
          const res = await say(cookie, word({ [approve]: WAITING_AT }), { base })
          assert.equal(res.status, 401, why)
          assert.match((await res.json()).message, /^Sign in to act/, why)
          assert.equal(seen.length, 0, why)
        }
      })

      it('refuses any other annotation, field or shape, and a word that names its own writer', async () => {
        const { cookie } = await signIn()
        const long = `${WAITING_AT} ${'x'.repeat(4001)}`
        for (const [why, body, status = 403] of [
          ['its -by, named by the browser', word({ [approve]: WAITING_AT, [`${approve}-by`]: 'oidc:bob@example.com' })],
          ['a -by alone', word({ [`${approve}-by`]: 'oidc:alice@example.com' })],
          ['an answer to a question', word({ 'factory.thopus.io/answer': 'yes' })],
          ['a retry', word({ 'factory.thopus.io/retry': 'now' })],
          ['both words at once', word({ [approve]: WAITING_AT, [changes]: `${WAITING_AT} no` })],
          ['a label', { metadata: { labels: { x: 'y' } } }],
          ['a word and a label', { metadata: { annotations: { [approve]: WAITING_AT }, labels: { x: 'y' } } }],
          ['a word and a spec field', { metadata: { annotations: { [approve]: WAITING_AT } }, spec: { goal: 'x' } }],
          ['a spec field', { spec: { goal: 'x' } }],
          ['a short commit', word({ [approve]: WAITING_AT.slice(0, 7) })],
          ['a branch', word({ [approve]: 'main' })],
          ['an upper-case commit', word({ [approve]: WAITING_AT.toUpperCase() })],
          ['a commit with more', word({ [approve]: `${WAITING_AT} please` })],
          ['an approval that is not a string', word({ [approve]: 1 })],
          ['changes with no words', word({ [changes]: `${WAITING_AT}   ` })],
          ['changes with no commit', word({ [changes]: 'Name the tokens.' })],
          ['changes to a short commit', word({ [changes]: `${WAITING_AT.slice(0, 7)} Name the tokens.` })],
          ['changes too long', word({ [changes]: long })],
          ['not JSON', 'nope'],
          ['a JSON patch', [{ op: 'add', path: `/metadata/annotations/${approve}`, value: WAITING_AT }], 415],
        ]) {
          seen.length = 0
          const type = status === 415 ? 'application/json-patch+json' : MP
          const res = await say(cookie, body, { type })
          assert.equal(res.status, status, why)
          assert.equal(seen.length, 0, why)
        }
      })

      it('refuses a word about another commit, or a Task that no longer waits, as a Conflict', async () => {
        const { cookie } = await signIn()
        for (const [why, name, commit] of [
          ['another commit', 'orders-api-4-spec', 'f'.repeat(40)],
          ['a Task in its next round', 'orders-api-5', WAITING_AT],
        ]) {
          seen.length = 0
          const res = await say(cookie, word({ [approve]: commit }), { name })
          assert.equal(res.status, 409, why)
          assert.match((await res.json()).message, /no longer waits for a person/, why)
          assert.deepEqual(
            seen.map((r) => r.method),
            ['GET'],
            why,
          )
        }
      })

      it('lists it on /ui/session with OIDC', async () => {
        const answer = await (await fetch(`${oidcBase}/ui/session`)).json()
        assert.ok(answer.writes.some((w) => w.method === 'PATCH' && w.what.includes(approve)))
      })
    })

    describe('where releases go', () => {
      const JP = 'application/json-patch+json'
      const put = (at, cookie, value, path) =>
        fetch(`${at}${api}${path}`, {
          method: 'PATCH',
          headers: { 'content-type': JP, ...(cookie ? { cookie } : {}) },
          body: JSON.stringify([
            { op: 'test', path: '/metadata/resourceVersion', value: '7' },
            value === undefined
              ? { op: 'remove', path: '/spec/publishReleases' }
              : { op: 'add', path: path.includes('/crews/') ? '/spec/publishReleases' : '/spec/releases', value },
          ]),
        })
      const [CREW, APP] = ['/crews/orders-api', '/problems/lens']
      const token = { repository: GITHUB.repository, tokenSecretRef: { name: 'another' } }
      const elsewhere = { ...GITHUB, repository: 'webshop-co/other' }
      const entry = { unit: 'orders-api', github: GITHUB }
      const asked = () => seen.filter((r) => r.method === 'POST').map((r) => r.body.spec.resourceAttributes.resource)
      const written = () => seen.filter((r) => r.method === 'PATCH').length
      const moved = [
        ['a crew’s other repository', { github: elsewhere }, CREW],
        ['a crew’s other token', { github: token }, CREW],
        ['an app’s other repository', [{ ...entry, github: elsewhere }], APP],
        ['an app’s other token', [{ ...entry, github: token }], APP],
        ['another part of an app', [entry, { ...entry, unit: 'storefront' }], APP],
      ]
      for (const [what, value, path] of moved)
        it(`asks whether the person may change the settings for ${what}`, async () => {
          const { cookie } = await signIn()
          for (const mayNot of [[], ['ui.thopus.io/settings/use']]) {
            seen.length = 0
            ruled = { mayNot }
            const res = await put(oidcBase, cookie, value, path)
            assert.deepEqual(asked(), ['settings', path === CREW ? 'crews' : 'problems'])
            assert.equal(res.status, mayNot.length ? 403 : 200)
            assert.equal(written(), mayNot.length ? 0 : 1)
            if (mayNot.length)
              assert.equal(
                (await res.json()).message,
                'Only someone who may change the settings of this project says where releases go, so nothing was saved. Whoever installed thopus gives that right',
              )
          }
        })

      it('asks nothing for the rest of an entry, or to take it away', async () => {
        const { cookie } = await signIn()
        for (const [value, path] of [
          [{ github: GITHUB, tagPrefix: 'api-', latest: false, source: { path: '.' } }, CREW],
          [undefined, CREW],
          [[{ ...entry, requests: { mode: 'On', authors: ['ada'] } }], APP],
          [[], APP],
        ]) {
          seen.length = 0
          ruled = { mayNot: ['ui.thopus.io/settings/use'] }
          assert.equal((await put(oidcBase, cookie, value, path)).status, 200)
          assert.deepEqual(asked(), [])
          assert.equal(written(), 1)
        }
      })
    })

    describe('who plans an app (#962)', () => {
      const at = '/spec/agents/planner'
      const swap = (was, now) => [
        { op: 'test', path: at, value: { name: was } },
        { op: 'add', path: at, value: { name: now } },
      ]
      const put = (cookie, body, { base = oidcBase, type = 'application/json-patch+json' } = {}) =>
        fetch(`${base}${api}/problems/ruled`, {
          method: 'PATCH',
          headers: { 'content-type': type, ...(cookie ? { cookie } : {}) },
          body: JSON.stringify(body),
        })
      const store = (agents, more = {}) => {
        seen.length = 0
        ruled = { mayNot: [], generation: 4, spec: { idea: 'x', ...(agents && { agents }) }, ...more }
      }
      const crew = { implementer: { name: 'coder' }, reviewer: { name: 'judge' } }

      it('names another agent as the person, after it asked what they may, and leaves the others', async () => {
        const { cookie } = await signIn()
        store({ planner: { name: 'my-ai' }, ...crew })
        assert.equal((await put(cookie, swap('my-ai', 'planner'))).status, 200)
        assert.deepEqual(ruled.set, { op: 'add', path: at, value: { name: 'planner' } })
        const patch = seen.at(-1)
        assert.equal(patch.headers['impersonate-user'], 'oidc:alice@example.com')
        assert.deepEqual(patch.body[0], { op: 'test', path: '/metadata/generation', value: 4 })
        assert.deepEqual(
          seen.slice(0, 2).map((r) => r.body.spec.resourceAttributes.resource),
          ['settings', 'problems'],
        )
      })

      it('names one for an app that named none, which the usual one planned', async () => {
        const { cookie } = await signIn()
        store(undefined)
        assert.equal((await put(cookie, swap('planner', 'my-ai'))).status, 200)
        assert.deepEqual(ruled.set, { op: 'add', path: '/spec/agents', value: { planner: { name: 'my-ai' } } })
      })

      it('refuses who may not change the settings, who isn’t signed in, and any other shape', async () => {
        const { cookie } = await signIn()
        store(crew, { mayNot: ['ui.thopus.io/settings/use'] })
        assert.equal((await put(cookie, swap('planner', 'my-ai'))).status, 403)
        assert.ok(seen.every((r) => r.method === 'POST'))
        store(crew)
        assert.equal((await put(undefined, swap('planner', 'my-ai'))).status, 401)
        const [test, add] = swap('planner', 'my-ai')
        for (const [why, body] of [
          ['no test', [add]],
          ['no add', [test]],
          ['the same agent', swap('planner', 'planner')],
          ['a replace', [test, { ...add, op: 'replace' }]],
          ['a removal', [test, { op: 'remove', path: at }]],
          ['another field too', [test, add, { op: 'add', path: '/spec/paused', value: true }]],
          ['the reviewer', [test, { ...add, path: '/spec/agents/reviewer' }]],
          ['more than a name', [test, { ...add, value: { name: 'my-ai', namespace: 'other' } }]],
          ['no name', [test, { ...add, value: {} }]],
          ['a path as its name', [test, { ...add, value: { name: '../x' } }]],
        ]) {
          seen.length = 0
          assert.equal((await put(cookie, body)).status, 403, why)
          assert.equal(seen.length, 0, why)
        }
      })

      it('refuses an agent that can’t plan, with why, and an app that another agent plans by now', async () => {
        const { cookie } = await signIn()
        for (const name of ['nobody', 'builder', 'halted', 'refused']) {
          store(crew)
          const res = await put(cookie, swap('planner', name))
          assert.equal(res.status, 422, name)
          assert.match((await res.json()).message, /so nothing was saved: choose an agent that can plan/)
          assert.equal(ruled.set, undefined)
        }
        store({ planner: { name: 'soon' }, ...crew })
        const res = await put(cookie, swap('planner', 'my-ai'))
        assert.equal(res.status, 409)
        assert.match((await res.json()).message, /nothing was saved/)
        assert.equal(ruled.set, undefined)
      })
    })

    describe('what waits for a person in an app (#994)', () => {
      const PATCH = 'application/json-patch+json'
      const at = '/spec/crewDefaults/approval'
      // Signs that the API server escapes, which a test of the text sent upstream would trip over.
      const was = [
        { paths: ['*a & b/<x>*'], labels: ['R&D'], changedLinesOver: 7, require: 'Person' },
        { paths: ['*.md'], require: 'None' },
      ]
      const next = [was[0], { require: 'Reviewer' }]
      const rules = (seenRules, wanted) => [
        { op: 'test', path: at, value: seenRules },
        { op: 'add', path: at, value: wanted },
      ]
      const put = (cookie, body, { name = 'ruled', type = PATCH, base = oidcBase } = {}) =>
        fetch(`${base}${api}/problems/${name}`, {
          method: 'PATCH',
          headers: { 'content-type': type, ...(cookie ? { cookie } : {}) },
          body: JSON.stringify(body),
        })
      const writes = () => seen.filter((r) => r.method === 'PATCH')
      const store = (approval, more = {}) => {
        seen.length = 0
        ruled = {
          mayNot: [],
          generation: 4,
          spec: { idea: 'x', ...(approval && { crewDefaults: { approval } }) },
          ...more,
        }
      }

      it('asks what the person may, then writes the whole list as the person, after a test of the generation', async () => {
        const { cookie } = await signIn()
        store(was)
        assert.equal((await put(cookie, rules(was, next))).status, 200)
        const person = 'oidc:alice@example.com'
        assert.deepEqual(
          seen.map((r) => [r.method, r.headers['impersonate-user']]),
          [
            ['POST', person],
            ['POST', person],
            ['GET', undefined],
            ['PATCH', person],
          ],
        )
        assert.deepEqual(
          seen.slice(0, 2).map((r) => r.body.spec.resourceAttributes),
          [
            { group: 'ui.thopus.io', resource: 'settings', verb: 'use', namespace: 'webshop' },
            { group: 'factory.thopus.io', resource: 'problems', verb: 'patch', namespace: 'webshop', name: 'ruled' },
          ],
        )
        assert.deepEqual(writes()[0].body, [
          { op: 'test', path: '/metadata/generation', value: 4 },
          { op: 'add', path: at, value: next },
        ])
      })

      it('makes the first rules of an app that has none, beside a cost limit or alone, and takes the last away', async () => {
        const { cookie } = await signIn()
        store(undefined)
        assert.equal((await put(cookie, rules([], next))).status, 200)
        assert.deepEqual(ruled.set, { op: 'add', path: '/spec/crewDefaults', value: { approval: next } })
        store(undefined, { spec: { crewDefaults: { taskBudgetUSD: 5 } } })
        assert.equal((await put(cookie, rules([], next))).status, 200)
        assert.deepEqual(ruled.set, { op: 'add', path: at, value: next })
        store(was)
        assert.equal((await put(cookie, rules(was, []))).status, 200)
        assert.deepEqual(ruled.set, { op: 'remove', path: at })
      })

      it('refuses who may not change the settings, or not the apps, and says which', async () => {
        const { cookie } = await signIn()
        for (const [mayNot, words] of [
          ['ui.thopus.io/settings/use', /Only someone who may change the settings of this project/],
          ['factory.thopus.io/problems/patch', /may change the settings of this project, but not its apps/],
        ]) {
          store(was, { mayNot: [mayNot] })
          const res = await put(cookie, rules(was, next))
          assert.equal(res.status, 403, mayNot)
          assert.match((await res.json()).message, words)
          assert.ok(seen.every((r) => r.method === 'POST'))
        }
      })

      it('never saves over a list that changed since the page read it, before the write or during it', async () => {
        const { cookie } = await signIn()
        for (const [why, stored, more, tried] of [
          ['another rule', [was[0]], {}, 0],
          ['another order', [was[1], was[0]], {}, 0],
          ['none any more', undefined, {}, 0],
          [
            'a rule set between the read and the write',
            was,
            {
              meanwhile: () => {
                ruled.generation = 5
                ruled.spec = { crewDefaults: { approval: [{ require: 'Person' }] } }
              },
            },
            1,
          ],
        ]) {
          store(stored, more)
          const res = await put(cookie, rules(was, next))
          assert.equal(res.status, 409, why)
          assert.match((await res.json()).message, /changed since this page showed it, so nothing was saved/)
          assert.equal(writes().length, tried, why)
          assert.equal(ruled.set, undefined, why)
        }
      })

      it('tries again when only something else of the app changed meanwhile, and not for ever', async () => {
        const { cookie } = await signIn()
        store(was, { meanwhile: () => (ruled.generation += ruled.generation < 6 ? 1 : 0) })
        assert.equal((await put(cookie, rules(was, next))).status, 200)
        assert.deepEqual(
          writes().map((r) => r.body[0].value),
          [4, 5, 6],
        )
        store(was, { meanwhile: () => (ruled.generation += 1) })
        assert.equal((await put(cookie, rules(was, next))).status, 409)
        assert.equal(writes().length, 5)
      })

      it('passes on what the CRD says of a rule', async () => {
        const { cookie } = await signIn()
        store(was, { refuses: 'paths are relative to the repository’s root: no leading /' })
        const res = await put(cookie, rules(was, [{ paths: ['/x'], require: 'Person' }]))
        assert.equal(res.status, 422)
        assert.match((await res.json()).message, /no leading/)
        assert.equal(writes().length, 1)
      })

      it('refuses every other field, value, shape and path, unasked', async () => {
        const { cookie } = await signIn()
        const [test, add] = rules(was, next)
        const set = (rule) => rules(was, [rule])
        for (const [why, body, status = 403, options = {}] of [
          ['no test', [add]],
          ['the test last', [add, test]],
          ['a test of the generation', [{ op: 'test', path: '/metadata/generation', value: 4 }, add]],
          ['a third operation', [test, add, { op: 'add', path: '/spec/paused', value: true }]],
          ['one rule alone', [test, { op: 'add', path: `${at}/0`, value: next[0] }]],
          ['a remove', [test, { op: 'remove', path: at }]],
          ['all that a crew starts with', [test, { op: 'add', path: '/spec/crewDefaults', value: { approval: next } }]],
          ['what one task may cost', [test, { op: 'add', path: '/spec/crewDefaults/taskBudgetUSD', value: 9 }]],
          ['a crew’s spec approval', [test, { op: 'add', path: '/spec/specApproval', value: 'Reviewer' }]],
          ['an extra key', [test, { ...add, from: '/x' }]],
          ['the list as it was', rules(was, was)],
          ['a list that is none', rules(was, null)],
          ['17 rules', rules(was, Array(17).fill({ require: 'Person' }))],
          ['a rule that asks nothing', set({ paths: ['x'] })],
          ['a rule that asks another word', set({ require: 'person' })],
          ['a rule with another field', set({ require: 'Person', name: 'x' })],
          ['a rule with a field of every object', set({ require: 'Person', constructor: 'x' })],
          ['a path that is no text', set({ require: 'Person', paths: [1] })],
          ['labels that are no list', set({ require: 'Person', labels: 'x' })],
          ['17 labels', set({ require: 'Person', labels: Array.from({ length: 17 }, (_, i) => `l${i}`) })],
          ['no lines', set({ require: 'Person', changedLinesOver: 0 })],
          ['half a line', set({ require: 'Person', changedLinesOver: 1.5 })],
          [
            'a merge patch',
            { spec: { crewDefaults: { approval: next } } },
            403,
            { type: 'application/merge-patch+json' },
          ],
        ]) {
          store(was)
          assert.equal((await put(cookie, body, options)).status, status, why)
          assert.equal(seen.length, 0, why)
        }
      })

      it('refuses it with nobody signed in', async () => {
        for (const [why, cookie, base] of [
          ['no session', undefined, oidcBase],
          ['a made-up session', '__Host-c4ui_session=made-up', oidcBase],
          ['no OIDC settings', undefined, bareBase],
        ]) {
          store(was)
          assert.equal((await put(cookie, rules(was, next), { base })).status, 401, why)
          assert.equal(seen.length, 0, why)
        }
      })
    })

    describe('a crew’s own rules and who helps it (#994)', () => {
      const put = (cookie, body, { query = '', type = 'application/json-patch+json', base = oidcBase } = {}) =>
        fetch(`${base}${api}/crews/ruled${query}`, {
          method: 'PATCH',
          headers: { 'content-type': type, ...(cookie ? { cookie } : {}) },
          body: JSON.stringify(body),
        })
      const store = (spec, more = {}) => {
        seen.length = 0
        ruled = { mayNot: [], generation: 4, spec, ...more }
      }
      const test = (path, value) => ({ op: 'test', path, value })
      const add = (path, value) => ({ op: 'add', path, value })
      const remove = (path) => ({ op: 'remove', path })
      const at = '/spec/approval'
      const was = [{ paths: ['*a & b/<x>*'], require: 'Person' }]
      const next = [...was, { require: 'Reviewer' }]
      const ada = { name: 'ada' }
      const routes = [{ label: 'R&D', implementer: ada, verifier: { name: 'bob' } }]

      it('gives a crew rules of its own, and takes them away', async () => {
        const { cookie } = await signIn()
        store({ approval: was })
        assert.equal((await put(cookie, [test(at, was), add(at, next)])).status, 200)
        assert.deepEqual(ruled.set, [add(at, next)])
        assert.deepEqual(
          seen.slice(0, 2).map((r) => r.body.spec.resourceAttributes.resource),
          ['settings', 'crews'],
        )
        assert.equal(seen.at(-1).headers['impersonate-user'], 'oidc:alice@example.com')
        store({ approval: was })
        assert.equal((await put(cookie, [test(at, was), add(at, [])])).status, 200)
        assert.deepEqual(ruled.set, [remove(at)])
      })

      it('takes away rules that came with another part’s code, one list or all, and never adds or changes one', async () => {
        const { cookie } = await signIn()
        const path = '/spec/inheritedApproval'
        const [shop, mall] = [
          { crew: 'shop', approval: was },
          { crew: 'mall', approval: next },
        ]
        store({ inheritedApproval: [shop, mall] })
        assert.equal((await put(cookie, [test(path, [shop, mall]), add(path, [mall])])).status, 200)
        assert.deepEqual(ruled.set, [add(path, [mall])])
        store({ inheritedApproval: [shop] })
        assert.equal((await put(cookie, [test(path, [shop]), add(path, [])])).status, 200)
        assert.deepEqual(ruled.set, [remove(path)])
        store({ inheritedApproval: [mall] })
        assert.equal((await put(cookie, [test(path, [shop]), add(path, [])])).status, 409)
        for (const [why, seenThere, wanted] of [
          ['a list more', [shop], [shop, mall]],
          ['a looser list', [shop], [{ crew: 'shop', approval: [{ require: 'None' }] }]],
          ['a looser list in place of two', [shop, mall], [{ crew: 'shop', approval: [{ require: 'None' }] }]],
          ['another order', [shop, mall], [mall, shop]],
          ['the same', [shop], [shop]],
          ['a list twice', [shop, mall, mall], [shop, shop]],
          ['another field', [{ ...shop, note: 'x' }], []],
          ['no crew', [{ approval: was }], []],
          ['no text', [shop], null],
        ]) {
          store({ inheritedApproval: seenThere })
          assert.equal((await put(cookie, [test(path, seenThere), add(path, wanted)])).status, 403, why)
          assert.equal(seen.length, 0, why)
        }
        store({ inheritedApproval: [shop] }, { mayNot: ['ui.thopus.io/settings/use'] })
        assert.equal((await put(cookie, [test(path, [shop]), add(path, [])])).status, 403)
        assert.ok(seen.every((r) => r.method === 'POST'))
      })

      it('sets, changes and takes away who helps and the labels in one write, after a test of the generation', async () => {
        const { cookie } = await signIn()
        store({ specWriter: ada, specApproval: 'Reviewer', routes: [] })
        const body = [
          test('/spec/triager', null),
          test('/spec/specWriter', ada),
          test('/spec/specApproval', 'Reviewer'),
          test('/spec/routes', null),
          add('/spec/triager', ada),
          remove('/spec/specWriter'),
          remove('/spec/specApproval'),
          add('/spec/routes', routes),
        ]
        assert.equal((await put(cookie, body)).status, 200)
        assert.deepEqual(seen.at(-1).body, [test('/metadata/generation', 4), ...body.slice(4)])
      })

      it('only tries it with ?dryRun=All', async () => {
        const { cookie } = await signIn()
        store({})
        const body = [test('/spec/triager', null), add('/spec/triager', ada)]
        assert.equal((await put(cookie, body, { query: '?dryRun=All' })).status, 200)
        assert.match(seen.at(-1).url, /dryRun=All/)
      })

      it('refuses who may not change the settings, or not the crews, before it reads anything', async () => {
        const { cookie } = await signIn()
        for (const mayNot of ['ui.thopus.io/settings/use', 'factory.thopus.io/crews/patch'])
          for (const body of [
            [test(at, was), add(at, next)],
            [test('/spec/triager', null), add('/spec/triager', ada)],
          ]) {
            store({ approval: was }, { mayNot: [mayNot] })
            const res = await put(cookie, body)
            assert.equal(res.status, 403)
            assert.match((await res.json()).message, /settings of this project/)
            assert.ok(seen.every((r) => r.method === 'POST'))
          }
      })

      it('never undoes what somebody else chose, before the write or during it', async () => {
        const { cookie } = await signIn()
        const body = [test('/spec/triager', null), add('/spec/triager', ada)]
        for (const [spec, more] of [
          [{ triager: { name: 'eve' } }, {}],
          [
            {},
            {
              meanwhile: () => {
                ruled.generation = 5
                ruled.spec = { triager: { name: 'eve' } }
              },
            },
          ],
        ]) {
          store(spec, more)
          const res = await put(cookie, body)
          assert.equal(res.status, 409)
          assert.match((await res.json()).message, /changed since this page showed it, so nothing was saved/)
          assert.equal(ruled.set, undefined)
        }
      })

      it('refuses every other field, value, shape and path, unasked', async () => {
        const { cookie } = await signIn()
        const p = '/spec/triager'
        const one = (value) => [test(p, null), add(p, value)]
        const table = (value) => [test('/spec/routes', null), add('/spec/routes', value)]
        for (const [why, body, options] of [
          ['no test', [add(p, ada)]],
          ['the test last', [add(p, ada), test(p, null)]],
          ['another path tested', [test('/spec/verifier', null), add(p, ada)]],
          ['the same path twice', [test(p, null), test(p, null), add(p, ada), add(p, ada)]],
          ['the agent that builds', [test('/spec/implementer', null), add('/spec/implementer', ada)]],
          ['the reviewer', [test('/spec/reviewer', ada), add('/spec/reviewer', { name: 'bob' })]],
          ['the rules among them', [test(p, null), test(at, []), add(p, ada), add(at, next)]],
          ['the record of the app’s', [test('/metadata/annotations', null), add('/metadata/annotations', {})]],
          ['a field of every object', [test('constructor', null), add('constructor', ada)]],
          ['nothing new', [test(p, ada), add(p, ada)]],
          ['a remove of nothing', [test(p, null), remove(p)]],
          ['an agent elsewhere', one({ name: 'ada', namespace: 'other' })],
          ['an agent with no name', one({})],
          ['an agent that is text', one('ada')],
          ['another word', [test('/spec/specApproval', null), add('/spec/specApproval', 'None')]],
          ['a label for nobody', table([{ label: 'x' }])],
          ['a label that names another field', table([{ label: 'x', triager: ada }])],
          ['no label', table([{ implementer: ada }])],
          ['21 labels', table(Array.from({ length: 21 }, (_, i) => ({ label: `l${i}`, implementer: ada })))],
          ['a merge patch', { spec: { triager: ada } }, { type: 'application/merge-patch+json' }],
        ]) {
          store({})
          assert.equal((await put(cookie, body, options)).status, 403, why)
          assert.equal(seen.length, 0, why)
        }
      })

      it('refuses it with nobody signed in', async () => {
        for (const [cookie, base] of [
          [undefined, oidcBase],
          [undefined, bareBase],
        ]) {
          store({})
          assert.equal(
            (await put(cookie, [test('/spec/triager', null), add('/spec/triager', ada)], { base })).status,
            401,
          )
          assert.equal(seen.length, 0)
        }
      })
    })

    describe("a person's answer about a template that agents drafted (#935)", () => {
      const MP = 'application/merge-patch+json'
      const answer = (value) => ({ spec: { templateAnswer: value } })
      const say = (cookie, body, { name = 'templated', type = MP, base = oidcBase } = {}) =>
        fetch(`${base}${api}/problems/${name}`, {
          method: 'PATCH',
          headers: { 'content-type': type, ...(cookie ? { cookie } : {}) },
          body: typeof body === 'string' ? body : JSON.stringify(body),
        })

      it('saves Yes or No to the files that wait, and Yes after a No, as the person', async () => {
        const { cookie } = await signIn()
        for (const [name, said] of [
          ['templated', 'Yes'],
          ['templated', 'No'],
          ['templated-declined', 'Yes'],
        ]) {
          seen.length = 0
          const res = await say(cookie, answer({ digest: DRAFT, answer: said }), { name })
          assert.equal(res.status, 200)
          assert.deepEqual(
            seen.map((r) => [r.method, r.headers['impersonate-user']]),
            [
              ['GET', undefined],
              ['PATCH', 'oidc:alice@example.com'],
            ],
            'the Problem is read as the UI, then the answer written as the person',
          )
          assert.equal(seen[1].headers['content-type'], MP)
          assert.deepEqual(seen[1].body, answer({ digest: DRAFT, answer: said }))
        }
      })

      it('refuses it with nobody signed in', async () => {
        for (const [why, cookie, base] of [
          ['no session', undefined, oidcBase],
          ['a made-up session', '__Host-c4ui_session=made-up', oidcBase],
          ['no OIDC settings', undefined, bareBase],
        ]) {
          seen.length = 0
          const res = await say(cookie, answer({ digest: DRAFT, answer: 'Yes' }), { base })
          assert.equal(res.status, 401, why)
          assert.equal(seen.length, 0, why)
        }
      })

      it('refuses every other field, value, shape and path', async () => {
        const { cookie } = await signIn()
        const yes = { digest: DRAFT, answer: 'Yes' }
        for (const [why, body, status = 403, options = {}] of [
          ['another answer', answer({ ...yes, answer: 'Maybe' })],
          ['an answer that is not a string', answer({ ...yes, answer: true })],
          ['no answer', answer({ digest: DRAFT })],
          ['no digest', answer({ answer: 'Yes' })],
          ['a short digest', answer({ ...yes, digest: DRAFT.slice(0, 20) })],
          ['a digest with more', answer({ ...yes, digest: `${DRAFT}\n` })],
          ['another field beside the answer', answer({ ...yes, by: 'bob' })],
          ['the answer taken away', answer(null)],
          ['another field of the spec', { spec: { idea: 'x' } }],
          ['the answer and another field', { spec: { templateAnswer: yes, paused: true } }],
          ['the answer and an annotation', { ...answer(yes), metadata: { annotations: { x: 'y' } } }],
          ['the status', { status: { draft: { state: 'Accepted' } } }],
          ['not JSON', 'nope'],
          [
            'a JSON patch of it',
            [{ op: 'add', path: '/spec/templateAnswer', value: yes }],
            403,
            { type: 'application/json-patch+json' },
          ],
          ["a Unit's path", answer(yes), 403, { name: '../units/templated' }],
          ['the status path', answer(yes), 405, { name: 'templated/status' }],
        ]) {
          seen.length = 0
          const res = await say(cookie, body, options)
          assert.equal(res.status, status, why)
          assert.equal(seen.length, 0, why)
        }
      })

      it('refuses an answer to other files, or about a template that no longer waits, as a Conflict', async () => {
        const { cookie } = await signIn()
        for (const [why, name, digest] of [
          ['other files', 'templated', `sha256:${'f'.repeat(64)}`],
          ['one accepted already', 'templated-accepted', DRAFT],
          ['an app with no template', 'fresh', DRAFT],
        ]) {
          seen.length = 0
          const res = await say(cookie, answer({ digest, answer: 'Yes' }), { name })
          assert.equal(res.status, 409, why)
          assert.match((await res.json()).message, /no longer waits for an answer/, why)
          assert.deepEqual(
            seen.map((r) => r.method),
            ['GET'],
            why,
          )
        }
      })
    })

    it('takes an ES256 ID token', async () => {
      const { back } = await signIn({ token: { key: ec.privateKey, alg: 'ES256', kid: 'ec-1' } })
      assert.equal(back.status, 302)
    })

    it('refuses an ID token with a bad signature, issuer, audience, nonce or expiry, or an unverified email', async () => {
      const now = Math.floor(Date.now() / 1000)
      for (const [why, refused, sent] of [
        ['signature', /signature/, { token: { key: stranger.privateKey } }],
        ['algorithm', /HS256/, { token: { alg: 'HS256' } }],
        ['issuer', /issuer/, { change: { iss: 'https://other.example' } }],
        ['audience', /not for client/, { change: { aud: 'someone-else' } }],
        ['audience, issued to another', /not issued to/, { change: { aud: [clientID, 'b'], azp: 'b' } }],
        ['issued to another', /not issued to/, { change: { azp: 'b' } }],
        ['nonce', /nonce/, { change: { nonce: 'replayed' } }],
        ['expiry', /expired/, { change: { exp: now - 3600 } }],
        ['unverified email', /not verified/, { change: { email_verified: false } }],
        ['no email', /no email claim/, { change: { email: undefined } }],
      ]) {
        const { back, session } = await signIn(sent)
        assert.equal(back.status, 401, why)
        assert.match((await back.json()).message, refused, why)
        assert.equal(session, undefined, why)
      }
    })

    it('lets no flood of sign-ins push out one in flight, or lock out the next one', async () => {
      const pending = await startSignIn()
      // More than the 1000 sign-ins the server once kept, while alice is at the issuer.
      // In batches: all 1100 at once outran the listen backlog (511) on a loaded
      // device, and the kernel reset the ones it couldn't queue (#1340).
      for (let sent = 0; sent < 1100; sent += 100) {
        await Promise.all(Array.from({ length: 100 }, () => fetch(`${oidcBase}/ui/login`, { redirect: 'manual' })))
      }
      assert.equal((await finishSignIn(pending)).back.status, 302)
      assert.equal((await signIn()).back.status, 302)
    })

    it('signs in from two tabs of one browser at once, each back to its own page', async () => {
      const first = await startSignIn('/crews/webshop/builders')
      const second = await startSignIn('/problems')
      assert.notEqual(first.cookie.split('=')[0], second.cookie.split('=')[0], 'each sign-in has its own cookie')
      // The browser sends both cookies to each callback; the second tab answers first.
      const both = `${first.cookie}; ${second.cookie}`
      const two = await finishSignIn({ ...second, cookie: both })
      const one = await finishSignIn({ ...first, cookie: both })
      assert.deepEqual([two.back.status, two.back.headers.get('location')], [302, '/problems'])
      assert.deepEqual([one.back.status, one.back.headers.get('location')], [302, '/crews/webshop/builders'])
      // Each callback clears only its own login cookie.
      assert.ok(
        two.back.headers
          .getSetCookie()
          .includes(`${second.cookie.split('=')[0]}=; Path=/; Max-Age=0; HttpOnly; Secure; SameSite=Lax`),
      )
      assert.ok(!two.back.headers.getSetCookie().some((c) => c.startsWith(first.cookie.split('=')[0])))
    })

    it("keeps the issuer's error to one quoted log line", async () => {
      const start = await fetch(`${oidcBase}/ui/login`, { redirect: 'manual' })
      const state = new URL(start.headers.get('location')).searchParams.get('state')
      const res = await fetch(`${oidcBase}/ui/callback?state=${state}&error=x%0aSigned%20in`, {
        redirect: 'manual',
        headers: { cookie: start.headers.getSetCookie()[0].split(';')[0] },
      })
      assert.equal(res.status, 401)
      assert.match((await res.json()).message, /answered "x\\nSigned in"/)
    })

    it("keeps a browser's newest five sign-ins in flight, clearing its own oldest and any it cannot use", async () => {
      // A browser's cookie jar: each answer's Set-Cookie sets or clears a cookie.
      const jar = new Map([['__Host-c4ui_login_junk', 'not-sealed']])
      const send = () => [...jar].map(([name, value]) => `${name}=${value}`).join('; ')
      const started = []
      for (let i = 0; i < 7; i++) {
        const res = await fetch(`${oidcBase}/ui/login`, { redirect: 'manual', headers: { cookie: send() } })
        for (const set of res.headers.getSetCookie()) {
          const [, name, value] = set.match(/^([^=]+)=([^;]*);/)
          if (/Max-Age=0;/.test(set)) jar.delete(name)
          else jar.set(name, value)
        }
        started.push({ q: new URL(res.headers.get('location')).searchParams })
      }
      assert.equal(jar.size, 5)
      assert.ok(!jar.has('__Host-c4ui_login_junk'))
      for (const [i, pending] of started.entries()) {
        const { back } = await finishSignIn({ ...pending, cookie: send() })
        assert.equal(back.status, i < 2 ? 401 : 302, `sign-in ${i}`)
      }
    })

    it("keeps a browser's login cookies a few kilobytes, whatever path it is sent back to", async () => {
      // A page elsewhere can send the browser to /ui/login five times with the longest path taken.
      let total = 0
      for (let i = 0; i < 5; i++) {
        const { cookie } = await startSignIn(`/${'x'.repeat(510)}`)
        total += cookie.length + 2
      }
      assert.ok(total < 6 * 1024, `${total} bytes`)
    })

    it('refuses a callback the browser did not start, one with a changed or swapped cookie, or one used twice', async () => {
      const { q, cookie } = await startSignIn()
      const other = await startSignIn()
      const [name, value] = cookie.split('=')
      const flipped = `${value[0] === 'A' ? 'B' : 'A'}${value.slice(1)}`
      for (const [why, sent] of [
        ['no cookie', undefined],
        ['changed', `${name}=${flipped}`],
        ["another sign-in's, under this name", `${name}=${other.cookie.split('=')[1]}`],
        ["another sign-in's", other.cookie],
      ]) {
        const res = await fetch(`${oidcBase}/ui/callback?code=x&state=${q.get('state')}`, {
          redirect: 'manual',
          headers: sent ? { cookie: sent } : {},
        })
        assert.equal(res.status, 401, why)
        assert.match((await res.json()).message, /did not start this sign-in/, why)
      }
      // Replayed with its cookie, a callback finds its code spent at the issuer.
      const pending = await startSignIn()
      const { back, url } = await finishSignIn(pending)
      assert.equal(back.status, 302)
      const again = await fetch(url, { redirect: 'manual', headers: { cookie: pending.cookie } })
      assert.equal(again.status, 401)
      assert.match((await again.json()).message, /token exchange failed.*invalid_grant/)
    })

    it('signs out: the session ends, and the next write is refused', async () => {
      const { cookie } = await signIn()
      assert.equal((await fetch(`${oidcBase}/ui/logout`, { headers: { cookie } })).status, 405)
      const cross = await fetch(`${oidcBase}/ui/logout`, {
        method: 'POST',
        headers: { cookie, origin: 'https://evil.example' },
      })
      assert.equal(cross.status, 403)
      const out = await fetch(`${oidcBase}/ui/logout`, { method: 'POST', headers: { cookie } })
      assert.equal(out.status, 200)
      assert.match(out.headers.getSetCookie()[0], /^__Host-c4ui_session=; Path=\/; Max-Age=0;/)
      assert.equal((await (await fetch(`${oidcBase}/ui/session`, { headers: { cookie } })).json()).user, null)
      const res = await fetch(`${oidcBase}${api}/crews/builders`, {
        method: 'PATCH',
        headers: { cookie, 'content-type': 'application/json-patch+json' },
        body: JSON.stringify(pause),
      })
      assert.equal(res.status, 401)
    })

    it('without the OIDC settings, signs nobody in and refuses every write', async () => {
      assert.equal((await fetch(`${bareBase}/ui/login`, { redirect: 'manual' })).status, 503)
      seen.length = 0
      const res = await fetch(`${bareBase}${api}/problems`, {
        method: 'POST',
        headers: { 'content-type': 'application/json' },
        body: JSON.stringify({ apiVersion: 'factory.thopus.io/v1beta1', kind: 'Problem', spec: {} }),
      })
      assert.equal(res.status, 401)
      assert.equal(seen.length, 0)
    })
  })

  it('never acts as a system: user or group, whatever the prefixes', () => {
    const config = { usernameClaim: 'sub', usernamePrefix: '', groupsClaim: 'groups', groupsPrefix: '' }
    assert.throws(() => identity({ sub: 'system:admin' }, config), /never acts as system:admin/)
    assert.deepEqual(identity({ sub: 'alice', groups: ['system:masters', 'devs'] }, config), {
      user: 'alice',
      groups: ['devs'],
    })
  })

  it('refuses an unknown UI_ACTIONS', () => {
    assert.throws(() => actionsFromEnv({ UI_ACTIONS: 'everyone' }), /UI_ACTIONS is everyone/)
    assert.equal(actionsFromEnv({}), false)
    assert.equal(actionsFromEnv({ UI_ACTIONS: 'service-account' }), 'service-account')
  })

  it('refuses API paths outside factory.thopus.io, including through .. and escapes', async () => {
    seen.length = 0
    for (const p of [
      '/k8s/api/v1/namespaces/webshop/secrets',
      '/k8s/apis/factory.thopus.io/../../api/v1/secrets',
      '/k8s/apis/factory.thopus.io/%2e%2e/%2e%2e/api/v1/secrets',
      '/k8s/apis/factory.thopus.io/v1beta1/..%2f..%2f..%2fapi%2fv1%2fsecrets',
      '/k8s/version',
    ]) {
      const res = await fetch(`${base}${p}`)
      assert.notEqual(res.status, 200, p)
    }
    assert.equal(seen.length, 0)
  })

  it('streams a watch without waiting for it to end', async () => {
    const res = await fetch(
      `${base}/k8s/apis/factory.thopus.io/v1beta1/namespaces/webshop/units?watch=1&resourceVersion=1`,
    )
    assert.equal(res.status, 200)
    const reader = res.body.getReader()
    const decoder = new TextDecoder()
    const first = await reader.read()
    assert.match(decoder.decode(first.value), /"type":"ADDED"/)

    // The upstream is still open; a later event arrives on its own.
    watches.at(-1).write('{"type":"MODIFIED","object":{"metadata":{"name":"a","resourceVersion":"3"}}}\n')
    const second = await reader.read()
    assert.match(decoder.decode(second.value), /"type":"MODIFIED"/)
    await reader.cancel()
  })

  it('multiplexes several watches over one GET /k8s-watch', async () => {
    seen.length = 0
    watches.length = 0
    const q = new URLSearchParams()
    q.append('w', '/apis/factory.thopus.io/v1beta1/namespaces/webshop/units')
    q.append('rv', '7')
    q.append('w', '/apis/factory.thopus.io/v1beta1/namespaces/webshop/sessions')
    q.append('rv', 'old')
    q.set('timeoutSeconds', '300')
    const res = await fetch(`${base}/k8s-watch?${q}`, {
      headers: { cookie: 'x=1', authorization: `Bearer ${browserToken}` },
    })
    assert.equal(res.status, 200)
    assert.match(res.headers.get('content-type'), /ndjson/)
    const reader = res.body.getReader()
    const decoder = new TextDecoder()
    let text = ''
    const lines = () =>
      text
        .split('\n')
        .filter(Boolean)
        .map((l) => JSON.parse(l))
    while (lines().length < 2) text += decoder.decode((await reader.read()).value, { stream: true })

    // The first watch streams its event; the second ends at once with 410.
    assert.deepEqual(
      lines().sort((a, b) => a.i - b.i),
      [
        { i: 0, event: { type: 'ADDED', object: { metadata: { name: 'a', resourceVersion: '2' } } } },
        {
          i: 1,
          end: true,
          code: 410,
          status: { kind: 'Status', code: 410, reason: 'Expired', message: 'too old resource version' },
        },
      ],
    )
    const upstreamWatch = seen.find((r) => r.url.includes('units'))
    assert.match(upstreamWatch.url, /watch=1&resourceVersion=7&allowWatchBookmarks=true&timeoutSeconds=300/)
    assert.equal(upstreamWatch.headers.cookie, undefined)
    assert.equal(upstreamWatch.headers.authorization, undefined)

    // When the API ends the last open watch, the response ends too.
    watches.at(-1).end()
    for (;;) {
      const { value, done } = await reader.read()
      if (done) break
      text += decoder.decode(value, { stream: true })
    }
    assert.deepEqual(lines().at(-1), { i: 0, end: true, code: 200 })
  })

  it('refuses /k8s-watch for other methods, other API groups and malformed requests', async () => {
    seen.length = 0
    const ok = '/apis/factory.thopus.io/v1beta1/projects'
    const cases = [
      ['POST', `w=${ok}&rv=1`, 405],
      ['GET', `w=/api/v1/secrets&rv=1`, 403],
      ['GET', `w=${encodeURIComponent('/apis/factory.thopus.io/../../api/v1/secrets')}&rv=1`, 403],
      ['GET', `w=${encodeURIComponent('/apis/factory.thopus.io/v1beta1/x?watch=0')}&rv=1`, 403],
      ['GET', `w=${ok}&rv=1&timeoutSeconds=abc`, 403],
      ['GET', `w=${ok}`, 400],
      ['GET', '', 400],
    ]
    for (const [method, query, status] of cases) {
      const res = await fetch(`${base}/k8s-watch?${query}`, { method })
      assert.equal(res.status, status, `${method} ${query}`)
    }
    assert.equal(seen.length, 0)
  })

  it('serves the built files, and nothing outside them', async () => {
    const index = await fetch(`${base}/`)
    assert.equal(index.status, 200)
    assert.match(index.headers.get('content-type'), /text\/html/)
    assert.equal(index.headers.get('cache-control'), 'no-cache')

    const asset = await fetch(`${base}/assets/app-123.js`)
    assert.equal(asset.status, 200)
    assert.match(asset.headers.get('cache-control'), /immutable/)

    const traversal = await fetch(`${base}/%2e%2e/c4ui-secret.txt`)
    assert.equal(traversal.status, 404)
    const missing = await fetch(`${base}/nope.js`)
    assert.equal(missing.status, 404)
  })

  // The Session client a scaffolded devcontainer downloads, from the UI's own
  // address so a private repository needs no GitHub login (#1151).
  it('serves the Session client for each architecture under /downloads, and nothing else', async () => {
    for (const arch of ['amd64', 'arm64']) {
      const res = await fetch(`${base}/downloads/thopus-session-linux-${arch}`)
      assert.equal(res.status, 200, arch)
      assert.equal(await res.text(), `ELF ${arch}`)
      assert.equal(res.headers.get('content-type'), 'application/octet-stream')
      assert.match(res.headers.get('content-disposition'), new RegExp(`thopus-session-linux-${arch}`))
    }
    const head = await fetch(`${base}/downloads/thopus-session-linux-amd64`, { method: 'HEAD' })
    assert.equal(head.status, 200)
    assert.equal(head.headers.get('content-length'), String('ELF amd64'.length))
    // The checksums the feature verifies the binary against, from the same
    // directory (#1175): as text, so a browser shows them.
    const sums = await fetch(`${base}/downloads/SHA256SUMS`)
    assert.equal(sums.status, 200)
    assert.equal(await sums.text(), SUMS)
    assert.equal(sums.headers.get('content-type'), 'text/plain; charset=utf-8')
    // Any address that reaches the UI serves it: the Host check is for the API.
    const byService = await request(
      base,
      'GET',
      '/downloads/thopus-session-linux-arm64',
      'thopus-ui.thopus-system.svc:8080',
    )
    assert.equal(byService.status, 200)
    assert.equal(byService.text, 'ELF arm64')

    for (const p of [
      '/downloads/notes.txt',
      '/downloads/thopus-session-linux-386',
      '/downloads/',
      '/downloads/thopus-session-linux-amd64/',
    ]) {
      const res = await fetch(`${base}${p}`)
      assert.equal(res.status, 404, p)
    }
    const post = await fetch(`${base}/downloads/thopus-session-linux-amd64`, { method: 'POST' })
    assert.equal(post.status, 405)
  })

  describe('the Host it answers (DNS rebinding)', () => {
    const projects = '/k8s/apis/factory.thopus.io/v1beta1/namespaces/webshop/projects'
    const problems = '/k8s/apis/factory.thopus.io/v1beta1/namespaces/webshop/problems'
    const problem = {
      apiVersion: 'factory.thopus.io/v1beta1',
      kind: 'Problem',
      metadata: { name: 'lens' },
      spec: { idea: 'A camera app that reads labels aloud' },
    }
    let named
    let namedBase

    before(async () => {
      named = createServer({
        distDir: dist,
        upstream: resolveUpstream({ K8S_API: `http://127.0.0.1:${upstream.address().port}` }),
        log: () => {},
        allowedHosts: allowedHostsFromEnv({ UI_ALLOWED_HOSTS: ' Factory.Example.com , ,ui.internal' }),
      })
      namedBase = await listen(named)
    })

    after(() => close(named))

    for (const host of ['evil.example', 'evil.example:8080', '127.0.0.1.evil.example', 'localhost.']) {
      it(`refuses reads, writes and files for Host ${host}`, async () => {
        seen.length = 0
        for (const [method, p, body] of [
          ['GET', projects],
          ['GET', '/k8s-watch?w=x'],
          ['GET', '/factory/health'],
          ['GET', '/'],
          ['POST', problems, problem],
        ]) {
          const res = await request(base, method, p, host, body)
          assert.equal(res.status, 421, `${method} ${p}`)
          assert.doesNotMatch(res.text, /thopus|ProjectList/)
        }
        assert.deepEqual(seen, [])
      })
    }

    it('refuses a name it is not configured for, even beside configured ones', async () => {
      const res = await request(namedBase, 'GET', projects, 'evil.example')
      assert.equal(res.status, 421)
    })

    it('answers /healthz for any Host, for the kubelet', async () => {
      const res = await request(base, 'GET', '/healthz', '10.244.0.7:8080')
      assert.equal(res.status, 200)
    })

    for (const host of ['localhost:8080', 'LOCALHOST', '127.0.0.1:8080', '[::1]:8080', '[::1]']) {
      it(`answers Host ${host}`, async () => {
        const res = await request(base, 'GET', projects, host)
        assert.equal(res.status, 200)
        assert.match(res.text, /ProjectList/)
      })
    }

    for (const host of ['factory.example.com', 'ui.internal:443', 'localhost:8080']) {
      it(`answers a configured or local Host ${host}, for reads and writes`, async () => {
        assert.equal((await request(namedBase, 'GET', projects, host)).status, 200)
        assert.equal((await request(namedBase, 'POST', problems, host, problem)).status, 201)
      })
    }
  })

  it('answers 502 with a Status when the API is unreachable', async () => {
    const dead = createServer({
      distDir: dist,
      upstream: resolveUpstream({ K8S_API: 'http://127.0.0.1:1' }),
      log: () => {},
    })
    const deadBase = await listen(dead)
    try {
      const res = await fetch(`${deadBase}/k8s/apis/factory.thopus.io/v1beta1/projects`)
      assert.equal(res.status, 502)
      assert.equal((await res.json()).kind, 'Status')
    } finally {
      await close(dead)
    }
  })
})

describe('resolveUpstream', () => {
  it('prefers K8S_API', () => {
    const up = resolveUpstream({ K8S_API: 'http://127.0.0.1:8001' }, '/nonexistent')
    assert.equal(up.url.href, 'http://127.0.0.1:8001/')
    assert.equal(up.token(), undefined)
  })

  it('uses the ServiceAccount inside a Pod', async () => {
    const dir = await mkdtemp(path.join(tmpdir(), 'c4ui-sa-'))
    try {
      const token = randomBytes(18).toString('base64url')
      await writeFile(path.join(dir, 'token'), `${token}\n`)
      await writeFile(path.join(dir, 'ca.crt'), 'not really a cert')
      const up = resolveUpstream({ KUBERNETES_SERVICE_HOST: '10.96.0.1', KUBERNETES_SERVICE_PORT: '443' }, dir)
      assert.equal(up.url.href, 'https://10.96.0.1/')
      assert.equal(up.mode, 'in-cluster')
      assert.equal(up.token(), token)
      assert.ok(up.ca)
    } finally {
      await rm(dir, { recursive: true, force: true })
    }
  })

  it('falls back to a local kubectl proxy', () => {
    const up = resolveUpstream({}, '/nonexistent')
    assert.equal(up.url.href, 'http://127.0.0.1:8001/')
  })
})

// #272: two first answers to the same list of a request source, landing
// together, against the fake API, which runs JSON patch tests as the API
// server does. Each request's read of the Problem is held until both have read
// it, so both work from the same Problem; the second write is refused, and the
// first answer stays.
describe('two first answers to a request source landing together (#272)', () => {
  const NS = 'webshop'
  let api
  let gate
  let ui
  let uiBase
  // Whether the gate pairs the reads of the Problem.
  let pairing = true

  before(async () => {
    api = fakeApi(NS)
    const apiUrl = await listenFake(api.server)
    api.add('problems', {
      apiVersion: 'factory.thopus.io/v1beta1',
      kind: 'Problem',
      metadata: { name: 'feedback' },
      spec: {
        idea: 'x',
        requestSources: [
          {
            name: 'product',
            linear: { team: 'ENG', label: 'R&D' },
            credentialsSecretRef: { name: 'product-linear' },
          },
        ],
      },
    })
    // Holds each GET of the Problem until two are waiting, then lets both through.
    const held = []
    gate = http.createServer((req, res) => {
      const pass = () => {
        const up = http.request(`${apiUrl}${req.url}`, { method: req.method, headers: req.headers }, (r) => {
          res.writeHead(r.statusCode ?? 502, r.headers)
          r.pipe(res)
        })
        req.pipe(up)
      }
      if (!pairing || req.method !== 'GET' || !req.url.endsWith('/problems/feedback')) return pass()
      held.push(pass)
      if (held.length === 2) for (const go of held.splice(0)) go()
    })
    const gateUrl = await listenFake(gate)
    ui = createServer({
      distDir: tmpdir(),
      upstream: resolveUpstream({ K8S_API: gateUrl }),
      log: () => {},
      actions: 'service-account',
    })
    uiBase = await listen(ui)
  })

  after(async () => {
    for (const s of [ui, gate, api.server]) {
      s.closeAllConnections?.()
      await new Promise((r) => s.close(r))
    }
  })

  const entry = {
    name: 'product',
    linear: { team: 'ENG', label: 'R&D' },
    credentialsSecretRef: { name: 'product-linear' },
  }
  const answer = (numbers) =>
    fetch(`${uiBase}/k8s/apis/factory.thopus.io/v1beta1/namespaces/${NS}/problems/feedback`, {
      method: 'PATCH',
      headers: { 'content-type': 'application/json-patch+json' },
      body: JSON.stringify([
        { op: 'test', path: '/spec/requestSources/0', value: entry },
        { op: 'add', path: '/spec/requestSources/0/accepted', value: numbers },
      ]),
    })

  it('refuses the second, so the first is not replaced', async () => {
    const [one, two] = await Promise.all([answer([412]), answer([418])])
    const statuses = [one.status, two.status].sort()
    assert.deepEqual(statuses, [200, 422])
    const refused = await (one.status === 422 ? one : two).json()
    assert.equal(refused.message, 'the server rejected our request due to an error in our request')
    const won = one.status === 200 ? [412] : [418]
    assert.deepEqual(api.get('problems', 'feedback').spec.requestSources[0].accepted, won)
    assert.equal(api.get('problems', 'feedback').metadata.generation, 2)
  })

  it('takes the next answer, worked out from the Problem as it is now', async () => {
    pairing = false
    const stored = api.get('problems', 'feedback').spec.requestSources[0]
    const res = await fetch(`${uiBase}/k8s/apis/factory.thopus.io/v1beta1/namespaces/${NS}/problems/feedback`, {
      method: 'PATCH',
      headers: { 'content-type': 'application/json-patch+json' },
      body: JSON.stringify([
        { op: 'test', path: '/spec/requestSources/0', value: stored },
        { op: 'add', path: '/spec/requestSources/0/declined', value: [500] },
      ]),
    })
    assert.equal(res.status, 200)
    assert.deepEqual(api.get('problems', 'feedback').spec.requestSources[0].declined, [500])
  })
})
