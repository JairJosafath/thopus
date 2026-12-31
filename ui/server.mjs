#!/usr/bin/env node
// Serves the built UI (dist/) and a read-only gateway to the Kubernetes API.
//
//   GET /healthz          200 "ok"
//   GET /k8s/<api path>   the Kubernetes API, as-is: lists, gets, single watches
//   GET /k8s-watch?...    several watches over one response (see watchMany)
//   GET /factory/health   the factory's components, node, agent sandboxes and last hour, summarized (health.mjs)
//   GET /downloads/thopus-session-linux-<amd64|arm64>
//                         the Session client, from downloads/ (the image builds it; #1151)
//   GET /downloads/SHA256SUMS
//                         its checksums, which the thopus-session feature verifies (#1175)
//   GET /...              files from dist/
//
//   GET /ui/session       whether actions are on, who makes them, who is signed in, and the writes
//   POST /ui/explorer     a question for the ontology engine about the context the page sends (explorer.mjs)
//   POST, PATCH /k8s/...  the writes of the action table (see ACTIONS)
//   GET /ui/login, GET /ui/callback, POST /ui/logout
//                         sign-in with OIDC, with UI_ACTIONS=oidc (oidc.mjs)
//   GET /ui/credentials, POST /ui/credentials/<name>
//                         the model keys, write-only, with UI_ACTIONS=oidc or
//                         account and UI_CREDENTIALS (credentials.mjs)
//   GET and POST /ui/model-servers, POST /ui/model-servers/<name>/...
//                         the model servers a person adds, with the same (model-servers.mjs)
//   GET and POST /ui/settings, POST and PATCH /ui/settings/<project>/...
//                         projects and their budgets, agents, Git hosts, environments,
//                         chats and alerts, and their write-only tokens, with UI_ACTIONS=oidc or
//                         account (settings.mjs); alerts with UI_ALERTS_URL too, the address tools send to
//   POST /ui/account/...  the built-in account's sign-in, with UI_ACTIONS=account (account.mjs)
//
// Read-only but for the action table's writes: GET reaches the API only under
// /apis/factory.thopus.io/. With actions off (UI_ACTIONS unset) the only writes
// are creating a Problem in a namespace that holds a Project, and a JSON patch
// on a Problem that appends a prompt at /spec/prompts/- (to a full list, the
// server retires the planned prompts past the newest ten in the same patch)
// or adds a boolean at /spec/paused, /spec/pauseRuns or both. With UI_ACTIONS=service-account (over port-forward) the table
// also takes design.md's UI actions: a Problem's and a Crew's settings, a
// change to a Problem's open context, a release re-run, a Unit's scaffold retry, its answer to the Standard's
// files left out (take or keep), where a Unit ships, what it promises, a Task from a goal, a Benchmark and a
// Standard's ref.
// With UI_ACTIONS=oidc every write needs a person signed in, and is made as them: Impersonate-User and Impersonate-Group, names the
// server takes from their ID token. Reads stay the UI's own. With
// UI_ACTIONS=account (over port-forward, on localhost alone) every write needs the
// built-in account's sign-in instead, and is made as thopus:owner. With these two the
// table also takes a person's word on a Task that waits for them: approve its
// spec or held change, or ask for changes (#574).
// Every other method on /k8s gets 405, every other write 403. The browser's
// own headers (cookies, Authorization, impersonation) never go upstream.
//
// Upstream, in order of preference:
//   K8S_API=http://127.0.0.1:8001   a `kubectl proxy`, or any API URL (no auth added)
//   in a Pod                        https://kubernetes.default.svc with the
//                                   ServiceAccount token and CA
//   otherwise                       http://127.0.0.1:8001
//
// No runtime dependencies: only Node's standard library, and the program of
// explorer.mjs.

import { existsSync, readFileSync } from 'node:fs'
import { readFile, stat } from 'node:fs/promises'
import http from 'node:http'
import https from 'node:https'
import path from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { isDeepStrictEqual } from 'node:util'
import { accountFromEnv, createAccount } from './account.mjs'
import { createCredentials, credentialsFromEnv } from './credentials.mjs'
import { createModelServers } from './model-servers.mjs'
import { createExplorer } from './explorer.mjs'
import { componentsFromEnv, createHealthHandler } from './health.mjs'
import { createOIDC, oidcFromEnv } from './oidc.mjs'
import { CHECKS_PATH, checksOps, choosesChecks, whyNotChecks } from './adopt.mjs'
import { PLANNER_PATH, plannerOps, setsPlanner, whyNotPlanner } from './planner.mjs'
import { SCHEDULE_FIELDS, scheduleActions } from './schedules.mjs'
import { alertsURLFromEnv } from './settings-alerts.mjs'
import { createSettings } from './settings.mjs'

const SERVICE_ACCOUNT_DIR = '/var/run/secrets/kubernetes.io/serviceaccount'

/** Only factory.thopus.io API group is reachable: the UI needs nothing else. */
const ALLOWED_PREFIX = '/apis/factory.thopus.io/'

/** The JSON patch paths the UI may write: append a prompt, and pause or resume a Problem or its running Tasks. */
const PROMPT_PATH = '/spec/prompts/-'
const CONTEXT_CHANGE_PATH = '/spec/contextChanges/-'
const PAUSED_PATH = '/spec/paused'
const PAUSE_RUNS_PATH = '/spec/pauseRuns'

/** Most bytes of a write's body; an idea is at most 4000 characters. */
const MAX_WRITE_BYTES = 64 * 1024

/** Who the API server records as writing the UI's changes. */
const FIELD_MANAGER = 'thopus-ui'

/** Most watches one /k8s-watch request may carry. */
const MAX_WATCHES = 32

/**
 * The files under /downloads/: the Session client the image builds for each
 * architecture (ui/Dockerfile), which a scaffolded devcontainer's thopus-session
 * feature fetches from the chart's default sessionBinaryURL (#1151), and the
 * SHA256SUMS over both, which the feature checks the download against (#1175).
 * Any other name is 404.
 */
export const DOWNLOADS = ['thopus-session-linux-amd64', 'thopus-session-linux-arm64', 'SHA256SUMS']

/** Request headers passed upstream. Everything else, auth and cookies included, is dropped. */
const FORWARDED_REQUEST_HEADERS = ['accept', 'user-agent']

/**
 * Response headers passed back to the browser. `warning` carries the API
 * server's deprecation notice for a request at a deprecated version (#1618),
 * which the project page shows.
 */
const FORWARDED_RESPONSE_HEADERS = ['content-type', 'cache-control', 'date', 'audit-id', 'warning']

const CONTENT_TYPES = {
  '.html': 'text/html; charset=utf-8',
  '.js': 'text/javascript; charset=utf-8',
  '.mjs': 'text/javascript; charset=utf-8',
  '.css': 'text/css; charset=utf-8',
  '.json': 'application/json; charset=utf-8',
  '.svg': 'image/svg+xml',
  '.png': 'image/png',
  '.ico': 'image/x-icon',
  '.woff': 'font/woff',
  '.woff2': 'font/woff2',
  '.txt': 'text/plain; charset=utf-8',
  '.map': 'application/json; charset=utf-8',
}

const SECURITY_HEADERS = {
  'x-content-type-options': 'nosniff',
  'referrer-policy': 'no-referrer',
  'x-frame-options': 'DENY',
  'content-security-policy':
    "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; font-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'self'; form-action 'none'",
}

/**
 * Works out where the Kubernetes API is and how to authenticate to it.
 * @param {Record<string, string | undefined>} env
 */
export function resolveUpstream(env = process.env, saDir = SERVICE_ACCOUNT_DIR) {
  if (env.K8S_API) {
    return { url: new URL(env.K8S_API), mode: 'K8S_API', token: () => undefined, ca: undefined }
  }
  const tokenFile = path.join(saDir, 'token')
  if (existsSync(tokenFile)) {
    const host = env.KUBERNETES_SERVICE_HOST
    const port = env.KUBERNETES_SERVICE_PORT || '443'
    const base = host ? `https://${host.includes(':') ? `[${host}]` : host}:${port}` : 'https://kubernetes.default.svc'
    // The kubelet rotates the token file, so re-read it now and then.
    let cached = { value: '', readAt: 0 }
    const token = () => {
      if (Date.now() - cached.readAt > 60_000) {
        cached = { value: readFileSync(tokenFile, 'utf8').trim(), readAt: Date.now() }
      }
      return cached.value
    }
    const caFile = path.join(saDir, 'ca.crt')
    return { url: new URL(base), mode: 'in-cluster', token, ca: existsSync(caFile) ? readFileSync(caFile) : undefined }
  }
  return { url: new URL('http://127.0.0.1:8001'), mode: 'default kubectl proxy', token: () => undefined, ca: undefined }
}

function send(res, status, body, headers = {}) {
  res.writeHead(status, { 'content-type': 'text/plain; charset=utf-8', ...SECURITY_HEADERS, ...headers })
  res.end(body)
}

/** A Kubernetes-style Status body, so the UI can show the reason. */
function sendStatus(res, code, reason, message, headers = {}) {
  const body = JSON.stringify({ kind: 'Status', apiVersion: 'v1', status: 'Failure', reason, message, code })
  send(res, code, `${body}\n`, { 'content-type': 'application/json', ...headers })
}

/**
 * True for an API path the UI may read: inside factory.thopus.io, plain characters
 * only (resource paths never need escapes, so no encoded slashes or dots), and
 * no "." or ".." segments.
 */
export function isAllowedApiPath(apiPath) {
  return (
    apiPath.startsWith(ALLOWED_PREFIX) &&
    /^[A-Za-z0-9._\-/]+$/.test(apiPath) &&
    !apiPath.split('/').some((segment) => segment === '.' || segment === '..')
  )
}

/**
 * One request to the API. `as`, a person signed in ({ user, groups }), makes
 * it a write as them: the UI's own credentials, impersonating.
 */
function upstreamRequest(upstream, apiPath, search, onResponse, { method = 'GET', contentType, as, accept } = {}) {
  const target = new URL(upstream.url)
  target.pathname = `${upstream.url.pathname.replace(/\/$/, '')}${apiPath}`
  target.search = search
  const headers = { accept: accept ?? 'application/json' }
  if (contentType) headers['content-type'] = contentType
  if (as) {
    headers['impersonate-user'] = as.user
    if (as.groups.length) headers['impersonate-group'] = as.groups
  }
  const token = upstream.token()
  if (token) headers.authorization = `Bearer ${token}`
  const client = target.protocol === 'https:' ? https : http
  return client.request(target, { method, headers, ca: upstream.ca }, onResponse)
}

/** Most bytes getJson reads; a cluster-wide pod list on a small cluster is far less. */
const MAX_JSON_BYTES = 32 * 1024 * 1024

/**
 * Reads one API path for the server itself (not for the browser, so not limited
 * to factory.thopus.io). Resolves to { status, body }.
 */
function getJson(upstream, apiPath) {
  return requestJson(upstream, apiPath)
}

/**
 * One request of the server's own to the API, with an optional JSON body.
 * Resolves to { status, body }.
 */
function requestJson(upstream, apiPath, { method = 'GET', search = '', contentType, body, as, accept } = {}) {
  return new Promise((resolve, reject) => {
    const options = { method, contentType: body === undefined ? undefined : contentType, as, accept }
    const req = upstreamRequest(
      upstream,
      apiPath,
      search,
      (upstreamRes) => {
        const chunks = []
        let size = 0
        upstreamRes.on('data', (chunk) => {
          size += chunk.length
          if (size > MAX_JSON_BYTES)
            return req.destroy(new Error(`${apiPath} answered more than ${MAX_JSON_BYTES} bytes`))
          chunks.push(chunk)
        })
        upstreamRes.on('end', () =>
          resolve({ status: upstreamRes.statusCode ?? 502, body: parseJson(Buffer.concat(chunks).toString('utf8')) }),
        )
        upstreamRes.on('error', reject)
      },
      options,
    )
    req.setTimeout(10_000, () => req.destroy(new Error(`${apiPath} took longer than 10 s`)))
    req.on('error', reject)
    // Node says how long a body is for every method but DELETE (#983).
    if (body !== undefined) req.setHeader('content-length', Buffer.byteLength(JSON.stringify(body)))
    req.end(body === undefined ? undefined : JSON.stringify(body))
  })
}

/** Reads a request's body, at most `limit` bytes; resolves to undefined past it. */
function readBody(req, limit) {
  return new Promise((resolve, reject) => {
    const chunks = []
    let size = 0
    let tooBig = false
    req.on('data', (chunk) => {
      size += chunk.length
      if (size > limit) tooBig = true
      else chunks.push(chunk)
    })
    req.on('end', () => resolve(tooBig ? undefined : Buffer.concat(chunks).toString('utf8')))
    req.on('error', reject)
  })
}

/** The media type of a request, without parameters such as charset. */
function mediaType(req) {
  return (req.headers['content-type'] ?? '').split(';')[0].trim().toLowerCase()
}

/** Host names the server always answers: a browser on this machine. */
const LOCAL_HOSTS = ['localhost', '127.0.0.1', '[::1]']

