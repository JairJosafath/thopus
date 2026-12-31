// The built-in account (docs/plans/done/settings-in-the-ui.md, "The first key";
// docs/design.md, Settings and Account settings; #934): with UI_ACTIONS=account,
// for a UI reached over a port-forward alone, one person signs in with a
// password and every write is made as thopus:owner, by impersonation.
//
//   POST /ui/account/claim               {"code", "password"}: the first sign-in, with the setup code
//   POST /ui/account/signin              {"password"}
//   POST /ui/account/password            {"current", "password"}: a new password; ends every other session
//   POST /ui/account/signout             ends this session
//   POST /ui/account/signout-everywhere  ends every session
//
// The first three answer {"token", "expiresAt"}. The page sends the token back in
// the header x-thopus-session, never in a cookie: cookies aren't kept apart by port,
// so another program on localhost would get it, and a browser would send it along
// with another page's request.
//
// All that is kept is in Secret thopus-ui-account in UI_ACCOUNT_NAMESPACE (the
// release's). The install makes it, empty and Opaque; this server fills it while it is
// empty, and so needs get and patch on that one name, never create, which RBAC can't
// narrow: with it, whoever took this pod over could ask for another account's token.
//
//   setup-code, created-at           until the claim: works once, for 24 hours
//   password-hash, password-set-at   from the claim on
//   signing-key                      signs the sessions; a new one ends them all
//
// Whoever can read that Secret has the cluster, and that is what the setup code
// proves. Emptying it starts again: a new code, and no session counts.
//
// Closed is the default. The Secret is read for every write, so one that is
// emptied, deleted or changed by hand counts at once; one that is missing, can't be
// read or doesn't look as this file writes it signs nobody in. No code, password, hash,
// key or token goes into a log line or an error, and the API's own message about
// the Secret goes nowhere.
//
// No runtime dependencies: only Node's standard library.

import { createHash, createHmac, randomBytes, scrypt, timingSafeEqual } from 'node:crypto'

/** The Secret that holds the account. */
export const SECRET = 'thopus-ui-account'

/** The header a session comes in: one no other page can send without this server's leave. */
export const SESSION_HEADER = 'x-thopus-session'

/** Who the account writes as: the one name the UI's ServiceAccount may impersonate in this mode. */
export const OWNER = 'thopus:owner'

/** How long a setup code works, and a session lasts. */
const CODE_TTL_MS = 24 * 3600_000
const SESSION_TTL_MS = 12 * 3600_000
/** Clock skew allowed between the pod that made a code and this one. */
const SKEW_MS = 5 * 60_000

/** A password's length, in characters. The upper end only bounds the work. */
const MIN_PASSWORD = 12
const MAX_PASSWORD = 1024
/** The most bytes of a POST body: two passwords of MAX_PASSWORD fit. */
const MAX_BODY = 32 * 1024
/** Far more than a token of ours. */
const MAX_TOKEN = 1024

/** scrypt as OWASP sets it for 32 MiB. A hash with any other numbers is not ours, and counts as unreadable. */
const SCRYPT = { N: 2 ** 15, r: 8, p: 3, maxmem: 64 * 1024 * 1024 }
const HASH = new RegExp(`^scrypt:${SCRYPT.N}:${SCRYPT.r}:${SCRYPT.p}:([A-Za-z0-9_-]{22}):([A-Za-z0-9_-]{43})$`)

/** Wrong passwords in a row before a pause, the pauses in seconds, and how long a quiet spell clears them. */
const FREE_FAILURES = 5
const PAUSES_S = [1, 2, 4, 8, 16, 30]
const FORGET_MS = 15 * 60_000

/** The least time between two log lines about wrong codes, which cost a stranger nothing to send. */
const CODE_LOG_MS = 10_000

const FIELD_MANAGER = 'thopus-ui'
const JSON_TYPE = { 'content-type': 'application/json', 'cache-control': 'no-store' }
const NAMESPACE = /^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$/

