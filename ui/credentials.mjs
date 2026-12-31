// The model keys a person sets from the UI, write-only (docs/plans/hosted-dedicated.md,
// decision 8; docs/design.md, UI actions). With UI_ACTIONS=oidc or account and the Secrets
// UI_CREDENTIALS names (ui.credentials), in UI_CREDENTIALS_NAMESPACE (the
// release's):
//
//   GET  /ui/credentials        each Secret: whether it exists, the keys it holds
//                               and when each was set, and by whom when the UI set it
//   POST /ui/credentials/<name> {"key": "...", "value": "..."}: sets that key, as
//                               the person signed in
//
// What leaves this module is built from a Secret's metadata alone: its reads
// ask the API for PartialObjectMetadata, so no Secret's data comes back, and
// an answer is made field by field from the metadata, never by copying an
// object, so data in an answer (a fake, or the patch's own answer, which is the
// whole Secret) can't reach the browser. A key's value is never logged.
//
// The write is a JSON merge patch of data.<key>, made impersonating the person:
// the cluster's RBAC decides (ClusterRole <release>-ui-credentials, patch on
// these names, bound in the release namespace to ui.auth.oidc.credentialGroups,
// or with the built-in account to thopus:owner).
// A merge patch keeps the Secret's other keys, so setting the Claude token
// leaves an OpenAI key in the same Secret alone. RBAC can narrow patch by name
// but not create, so with OIDC the UI's ServiceAccount makes each Secret, empty, when it
// is missing; the model proxy answers 503 on an empty one.

/** The annotation prefix naming who set a key from the UI: credentials.factory.thopus.io/<key>. */
export const SET_BY_PREFIX = 'credentials.factory.thopus.io/'

/** A key the UI sets: a Secret key that is also an annotation's name, so who set it can be kept. */
export const KEY = /^[A-Za-z0-9]([-A-Za-z0-9_.]{0,61}[A-Za-z0-9])?$/

/** A Secret's name: a DNS subdomain. */
const NAME = /^[a-z0-9]([-a-z0-9.]{0,251}[a-z0-9])?$/

/** The longest value the UI takes: a token or an API key is far shorter. */
export const MAX_VALUE = 16 * 1024

/** The most bytes a POST body may have. */
const MAX_BODY = 32 * 1024

const METADATA = 'application/json;as=PartialObjectMetadata;g=meta.k8s.io;v=v1,application/json'
const MERGE_PATCH = 'application/merge-patch+json'
const FIELD_MANAGER = 'thopus-ui'
const JSON_TYPE = { 'content-type': 'application/json', 'cache-control': 'no-store' }

/**
 * The credentials settings from the environment: the Secrets' names and their
 * namespace, or undefined when UI_CREDENTIALS is empty (the feature is off).
 */
export function credentialsFromEnv(env = process.env) {
  const names = (env.UI_CREDENTIALS ?? '')
    .split(',')
    .map((name) => name.trim())
    .filter(Boolean)
  if (!names.length) return undefined
  const bad = names.find((name) => !NAME.test(name))
  if (bad) throw new Error(`UI_CREDENTIALS names ${JSON.stringify(bad)}, which is not a Secret's name`)
  const namespace = (env.UI_CREDENTIALS_NAMESPACE ?? '').trim()
  if (!NAME.test(namespace)) throw new Error("UI_CREDENTIALS needs UI_CREDENTIALS_NAMESPACE, the Secrets' namespace")
  return { names: [...new Set(names)], namespace }
}

const isObject = (value) => typeof value === 'object' && value !== null && !Array.isArray(value)

/**
 * What the UI says of one Secret, from its metadata alone: the keys its
 * managedFields show under data, each with the time of the write that owns it
 * and who set it when the UI did. Never a value.
 */
export function describeSecret(name, metadata) {
  if (!isObject(metadata)) return { name, exists: false, keys: [] }
  const keys = new Map()
  for (const entry of Array.isArray(metadata.managedFields) ? metadata.managedFields : []) {
    const data = entry?.fieldsV1?.['f:data']
    if (!isObject(data)) continue
    const at = typeof entry.time === 'string' ? entry.time : undefined
    for (const field of Object.keys(data)) {
      if (!field.startsWith('f:')) continue
      const key = field.slice(2)
      const known = keys.get(key)
      if (!known || (at && (!known.setAt || at > known.setAt))) keys.set(key, { key, setAt: at })
    }
  }
  const annotations = isObject(metadata.annotations) ? metadata.annotations : {}
  return {
    name,
    exists: true,
    keys: [...keys.values()]
      .map(({ key, setAt }) => {
        const by = annotations[`${SET_BY_PREFIX}${key}`]
        return { key, ...(setAt ? { setAt } : {}), ...(typeof by === 'string' && by ? { setBy: by } : {}) }
      })
      .sort((a, b) => (a.key < b.key ? -1 : a.key > b.key ? 1 : 0)),
  }
}