/**
 * The host names the server answers: localhost and the comma-separated names in
 * UI_ALLOWED_HOSTS (an Ingress's host, for example). Ports don't matter.
 */
export function allowedHostsFromEnv(env = process.env) {
  const extra = (env.UI_ALLOWED_HOSTS ?? '')
    .split(',')
    .map((name) => name.trim().toLowerCase())
    .filter(Boolean)
  return new Set([...LOCAL_HOSTS, ...extra])
}

/**
 * Where the Git hosts' in-cluster addresses open from a browser (#121):
 * GIT_PUBLIC_URLS holds comma-separated in-cluster=public pairs of
 * scheme://host[:port], such as
 * http://gitea.gitea.svc.cluster.local:3000=https://git.example.com. A pair
 * that isn't two http(s) addresses is left out, and said so.
 * @returns {{ from: string, to: string }[]}
 */
export function gitLinksFromEnv(env = process.env, log = (msg) => console.log(msg)) {
  const links = []
  for (const pair of (env.GIT_PUBLIC_URLS ?? '').split(',')) {
    if (!pair.trim()) continue
    const [from, to, extra] = pair.split('=').map((s) => s.trim().replace(/\/+$/, ''))
    if (extra === undefined && isOrigin(from) && isOrigin(to)) links.push({ from, to })
    else log(`GIT_PUBLIC_URLS: ignored ${JSON.stringify(pair)}, not in-cluster=public addresses`)
  }
  return links
}

/** True for scheme://host[:port] with an http or https scheme and nothing else. */
function isOrigin(value) {
  if (!value) return false
  try {
    const url = new URL(value)
    return (url.protocol === 'http:' || url.protocol === 'https:') && url.origin === value
  } catch {
    return false
  }
}

/**
 * True when the request's Host is one the server answers. A page on another
 * site that rebinds its name to this address (DNS rebinding) sends its own name
 * in Host, and in a matching Origin, so only the Host tells it apart.
 */
function isServedHost(req, allowed) {
  const host = req.headers.host
  if (!host) return false
  try {
    return allowed.has(new URL(`http://${host}`).hostname.toLowerCase())
  } catch {
    return false
  }
}

/** True when a browser sent the request from another site: its Origin names another host. */
function isCrossSite(req) {
  const origin = req.headers.origin
  if (!origin) return false
  try {
    return new URL(origin).host !== req.headers.host
  } catch {
    return true
  }
}

const isObject = (value) => typeof value === 'object' && value !== null && !Array.isArray(value)

/** A namespaced factory.thopus.io resource path: the collection, or one object with `one`. */
const resourcePath = (plural, one = false) =>
  new RegExp(
    `^/apis/factory\\.thopus\\.io/v1beta1/namespaces/([a-z0-9-]{1,63})/${plural}${one ? '/([a-z0-9.-]{1,253})' : ''}$`,
  )

const JSON_MEDIA = 'application/json'
const JSON_PATCH = 'application/json-patch+json'
const MERGE_PATCH = 'application/merge-patch+json'

/** True when value has the JSON type `type`: boolean, integer, string, array or object. */
function hasType(value, type) {
  if (type === 'integer') return Number.isInteger(value)
  if (type === 'array') return Array.isArray(value)
  if (type === 'object') return isObject(value)
  return typeof value === type
}

/**
 * A JSON patch of `add` operations, each on one of `fields` (path to JSON
 * type), no path twice. `add` sets a field whether or not it is there; a path
 * in `removable` may instead be a `remove`, which unsets it. Returns the
 * operations, or undefined for any other patch.
 */
function addsFields(fields, removable = []) {
  return (body) => {
    if (!Array.isArray(body) || body.length === 0 || body.length > Object.keys(fields).length) return undefined
    const paths = new Set()
    for (const op of body) {
      if (!isObject(op) || typeof op.path !== 'string' || !Object.hasOwn(fields, op.path) || paths.has(op.path)) {
        return undefined
      }
      const keys = Object.keys(op).sort().join()
      const adds = op.op === 'add' && keys === 'op,path,value' && hasType(op.value, fields[op.path])
      const removes = op.op === 'remove' && keys === 'op,path' && removable.includes(op.path)
      if (!adds && !removes) return undefined
      paths.add(op.path)
    }
    return body
  }
}

/** A merge patch setting exactly one annotation, `key`, to a string. Returns the patch, or undefined. */
function setsAnnotation(key) {
  return (body) => {
    const metadata = isObject(body) && Object.keys(body).join() === 'metadata' ? body.metadata : undefined
    const annotations =
      isObject(metadata) && Object.keys(metadata).join() === 'annotations' ? metadata.annotations : undefined
    const ok = isObject(annotations) && Object.keys(annotations).join() === key && typeof annotations[key] === 'string'
    return ok ? { metadata: { annotations: { [key]: annotations[key] } } } : undefined
  }
}

/**
 * A new object of `kind` in the path's namespace, its spec only of `specFields`
 * and with `fixed` values where given. Only its name (or generateName) and spec
 * go upstream: no labels, owners or finalizers. Returns it, or undefined.
 */
function createsObject(kind, specFields, fixed = {}) {
  return (body, namespace) => {
    if (!isObject(body) || body.apiVersion !== 'factory.thopus.io/v1beta1' || body.kind !== kind) return undefined
    const meta = isObject(body.metadata) ? body.metadata : {}
    if (meta.namespace !== undefined && meta.namespace !== namespace) return undefined
    if (specFields && !(isObject(body.spec) && Object.keys(body.spec).every((f) => specFields.includes(f)))) {
      return undefined
    }
    if (Object.entries(fixed).some(([f, value]) => body.spec?.[f] !== value)) return undefined
    const metadata = { namespace }
    if (typeof meta.name === 'string') metadata.name = meta.name
    if (typeof meta.generateName === 'string') metadata.generateName = meta.generateName
    return { apiVersion: body.apiVersion, kind, metadata, spec: body.spec }
  }
}

/**
 * A JSON patch approving a version at one spec.deploy entry: a `test` that the
 * entry at index N names a target (a string), then a `test` of the approval
 * the page showed, either the entry's approved as it was (a string) or, where
 * it had none, the whole entry as it was (its target, after and version, all
 * strings, and no approved), then its only write, an `add` of a string at
 * /spec/deploy/N/approved, the same N throughout. The tests keep a list
 * reordered since the page read it from approving another target, and a stale
 * page from taking back a newer approval, a first one too (#1461): JSON Patch
 * can't test that a member is missing, so that test is of the whole entry.
 * Returns the patch, or undefined.
 */
function approvesDeploy(body) {
  if (!Array.isArray(body) || body.length !== 3) return undefined
  const op = (o, name, field, valid = (v) => typeof v === 'string') => {
    if (!isObject(o) || o.op !== name || Object.keys(o).sort().join() !== 'op,path,value') return undefined
    if (!valid(o.value)) return undefined
    const m = typeof o.path === 'string' ? /^\/spec\/deploy\/(0|[1-9][0-9]?)(?:\/([a-z]+))?$/.exec(o.path) : null
    return m && m[2] === field ? m[1] : undefined
  }
  const entry = (v) =>
    isObject(v) &&
    typeof v.target === 'string' &&
    Object.entries(v).every(([k, f]) => ['target', 'after', 'version'].includes(k) && typeof f === 'string')
  const index = op(body[0], 'test', 'target')
  if (index === undefined || op(body[2], 'add', 'approved') !== index) return undefined
  return op(body[1], 'test', 'approved') === index || op(body[1], 'test', undefined, entry) === index ? body : undefined
}

/**
 * A JSON patch of the version one spec.deploy entry stays on (#994): a `test`
 * of the whole entry at index N as the page read it, then either an `add` of
 * its version and one of its approved, both the same string, or a `remove` of
 * the version the entry had. All on the same N. The one write goes back where
 * a version needs a person's yes, as whoever sends it may give that yes too;
 * an approval of another version is refused, so nothing is let in unseen. The
 * test keeps a stale page from undoing what somebody else chose or approved.
 * Returns the patch, or undefined.
 */
function keepsVersion(body) {
  if (!Array.isArray(body) || (body.length !== 2 && body.length !== 3)) return undefined
  const [test, ...writes] = body
  if (!isObject(test) || test.op !== 'test' || Object.keys(test).sort().join() !== 'op,path,value') return undefined
  const at = typeof test.path === 'string' ? /^\/spec\/deploy\/(?:0|[1-9][0-9]?)$/.exec(test.path)?.[0] : undefined
  const entry = test.value
  if (at === undefined || !isObject(entry) || typeof entry.target !== 'string') return undefined
  const known = ['target', 'after', 'version', 'approved']
  if (!Object.entries(entry).every(([k, v]) => known.includes(k) && typeof v === 'string')) return undefined
  if (writes.length === 1) {
    const [gone] = writes
    const removes = isObject(gone) && gone.op === 'remove' && gone.path === `${at}/version`
    return removes && Object.keys(gone).sort().join() === 'op,path' && entry.version ? body : undefined
  }
  const adds = (op, field) =>
    isObject(op) &&
    op.op === 'add' &&
    op.path === `${at}/${field}` &&
    Object.keys(op).sort().join() === 'op,path,value' &&
    typeof op.value === 'string' &&
    op.value !== ''
  const [version, approved] = writes
  return adds(version, 'version') && adds(approved, 'approved') && version.value === approved.value ? body : undefined
}

const DEPLOY_PATH = '/spec/deploy'
/** Most places a Unit ships to: the CRD's cap, held here too. */
const MAX_DEPLOYS = 5

/**
 * A JSON patch of where a Unit ships (#994): a `test` of the generation the
 * page read, then an `add` of the whole list at /spec/deploy, each entry only
 * a target and at most the target it goes after. An entry with a version or an
 * approval is refused: writeDeploy keeps the stored ones, so nobody approves
 * or pins a version this way. The CRD judges the order and the names.
 * Returns the patch, or undefined.
 */
function setsDeploy(body) {
  if (!Array.isArray(body) || body.length !== 2) return undefined
  const [first, second] = body
  const is = (op, name, path) =>
    isObject(op) && op.op === name && op.path === path && Object.keys(op).sort().join() === 'op,path,value'
  if (!is(first, 'test', GENERATION_PATH) || !Number.isInteger(first.value) || first.value < 1) return undefined
  if (!is(second, 'add', DEPLOY_PATH) || !Array.isArray(second.value)) return undefined
  const entry = (e) =>
    isObject(e) &&
    typeof e.target === 'string' &&
    Object.entries(e).every(([k, v]) => ['target', 'after'].includes(k) && typeof v === 'string')
  return second.value.length <= MAX_DEPLOYS && second.value.every(entry) ? body : undefined
}

/**
 * Forwards a patch checked by setsDeploy with each entry's version and
 * approved as the Unit holds them now. The generation guards them: it moves
 * on every write of the spec, an approval included, and on none of the
 * operator's status writes, which come too often for a resourceVersion to be
 * the test (#272). One that moved is a Conflict, before the write or during it.
 */
async function writeDeploy(args) {
  const { res, upstream, log, apiPath, namespace, name, body, as, dryRun } = args
  const [test, { value: wanted }] = body
  const changed = () =>
    sendStatus(
      res,
      409,
      'Conflict',
      `Unit ${namespace}/${name} changed since this page showed it, so nothing was saved: ` +
        'look at where it goes now and make the change again',
    )
  const current = await requestJson(upstream, apiPath)
  if (current.status !== 200) return send(res, current.status, `${JSON.stringify(current.body)}\n`, JSON_TYPE)
  if (current.body?.metadata?.generation !== test.value) return changed()
  const stored = current.body.spec?.deploy ?? []
  const value = wanted.map(({ target, after }) => {
    const { version, approved } = stored.find((e) => e.target === target) ?? {}
    return { target, ...(after && { after }), ...(version && { version }), ...(approved && { approved }) }
  })
  if (!dryRun) log(`Setting where Unit ${namespace}/${name} ships${by(as)}`)
  const patch = [test, { op: 'add', path: DEPLOY_PATH, value }]
  const answer = await writeUpstream(upstream, 'PATCH', apiPath, JSON_PATCH, patch, as, dryRun)
  if (answer.status === 422) {
    // The API server's refusal of a failed test doesn't say that the object changed.
    const now = await requestJson(upstream, apiPath)
    if (now.status === 200 && now.body?.metadata?.generation !== test.value) return changed()
  }
  return sendAnswer(res, answer)
}

/** At most this many numbers in an entry's accepted or declined: the CRD's cap, held here too. */
const MAX_ANSWERED = 200
/** The largest number the CRD's int32 takes. */
const MAX_INT32 = 2147483647

/**
 * A JSON patch answering one item of a request source (#163): a `test` of the
 * whole entry at /spec/requestSources/N as the page read it, an object with a
 * name, then one or two writes, each on that same N's `accepted` or `declined`,
 * none twice: an `add` of a list of 1 to 200 different positive int32s, or a
 * `remove` of a list the tested entry has. No other path, operation, key or
 * type passes, so no other field of the entry, no entry added, removed or
 * moved. N is one digit (the CRD keeps at most ten sources), so no leading zero,
 * `-`, escape or sign passes, and every path is compared whole as a string,
 * never parsed.
 * Returns the patch, or undefined. Whether the test matches the stored Problem
 * is writeSourceAnswer's, which has read it.
 */
