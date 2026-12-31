// The model servers a person adds in Settings (#994; docs/design.md, Model servers). They are the
// ConfigMap thopus-models: one entry each, which the model proxy and the operator read
// (internal/modelproxy/servers.go). A server's key is in the Secret of the model keys, write-only, under a
// name that follows from the server's name and address, so it is only ever sent to that address.
//
//   GET  /ui/model-servers               the servers, and whether each has its key
//   POST /ui/model-servers               {"name", "url", "auth", "price", "key"?}: adds one
//   POST /ui/model-servers/<name>/change {"version", "url", "auth", "price", "key"?}
//   POST /ui/model-servers/<name>/remove {"version", "agents"}: with the agents the page showed
//   POST /ui/model-servers/<name>/forget {}: deletes keys of that name that no server uses any more
//
// The list is read and written as the person signed in, so the cluster's RBAC decides, as for the model
// keys. An entry is one key of a merge patch, so the others stay as they are; `version` says which entry the
// page showed. The entry is written first and the key after it: a key without its entry would be left behind.
// The same write takes away every other key of that name.
//
// No answer and no log line holds a key, or anything of the cluster's own message, which may quote one. An
// entry that can't be read is named and never shown: somebody may have pasted a key into it.

import { createHash } from 'node:crypto'
import { createKeyStore, refusedKey } from './credentials.mjs'
import { invalid, isObject, matching, read, REASONS, Refused } from './settings-read.mjs'

const LIST = 'thopus-models'
const JSON_TYPE = { 'content-type': 'application/json', 'cache-control': 'no-store' }
const MAX_BODY = 32 * 1024
const MAX_ENTRY = 16 * 1024
const MAX_ADDRESS = 2048
const MAX_PRICE = 1_000_000
/** How often a write starts again when somebody changed another server meanwhile. */
const TRIES = 3