const NEW_CODE = 'run the installer again with --new-code'
const MESSAGES = {
  claimed: `Someone else set the password first. If that was not you, ${NEW_CODE}.`,
  expired: `This setup code is more than a day old. For a new one, ${NEW_CODE}.`,
  unclaimed: 'Nobody has set a password yet: sign in with the setup code first.',
  missing: 'The place where thopus keeps its account is missing, so nobody can sign in: run the installer again.',
  unavailable: `thopus can't read its account, so nobody can sign in. Try again; if it stays so, ${NEW_CODE}.`,
}

/**
 * The account's settings from the environment, with UI_ACTIONS=account. Throws,
 * so that the server doesn't start, beside OIDC or a host name: the account is
 * for a port-forward alone, and never a second door.
 */
export function accountFromEnv(env = process.env) {
  if ((env.OIDC_ISSUER_URL ?? '').trim())
    throw new Error('UI_ACTIONS is account, and OIDC_ISSUER_URL is set: people sign in one way only')
  if ((env.UI_ALLOWED_HOSTS ?? '').trim())
    throw new Error('UI_ACTIONS is account, and UI_ALLOWED_HOSTS is set: the built-in account is for localhost alone')
  const namespace = (env.UI_ACCOUNT_NAMESPACE ?? '').trim()
  if (!NAMESPACE.test(namespace))
    throw new Error(`UI_ACTIONS is account, which needs UI_ACCOUNT_NAMESPACE, the namespace of Secret ${SECRET}`)
  return { namespace }
}

const isObject = (value) => typeof value === 'object' && value !== null && !Array.isArray(value)
const b64 = (text) => Buffer.from(text, 'utf8').toString('base64')

function parseJson(text) {
  try {
    return JSON.parse(text)
  } catch {
    return undefined
  }
}

/** Whether two texts are the same, in a time that says nothing of where they differ or how long they are. */
function same(a, b) {
  const digest = (text) => createHash('sha256').update(text, 'utf8').digest()
  return timingSafeEqual(digest(a), digest(b))
}

/**
 * The scrypt of a password, normalized so that it is the same on every keyboard: to the
 * form that RFC 8265 has for passwords, which keeps apart what only looks alike.
 */
function derive(password, salt) {
  return new Promise((resolve, reject) =>
    scrypt(password.normalize(), salt, 32, SCRYPT, (err, key) => (err ? reject(err) : resolve(key))),
  )
}

async function hashOf(password) {
  const salt = randomBytes(16)
  const key = await derive(password, salt)
  const { N, r, p } = SCRYPT
  return `scrypt:${N}:${r}:${p}:${salt.toString('base64url')}:${key.toString('base64url')}`
}

async function matches(password, hash) {
  const [, salt, key] = HASH.exec(hash)
  return timingSafeEqual(await derive(password, Buffer.from(salt, 'base64url')), Buffer.from(key, 'base64url'))
}

/** What is wrong with a new password, or undefined. */
function passwordTrouble(password, code) {
  const length = [...password.normalize()].length
  if (length < MIN_PASSWORD || password.trim() === '') return `A password has ${MIN_PASSWORD} characters or more`
  if (length > MAX_PASSWORD) return `A password has at most ${MAX_PASSWORD} characters`
  if (!password.isWellFormed()) return 'The password holds a character that is not whole'
  if (code && password.includes(code)) return 'The setup code is no password: it was printed. Choose another one'
  return undefined
}

/**
 * What a Secret says of the account. `state` is claimed, unclaimed, expired
 * (a code too old to use), empty (to be filled) or unavailable, for anything that
 * neither the install nor this file wrote: then nobody signs in, and nothing is
 * written over it.
 */