function answersSourceRequest(body) {
  if (!Array.isArray(body) || body.length < 2 || body.length > 3) return undefined
  const [first, ...writes] = body
  if (!isObject(first) || Object.keys(first).sort().join() !== 'op,path,value' || first.op !== 'test') return undefined
  if (typeof first.path !== 'string' || !/^\/spec\/requestSources\/[0-9]$/.test(first.path)) return undefined
  if (!isObject(first.value) || typeof first.value.name !== 'string') return undefined
  const done = new Set()
  for (const op of writes) {
    if (!isObject(op) || typeof op.path !== 'string') return undefined
    const field = [`${first.path}/accepted`, `${first.path}/declined`].indexOf(op.path)
    if (field < 0 || done.has(op.path)) return undefined
    const keys = Object.keys(op).sort().join()
    if (op.op === 'add' && keys === 'op,path,value') {
      const list = op.value
      const numbers =
        Array.isArray(list) &&
        list.length >= 1 &&
        list.length <= MAX_ANSWERED &&
        list.every((n) => Number.isInteger(n) && n >= 1 && n <= MAX_INT32) &&
        new Set(list).size === list.length
      if (!numbers) return undefined
    } else if (op.op === 'remove' && keys === 'op,path') {
      if (!Object.hasOwn(first.value, ['accepted', 'declined'][field])) return undefined
    } else {
      return undefined
    }
    done.add(op.path)
  }
  return body
}

/** Where the API server keeps an object's generation, which only a write of its spec moves. */
const GENERATION_PATH = '/metadata/generation'

/** What the CRD allows as a source's name, a DNS label: nothing a JSON encoder escapes. */
const SOURCE_NAME = /^[a-z0-9]([-a-z0-9]*[a-z0-9])?$/

/**
 * Forwards a patch checked by answersSourceRequest once the test's entry is the
 * one the Problem holds at that place now, compared with the stored Problem, never
 * with what the request says about itself. Another entry there, or an entry
 * changed since the page read it, is refused as a Conflict saying so and
 * nothing is written.
 *
 * What goes upstream is not the page's test of the whole entry. The API server
 * compares a string of the stored object byte for byte, and its encoder writes
 * `&`, `<`, `>` and U+2028 as escapes that this server's does not, so a test
 * carrying a label such as `R&D` would fail there every time (#163). Upstream
 * gets a test of the entry's name, which the CRD holds to a DNS label, and of
 * each of accepted and declined the stored entry has, which are numbers: no
 * free text of the entry goes upstream, so the encoders agree, and a change
 * landing between the read and the write is refused by the API server. A list
 * the entry does not have yet cannot be tested, as JSON Patch has no test of
 * an absent value: an answer that adds one tests the Problem's
 * metadata.generation as read instead (#272), so two first answers to the
 * same list landing together conflict there, and the second is refused rather
 * than replacing the first. The generation moves on every write of the spec
 * and on no write of the status, so the operator's status writes in between
 * trip nothing; a test of the resourceVersion would fail on each of them.
 * A Problem without a generation fails closed.
 */
async function writeSourceAnswer(args) {
  const { res, upstream, apiPath, namespace, name, body } = args
  const current = await requestJson(upstream, apiPath)
  if (current.status !== 200) return send(res, current.status, `${JSON.stringify(current.body)}\n`, JSON_TYPE)
  const sources = current.body?.spec?.requestSources
  const at = body[0].path
  const stored = Array.isArray(sources) ? sources[Number(at.split('/').pop())] : undefined
  if (!isDeepStrictEqual(stored, body[0].value)) {
    return sendStatus(
      res,
      409,
      'Conflict',
      `Problem ${namespace}/${name}'s request source ${JSON.stringify(body[0].value.name)} is not as this page showed it, ` +
        'so nothing was saved: check it as it is now and answer again',
    )
  }
  const tests = [{ op: 'test', path: `${at}/name`, value: stored.name }]
  for (const field of ['accepted', 'declined']) {
    if (!Object.hasOwn(stored, field)) continue
    const list = stored[field]
    if (!Array.isArray(list) || !list.every(Number.isInteger)) return refuseSourceAnswer(res, namespace, name)
    tests.push({ op: 'test', path: `${at}/${field}`, value: list })
  }
  if (!SOURCE_NAME.test(stored.name)) return refuseSourceAnswer(res, namespace, name)
  const first = body.slice(1).some((op) => op.op === 'add' && !Object.hasOwn(stored, op.path.split('/').pop()))
  if (first) {
    const generation = current.body?.metadata?.generation
    if (!Number.isInteger(generation) || generation < 1) return refuseSourceAnswer(res, namespace, name)
    tests.push({ op: 'test', path: GENERATION_PATH, value: generation })
  }
  return forwardPatch({ ...args, body: [...tests, ...body.slice(1)] })
}

/** The refusal of an entry the CRD would not hold: its name or lists are not what this server can test safely. */
function refuseSourceAnswer(res, namespace, name) {
  return sendStatus(
    res,
    403,
    'Forbidden',
    `Problem ${namespace}/${name} holds a request source this server cannot test safely, so nothing was saved`,
  )
}

/**
 * The UI's writes, checked before anything reaches the API (design.md, UI
 * actions). Each entry is one request: a method, a path, a content type and a
 * check of the body, which returns what goes upstream or undefined. The check
 * is of the body's shape, not its values: limits and enums are the CRD's, and
 * the API server's answer, a refusal included, goes back to the browser as-is.
 * In the cluster RBAC refuses the rest too.
 *
 * With actions off (`actions: false`) only the entries marked `always`, the
 * Problem writes the UI has always made, and the Problem's settings narrowed to
 * spec.paused and spec.pauseRuns.
 */
const PROBLEM_SETTINGS = {
  '/spec/paused': 'boolean',
  '/spec/pauseRuns': 'boolean',
  '/spec/autopilot': 'string',
  '/spec/parallel': 'integer',
  '/spec/dailyBudgetUSD': 'integer',
  '/spec/releases': 'array',
}
const RELEASES_PATH = '/spec/releases'
const DAILY_BUDGET_PATH = '/spec/dailyBudgetUSD'
const SCHEDULE_PATH = '/spec/schedules/-'
const PUBLISH_PATH = '/spec/publishReleases'
const RV_PATH = '/metadata/resourceVersion'

/**
 * A JSON patch of one operation, the `add` of one schedule at the end of
 * /spec/schedules: an object of name, cron, timeZone and goal, each a string
 * where given. Returns that operation, or undefined. One that is there is
 * changed or removed by a write of schedules.mjs.
 */
function addsSchedule(body) {
  if (!Array.isArray(body) || body.length !== 1 || !addsFields({ [SCHEDULE_PATH]: 'object' })(body)) return undefined
  const fields = Object.entries(body[0].value)
  return fields.every(([k, v]) => SCHEDULE_FIELDS.includes(k) && typeof v === 'string') ? body[0] : undefined
}

/** What a page says of a context change; who sends it is the server's to add. */
const CONTEXT_CHANGE_FIELDS = ['id', 'read', 'text']

/** A JSON patch that appends one change to a Problem's open context. Returns its operation, or undefined. */
function addsContextChange(body) {
  if (!Array.isArray(body) || body.length !== 1 || !addsFields({ [CONTEXT_CHANGE_PATH]: 'object' })(body)) {
    return undefined
  }
  const { value } = body[0]
  const whole = Object.keys(value).sort().join() === CONTEXT_CHANGE_FIELDS.join()
  return whole && Object.values(value).every((v) => typeof v === 'string') ? body[0] : undefined
}

/**
 * `check` over a JSON patch that may start with a test of the object's
 * resourceVersion, which an operation on one of `guarded` needs. Those set a
 * whole list or object, so without it a write worked out from a stale object
 * would silently drop what someone else changed meanwhile.
 */
function testsVersion(check, guarded) {
  return (body) => {
    if (!Array.isArray(body)) return undefined
    const [first, ...rest] = body
    const tested =
      isObject(first) &&
      Object.keys(first).sort().join() === 'op,path,value' &&
      first.op === 'test' &&
      first.path === RV_PATH &&
      typeof first.value === 'string' &&
      first.value !== ''
    const ops = check(tested ? rest : body)
    if (!ops) return undefined
    if (!tested && ops.some((op) => guarded.includes(op.path))) return undefined
    return body
  }
}

/** Where a Problem's `spec.releases` or a Crew's `spec.publishReleases` sends which token: a key for each, of the part too. */
const releasePlaces = (value) =>
  (Array.isArray(value) ? value : [value])
    .filter((entry) => isObject(entry) && entry.github !== undefined)
    .map(({ unit, github }) => JSON.stringify([unit, github?.repository, github?.tokenSecretRef?.name]))

/**
 * Forwards a patch checked by testsVersion. With a test of its
 * resourceVersion, an object of `kind` that has changed since is refused as a
 * Conflict saying so; the test goes upstream too, so a change landing between
 * the read and the write is refused by the API server. A repository or token
 * Secret in the patch's `field` that the stored object doesn't have there is a
 * setting (refuseGuard); policy tokens-go-where-settings-say decides again.
 */
function writeTested(kind, resource, field) {
  return async (args) => {
    const { res, upstream, apiPath, namespace, name, body } = args
    if (body[0].op === 'test') {
      const current = await requestJson(upstream, apiPath)
      if (current.status !== 200) return send(res, current.status, `${JSON.stringify(current.body)}\n`, JSON_TYPE)
      const now = current.body?.metadata?.resourceVersion
      if (now !== body[0].value) {
        return sendStatus(
          res,
          409,
          'Conflict',
          `${kind} ${namespace}/${name} changed since this page showed it, so nothing was saved: ` +
            'check its settings as they are now and make the change again',
        )
      }
      const kept = new Set(releasePlaces(current.body?.spec?.[field.split('/').pop()]))
      const next = body.filter((op) => op.path === field).flatMap((op) => releasePlaces(op.value))
      if (next.some((place) => !kept.has(place))) {
        const refused = await refuseGuard(args, resource, 'where releases go')
        if (refused) return sendAnswer(res, refused)
      }
    }
    return forwardPatch(args)
  }
}

/** The fields a Benchmark the UI starts may set (docs/plans/done/harness-choice.md, step 11): no scorerRefs, nothing else. */
const BENCHMARK_FIELDS = ['unitRef', 'base', 'goals', 'variants', 'repetitions', 'parallel', 'budgetUSD']
const VARIANT_FIELDS = ['name', 'implementerRef', 'reviewerRef', 'verifierRef']
/** A Benchmark's base: a full commit, never a branch or a tag. */
const FULL_COMMIT = /^[0-9a-f]{40}$/

/** True when value is exactly { name: <string> }, a LocalRef with nothing else. */
const isRef = (value) => isObject(value) && Object.keys(value).join() === 'name' && typeof value.name === 'string'

/**
 * A new Benchmark from a Unit's page (createsObject's name and spec only),
 * held to the form's fields all the way down: the unitRef, a base that is a
 * full commit, a list of goals each exactly a goal (a string) or an issue (an
 * integer), a list of variants each a name, an implementerRef and an optional
 * reviewerRef and verifierRef (each exactly a name), integers for repetitions
 * and parallel where given, and a budgetUSD, an integer, always. No other
 * field at any depth, so no scorerRefs and no Agent: an Agent is picked by
 * name, never made or changed. The CRD judges the values (lengths, counts,
 * ranges, a name used twice). Returns the object, or undefined.
 */
function createsBenchmark(body, namespace) {
  const created = createsObject('Benchmark', BENCHMARK_FIELDS)(body, namespace)
  const spec = created?.spec
  if (!isObject(spec) || !isRef(spec.unitRef)) return undefined
  if (typeof spec.base !== 'string' || !FULL_COMMIT.test(spec.base)) return undefined
  if (!Number.isInteger(spec.budgetUSD)) return undefined
  for (const field of ['repetitions', 'parallel']) {
    if (Object.hasOwn(spec, field) && !Number.isInteger(spec[field])) return undefined
  }
  const goal = (g) =>
    isObject(g) &&
    Object.keys(g).length === 1 &&
    ((Object.hasOwn(g, 'goal') && typeof g.goal === 'string') ||
      (Object.hasOwn(g, 'issue') && Number.isInteger(g.issue)))
  const variant = (v) =>
    isObject(v) &&
    Object.keys(v).every((k) => VARIANT_FIELDS.includes(k)) &&
    typeof v.name === 'string' &&
    isRef(v.implementerRef) &&
    ['reviewerRef', 'verifierRef'].every((k) => !Object.hasOwn(v, k) || isRef(v[k]))
  if (!Array.isArray(spec.goals) || !spec.goals.every(goal)) return undefined
  if (!Array.isArray(spec.variants) || !spec.variants.every(variant)) return undefined
  return created
}

