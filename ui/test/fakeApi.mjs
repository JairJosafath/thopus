// A tiny in-memory Kubernetes API for factory.thopus.io kinds, with lists and
// watches, for the end-to-end test and the screenshots of every view. It
// answers GETs of collections, and the factory health's Pods and Nodes as
// empty lists; a GET of one object; a POST that creates an object
// (generateName included), a merge patch of one and a JSON patch of add,
// remove, replace and test ops, list items by index included, whose test
// compares as the API server's does (#272), refusing what a CRD rule of REFUSE would, or
// what refuseNextWrite() asks, with the API server's message; everything
// else is 404. A kind it is told to refuse answers 403, as RBAC would.
// changeBeforeNextWrite() moves an object on just before the next write is
// judged, as an operator's status write does between a client's read and its
// patch: a patch that tests the resourceVersion it read then fails. An
// object's metadata.generation starts at 1 and moves on each write that
// changes its spec, as the API server's does for a kind with a status
// subresource. Secrets are kept apart (one by name, get and merge patch; addSecret() makes
// an empty one, as the install does), with a uid and the lock on resourceVersion the built-in account needs (#934).
// Who grantSettings() names may create a Secret too, and change a project's settings, held
// to the rules of config/policy/settings_*.yaml, chat_people_policy.yaml and external_agent_policy.yaml (#940, #942); a write with dryRun is judged and not kept.
// They may delete an entry of Settings too, held to the preconditions they send (#983), an app with all that names it as
// its owner, and the namespace of a project made in the UI with all in it (#994). What has a finalizer stays, with a
// deletionTimestamp, until release(); a dry run deletes nothing.
// They may read and merge-patch a ConfigMap addConfigMap() made (#994), with its lock on resourceVersion; and
// the pods are those of `pods`.
// They may make a namespace and a Project in it too (#945), held to settings_project_policy.yaml. The
// operator's part, letting them into the new namespace, is done at once, or by letIn() after holdNamespaces().

import { randomUUID } from 'node:crypto'
import http from 'node:http'
// The UI's own list of kinds, so the fake API serves every one.
import { RESOURCES } from '../src/k8s/types.ts'

/**
 * The CRD rules the fake API keeps, as the API server words their refusal:
 * plural -> object -> message, or undefined when it passes.
 */
const REFUSE = {
  tasks: (obj) =>
    typeof obj.spec?.goal === 'string' && obj.spec.goal.length < 1
      ? `Task.factory.thopus.io "${obj.metadata.name}" is invalid: spec.goal: Invalid value: "": spec.goal in body should be at least 1 chars long`
      : undefined,
  crews: (obj) => {
    if (obj.spec?.parallel > 5) {
      return `Crew.factory.thopus.io "${obj.metadata.name}" is invalid: spec.parallel: Invalid value: ${obj.spec.parallel}: spec.parallel in body should be less than or equal to 5`
    }
    if (obj.spec?.publishReleases && !obj.spec.tagReleases) {
      return `Crew.factory.thopus.io "${obj.metadata.name}" is invalid: spec: Invalid value: "object": publishReleases needs tagReleases: only a release the Crew tagged is published`
    }
    if (obj.spec?.taskBudgetUSD < 1) return 'spec.taskBudgetUSD in body should be greater than or equal to 1'
    if (obj.spec?.specApproval && !obj.spec.specWriter) return 'specApproval needs specWriter'
    if (obj.spec?.routes?.some((r) => !r.implementer && !r.reviewer && !r.verifier))
      return 'a route names an implementer, a reviewer, a verifier or more of them'
    return undefined
  },
  problems: (obj) => {
    if (obj.spec?.crewDefaults?.taskBudgetUSD < 1)
      return 'spec.crewDefaults.taskBudgetUSD in body should be greater than or equal to 1'
    const adopt = adoptRule(obj.spec ?? {})
    if (adopt) return `Problem.factory.thopus.io "${obj.metadata.name}" is invalid: ${adopt}`
    const sources = requestSourceRule(obj.spec ?? {})
    if (sources) return `Problem.factory.thopus.io "${obj.metadata.name}" is invalid: ${sources}`
    const i = (obj.spec?.releases ?? []).findIndex(
      (r) => r.requests && r.requests.mode !== 'Off' && !r.requests.authors?.length && !r.requests.teams?.length,
    )
    return i < 0
      ? undefined
      : `Problem.factory.thopus.io "${obj.metadata.name}" is invalid: spec.releases[${i}].requests: Invalid value: "object": requests need authors or teams unless mode is Off`
  },
  alertsources: (obj) =>
    !['alertmanager', 'sentry', 'generic'].includes(obj.spec?.type) || !obj.spec.secretRef?.name
      ? `AlertSource.factory.thopus.io "${obj.metadata.name}" is invalid: spec needs a type and a secretRef`
      : undefined,
  agents: (obj) => {
    const { harness, external, model, approach } = obj.spec ?? {}
    if ((harness === 'external') !== Boolean(external)) return 'external is set exactly when harness is external'
    if (harness === 'opencode' && !model) return 'harness opencode needs a model: OpenCode has no default of its own'
    if (external?.codeSecretRef && !/^ui-[a-z0-9]{8,40}$/.test(external.codeSecretRef.name))
      return 'codeSecretRef names a one-time code’s Secret'
    if (approach === 'lean' && !['claude-code', 'stand-in', undefined].includes(harness))
      return 'approach lean is for harness claude-code or stand-in'
    return undefined
  },
  standards: (obj) =>
    typeof obj.spec?.template?.ref === 'string' && obj.spec.template.ref.length < 1
      ? `Standard.factory.thopus.io "${obj.metadata.name}" is invalid: spec.template.ref: Invalid value: "": spec.template.ref in body should be at least 1 chars long`
      : undefined,
}