function read(secret, now) {
  // The type of a Secret never changes. One of another type isn't the install's, and
  // Kubernetes may write into it.
  if (secret?.type !== 'Opaque') return { state: 'unavailable', why: 'is not of type Opaque' }
  const { uid, resourceVersion } = secret.metadata ?? {}
  const data = isObject(secret.data) ? secret.data : {}
  if (uid && resourceVersion && !Object.keys(data).length) return { state: 'empty', uid, resourceVersion }
  const value = (key) => (typeof data[key] === 'string' ? Buffer.from(data[key], 'base64').toString('utf8') : '')
  const key = Buffer.from(value('signing-key'), 'base64url')
  // A key that is empty or short would let anyone sign a session.
  if (!uid || !resourceVersion || key.length < 32) return { state: 'unavailable', why: 'has no signing key' }
  const account = { uid, resourceVersion, key }
  if (Object.hasOwn(data, 'password-hash')) {
    const hash = value('password-hash')
    if (!HASH.test(hash)) return { state: 'unavailable', why: 'has a password hash that is not ours' }
    return { ...account, state: 'claimed', hash, setAt: value('password-set-at') }
  }
  const code = value('setup-code')
  const made = Date.parse(value('created-at'))
  if (code.length < 22 || Number.isNaN(made))
    return { state: 'unavailable', why: 'has neither a password nor a setup code' }
  const fresh = now < made + CODE_TTL_MS && now > made - SKEW_MS
  return fresh ? { ...account, state: 'unclaimed', code } : { state: 'expired' }
}

/**
 * Slows down guessing. Each gate checks one password at a time and refuses the
 * others unchecked; after FREE_FAILURES wrong ones it stays shut for a pause that
 * grows to 30 seconds. Never for longer, so nobody is locked out for good.
 */
function createGates(now) {
  const gates = new Map()
  // One scrypt at a time for the whole server: each takes 32 MiB of a small pod.
  let turn = Promise.resolve()
  const inTurn = (work) => {
    const mine = turn.then(work)
    turn = mine.catch(() => {})
    return mine
  }
  /** Runs `check`, unless the gate is shut. Resolves to { ok }, or to { wait } in seconds. */
  async function attempt(name, check) {
    const gate = gates.get(name) ?? { failures: 0, until: 0, last: 0, busy: false }
    gates.set(name, gate)
    const t = now()
    if (gate.failures && Math.abs(t - gate.last) > FORGET_MS) Object.assign(gate, { failures: 0, until: 0 })
    if (gate.busy) return { wait: 1 }
    if (t < gate.until) return { wait: Math.ceil((gate.until - t) / 1000) }
    gate.busy = true
    try {
      const ok = await inTurn(check)
      if (ok) gate.failures = 0
      else {
        gate.failures++
        gate.last = now()
        if (gate.failures >= FREE_FAILURES) {
          const pause = PAUSES_S[Math.min(gate.failures - FREE_FAILURES, PAUSES_S.length - 1)]
          gate.until = gate.last + pause * 1000
        }
      }
      return { ok, failures: gate.failures }
    } finally {
      gate.busy = false
    }
  }
  return { attempt, inTurn }
}

/**
 * The account's routes and its sessions. `request(apiPath, options)` is the
 * server's own request to the API (requestJson). `handle` answers a request under
 * /ui/account and returns true, or returns false for any other path; `who`
 * resolves to the person a request is signed in as, or undefined, and rejects
 * when that can't be told; `describe` to what /ui/session says of both. With
 * `everyMs` it looks that often whether the Secret is empty, until `signal`.
 */
