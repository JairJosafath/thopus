// End-to-end check of deciding in place (#574): behind an Ingress with OIDC,
// a person signed in approves a spec, or asks for changes to a held change,
// from the Decisions pane, and the fake Kubernetes API receives the Task's
// annotation and its -by naming that person, written as them; with nobody
// signed in the pane links to the Git host and asks them to sign in. A fake
// OIDC issuer hands out the ID token; the browser carries the session cookie.
//
// Needs a build and Chromium:  npm run test:e2e
// THOPUS_UI_SHOTS=DIR also saves pictures of the pane in DIR.

import assert from 'node:assert/strict'
import { createHash, generateKeyPairSync, randomBytes, sign } from 'node:crypto'
import http from 'node:http'
import path from 'node:path'
import { after, before, describe, it } from 'node:test'
import { fileURLToPath } from 'node:url'
import { launchChromium } from '../scripts/browser.mjs'
import { oidcFromEnv } from '../oidc.mjs'
import { createServer, resolveUpstream } from '../server.mjs'
import { listen } from './fakeApi.mjs'
import { fixtureApi } from './fixture.mjs'

const dist = path.join(path.dirname(fileURLToPath(import.meta.url)), '..', 'dist')
const NOW = Date.parse('2026-06-01T12:00:00Z')
const SPEC = 'orders-api-21-spec'
const HELD = 'orders-api-23'
const HELD_AT = '5d8e2a7c1b0f9e8d7c6b5a4f3e2d1c0b9a8f7e6d'
const PERSON = 'oidc:ada@example.com'
const CLIENT = { id: 'thopus-ui', secret: randomBytes(18).toString('base64url') }

/** A held change waiting for a person at HELD_AT, beside the demo's spec. */
function heldChange(data) {
  const held = data.tasks?.find((t) => t.metadata.name === HELD)
  if (!held) return
  held.status.phase = 'AwaitingApproval'
  held.status.commit = HELD_AT
  held.status.approval = { require: 'Person', rule: 0, reason: 'it touches payments' }
}

/** A fake issuer: discovery, its key and the token endpoint, for codes the test mints. */
async function fakeIssuer() {
  const key = generateKeyPairSync('rsa', { modulusLength: 2048 })
  const codes = new Map()
  let issuer
  const server = http.createServer(async (req, res) => {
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
      return json(200, { keys: [{ ...key.publicKey.export({ format: 'jwk' }), kid: 'k1', alg: 'RS256', use: 'sig' }] })
    }
    if (req.url === '/token' && req.method === 'POST') {
      const form = new URLSearchParams(text)
      const grant = codes.get(form.get('code'))
      codes.delete(form.get('code'))
      const challenge = createHash('sha256')
        .update(form.get('code_verifier') ?? '')
        .digest('base64url')
      if (!grant || grant.challenge !== challenge) return json(400, { error: 'invalid_grant' })
      return json(200, { access_token: 'opaque', token_type: 'Bearer', id_token: grant.idToken })
    }
    json(404, { error: 'not_found' })
  })
  issuer = await listen(server)
  /** A code for an ID token naming ada, for the sign-in whose query is `q`. */
  const mint = (q) => {
    const now = Math.floor(Date.now() / 1000)
    const claims = {
      iss: issuer,
      aud: CLIENT.id,
      sub: 'ada-1',
      email: 'ada@example.com',
      email_verified: true,
      groups: ['approvers'],
      nonce: q.get('nonce'),
      iat: now,
      exp: now + 3600,
    }
    const part = (v) => Buffer.from(JSON.stringify(v)).toString('base64url')
    const data = `${part({ alg: 'RS256', kid: 'k1', typ: 'JWT' })}.${part(claims)}`
    const idToken = `${data}.${sign('sha256', Buffer.from(data), key.privateKey).toString('base64url')}`
    const code = randomBytes(9).toString('base64url')
    codes.set(code, { challenge: q.get('code_challenge'), idToken })
    return code
  }
  return { issuer, server, mint }
}

/** Signs ada in at the UI at `base` through the issuer; resolves to the session cookie. */
async function signIn(base, issuer) {
  const start = await fetch(`${base}/ui/login?return=/`, { redirect: 'manual' })
  const q = new URL(start.headers.get('location')).searchParams
  const login = start.headers.getSetCookie()[0].split(';')[0]
  const back = await fetch(`${base}/ui/callback?code=${issuer.mint(q)}&state=${q.get('state')}`, {
    redirect: 'manual',
    headers: { cookie: login },
  })
  const session = back.headers.getSetCookie().find((c) => c.startsWith('__Host-c4ui_session='))
  assert.ok(session, `signed in: ${back.status}`)
  return session.split(';')[0]
}

