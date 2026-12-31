// An app's releases on GitHub (#1046, settings-releases.mjs), against a fake API that keeps the CRD's rules: a pasted
// token is stored in the order that leaves nothing half made, for github.com alone; a new one replaces it; to stop
// takes it from the crew first, then from the app; who has one of the two rights only; what somebody wrote by hand
// stays; and a token in no answer, no log line and no object but its Secret. Tokens are made at run time.

import assert from 'node:assert/strict'
import { randomBytes } from 'node:crypto'
import { after, before, beforeEach, describe, it } from 'node:test'
import { SECRET } from '../account.mjs'
import { createServer, resolveUpstream } from '../server.mjs'
import { SECRET_NOTE_PREFIX } from '../settings.mjs'
import { fakeApi, listen } from './fakeApi.mjs'

const NS = 'webshop'
const ME = 'thopus:owner'
const FACTORY = `/apis/factory.thopus.io/v1beta1/namespaces/${NS}`
const APP = `${FACTORY}/problems/shop`
const CREW = `${FACTORY}/crews/web`
const made = () => randomBytes(18).toString('base64url')
const publish = (more) => ({
  uid: 'shop-1',
  unit: 'web',
  repository: 'acme/web',
  credential: { token: made() },
  ...more,
})
/** Entries somebody wrote by hand, with a Secret of their own and answers to requests. */
const BY_HAND = [
  { unit: 'web', github: { repository: 'acme/web', tokenSecretRef: { name: 'web-github' } }, tagPrefix: 'web-' },
  {
    unit: 'api',
    github: { repository: 'acme/api', tokenSecretRef: { name: 'api-app' } },
    requests: { mode: 'Ask', authors: ['ada'], accepted: [3], declined: [4] },
  },
]
/** What thopus gives a part's crew of its entry. */
const given = { github: BY_HAND[0].github, tagPrefix: 'web-' }
const target = ({ unit, github }, seen = github.repository) => ({ uid: 'shop-1', unit, seen })