export function createAccount({
  namespace,
  now = Date.now,
  everyMs = 0,
  signal,
  request,
  log,
  send,
  sendStatus,
  isCrossSite,
  readBody,
}) {
  const secrets = `/api/v1/namespaces/${namespace}/secrets`
  const { attempt, inTurn } = createGates(now)
  /**
   * Sessions signed out one by one, by id, until they would have ended. In memory: after a
   * restart such a token would count again, so only who kept a copy could use it; a
   * sign-out everywhere is for that.
   */
  const ended = new Map()
  let codeLoggedAt = -Infinity
  let claiming = false

  const wrong = ({ why }) => `Secret ${namespace}/${SECRET} ${why}, so nobody can sign in`
  const failed = (what, status) =>
    new Error(`could not ${what} Secret ${namespace}/${SECRET}: the API answered ${status}`)

  /** The account as the Secret has it now. */
  async function current() {
    const got = await request(`${secrets}/${SECRET}`)
    if (got.status === 404) return { state: 'missing', why: 'is missing: the install makes it, empty' }
    if (got.status !== 200) throw failed('read', got.status)
    return read(got.body, now())
  }

  /** The same, with an empty Secret filled first: a new code, and a new key to sign with. */
  async function ensure() {
    const found = await current()
    if (found.state !== 'empty') return found
    const filled = await write(found, {
      'setup-code': b64(randomBytes(24).toString('base64url')),
      'created-at': b64(new Date(now()).toISOString()),
    })
    if (filled) {
      log(`Filled Secret ${namespace}/${SECRET}, with a setup code that works once, for 24 hours`)
      return filled
    }
    // Another pod was first, or it was emptied once more: then the next look fills it.
    const again = await current()
    return again.state === 'empty' ? { state: 'unavailable', why: 'keeps changing' } : again
  }

  /**
   * Writes `data` (a null takes the key out) with a new signing key, so every
   * session ends, over the Secret as `account` was read from it: false when it has
   * changed since.
   */
  async function write(account, data) {
    const answer = await request(`${secrets}/${SECRET}`, {
      method: 'PATCH',
      contentType: 'application/merge-patch+json',
      search: `?${new URLSearchParams({ fieldManager: FIELD_MANAGER })}`,
      body: {
        metadata: { resourceVersion: account.resourceVersion },
        data: { ...data, 'signing-key': b64(randomBytes(32).toString('base64url')) },
      },
    })
    if (answer.status === 200) return read(answer.body, now())
    if (answer.status === 409 || answer.status === 404) return undefined
    throw failed('write', answer.status)
  }

  /** What the Secret holds once there is a password: its hash and when it was set, and no code any more. */
  const claimedWith = async (password) => ({
    'setup-code': null,
    'created-at': null,
    'password-hash': b64(await hashOf(password)),
    'password-set-at': b64(new Date(now()).toISOString()),
  })

  const signature = (key, text) => createHmac('sha256', key).update(text).digest()

  function issue(account) {
    const expiresAt = now() + SESSION_TTL_MS
    const claims = { uid: account.uid, id: randomBytes(12).toString('base64url'), exp: expiresAt }
    const text = `v1.${Buffer.from(JSON.stringify(claims)).toString('base64url')}`
    return {
      token: `${text}.${signature(account.key, text).toString('base64url')}`,
      expiresAt: new Date(expiresAt).toISOString(),
    }
  }

  /** The one token a request carries, or undefined. */
  function tokenOf(req) {
    const values = req.headersDistinct[SESSION_HEADER] ?? []
    const [token] = values
    return values.length === 1 && token.length <= MAX_TOKEN && /^v1\.[\w-]+\.[\w-]{43}$/.test(token) ? token : undefined
  }

  /** The session a token stands for, by the account as it is now, or undefined. */
  function sessionOf(token, account) {
    if (!token || account?.state !== 'claimed') return undefined
    const at = token.lastIndexOf('.')
    const given = Buffer.from(token.slice(at + 1), 'base64url')
    const right = signature(account.key, token.slice(0, at))
    if (given.length !== right.length || !timingSafeEqual(given, right)) return undefined
    const claims = parseJson(Buffer.from(token.slice(3, at), 'base64url').toString('utf8'))
    const good = isObject(claims) && claims.uid === account.uid && typeof claims.exp === 'number' && claims.exp > now()
    return good && !ended.has(claims.id) ? claims : undefined
  }

  async function who(req) {
    const token = tokenOf(req)
    if (!token) return undefined
    return sessionOf(token, await current()) ? { user: OWNER, groups: [] } : undefined
  }

  async function describe(req) {
    let account
    try {
      account = await ensure()
    } catch (err) {
      log(`Account: ${err.message}`)
      return { account: { state: 'unavailable' } }
    }
    if (account.why) log(`Account: ${wrong(account)}`)
    const session = sessionOf(tokenOf(req), account)
    if (!session) return { account: { state: account.state } }
    return {
      person: { user: OWNER, groups: [] },
      account: { state: account.state, passwordSetAt: account.setAt, expiresAt: new Date(session.exp).toISOString() },
    }
  }

  const answer = (res, value) => send(res, 200, `${JSON.stringify(value)}\n`, JSON_TYPE)
  /** Why a password can't be checked, by the account's state. */
  const refuseState = (res, state) =>
    state === 'claimed' || state === 'unclaimed'
      ? sendStatus(res, 409, 'Conflict', MESSAGES[state])
      : state === 'expired'
        ? sendStatus(res, 410, 'Expired', MESSAGES.expired)
        : sendStatus(res, 503, 'ServiceUnavailable', MESSAGES[state === 'missing' ? 'missing' : 'unavailable'])
  const refuseWait = (res, wait) =>
    sendStatus(
      res,
      429,
      'TooManyRequests',
      `Too many tries. Wait ${wait === 1 ? 'a second' : `${wait} seconds`}, then try again.`,
      { 'retry-after': String(wait) },
    )
  const refuseSession = (res) =>
    sendStatus(res, 401, 'Unauthorized', 'Sign in to act: the UI makes writes only as a person signed in')
  const lost = async (res) => refuseState(res, (await ensure()).state === 'claimed' ? 'claimed' : 'unavailable')

  async function claim(req, res, { code, password }) {
    const account = await ensure()
    if (account.state !== 'unclaimed') return refuseState(res, account.state)
    // No pause after a wrong code: 192 random bits can't be guessed, and a pause
    // would only let a stranger keep the installer out.
    if (!same(code, account.code)) {
      if (now() - codeLoggedAt > CODE_LOG_MS) {
        codeLoggedAt = now()
        log('Sign-in refused: a wrong setup code')
      }
      return sendStatus(
        res,
        401,
        'Unauthorized',
        'That is not the setup code. Copy the whole link that the installer printed.',
      )
    }
    const trouble = passwordTrouble(password, account.code)
    if (trouble) return sendStatus(res, 422, 'Invalid', trouble)
    if (claiming) return refuseWait(res, 1)
    claiming = true
    try {
      const now_ = await inTurn(async () => write(account, await claimedWith(password)))
      if (!now_) return await lost(res)
      log(`Set the first password of the built-in account, and signed in: ${OWNER}`)
      return answer(res, issue(now_))
    } finally {
      claiming = false
    }
  }

  /** Who came over the port-forward and who from elsewhere in the cluster wait at gates of their own. */
  const gateOf = (req) => (/^(::ffff:)?127\.|^::1$/.test(req.socket.remoteAddress ?? '') ? 'port-forward' : 'network')

  async function signin(req, res, { password }) {
    const account = await ensure()
    if (account.state !== 'claimed') return refuseState(res, account.state)
    if ([...password].length > MAX_PASSWORD)
      return sendStatus(res, 422, 'Invalid', `A password has at most ${MAX_PASSWORD} characters`)
    const { ok, wait, failures } = await attempt(gateOf(req), () => matches(password, account.hash))
    if (wait) return refuseWait(res, wait)
    if (!ok) {
      log(`Sign-in refused: a wrong password, ${failures} in a row`)
      return sendStatus(res, 401, 'Unauthorized', 'That is not the password')
    }
    log(`Signed in: ${OWNER}`)
    return answer(res, issue(account))
  }

  async function change(req, res, { current: old, password }) {
    const account = await current()
    if (!sessionOf(tokenOf(req), account)) return refuseSession(res)
    const trouble = passwordTrouble(password)
    if (trouble) return sendStatus(res, 422, 'Invalid', trouble)
    if ([...old].length > MAX_PASSWORD)
      return sendStatus(res, 403, 'Forbidden', 'That is not the password you have now')
    const { ok, wait } = await attempt('session', () => matches(old, account.hash))
    if (wait) return refuseWait(res, wait)
    if (!ok) {
      log('New password refused: the current one was wrong')
      return sendStatus(res, 403, 'Forbidden', 'That is not the password you have now')
    }
    const now_ = await inTurn(async () => write(account, await claimedWith(password)))
    if (!now_)
      return sendStatus(res, 409, 'Conflict', 'The account changed meanwhile, so nothing was saved: sign in again')
    log(`Set a new password for ${OWNER}: every other session ended`)
    return answer(res, issue(now_))
  }

  async function signout(req, res) {
    const session = sessionOf(tokenOf(req), await current())
    if (session) {
      for (const [id, exp] of ended) if (exp <= now()) ended.delete(id)
      ended.set(session.id, session.exp)
      log(`Signed out: ${OWNER}`)
    }
    return answer(res, { user: null })
  }

  async function signoutEverywhere(req, res) {
    // Another write may land in between; what is asked for stays the same, so it is tried again.
    for (let tries = 0; tries < 3; tries++) {
      const account = await current()
      if (!sessionOf(tokenOf(req), account)) {
        if (!tries) return refuseSession(res)
        return answer(res, { user: null })
      }
      if (await write(account, {})) {
        log(`Signed out everywhere: ${OWNER}`)
        return answer(res, { user: null })
      }
    }
    return sendStatus(res, 409, 'Conflict', 'The account keeps changing, so not every session ended: try again')
  }

  /** Each route, and the fields its body has: all of them, each a text, and no other. */
  const ROUTES = {
    claim: [claim, ['code', 'password']],
    signin: [signin, ['password']],
    password: [change, ['current', 'password']],
    signout: [signout, []],
    'signout-everywhere': [signoutEverywhere, []],
  }

  async function route(req, res, name) {
    if (!Object.hasOwn(ROUTES, name)) return sendStatus(res, 404, 'NotFound', 'The account has no such route')
    if (req.method !== 'POST')
      return sendStatus(res, 405, 'MethodNotAllowed', 'Only POST is allowed here', { allow: 'POST' })
    if (isCrossSite(req)) return sendStatus(res, 403, 'Forbidden', 'Sign-in comes only from the UI itself')
    const type = (req.headers['content-type'] ?? '').split(';')[0].trim().toLowerCase()
    if (type !== 'application/json')
      return sendStatus(res, 415, 'UnsupportedMediaType', 'Expected Content-Type application/json')
    const text = await readBody(req, MAX_BODY)
    if (text === undefined) return sendStatus(res, 413, 'RequestEntityTooLarge', `At most ${MAX_BODY} bytes`)
    const [run, fields] = ROUTES[name]
    const body = parseJson(text)
    const whole =
      isObject(body) &&
      Object.keys(body).sort().join() === fields.join() &&
      fields.every((field) => typeof body[field] === 'string')
    if (!whole)
      return sendStatus(res, 400, 'BadRequest', `Send ${fields.join(' and ') || 'an empty object'}, and nothing else`)
    return run(req, res, body)
  }

  function handle(req, res, url) {
    if (url.pathname !== '/ui/account' && !url.pathname.startsWith('/ui/account/')) return false
    route(req, res, url.pathname.slice('/ui/account/'.length)).catch((err) => {
      log(`Account: ${err.message}`)
      if (!res.headersSent) sendStatus(res, 503, 'ServiceUnavailable', MESSAGES.unavailable)
      else res.destroy()
    })
    return true
  }

  // The installer waits for the code, on a fresh install and after --new-code emptied the Secret.
  let trouble
  const keep = async () => {
    const now_ = await ensure().then(
      (account) => account.why && wrong(account),
      (err) => err.message,
    )
    // Said once, not at every look.
    if (now_ && now_ !== trouble) log(`Account: ${now_}`)
    trouble = now_
  }
  if (everyMs > 0) {
    void keep()
    const timer = setInterval(keep, everyMs).unref()
    signal?.addEventListener('abort', () => clearInterval(timer))
  }

  return { handle, who, describe }
}