/**
 * The two words a person says of a Task that waits for them (design.md,
 * Spec): approve the commit it waits at, or ask for changes to it. The
 * admission policy (config/policy/task_chat_annotations_policy.yaml) takes
 * each only from a person, never a system: identity such as this UI's
 * ServiceAccount, and only with its -by naming the writer; the operator
 * counts it as that person's (model.ChatSpecVerdict).
 */
const APPROVE_SPEC = 'factory.thopus.io/approve-spec'
const SPEC_CHANGES = 'factory.thopus.io/spec-changes'
/** A commit as status.commit holds it: full, SHA-1 or SHA-256. */
const TASK_COMMIT = /^(?:[0-9a-f]{40}|[0-9a-f]{64})$/
/** Most characters of the changes a person asks for, as for an idea. */
const MAX_CHANGES = 4000

/**
 * A merge patch of exactly one of the two words on a Task, its value
 * well-formed: a full commit for an approval; a full commit, one space and
 * the changes (not blank, at most MAX_CHANGES characters) for a request for
 * changes. No -by: the server names the writer itself. Returns { key,
 * commit, value }, or undefined.
 */
function setsTaskWord(body) {
  for (const key of [APPROVE_SPEC, SPEC_CHANGES]) {
    const patch = setsAnnotation(key)(body)
    if (!patch) continue
    const value = patch.metadata.annotations[key]
    if (key === APPROVE_SPEC) return TASK_COMMIT.test(value) ? { key, commit: value, value } : undefined
    const space = value.indexOf(' ')
    const commit = value.slice(0, space)
    const text = value.slice(space + 1)
    const ok = space > 0 && TASK_COMMIT.test(commit) && text.trim() !== '' && text.length <= MAX_CHANGES
    return ok ? { key, commit, value } : undefined
  }
  return undefined
}

/**
 * Writes a person's word on a Task, as them: only for someone signed in, and
 * only while the Task waits for a person at the commit the word names, which
 * the server reads first, so a page that showed an older round is refused as
 * a Conflict rather than leave a word the operator ignores. The patch
 * carries the word and its -by, the user the write impersonates, which the
 * admission policy holds it to.
 */
async function writeTaskWord({ res, upstream, log, apiPath, namespace, name, body: word, as }) {
  if (!as) return sendStatus(res, 403, 'Forbidden', 'Only a person signed in approves or asks for changes')
  const current = await requestJson(upstream, apiPath)
  if (current.status !== 200) return send(res, current.status, `${JSON.stringify(current.body)}\n`, JSON_TYPE)
  const status = current.body?.status ?? {}
  if (status.phase !== 'AwaitingApproval' || status.commit !== word.commit) {
    return sendStatus(
      res,
      409,
      'Conflict',
      `Task ${namespace}/${name} no longer waits for a person at commit ${word.commit.slice(0, 7)}, ` +
        'so nothing was saved: look at it as it is now',
    )
  }
  const what = word.key === APPROVE_SPEC ? 'Approving' : 'Asking for changes to'
  log(`${what} Task ${namespace}/${name} at ${word.commit.slice(0, 7)}${by(as)}`)
  const patch = { metadata: { annotations: { [word.key]: word.value, [`${word.key}-by`]: as.user } } }
  return forwardWrite(res, upstream, 'PATCH', apiPath, MERGE_PATCH, patch, as)
}

/** A person's answer to a template that agents drafted (spec.templateAnswer): to these files, Yes or No. */
const DRAFT_DIGEST = /^sha256:[0-9a-f]{64}$/
/** The states of status.draft in which the operator takes an answer: a No may still become a Yes. */
const DRAFT_ANSWERABLE = ['Waiting', 'Declined']

/** A merge patch of exactly spec.templateAnswer, whole and well-formed. Returns the answer, or undefined. */
function answersTemplate(body) {
  const only = (value, key) => (isObject(value) && Object.keys(value).join() === key ? value[key] : undefined)
  const said = only(only(body, 'spec'), 'templateAnswer')
  if (!isObject(said) || Object.keys(said).sort().join() !== 'answer,digest') return undefined
  const { digest, answer } = said
  const ok = typeof digest === 'string' && DRAFT_DIGEST.test(digest) && (answer === 'Yes' || answer === 'No')
  return ok ? { digest, answer } : undefined
}

/**
 * Writes a person's answer about a drafted template, as them: only for
 * someone signed in (the admission policy
 * config/policy/template_answer_policy.yaml takes it from no ServiceAccount),
 * and only while those files wait for one, which the server reads first, so a
 * page that showed an older draft is refused as a Conflict rather than leave
 * an answer the operator ignores.
 */
async function writeTemplateAnswer({ res, upstream, log, apiPath, namespace, name, body: said, as }) {
  if (!as) return sendStatus(res, 403, 'Forbidden', 'Only a person signed in answers about a template')
  const current = await requestJson(upstream, apiPath)
  if (current.status !== 200) return send(res, current.status, `${JSON.stringify(current.body)}\n`, JSON_TYPE)
  const draft = current.body?.status?.draft
  if (draft?.digest !== said.digest || !DRAFT_ANSWERABLE.includes(draft.state)) {
    return sendStatus(
      res,
      409,
      'Conflict',
      `The template of Problem ${namespace}/${name} that the page showed no longer waits for an answer, ` +
        'so nothing was saved: look at it as it is now',
    )
  }
  log(`Answering ${said.answer} about the template of Problem ${namespace}/${name}${by(as)}`)
  return forwardWrite(res, upstream, 'PATCH', apiPath, MERGE_PATCH, { spec: { templateAnswer: said } }, as)
}

const APPROVAL_PATH = '/spec/crewDefaults/approval'
const CREW_APPROVAL_PATH = '/spec/approval'
/** Most rules an app or a crew has, and most paths or labels one rule names: the CRD's caps, held here too. */
const MAX_APPROVAL_RULES = 16
const REVIEWS = '/apis/authorization.k8s.io/v1/selfsubjectaccessreviews'

/** Whether `rule` is an approval rule with no field but the four there are. The CRD judges what they say. */
function isApprovalRule(rule) {
  const list = (v) => Array.isArray(v) && v.length <= MAX_APPROVAL_RULES && v.every((i) => typeof i === 'string')
  const is = {
    paths: list,
    labels: list,
    changedLinesOver: (v) => Number.isInteger(v) && v >= 1 && v <= MAX_INT32,
    require: (v) => ['Person', 'Reviewer', 'None'].includes(v),
  }
  return (
    isObject(rule) &&
    Object.hasOwn(rule, 'require') &&
    Object.entries(rule).every(([k, v]) => Object.hasOwn(is, k) && is[k](v))
  )
}

/** Whether `list` is a list of approval rules, within the CRD's cap. */
const isApproval = (list) => Array.isArray(list) && list.length <= MAX_APPROVAL_RULES && list.every(isApprovalRule)

/**
 * A JSON patch of an app's or a crew's approval rules (#994), at `path`: a
 * `test` of the whole list as the page read it ([] for none), then an `add` of
 * the whole new list, which differs from it. No other path or operation passes,
 * and no other field in a rule: one this server doesn't know is refused, never
 * dropped. Returns the patch, or undefined.
 */
function setsApproval(path) {
  return (body) => {
    if (!Array.isArray(body) || body.length !== 2) return undefined
    const is = (op, name) =>
      isObject(op) &&
      op.op === name &&
      op.path === path &&
      Object.keys(op).sort().join() === 'op,path,value' &&
      isApproval(op.value)
    const [test, set] = body
    return is(test, 'test') && is(set, 'add') && !isDeepStrictEqual(test.value, set.value) ? body : undefined
  }
}

const INHERITED_PATH = '/spec/inheritedApproval'
/** Most lists of rules a Crew inherits: the CRD's cap, held here too. */
const MAX_INHERITED = 32

/** Whether `list` is what a Crew has of the rules that came with other parts' code, each with the Crew they were of. */
function isInherited(list) {
  const entry = (e) =>
    isObject(e) &&
    Object.keys(e).sort().join() === 'approval,crew' &&
    typeof e.crew === 'string' &&
    isApproval(e.approval) &&
    e.approval.length > 0
  return Array.isArray(list) && list.length <= MAX_INHERITED && list.every(entry)
}

/**
 * A JSON patch that takes away rules a Crew inherited: a `test` of the whole
 * list as the page read it, then an `add` of what is left of it, in the same
 * order. A page never adds one, nor changes one. Returns the patch, or undefined.
 */
function takesInherited(body) {
  if (!Array.isArray(body) || body.length !== 2) return undefined
  const is = (op, name) =>
    isObject(op) &&
    op.op === name &&
    op.path === INHERITED_PATH &&
    Object.keys(op).sort().join() === 'op,path,value' &&
    isInherited(op.value)
  const [test, set] = body
  if (!is(test, 'test') || !is(set, 'add') || set.value.length >= test.value.length) return undefined
  let kept = 0
  for (const entry of test.value) if (isDeepStrictEqual(entry, set.value[kept])) kept++
  return kept === set.value.length ? body : undefined
}

/** Most labels a Crew sends to other agents: the CRD's cap, held here too. */
const MAX_ROUTES = 20
const ROUTE_AGENTS = ['implementer', 'reviewer', 'verifier']

/** Whether `list` is a Crew's table of labels, each with at least one of the agents it goes to, by name. */
function isRoutes(list) {
  const route = (r) =>
    isObject(r) &&
    typeof r.label === 'string' &&
    Object.keys(r).length > 1 &&
    Object.entries(r).every(([k, v]) => k === 'label' || (ROUTE_AGENTS.includes(k) && isRef(v)))
  return Array.isArray(list) && list.length <= MAX_ROUTES && list.every(route)
}

/** What a page chooses of a Crew's helpers (#994), and what each may be. An Agent goes by its name alone. */
const CREW_CHOICES = {
  '/spec/triager': isRef,
  '/spec/specWriter': isRef,
  '/spec/specApproval': (v) => v === 'Person' || v === 'Reviewer',
  '/spec/verifier': isRef,
  '/spec/routes': isRoutes,
}

const isWord = (v) => typeof v === 'string' && v !== ''

/** What a page chooses of what a Unit promises (#994): every field the CRD has in spec.operations, and no other. */
const PROMISES = {
  '/spec/operations/backups/retentionDays': Number.isInteger,
  '/spec/operations/backups/copyToRegion': isWord,
  '/spec/operations/recovery/rpo': isWord,
  '/spec/operations/recovery/rto': isWord,
  '/spec/operations/alerts/email': isWord,
}

/**
 * A JSON patch of some of `choices`, a table of paths and what each may be,
 * such as who helps a Crew (#994): for each path it changes a `test` of the
 * value the page read, null for none, and then an `add` of another value or a
 * `remove`. All the tests come first, then the changes, in the same order; no
 * path twice, and no other path. Returns the patch, or undefined.
 */
const setsChoices = (choices) => (body) => {
  if (!Array.isArray(body) || !body.length || body.length % 2) return undefined
  const half = body.length / 2
  const paths = body.slice(0, half).map((op) => (isObject(op) ? op.path : undefined))
  if (new Set(paths).size !== half || !paths.every((p) => typeof p === 'string' && Object.hasOwn(choices, p)))
    return undefined
  const pair = (path, i) => {
    const [test, set] = [body[i], body[half + i]]
    const is = choices[path]
    if (test.op !== 'test' || Object.keys(test).sort().join() !== 'op,path,value') return false
    if (test.value !== null && !is(test.value)) return false
    if (!isObject(set) || set.path !== path) return false
    if (set.op === 'remove') return Object.keys(set).sort().join() === 'op,path' && test.value !== null
    const adds = set.op === 'add' && Object.keys(set).sort().join() === 'op,path,value' && is(set.value)
    return adds && !isDeepStrictEqual(test.value, set.value)
  }
  return paths.every(pair) ? body : undefined
}

/**
 * Why `as` may not change who guards an app, as a status and a body, or
 * undefined when they may: it takes a person signed in who may change the
 * project's settings, and the object itself. The policy
 * config/policy/settings_approval_policy.yaml holds the rules in the cluster;
 * asked here first, the refusal is in words.
 */
async function refuseGuard({ upstream, namespace, name, as }, resource, what) {
  const refused = (message) => ({
    status: 403,
    body: { kind: 'Status', apiVersion: 'v1', status: 'Failure', reason: 'Forbidden', code: 403, message },
  })
  if (!as) return refused(`Only a person signed in says ${what}`)
  const asked = await Promise.all(
    [
      { group: 'ui.thopus.io', resource: 'settings', verb: 'use', namespace },
      { group: 'factory.thopus.io', resource, verb: 'patch', namespace, name },
    ].map((resourceAttributes) =>
      requestJson(upstream, REVIEWS, {
        method: 'POST',
        contentType: JSON_MEDIA,
        as,
        body: { apiVersion: 'authorization.k8s.io/v1', kind: 'SelfSubjectAccessReview', spec: { resourceAttributes } },
      }),
    ),
  )
  const failed = asked.find((answer) => answer.status !== 201 && answer.status !== 200)
  if (failed) return failed
  const [settings, objects] = asked.map((answer) => answer.body?.status?.allowed === true)
  if (settings && objects) return undefined
  const why = settings
    ? 'You may change the settings of this project, but not its apps'
    : `Only someone who may change the settings of this project says ${what}`
  return refused(`${why}, so nothing was saved. Whoever installed thopus gives that right`)
}