/** What the CRD refuses of the repository an app is made from (#994), as its message, or undefined. */
function adoptRule({ idea, adopt }) {
  if (adopt === undefined) return undefined
  const { repository, checkCommand } = adopt
  if (idea) return 'spec: adopt and idea exclude each other'
  if (typeof repository !== 'string' || !/^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$/.test(repository))
    return 'spec.adopt.repository: repository must be a DNS label, without its owner'
  if (repository.startsWith('problem-')) return "spec.adopt.repository: repository can't start with problem-"
  if (checkCommand !== undefined && (!checkCommand || checkCommand !== checkCommand.trim()))
    return 'spec.adopt.checkCommand: checkCommand starts and ends with a word'
  return undefined
}

/** What the CRD refuses of an app's request sources (#994), as its message, or undefined. */
function requestSourceRule({ idea, requestSources: sources }) {
  if (sources === undefined) return undefined
  const lower = (text) => String(text).toLowerCase()
  const twice = (kind, same) =>
    sources.some((a, i) => a[kind] && sources.some((b, j) => i !== j && b[kind] && same(a[kind], b[kind])))
  if (!idea) return 'spec: requestSources need an idea: a Problem written by hand has no planner'
  if (sources.length > 10) return 'spec.requestSources: Too many: must have at most 10 items'
  if (new Set(sources.map((s) => s.name)).size < sources.length) return 'spec.requestSources: Duplicate value'
  if (sources.some((s) => !/^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$/.test(s.name))) return 'name must be a DNS label'
  if (sources.some((s) => Boolean(s.linear) === Boolean(s.jira)))
    return 'a request source names exactly one of linear and jira'
  if (sources.some((s) => !s.credentialsSecretRef?.name)) return 'credentialsSecretRef: Required value'
  if (twice('linear', (a, b) => lower(a.team) === lower(b.team))) return 'at most one request source per Linear team'
  const sameSite = (a, b) => lower(a.site) === lower(b.site) || lower(a.cloudID) === lower(b.cloudID)
  return twice('jira', (a, b) => sameSite(a, b) && lower(a.project) === lower(b.project))
    ? 'at most one request source per Jira site and project'
    : undefined
}

/** The address a settings entry's token goes to, as config/policy/settings_address_policy.yaml reads it. */
function addressOf(plural, spec) {
  if (!spec) return ''
  if (plural === 'gitproviders') return spec.url || 'https://github.com'
  if (plural === 'chats') return spec.host === 'slack' ? 'https://slack.com' : spec.homeserver || 'default'
  if (spec.github) return spec.github.url || 'https://github.com'
  if (spec.gitlab) return spec.gitlab.url || 'https://gitlab.com'
  return spec.cloudFormation ? 'https://amazonaws.com' : ''
}

/** What the policies on agents refuse of a person's write, as their message, or undefined. */
function agentPolicy(obj, old, as) {
  const [spec, was] = [obj.spec, old?.spec ?? {}]
  const same = (key) => goJson(spec[key] ?? null) === goJson(was[key] ?? null)
  if (spec.image && !same('image')) return 'spec.image is set and changed only by others'
  for (const key of ['env', 'runtimeClassName', 'nodeSelector', 'tolerations', 'affinity'])
    if (!same(key)) return `spec.${key} is set and changed only by others`
  if (spec.credentialsSecretRef && !same('credentialsSecretRef') && spec.credentialsSecretRef.name !== SHARED_KEY)
    return "spec.credentialsSecretRef may name only the factory's shared key"
  const { stopped, ...rest } = spec.external ?? {}
  const { stopped: ended, ...before } = was.external ?? {}
  const onlyStops = stopped === true && !ended && goJson(rest) === goJson(before)
  if (spec.external && !same('external') && !onlyStops && spec.external.delegateOf !== as)
    return 'spec.external.delegateOf must name the writer'
  return undefined
}

/** The Secret of the model key the agents share. */
const SHARED_KEY = 'claude-credentials'

/** An agent's managedFields after a write by `manager`: it holds each field of the spec it changed, and nobody else does. */
function managed(obj, old, manager) {
  const changed = Object.keys({ ...old?.spec, ...obj.spec }).filter(
    (key) => goJson(obj.spec[key] ?? null) !== goJson(old?.spec?.[key] ?? null),
  )
  const held = new Map((obj.metadata.managedFields ?? []).map((e) => [e.manager, { ...e.fieldsV1?.['f:spec'] }]))
  for (const fields of held.values()) for (const key of changed) delete fields[`f:${key}`]
  const mine = held.get(manager) ?? {}
  for (const key of changed) if (obj.spec[key] !== undefined) mine[`f:${key}`] = {}
  held.set(manager, mine)
  return [...held]
    .filter(([, fields]) => Object.keys(fields).length)
    .map(([name, fields]) => ({ manager: name, operation: 'Update', fieldsV1: { 'f:spec': fields } }))
}