/** A server's name, as the proxy takes it. */
const NAME = /^[a-z0-9]([a-z0-9-]{0,30}[a-z0-9])?$/
/** Any key a ConfigMap can have: an entry whose name the proxy doesn't take can still be removed. */
const ENTRY = /^[-._a-zA-Z0-9]{1,253}$/
const KEY_FILE = /^server\.([a-z0-9-]{1,32})\.[0-9a-f]{20}$/
const AUTH = /^(none|bearer|header:[!#$%&'*+\-.^_`|~0-9A-Za-z]+)$/
/** An address as the page takes it: narrower than what the proxy reads, so both see one address. */
const ADDRESS =
  /^https?:\/\/([a-z0-9]([a-z0-9._-]*[a-z0-9])?|\[[0-9a-f:.]+\])(:[0-9]{1,5})?(\/([a-z0-9._~!$&'()*+,;=:@/-]|%[0-9a-f]{2})*)?$/i

/** The name of a server's key in the Secret, as Server.KeyFile of internal/modelproxy works it out. */
export const keyFile = (name, url) =>
  `server.${name}.${createHash('sha256').update(url, 'utf8').digest('hex').slice(0, 20)}`

/** The fields of `value` under their names in small letters, as Go's reader matches them; undefined for one it doesn't know. */
function fieldsOf(value, known) {
  if (!isObject(value)) return undefined
  const out = {}
  for (const [key, v] of Object.entries(value)) {
    const field = known.find((k) => k.toLowerCase() === key.toLowerCase())
    if (!field) return undefined
    if (v !== null) out[field] = v
  }
  return out
}

const PRICES = ['input', 'output', 'cacheRead', 'cacheWrite']
const isPrice = (v) => typeof v === 'number' && v >= 0 && v <= MAX_PRICE

/** A price with only the kinds that are given; undefined when it isn't one. */
function readPrice(value) {
  const price = fieldsOf(value, PRICES)
  return price?.input !== undefined && price.output !== undefined && Object.values(price).every(isPrice)
    ? price
    : undefined
}

function readAddress(url) {
  const parts = typeof url === 'string' && /^https?:\/\/([^\s/?#@\\]+)(\/[^?#]*)?$/i.exec(url)
  if (!parts || Buffer.byteLength(url) > MAX_ADDRESS || !URL.canParse(url)) return false
  return !/%(?![0-9a-f]{2})/i.test(url)
}

/** The entry `text` of the server called `name`, or undefined where ParseServer of internal/modelproxy refuses it. */
export function readEntry(name, text) {
  if (!NAME.test(name) || typeof text !== 'string' || Buffer.byteLength(text) > MAX_ENTRY) return undefined
  let value
  try {
    value = JSON.parse(text)
  } catch {
    return undefined
  }
  const entry = fieldsOf(value, ['url', 'auth', 'price'])
  if (!entry || !readAddress(entry.url)) return undefined
  const auth = entry.auth || 'none'
  if (typeof auth !== 'string' || !AUTH.test(auth)) return undefined
  const price = entry.price === undefined ? null : readPrice(entry.price)
  return price === undefined ? undefined : { url: entry.url, auth, price }
}

const versionOf = (text) => createHash('sha256').update(String(text), 'utf8').digest('hex').slice(0, 16)

const address = (value) => {
  const url = matching(
    ADDRESS,
    MAX_ADDRESS,
    'The address starts with http:// or https:// and has a host, such as https://llm.example.com/v1. It takes no user name, ? or #',
  )(value)
  if (!URL.canParse(url)) throw invalid('That is no address a server can have')
  return url
}
const price = (value) => {
  if (value === null) return null
  const given = isObject(value) && Object.keys(value).every((k) => PRICES.includes(k)) ? readPrice(value) : undefined
  if (!given) throw invalid(`A price is for input and output both, each from 0 to ${MAX_PRICE} dollars`)
  return given
}
const key = (value) => {
  const text = typeof value === 'string' ? value.trim() : ''
  const refused = refusedKey(text)
  if (refused) throw invalid(refused)
  return text
}
const SERVER = {
  url: address,
  auth: matching(AUTH, 80, 'Say how the server asks for its key, or that it asks for none'),
  price,
  key,
}
const NEEDED = ['url', 'auth', 'price']
const name_ = matching(NAME, 32, 'A name is small letters, digits and -, at most 32, such as local')
const version = matching(/^[0-9a-f]{16}$/, 16, 'Say which entry the page showed')
const agentList = (value) => {
  if (!Array.isArray(value) || value.some((v) => typeof v !== 'string'))
    throw invalid('Say which agents the page showed')
  return value
}

const CHANGED = 'Somebody changed this server at the same time, so nothing was changed. Look at the list and try again'
const HAS_KEY = 'This server needs its key: the page can’t take one from an address and give it to another'

/** The /ui/model-servers routes, with the options of createCredentials. Returns a handler of the same kind. */
export function createModelServers({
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
  const list = `/api/v1/namespaces/${namespace}/configmaps/${LIST}`

  const refusedBy = (status, doing) => {
    if (status === 403) return new Refused(403, `You may not ${doing} the model servers here`)
    if (status === 404)
      return new Refused(404, 'The place for the model servers is missing. Run the installer again: it makes it')
    return new Refused(502, 'The cluster didn’t take this, so nothing was changed')
  }

  async function readList(as) {
    const { status, body } = await request(list, { as })
    if (status !== 200) throw status < 500 ? refusedBy(status, 'see') : new Refused(502, 'The cluster didn’t answer')
    return { resourceVersion: body?.metadata?.resourceVersion, data: isObject(body?.data) ? body.data : {} }
  }

  /**
   * What the installer set, from how the model proxy was started: the names of its own servers, which win over
   * the list's, the private addresses it allows, and the Secret it reads keys from. Undefined when that can't be
   * read: the page then says less.
   */
  async function readInstall() {
    try {
      const { status, body } = await request(`/api/v1/namespaces/${namespace}/pods`, {
        search: `?${new URLSearchParams({ labelSelector: 'app.kubernetes.io/name=c4-model-proxy' })}`,
      })
      const pod = status === 200 && body?.items?.find((p) => !p.metadata?.deletionTimestamp && p.spec?.containers)
      if (!pod) return undefined
      const args = pod.spec.containers.flatMap((c) => c.args ?? [])
      const flags = (flag) => args.filter((a) => a.startsWith(`${flag}=`)).map((a) => a.slice(flag.length + 1))
      return {
        names: flags('--named-upstream').map((spec) => spec.split('=')[0]),
        private: flags('--allow-private'),
        secret: pod.spec.volumes?.find((v) => v.name === 'credentials')?.secret?.secretName,
      }
    } catch {
      return undefined
    }
  }

  /** The Secret a server's key goes to; undefined when it isn't one this page writes. */
  const secretOf = (install) => (install?.secret ? names.find((n) => n === install.secret) : names[0])

  /** The keys of model servers the Secret holds: what credentials.mjs says of each, by its name. */
  async function heldKeys(secret) {
    const { secret: held, error } = await store.read(secret)
    if (error) throw new Refused(502, 'thopus could not read which keys are set')
    return held.exists ? new Map(held.keys.filter((k) => KEY_FILE.test(k.key)).map((k) => [k.key, k])) : undefined
  }

  async function describe(as) {
    const [{ data }, install] = await Promise.all([readList(as), readInstall()])
    const secret = secretOf(install)
    const held = secret && (await heldKeys(secret))
    const used = new Set()
    const broken = new Set()
    const servers = Object.entries(data)
      .sort(([a], [b]) => (a < b ? -1 : 1))
      .map(([name, text]) => {
        const entry = readEntry(name, text)
        if (!entry) {
          broken.add(name)
          return { name, version: versionOf(text), broken: true }
        }
        const { url, auth, price } = entry
        const file = auth === 'none' ? undefined : keyFile(name, url)
        if (file) used.add(file)
        const set = file && held?.get(file)
        return {
          name,
          version: versionOf(text),
          url,
          auth,
          ...(price ? { price } : {}),
          ...(set ? { key: { setAt: set.setAt, setBy: set.setBy } } : {}),
        }
      })
    // A broken entry may still be served as it last was, with its key.
    const old = [...(held?.keys() ?? [])].filter((k) => !used.has(k)).map((k) => KEY_FILE.exec(k)[1])
    return {
      servers,
      old: [...new Set(old)].filter((name) => !broken.has(name)),
      takesKeys: Boolean(held),
      ...(install ? { install: { names: install.names, private: install.private } } : {}),
    }
  }

  /** Writes one entry; `next` gets the one there is and answers the new one, or null to take it away. */
  async function writeEntry(as, name, next) {
    for (let i = 0; i < TRIES; i++) {
      const { resourceVersion, data } = await readList(as)
      const entry = next(Object.hasOwn(data, name) ? data[name] : undefined)
      const { status } = await request(list, {
        method: 'PATCH',
        contentType: 'application/merge-patch+json',
        search: '?fieldManager=thopus-ui',
        body: { metadata: { resourceVersion }, data: { [name]: entry && JSON.stringify(entry) } },
        as,
      })
      if (status === 200) return
      if (status !== 409) throw refusedBy(status, 'change')
    }
    throw new Refused(409, CHANGED)
  }

  /**
   * Stores the key of a server and takes away the others of its name, in one write. Resolves to what went
   * wrong: `key` when the new one isn't stored, `old` when an old one is still there.
   */
  async function writeKeys(as, secret, name, keep, value) {
    if (!secret) return undefined
    const failed = (why) => {
      log(`UI action refused: the keys of model server ${name} as ${as.user}: ${why}`)
      return value ? 'key' : 'old'
    }
    try {
      const held = await heldKeys(secret)
      const old = [...(held?.keys() ?? [])].filter((k) => k !== keep && KEY_FILE.exec(k)[1] === name)
      const data = Object.fromEntries([...old.map((k) => [k, null]), ...(value ? [[keep, value]] : [])])
      if (!Object.keys(data).length) return undefined
      const { error, status } = await store.write(secret, data, as)
      return error ? failed(status) : undefined
    } catch {
      return failed('no answer')
    }
  }

  const keyOf = (name, entry) => (entry.auth === 'none' ? undefined : keyFile(name, entry.url))
  const canTake = (secret, { auth, key: value }) => {
    if (auth === 'none' && value) throw invalid('A server that asks for no key takes none')
    if (value && !secret) throw invalid('This page can’t store keys where the agents’ models are reached from')
  }

  async function add(as, body) {
    const { name, ...given } = read(body, 'a model server', { name: name_, ...SERVER }, ['name', ...NEEDED])
    const { key: value, ...entry } = given
    const install = await readInstall()
    const secret = secretOf(install)
    canTake(secret, given)
    if (entry.auth !== 'none' && !value) throw invalid('This server needs its key')
    if (install?.names.includes(name))
      throw new Refused(409, 'Whoever installed thopus has a server with that name. Choose another name')
    await writeEntry(as, name, (now) => {
      if (now !== undefined) throw new Refused(409, 'There is one with that name already. Choose another name')
      return entry
    })
    return { name, trouble: await writeKeys(as, secret, name, keyOf(name, entry), value) }
  }

  async function change(as, name, body) {
    const given = read(body, 'a change', { version, ...SERVER }, ['version', ...NEEDED])
    const { version: seen, key: value, ...entry } = given
    const secret = secretOf(await readInstall())
    canTake(secret, given)
    await writeEntry(as, name, (now) => {
      if (now === undefined || versionOf(now) !== seen) throw new Refused(409, CHANGED)
      const was = readEntry(name, now)
      if (entry.auth !== 'none' && !value && (!was || was.auth === 'none' || was.url !== entry.url))
        throw invalid(HAS_KEY)
      return entry
    })
    return { name, trouble: await writeKeys(as, secret, name, keyOf(name, entry), value) }
  }

  async function remove(as, name, body) {
    const { version: seen, agents } = read(body, 'a removal', { version, agents: agentList }, ['version', 'agents'])
    const install = await readInstall()
    // Agents that name a server of the installer's don't use this one.
    if (!install?.names.includes(name)) {
      const { status, body: all } = await request('/apis/factory.thopus.io/v1beta1/agents')
      if (status !== 200 || !Array.isArray(all?.items))
        throw new Refused(502, 'thopus could not read which agents use this server, so nothing was removed')
      const other = all.items.find(
        ({ metadata, spec }) => spec?.upstream === name && !agents.includes(`${metadata.namespace}/${metadata.name}`),
      )
      if (other)
        throw new Refused(409, `${other.metadata.name} uses this server by now, so nothing was removed. Look again`)
    }
    await writeEntry(as, name, (now) => {
      if (now === undefined) throw new Refused(404, 'It is gone already')
      if (versionOf(now) !== seen) throw new Refused(409, CHANGED)
      return null
    })
    return { name, trouble: await writeKeys(as, secretOf(install), name) }
  }

  async function forget(as, name, body) {
    read(body, 'this', {})
    const { data } = await readList(as)
    const entry = Object.hasOwn(data, name) ? readEntry(name, data[name]) : { auth: 'none' }
    if (!entry) throw new Refused(409, 'This server can’t be read, so its old key may still be in use. Change it first')
    const trouble = await writeKeys(as, secretOf(await readInstall()), name, keyOf(name, entry))
    if (trouble) throw new Refused(502, 'The old key could not be deleted, so it is still there')
    return { name }
  }

  const ACTS = { change, remove, forget }

  async function answer(req, res, name, act) {
    const wrong = (code, reason, message) => sendStatus(res, code, reason, message)
    const reading = req.method === 'GET'
    if (!reading && isCrossSite(req)) return wrong(403, 'Forbidden', 'Writes come only from the UI itself')
    const as = await who(req)
    if (!as) return wrong(401, 'Unauthorized', 'Sign in to see and change the model servers')
    let what = 'read the model servers'
    try {
      if (reading) return send(res, 200, `${JSON.stringify(await describe(as))}\n`, JSON_TYPE)
      what = act ? `${act} model server ${name}` : 'add a model server'
      const type = (req.headers['content-type'] ?? '').split(';')[0].trim().toLowerCase()
      if (type !== 'application/json')
        return wrong(415, 'UnsupportedMediaType', 'Expected Content-Type application/json')
      const text = await readBody(req, MAX_BODY)
      if (text === undefined) return wrong(413, 'RequestEntityTooLarge', `At most ${MAX_BODY} bytes`)
      let body
      try {
        body = JSON.parse(text)
      } catch {
        throw new Refused(400, 'Send JSON')
      }
      const { name: at, trouble } = await (act ? ACTS[act](as, name, body) : add(as, body))
      log(`UI action: ${act ?? 'add'} model server ${at} as ${as.user}`)
      send(res, 200, `${JSON.stringify(trouble ? { trouble } : {})}\n`, JSON_TYPE)
    } catch (err) {
      const known = err instanceof Refused
      const code = known ? err.code : 502
      log(`UI action refused: ${what} as ${as.user}: ${code}`)
      const message = known
        ? err.message
        : reading
          ? 'The cluster didn’t answer'
          : 'The cluster didn’t answer, so this may or may not be done. Look at the list first'
      wrong(code, REASONS[code] ?? 'BadGateway', message)
    }
  }

  return (req, res, url) => {
    const [, ui, route, name, act, ...rest] = url.pathname.split('/')
    if (ui !== 'ui' || route !== 'model-servers') return false
    if (rest.length || (name !== undefined && !(ENTRY.test(name) && Object.hasOwn(ACTS, act ?? '')))) {
      sendStatus(res, 404, 'NotFound', 'There is nothing here')
      return true
    }
    const methods = name === undefined ? ['GET', 'POST'] : ['POST']
    if (!methods.includes(req.method)) {
      const allow = methods.join(', ')
      sendStatus(res, 405, 'MethodNotAllowed', `Only ${allow} is allowed here`, { allow })
      return true
    }
    answer(req, res, name, act).catch(() => {
      log('Model servers: a request ended without an answer')
      res.destroy()
    })
    return true
  }
}
