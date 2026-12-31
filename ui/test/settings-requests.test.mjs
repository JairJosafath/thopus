// Linear and Jira as a source of an app's requests (#994, settings-requests.mjs), against a fake API that keeps the
// CRD's rules: connected in the order that leaves nothing half made, a second one for the same team refused in words,
// a new key, another mode and taking one away, each of the one source the page showed; two people at once; who has one
// of the two rights only; and a key in no answer, no log line and no error. Keys are made at run time.

import assert from 'node:assert/strict'
import { randomBytes } from 'node:crypto'
import { after, before, beforeEach, describe, it } from 'node:test'
import { SECRET } from '../account.mjs'
import { createServer, resolveUpstream } from '../server.mjs'
import { SECRET_NOTE_PREFIX } from '../settings.mjs'
import { fakeApi, listen } from './fakeApi.mjs'

const NS = 'webshop'
const ME = 'thopus:owner'
const APP = `/apis/factory.thopus.io/v1beta1/namespaces/${NS}/problems/shop`
const made = () => randomBytes(18).toString('base64url')
const linear = (team = 'ENG', label = 'factory') => ({ team, label })
const jira = (more = {}) => ({
  site: 'https://acme.atlassian.net',
  cloudID: '00000000-0000-4000-8000-000000000000',
  project: 'SHOP',
  label: 'factory',
  ...more,
})
const LINEAR = (...at) => ({ uid: 'shop-1', linear: linear(...at), credential: { token: made() } })
const JIRA = (more) => ({
  uid: 'shop-1',
  jira: jira(more),
  credential: { email: `bot-${randomBytes(4).toString('hex')}@example.com`, token: made() },
})
/** Sources somebody wrote by hand, with answers and states of their own. */
const BY_HAND = [
  {
    name: 'product',
    linear: linear('OPS', 'this & that'),
    credentialsSecretRef: { name: 'product-linear' },
    mode: 'Ask',
    accepted: [4, 9],
    declined: [5],
  },
  {
    name: 'support',
    jira: jira({ project: 'HELP', close: { completed: { status: 'Resolved' } } }),
    credentialsSecretRef: { name: 'acme-jira' },
    declined: [7],
  },
]