/** What the settings' policies refuse of a person's write, who `may` change settings there or not, as their message, or undefined. */
function settingsPolicy(plural, obj, old, as, may) {
  if (plural === 'agents') return agentPolicy(obj, old, as)
  // RBAC, as the operator's RoleBinding gives it, and the CRD's rule that a type stays.
  if (plural === 'alertsources' && !may) return `User "${as}" cannot write resource "alertsources"`
  if (plural === 'alertsources' && old && old.spec.type !== obj.spec.type) return 'type is immutable'
  if (plural === 'problems') {
    // config/policy/settings_approval_policy.yaml
    const approval = (problem) => goJson(problem?.spec.crewDefaults?.approval ?? [])
    return !may && approval(obj) !== approval(old)
      ? 'spec.crewDefaults.approval is set and changed only by someone who may change settings here'
      : undefined
  }
  if (plural === 'units') {
    // The same policy, on what checks a part that exists.
    const checks = (unit) => goJson([unit.spec.checkContexts ?? [], unit.spec.checkCommand ?? ''])
    return old && !may && checks(obj) !== checks(old)
      ? 'spec.checkContexts and checkCommand of a Unit are changed only by someone who may change settings here'
      : undefined
  }
  if (plural === 'crews') {
    // The same policy, on a crew's own.
    const guards = (crew) => goJson([crew?.spec.approval ?? [], crew?.spec.specApproval ?? 'Person'])
    return !may && guards(obj) !== guards(old)
      ? 'spec.approval and spec.specApproval are set and changed only by someone who may change settings here'
      : undefined
  }
  if (!['gitproviders', 'deploytargets', 'chats'].includes(plural)) return undefined
  const [spec, was] = [obj.spec, old?.spec]
  const same = (key) => goJson(spec[key] ?? null) === goJson(was?.[key] ?? null)
  if (plural === 'deploytargets' && !same('argoCD')) return 'spec.argoCD is set and changed only by others'
  if (plural === 'gitproviders' && !(same('ci') && same('packages'))) return 'spec.ci and spec.packages are not yours'
  const moved = plural === 'gitproviders' && !(same('url') && same('owner') && same('provider'))
  if (was && moved && (spec.ci || spec.packages))
    return 'spec.url, provider and owner are not yours beside ci or packages'
  if (was && plural === 'chats' && !(same('host') && same('homeserver'))) return 'a Chat stays on its host'
  const [address, secret] = [addressOf(plural, spec), spec.credentialsSecretRef?.name ?? '']
  const changed =
    !was ||
    address !== addressOf(plural, was) ||
    secret !== (was.credentialsSecretRef?.name ?? '') ||
    moved ||
    spec.github?.repository !== was.github?.repository ||
    spec.gitlab?.project !== was.gitlab?.project
  if (!spec.argoCD && changed) {
    const [, scheme, host, port] = address.match(/^(https?):\/\/([^/:]+)(?::(\d+))?/) ?? []
    const origin = scheme ? `${scheme}.${port ?? (scheme === 'https' ? 443 : 80)}.${host.toLowerCase()}` : address
    if (
      secret === was?.credentialsSecretRef?.name ||
      !/^ui-[a-z0-9]{8,40}[.]/.test(secret) ||
      secret.slice(secret.indexOf('.') + 1) !== origin
    )
      return `a new or changed address or Secret needs a new Secret made for this address, not ${secret || 'none'}`
  }
  for (const [now, before] of [
    [spec.people, was?.people],
    [spec.slack?.people, was?.slack?.people],
  ])
    if ((now ?? []).some((p) => p.user !== as && !(before ?? []).some((o) => goJson(o) === goJson(p))))
      return 'people may name only the writer'
  return undefined
}

function status(res, code, reason, message) {
  res.writeHead(code, { 'content-type': 'application/json' })
  res.end(JSON.stringify({ kind: 'Status', status: 'Failure', code, reason, message }))
}

function readJson(req) {
  return new Promise((resolve) => {
    let text = ''
    req.on('data', (chunk) => (text += chunk))
    req.on('end', () => {
      try {
        resolve(JSON.parse(text))
      } catch {
        resolve(undefined)
      }
    })
  })
}

/** A JSON merge patch (RFC 7396) of `patch` onto `target`. */
function mergePatch(target, patch) {
  if (patch === null || typeof patch !== 'object' || Array.isArray(patch)) return patch
  const out = target !== null && typeof target === 'object' && !Array.isArray(target) ? { ...target } : {}
  for (const [k, v] of Object.entries(patch)) {
    if (v === null) delete out[k]
    else out[k] = mergePatch(out[k], v)
  }
  return out
}

/**
 * A value as the API server's Go encoder writes it: `&`, `<`, `>`, U+2028 and
 * U+2029 escaped, which JSON.stringify leaves as they are.
 */
function goJson(value) {
  return JSON.stringify(value).replace(GO_ESCAPED, goEscape)
}

/** What Go's JSON encoder writes as a \u escape inside a string. */
const GO_ESCAPED = /[&<>\u2028\u2029]/g

/** The escape Go's encoder writes for character c. */
const goEscape = (c) => `\\u${c.charCodeAt(0).toString(16).padStart(4, '0')}`

/**
 * Whether a JSON patch `test` of `value` matches `stored`, as the API server's
 * JSON patch library decides it (#272): objects by their members and lists by
 * their items, whatever the order of an object's keys, and a string, number,
 * boolean or null by its bytes, the stored one as Go's encoder writes it and
 * the tested one as the client sent it. So a test of a string holding `&`
 * fails, as it does there.
 */
function patchEqual(stored, value) {
  if (Array.isArray(stored) || Array.isArray(value)) {
    return (
      Array.isArray(stored) &&
      Array.isArray(value) &&
      stored.length === value.length &&
      stored.every((v, i) => patchEqual(v, value[i]))
    )
  }
  const object = (v) => v !== null && typeof v === 'object'
  if (object(stored) || object(value)) {
    if (!object(stored) || !object(value)) return false
    const keys = Object.keys(stored)
    return (
      keys.length === Object.keys(value).length &&
      keys.every((k) => Object.hasOwn(value, k) && patchEqual(stored[k], value[k]))
    )
  }
  return stored !== undefined && goJson(stored) === JSON.stringify(value)
}

