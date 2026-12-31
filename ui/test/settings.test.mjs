// The writes of Settings (#940, settings.mjs): one of each kind connected against a fake API that
// keeps the policies, in the order that leaves nothing half made; every other path, verb and field
// refused before the API; and a token in no answer, no log line and no error. Tokens are made at run time.

import assert from 'node:assert/strict'
import { generateKeyPairSync, randomBytes } from 'node:crypto'
import { after, before, beforeEach, describe, it } from 'node:test'
import { createServer, resolveUpstream } from '../server.mjs'
import { originOf, SECRET_NOTE_PREFIX } from '../settings.mjs'
import { SECRET } from '../account.mjs'
import { fakeApi, listen } from './fakeApi.mjs'

const NS = 'webshop'
const ME = 'thopus:owner'
const made = () => randomBytes(18).toString('base64url')
const api1 = '/apis/factory.thopus.io/v1beta1'

const FAKE_KEY = generateKeyPairSync('rsa', {
  modulusLength: 2048,
  privateKeyEncoding: { type: 'pkcs8', format: 'pem' },
  publicKeyEncoding: { type: 'spki', format: 'pem' },
}).privateKey

/** A body that connects one of each kind, its token new. */
const GITLAB = () => ({
  name: 'gitlab',
  provider: 'gitlab',
  url: 'https://Git.Example.com/',
  owner: 'shop',
  credential: { username: 'thopus-bot', token: made() },
})
const GITHUB = () => ({
  name: 'github',
  provider: 'github',
  owner: 'shop',
  credential: { username: 'ada', token: made(), appId: '12345', privateKey: FAKE_KEY },
})
const RELEASES = () => ({
  name: 'releases',
  at: { github: { repository: 'shop/releases' } },
  tier: 'production',
  approval: 'Required',
  credential: { token: made(), packagesToken: made() },
})
const AWS = () => ({
  name: 'aws',
  at: { cloudFormation: { region: 'eu-west-1', account: '123456789012' } },
  parameters: { DomainName: 'shop.example.com' },
  credential: { accessKeyId: made(), secretAccessKey: made() },
})
const SLACK = () => ({
  host: 'slack',
  aliasPrefix: 'shop',
  me: 'U012AB3CD',
  credential: { botToken: made(), appToken: made() },
})
const MATRIX = () => ({
  host: 'matrix',
  homeserver: 'https://matrix.example.com:8448',
  credential: { accessToken: made() },
})

describe('originOf', () => {
  it('names an address as the policy does', () => {
    for (const [address, origin] of [
      ['https://github.com', 'https.443.github.com'],
      ['http://gitea.local', 'http.80.gitea.local'],
      ['https://git.example.com:8443/gitlab', 'https.8443.git.example.com'],
      ['http://10.0.0.5:3000', 'http.3000.10.0.0.5'],
    ])
      assert.equal(originOf(address), origin)
  })
})

