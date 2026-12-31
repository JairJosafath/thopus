// Removing an entry of Settings (#983, settings-remove.mjs, settings-uses.mjs), against a fake API that
// keeps a delete's preconditions: one of each kind, made as the person; the one they read about or
// none; one that something uses is refused by name; and what uses what, in a table.

import assert from 'node:assert/strict'
import { randomBytes } from 'node:crypto'
import { after, before, beforeEach, describe, it } from 'node:test'
import { SECRET } from '../account.mjs'
import { createServer, resolveUpstream } from '../server.mjs'
import { usesOf, whyKept } from '../settings-uses.mjs'
import { fakeApi, listen } from './fakeApi.mjs'

const NS = 'webshop'
const ME = 'thopus:owner'
const RELEASE = 'factory.thopus.io/release-spec'
const ref = (name) => ({ name })
const object = (name, spec = {}, more = {}) => ({
  metadata: { name, namespace: NS, uid: `uid-${name}` },
  spec,
  ...more,
})

/** One entry of each kind that nothing uses, and the plural it is under. */
const ENTRIES = {
  chats: ['chats', object('chat', { host: 'slack', credentialsSecretRef: ref('slack') })],
  environments: ['deploytargets', object('prod', { github: { repository: 'shop/releases' } })],
  'git-hosts': ['gitproviders', object('lab', { provider: 'gitlab', url: 'https://git.example.com', owner: 'shop' })],
  agents: ['agents', object('fast', { harness: 'codex' })],
  'outside-agents': ['agents', object('laptop', { harness: 'external', external: { delegateOf: ME } })],
}
const done = (reason) => ({ status: { conditions: [{ type: 'Done', status: 'True', reason }] } })

describe('what uses an entry of Settings (#983)', () => {
  const said = (kind, name, lists) => usesOf(kind, NS, name, lists).map((u) => [u.what, u.title, ...u.as].join(' '))

  it('names each thing that names it, and what an agent does there', () => {
    for (const [what, kind, name, lists, want] of [
      ['a chat', 'chats', 'chat', { units: [object('api')] }, []],
      [
        'an environment',
        'environments',
        'prod',
        {
          units: [
            object('api', { displayName: 'Orders API', deploy: [{ target: 'staging' }, { target: 'prod' }] }),
            object('web', { deploy: [{ target: 'staging' }] }),
          ],
        },
        ['part Orders API'],
      ],
      [
        'a Git host',
        'git-hosts',
        'lab',
        {
          problems: [object('shop', { gitProviderRef: ref('lab') }), object('blog', { gitProviderRef: ref('hub') })],
          units: [object('api', { gitProviderRef: ref('lab') }), object('web')],
        },
        ['app shop', 'part api'],
      ],
      [
        'an agent an app names',
        'agents',
        'fast',
        { problems: [object('shop', { agents: { planner: ref('fast'), implementer: ref('fast') } })] },
        ['app shop plans builds'],
      ],
      [
        'an agent in every job of a crew',
        'agents',
        'fast',
        {
          crews: [
            object('all', {
              implementer: ref('fast'),
              reviewer: ref('fast'),
              specWriter: ref('fast'),
              triager: ref('fast'),
              verifier: ref('fast'),
            }),
            object('route', { implementer: ref('other'), routes: [{ label: 'ui', verifier: ref('fast') }] }),
            object('none', { implementer: ref('other') }),
          ],
        },
        [
          'crew all builds reviews writes plans sorts new issues tries the result',
          'crew route has the issues labelled ui',
        ],
      ],
      [
        'an agent in a comparison, until that is over',
        'agents',
        'fast',
        {
          benchmarks: [
            object('goes-on', { variants: [{ reviewerRef: ref('fast') }] }),
            object('waits', { variants: [{ implementerRef: ref('fast') }] }, done('Waiting')),
            object('finished', { variants: [{ implementerRef: ref('fast') }] }, done('Finished')),
            object('spent', { variants: [{ implementerRef: ref('fast') }] }, done('OverBudget')),
          ],
          // Said with its comparison, and not twice.
          tasks: [object('run', { agentRef: ref('fast'), benchmark: { benchmarkRef: ref('goes-on') } })],
        },
        ['comparison goes-on', 'comparison waits'],
      ],
      [
        'an agent that is the judge of a Scorer',
        'agents',
        'fast',
        { scorers: [object('tests', { judgeRef: ref('fast') }), object('others', { judgeRef: ref('other') })] },
        ['Scorer tests judges finished work'],
      ],
      [
        'an agent with work, until that is over',
        'agents',
        'fast',
        {
          tasks: [
            object('new', { agentRef: ref('fast') }),
            object('judged', { agentRef: ref('other'), reviewerRef: ref('fast') }, { status: { phase: 'Reviewing' } }),
            ...['Merged', 'Failed', 'Approved'].map((phase) =>
              object(phase.toLowerCase(), { agentRef: ref('fast') }, { status: { phase } }),
            ),
            object('last-run', { agentRef: ref('fast'), benchmark: { benchmarkRef: ref('spent') } }),
          ],
        },
        ['task new', 'task judged', 'task last-run'],
      ],
    ])
      assert.deepEqual(said(kind, name, lists), want, what)
  })

  it('looks in the entry’s own project alone', () => {
    const elsewhere = object('api', { deploy: [{ target: 'prod' }] })
    elsewhere.metadata.namespace = 'other'
    assert.deepEqual(said('environments', 'prod', { units: [elsewhere] }), [])
  })

  it('keeps what the install made and what whoever runs the cluster set', () => {
    for (const [kind, entry, kept] of [
      ...Object.entries(ENTRIES).map(([kind, [, e]]) => [kind === 'outside-agents' ? 'agents' : kind, e, undefined]),
      ['agents', { ...object('builder'), metadata: { name: 'builder', annotations: { [RELEASE]: '{}' } } }, /upgrade/],
      ['chats', { ...object('chat'), metadata: { managedFields: [{ manager: 'thopus-chart' }] } }, /upgrade/],
      ['git-hosts', object('gitea', { url: 'http://gitea-http.gitea.svc:3000' }), /upgrade/],
      ['git-hosts', object('gitea', { provider: 'gitea', url: 'https://git.example.com' }), undefined],
      ['git-hosts', object('hub', { provider: 'github', ci: {} }), /CI and packages/],
      ['environments', object('cluster', { argoCD: {} }), /runs the cluster/],
    ])
      if (kept) assert.match(whyKept(kind, entry), kept)
      else assert.equal(whyKept(kind, entry), undefined, `${kind} ${entry.metadata.name}`)
  })
})