describe('Deciding in place with OIDC (#574)', () => {
  let api
  let issuer
  let ui
  let base
  let browser
  const errors = []

  before(async () => {
    api = (await fixtureApi(NOW, heldChange)).api
    issuer = await fakeIssuer()
    ui = createServer({
      distDir: dist,
      upstream: resolveUpstream({ K8S_API: await listen(api.server) }),
      log: () => {},
      actions: 'oidc',
      oidc: oidcFromEnv({
        OIDC_ISSUER_URL: issuer.issuer,
        OIDC_CLIENT_ID: CLIENT.id,
        OIDC_CLIENT_SECRET: CLIENT.secret,
      }),
    })
    base = await listen(ui)
    browser = await launchChromium()
  })

  after(async () => {
    await browser?.close()
    for (const server of [ui, issuer?.server, api?.server]) {
      server?.closeAllConnections()
      await new Promise((r) => server.close(r))
    }
  })

  /** A page as the approver, signed in when `cookie` is given. */
  async function open(cookie) {
    const context = await browser.newContext({ viewport: { width: 1440, height: 1000 }, reducedMotion: 'reduce' })
    await context.addInitScript(() => globalThis.localStorage.setItem('thopus.role', 'approver'))
    if (cookie) await context.setExtraHTTPHeaders({ cookie })
    const page = await context.newPage()
    await page.clock.setFixedTime(NOW)
    page.on('pageerror', (err) => errors.push(err.message))
    await page.goto(`${base}/?area=decisions`)
    await page.locator('[role="option"]').first().waitFor({ timeout: 10000 })
    return page
  }

  /** Selects the one decision of the filter `label`. */
  async function pick(page, label) {
    await page
      .locator('.chips .chip')
      .filter({ hasText: new RegExp(`^${label}\\d+$`) })
      .click()
    await page.locator('[role="option"]').first().click()
    return page.locator('.decisions-pane')
  }

  const shot = async (page, name) => {
    if (!process.env.THOPUS_UI_SHOTS) return
    await page.waitForTimeout(300)
    await page.screenshot({ path: path.join(process.env.THOPUS_UI_SHOTS, name) })
  }

  it('links to the Git host and asks to sign in, with nobody signed in', async () => {
    const page = await open()
    const pane = await pick(page, 'Specs')
    const approve = pane.getByRole('link', { name: 'Approve spec' })
    assert.equal(
      await approve.getAttribute('href'),
      await pane.locator('.decisions-pane-links a').first().getAttribute('href'),
    )
    await pane.getByText('Sign in to decide it here, in your own name.').waitFor()
    assert.equal(await pane.getByRole('button', { name: 'Approve spec' }).count(), 0)
    await shot(page, 'decide-signed-out.png')
    await page.context().close()
  })

  it('approves a spec as the person signed in, who the annotation names', async () => {
    const page = await open(await signIn(base, issuer))
    const pane = await pick(page, 'Specs')
    const commit = api.get('tasks', SPEC).status.commit
    await pane.getByText(`Where it is done: here, as ${PERSON};`).waitFor()
    await shot(page, 'decide-signed-in.png')
    const writes = api.writes.length
    await pane.getByRole('button', { name: 'Approve spec' }).click()
    await pane
      .getByRole('status')
      .filter({ hasText: `You approved this spec as ${PERSON}.` })
      .waitFor()
    assert.equal(api.writes.length, writes + 1)
    assert.equal(api.writes.at(-1).contentType, 'application/merge-patch+json')
    const annotations = api.get('tasks', SPEC).metadata.annotations
    assert.equal(annotations['factory.thopus.io/approve-spec'], commit)
    assert.equal(annotations['factory.thopus.io/approve-spec-by'], PERSON)
    await shot(page, 'decide-approved.png')
    await page.context().close()
  })

  it('asks for changes to a held change in the person’s words', async () => {
    const page = await open(await signIn(base, issuer))
    const pane = await pick(page, 'Held changes')
    await pane.getByRole('button', { name: 'Ask for changes' }).click()
    await pane.getByLabel('What should change?').fill('Keep the old column until v0.3.0.')
    await shot(page, 'decide-changes.png')
    await pane.getByRole('button', { name: 'Send the changes' }).click()
    await pane
      .getByRole('status')
      .filter({ hasText: `You asked for changes as ${PERSON}.` })
      .waitFor()
    const annotations = api.get('tasks', HELD).metadata.annotations
    assert.equal(annotations['factory.thopus.io/spec-changes'], `${HELD_AT} Keep the old column until v0.3.0.`)
    assert.equal(annotations['factory.thopus.io/spec-changes-by'], PERSON)
    await page.context().close()
    assert.deepEqual(errors, [])
  })
})