describe('An app’s releases on GitHub (#1046)', () => {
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
  })
  after(async () => {
    for (const server of [ui, api.server]) {
      server.closeAllConnections()
      await new Promise((r) => server.close(r))
    }
  })
  const app = (spec = {}, metadata = {}) =>
    api.add('problems', {
      kind: 'Problem',
      metadata: { name: 'shop', namespace: NS, uid: 'shop-1', ...metadata },
      spec: { idea: 'A shop.', ...spec },
      status: { phase: 'Planned' },
    })
  const crew = (publishReleases, labels = { 'factory.thopus.io/problem': 'shop' }) =>
    api.add('crews', {
      kind: 'Crew',
      metadata: { name: 'web', namespace: NS, uid: 'crew-1', labels },
      spec: { unitRef: { name: 'web' }, tagReleases: true, ...(publishReleases ? { publishReleases } : {}) },
    })
  beforeEach(() => {
    api.refuseWrite(() => false, 'unused')
    api.grantSettings(ME)
    api.keepApps(ME, false)
    for (const key of api.secrets.keys()) if (key.startsWith(`${NS}/`)) api.secrets.delete(key)
    api.add('projects', { kind: 'Project', metadata: { name: NS, namespace: NS }, spec: {} })
    app()
    crew()
    api.writes.length = 0
    logs.length = 0
  })

  const post = async (verb, body, { headers = {}, name = 'shop' } = {}) => {
    const res = await fetch(`${base}/ui/settings/${NS}/apps/${name}/${verb}`, {
      method: 'POST',
      headers: { 'content-type': 'application/json', 'x-thopus-session': session, ...headers },
      body: JSON.stringify(body),
    })
    const text = await res.text()
    return { status: res.status, text, body: JSON.parse(text) }
  }
  const releases = () => api.get('problems', 'shop').spec.releases
  const stored = () => [...api.secrets].filter(([key]) => key.startsWith(`${NS}/`)).map(([, s]) => s)
  const written = () => api.writes.map((w) => [w.method, w.path, Boolean(w.dryRun), w.as])
  /** The token, its start, or either in base64, is in nothing the person, the log or an object says. */
  const nowhere = ({ token }, ...texts) => {
    const objects = ['problems', 'crews', 'projects'].map((plural) =>
      JSON.stringify(api.get(plural, { problems: 'shop', crews: 'web', projects: NS }[plural])),
    )
    for (const text of [...texts, ...logs, ...objects, ...api.writes.map((w) => w.path)])
      for (const form of [token, token.slice(0, 8), Buffer.from(token).toString('base64')])
        assert.ok(!text.includes(form), `the token is in ${text}`)
  }

  it('publishes with a pasted token: a dry run, the note, the token, then the entry, each as the person', async () => {
    const body = publish({
      tagPrefix: 'web-',
      latest: false,
      source: { path: 'web' },
      requests: { mode: 'Ask', authors: ['ada'] },
    })
    const got = await post('releases', body)
    assert.equal(got.status, 201, got.text)
    assert.deepEqual(got.body, { name: 'shop' })
    assert.deepEqual(written(), [
      ['PATCH', APP, true, ME],
      ['PATCH', `${FACTORY}/projects/${NS}`, false, ME],
      ['POST', `/api/v1/namespaces/${NS}/secrets`, false, ME],
      ['PATCH', APP, false, ME],
    ])
    const [secret] = stored()
    const { name } = secret.metadata
    assert.match(name, /^ui-[a-f0-9]{20}\.https\.443\.github\.com$/)
    assert.deepEqual(Object.keys(secret.data), ['token'])
    assert.equal(Buffer.from(secret.data.token, 'base64').toString(), body.credential.token)
    assert.deepEqual(releases(), [
      {
        unit: 'web',
        github: { repository: 'acme/web', tokenSecretRef: { name } },
        tagPrefix: 'web-',
        latest: false,
        source: { path: 'web' },
        requests: { mode: 'Ask', authors: ['ada'] },
      },
    ])
    const id = name.split('.')[0]
    assert.equal(api.get('projects', NS).metadata.annotations[`${SECRET_NOTE_PREFIX}${id}`], name)
    nowhere(body.credential, got.text)
  })

  it('adds beside what is there by hand, and refuses the same part or requests twice', async () => {
    app({ releases: structuredClone(BY_HAND) })
    for (const [body, words] of [
      [publish(), /^The releases of web go to acme\/web already/],
      [
        publish({ unit: 'cli', repository: 'Acme/API', requests: { mode: 'On', authors: ['ada'] } }),
        /^This app takes requests from Acme\/API already/,
      ],
    ]) {
      const got = await post('releases', body)
      assert.equal(got.status, 409, got.text)
      assert.match(got.body.message, words)
      nowhere(body.credential, got.text)
    }
    assert.deepEqual([api.writes.length, stored().length], [0, 0])
    assert.equal((await post('releases', publish({ unit: 'cli', repository: 'acme/api' }))).status, 201)
    assert.deepEqual(releases().slice(0, 2), BY_HAND)
    assert.equal(releases()[2].unit, 'cli')
  })

  it('takes the fields it knows, each checked, and nothing else', async () => {
    for (const [body, status] of [
      [publish({ repository: 'https://github.com/acme/web' }), 422],
      [publish({ repository: 'web' }), 422],
      [publish({ unit: '../web' }), 422],
      [publish({ tagPrefix: 'web x' }), 422],
      [publish({ latest: 'no' }), 422],
      [publish({ source: { path: 'a b' } }), 422],
      [publish({ source: { path: 'web', url: 'x' } }), 400],
      [publish({ requests: { mode: 'Ask' } }), 422],
      [publish({ requests: { mode: 'Ask', authors: ['a b'] } }), 422],
      [publish({ requests: { mode: 'Ask', authors: ['ada'], accepted: [1] } }), 400],
      [publish({ github: { repository: 'acme/web', tokenSecretRef: { name: 'web-github' } } }), 400],
      [publish({ url: 'https://evil.example' }), 400],
      [publish({ credential: {} }), 422],
      [publish({ credential: { token: `${made()}\n${made()}` } }), 422],
      [publish({ credential: { token: made(), url: 'https://evil.example' } }), 400],
      [publish({ uid: undefined }), 422],
    ]) {
      const got = await post('releases', body)
      assert.equal(got.status, status, got.text)
      if (body.credential.token) nowhere(body.credential, got.text)
    }
    assert.equal(api.writes.length, 0)
    assert.equal((await post('releases-other', {})).status, 404)
    assert.equal((await post('releases', publish(), { headers: { origin: 'https://evil.example' } })).status, 403)
    assert.equal((await post('releases', publish(), { headers: { 'x-thopus-session': '' } })).status, 401)
  })

  it('replaces the token of one somebody set by hand, and nothing else of it', async () => {
    app({ releases: structuredClone(BY_HAND) })
    const credential = { token: made() }
    const got = await post('releases-token', { ...target(BY_HAND[1]), credential })
    assert.equal(got.status, 200, got.text)
    const [{ metadata }] = stored()
    assert.match(metadata.name, /\.https\.443\.github\.com$/)
    const want = structuredClone(BY_HAND)
    want[1].github.tokenSecretRef.name = metadata.name
    assert.deepEqual(releases(), want)
    nowhere(credential, got.text)
  })

  it('sends a token typed for one repository to no other', async () => {
    app({ releases: structuredClone(BY_HAND) })
    const credential = { token: made() }
    for (const [body, words] of [
      [target(BY_HAND[0], 'acme/old'), /sent the releases of web elsewhere/],
      [target({ ...BY_HAND[0], unit: 'gone' }), /go nowhere by now/],
      [{ ...target(BY_HAND[0]), uid: 'another' }, /another app by now/],
    ]) {
      const got = await post('releases-token', { ...body, credential })
      assert.equal(got.status, 409, got.text)
      assert.match(got.body.message, words)
      nowhere(credential, got.text)
    }
    assert.deepEqual([api.writes.length, stored().length], [0, 0])
    // Somebody sends them elsewhere while the token is being stored: it is named by nothing.
    let n = 0
    api.refuseWrite(({ path, dryRun }) => {
      if (path === APP && !dryRun && !n++)
        api.modify('problems', {
          ...structuredClone(api.get('problems', 'shop')),
          metadata: { name: 'shop', namespace: NS, uid: 'shop-1', generation: 5 },
          spec: {
            idea: 'A shop.',
            releases: [{ ...BY_HAND[0], github: { ...BY_HAND[0].github, repository: 'x/y' } }],
          },
        })
      return false
    }, 'unused')
    const late = await post('releases-token', { ...target(BY_HAND[0]), credential })
    assert.equal(late.status, 409, late.text)
    assert.match(late.body.message, /elsewhere.*removes the token you typed after a day/)
    assert.equal(releases()[0].github.tokenSecretRef.name, 'web-github')
  })

  it('stops: the crew publishes no more, then the entry goes, and the last one takes the list with it', async () => {
    app({ releases: structuredClone(BY_HAND) })
    crew(given)
    const got = await post('releases-stop', target(BY_HAND[0]))
    assert.equal(got.status, 200, got.text)
    assert.deepEqual(written(), [
      ['PATCH', CREW, false, ME],
      ['PATCH', APP, false, ME],
    ])
    assert.deepEqual(api.get('crews', 'web').spec, { unitRef: { name: 'web' }, tagReleases: true })
    assert.deepEqual(releases(), [BY_HAND[1]])
    // A part whose crew isn't made yet has only its entry.
    assert.equal((await post('releases-stop', target(BY_HAND[1]))).status, 200)
    assert.equal(releases(), undefined)
    assert.equal((await post('releases-stop', target(BY_HAND[1]))).status, 409)
  })

  it('stops a crew that thopus gave the target meanwhile', async () => {
    app({ releases: [structuredClone(BY_HAND[0])] })
    api.refuseWrite(({ path }) => {
      if (path === APP) crew(given)
      return false
    }, 'unused')
    assert.equal((await post('releases-stop', target(BY_HAND[0]))).status, 200)
    assert.equal(api.get('crews', 'web').spec.publishReleases, undefined)
  })

  it('leaves a crew that somebody else made, or sent elsewhere', async () => {
    const elsewhere = { github: { repository: 'acme/private', tokenSecretRef: { name: 'other' } } }
    for (const [its, labels] of [
      [given, {}],
      [elsewhere, undefined],
    ]) {
      app({ releases: [structuredClone(BY_HAND[0])] })
      crew(its, labels)
      assert.equal((await post('releases-stop', target(BY_HAND[0]))).status, 200)
      assert.deepEqual(api.get('crews', 'web').spec.publishReleases, its)
      assert.equal(releases(), undefined)
    }
  })

  it('says what is left when a stop is cut short, and a second try finishes it', async () => {
    app({ releases: [structuredClone(BY_HAND[0])] })
    crew(given)
    api.refuseWrite((w) => w.path === CREW, 'no')
    const first = await post('releases-stop', target(BY_HAND[0]))
    assert.deepEqual([first.status, first.body.details], [403, { step: 'crew' }])
    assert.deepEqual([releases().length, api.get('crews', 'web').spec.publishReleases], [1, given])
    api.refuseWrite((w) => w.path === APP, 'no')
    const second = await post('releases-stop', target(BY_HAND[0]))
    assert.equal(second.status, 403)
    assert.match(second.body.message, /^Nothing of web is published any more, but it is still in the list/)
    assert.equal(api.get('crews', 'web').spec.publishReleases, undefined)
    api.refuseWrite(() => false, 'unused')
    assert.equal((await post('releases-stop', target(BY_HAND[0]))).status, 200)
    assert.equal(releases(), undefined)
  })

  it('needs both rights, and says which is missing', async () => {
    app({ releases: structuredClone(BY_HAND) })
    for (const [settings, acts, words] of [
      [false, true, /^You may act on the apps of this project, but not change its settings\. Where releases go/],
      [true, false, /^You may change the settings of this project, but not act on its apps\./],
      [false, false, /^You may neither/],
    ]) {
      api.grantSettings(ME, settings)
      api.keepApps(ME, !acts)
      for (const [verb, body] of [
        ['releases', publish({ unit: 'cli' })],
        ['releases-token', { ...target(BY_HAND[0]), credential: { token: made() } }],
        ['releases-stop', target(BY_HAND[0])],
      ]) {
        const got = await post(verb, body)
        assert.equal(got.status, 403, got.text)
        assert.match(got.body.message, words)
      }
    }
    assert.equal(api.writes.length, 0)
  })

  it('writes nothing to an app or a project that goes, or that nobody plans', async () => {
    const refused = async (words) => {
      const got = await post('releases', publish())
      assert.equal(got.status, 409, got.text)
      assert.match(got.body.message, words)
      assert.equal(api.writes.length, 0)
    }
    app({ idea: undefined })
    await refused(/Nobody plans this app, so it has no releases to publish/)
    app({}, { deletionTimestamp: '2026-12-30T10:00:00Z' })
    await refused(/shop is being removed/)
    app()
    const annotations = { 'factory.thopus.io/removing': '2026-12-30T10:00:00Z' }
    api.add('projects', { kind: 'Project', metadata: { name: NS, namespace: NS, annotations }, spec: {} })
    await refused(/webshop is being removed/)
    assert.equal((await post('releases', publish(), { name: 'none' })).status, 404)
  })

  for (const [step, when, secrets] of [
    ['check', (w) => w.path === APP && w.dryRun, 0],
    ['note', (w) => w.path.endsWith(`/projects/${NS}`), 0],
    ['token', (w) => w.path.endsWith('/secrets'), 0],
    ['entry', (w) => w.path === APP && !w.dryRun, 1],
  ])
    it(`says where it stopped at ${step}, without the token, even where the cluster repeats it`, async () => {
      const body = publish()
      api.refuseWrite(when, `no: ${JSON.stringify(body.credential)}`)
      const got = await post('releases', body)
      assert.equal(got.status, 403, got.text)
      assert.deepEqual(got.body.details, { step })
      assert.equal(releases(), undefined)
      assert.equal(stored().length, secrets)
      nowhere(body.credential, got.text)
    })
})