/**
 * Writes what `change` makes of the stored object, or undefined where that isn't
 * what the page read any more, which is a Conflict: a stale page never undoes
 * what somebody else set. The page's tests don't go upstream: a path or a label
 * with `&` in it would fail there every time (writeSourceAnswer). A test of the
 * generation does, for what lands in between; when it was another field that
 * changed, as a prompt that somebody added, it is tried again.
 */
async function writeAsRead({ res, upstream, log, apiPath, as, dryRun }, change, doing, changed) {
  const TRIES = 5
  for (let left = TRIES; left > 0; left--) {
    const current = await requestJson(upstream, apiPath)
    if (current.status !== 200) return sendAnswer(res, current)
    const generation = current.body?.metadata?.generation
    const ops = Number.isInteger(generation) ? change(current.body) : undefined
    if (!ops) break
    if (!dryRun) log(`${doing}${by(as)}`)
    const patch = [{ op: 'test', path: GENERATION_PATH, value: generation }, ...ops]
    const answer = await writeUpstream(upstream, 'PATCH', apiPath, JSON_PATCH, patch, as, dryRun)
    if (answer.status !== 422) return sendAnswer(res, answer)
    // The API server's refusal of a failed test doesn't say that the object changed.
    const now = await requestJson(upstream, apiPath)
    if (now.status !== 200 || now.body?.metadata?.generation === generation) return sendAnswer(res, answer)
  }
  return sendStatus(
    res,
    409,
    'Conflict',
    `${changed} changed since this page showed it, so nothing was saved: ` +
      'look at it as it is now and make the change again',
  )
}

/** Writes an app's approval rules, as the person signed in: they say who guards the app. */
async function writeApproval(args) {
  const { res, namespace, name, body } = args
  const [{ value: seen }, { value: wanted }] = body
  const refused = await refuseGuard(args, 'problems', 'what waits for a person')
  if (refused) return sendAnswer(res, refused)
  const change = ({ spec }) => {
    const defaults = spec?.crewDefaults
    if (!isDeepStrictEqual(defaults?.approval ?? [], seen)) return undefined
    if (!wanted.length) return [{ op: 'remove', path: APPROVAL_PATH }]
    return defaults
      ? [{ op: 'add', path: APPROVAL_PATH, value: wanted }]
      : [{ op: 'add', path: '/spec/crewDefaults', value: { approval: wanted } }]
  }
  const doing = `Setting what waits for a person in Problem ${namespace}/${name}`
  return writeAsRead(args, change, doing, `What waits for you in ${name}`)
}

/**
 * Why no app of the namespace can be planned by the agent named so, as a status and a body, or undefined when one can.
 */
async function refusePlanner(upstream, namespace, name, nothing) {
  const agents = await requestJson(upstream, `/apis/factory.thopus.io/v1beta1/namespaces/${namespace}/agents`)
  if (agents.status !== 200) return agents
  const why = whyNotPlanner(agents.body?.items ?? [], name, namespace)
  if (!why) return undefined
  const message = `${why}, so nothing was ${nothing}: choose an agent that can plan`
  return {
    status: 422,
    body: { kind: 'Status', apiVersion: 'v1', status: 'Failure', reason: 'Invalid', code: 422, message },
  }
}

/** Names another planner for an app, as the person signed in: the agents an app works with are its settings. */
async function writePlanner(args) {
  const { res, upstream, namespace, name, body } = args
  const [{ value: seen }, { value: wanted }] = body
  const refused =
    (await refuseGuard(args, 'problems', 'which agent plans')) ??
    (await refusePlanner(upstream, namespace, wanted.name, 'saved'))
  if (refused) return sendAnswer(res, refused)
  const doing = `Setting the planner of Problem ${namespace}/${name} to ${wanted.name}`
  return writeAsRead(args, ({ spec }) => plannerOps(spec, seen, wanted), doing, `Who plans ${name}`)
}

/**
 * Writes one Crew's own approval rules, as the person signed in. An empty list
 * takes them away: a Crew that an app made then follows the app's again.
 */
async function writeCrewApproval(args) {
  const { res, namespace, name, body } = args
  const [{ value: seen }, { value: wanted }] = body
  const refused = await refuseGuard(args, 'crews', 'what waits for a person')
  if (refused) return sendAnswer(res, refused)
  const change = ({ spec }) => {
    if (!isDeepStrictEqual(spec?.approval ?? [], seen)) return undefined
    return [
      wanted.length
        ? { op: 'add', path: CREW_APPROVAL_PATH, value: wanted }
        : { op: 'remove', path: CREW_APPROVAL_PATH },
    ]
  }
  const doing = `Setting what waits for a person in Crew ${namespace}/${name}`
  return writeAsRead(args, change, doing, `What waits for you in ${name}`)
}

/** Takes away rules that came to a Crew with another part's code, as the person signed in. */
async function writeInherited(args) {
  const { res, namespace, name, body } = args
  const [{ value: seen }, { value: left }] = body
  const refused = await refuseGuard(args, 'crews', 'what waits for a person')
  if (refused) return sendAnswer(res, refused)
  const change = ({ spec }) => {
    if (!isDeepStrictEqual(spec?.inheritedApproval ?? [], seen)) return undefined
    return [left.length ? { op: 'add', path: INHERITED_PATH, value: left } : { op: 'remove', path: INHERITED_PATH }]
  }
  const doing = `Taking away inherited rules of Crew ${namespace}/${name}`
  return writeAsRead(args, change, doing, `What waits for you in ${name}`)
}

/**
 * Writes who helps a Crew and who takes which label, as the person signed in:
 * the agents an app works with are its settings. The API server judges the
 * whole Crew, as that a spec's approval needs a spec writer.
 */
async function writeHelpers(args) {
  const { res, namespace, name, body } = args
  const refused = await refuseGuard(args, 'crews', 'which agents help')
  if (refused) return sendAnswer(res, refused)
  const half = body.length / 2
  const change = ({ spec }) =>
    body.slice(0, half).every(({ path, value }) => {
      const stored = spec?.[path.split('/').pop()]
      return isDeepStrictEqual(Array.isArray(stored) && !stored.length ? null : (stored ?? null), value)
    })
      ? body.slice(half)
      : undefined
  return writeAsRead(args, change, `Setting who helps Crew ${namespace}/${name}`, `Who helps in ${name}`)
}

/**
 * Writes what a Unit promises. The page sends the fields it changed, each with
 * what it read, so two people who change different ones both keep theirs. The
 * whole block goes upstream, as a JSON patch can't add a field to an object
 * that isn't there; what the page didn't change stays as it is stored. A Unit
 * that is being removed takes no change.
 */
async function writePromises(args) {
  const { res, upstream, apiPath, namespace, name, body } = args
  const current = await requestJson(upstream, apiPath)
  if (current.status === 200 && current.body?.metadata?.deletionTimestamp)
    return sendStatus(res, 409, 'Conflict', `${name} is being removed, so nothing was saved`)
  const half = body.length / 2
  const at = (path) => path.split('/').slice(3)
  const change = ({ spec }) => {
    const block = structuredClone(spec?.operations ?? {})
    // An empty text written by hand says the same as none.
    const stored = ([group, field]) => (block[group]?.[field] === '' ? null : (block[group]?.[field] ?? null))
    if (!body.slice(0, half).every(({ path, value }) => stored(at(path)) === value)) return undefined
    for (const { op, path, value } of body.slice(half)) {
      const [group, field] = at(path)
      block[group] ??= {}
      if (op === 'add') block[group][field] = value
      else delete block[group][field]
      if (!Object.keys(block[group]).length) delete block[group]
    }
    const path = '/spec/operations'
    return [Object.keys(block).length ? { op: 'add', path, value: block } : { op: 'remove', path }]
  }
  return writeAsRead(args, change, `Setting what Unit ${namespace}/${name} promises`, `What ${name} promises`)
}

/** Writes which of the checks proposed for a repository guard its main, as the person signed in (adopt.mjs). */
async function writeChecks(args) {
  const { res, upstream, apiPath, namespace, name, body } = args
  const [{ value: seen }, { value: wanted }] = body
  const refused = await refuseGuard(args, 'units', 'which checks guard main')
  if (refused) return sendAnswer(res, refused)
  const unit = await requestJson(upstream, apiPath)
  if (unit.status !== 200) return sendAnswer(res, unit)
  const app = unit.body?.spec?.problemRef?.name
  const problem = await requestJson(
    upstream,
    `/apis/factory.thopus.io/v1beta1/namespaces/${namespace}/problems/${encodeURIComponent(app)}`,
  )
  if (problem.status !== 200 && problem.status !== 404) return sendAnswer(res, problem)
  const why = whyNotChecks(unit.body, problem.status === 200 ? problem.body : undefined, wanted)
  if (why) return sendStatus(res, 409, 'Conflict', why)
  const doing = `Setting which checks guard main of Unit ${namespace}/${name}`
  return writeAsRead(args, (now) => checksOps(now, seen, wanted), doing, `What guards ${name}`)
}

/**
 * A merge patch of exactly the budget of one attempt, a whole number or null for
 * none, at the end of `keys`. A merge patch makes the objects above it, and
 * leaves what else they have. Returns the patch, or undefined.
 */
function setsTaskBudget(...keys) {
  return (body) => {
    let value = body
    for (const key of ['spec', ...keys, 'taskBudgetUSD']) {
      if (!isObject(value) || Object.keys(value).join() !== key) return undefined
      value = value[key]
    }
    return value === null || Number.isInteger(value) ? body : undefined
  }
}