/** A Kubernetes Status's code, reason and message, nothing else of the API's answer. */
function statusOf(answer, fallback) {
  const body = isObject(answer.body) ? answer.body : {}
  return {
    code: answer.status,
    reason: typeof body.reason === 'string' ? body.reason : 'Failure',
    message: typeof body.message === 'string' ? body.message : fallback,
  }
}

/**
 * Why a value can't be a model key, or undefined for one that can: said in a sentence that holds nothing
 * of it. `value` is trimmed.
 */
export function refusedKey(value) {
  if (!value) return 'The value is empty'
  if (value.length > MAX_VALUE) return `The value is longer than ${MAX_VALUE} characters`
  // The model proxy can't send a line break inside a header (#1286).
  return /[\r\n]/.test(value) ? 'The value has a line break inside it' : undefined
}

/**
 * The Secrets of the model keys in `namespace`: their metadata, read as the UI, and a write of single
 * keys as a person. `make` is whether it makes a missing one. Nothing it answers holds a key's value.
 */
export function createKeyStore({ namespace, request, make, log }) {
  const secrets = `/api/v1/namespaces/${namespace}/secrets`

  /** Reads one Secret's metadata, as the UI; makes it, empty, when it is missing and this server may. */
  async function read(name) {
    const got = await request(`${secrets}/${name}`, { accept: METADATA })
    if (got.status === 200) return { status: 200, secret: describeSecret(name, got.body?.metadata) }
    if (got.status !== 404) return { status: got.status, error: statusOf(got, `Could not read Secret ${name}`) }
    if (!make) return { status: 200, secret: describeSecret(name, undefined) }
    const made = await request(secrets, {
      method: 'POST',
      contentType: 'application/json',
      accept: METADATA,
      search: `?${new URLSearchParams({ fieldManager: FIELD_MANAGER })}`,
      body: {
        apiVersion: 'v1',
        kind: 'Secret',
        metadata: { name, namespace, labels: { 'app.kubernetes.io/managed-by': 'thopus-ui' } },
        type: 'Opaque',
      },
    })
    if (made.status === 201 || made.status === 200) {
      log(`Made Secret ${namespace}/${name}, empty, for the model keys the UI takes`)
      return { status: 200, secret: describeSecret(name, made.body?.metadata) }
    }
    // Made meanwhile by someone else: read it again.
    if (made.status === 409) {
      const again = await request(`${secrets}/${name}`, { accept: METADATA })
      if (again.status === 200) return { status: 200, secret: describeSecret(name, again.body?.metadata) }
      return { status: again.status, error: statusOf(again, `Could not read Secret ${name}`) }
    }
    return { status: made.status, error: statusOf(made, `Could not make Secret ${name}`) }
  }

  /**
   * Sets the keys of `data` in one Secret as the person `as`, and leaves its other keys alone; null
   * takes a key away. Resolves to the Secret as it is described, or the error.
   */
  async function write(name, data, as) {
    const values = Object.values(data).filter((v) => v !== null)
    const each = (to) => Object.fromEntries(Object.entries(data).map(([key, v]) => [key, v === null ? null : to(v)]))
    const annotations = Object.fromEntries(
      Object.entries(each(() => as.user)).map(([key, by]) => [`${SET_BY_PREFIX}${key}`, by]),
    )
    const encoded = (value) => Buffer.from(value, 'utf8').toString('base64')
    const patch = () =>
      request(`${secrets}/${name}`, {
        method: 'PATCH',
        contentType: MERGE_PATCH,
        accept: METADATA,
        search: `?${new URLSearchParams({ fieldManager: FIELD_MANAGER })}`,
        body: { metadata: { annotations }, data: each(encoded) },
        as,
      })
    let answer = await patch()
    if (answer.status === 404 && !make) {
      const message = `${name} is missing, so no key was set: run the installer again`
      return { status: 404, error: { code: 404, reason: 'NotFound', message } }
    }
    if (answer.status === 404) {
      // Deleted since the install: make it again, as the UI, and write as the person.
      const made = await read(name)
      if (made.error) return made
      answer = await patch()
    }
    if (answer.status === 200) return { status: 200, secret: describeSecret(name, answer.body?.metadata) }
    const keys = Object.keys(data).join(', ')
    const error = statusOf(answer, `Could not set ${keys} in Secret ${name}`)
    // The API echoes a patch it finds invalid in its message, the key with it:
    // such a message never leaves the server.
    if ([...values, ...values.map(encoded), '"data"', '\\"data\\"'].some((text) => error.message.includes(text))) {
      error.message = `The cluster refused ${keys} in Secret ${name} (${error.reason}); its message held the patch`
    }
    return { status: answer.status, error }
  }

  return { read, write }
}