describe('removing an entry of Settings (#983)', () => {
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
  })
  after(async () => {
    for (const server of [ui, api.server]) {
      server.closeAllConnections()
      await new Promise((r) => server.close(r))
    }
  })
  beforeEach(() => {
    api.grantSettings(ME)
    for (const [plural, entry] of Object.values(ENTRIES)) api.add(plural, structuredClone(entry))
    for (const [plural, name] of [
      ['units', 'api'],
      ['crews', 'api'],
      ['scorers', 'tests'],
      ['agents', 'theirs'],
    ])
      if (api.get(plural, name)) api.remove(plural, name)
    api.writes.length = 0
    logs.length = 0
  })

  const send = async (method, path, body, headers = {}) => {
    const res = await fetch(`${base}/ui/settings/${NS}/${path}`, {
      method,
      headers: { 'content-type': 'application/json', 'x-thopus-session': session, ...headers },
      body: JSON.stringify(body),
    })
    return { status: res.status, body: await res.json() }
  }
  const seen = (name) => ({ uid: `uid-${name}`, generation: 1 })
  const remove = (kind, name, body = seen(name), headers) => send('POST', `${kind}/${name}/remove`, body, headers)
  /** Refused with these words, with nothing deleted. */
  const refused = async (answer, code, words) => {
    const { status, body } = await answer
    assert.equal(status, code, body.message)
    assert.match(body.message, words)
    for (const [plural, { metadata }] of Object.values(ENTRIES)) assert.ok(api.get(plural, metadata.name), plural)
    return body
  }

  it('removes one of each kind, as the person, and only the version it read', async () => {
    for (const [kind, [plural, { metadata }]] of Object.entries(ENTRIES)) {
      const { resourceVersion } = api.get(plural, metadata.name).metadata
      const { status, body } = await remove(kind, metadata.name)
      assert.equal(status, 200, body.message)
      assert.equal(api.get(plural, metadata.name), undefined)
      const { method, path, as, body: options } = api.writes.at(-1)
      assert.deepEqual([method, as], ['DELETE', ME])
      assert.equal(path, `/apis/factory.thopus.io/v1beta1/namespaces/${NS}/${plural}/${metadata.name}`)
      // The whole body arrives: Node gives a DELETE's no length of its own, and the API then refuses it.
      const preconditions = { uid: metadata.uid, resourceVersion }
      assert.deepEqual(options, { apiVersion: 'v1', kind: 'DeleteOptions', preconditions })
      assert.match(logs.at(-1), new RegExp(`remove ${plural} ${NS}/${metadata.name} as ${ME}`))
    }
    assert.equal(api.writes.length, 5)
  })

  it('refuses one that is used, with the names of what uses it', async () => {
    api.add(
      'units',
      object('api', { displayName: 'Orders API', deploy: [{ target: 'prod' }], gitProviderRef: ref('lab') }),
    )
    api.add('crews', object('api', { implementer: ref('fast'), triager: ref('laptop') }))
    await refused(remove('environments', 'prod'), 409, /still used by the part Orders API$/)
    await refused(remove('git-hosts', 'lab'), 409, /still used by the part Orders API$/)
    await refused(remove('agents', 'fast'), 409, /still used by the crew api$/)
    const body = await refused(remove('outside-agents', 'laptop'), 409, /still used by the crew api$/)
    assert.equal(body.details.step, 'form')
    // A Scorer's judge (#994).
    api.remove('crews', 'api')
    api.add('scorers', object('tests', { criteria: ['It has a test.'], judgeRef: ref('fast') }))
    await refused(remove('agents', 'fast'), 409, /still used by the Scorer tests$/)
    assert.equal(api.writes.length, 0)
  })

  it('removes only the entry the person read about', async () => {
    await refused(remove('chats', 'chat', { uid: 'another', generation: 1 }), 409, /changed while this was open/)
    await refused(remove('chats', 'chat', { uid: 'uid-chat', generation: 2 }), 409, /changed while this was open/)
    await refused(remove('chats', 'none', seen('none')), 404, /gone already/)
    for (const body of [{}, { uid: 'uid-chat' }, { ...seen('chat'), generation: '1' }])
      await refused(remove('chats', 'chat', body), 422, /./)
    await refused(remove('chats', 'chat', { ...seen('chat'), force: true }), 400, /nothing else/)
    assert.equal(api.writes.length, 0)
  })

  it('tries again past a status write, and looks at it again', async () => {
    api.changeBeforeNextWrite('chats', 'chat')
    assert.equal((await remove('chats', 'chat')).status, 200)
    assert.equal(api.writes.length, 2)

    api.changeBeforeNextWrite('deploytargets', 'prod', (o) => {
      o.metadata.generation = 2
      return o
    })
    const { status, body } = await remove('environments', 'prod')
    assert.deepEqual([status, Boolean(api.get('deploytargets', 'prod'))], [409, true])
    assert.match(body.message, /changed while this was open/)
  })

  it('keeps an entry that isn’t the person’s to remove', async () => {
    api.add('agents', object('theirs', { harness: 'external', external: { delegateOf: 'thopus:somebody' } }))
    await refused(remove('outside-agents', 'theirs'), 403, /doesn’t act for you/)
    await refused(remove('outside-agents', 'fast'), 403, /doesn’t act for you/)
    await refused(remove('agents', 'laptop'), 403, /Account settings/)
    const lab = structuredClone(ENTRIES['git-hosts'][1])
    api.add('gitproviders', { ...lab, spec: { ...lab.spec, ci: {} } })
    await refused(remove('git-hosts', 'lab'), 403, /CI and packages/)
    assert.equal(api.writes.length, 0)
  })

  it('takes it from nobody else: no sign-in, another site, no right, another verb', async () => {
    assert.equal((await remove('chats', 'chat', seen('chat'), { 'x-thopus-session': '' })).status, 401)
    assert.equal((await remove('chats', 'chat', seen('chat'), { origin: 'https://elsewhere.example.com' })).status, 403)
    assert.equal((await send('DELETE', 'chats/chat/remove', seen('chat'))).status, 405)
    assert.equal((await send('POST', 'units/api/remove', seen('api'))).status, 404)
    assert.equal((await send('POST', 'chats/chat/remove/now', seen('chat'))).status, 404)
    assert.equal(api.writes.length, 0)
    api.grantSettings(ME, false)
    const { status, body } = await remove('chats', 'chat')
    assert.deepEqual([status, body.details.step], [403, 'remove'])
    assert.ok(api.get('chats', 'chat'))
  })

  // The last one: the fake API answers no list of units after it.
  it('counts a list it can’t read as in use', async () => {
    api.refuse('units')
    const body = await refused(remove('environments', 'prod'), 403, /./)
    assert.equal(body.details.step, 'read')
    assert.equal(api.writes.length, 0)
  })
})