const ACTIONS = [
  {
    what: 'create a Problem',
    always: true,
    method: 'POST',
    path: resourcePath('problems'),
    type: JSON_MEDIA,
    check: createsObject('Problem'),
    write: createProblem,
  },
  {
    what: `add a prompt (a string) to a Problem at ${PROMPT_PATH}`,
    always: true,
    method: 'PATCH',
    path: resourcePath('problems', true),
    type: JSON_PATCH,
    check: (body) =>
      Array.isArray(body) && body.length === 1 && addsFields({ [PROMPT_PATH]: 'string' })(body) ? body[0] : undefined,
    write: addPrompt,
  },
  {
    what: `pause or resume a Problem or its running Tasks (a boolean at ${PAUSED_PATH}, ${PAUSE_RUNS_PATH} or both)`,
    always: true,
    offOnly: true,
    method: 'PATCH',
    path: resourcePath('problems', true),
    type: JSON_PATCH,
    check: addsFields({ [PAUSED_PATH]: 'boolean', [PAUSE_RUNS_PATH]: 'boolean' }),
  },
  {
    what: `set a Problem's ${Object.keys(PROBLEM_SETTINGS).join(', ')} (${RELEASES_PATH} after a test of ${RV_PATH}), or remove its ${DAILY_BUDGET_PATH}`,
    method: 'PATCH',
    path: resourcePath('problems', true),
    type: JSON_PATCH,
    check: testsVersion(addsFields(PROBLEM_SETTINGS, [DAILY_BUDGET_PATH]), [RELEASES_PATH]),
    write: writeTested('Problem', 'problems', RELEASES_PATH),
  },
  {
    what: `add a change of its open context (an object of ${CONTEXT_CHANGE_FIELDS.join(', ')}, each a string) to a Problem at ${CONTEXT_CHANGE_PATH}`,
    method: 'PATCH',
    path: resourcePath('problems', true),
    type: JSON_PATCH,
    check: addsContextChange,
    write: addContextChange,
  },
  {
    what: "answer an item of a Problem's request source (a test of the whole entry at /spec/requestSources/N, then an add or remove of that entry's accepted, declined or both, each an add of 1 to 200 different numbers)",
    method: 'PATCH',
    path: resourcePath('problems', true),
    type: JSON_PATCH,
    check: answersSourceRequest,
    write: writeSourceAnswer,
  },
  {
    what:
      'answer about the template a Problem waits with (a merge patch of spec.templateAnswer, its digest that of ' +
      'status.draft and its answer Yes or No), only as a person signed in',
    personOnly: true,
    method: 'PATCH',
    path: resourcePath('problems', true),
    type: MERGE_PATCH,
    check: answersTemplate,
    write: writeTemplateAnswer,
  },
  {
    what:
      `set what waits for a person in a Problem's Crews (a test of the whole list at ${APPROVAL_PATH} as it was read, ` +
      'then an add of the whole new one, each rule only paths, labels, changedLinesOver and require), only as a ' +
      'person signed in who may change the project’s settings',
    personOnly: true,
    method: 'PATCH',
    path: resourcePath('problems', true),
    type: JSON_PATCH,
    check: setsApproval(APPROVAL_PATH),
    write: writeApproval,
  },
  {
    what:
      `name another agent that plans a Problem (a test of ${PLANNER_PATH} as it was read, then an add of another ` +
      'one, each exactly a name), only as a person signed in who may change the project’s settings',
    personOnly: true,
    method: 'PATCH',
    path: resourcePath('problems', true),
    type: JSON_PATCH,
    check: setsPlanner,
    write: writePlanner,
  },
  {
    what: 'set what one attempt at an issue may cost in all of a Problem’s Crews (a merge patch of spec.crewDefaults.taskBudgetUSD, a whole number, or null for no limit)',
    method: 'PATCH',
    path: resourcePath('problems', true),
    type: MERGE_PATCH,
    check: setsTaskBudget('crewDefaults'),
  },
  {
    what:
      `set what waits for a person in one Crew (a test of the whole list at ${CREW_APPROVAL_PATH} as it was read, ` +
      'then an add of the whole new one; an empty one takes it away), only as a person signed in who may change the ' +
      'project’s settings',
    personOnly: true,
    method: 'PATCH',
    path: resourcePath('crews', true),
    type: JSON_PATCH,
    check: setsApproval(CREW_APPROVAL_PATH),
    write: writeCrewApproval,
  },
  {
    what:
      `take away rules that came to a Crew with another part’s code (a test of the whole list at ${INHERITED_PATH} as ` +
      'it was read, then an add of what is left of it), only as a person signed in who may change the project’s settings',
    personOnly: true,
    method: 'PATCH',
    path: resourcePath('crews', true),
    type: JSON_PATCH,
    check: takesInherited,
    write: writeInherited,
  },
  {
    what:
      `set who helps a Crew (${Object.keys(CREW_CHOICES).join(', ')}: a test of each as it was read, null for none, ` +
      'then an add or a remove of each), only as a person signed in who may change the project’s settings, or try it ' +
      'with ?dryRun=All',
    personOnly: true,
    method: 'PATCH',
    path: resourcePath('crews', true),
    type: JSON_PATCH,
    check: setsChoices(CREW_CHOICES),
    write: writeHelpers,
    dryRun: true,
  },
  {
    what: 'set what one attempt at an issue may cost in a Crew (a merge patch of spec.taskBudgetUSD, a whole number, or null to take it away)',
    method: 'PATCH',
    path: resourcePath('crews', true),
    type: MERGE_PATCH,
    check: setsTaskBudget(),
  },
  {
    what: `set a Crew's /spec/paused, /spec/pauseRuns, /spec/parallel, /spec/tagReleases, /spec/prepareReleases, ${PUBLISH_PATH} (or remove it; ${PUBLISH_PATH} after a test of ${RV_PATH})`,
    method: 'PATCH',
    path: resourcePath('crews', true),
    type: JSON_PATCH,
    check: testsVersion(
      addsFields(
        {
          '/spec/paused': 'boolean',
          '/spec/pauseRuns': 'boolean',
          '/spec/parallel': 'integer',
          '/spec/tagReleases': 'boolean',
          '/spec/prepareReleases': 'boolean',
          [PUBLISH_PATH]: 'object',
        },
        [PUBLISH_PATH],
      ),
      [PUBLISH_PATH],
    ),
    write: writeTested('Crew', 'crews', PUBLISH_PATH),
  },
  {
    what: 'set annotation factory.thopus.io/rerun-release on a Crew',
    method: 'PATCH',
    path: resourcePath('crews', true),
    type: MERGE_PATCH,
    check: setsAnnotation('factory.thopus.io/rerun-release'),
  },
  {
    what: 'set annotation factory.thopus.io/run-schedule on a Crew',
    method: 'PATCH',
    path: resourcePath('crews', true),
    type: MERGE_PATCH,
    check: setsAnnotation('factory.thopus.io/run-schedule'),
  },
  {
    what: `add a schedule (an object of ${SCHEDULE_FIELDS.join(', ')}, each a string) to a Crew at ${SCHEDULE_PATH}`,
    method: 'PATCH',
    path: resourcePath('crews', true),
    type: JSON_PATCH,
    check: addsSchedule,
    write: addSchedule,
  },
  ...scheduleActions({ resourcePath, writeAsRead }),
  {
    what: 'set annotation factory.thopus.io/retry on a Unit',
    method: 'PATCH',
    path: resourcePath('units', true),
    type: MERGE_PATCH,
    check: setsAnnotation('factory.thopus.io/retry'),
  },
  {
    what: 'set annotation factory.thopus.io/standard-take on a Unit',
    method: 'PATCH',
    path: resourcePath('units', true),
    type: MERGE_PATCH,
    check: setsAnnotation('factory.thopus.io/standard-take'),
  },
  {
    what: 'set annotation factory.thopus.io/standard-keep on a Unit',
    method: 'PATCH',
    path: resourcePath('units', true),
    type: MERGE_PATCH,
    check: setsAnnotation('factory.thopus.io/standard-keep'),
  },
  {
    what: "set a Unit's /spec/checks",
    method: 'PATCH',
    path: resourcePath('units', true),
    type: JSON_PATCH,
    check: addsFields({ '/spec/checks': 'string' }),
  },
  {
    what: "approve a version at one of a Unit's /spec/deploy entries (a test of /spec/deploy/N/target, optionally a test of /spec/deploy/N/approved, then an add at /spec/deploy/N/approved)",
    method: 'PATCH',
    path: resourcePath('units', true),
    type: JSON_PATCH,
    check: approvesDeploy,
  },
  {
    what:
      "keep one of a Unit's /spec/deploy entries on a version (a test of the whole entry /spec/deploy/N, then an add " +
      'at its version and an add of the same version at its approved), or follow new versions again (the test, then a ' +
      'remove of its version)',
    method: 'PATCH',
    path: resourcePath('units', true),
    type: JSON_PATCH,
    check: keepsVersion,
  },
  {
    what:
      `set where a Unit ships (a test of ${GENERATION_PATH}, then an add of the whole list at ${DEPLOY_PATH}, each ` +
      "entry only a target and an after; the server keeps each entry's version and approved), or try it with ?dryRun=All",
    method: 'PATCH',
    path: resourcePath('units', true),
    type: JSON_PATCH,
    check: setsDeploy,
    write: writeDeploy,
    dryRun: true,
  },
  {
    what:
      `set what a Unit promises (${Object.keys(PROMISES).join(', ')}: a test of each as it was read, null for none, ` +
      'then an add or a remove of each)',
    method: 'PATCH',
    path: resourcePath('units', true),
    type: JSON_PATCH,
    check: setsChoices(PROMISES),
    write: writePromises,
  },
  {
    what:
      `choose which of the checks proposed for its repository guard a Unit’s main (a test of ${CHECKS_PATH} as it was ` +
      'read, null for none, then an add of the ones chosen), only as a person signed in who may change the project’s settings',
    personOnly: true,
    method: 'PATCH',
    path: resourcePath('units', true),
    type: JSON_PATCH,
    check: choosesChecks,
    write: writeChecks,
  },
  {
    what: 'create a Task of kind Implement with unitRef, agentRef, reviewerRef and goal',
    method: 'POST',
    path: resourcePath('tasks'),
    type: JSON_MEDIA,
    check: createsObject('Task', ['kind', 'unitRef', 'agentRef', 'reviewerRef', 'goal'], { kind: 'Implement' }),
  },
  {
    what:
      `approve a spec, a held change or a plan on a Task that waits for a person, or ask for changes (annotation ` +
      `${APPROVE_SPEC}: the commit the Task waits at, or ${SPEC_CHANGES}: that commit, a space and the changes; ` +
      'the server adds its -by, the person signed in), only as a person signed in',
    personOnly: true,
    method: 'PATCH',
    path: resourcePath('tasks', true),
    type: MERGE_PATCH,
    check: setsTaskWord,
    write: writeTaskWord,
  },
  {
    what:
      'create a Benchmark with only unitRef, base (a full commit), goals (each a goal or an issue), variants ' +
      '(each a name, an implementerRef and an optional reviewerRef and verifierRef), repetitions, parallel and ' +
      'budgetUSD, which it needs',
    method: 'POST',
    path: resourcePath('benchmarks'),
    type: JSON_MEDIA,
    check: createsBenchmark,
  },
  {
    what: "set a Standard's /spec/template/ref",
    method: 'PATCH',
    path: resourcePath('standards', true),
    type: JSON_PATCH,
    check: addsFields({ '/spec/template/ref': 'string' }),
  },
]

/**
 * The table's entries in force: all with actions on, else the `always` ones;
 * a `personOnly` one only where the write is a person's (signsIn).
 */
export function actionTable(actions) {
  return ACTIONS.filter((entry) => (actions ? !entry.offOnly && (!entry.personOnly || signsIn(actions)) : entry.always))
}

/** Whether every write needs a person signed in: with OIDC, or with the built-in account. */
const signsIn = (actions) => actions === 'oidc' || actions === 'account'

/**
 * How the UI acts, from UI_ACTIONS: off (unset or empty), service-account (over
 * port-forward, as the UI's ServiceAccount), oidc (as the person signed in) or
 * account (over port-forward, as the built-in account signed in).
 */
export function actionsFromEnv(env = process.env) {
  const mode = (env.UI_ACTIONS ?? '').trim()
  if (mode === '' || mode === 'off') return false
  if (mode === 'service-account' || signsIn(mode)) return mode
  throw new Error(`UI_ACTIONS is ${mode}: expected off, service-account, oidc or account`)
}

/** True when some entry of `table` takes a write to apiPath, whatever the method. */
function isWritePath(table, apiPath) {
  return table.some((entry) => entry.path.test(apiPath))
}

/**
 * One write from the browser: finds the table's entries for its method and
 * path, checks the content type and body, and makes it as the UI (over
 * port-forward) or as the person signed in (OIDC, or the built-in account),
 * refusing it with no one. `who` tells that person, or rejects. With
 * ?dryRun=All an entry that takes it only asks the API server's judgement; any
 * other refuses it, rather than write what was meant as a try.
 */
async function actionWrite(req, res, apiPath, search, upstream, log, table, mode, who) {
  const writes = table.map((entry) => `${entry.method} ${entry.what}`).join('; ')
  const entries = table.filter((entry) => entry.method === req.method && entry.path.test(apiPath))
  if (!entries.length) {
    return sendStatus(res, 403, 'Forbidden', `The thopus UI writes only these: ${writes}`)
  }
  if (isCrossSite(req)) return sendStatus(res, 403, 'Forbidden', 'Writes come only from the UI itself')
  const as = signsIn(mode) ? await who(req) : undefined
  if (signsIn(mode) && !as) {
    return sendStatus(res, 401, 'Unauthorized', 'Sign in to act: the UI makes writes only as a person signed in')
  }
  const types = [...new Set(entries.map((entry) => entry.type))]
  const typed = entries.filter((entry) => entry.type === mediaType(req))
  if (!typed.length) {
    return sendStatus(res, 415, 'UnsupportedMediaType', `Expected Content-Type ${types.join(' or ')}`)
  }
  const text = await readBody(req, MAX_WRITE_BYTES)
  if (text === undefined) return sendStatus(res, 413, 'RequestEntityTooLarge', `At most ${MAX_WRITE_BYTES} bytes`)
  const body = parseJson(text)
  for (const entry of typed) {
    const [, namespace, name] = entry.path.exec(apiPath)
    const checked = entry.check(body, namespace)
    if (checked === undefined) continue
    const dryRun = search.has('dryRun')
    if (dryRun && !(entry.dryRun && search.get('dryRun') === 'All')) {
      return sendStatus(res, 400, 'BadRequest', 'This write takes no dry run, so nothing was sent')
    }
    const write = entry.write ?? forwardPatch
    return write({ res, upstream, log, apiPath, namespace, name, entry, body: checked, as, dryRun })
  }
  const here = typed.map((entry) => entry.what).join('; or ')
  return sendStatus(res, 403, 'Forbidden', `The thopus UI writes here only: ${here}`)
}

/**
 * Creates a Problem, once the namespace is known to hold a Project and, when it
 * names a Git host or a planner, that host (#982) and an agent that can plan
 * (#962): the CRD takes any name, and the operator would only find it missing later.
 */
async function createProblem({ res, upstream, log, apiPath, namespace, body, as }) {
  const projects = await requestJson(upstream, `/apis/factory.thopus.io/v1beta1/namespaces/${namespace}/projects`)
  if (projects.status !== 200) return send(res, projects.status, `${JSON.stringify(projects.body)}\n`, JSON_TYPE)
  if (!projects.body?.items?.length) {
    return sendStatus(
      res,
      403,
      'Forbidden',
      `Namespace ${namespace} holds no Project, so the UI makes no Problem there`,
    )
  }
  const host = body.spec?.gitProviderRef
  if (host !== undefined) {
    const hosts = await requestJson(upstream, `/apis/factory.thopus.io/v1beta1/namespaces/${namespace}/gitproviders`)
    if (hosts.status !== 200) return send(res, hosts.status, `${JSON.stringify(hosts.body)}\n`, JSON_TYPE)
    if (!isRef(host) || !hosts.body?.items?.some((h) => h.metadata?.name === host.name)) {
      const named = isRef(host) ? ` named ${host.name}` : ' by that name'
      return sendStatus(
        res,
        422,
        'Invalid',
        `Project ${namespace} has no Git host${named}, so nothing was made: choose one of its Git hosts`,
      )
    }
  }
  const planner = body.spec?.agents?.planner
  if (planner !== undefined) {
    const refused = await refusePlanner(upstream, namespace, isRef(planner) ? planner.name : '', 'made')
    if (refused) return sendAnswer(res, refused)
  }
  log(`Creating a Problem in ${namespace}${by(as)}`)
  return forwardWrite(res, upstream, 'POST', apiPath, JSON_MEDIA, body, as)
}