describe('Linear and Jira on an app (#994)', () => {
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
  beforeEach(() => {
    api.grantSettings(ME)
    api.keepApps(ME, false)
    for (const key of api.secrets.keys()) if (key.startsWith(`${NS}/`)) api.secrets.delete(key)
    api.add('projects', { kind: 'Project', metadata: { name: NS, namespace: NS }, spec: {} })
    app()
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
  const sources = () => api.get('problems', 'shop').spec.requestSources
  const stored = () => [...api.secrets].filter(([key]) => key.startsWith(`${NS}/`)).map(([, s]) => s)
  /** No value of the credential, nor its start, as sent or in base64, is in what the person or the log is told. */
  const nowhere = (credential, ...texts) => {
    for (const [key, value] of Object.entries(credential))
      for (const text of [...texts, ...logs, JSON.stringify(api.get('problems', 'shop'))])
        for (const form of [value, value.slice(0, 8), Buffer.from(value).toString('base64')])
          assert.ok(!text.includes(form), `${key} is in ${text}`)
  }
  const target = (source, seen = source.linear ? { linear: source.linear } : { jira: source.jira }) => ({
    uid: 'shop-1',
    name: source.name,
    seen,
  })

  for (const [what, make, name, origin, keys] of [
    ['a Linear team', LINEAR, 'linear-eng', 'https.443.api.linear.app', 'token'],
    ['a Jira project', JIRA, 'jira-shop', 'https.443.api.atlassian.com', 'email,token'],
  ])
    it(`connects ${what}: a dry run, the note, the key, then the source, each as the person`, async () => {
      const body = make()
      const got = await post('requests', body)
      assert.equal(got.status, 201, got.text)
      assert.deepEqual(got.body, { name: 'shop' })
      assert.deepEqual(
        api.writes.map((w) => [w.method, w.path, Boolean(w.dryRun), w.as]),
        [
          ['PATCH', APP, true, ME],
          ['PATCH', `/apis/factory.thopus.io/v1beta1/namespaces/${NS}/projects/${NS}`, false, ME],
          ['POST', `/api/v1/namespaces/${NS}/secrets`, false, ME],
          ['PATCH', APP, false, ME],
        ],
      )
      const [secret] = stored()
      const id = secret.metadata.name.split('.')[0]
      assert.match(id, /^ui-[a-f0-9]{20}$/)
      assert.equal(secret.metadata.name, `${id}.${origin}`)
      assert.equal(Object.keys(secret.data).sort().join(), keys)
      for (const [key, value] of Object.entries(secret.data))
        assert.equal(Buffer.from(value, 'base64').toString(), body.credential[key])
      const { linear: l, jira: j } = body
      assert.deepEqual(sources(), [
        {
          name,
          ...(l ? { linear: l } : { jira: j }),
          mode: 'Ask',
          credentialsSecretRef: { name: secret.metadata.name },
        },
      ])
      const notes = api.get('projects', NS).metadata.annotations
      assert.equal(notes[`${SECRET_NOTE_PREFIX}${id}`], secret.metadata.name)
      nowhere(body.credential, got.text, JSON.stringify(notes))
      assert.equal(logs.length, 1)
    })

  it('refuses a second source for the same team or project in words, before a key is stored', async () => {
    assert.equal((await post('requests', LINEAR())).status, 201)
    assert.equal((await post('requests', JIRA())).status, 201)
    const was = structuredClone(sources())
    api.writes.length = 0
    for (const [body, words] of [
      [LINEAR('eng', 'other'), /^This app takes requests from the Linear team ENG already, and from each only once/],
      [JIRA({ project: 'shop' }), /^This app takes requests from the Jira project SHOP already/],
      [JIRA({ site: 'https://other.atlassian.net' }), /the Jira project SHOP already/],
      [JIRA({ cloudID: '11111111-0000-4000-8000-000000000000' }), /the Jira project SHOP already/],
    ]) {
      const got = await post('requests', body)
      assert.equal(got.status, 409, got.text)
      assert.match(got.body.message, words)
      assert.deepEqual(got.body.details, { step: 'form' })
      nowhere(body.credential, got.text)
    }
    assert.deepEqual([api.writes.length, stored().length], [0, 2])
    assert.deepEqual(sources(), was)
    // The same short name in the other tracker, or at another site, is another place.
    assert.equal((await post('requests', LINEAR('SHOP'))).status, 201)
    const elsewhere = { site: 'https://other.atlassian.net', cloudID: '11111111-0000-4000-8000-000000000000' }
    assert.equal((await post('requests', JIRA(elsewhere))).status, 201)
    assert.deepEqual(
      sources().map((s) => s.name),
      ['linear-eng', 'jira-shop', 'linear-shop', 'jira-shop-2'],
    )
  })

  it('says so when somebody connected the same team while the key was being stored', async () => {
    const body = LINEAR()
    let n = 0
    // After the dry run passed, the other person's source lands.
    api.refuseWrite(({ path, dryRun }) => {
      if (path === APP && !dryRun && !n++)
        api.modify('problems', {
          ...structuredClone(api.get('problems', 'shop')),
          metadata: { name: 'shop', namespace: NS, uid: 'shop-1', generation: 5 },
          spec: { idea: 'A shop.', requestSources: [{ ...BY_HAND[0], linear: linear('Eng') }] },
        })
      return false
    }, 'unused')
    const got = await post('requests', body)
    assert.equal(got.status, 409, got.text)
    assert.match(got.body.message, /the Linear team Eng already.*removes the key you typed after a day/)
    assert.equal(sources().length, 1)
    nowhere(body.credential, got.text)
  })

  it('takes the fields it knows, each checked, and nothing else', async () => {
    const wrong = [
      [{ ...LINEAR(), mode: 'On' }, 400],
      [{ ...LINEAR(), jira: jira() }, 400],
      [{ uid: 'shop-1', credential: { token: made() } }, 400],
      [{ ...LINEAR(), linear: { ...linear(), accepted: [1] } }, 400],
      [{ ...JIRA(), jira: { ...jira(), close: {} } }, 400],
      [LINEAR('ENG-4'), 422],
      [LINEAR('ENG', ' '), 422],
      [JIRA({ label: 'two words' }), 422],
      [JIRA({ site: 'http://acme.atlassian.net' }), 422],
      [JIRA({ site: 'https://ada:x@acme.atlassian.net' }), 422],
      [JIRA({ cloudID: '../secret' }), 422],
      [{ ...LINEAR(), credential: {} }, 422],
      [{ ...LINEAR(), credential: { token: `${made()}\n${made()}` } }, 422],
      [{ ...LINEAR(), credential: { token: made(), url: 'https://evil.example' } }, 400],
      [{ ...JIRA(), credential: { token: made() } }, 422],
      [{ ...JIRA(), credential: { email: made(), token: made() } }, 422],
      [{ ...LINEAR(), uid: undefined }, 422],
    ]
    for (const [body, status] of wrong) {
      const got = await post('requests', body)
      assert.equal(got.status, status, `${JSON.stringify(body.linear ?? body.jira)}: ${got.text}`)
      nowhere(body.credential, got.text)
    }
    assert.equal(api.writes.length, 0)
    assert.equal((await post('requests-other', {})).status, 404)
    assert.equal((await post('requests', LINEAR(), { headers: { origin: 'https://evil.example' } })).status, 403)
    assert.equal((await post('requests', LINEAR(), { headers: { 'x-thopus-session': '' } })).status, 401)
    // As people copy it from the address bar.
    assert.equal((await post('requests', JIRA({ site: ' Acme.atlassian.net/jira/software ' }))).status, 201)
    assert.equal(sources()[0].jira.site, 'https://acme.atlassian.net')
  })

  it('replaces a key: only the name of the Secret changes, and it is for the same tracker', async () => {
    for (const [i, credential, origin] of [
      [0, LINEAR().credential, 'https.443.api.linear.app'],
      [1, JIRA().credential, 'https.443.api.atlassian.com'],
    ]) {
      app({ requestSources: structuredClone(BY_HAND) })
      const seen = structuredClone(target(BY_HAND[i]))
      delete seen.seen.jira?.close
      const got = await post('requests-key', { ...seen, credential })
      assert.equal(got.status, 200, got.text)
      const want = structuredClone(BY_HAND)
      const { name } = sources()[i].credentialsSecretRef
      want[i].credentialsSecretRef.name = name
      assert.equal(name.slice(name.indexOf('.') + 1), origin)
      assert.deepEqual(sources(), want)
      nowhere(credential, got.text)
    }
  })

  it('sends a key typed for one place to no other', async () => {
    app({ requestSources: structuredClone(BY_HAND) })
    const credential = { token: made() }
    for (const [body, words] of [
      [target(BY_HAND[0], { linear: linear('ENG', 'this & that') }), /changed where it reads/],
      [target(BY_HAND[1], { linear: BY_HAND[0].linear }), /changed where it reads/],
      [target({ ...BY_HAND[0], name: 'gone' }), /disconnected it/],
      [{ ...target(BY_HAND[0]), uid: 'another' }, /another app by now/],
    ]) {
      const got = await post('requests-key', { ...body, credential })
      assert.equal(got.status, 409, got.text)
      assert.match(got.body.message, words)
      nowhere(credential, got.text)
    }
    assert.deepEqual([api.writes.length, stored().length], [0, 0])
  })

  it('changes the mode alone, and only from what the page showed', async () => {
    app({ requestSources: structuredClone(BY_HAND) })
    const at = target(BY_HAND[0])
    assert.equal((await post('requests-mode', { ...at, was: 'Ask', mode: 'On' })).status, 200)
    assert.deepEqual(sources(), [{ ...BY_HAND[0], mode: 'On' }, BY_HAND[1]])
    const late = await post('requests-mode', { ...at, was: 'Ask', mode: 'Off' })
    assert.equal(late.status, 409)
    assert.match(late.body.message, /changed what happens with its requests/)
    assert.equal((await post('requests-mode', { ...at, was: 'On', mode: 'Always' })).status, 422)
    // One without a mode is asked about, and stays the CRD's default for who reads it.
    const other = target(BY_HAND[1], { jira: jira({ project: 'HELP' }) })
    assert.equal((await post('requests-mode', { ...other, was: 'Ask', mode: 'Off' })).status, 200)
    assert.equal(sources()[1].mode, 'Off')
    assert.deepEqual(sources()[1].declined, [7])
  })

  it('takes one away and leaves the others, and the last one with its list', async () => {
    app({ requestSources: structuredClone(BY_HAND) })
    assert.equal((await post('requests-stop', target(BY_HAND[0]))).status, 200)
    assert.deepEqual(sources(), [BY_HAND[1]])
    const last = target(BY_HAND[1], { jira: jira({ project: 'HELP' }) })
    assert.equal((await post('requests-stop', last)).status, 200)
    assert.equal(sources(), undefined)
    assert.equal((await post('requests-stop', last)).status, 409)
  })

  it('goes on when somebody changed something else in between, and refuses when it was this one', async () => {
    app({ requestSources: structuredClone(BY_HAND) })
    const at = target(BY_HAND[1], { jira: jira({ project: 'HELP' }) })
    // The first source goes: the second has another place in the list by now.
    api.changeBeforeNextWrite('problems', 'shop', (now) => {
      now.spec.requestSources.shift()
      now.metadata.generation = 2
      return now
    })
    assert.equal((await post('requests-mode', { ...at, was: 'Ask', mode: 'On' })).status, 200)
    assert.deepEqual(sources(), [{ ...BY_HAND[1], mode: 'On' }])
    api.changeBeforeNextWrite('problems', 'shop', (now) => {
      now.spec.requestSources[0].jira.project = 'OTHER'
      now.metadata.generation = 9
      return now
    })
    const got = await post('requests-stop', at)
    assert.equal(got.status, 409, got.text)
    assert.equal(sources().length, 1)
  })

  it('needs both rights, and says which is missing', async () => {
    app({ requestSources: structuredClone(BY_HAND) })
    const all = [
      ['requests', LINEAR()],
      ['requests-key', { ...target(BY_HAND[0]), credential: { token: made() } }],
      ['requests-mode', { ...target(BY_HAND[0]), was: 'Ask', mode: 'On' }],
      ['requests-stop', target(BY_HAND[0])],
    ]
    for (const [settings, acts, words] of [
      [false, true, /^You may act on the apps of this project, but not change its settings\./],
      [true, false, /^You may change the settings of this project, but not act on its apps\./],
      [false, false, /^You may neither/],
    ]) {
      api.grantSettings(ME, settings)
      api.keepApps(ME, !acts)
      for (const [verb, body] of all) {
        const got = await post(verb, body)
        assert.equal(got.status, 403, got.text)
        assert.match(got.body.message, words)
      }
      const rights = await fetch(`${base}/ui/settings`, { headers: { 'x-thopus-session': session } })
      const { projects, acts: where } = await rights.json()
      assert.deepEqual([projects, where], [settings ? [NS] : [], acts ? [NS] : []])
    }
    assert.equal(api.writes.length, 0)
  })

  it('writes nothing to an app or a project that goes, or that nobody plans', async () => {
    const refused = async (words, body = LINEAR()) => {
      const got = await post('requests', body)
      assert.equal(got.status, 409, got.text)
      assert.match(got.body.message, words)
      assert.equal(api.writes.length, 0)
    }
    app({ idea: undefined })
    await refused(/Nobody plans this app/)
    app({}, { deletionTimestamp: '2026-12-30T10:00:00Z' })
    await refused(/shop is being removed/)
    app()
    const annotations = { 'factory.thopus.io/removing': '2026-12-30T10:00:00Z' }
    api.add('projects', { kind: 'Project', metadata: { name: NS, namespace: NS, annotations }, spec: {} })
    await refused(/webshop is being removed/)
    assert.equal((await post('requests', LINEAR(), { name: 'none' })).status, 404)
  })

  it('has at most ten', async () => {
    app({
      requestSources: Array.from({ length: 10 }, (_, i) => ({
        ...BY_HAND[0],
        name: `t${i}`,
        linear: linear(`T${i}`),
      })),
    })
    const got = await post('requests', LINEAR())
    assert.equal(got.status, 409)
    assert.match(got.body.message, /at most 10 places/)
  })

  for (const [step, when, secrets] of [
    ['check', (w) => w.path === APP && w.dryRun, 0],
    ['note', (w) => w.path.endsWith(`/projects/${NS}`), 0],
    ['token', (w) => w.path.endsWith('/secrets'), 0],
    ['entry', (w) => w.path === APP && !w.dryRun, 1],
  ])
    it(`says where it stopped at ${step}, without the key, even where the cluster repeats it`, async () => {
      for (const body of [LINEAR(), JIRA()]) {
        for (const key of api.secrets.keys()) if (key.startsWith(`${NS}/`)) api.secrets.delete(key)
        api.refuseWrite(when, `no: ${JSON.stringify(body.credential)}`)
        const got = await post('requests', body)
        assert.equal(got.status, 403, got.text)
        assert.deepEqual(got.body.details, { step })
        assert.equal(sources(), undefined)
        assert.equal(stored().length, secrets)
        nowhere(body.credential, got.text)
      }
    })
})