/** A JSON pointer's reference token as the key it names: ~1 is /, ~0 is ~. */
const unescapeKey = (k) => k.replaceAll('~1', '/').replaceAll('~0', '~')

/** A list index of a JSON pointer: digits with no leading zero. */
const INDEX = /^(0|[1-9][0-9]*)$/

/**
 * A JSON patch (RFC 6902) of add, remove, replace and test ops onto `target`:
 * on object members and on list items by index, an add at `-` appending to a
 * list and an add at an index inserting there. Returns the patched object;
 * null when a test fails, which the API server answers with 422; undefined for
 * any other op, or a path that is not there.
 */
function jsonPatch(target, ops) {
  if (!Array.isArray(ops)) return undefined
  const out = structuredClone(target)
  for (const op of ops) {
    if (
      !['add', 'remove', 'replace', 'test'].includes(op?.op) ||
      typeof op.path !== 'string' ||
      !op.path.startsWith('/')
    )
      return undefined
    const keys = Array.from(op.path.slice(1).split('/'), unescapeKey)
    const last = keys.pop()
    let at = out
    for (const k of keys) {
      const next = Array.isArray(at) ? (INDEX.test(k) ? at[Number(k)] : undefined) : at[k]
      if (next === null || typeof next !== 'object') return undefined
      at = next
    }
    if (Array.isArray(at)) {
      const append = op.op === 'add' && last === '-'
      const i = append ? at.length : INDEX.test(last) ? Number(last) : -1
      if (i < 0 || i > at.length || (i === at.length && op.op !== 'add')) return undefined
      if (op.op === 'test') {
        if (!patchEqual(at[i], op.value)) return null
      } else if (op.op === 'remove') at.splice(i, 1)
      else if (op.op === 'add') at.splice(i, 0, op.value)
      else at[i] = op.value
    } else if (op.op === 'test') {
      if (!patchEqual(at[last], op.value)) return null
    } else if (op.op === 'remove' || op.op === 'replace') {
      if (!Object.hasOwn(at, last)) return undefined
      if (op.op === 'remove') delete at[last]
      else at[last] = op.value
    } else at[last] = op.value
  }
  return out
}