/** Most prompts a Problem lists at once (spec.prompts' CEL rule). */
const MAX_PROMPTS = 50

/** How many of the prompts rounds planned a full list keeps (model.KeptPlannedPrompts). */
const KEPT_PLANNED_PROMPTS = 10

/**
 * Appends a prompt. A JSON patch can't append to a list that isn't there, and
 * a Problem without prompts has none: then the patch adds the list (addFirst).
 * To a full list, the append retires the planned prompts past the newest ten
 * in the same write (retiringAppend); the operator never writes the spec.
 */
async function addPrompt(args) {
  const { res, upstream, log, apiPath, namespace, name, body: op, as } = args
  const current = await requestJson(upstream, apiPath)
  if (current.status !== 200) return send(res, current.status, `${JSON.stringify(current.body)}\n`, JSON_TYPE)
  log(`Adding a prompt to Problem ${namespace}/${name}${by(as)}`)
  if (!Array.isArray(current.body?.spec?.prompts)) {
    return addFirst(args, { kind: 'Problem', item: 'prompt', list: '/spec/prompts', current: current.body })
  }
  const ops = retiringAppend(current.body, op.value) ?? [op]
  return forwardWrite(res, upstream, 'PATCH', apiPath, JSON_PATCH, ops, as)
}

/**
 * Appends a change to a Problem's open context, which the operator makes: the
 * UI holds no Git credential. The server says who sends it, when it knows:
 * the person the write impersonates. The answered changes go in the same
 * write, so that the list never fills up; it is guarded by the list just
 * read, so a change sent meanwhile is never lost.
 */
async function addContextChange(args) {
  const { res, upstream, log, apiPath, namespace, name, body, as } = args
  const current = await requestJson(upstream, apiPath)
  if (current.status !== 200) return send(res, current.status, `${JSON.stringify(current.body)}\n`, JSON_TYPE)
  log(`Adding a context change to Problem ${namespace}/${name}${by(as)}`)
  const op = { ...body, value: as ? { ...body.value, by: as.user } : body.value }
  const list = current.body?.spec?.contextChanges
  if (!Array.isArray(list)) {
    const where = { kind: 'Problem', item: 'context change', list: '/spec/contextChanges', current: current.body }
    return addFirst({ ...args, body: op }, where)
  }
  const answered = new Set((current.body.status?.contextChanges ?? []).map((c) => c.id))
  const waiting = list.filter((c) => !answered.has(c.id))
  const ops =
    waiting.length === list.length
      ? [op]
      : [
          { op: 'test', path: '/spec/contextChanges', value: list },
          { op: 'replace', path: '/spec/contextChanges', value: [...waiting, op.value] },
        ]
  return forwardWrite(res, upstream, 'PATCH', apiPath, JSON_PATCH, ops, as)
}

/**
 * Appends a schedule to a Crew. As for a Problem's first prompt, a JSON patch
 * can't append to a list that isn't there: for a Crew with no schedules the
 * patch adds the list (addFirst). A name the Crew already uses, a ninth
 * schedule and a cron of the wrong shape are the API server's to refuse.
 */
async function addSchedule(args) {
  const { res, upstream, log, apiPath, namespace, name, body: op, as } = args
  const current = await requestJson(upstream, apiPath)
  if (current.status !== 200) return send(res, current.status, `${JSON.stringify(current.body)}\n`, JSON_TYPE)
  log(`Adding a schedule to Crew ${namespace}/${name}${by(as)}`)
  if (!Array.isArray(current.body?.spec?.schedules)) {
    return addFirst(args, { kind: 'Crew', item: 'schedule', list: '/spec/schedules', current: current.body })
  }
  return forwardWrite(res, upstream, 'PATCH', apiPath, JSON_PATCH, [op], as)
}

/**
 * Adds the list at `list` with the value of the checked append as its first
 * entry, for an object of `kind` that has none: `current` is the object as
 * just read. The patch tests the resourceVersion read, so it never replaces a
 * list made meanwhile. The API server refuses a failed test as a 422 that
 * doesn't say the object changed; when it has changed since the read, that
 * refusal is answered as a Conflict that says so, and that the same request
 * made again goes through. Any other refusal goes back as it is.
 */
async function addFirst({ res, upstream, apiPath, namespace, name, body: op, as }, { kind, item, list, current }) {
  const read = current?.metadata?.resourceVersion
  const ops = [
    { op: 'test', path: RV_PATH, value: read },
    { op: 'add', path: list, value: [op.value] },
  ]
  const answer = await writeUpstream(upstream, 'PATCH', apiPath, JSON_PATCH, ops, as)
  if (answer.status === 422) {
    const now = await requestJson(upstream, apiPath)
    if (now.status === 200 && now.body?.metadata?.resourceVersion !== read) {
      return sendStatus(
        res,
        409,
        'Conflict',
        `${kind} ${namespace}/${name} changed while its first ${item} was being added, so nothing was saved: ` +
          'adding it again the same way works',
      )
    }
  }
  return sendAnswer(res, answer)
}

/**
 * The patch that appends prompt to a Problem whose list is full, dropping the
 * oldest planned prompts past the newest ten and counting them in
 * spec.promptsRetired (model.PromptsToRetire), or undefined when the list
 * has room or none can go. It is guarded by the prompts just read, not the
 * resourceVersion the operator's status writes move, so a prompt appended
 * meanwhile is never lost.
 */
function retiringAppend(problem, prompt) {
  const prompts = problem?.spec?.prompts ?? []
  if (prompts.length < MAX_PROMPTS) return undefined
  const retired = problem.spec.promptsRetired ?? 0
  const planned = problem.status?.promptsPlanned ?? 0
  const n = Math.max(Math.min(planned - retired - KEPT_PLANNED_PROMPTS, prompts.length), 0)
  if (n === 0) return undefined
  return [
    { op: 'test', path: '/spec/prompts', value: prompts },
    { op: 'replace', path: '/spec/prompts', value: [...prompts.slice(n), prompt] },
    { op: 'add', path: '/spec/promptsRetired', value: retired + n },
  ]
}

/** " as <user>" for a log line about a write made as a person, else "". */
const by = (as) => (as ? ` as ${as.user}` : '')

/**
 * What GET /ui/session answers: whether actions are on, who makes them, who is
 * signed in (the names the writes impersonate, and where to sign in and out),
 * and the writes the table takes. With the built-in account, `account` is what
 * its sign-in page needs to know. Never a token.
 */
function session(actions, table, person, gitLinks, credentials, account, alertsURL) {
  const answer = {
    actions: Boolean(actions),
    mode: actions || 'off',
    user: person ? { name: person.user, groups: person.groups } : null,
    writes: table.map((entry) => ({ method: entry.method, type: entry.type, what: entry.what })),
    gitLinks,
  }
  if (actions === 'oidc') Object.assign(answer, { login: '/ui/login', logout: '/ui/logout' })
  if (account) Object.assign(answer, { logout: '/ui/account/signout', account })
  // The Secrets whose keys the page takes, write-only (credentials.mjs).
  if (credentials) answer.credentials = credentials.names
  // Whether the page may ask which projects' settings the person may change (settings.mjs).
  if (signsIn(actions)) answer.settings = true
  // The address a tool sends its alerts to, which a person copies from Settings (settings-alerts.mjs).
  if (person && alertsURL) answer.alertsURL = alertsURL
  return answer
}

/** Any other entry: sends the checked body as the entry's write. */
function forwardPatch({ res, upstream, log, apiPath, namespace, name, entry, body, as }) {
  log(`UI action: ${entry.what}${name ? `: ${namespace}/${name}` : ` in ${namespace}`}${by(as)}`)
  return forwardWrite(res, upstream, entry.method, apiPath, entry.type, body, as)
}

const JSON_TYPE = { 'content-type': 'application/json', 'cache-control': 'no-store' }

/** Sends one write upstream as the UI and gives the API's answer; with `dryRun` the API judges it and keeps nothing. */
function writeUpstream(upstream, method, apiPath, contentType, body, as, dryRun = false) {
  const search = `?${new URLSearchParams({ fieldManager: FIELD_MANAGER, ...(dryRun && { dryRun: 'All' }) })}`
  return requestJson(upstream, apiPath, { method, search, contentType, body, as })
}

/** Sends the API's answer to a write, a refusal included, back to the browser. */
function sendAnswer(res, answer) {
  send(
    res,
    answer.status,
    `${JSON.stringify(answer.body ?? {})}
`,
    JSON_TYPE,
  )
}

/** Sends one write upstream and the API's answer, a refusal included, back to the browser. */
async function forwardWrite(res, upstream, method, apiPath, contentType, body, as) {
  sendAnswer(res, await writeUpstream(upstream, method, apiPath, contentType, body, as))
}

/** Proxies one GET request to the Kubernetes API and streams the answer back. */
function proxy(req, res, apiPath, search, upstream, log) {
  const upstreamReq = upstreamRequest(upstream, apiPath, search, (upstreamRes) => {
    const out = { ...SECURITY_HEADERS, 'cache-control': 'no-store', 'x-accel-buffering': 'no' }
    for (const name of FORWARDED_RESPONSE_HEADERS) {
      if (upstreamRes.headers[name]) out[name] = upstreamRes.headers[name]
    }
    res.writeHead(upstreamRes.statusCode ?? 502, out)
    // Send the headers now: a watch may not produce a byte for minutes.
    res.flushHeaders()
    upstreamRes.pipe(res)
    upstreamRes.on('error', () => res.destroy())
  })
  for (const name of FORWARDED_REQUEST_HEADERS) {
    if (req.headers[name]) upstreamReq.setHeader(name, req.headers[name])
  }
  upstreamReq.on('error', (err) => {
    log(`Upstream request failed: ${err.message}`)
    if (!res.headersSent) sendStatus(res, 502, 'BadGateway', `Cannot reach the Kubernetes API: ${err.message}`)
    else res.destroy()
  })
  // A browser that goes away (tab closed, watch restarted) ends the upstream request too.
  res.on('close', () => upstreamReq.destroy())
  upstreamReq.end()
}

/**
 * Several watches over one response. Browsers open at most six HTTP/1.1
 * connections per host, and a page watches about ten kinds, so one long-lived
 * request per watch would leave some of them queued forever.
 *
 *   GET /k8s-watch?w=<api path>&rv=<resourceVersion>[&w=...&rv=...][&timeoutSeconds=300]
 *
 * The answer is newline-delimited JSON. Each line is either an event of watch i,
 *   {"i":0,"event":{"type":"MODIFIED","object":{...}}}
 * or the end of watch i, with the upstream status code (200 when the API ended
 * the watch normally, 410 when the resourceVersion is too old, ...):
 *   {"i":0,"end":true,"code":410,"status":{"kind":"Status",...}}
 * The response ends when every watch has ended.
 */
function watchMany(res, url, upstream, log) {
  const paths = url.searchParams.getAll('w')
  const versions = url.searchParams.getAll('rv')
  const timeout = url.searchParams.get('timeoutSeconds')
  if (!paths.length || paths.length !== versions.length || paths.length > MAX_WATCHES) {
    return sendStatus(res, 400, 'BadRequest', `Expected 1 to ${MAX_WATCHES} pairs of w and rv`)
  }
  if (!paths.every(isAllowedApiPath) || (timeout !== null && !/^\d{1,5}$/.test(timeout))) {
    return sendStatus(res, 403, 'Forbidden', `The UI proxy only serves ${ALLOWED_PREFIX}`)
  }

  res.writeHead(200, {
    ...SECURITY_HEADERS,
    'content-type': 'application/x-ndjson',
    'cache-control': 'no-store',
    'x-accel-buffering': 'no',
  })
  res.flushHeaders()

  let open = paths.length
  const write = (value) => {
    if (!res.writableEnded) res.write(`${JSON.stringify(value)}\n`)
  }
  const finish = (i, code, status) => {
    write({ i, end: true, code, status })
    if (--open === 0) res.end()
  }

  const requests = paths.map((apiPath, i) => {
    const query = new URLSearchParams({ watch: '1', resourceVersion: versions[i], allowWatchBookmarks: 'true' })
    if (timeout !== null) query.set('timeoutSeconds', timeout)
    let ended = false
    const end = (code, status) => {
      if (ended) return
      ended = true
      finish(i, code, status)
    }
    const upstreamReq = upstreamRequest(upstream, apiPath, `?${query}`, (upstreamRes) => {
      upstreamRes.setEncoding('utf8')
      if (upstreamRes.statusCode !== 200) {
        // An error before the watch started, such as 410 Gone or 403: pass on its Status.
        let body = ''
        upstreamRes.on('data', (chunk) => {
          if (body.length < 65536) body += chunk
        })
        upstreamRes.on('end', () => end(upstreamRes.statusCode ?? 502, parseJson(body)))
        return
      }
      let rest = ''
      upstreamRes.on('data', (chunk) => {
        const lines = (rest + chunk).split('\n')
        rest = lines.pop() ?? ''
        for (const line of lines) {
          const event = parseJson(line)
          if (event) write({ i, event })
        }
      })
      upstreamRes.on('end', () => {
        const event = parseJson(rest)
        if (event) write({ i, event })
        end(200)
      })
      upstreamRes.on('error', (err) => end(502, { kind: 'Status', code: 502, message: err.message }))
    })
    upstreamReq.on('error', (err) => {
      log(`Upstream watch failed: ${err.message}`)
      end(502, { kind: 'Status', code: 502, message: `Cannot reach the Kubernetes API: ${err.message}` })
    })
    upstreamReq.end()
    return upstreamReq
  })
  res.on('close', () => requests.forEach((r) => r.destroy()))
}