describe('the writes of Settings (#940)', () => {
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
      body: JSON.stringify({ code, password: made() }),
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
    for (const plural of ['gitproviders', 'deploytargets', 'chats'])
      for (const name of ['gitlab', 'github', 'releases', 'aws', 'argo', 'chat'])
        if (api.get(plural, name)) api.remove(plural, name)
    for (const key of api.secrets.keys()) if (key.startsWith(`${NS}/`)) api.secrets.delete(key)
    api.add('projects', { kind: 'Project', metadata: { name: NS, namespace: NS }, spec: {} })
    api.writes.length = 0
    logs.length = 0
  })

  const send = async (method, path, body, headers = {}) => {
    const res = await fetch(`${base}/ui/settings${path}`, {
      method,
      headers: { 'content-type': 'application/json', 'x-thopus-session': session, ...headers },
      body: body === undefined ? undefined : typeof body === 'string' ? body : JSON.stringify(body),
    })
    const text = await res.text()
    return { status: res.status, text, body: text ? JSON.parse(text) : undefined }
  }
  const post = (path, body, headers) => send('POST', `/${NS}/${path}`, body, headers)
  const made1 = () => [...api.secrets].filter(([key]) => key.startsWith(`${NS}/`)).map(([, s]) => s)
  const notes = () => Object.values(api.get('projects', NS).metadata.annotations ?? {})
  /** No value of the credential, as sent or in base64, is in what the person or the log is told. */
  const nowhere = (credential, ...texts) => {
    for (const [key, value] of Object.entries(credential)) {
      if (key === 'username' || key === 'appId') continue
      for (const text of [...texts, ...logs])
        for (const form of [value, JSON.stringify(value).slice(1, -1), Buffer.from(value).toString('base64')])
          assert.ok(!text.includes(form), `${key} is in ${text}`)
    }
  }

  for (const [what, path, plural, name, make, origin, keys] of [
    ['a GitLab', 'git-hosts', 'gitproviders', 'gitlab', GITLAB, 'https.443.git.example.com', 'token,username'],
    [
      'GitHub with its App',
      'git-hosts',
      'gitproviders',
      'github',
      GITHUB,
      'https.443.github.com',
      'appId,privateKey,token,username',
    ],
    [
      'a GitHub environment',
      'environments',
      'deploytargets',
      'releases',
      RELEASES,
      'https.443.github.com',
      'packagesToken,token',
    ],
    [
      'an AWS environment',
      'environments',
      'deploytargets',
      'aws',
      AWS,
      'https.443.amazonaws.com',
      'accessKeyId,secretAccessKey',
    ],
    ['a Slack', 'chats', 'chats', 'chat', SLACK, 'https.443.slack.com', 'appToken,botToken'],
    ['a Matrix', 'chats', 'chats', 'chat', MATRIX, 'https.8448.matrix.example.com', 'accessToken,homeserver'],
  ])
    it(`connects ${what}: the note on the project, then the token, then the entry, each as the person`, async () => {
      const body = make()
      const got = await post(path, body)
      assert.equal(got.status, 201, got.text)
      assert.deepEqual(got.body, { name })
      const list = `${api1}/namespaces/${NS}/${plural}`
      assert.deepEqual(
        api.writes.map((w) => [w.method, w.path, Boolean(w.dryRun), w.as]),
        [
          ['POST', list, true, ME],
          ['PATCH', `${api1}/namespaces/${NS}/projects/${NS}`, false, ME],
          ['POST', `/api/v1/namespaces/${NS}/secrets`, false, ME],
          ['POST', list, false, ME],
        ],
      )
      const [secret] = made1()
      assert.match(secret.metadata.name, /^ui-[a-z0-9]{8,40}[.]/)
      assert.equal(secret.metadata.name.slice(secret.metadata.name.indexOf('.') + 1), origin)
      assert.equal(Object.keys(secret.data).sort().join(), keys)
      for (const [key, value] of Object.entries(secret.data))
        assert.equal(Buffer.from(value, 'base64').toString().trim(), (body.credential[key] ?? body[key]).trim())
      assert.equal(api.get(plural, name).spec.credentialsSecretRef.name, secret.metadata.name)
      const annotations = api.get('projects', NS).metadata.annotations
      assert.equal(annotations[`${SECRET_NOTE_PREFIX}${secret.metadata.name.split('.')[0]}`], secret.metadata.name)
      nowhere(body.credential, got.text, JSON.stringify(api.get(plural, name)), JSON.stringify(annotations))
      assert.equal(logs.length, 1)
    })

  it('writes what the person chose, and nothing else', async () => {
    await post('git-hosts', GITLAB())
    await post('chats', SLACK())
    const { credentialsSecretRef: a, ...host } = api.get('gitproviders', 'gitlab').spec
    assert.deepEqual(host, { provider: 'gitlab', url: 'https://git.example.com', owner: 'shop' })
    const { credentialsSecretRef: b, ...chat } = api.get('chats', 'chat').spec
    assert.deepEqual(chat, {
      host: 'slack',
      aliasPrefix: 'shop',
      slack: { people: [{ slackID: 'U012AB3CD', user: ME }] },
    })
    assert.notEqual(a.name, b.name)
  })

  it('says in a Matrix token which server it is for, so that thopus uses it nowhere else (#1027)', async () => {
    const saidFor = () => made1().map((s) => s.data.homeserver && Buffer.from(s.data.homeserver, 'base64').toString())
    const body = MATRIX()
    // Only the server says it: the token of a request has no such part.
    const tried = await post('chats', { ...body, credential: { ...body.credential, homeserver: 'https://b.example' } })
    assert.equal(tried.status, 400)
    assert.equal(made1().length, 0)

    assert.equal((await post('chats', body)).status, 201)
    assert.deepEqual(saidFor(), [body.homeserver])
    const seen = { host: 'matrix', homeserver: body.homeserver }
    const got = await post('chats/chat/token', { seen, credential: { accessToken: made() } })
    assert.equal(got.status, 200, got.text)
    assert.deepEqual(saidFor(), [body.homeserver, body.homeserver])
  })

  it('names no server in the token of a chat on the server of the install, which this page doesn’t know', async () => {
    const body = MATRIX()
    delete body.homeserver
    assert.equal((await post('chats', body)).status, 201)
    assert.deepEqual(Object.keys(made1()[0].data), ['accessToken'])
  })

  it('stores no token for an entry the cluster refuses', async () => {
    assert.equal((await post('git-hosts', GITLAB())).status, 201)
    api.writes.length = 0
    const body = GITLAB()
    const got = await post('git-hosts', body)
    assert.equal(got.status, 409)
    assert.deepEqual(got.body.details, { step: 'check' })
    assert.equal(api.writes.length, 1)
    assert.equal(made1().length, 1)
    nowhere(body.credential, got.text)
  })

  for (const [step, when, secrets, noted] of [
    ['note', (w) => w.path.endsWith(`/projects/${NS}`), 0, 0],
    ['token', (w) => w.path.endsWith('/secrets'), 0, 1],
    ['entry', (w) => w.path.endsWith('/gitproviders') && !w.dryRun, 1, 1],
  ])
    it(`cut short at the ${step}, leaves the entry unmade, and a second try works`, async () => {
      const body = GITLAB()
      api.refuseWrite(
        when,
        `no: "data": {"token": "${Buffer.from(body.credential.token).toString('base64')}"} ${body.credential.token}`,
      )
      const got = await post('git-hosts', body)
      assert.equal(got.status, 403)
      assert.deepEqual(got.body.details, { step })
      assert.equal(api.get('gitproviders', 'gitlab'), undefined)
      assert.equal(made1().length, secrets)
      assert.equal(notes().length, noted)
      for (const s of made1()) assert.ok(notes().includes(s.metadata.name), 'the operator finds it by the note')
      nowhere(body.credential, got.text)

      const again = await post('git-hosts', { ...body, credential: { username: 'thopus-bot', token: made() } })
      assert.equal(again.status, 201, again.text)
      const name = api.get('gitproviders', 'gitlab').spec.credentialsSecretRef.name
      assert.ok(notes().includes(name))
      assert.equal(made1().length, secrets + 1)
    })

  it('replaces a token for the address the person saw, and for no other', async () => {
    await post('git-hosts', GITLAB())
    const old = api.get('gitproviders', 'gitlab').spec
    const credential = { username: 'thopus-bot', token: made() }
    const seen = { provider: 'gitlab', url: 'https://git.example.com', owner: 'shop' }
    const got = await post('git-hosts/gitlab/token', { seen, credential })
    assert.equal(got.status, 200, got.text)
    const now = api.get('gitproviders', 'gitlab').spec
    assert.notEqual(now.credentialsSecretRef.name, old.credentialsSecretRef.name)
    assert.deepEqual({ ...now, credentialsSecretRef: 0 }, { ...old, credentialsSecretRef: 0 })
    nowhere(credential, got.text)

    api.writes.length = 0
    for (const old of [{ url: 'https://old.example.com' }, { owner: 'old' }]) {
      const other = await post('git-hosts/gitlab/token', { seen: { ...seen, ...old }, credential })
      assert.equal(other.status, 409)
      assert.match(other.body.message, /address changed/)
    }
    assert.equal(api.writes.length, 0)
  })

  it('takes a new address only with its token, both in one write', async () => {
    await post('git-hosts', GITLAB())
    const old = api.get('gitproviders', 'gitlab').spec
    const to = { url: 'https://git.other.example', owner: 'shop' }
    api.writes.length = 0
    for (const credential of [undefined, {}, { username: 'thopus-bot' }]) {
      const got = await post('git-hosts/gitlab/address', { to, credential })
      assert.equal(got.status, 422, got.text)
    }
    assert.equal(api.writes.length, 0)
    const got = await post('git-hosts/gitlab/address', { to, credential: { username: 'thopus-bot', token: made() } })
    assert.equal(got.status, 200, got.text)
    const now = api.get('gitproviders', 'gitlab').spec
    assert.equal(now.url, to.url)
    assert.match(now.credentialsSecretRef.name, /[.]https[.]443[.]git[.]other[.]example$/)
    assert.notEqual(now.credentialsSecretRef.name, old.credentialsSecretRef.name)
    assert.deepEqual(Object.keys(api.writes.at(-1).body.spec).sort(), ['credentialsSecretRef', 'owner', 'url'])
  })

  it('moves an environment to a new address, and back to the host’s own', async () => {
    await post('environments', { ...RELEASES(), at: { github: { url: 'https://ghe.example.com', repository: 'a/b' } } })
    let got = await post('environments/releases/address', {
      to: { github: { repository: 'a/b' } },
      credential: { token: made() },
    })
    assert.equal(got.status, 200, got.text)
    assert.deepEqual(api.get('deploytargets', 'releases').spec.github, { repository: 'a/b' })
    got = await post('environments/releases/address', {
      to: { gitlab: { project: 'a/b' } },
      credential: { token: made() },
    })
    assert.equal(got.status, 422)
  })

  it('moves no chat, and no Git host whose CI or packages have tokens of their own', async () => {
    await post('chats', MATRIX())
    await post('git-hosts', GITLAB())
    const host = api.get('gitproviders', 'gitlab')
    api.modify('gitproviders', { ...host, spec: { ...host.spec, packages: { npm: { scope: '@shop' } } } })
    api.writes.length = 0
    let got = await post('chats/chat/address', { to: {}, credential: { accessToken: made() } })
    assert.equal(got.status, 404)
    const credential = { username: 'thopus-bot', token: made() }
    got = await post('git-hosts/gitlab/address', {
      to: { url: 'https://git.other.example', owner: 'shop' },
      credential,
    })
    assert.equal(got.status, 403)
    assert.equal(api.writes.length, 0)
    // Its token can still be replaced where it is.
    const seen = { provider: 'gitlab', url: 'https://git.example.com', owner: 'shop' }
    got = await post('git-hosts/gitlab/token', { seen, credential })
    assert.equal(got.status, 200, got.text)
  })

  it('changes who approves, what for and the parameters without a token', async () => {
    await post('environments', { ...AWS(), parameters: { DomainName: 'a.example', AlertEmail: 'a@b.example' } })
    api.writes.length = 0
    const change = { tier: 'production', approval: 'None', parameters: { DomainName: 'b.example' } }
    assert.equal((await send('PATCH', `/${NS}/environments/aws`, change)).status, 200)
    const { spec } = api.get('deploytargets', 'aws')
    assert.deepEqual([spec.tier, spec.approval, spec.parameters], ['production', 'None', { DomainName: 'b.example' }])
    assert.equal(api.writes.length, 1)
    assert.equal((await send('PATCH', `/${NS}/environments/aws`, { approval: 'Default' })).status, 200)
    assert.equal(api.get('deploytargets', 'aws').spec.approval, undefined)
    await post('chats', SLACK())
    assert.equal((await send('PATCH', `/${NS}/chats/chat`, { digestMinutes: 0 })).status, 200)
    assert.equal(api.get('chats', 'chat').spec.digestMinutes, 0)
  })

  it('adds the person alone to a chat, and takes them out again; everyone else stays', async () => {
    await post('chats', { ...SLACK(), me: undefined })
    const chat = api.get('chats', 'chat')
    const other = { slackID: 'U0OTHER', user: 'oidc:bo', groups: ['oidc:devs'] }
    api.modify('chats', { ...chat, spec: { ...chat.spec, slack: { people: [other] } } })
    assert.equal((await post('chats/chat/me', { id: 'U0ME' })).status, 200)
    assert.deepEqual(api.get('chats', 'chat').spec.slack.people, [other, { slackID: 'U0ME', user: ME }])
    assert.equal((await post('chats/chat/me', { id: 'U0ME2' })).status, 200)
    assert.deepEqual(api.get('chats', 'chat').spec.slack.people, [other, { slackID: 'U0ME2', user: ME }])
    assert.equal((await post('chats/chat/me', { id: 'U0OTHER' })).status, 409)
    assert.equal((await post('chats/chat/me', { id: 'ada' })).status, 422)
    assert.equal((await post('chats/chat/me', { id: 'U0ME', user: 'oidc:bo' })).status, 400)
    assert.equal((await post('chats/chat/me', {})).status, 200)
    assert.deepEqual(api.get('chats', 'chat').spec.slack.people, [other])
  })

  it('leaves an Argo CD environment alone, and makes no second chat', async () => {
    api.add('deploytargets', {
      kind: 'DeployTarget',
      metadata: { name: 'argo', namespace: NS },
      spec: { argoCD: { destination: { namespace: 'shop' } } },
    })
    const credential = { token: made() }
    for (const got of [
      await send('PATCH', `/${NS}/environments/argo`, { approval: 'None' }),
      await post('environments/argo/token', { seen: {}, credential }),
      await post('environments/argo/address', { to: { github: { repository: 'a/b' } }, credential }),
    ]) {
      assert.equal(got.status, 403, got.text)
      assert.match(got.body.message, /Whoever runs the cluster/)
    }
    assert.equal((await post('chats', SLACK())).status, 201)
    assert.equal((await post('chats', MATRIX())).status, 409)
    assert.equal(made1().length, 1)
  })

  it('refuses every other field before the API, and repeats no value of it', async () => {
    await post('git-hosts', GITLAB())
    await post('environments', AWS())
    api.writes.length = 0
    const cases = []
    for (const field of [
      'ci',
      'packages',
      'credentialsSecretRef',
      'metadata',
      'spec',
      'kind',
      'namespace',
      '__proto__x',
    ])
      cases.push(['git-hosts', { ...GITLAB(), [field]: {} }])
    for (const field of ['argoCD', 'credentialsSecretRef', 'github', 'status'])
      cases.push(['environments', { ...AWS(), [field]: {} }])
    for (const field of ['people', 'slack', 'rooms', 'name', 'space'])
      cases.push(['chats', { ...SLACK(), [field]: {} }])
    cases.push(
      ['environments', { ...AWS(), at: { argoCD: { destination: {} } } }],
      ['environments', { ...AWS(), at: { ...AWS().at, github: { repository: 'a/b' } } }],
      ['environments', { ...RELEASES(), at: { github: { repository: 'a/b', latest: true } } }],
      ['git-hosts', { ...GITLAB(), credential: { ...GITLAB().credential, appId: '1' } }],
      ['chats', { ...MATRIX(), credential: { botToken: made() } }],
      ['git-hosts/gitlab/address', { to: { provider: 'github', owner: 'x' }, credential: {} }],
      ['git-hosts/gitlab/address', { to: { url: 'https://x.example', owner: 'x' }, credential: {}, name: 'x' }],
      ['git-hosts/gitlab/token', { seen: {}, credential: {}, url: 'https://x.example' }],
    )
    for (const [path, body] of cases) {
      const got = await post(path, body)
      assert.ok([400, 422].includes(got.status), `${path} ${JSON.stringify(Object.keys(body))}: ${got.status}`)
      assert.deepEqual(got.body.details, { step: 'form' })
      if (body.credential) nowhere(body.credential, got.text)
    }
    const patch = await send('PATCH', `/${NS}/environments/aws`, { cloudFormation: { region: 'us-east-1' } })
    assert.equal(patch.status, 400)
    assert.equal(api.writes.length, 0)
  })

  it('refuses a value it can’t use before the API', async () => {
    const host = (change) => ['git-hosts', { ...GITLAB(), ...change }]
    const cases = [
      host({ url: undefined }),
      host({ url: 'ftp://git.example.com' }),
      host({ url: `https://ada:${made()}@git.example.com` }),
      host({ url: 'https://git.example.com?x=1' }),
      host({ url: 'https://[::1]:3000' }),
      host({ url: 'https://a_b.example' }),
      host({ owner: 'two words' }),
      host({ name: 'Not A Name' }),
      host({ name: 'a.b' }),
      host({ provider: 'bitbucket' }),
      host({ credential: { username: 'x', token: `${made()}\n${made()}` } }),
      host({ credential: { username: 'x', token: 'x'.repeat(17000) } }),
      ['git-hosts', { ...GITHUB(), credential: { username: 'x', token: made(), appId: '1' } }],
      ['git-hosts', { ...GITHUB(), credential: { username: 'x', token: made(), appId: '1', privateKey: made() } }],
      ['environments', { ...RELEASES(), at: { github: { url: 'http://ghe.example.com', repository: 'a/b' } } }],
      ['environments', { ...RELEASES(), at: { github: { url: 'https://github.com', repository: 'a/b' } } }],
      ['environments', { ...RELEASES(), at: { github: { repository: 'just-a-name' } } }],
      ['environments', { ...AWS(), at: { cloudFormation: { region: 'Ireland' } } }],
      ['environments', { ...AWS(), parameters: { 'a b': 'c' } }],
      ['chats', { ...SLACK(), homeserver: 'https://matrix.example.com' }],
      ['chats', { ...SLACK(), aliasPrefix: 'Shop.' }],
      ['chats', { ...SLACK(), digestMinutes: 1.5 }],
      ['chats', { ...MATRIX(), me: 'ada' }],
    ]
    for (const [path, body] of cases) {
      const got = await post(path, body)
      assert.equal(got.status, 422, `${path} ${got.text}`)
      nowhere(body.credential, got.text)
    }
    assert.equal(api.writes.length, 0)
    assert.equal(logs.length, 0)
  })

  it('serves no other path or verb', async () => {
    await post('git-hosts', GITLAB())
    api.writes.length = 0
    for (const [method, path, code] of [
      ['PUT', '', 405],
      ['GET', `/${NS}`, 405],
      ['POST', `/${NS}/`, 404],
      ['POST', `/${NS}/crews`, 404],
      ['POST', `/${NS}/secrets`, 404],
      ['POST', `/${NS}/constructor`, 404],
      ['POST', `/${NS}/projects/${NS}`, 404],
      ['POST', `/${NS}/git-hosts/gitlab/me`, 404],
      ['POST', `/${NS}/git-hosts/gitlab/token/more`, 404],
      ['PATCH', `/${NS}/git-hosts/gitlab`, 404],
      ['POST', `/${NS}%2Fx/git-hosts`, 404],
      ['POST', `/${NS}/environments/x`, 405],
      ['GET', `/${NS}/git-hosts`, 405],
      ['DELETE', `/${NS}/git-hosts/gitlab/token`, 405],
      ['PUT', `/${NS}/environments/x`, 405],
      ['GET', `/${NS}/git-hosts/gitlab/token`, 405],
    ]) {
      const got = await send(method, path, method === 'GET' ? undefined : {})
      assert.equal(got.status, code, `${method} ${path}`)
    }
    assert.equal((await post('git-hosts', 'x')).status, 400)
    assert.equal((await post('git-hosts', '[]')).status, 400)
    assert.equal((await post('git-hosts', GITLAB(), { 'content-type': 'text/plain' })).status, 415)
    assert.equal((await post('git-hosts', { ...GITLAB(), name: 'x'.repeat(70000) })).status, 413)
    assert.equal(api.writes.length, 0)
    // And the read-only gateway stays shut for these kinds and for the token.
    for (const [method, path] of [
      ['POST', `${api1}/namespaces/${NS}/gitproviders`],
      ['PATCH', `${api1}/namespaces/${NS}/chats/chat`],
      ['PATCH', `${api1}/namespaces/${NS}/projects/${NS}`],
      ['POST', `/api/v1/namespaces/${NS}/secrets`],
    ]) {
      const res = await fetch(`${base}/k8s${path}`, {
        method,
        headers: { 'content-type': 'application/json', 'x-thopus-session': session },
        body: '{}',
      })
      assert.ok([403, 405].includes(res.status), `${method} ${path}: ${res.status}`)
    }
    assert.equal(api.writes.length, 0)
  })

  it('writes for nobody who is not signed in, nor for another site', async () => {
    const body = GITLAB()
    assert.equal((await post('git-hosts', body, { 'x-thopus-session': '' })).status, 401)
    assert.equal((await send('GET', '', undefined, { 'x-thopus-session': '' })).status, 401)
    assert.equal((await post('git-hosts', body, { origin: 'https://evil.example' })).status, 403)
    assert.equal(api.writes.length, 0)
  })

  it('says which projects the person may change, and stores nothing for who may not', async () => {
    assert.deepEqual((await send('GET', '')).body, { projects: [NS], acts: [NS], newProject: true })
    api.grantSettings(ME, false)
    try {
      assert.deepEqual((await send('GET', '')).body, { projects: [], acts: [NS], newProject: false })
      const body = GITLAB()
      const got = await post('git-hosts', body)
      assert.equal(got.status, 403)
      assert.equal(made1().length, 0)
      assert.equal(api.get('gitproviders', 'gitlab'), undefined)
      nowhere(body.credential, got.text)
    } finally {
      api.grantSettings(ME)
    }
    const res = await fetch(`${base}/ui/session`)
    assert.equal((await res.json()).settings, true)
  })
})

describe('Settings where nobody signs in', () => {
  it('has no route, and the session says nothing of it', async () => {
    const ui = createServer({
      distDir: '/nonexistent',
      upstream: resolveUpstream({ K8S_API: 'http://127.0.0.1:1' }),
      log: () => {},
      actions: 'service-account',
    })
    const base = await listen(ui)
    assert.equal((await (await fetch(`${base}/ui/session`)).json()).settings, undefined)
    const got = await fetch(`${base}/ui/settings/${NS}/git-hosts`, { method: 'POST', body: '{}' })
    assert.notEqual(got.status, 201)
    ui.closeAllConnections()
    await new Promise((r) => ui.close(r))
  })
})