/** A fake API whose objects default to `namespace` when they name none. */
export function fakeApi(namespace) {
  let rv = 1
  const store = new Map() // plural -> Map(namespace/name -> object)
  const watchers = new Map() // plural -> Set(res)
  const refused = new Set() // plurals answered with 403
  for (const k of Object.values(RESOURCES)) {
    store.set(k, new Map())
    watchers.set(k, new Set())
  }
  const key = (obj) => `${obj.metadata.namespace}/${obj.metadata.name}`
  const put = (plural, obj) => {
    obj.metadata = { namespace, generation: 1, ...obj.metadata, resourceVersion: String(++rv) }
    store.get(plural).set(key(obj), obj)
    return obj
  }
  // Every event, so a watch from resourceVersion R first gets what happened
  // after R, as the real API server does.
  const history = []
  const send = (plural, type, obj) => {
    history.push({
      plural,
      namespace: obj.metadata.namespace,
      rv: Number(obj.metadata.resourceVersion),
      line: `${JSON.stringify({ type, object: obj })}\n`,
    })
    for (const w of watchers.get(plural))
      if (!w.namespace || w.namespace === obj.metadata.namespace) w.res.write(history.at(-1).line)
  }
  /** Every write it took or refused, in order: method, path, body, and who it was made as. */
  const writes = []
  let suffix = 0
  // The message the next write is refused with, set by refuseNextWrite().
  let refusal
  // The message the next write is refused with that this picks, set by refuseWrite().
  let refusing
  const refusedNow = (entry) => {
    if (!refusing?.when(entry)) return undefined
    const { message } = refusing
    refusing = undefined
    return message
  }
  // Who may not act on the apps, set by keepApps(); everybody else signed in may.
  const lookers = new Set()
  // Who may change settings, set by grantSettings().
  const settlers = new Set()
  // The namespaces beside the fake's own: name -> { labels, open }, open once who may change settings is let in.
  const spaces = new Map()
  let holding = false
  // The projects kept from who may change the rest, set by keepProject().
  const others = new Set()
  /** Whether a person may write in a namespace: it is a project's, or made for one and opened. */
  const mayIn = (as, ns) =>
    settlers.has(as) &&
    !others.has(ns) &&
    (ns === namespace || spaces.get(ns)?.open === true || store.get('projects').has(`${ns}/${ns}`))
  const makeSpace = async (req, res) => {
    const body = await readJson(req)
    const as = req.headers['impersonate-user']
    const entry = { method: 'POST', path: '/api/v1/namespaces', body, as }
    writes.push(entry)
    const word = refusedNow(entry)
    if (word) return status(res, 403, 'Forbidden', word)
    if (!settlers.has(as)) return status(res, 403, 'Forbidden', `User "${as}" cannot create resource "namespaces"`)
    const { name, labels, ...more } = body.metadata
    if (
      /^(kube|openshift)-/.test(name) ||
      Object.keys(more).length ||
      labels?.['factory.thopus.io/made-in'] !== 'ui' ||
      Object.entries(labels).some(
        ([k, v]) => k !== 'factory.thopus.io/made-in' && !(k === 'factory.thopus.io/shared-secrets' && v === 'true'),
      )
    )
      return status(res, 403, 'Forbidden', 'projects-in-their-own-namespaces refuses it')
    if (name === namespace || spaces.has(name))
      return status(res, 409, 'AlreadyExists', `namespaces "${name}" already exists`)
    spaces.set(name, { labels, open: !holding })
    res.writeHead(201, { 'content-type': 'application/json' })
    res.end(JSON.stringify(body))
  }
  // The object that changes before the next write is judged, set by changeBeforeNextWrite().
  let moving
  const move = () => {
    if (!moving) return
    const { plural, name, change } = moving
    moving = undefined
    const old = store.get(plural).get(`${namespace}/${name}`)
    // Unless `change` says more, nothing of it changes but its resourceVersion; the watches hear of it as of any change.
    if (old) send(plural, 'MODIFIED', put(plural, change ? change(structuredClone(old)) : structuredClone(old)))
  }
  const drop = (plural, k) => {
    const obj = store.get(plural).get(k)
    store.get(plural).delete(k)
    send(plural, 'DELETED', { ...obj, metadata: { ...obj.metadata, resourceVersion: String(++rv) } })
  }
  const owned = (uid) =>
    [...store].flatMap(([plural, objs]) =>
      [...objs].filter(([, o]) => o.metadata.ownerReferences?.some((r) => r.uid === uid)).map(([k]) => ({ plural, k })),
    )
  /** What a delete does: all that it owns goes first, and it stays while a finalizer or something it owns does. */
  const take = (plural, k) => {
    const obj = store.get(plural).get(k)
    if (!obj) return
    const { uid } = obj.metadata
    for (const child of uid ? owned(uid) : []) take(child.plural, child.k)
    if (!obj.metadata.finalizers?.length && !(uid && owned(uid).length)) return drop(plural, k)
    if (obj.metadata.deletionTimestamp) return
    const metadata = { ...obj.metadata, deletionTimestamp: new Date().toISOString() }
    send(plural, 'MODIFIED', put(plural, { ...obj, metadata }))
  }
  /** A delete by a person who may change the settings there: of what Settings removes, whose preconditions hold. */
  const erase = async (req, res, plural, ns, name) => {
    const body = await readJson(req)
    const as = req.headers['impersonate-user']
    const entry = { method: 'DELETE', path: new URL(req.url, 'http://x').pathname, body, as }
    writes.push(entry)
    const word = refusedNow(entry)
    if (word) return status(res, 403, 'Forbidden', word)
    move()
    const space = plural === 'namespaces'
    const may = [
      ...['agents', 'chats', 'deploytargets', 'gitproviders', 'namespaces'],
      ...['problems', 'units', 'testenvironments', 'alertsources'],
    ]
    if (!as || !mayIn(as, ns) || !may.includes(plural))
      return status(res, 403, 'Forbidden', `User "${as}" cannot delete resource "${plural}"`)
    const at = spaces.get(ns)
    const old = space
      ? at && { metadata: { name, labels: at.labels, uid: `uid-of-${name}`, resourceVersion: '1', ...at.metadata } }
      : store.get(plural).get(`${ns}/${name}`)
    if (!old) return status(res, 404, 'NotFound', `${plural} "${name}" not found`)
    for (const [field, value] of Object.entries(body?.preconditions ?? {}))
      if (old.metadata[field] !== value)
        return status(res, 409, 'Conflict', `the ${field} in the precondition does not match`)
    // config/policy/settings_project_policy.yaml, which lets those pass who may update namespaces anyway.
    if (space && at.labels?.['factory.thopus.io/made-in'] !== 'ui' && !at.admins?.includes(as))
      return status(res, 403, 'Forbidden', `denied request: namespace ${name} was not made in the UI`)
    if (!body?.dryRun?.includes('All')) {
      if (!space) take(plural, `${ns}/${name}`)
      else {
        for (const [kind, objs] of store) for (const k of [...objs.keys()]) if (k.startsWith(`${ns}/`)) drop(kind, k)
        spaces.delete(ns)
      }
    }
    res.writeHead(200, { 'content-type': 'application/json' })
    res.end(JSON.stringify(space ? old : { kind: 'Status', status: 'Success' }))
  }
  const write = async (req, res, plural, ns, name) => {
    const body = await readJson(req)
    const contentType = req.headers['content-type']
    const as = req.headers['impersonate-user']
    const { pathname, searchParams } = new URL(req.url, 'http://x')
    const dryRun = searchParams.get('dryRun') === 'All'
    const entry = { method: req.method, path: pathname, contentType, body, as, ...(dryRun ? { dryRun } : {}) }
    writes.push(entry)
    const word = refusedNow(entry)
    if (word) return status(res, 403, 'Forbidden', word)
    move()
    if (refusal) {
      const message = refusal
      refusal = undefined
      return status(res, 422, 'Invalid', message)
    }
    let obj
    const before = store.get(plural).get(`${ns}/${name}`)
    if (req.method === 'POST') {
      if (!body?.metadata) return status(res, 400, 'BadRequest', 'the body is not an object')
      const generated = body.metadata.generateName
        ? `${body.metadata.generateName}${String(++suffix).padStart(5, 'x')}`
        : ''
      obj = { ...body, metadata: { ...body.metadata, namespace: ns, name: body.metadata.name ?? generated } }
      delete obj.metadata.generateName
    } else {
      const type = req.headers['content-type']
      if (type !== 'application/merge-patch+json' && type !== 'application/json-patch+json')
        return status(res, 415, 'UnsupportedMediaType', 'the fake API takes only merge and JSON patches')
      const old = store.get(plural).get(`${ns}/${name}`)
      if (!old) return status(res, 404, 'NotFound', `${plural} "${name}" not found`)
      obj = type === 'application/merge-patch+json' ? mergePatch(old, body) : jsonPatch(old, body)
      // What the API server answers a JSON patch whose test fails.
      if (obj === null)
        return status(res, 422, 'Invalid', 'the server rejected our request due to an error in our request')
      if (!obj)
        return status(res, 422, 'UnprocessableEntity', 'the fake API takes only add, remove, replace and test ops')
      // The generation moves on a write of the spec, never on one of the status alone.
      const generation = old.metadata.generation ?? 1
      obj.metadata = { ...obj.metadata, generation: generation + (goJson(obj.spec) === goJson(old.spec) ? 0 : 1) }
    }
    // A merge patch that says which version it was made from fails on any other.
    const lock = req.method === 'PATCH' && !Array.isArray(body) ? body?.metadata?.resourceVersion : undefined
    if (lock !== undefined && lock !== before.metadata.resourceVersion)
      return status(
        res,
        409,
        'Conflict',
        `the object has been modified; please apply your changes to the latest version`,
      )
    if (plural === 'projects' && as) {
      const made = spaces.get(ns)?.labels?.['factory.thopus.io/made-in'] === 'ui'
      if (!mayIn(as, ns)) return status(res, 403, 'Forbidden', `User "${as}" cannot write projects in ${ns}`)
      if (req.method === 'POST' && (!made || obj.metadata.name !== ns))
        return status(res, 403, 'Forbidden', `namespace ${ns} was not made for a project`)
    }
    if (plural === 'agents') {
      if (as && !settlers.has(as)) return status(res, 403, 'Forbidden', `User "${as}" cannot change agents`)
      obj.metadata.managedFields = managed(obj, before, searchParams.get('fieldManager') ?? 'unknown')
    }
    const refused = REFUSE[plural]?.(obj)
    if (refused) return status(res, 422, 'Invalid', refused)
    if (['problems', 'units'].includes(plural) && lookers.has(as))
      return status(res, 403, 'Forbidden', `User "${as}" cannot patch resource "${plural}"`)
    const policy = as && settingsPolicy(plural, obj, before, as, mayIn(as, ns))
    if (policy) return status(res, 403, 'Forbidden', policy)
    const created = req.method === 'POST'
    if (created && store.get(plural).has(`${ns}/${obj.metadata.name}`))
      return status(res, 409, 'AlreadyExists', `${plural} "${obj.metadata.name}" already exists`)
    if (created) obj.metadata.uid ??= randomUUID()
    if (!dryRun) send(plural, created ? 'ADDED' : 'MODIFIED', put(plural, obj))
    res.writeHead(created ? 201 : 200, { 'content-type': 'application/json' })
    res.end(JSON.stringify(obj))
  }
  const secrets = new Map() // namespace/name -> Secret
  const closed = new Set() // Secrets whose next patch is refused
  const secret = async (req, res, ns, name) => {
    const answer = (code, value) => {
      res.writeHead(code, { 'content-type': 'application/json' })
      res.end(JSON.stringify(value))
    }
    const body = req.method === 'GET' ? undefined : await readJson(req)
    const as = req.headers['impersonate-user']
    if (!name && req.method === 'POST' && settlers.has(as)) {
      const entry = { method: 'POST', path: new URL(req.url, 'http://x').pathname, body, as }
      writes.push(entry)
      const word = refusedNow(entry)
      if (word) return status(res, 403, 'Forbidden', word)
      const { name: made, labels, annotations } = body.metadata
      if (
        body.type !== 'Opaque' ||
        body.immutable !== true ||
        !/^ui-[a-z0-9]{8,40}([.][a-z0-9.-]+)?$/.test(made) ||
        JSON.stringify(labels) !== '{"factory.thopus.io/made-in":"ui"}' ||
        annotations
      )
        return status(res, 403, 'Forbidden', 'settings-secrets-are-write-only refuses it')
      if (secrets.has(`${ns}/${made}`)) return status(res, 409, 'AlreadyExists', 'the Secret is there')
      secrets.set(`${ns}/${made}`, body)
      return answer(201, body)
    }
    if (!name) return status(res, 403, 'Forbidden', 'nobody may list or make Secrets')
    const old = secrets.get(`${ns}/${name}`)
    if (!old) return status(res, 404, 'NotFound', 'no such Secret')
    if (req.method === 'GET') return answer(200, old)
    if (req.method !== 'PATCH') return status(res, 405, 'MethodNotAllowed', 'only GET and PATCH')
    const lock = body?.metadata?.resourceVersion
    if (lock !== undefined && lock !== old.metadata.resourceVersion)
      return status(res, 409, 'Conflict', 'the Secret has changed')
    if (closed.delete(name)) return status(res, 403, 'Forbidden', 'cannot patch resource "secrets"')
    const next = mergePatch(old, body)
    next.metadata.resourceVersion = String(++rv)
    // Which keys it holds shows in its managedFields alone (credentials.mjs).
    const held = Object.keys(next.data ?? {}).map((k) => [`f:${k}`, {}])
    next.metadata.managedFields = [
      { manager: 'thopus-ui', time: new Date().toISOString(), fieldsV1: { 'f:data': Object.fromEntries(held) } },
    ]
    secrets.set(`${ns}/${name}`, next)
    return answer(200, next)
  }
  const configMaps = new Map() // namespace/name -> ConfigMap
  const pods = []
  const configMap = async (req, res, at) => {
    const body = req.method === 'PATCH' ? await readJson(req) : undefined
    const as = req.headers['impersonate-user']
    const entry = { method: req.method, path: new URL(req.url, 'http://x').pathname, body, as }
    if (body) writes.push(entry)
    const word = settlers.has(as) ? body && refusedNow(entry) : 'cannot read or patch resource "configmaps"'
    if (word) return status(res, 403, 'Forbidden', word)
    const old = configMaps.get(at)
    if (!old) return status(res, 404, 'NotFound', 'no such ConfigMap')
    if (body) {
      const lock = body.metadata?.resourceVersion
      if (lock !== undefined && lock !== old.metadata.resourceVersion)
        return status(res, 409, 'Conflict', 'the ConfigMap has changed')
      const next = mergePatch(old, body)
      next.metadata.resourceVersion = String(++rv)
      configMaps.set(at, next)
    }
    res.writeHead(200, { 'content-type': 'application/json' })
    res.end(JSON.stringify(configMaps.get(at)))
  }
  const server = http.createServer((req, res) => {
    const url = new URL(req.url, 'http://x')
    const listed = url.pathname.match(/^\/api\/v1\/namespaces\/([^/]+)\/configmaps\/([^/]+)$/)
    if (listed && ['GET', 'PATCH'].includes(req.method)) {
      void configMap(req, res, `${listed[1]}/${listed[2]}`)
      return
    }
    const kept = url.pathname.match(/^\/api\/v1\/namespaces\/([^/]+)\/secrets(?:\/([^/]+))?$/)
    if (kept) {
      void secret(req, res, kept[1], kept[2])
      return
    }
    if (url.pathname === '/apis/authorization.k8s.io/v1/selfsubjectaccessreviews' && req.method === 'POST') {
      void readJson(req).then((body) => {
        const { group, resource, verb, namespace: ns } = body.spec.resourceAttributes
        const as = req.headers['impersonate-user']
        const right = `${group}/${resource}/${verb}`
        const allowed =
          right === 'ui.thopus.io/projects/use'
            ? settlers.has(as)
            : ['problems', 'crews', 'units'].some((kind) => right === `factory.thopus.io/${kind}/patch`) // Everybody signed in may act here.
              ? Boolean(as) && !lookers.has(as)
              : ['ui.thopus.io/settings/use', 'factory.thopus.io/projects/create'].includes(right) && mayIn(as, ns)
        res.writeHead(201, { 'content-type': 'application/json' })
        res.end(JSON.stringify({ ...body, status: { allowed } }))
      })
      return
    }
    const space = url.pathname.match(/^\/api\/v1\/namespaces\/([^/]+)$/)
    if (space && req.method === 'DELETE') {
      void erase(req, res, 'namespaces', space[1], space[1])
      return
    }
    if (url.pathname === '/api/v1/namespaces' && req.method === 'POST') {
      void makeSpace(req, res)
      return
    }
    if (space && req.method === 'GET') {
      const at = spaces.get(space[1])
      if (!at?.readers?.includes(req.headers['impersonate-user']))
        return status(res, 403, 'Forbidden', 'cannot get resource "namespaces"')
      res.writeHead(200, { 'content-type': 'application/json' })
      return res.end(JSON.stringify({ metadata: { name: space[1], labels: at.labels, ...at.metadata } }))
    }
    const one = url.pathname.match(
      /^\/apis\/factory\.thopus\.io\/v1beta1\/namespaces\/([^/]+)\/([a-z]+)(?:\/([^/]+))?$/,
    )
    if (one && store.has(one[2]) && ((req.method === 'POST' && !one[3]) || (req.method === 'PATCH' && one[3]))) {
      void write(req, res, one[2], one[1], one[3] && decodeURIComponent(one[3]))
      return
    }
    if (one && store.has(one[2]) && req.method === 'DELETE' && one[3]) {
      void erase(req, res, one[2], one[1], decodeURIComponent(one[3]))
      return
    }
    if (one && store.has(one[2]) && req.method === 'GET' && one[3]) {
      const obj = store.get(one[2]).get(`${one[1]}/${decodeURIComponent(one[3])}`)
      if (!obj) return status(res, 404, 'NotFound', `${one[2]} "${one[3]}" not found`)
      res.writeHead(200, { 'content-type': 'application/json' })
      return res.end(JSON.stringify(obj))
    }
    if (
      req.method === 'GET' &&
      (/^\/api\/v1\/namespaces\/[^/]+\/pods$/.test(url.pathname) || url.pathname === '/api/v1/nodes')
    ) {
      res.writeHead(200, { 'content-type': 'application/json' })
      const items = url.pathname.endsWith('/pods') ? pods : []
      return res.end(JSON.stringify({ metadata: { resourceVersion: String(rv) }, items }))
    }
    const m = url.pathname.match(/^\/apis\/factory\.thopus\.io\/v1beta1(?:\/namespaces\/([^/]+))?\/([a-z]+)$/)
    if (req.method !== 'GET' || !m || !store.has(m[2])) {
      res.writeHead(404, { 'content-type': 'application/json' })
      return res.end(JSON.stringify({ kind: 'Status', code: 404, message: 'not found' }))
    }
    const [, ns, plural] = m
    if (refused.has(plural)) {
      res.writeHead(403, { 'content-type': 'application/json' })
      return res.end(
        JSON.stringify({
          kind: 'Status',
          code: 403,
          reason: 'Forbidden',
          message: `${plural}.factory.thopus.io is forbidden: the UI's role cannot list it`,
        }),
      )
    }
    const inScope = (objNs) => !ns || objNs === ns
    if (url.searchParams.get('watch') === '1') {
      res.writeHead(200, { 'content-type': 'application/json' })
      res.flushHeaders()
      const from = Number(url.searchParams.get('resourceVersion') || 0)
      for (const h of history) if (h.plural === plural && h.rv > from && inScope(h.namespace)) res.write(h.line)
      const w = { res, namespace: ns }
      watchers.get(plural).add(w)
      res.on('close', () => watchers.get(plural).delete(w))
      return
    }
    const items = [...store.get(plural).values()].filter((o) => inScope(o.metadata.namespace))
    res.writeHead(200, { 'content-type': 'application/json' })
    res.end(JSON.stringify({ metadata: { resourceVersion: String(rv) }, items }))
  })
  return {
    server,
    writes,
    /** The Secrets it holds, by namespace/name. */
    secrets,
    /** Puts an empty Secret in place of any of that name. */
    addSecret(ns, name) {
      const metadata = { name, namespace: ns, uid: randomUUID(), resourceVersion: String(++rv) }
      secrets.set(`${ns}/${name}`, { apiVersion: 'v1', kind: 'Secret', type: 'Opaque', metadata })
    },
    /** Refuses the next patch of the Secret of that name with 403. */
    refuseWriteOfSecret(name) {
      closed.add(name)
    },
    /** The ConfigMaps it holds, by namespace/name. */
    configMaps,
    addConfigMap(ns, name, data) {
      const metadata = { name, namespace: ns, resourceVersion: String(++rv) }
      configMaps.set(`${ns}/${name}`, { apiVersion: 'v1', kind: 'ConfigMap', metadata, ...(data ? { data } : {}) })
    },
    /** What a list of pods answers, in any namespace. */
    pods,
    /** The stored object of a kind, as the API has it now. */
    get(plural, name, ns = namespace) {
      return store.get(plural).get(`${ns}/${name}`)
    },
    /** The namespaces beside its own: name -> { labels, open }. */
    spaces,
    /**
     * Puts a namespace there; `readers` may read it, `admins` change any, and `open` is whether who may change
     * settings may write in it.
     */
    addSpace(name, { labels = {}, open = false, readers, admins, metadata } = {}) {
      spaces.set(name, { labels, open, readers, admins, metadata })
    },
    /** What the operator does once its part outside is done: takes the finalizers off, and what was going is gone. */
    release(plural, name, ns = namespace) {
      const obj = store.get(plural).get(`${ns}/${name}`)
      send(plural, 'MODIFIED', put(plural, { ...obj, metadata: { ...obj.metadata, finalizers: [] } }))
      if (!obj.metadata.deletionTimestamp) return
      take(plural, `${ns}/${name}`)
      for (const [kind, objs] of store)
        for (const [k, o] of [...objs])
          if (o.metadata.deletionTimestamp && obj.metadata.ownerReferences?.some((r) => r.uid === o.metadata.uid))
            take(kind, k)
    },
    /** From now on a new namespace stays closed, as while the operator is down, until letIn(). */
    holdNamespaces(on = true) {
      holding = on
    },
    /** What the operator does for a namespace made for a project: lets who may change settings in. */
    letIn(name) {
      spaces.get(name).open = true
    },
    /** Takes the right to act on apps from a person, or gives it back. */
    keepApps(who, on = true) {
      if (on) lookers.add(who)
      else lookers.delete(who)
    },
    /** Makes a project somebody else's: nobody of grantSettings() may change it. */
    keepProject(ns) {
      others.add(ns)
    },
    /** Refuses the next write with 422 and `message`, as the API server does when the CRD refuses a value. */
    refuseNextWrite(message) {
      refusal = message
    },
    /** Refuses the next write that `when` picks, by its method, path, body and dryRun, with 403 and `message`. */
    refuseWrite(when, message) {
      refusing = { when, message }
    },
    /** Lets `user` change every project's settings, as the operator's RoleBinding does; or no longer. */
    grantSettings(user, on = true) {
      if (on) settlers.add(user)
      else settlers.delete(user)
    },
    /**
     * Changes the object once, just before the next write of any object is
     * judged: its resourceVersion moves, as when an operator's status write
     * lands between a client's read and its patch. `change` may return it changed otherwise.
     */
    changeBeforeNextWrite(plural, name, change) {
      moving = { plural, name, change }
    },
    /** How many watches of a kind are open. */
    watching(plural) {
      return watchers.get(plural).size
    },
    add(plural, obj) {
      send(plural, 'ADDED', put(plural, obj))
    },
    modify(plural, obj) {
      send(plural, 'MODIFIED', put(plural, obj))
    },
    remove(plural, name, ns = namespace) {
      drop(plural, `${ns}/${name}`)
    },
    /** Answers every read of a kind with 403 from now on, and ends its open watches. */
    refuse(plural) {
      refused.add(plural)
      for (const w of [...watchers.get(plural)]) {
        watchers.get(plural).delete(w)
        w.res.end()
      }
    },
    /** Ends every open watch of a kind with an "expired" error, as the API does after compaction. */
    expire(plural) {
      for (const w of [...watchers.get(plural)]) {
        watchers.get(plural).delete(w)
        w.res.end(
          `${JSON.stringify({ type: 'ERROR', object: { kind: 'Status', code: 410, reason: 'Expired', message: 'too old resource version' } })}\n`,
        )
      }
    },
  }
}

/** Listens on a free port of 127.0.0.1 and resolves to the server's base URL. */
export function listen(server) {
  return new Promise((resolve) =>
    server.listen(0, '127.0.0.1', () => resolve(`http://127.0.0.1:${server.address().port}`)),
  )
}