function parseJson(text) {
  if (!text || !text.trim()) return undefined
  try {
    return JSON.parse(text)
  } catch {
    return undefined
  }
}

/**
 * The API part of the server, usable on its own as middleware (the Vite dev
 * server mounts it, so development behaves exactly like production).
 * Returns a function that answers a request and returns true, or returns false
 * when the request is not for the API.
 */
export function createApiHandler({
  upstream = resolveUpstream(),
  log = (msg) => console.log(msg),
  components = componentsFromEnv(process.env, log),
  sampleEveryMs = 0,
  actions = actionsFromEnv(),
  oidc = oidcFromEnv(),
  gitLinks = gitLinksFromEnv(process.env, log),
  credentials: credentialSettings = credentialsFromEnv(),
  account: accountSettings = actions === 'account' ? accountFromEnv() : undefined,
  fetch: fetchIssuer = fetch,
  explorer: program,
  settingsWait,
  alertsURL = alertsURLFromEnv(process.env, log),
} = {}) {
  const table = actionTable(actions)
  // Sign-in, only with UI_ACTIONS=oidc; without its settings nobody can sign in.
  const signIn =
    actions === 'oidc' && oidc
      ? createOIDC(oidc, { log, fetch: fetchIssuer, send, sendStatus, isCrossSite })
      : undefined
  // The built-in account, only with UI_ACTIONS=account and never beside OIDC (account.mjs).
  if (actions === 'account' && oidc) throw new Error('The built-in account and OIDC: people sign in one way only')
  const account =
    actions === 'account'
      ? createAccount({
          ...accountSettings,
          request: (apiPath, options) => requestJson(upstream, apiPath, options),
          log,
          send,
          sendStatus,
          isCrossSite,
          readBody,
        })
      : undefined
  const localHosts = new Set(LOCAL_HOSTS)
  const who = async (req) => (account ?? signIn)?.who(req)
  const health = createHealthHandler({ getJson: (apiPath) => getJson(upstream, apiPath), components, sampleEveryMs })
  const explorer = createExplorer({ program, log, send, sendStatus, isCrossSite, mediaType, readBody })
  // The model keys, only where people sign in: each write is a person's (credentials.mjs).
  const credentials = signsIn(actions) ? credentialSettings : undefined
  const keyOptions = credentials && {
    ...credentials,
    request: (apiPath, options) => requestJson(upstream, apiPath, options),
    who,
    // With the built-in account the server makes no Secret at all (account.mjs).
    make: !account,
    log,
    send,
    sendStatus,
    isCrossSite,
    readBody,
  }
  const keys = keyOptions && createCredentials(keyOptions)
  // The model servers a person adds, with the grant of the model keys (model-servers.mjs).
  const modelServers = keyOptions && createModelServers(keyOptions)
  // Projects, agents, Git hosts, environments and chats, only where people sign in too (settings.mjs).
  const settings =
    signsIn(actions) &&
    createSettings({
      request: (apiPath, options) => requestJson(upstream, apiPath, options),
      who,
      log,
      send,
      sendStatus,
      isCrossSite,
      readBody,
      credentials: credentialSettings?.names,
      wait: settingsWait,
      alertsURL,
    })
  return (req, res) => {
    let url
    try {
      url = new URL(req.url ?? '/', 'http://localhost')
    } catch {
      send(res, 400, 'Bad Request\n')
      return true
    }
    // The account answers for localhost alone, under the dev server too, and to one Host.
    if (account && !(req.headersDistinct.host?.length === 1 && isServedHost(req, localHosts))) {
      send(res, 421, 'Misdirected Request: with the built-in account this server answers for localhost alone\n')
      return true
    }
    if (account && account.handle(req, res, url)) return true
    if (url.pathname === '/factory/health') {
      if (req.method !== 'GET') {
        sendStatus(res, 405, 'MethodNotAllowed', 'The thopus UI is read-only: only GET is allowed', {
          allow: 'GET',
        })
        return true
      }
      health().then(
        (value) =>
          send(res, 200, `${JSON.stringify(value)}\n`, {
            'content-type': 'application/json',
            'cache-control': 'no-store',
          }),
        (err) => {
          log(`Health check failed: ${err.message}`)
          sendStatus(res, 502, 'BadGateway', `Could not read the factory's health: ${err.message}`)
        },
      )
      return true
    }
    if (actions === 'oidc' && ['/ui/login', '/ui/callback', '/ui/logout'].includes(url.pathname)) {
      if (signIn) return signIn.handle(req, res, url)
      sendStatus(res, 503, 'ServiceUnavailable', 'Sign-in is not set up: OIDC_ISSUER_URL is empty (ui.auth.oidc)')
      return true
    }
    if (url.pathname === '/ui/session') {
      if (req.method !== 'GET') {
        sendStatus(res, 405, 'MethodNotAllowed', 'Only GET is allowed here', { allow: 'GET' })
        return true
      }
      const say = (person, state) =>
        send(
          res,
          200,
          `${JSON.stringify(session(actions, table, person, gitLinks, credentials, state, alertsURL))}\n`,
          JSON_TYPE,
        )
      if (account) void account.describe(req).then((now) => say(now.person, now.account))
      else say(signIn?.who(req))
      return true
    }
    if (explorer(req, res, url)) return true
    if (keys && keys(req, res, url)) return true
    if (modelServers && modelServers(req, res, url)) return true
    if (settings && settings(req, res, url)) return true
    const isProxy = url.pathname === '/k8s' || url.pathname.startsWith('/k8s/')
    const isWatch = url.pathname === '/k8s-watch'
    if (!isProxy && !isWatch) return false

    // URL() has already resolved any "..".
    const apiPath = url.pathname.slice('/k8s'.length)
    // Nothing but GET reaches the API, except the action table's writes.
    if (isProxy && (req.method === 'POST' || req.method === 'PATCH') && isWritePath(table, apiPath)) {
      actionWrite(req, res, apiPath, url.searchParams, upstream, log, table, actions, who).catch((err) => {
        log(`Write failed: ${err.message}`)
        if (!res.headersSent) sendStatus(res, 502, 'BadGateway', `Cannot reach the Kubernetes API: ${err.message}`)
        else res.destroy()
      })
      return true
    }
    if (req.method !== 'GET') {
      const only = actions ? 'the writes GET /ui/session lists' : 'Problems'
      sendStatus(res, 405, 'MethodNotAllowed', `Only GET is allowed here: the thopus UI writes nothing but ${only}`, {
        allow: 'GET',
      })
      return true
    }
    if (isWatch) {
      watchMany(res, url, upstream, log)
      return true
    }
    if (!isAllowedApiPath(apiPath)) {
      sendStatus(res, 403, 'Forbidden', `The UI proxy only serves ${ALLOWED_PREFIX}`)
      return true
    }
    proxy(req, res, apiPath, url.search, upstream, log)
    return true
  }
}

/** Serves a file from the dist directory, or 404. Only files inside `root`. */
async function serveStatic(res, root, pathname, method) {
  let relative
  try {
    relative = decodeURIComponent(pathname)
  } catch {
    return send(res, 400, 'Bad Request\n')
  }
  if (relative.endsWith('/')) relative += 'index.html'
  const file = path.resolve(root, `.${relative}`)
  if (file !== root && !file.startsWith(root + path.sep)) return send(res, 404, 'Not Found\n')
  try {
    const info = await stat(file)
    if (!info.isFile()) return send(res, 404, 'Not Found\n')
    const body = await readFile(file)
    const ext = path.extname(file).toLowerCase()
    // Hashed assets never change; index.html must always be fresh.
    const cache = relative.startsWith('/assets/') ? 'public, max-age=31536000, immutable' : 'no-cache'
    res.writeHead(200, {
      ...SECURITY_HEADERS,
      'content-type': CONTENT_TYPES[ext] ?? 'application/octet-stream',
      'content-length': body.length,
      'cache-control': cache,
    })
    res.end(method === 'HEAD' ? undefined : body)
  } catch {
    send(res, 404, 'Not Found\n')
  }
}

/**
 * Serves one of DOWNLOADS from `dir`, or 404 for any other name (#1151). The
 * name is matched whole, so nothing else under `dir` or outside it is served.
 */
async function serveDownload(res, dir, name, method) {
  if (!DOWNLOADS.includes(name)) return send(res, 404, 'Not Found\n')
  try {
    const body = await readFile(path.join(dir, name))
    res.writeHead(200, {
      ...SECURITY_HEADERS,
      'content-type': name === 'SHA256SUMS' ? 'text/plain; charset=utf-8' : 'application/octet-stream',
      'content-length': body.length,
      'content-disposition': `attachment; filename="${name}"`,
      'cache-control': 'no-cache',
    })
    res.end(method === 'HEAD' ? undefined : body)
  } catch {
    send(res, 404, 'Not Found\n')
  }
}

/**
 * Creates the server without starting it.
 * @param {{ distDir?: string, downloadsDir?: string, upstream?: ReturnType<typeof resolveUpstream>, log?: (msg: string) => void, allowedHosts?: Set<string> }} options
 */
export function createServer(options = {}) {
  const here = path.dirname(fileURLToPath(import.meta.url))
  const root = path.resolve(options.distDir ?? path.join(here, 'dist'))
  const downloads = path.resolve(options.downloadsDir ?? path.join(here, 'downloads'))
  const api = createApiHandler(options)
  const allowedHosts = options.allowedHosts ?? allowedHostsFromEnv()
  if ((options.actions ?? actionsFromEnv()) === 'account' && [...allowedHosts].some((h) => !LOCAL_HOSTS.includes(h)))
    throw new Error('The built-in account is for localhost alone: this server is told to answer for another host')

  return http.createServer((req, res) => {
    // The kubelet probes by Pod IP; /healthz says nothing and changes nothing.
    const pathOnly = (req.url ?? '/').split('?')[0]
    if (pathOnly === '/healthz') return send(res, 200, 'ok\n')
    // The Session client is a public file, and a devcontainer's feature
    // fetches it by whatever address reaches the UI (an Ingress host, a
    // port-forward, the Service's name in the cluster), so the Host check
    // that keeps a rebinding page off the API doesn't apply to it.
    if (pathOnly.startsWith('/downloads/')) {
      if (req.method !== 'GET' && req.method !== 'HEAD') {
        return send(res, 405, 'Method Not Allowed\n', { allow: 'GET, HEAD' })
      }
      return serveDownload(res, downloads, pathOnly.slice('/downloads/'.length), req.method)
    }
    if (!isServedHost(req, allowedHosts)) {
      return send(res, 421, 'Misdirected Request: this server does not answer for that host (UI_ALLOWED_HOSTS)\n')
    }
    if (api(req, res)) return
    if (req.method !== 'GET' && req.method !== 'HEAD') {
      return send(res, 405, 'Method Not Allowed\n', { allow: 'GET, HEAD' })
    }
    let pathname
    try {
      pathname = new URL(req.url ?? '/', 'http://localhost').pathname
    } catch {
      return send(res, 400, 'Bad Request\n')
    }
    return serveStatic(res, root, pathname, req.method)
  })
}

// Run when started directly (node server.mjs), not when imported.
if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) {
  const port = Number(process.env.PORT || 8080)
  const upstream = resolveUpstream()
  // The health history is sampled in the background, every 15 s by default.
  const sampleEveryMs = Number(process.env.FACTORY_SAMPLE_SECONDS ?? 15) * 1000
  const actions = actionsFromEnv()
  // The account's Secret, and with it the setup code, is filled soon after a start and after it is emptied.
  const account = actions === 'account' ? { ...accountFromEnv(), everyMs: 5000 } : undefined
  const server = createServer({ upstream, sampleEveryMs, actions, account })
  server.listen(port, () => {
    console.log(`thopus UI on http://localhost:${port} (Kubernetes API: ${upstream.url.origin}, ${upstream.mode})`)
  })
  const shutdown = () => {
    server.close(() => process.exit(0))
    // Open watches keep connections alive; don't wait for them.
    server.closeAllConnections?.()
  }
  process.on('SIGTERM', shutdown)
  process.on('SIGINT', shutdown)
}