/**
 * The /ui/credentials routes. `request(apiPath, options)` is the server's own
 * request to the API (requestJson); `who(req)` the person signed in, or
 * undefined, or a promise of either; `make`, whether it makes a missing Secret:
 * with the built-in account the install makes them, as that right can't be narrowed
 * to these names (account.mjs). Returns a handler that answers a request under /ui/credentials
 * and returns true, or returns false for any other path.
 */
export function createCredentials({
  names,
  namespace,
  request,
  who,
  make = true,
  log,
  send,
  sendStatus,
  isCrossSite,
  readBody,
}) {
  const store = createKeyStore({ namespace, request, make, log })
  const listed = new Set(names)

  async function list(res) {
    const read_ = await Promise.all(names.map(store.read))
    const failed = read_.find((r) => r.error)
    if (failed)
      return sendStatus(res, failed.status >= 400 ? failed.status : 502, failed.error.reason, failed.error.message)
    send(res, 200, `${JSON.stringify({ namespace, secrets: read_.map((r) => r.secret) })}\n`, JSON_TYPE)
  }

  async function set(req, res, name) {
    if (isCrossSite(req)) return sendStatus(res, 403, 'Forbidden', 'Writes come only from the UI itself')
    const as = await who(req)
    if (!as)
      return sendStatus(res, 401, 'Unauthorized', 'Sign in to act: the UI makes writes only as a person signed in')
    if (!listed.has(name)) {
      return sendStatus(res, 404, 'NotFound', `The UI sets keys only in Secrets ${names.join(', ')} (ui.credentials)`)
    }
    const type = (req.headers['content-type'] ?? '').split(';')[0].trim().toLowerCase()
    if (type !== 'application/json')
      return sendStatus(res, 415, 'UnsupportedMediaType', 'Expected Content-Type application/json')
    const text = await readBody(req, MAX_BODY)
    if (text === undefined) return sendStatus(res, 413, 'RequestEntityTooLarge', `At most ${MAX_BODY} bytes`)
    let body
    try {
      body = JSON.parse(text)
    } catch {
      body = undefined
    }
    if (!isObject(body) || Object.keys(body).sort().join() !== 'key,value') {
      return sendStatus(res, 400, 'BadRequest', 'Send {"key": ..., "value": ...} and nothing else')
    }
    const { key } = body
    const value = typeof body.value === 'string' ? body.value.trim() : undefined
    if (typeof key !== 'string' || !KEY.test(key)) {
      return sendStatus(
        res,
        422,
        'Invalid',
        'A key is letters, digits, "-", "_" and ".", at most 63, such as CLAUDE_CODE_OAUTH_TOKEN',
      )
    }
    const refused = refusedKey(value)
    if (refused) return sendStatus(res, 422, 'Invalid', refused)
    const { secret, status, error } = await store.write(name, { [key]: value }, as)
    if (error) {
      log(`UI action refused: set ${key} in Secret ${namespace}/${name} as ${as.user}: ${status} ${error.reason}`)
      return sendStatus(res, status, error.reason, error.message)
    }
    log(`UI action: set ${key} in Secret ${namespace}/${name} as ${as.user}`)
    send(res, 200, `${JSON.stringify(secret)}\n`, JSON_TYPE)
  }

  return (req, res, url) => {
    if (url.pathname !== '/ui/credentials' && !url.pathname.startsWith('/ui/credentials/')) return false
    const rest = url.pathname.slice('/ui/credentials'.length)
    const fail = (err) => {
      log(`Model keys: ${err.message}`)
      if (!res.headersSent) sendStatus(res, 502, 'BadGateway', `Cannot reach the Kubernetes API: ${err.message}`)
      else res.destroy()
    }
    if (rest === '' || rest === '/') {
      if (req.method !== 'GET') {
        sendStatus(res, 405, 'MethodNotAllowed', 'Only GET is allowed here', { allow: 'GET' })
        return true
      }
      list(res).catch(fail)
      return true
    }
    const name = rest.slice(1)
    if (req.method !== 'POST') {
      sendStatus(res, 405, 'MethodNotAllowed', 'Only POST is allowed here: the UI never reads a key back', {
        allow: 'POST',
      })
      return true
    }
    set(req, res, name).catch(fail)
    return true
  }
}
