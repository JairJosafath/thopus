// A fake OIDC issuer for the browser tests, which signs in one person, ada (oidc:ada@example.com).

import assert from 'node:assert/strict'
import { createHash, generateKeyPairSync, randomBytes, sign } from 'node:crypto'
import http from 'node:http'
import { oidcFromEnv } from '../oidc.mjs'
import { listen } from './fakeApi.mjs'

const CLIENT = { id: 'thopus-ui', secret: randomBytes(18).toString('base64url') }

/** A fake issuer: discovery, its key and the token endpoint, for codes the test mints. */
export async function fakeIssuer() {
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
  /** What createServer takes to sign people in with it. */
  const oidc = oidcFromEnv({
    OIDC_ISSUER_URL: issuer,
    OIDC_CLIENT_ID: CLIENT.id,
    OIDC_CLIENT_SECRET: CLIENT.secret,
  })
  return { issuer, server, mint, oidc }
}

/** Signs ada in at the UI at `base` through the issuer; resolves to the session cookie. */
export async function signIn(base, issuer) {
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
