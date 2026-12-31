// Taking the checks that thopus proposes for a repository a person had already (#994, adopt.mjs), against a fake API
// that keeps the policy's rule: only a choice of what is proposed now, by a person who may change the project's
// settings, from what their page showed, and not while the app or its part goes.

import assert from 'node:assert/strict'
import { randomBytes } from 'node:crypto'
import { after, before, beforeEach, describe, it } from 'node:test'
import { SECRET } from '../account.mjs'
import { createServer, resolveUpstream } from '../server.mjs'
import { fakeApi, listen } from './fakeApi.mjs'

const NS = 'webshop'
const ME = 'thopus:owner'
const PATH = '/spec/checkContexts'
const PROPOSED = ['ci / test & build*', 'ci / lint*']

describe('Taking the checks proposed for a repository (#994)', () => {
  let api
  let ui
  let base
  let session

  before(async () => {
    api = fakeApi(NS)
    ui = createServer({
      distDir: '/nonexistent',
      upstream: resolveUpstream({ K8S_API: await listen(api.server) }),
      log: () => {},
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
  const app = ({ spec, metadata, checkContexts = PROPOSED } = {}) =>
    api.add('problems', {
      kind: 'Problem',
      metadata: { name: 'my-orders', namespace: NS, ...metadata },
      spec: spec ?? { adopt: { repository: 'orders' } },
      status: { phase: 'HandWritten', adoption: { checkContexts } },
    })
  const part = ({ spec, metadata } = {}) =>
    api.add('units', {
      kind: 'Unit',
      metadata: { name: 'orders', namespace: NS, ...metadata },
      spec: { problemRef: { name: 'my-orders' }, type: 'service', adopt: true, ...spec },
    })
  beforeEach(() => {
    api.grantSettings(ME)
    api.keepApps(ME, false)
    app()
    part()
    api.writes.length = 0
  })

  const take = (was, checks) => [
    { op: 'test', path: PATH, value: was },
    { op: 'add', path: PATH, value: checks },
  ]
  const patch = async (body, headers = { 'x-thopus-session': session }) => {
    const res = await fetch(`${base}/k8s/apis/factory.thopus.io/v1beta1/namespaces/${NS}/units/orders`, {
      method: 'PATCH',
      headers: { 'content-type': 'application/json-patch+json', ...headers },
      body: JSON.stringify(body),
    })
    return { status: res.status, message: (await res.json()).message }
  }
  const stored = () => api.get('units', 'orders').spec.checkContexts
  const refused = async (answer, status, why) => {
    const { status: got, message } = await answer
    assert.equal(got, status, message)
    assert.match(message, why)
    assert.deepEqual(api.writes, [])
  }

  it('writes all of them, or some, as the person', async () => {
    assert.equal((await patch(take(null, PROPOSED))).status, 200)
    assert.deepEqual(stored(), PROPOSED)
    assert.equal(api.writes.length, 1)
    assert.equal(api.writes[0].as, ME)
    assert.equal((await patch(take(PROPOSED, [PROPOSED[1]]))).status, 200)
    assert.deepEqual(stored(), [PROPOSED[1]])
  })

  it('takes no check that is not proposed now', async () => {
    await refused(patch(take(null, [PROPOSED[0], 'anything'])), 409, /proposes other checks/)
    app({ checkContexts: ['ci / lint*'] })
    await refused(patch(take(null, PROPOSED)), 409, /proposes other checks/)
    app({ checkContexts: null })
    await refused(patch(take(null, PROPOSED)), 409, /proposes other checks/)
  })

  it('takes none for a part that no repository was added for', async () => {
    app({ spec: { idea: 'A shop.' } })
    await refused(patch(take(null, PROPOSED)), 409, /proposes other checks/)
    app({ spec: { adopt: { repository: 'other' } } })
    await refused(patch(take(null, PROPOSED)), 409, /proposes other checks/)
  })

  it('doesn’t undo what somebody else chose', async () => {
    part({ spec: { checkContexts: [PROPOSED[1]] } })
    await refused(patch(take(null, PROPOSED)), 409, /changed since this page showed it/)
    assert.deepEqual(stored(), [PROPOSED[1]])
  })

  it('doesn’t undo what somebody chooses at the same moment', async () => {
    api.changeBeforeNextWrite('units', 'orders', (unit) => {
      unit.spec.checkContexts = [PROPOSED[1]]
      unit.metadata.generation += 1
      return unit
    })
    const { status, message } = await patch(take(null, [PROPOSED[0]]))
    assert.equal(status, 409, message)
    assert.deepEqual(stored(), [PROPOSED[1]])
  })

  it('takes no change while the app or its part is being removed', async () => {
    const metadata = { deletionTimestamp: new Date().toISOString() }
    app({ metadata })
    await refused(patch(take(null, PROPOSED)), 409, /being removed/)
    app()
    part({ metadata })
    await refused(patch(take(null, PROPOSED)), 409, /being removed/)
  })

  it('takes it only from a person who may change the settings, and the app', async () => {
    await refused(patch(take(null, PROPOSED), {}), 401, /./)
    api.grantSettings(ME, false)
    await refused(patch(take(null, PROPOSED)), 403, /which checks guard main/)
    api.grantSettings(ME)
    api.keepApps(ME)
    await refused(patch(take(null, PROPOSED)), 403, /not its apps/)
  })

  for (const [what, body] of [
    ['no check', take(null, [])],
    ['the same check twice', take(null, [PROPOSED[0], PROPOSED[0]])],
    ['more than eight', take(null, Array.from('123456789'))],
    ['a check that is no text', take(null, [1])],
    ['no test of what was read', take(null, PROPOSED).slice(1)],
    ['another field beside it', [...take(null, PROPOSED), { op: 'add', path: '/spec/checkCommand', value: 'true' }]],
    ['taking them away', [take(PROPOSED, PROPOSED)[0], { op: 'remove', path: PATH }]],
  ])
    it(`passes on no write of ${what}`, () => refused(patch(body), 403, /writes here only/))
})
