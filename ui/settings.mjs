// The Git hosts, environments and chats a person sets up in Settings (#940;
// docs/plans/done/settings-in-the-ui.md, "Credentials in a project"; docs/design.md, Settings and
// Account settings). Only where people sign in (UI_ACTIONS=oidc or account):
//
//   GET   /ui/settings                                the projects whose settings the person may change, and whether they may make one
//   ...   /ui/settings, /ui/settings/<project>, .../retry  settings-projects.mjs (#945): makes a project, and its daily budget
//   POST  /ui/settings/<project>/house-rules          settings-projects.mjs (#994): how the project's apps are built
//   POST  /ui/settings/<project>/remove, .../go-on, .../keep  settings-remove-project.mjs (#994): removes a whole project
//   POST  /ui/settings/<project>/<kind>               connects one: its name, address and token
//   POST  /ui/settings/<project>/<kind>/<name>/token    a new token for the address the person saw
//   POST  /ui/settings/<project>/<kind>/<name>/address  a new address, always with its token
//   PATCH /ui/settings/<project>/environments/<name>    who approves, what for, and its parameters
//   PATCH /ui/settings/<project>/chats/<name>           how long the news waits
//   POST  /ui/settings/<project>/chats/<name>/me        the person's own entry among a chat's people
//   ...   /ui/settings/<project>/agents, outside-agents   settings-agents.mjs (#942); neither takes a token
//   POST  /ui/settings/<project>/apps/<name>/requests, requests-key, -mode, -stop  settings-requests.mjs (#994): Linear and Jira
//   POST  /ui/settings/<project>/apps/<name>/releases, releases-token, -stop  settings-releases.mjs (#1046): its releases on GitHub
//   POST  /ui/settings/<project>/alerts, .../alerts/<name>/word  settings-alerts.mjs (#994): the tools whose alerts it takes
//   POST  /ui/settings/<project>/<kind>/<name>/remove   settings-remove.mjs (#983): removes one that nothing uses; with apps, an app (#994)
//
// <kind> is git-hosts, environments or chats. A request says what a person chose, never a
// Kubernetes object: this module reads the fields listed here, refuses any other, and
// writes the objects itself, as the person. RBAC, the CRDs and config/policy/settings_*.yaml decide.
//
// A token is written and never read. It goes from the request into one new
// Secret, named for the address it goes to, and into no answer, log line or error. The
// steps, in this order, so that one cut short leaves nothing that works half:
//
//   0. the entry's write, as a dry run: what the cluster refuses is refused before a token is stored
//   1. an annotation on the Project that names the Secret to come
//   2. the Secret, immutable, by create alone
//   3. the entry, with its address and the Secret's name in one write
//
// Cut short after 1 or 2, the entry is as it was, and the operator removes the
// unused Secret after a day, which it finds by the annotation. A second try makes a new one.

import { randomBytes } from 'node:crypto'
import { isDeepStrictEqual } from 'node:util'
import { createAgentRoutes } from './settings-agents.mjs'
import { createAlertRoutes } from './settings-alerts.mjs'
import { createProjectRoutes } from './settings-projects.mjs'
import { createReleaseRoutes } from './settings-releases.mjs'
import { createStaying } from './settings-remove-project.mjs'
import { createRemoval } from './settings-remove.mjs'
import { createRequestRoutes } from './settings-requests.mjs'
import { invalid, isObject, matching, NAME, oneOf, read, REASONS, Refused, statusOf } from './settings-read.mjs'

/** The Project's annotations that name the Secrets made here (api/v1beta1, AnnotationUISecretPrefix). */
export const SECRET_NOTE_PREFIX = 'ui-secrets.factory.thopus.io/'

const API = '/apis/factory.thopus.io/v1beta1'
const MERGE_PATCH = 'application/merge-patch+json'
const JSON_PATCH = 'application/json-patch+json'
const FIELD_MANAGER = 'thopus-ui'
const JSON_TYPE = { 'content-type': 'application/json', 'cache-control': 'no-store' }
const METADATA = 'application/json;as=PartialObjectMetadata;g=meta.k8s.io;v=v1,application/json'

/** The most bytes a request may have: a GitHub App's private key is under 4 KiB. */
const MAX_BODY = 64 * 1024
const MAX_VALUE = 16 * 1024

/** A host a Secret's name can hold: a DNS name or an IPv4 address. */
const HOST = /^[a-z0-9]([a-z0-9-]*[a-z0-9])?([.][a-z0-9]([a-z0-9-]*[a-z0-9])?)*$/

/**
 * An address as it is stored, normalized, so that the host the policy reads in it is
 * the one the Secret is named for: http(s), a DNS name or an IPv4 address, no user, query or fragment.
 */
function address({ plain = false, path = true, never } = {}) {
  return (value) => {
    let url
    try {
      url = new URL(typeof value === 'string' && value.length <= 2048 ? value.trim() : '')
    } catch {
      throw invalid('The address must be a whole one, such as https://git.example.com')
    }
    if (url.protocol !== 'https:' && !(plain && url.protocol === 'http:'))
      throw invalid(`The address must start with https://${plain ? ' or http://' : ''}`)
    if (url.username || url.password) throw invalid('The address must hold no user name or password')
    if (url.search || url.hash) throw invalid('The address must end before any ? or #')
    if (!HOST.test(url.hostname)) throw invalid('The address must name a host, such as git.example.com')
    const rest = url.pathname.replace(/\/+$/, '')
    if (rest && !path) throw invalid('The address must end after the host')
    if (never?.test(url.hostname)) throw invalid(`Leave the address empty for ${url.hostname}`)
    return `${url.origin}${rest}`
  }
}

/** The origin a Secret is named for, as the policy stored-tokens-keep-their-address reads it. */
export function originOf(address) {
  const url = new URL(address)
  return `${url.protocol.slice(0, -1)}.${url.port || (url.protocol === 'https:' ? '443' : '80')}.${url.hostname}`
}

/** A token, on one line. */
function token(value, key) {
  const text = typeof value === 'string' ? value.trim() : ''
  if (!text) throw invalid(`${key} is empty`)
  if (text.length > MAX_VALUE) throw invalid(`${key} is longer than ${MAX_VALUE} characters`)
  if (/[\r\n]/.test(text)) throw invalid(`${key} has a line break inside it`)
  return text
}

/** A private key's file, in PEM. */
function pem(value, key) {
  const text = typeof value === 'string' ? value.trim() : ''
  if (text.length > MAX_VALUE) throw invalid(`${key} is longer than ${MAX_VALUE} characters`)
  if (!text.startsWith('-----BEGIN ') || !text.split('\n')[0].includes('PRIVATE KEY'))
    throw invalid('That is not a private key: choose the .pem file GitHub gave you')
  return `${text}\n`
}

const region = matching(/^[a-z]{2}(-[a-z]+)+-[0-9]+$/, 32, 'The region is an AWS region, such as eu-west-1')
const account = matching(/^[0-9]{12}$/, 12, 'The account is the twelve digits of an AWS account')
const approval = oneOf('Required', 'None')
const tier = oneOf('development', 'production')

function parameters(value) {
  if (!isObject(value) || Object.keys(value).length > 50)
    throw invalid('At most 50 parameters, each a name and a value')
  for (const [key, text] of Object.entries(value)) {
    if (!/^[A-Za-z0-9]{1,255}$/.test(key)) throw invalid('A parameter’s name is letters and digits')
    if (typeof text !== 'string' || text.length > 4096) throw invalid(`${key} is longer than 4096 characters`)
  }
  return value
}

/** An environment's places: the fields that say where it is, the ones to have, its token's fields and its origin. */
const PLACES = {
  github: {
    fields: {
      url: address({ path: false, never: /^((www|api)[.])?github[.]com$/ }),
      repository: matching(/^[A-Za-z0-9-]+\/[A-Za-z0-9._-]+$/, 140, 'The repository is its owner and name, owner/name'),
    },
    required: ['repository'],
    credential: { token, packagesToken: token },
    needs: ['token'],
    origin: (at) => originOf(at.url ?? 'https://github.com'),
  },
  gitlab: {
    fields: {
      url: address({ never: /^(www[.])?gitlab[.]com$/ }),
      project: matching(
        /^[A-Za-z0-9_][A-Za-z0-9_.-]*(\/[A-Za-z0-9_][A-Za-z0-9_.-]*)+$/,
        1024,
        'The project is its whole path, group/project',
      ),
    },
    required: ['project'],
    credential: { token },
    needs: ['token'],
    origin: (at) => originOf(at.url ?? 'https://gitlab.com'),
  },
  cloudFormation: {
    fields: { region, account },
    required: ['region'],
    credential: { accessKeyId: token, secretAccessKey: token, sessionToken: token },
    needs: ['accessKeyId', 'secretAccessKey'],
    origin: () => originOf('https://amazonaws.com'),
  },
}

/** The fields of `spec` that `names` lists and that are set. */
const only = (spec, names) =>
  Object.fromEntries(names.filter((n) => spec?.[n] !== undefined && spec[n] !== '').map((n) => [n, spec[n]]))

/** `next` as a merge patch: a field of `names` it leaves out is removed. */
const whole = (next, names) => Object.fromEntries(names.map((n) => [n, next[n] ?? null]))

/** An environment's place: its one member's key. */
const placeOf = (spec) => Object.keys(PLACES).find((key) => isObject(spec?.[key]))

const digestMinutes = (value) => {
  if (!Number.isInteger(value) || value < 0 || value > 1440) throw invalid('The minutes are a whole number, 0 to 1440')
  return value
}

const SLACK_ID = matching(
  /^[UW][A-Z0-9]+$/,
  32,
  'The member ID starts with U or W, then capital letters and digits, such as U012AB3CD',
)
const MATRIX_ID = matching(
  /^@[a-z0-9._=/+-]+:[A-Za-z0-9.-]+(:[0-9]{1,5})?$/,
  255,
  'The Matrix ID is your whole one, such as @ada:example.com',
)

/** The person's entry among a chat's people: themselves alone, as the policy chat-people-are-themselves has it. */
function mine(host, id, as) {
  const groups = as.groups.filter((g) => !g.startsWith('system:')).slice(0, 20)
  const who = { user: as.user, ...(groups.length ? { groups } : {}) }
  return host === 'slack' ? { slackID: SLACK_ID(id), ...who } : { matrixID: MATRIX_ID(id), ...who }
}

/**
 * The kinds. `connect(body)` reads what a new one is made of; `address(body, spec)` a new
 * address of one that is there, which a chat has not: its people trust who runs its server; both give { spec, credential, origin }. `seen(spec)` is the address a person
 * is shown, which a new token is for; `kept(spec)` gives { credential, needs, origin, spec } for it.
 */
const KINDS = {
  'git-hosts': {
    kind: 'GitProvider',
    plural: 'gitproviders',
    word: 'Git host',
    connect(body) {
      const got = read(
        body,
        'a Git host',
        {
          name: String,
          provider: oneOf('gitea', 'github', 'gitlab'),
          url: address({ plain: true }),
          owner: matching(/^\S+$/, 100, 'The organization or group is its name in the address, without spaces'),
          credential: (v) => v,
        },
        ['name', 'provider', 'owner'],
      )
      const { url, owner, provider } = got
      if (!url && provider !== 'github') throw invalid('The Git host needs its address')
      return { spec: { provider, ...(url ? { url } : {}), owner }, ...gitCredential(provider, url) }
    },
    address(body, spec) {
      if (spec.ci || spec.packages)
        throw new Refused(
          403,
          'Whoever runs the cluster moves this Git host: the tokens of its CI and packages go along',
        )
      const { url, owner } = read(
        body,
        'the new address',
        {
          url: address({ plain: true }),
          owner: matching(/^\S+$/, 100, 'The organization or group is its name in the address, without spaces'),
        },
        ['owner'],
      )
      const provider = spec.provider ?? 'gitea'
      if (!url && provider !== 'github') throw invalid('The Git host needs its address')
      return { spec: { url: url ?? null, owner }, ...gitCredential(provider, url) }
    },
    seen: (spec) => ({ provider: spec.provider ?? 'gitea', ...only(spec, ['url', 'owner']) }),
    kept: (spec) => ({
      spec: { url: spec.url || null, owner: spec.owner },
      ...gitCredential(spec.provider ?? 'gitea', spec.url),
    }),
  },
  environments: {
    kind: 'DeployTarget',
    plural: 'deploytargets',
    word: 'environment',
    connect(body) {
      const got = read(
        body,
        'an environment',
        {
          name: String,
          at: (v) => v,
          tier,
          approval,
          parameters,
          credential: (v) => v,
        },
        ['name', 'at'],
      )
      const { place, at } = readPlace(got.at)
      return { spec: { [place]: at, ...only(got, ['tier', 'approval', 'parameters']) }, ...placeCredential(place, at) }
    },
    address(body, spec) {
      const { place, at } = readPlace(body)
      if (place !== placeOf(spec)) throw invalid('An environment stays with its kind of place: add another one instead')
      return { spec: { [place]: whole(at, Object.keys(PLACES[place].fields)) }, ...placeCredential(place, at) }
    },
    seen(spec) {
      const place = placeOf(spec)
      return { [place]: only(spec[place], Object.keys(PLACES[place].fields)) }
    },
    kept(spec) {
      const place = placeOf(spec)
      const at = only(spec[place], Object.keys(PLACES[place].fields))
      return { spec: { [place]: whole(at, Object.keys(PLACES[place].fields)) }, ...placeCredential(place, at) }
    },
    change(body, spec) {
      const got = read(body, 'an environment', {
        tier,
        approval: oneOf('Required', 'None', 'Default'),
        parameters,
      })
      const out = only(got, ['tier'])
      if (got.approval) out.approval = got.approval === 'Default' ? null : got.approval
      if (got.parameters) {
        const gone = Object.keys(spec.parameters ?? {}).filter((key) => !Object.hasOwn(got.parameters, key))
        out.parameters = { ...got.parameters, ...Object.fromEntries(gone.map((key) => [key, null])) }
      }
      return out
    },
  },
  chats: {
    kind: 'Chat',
    plural: 'chats',
    word: 'chat',
    connect(body, as) {
      const got = read(
        body,
        'a chat',
        {
          host: oneOf('matrix', 'slack'),
          homeserver: address({ plain: true }),
          aliasPrefix: matching(
            /^[a-z0-9][a-z0-9_-]*$/,
            70,
            'The start of the names is small letters, digits, - and _, at most 70',
          ),
          digestMinutes,
          me: (v) => v,
          credential: (v) => v,
        },
        ['host'],
      )
      if (got.host === 'slack' && got.homeserver) throw invalid('Slack has no address to give')
      const people = got.me === undefined ? undefined : [mine(got.host, got.me, as)]
      return {
        name: 'chat',
        spec: {
          ...only(got, ['host', 'homeserver', 'aliasPrefix', 'digestMinutes']),
          ...(people ? (got.host === 'slack' ? { slack: { people } } : { people }) : {}),
        },
        ...chatCredential(got.host, got.homeserver),
      }
    },
    seen: (spec) => ({ host: spec.host ?? 'matrix', ...only(spec, ['homeserver']) }),
    kept: (spec) => ({
      spec: spec.host === 'slack' ? {} : { homeserver: spec.homeserver || null },
      ...chatCredential(spec.host ?? 'matrix', spec.homeserver),
    }),
    change: (body) => read(body, 'a chat', { digestMinutes }),
  },
}

function gitCredential(provider, url) {
  const github = provider === 'github'
  return {
    credential: {
      username: matching(/^\S+$/, 255, 'The user name is the account’s login, without spaces'),
      token,
      ...(github
        ? {
            appId: matching(/^[0-9]+$/, 20, 'The App ID is a number: it is on the App’s page, under About'),
            privateKey: pem,
          }
        : {}),
    },
    needs: ['username', 'token'],
    // An App without its key, or a key without its App, signs nobody in.
    together: github ? ['appId', 'privateKey'] : [],
    origin: originOf(url || 'https://github.com'),
  }
}

function readPlace(value) {
  const place = isObject(value) && Object.keys(value).length === 1 ? Object.keys(value)[0] : undefined
  if (place === undefined || !Object.hasOwn(PLACES, place))
    throw new Refused(400, `Say where as one of ${Object.keys(PLACES).join(', ')}`)
  return { place, at: read(value[place], 'the place', PLACES[place].fields, PLACES[place].required) }
}

function placeCredential(place, at) {
  const { credential, needs, origin } = PLACES[place]
  return { credential, needs, origin: origin(at) }
}

function chatCredential(host, homeserver) {
  return host === 'slack'
    ? {
        credential: { botToken: token, appToken: token },
        needs: ['botToken', 'appToken'],
        origin: originOf('https://slack.com'),
      }
    : {
        credential: { accessToken: token },
        needs: ['accessToken'],
        origin: homeserver ? originOf(homeserver) : 'default',
        // The Secret says which server its token is for, and the operator sends it to no other (#1027). The
        // address of the install's own server isn't known here, so nothing is said of that one.
        beside: homeserver ? { homeserver } : {},
      }
}

/** A Secret's name for `origin`, or for no address, new each time (config/policy/settings_secret_policy.yaml). */
const secretName = (origin) => `ui-${randomBytes(10).toString('hex')}${origin ? `.${origin}` : ''}`

/**
 * The /ui/settings routes. `request(apiPath, options)` is the server's own request to the
 * API (requestJson) and `who(req)` the person signed in, or undefined, or a promise of
 * either; `credentials` the Secrets of the model keys the UI takes, `wait` how long a new project waits and
 * `alertsURL` the address tools send alerts to. Returns a handler that
 * answers a request under /ui/settings and returns true, or returns false for any other path.
 */
export function createSettings({
  request,
  who,
  log,
  send,
  sendStatus,
  isCrossSite,
  readBody,
  credentials = [],
  wait,
  alertsURL,
}) {
  const answer = (res, code, body) => send(res, code, `${JSON.stringify(body)}\n`, JSON_TYPE)
  /** A refusal of the API, with the step it was at, after which nothing was done; `done` names the crews changed before it. */
  const fail = (res, step, status, done) =>
    answer(res, status.code, {
      kind: 'Status',
      apiVersion: 'v1',
      status: 'Failure',
      ...status,
      details: { step, ...(done?.length ? { done } : {}) },
    })

  /** A write as the person. A patch that is a list is a JSON patch, any other a merge patch. */
  const write = (method, apiPath, body, as, { dryRun = false, accept, manager = FIELD_MANAGER } = {}) =>
    request(apiPath, {
      method,
      contentType: method === 'POST' ? 'application/json' : Array.isArray(body) ? JSON_PATCH : MERGE_PATCH,
      search: `?${new URLSearchParams({ fieldManager: manager, ...(dryRun ? { dryRun: 'All' } : {}) })}`,
      body,
      as,
      accept,
    })

  const agents = createAgentRoutes({
    ...{ request, write, answer, fail, log, credentials },
    ...{ notePrefix: SECRET_NOTE_PREFIX, metadataOnly: METADATA },
  })
  const newProjects = createProjectRoutes({ request, write, answer, fail, log, wait })
  const removal = createRemoval({ request, answer, fail, log })
  const { mayChange, mayAct } = newProjects
  const staying = createStaying({ request, fail })
  const onApp = { request, write, answer, fail, log, store, staying, mayChange, mayAct }
  const requests = createRequestRoutes(onApp)
  const releases = createReleaseRoutes(onApp)
  const alerts = createAlertRoutes({ request, write, fail, store, staying, url: alertsURL })

  /**
   * The projects whose settings the person may change, the question the policies ask, and those whose apps they
   * may act on: asked for each as them.
   */
  async function projects(res, as) {
    const listed = await request(`${API}/projects`)
    if (listed.status !== 200) return fail(res, 'read', statusOf(listed))
    const names = [...new Set((listed.body?.items ?? []).map((p) => p?.metadata?.namespace))].filter(
      (ns) => typeof ns === 'string' && NAME.test(ns),
    )
    const all = (ask) => Promise.all(names.map((namespace) => ask(as, namespace)))
    const [newProject, may, acts] = await Promise.all([newProjects.mayMake(as), all(mayChange), all(mayAct)])
    const where = (yes) => names.filter((_, i) => yes[i]).sort()
    answer(res, 200, { projects: where(may), acts: where(acts), newProject })
  }

  /** The entry as it is now, read as the UI; undefined once the refusal is sent. */
  async function current(res, type, namespace, name) {
    const got = await request(`${API}/namespaces/${namespace}/${type.plural}/${name}`)
    if (got.status === 200 && isObject(got.body?.spec)) return got.body.spec
    if (got.status === 404) throw new Refused(404, `There is no ${type.word} ${name} here any more`)
    fail(res, 'read', statusOf(got))
    return undefined
  }

  /**
   * Stores the credential and writes the entry that names it, in the order at the top of this file. The entry is
   * an object of `type`, or what `entry(credentialsSecretRef, options)` writes, `where` it is, `made` whether it is new and
   * `stored` what a refusal calls what was stored.
   */
  async function store(res, { namespace, name, as, what, plan, given, ...to }) {
    const values = read(given ?? {}, 'the token', plan.credential, plan.needs)
    const some = (plan.together ?? []).filter((key) => values[key] !== undefined)
    if (some.length && some.length < plan.together.length) throw invalid(`Give ${plan.together.join(' and ')} together`)
    const secret = secretName(plan.origin)
    // What is secret in it; an account's name may show in a message.
    const held = Object.keys(values)
      .filter((key) => key !== 'username' && key !== 'appId')
      .map((key) => values[key])
    const { where, made, entry: writeEntry } = to.entry ? to : ofType({ ...to, namespace, name, as, plan })
    const entry = (options) => writeEntry({ name: secret }, options)
    const steps = [
      ['check', () => entry({ dryRun: true })],
      [
        'note',
        () =>
          write(
            'PATCH',
            `${API}/namespaces/${namespace}/projects/${namespace}`,
            {
              metadata: { annotations: { [`${SECRET_NOTE_PREFIX}${secret.split('.')[0]}`]: secret } },
            },
            as,
          ),
      ],
      [
        'token',
        () =>
          write(
            'POST',
            `/api/v1/namespaces/${namespace}/secrets`,
            {
              apiVersion: 'v1',
              kind: 'Secret',
              metadata: { name: secret, namespace, labels: { 'factory.thopus.io/made-in': 'ui' } },
              type: 'Opaque',
              immutable: true,
              data: Object.fromEntries(
                Object.entries({ ...values, ...plan.beside }).map(([key, value]) => [
                  key,
                  Buffer.from(value, 'utf8').toString('base64'),
                ]),
              ),
            },
            as,
            { accept: METADATA },
          ),
      ],
      ['entry', () => entry()],
    ]
    for (const [step, run] of steps) {
      let got
      try {
        got = await run()
      } catch (err) {
        if (err instanceof Refused) {
          log(`Settings write refused: ${what} ${where}, at ${step}, as ${as.user}: ${err.code}`)
          if (step === 'entry')
            err.message += `. thopus removes ${to.stored ?? 'the key you typed'} after a day, as nothing uses it`
          throw err
        }
        // No answer: the write may have been made. The error is the connection's, and still checked for a value.
        const message = held.some((v) => err.message.includes(v)) ? 'no answer' : err.message
        log(`Settings write unanswered: ${what} ${where}, at ${step}, as ${as.user}: ${message}`)
        return fail(res, step, {
          code: 502,
          reason: 'BadGateway',
          message: `Cannot reach the Kubernetes API: ${message}`,
        })
      }
      if (got.status !== 200 && got.status !== 201) {
        const status = statusOf(got, held)
        log(`Settings write refused: ${what} ${where}, at ${step}, as ${as.user}: ${got.status} ${status.reason}`)
        return fail(res, step, status)
      }
    }
    log(`Settings write: ${what} ${where}, with Secret ${secret}, as ${as.user}`)
    answer(res, made ? 201 : 200, { name })
  }

  /** How store() writes an entry that is an object of its own: a new one with `make`, else by a merge patch. */
  function ofType({ type, namespace, name, as, plan, make }) {
    const entries = `${API}/namespaces/${namespace}/${type.plural}`
    return {
      where: `${type.kind} ${namespace}/${name}`,
      made: make,
      entry: (credentialsSecretRef, options) => {
        const spec = { ...plan.spec, credentialsSecretRef }
        if (!make) return write('PATCH', `${entries}/${name}`, { spec }, as, options)
        const metadata = { name, namespace }
        const made = { apiVersion: 'factory.thopus.io/v1beta1', kind: type.kind, metadata, spec }
        return write('POST', entries, made, as, options)
      },
    }
  }

  /** A change that needs no token. */
  async function patch(res, { type, namespace, name, as, what, spec, version }) {
    const got = await write(
      'PATCH',
      `${API}/namespaces/${namespace}/${type.plural}/${name}`,
      { ...(version ? { metadata: { resourceVersion: version } } : {}), spec },
      as,
    )
    if (got.status !== 200) {
      const status = statusOf(got)
      log(
        `Settings write refused: ${what} ${type.kind} ${namespace}/${name} as ${as.user}: ${got.status} ${status.reason}`,
      )
      return fail(res, 'entry', status)
    }
    log(`Settings write: ${what} ${type.kind} ${namespace}/${name} as ${as.user}`)
    answer(res, 200, { name })
  }

  async function connect(res, { type, namespace, as, body }) {
    const plan = type.connect(body, as)
    const name = plan.name ?? body.name
    if (typeof name !== 'string' || !NAME.test(name))
      throw invalid('The name is small letters, digits and -, at most 63, such as production')
    if (type.kind === 'Chat') {
      const got = await request(`${API}/namespaces/${namespace}/chats`)
      if (got.status !== 200) return fail(res, 'read', statusOf(got))
      if (got.body?.items?.length) throw new Refused(409, 'This project has a chat: a project has one')
    }
    await store(res, { type, namespace, name, as, what: 'connect', plan, given: body.credential, make: true })
  }

  /** The person's own entry among the chat's people; an empty id takes it out. Everyone else's stays as it is. */
  async function setMe(res, { type, namespace, name, as, body }) {
    const { id } = read(body, 'your entry', { id: (v) => v })
    const got = await request(`${API}/namespaces/${namespace}/chats/${name}`)
    if (got.status === 404) throw new Refused(404, 'There is no such chat here any more')
    if (got.status !== 200 || !isObject(got.body?.spec)) return fail(res, 'read', statusOf(got))
    const { spec, metadata } = got.body
    const slack = spec.host === 'slack'
    const people = (slack ? spec.slack?.people : spec.people) ?? []
    const others = people.filter((p) => p.user !== as.user)
    const me = id === undefined ? undefined : mine(spec.host, id, as)
    const key = slack ? 'slackID' : 'matrixID'
    if (me && others.some((p) => p[key] === me[key])) throw new Refused(409, 'Someone else is listed with that ID')
    const next = me ? [...others, me] : others
    // A list in a merge patch is replaced whole, so the version it was read at goes along.
    await patch(res, {
      type,
      namespace,
      name,
      as,
      what: me ? 'add themselves to' : 'leave',
      spec: slack ? { slack: { people: next } } : { people: next },
      version: metadata?.resourceVersion,
    })
  }

  async function act(req, res, url) {
    const parts = url.pathname.split('/').slice(3)
    const as = await who(req)
    if (req.method !== 'GET' && isCrossSite(req))
      return sendStatus(res, 403, 'Forbidden', 'Writes come only from the UI itself')
    if (!as)
      return sendStatus(res, 401, 'Unauthorized', 'Sign in first: settings are changed only as a person signed in')
    if (parts.length === 1 && !parts[0]) parts.pop()
    if (!parts.length && req.method === 'GET') return projects(res, as)
    const [namespace, plural, name, verb] = parts
    const type = Object.hasOwn(KINDS, plural ?? '') ? KINDS[plural] : undefined
    const removes = verb === 'remove' && removal.takes(plural)
    const other =
      agents.route(plural, name, verb) ??
      requests.route(plural, name, verb, token) ??
      releases.route(plural, name, verb, token) ??
      alerts.route(plural, name, verb, token) ??
      newProjects.route(parts)
    const run =
      !(type || other || removes) ||
      parts.length > 4 ||
      (parts.length && !NAME.test(namespace)) ||
      (name !== undefined && !NAME.test(name))
        ? undefined
        : removes
          ? { POST: 'remove' }
          : other
            ? { [other.method]: other.run }
            : name === undefined
              ? { POST: 'connect' }
              : verb === undefined
                ? type.change && { PATCH: 'change' }
                : verb === 'token' || (verb === 'address' && type.address)
                  ? { POST: verb }
                  : verb === 'me' && type.kind === 'Chat'
                    ? { POST: 'me' }
                    : undefined
    if (!run) return sendStatus(res, 404, 'NotFound', 'The UI sets nothing there')
    const does = Object.hasOwn(run, req.method) ? run[req.method] : undefined
    const allow = parts.length ? Object.keys(run)[0] : 'GET, POST'
    if (!does) return sendStatus(res, 405, 'MethodNotAllowed', `Only ${allow} is allowed here`, { allow })
    if ((req.headers['content-type'] ?? '').split(';')[0].trim().toLowerCase() !== 'application/json')
      return sendStatus(res, 415, 'UnsupportedMediaType', 'Expected Content-Type application/json')
    const text = await readBody(req, MAX_BODY)
    if (text === undefined) return sendStatus(res, 413, 'RequestEntityTooLarge', `At most ${MAX_BODY} bytes`)
    let body
    try {
      body = JSON.parse(text)
    } catch {
      body = undefined
    }
    if (!isObject(body)) throw new Refused(400, 'Send a JSON object')

    if (removes) return removal.remove(res, { kind: plural, namespace, name, as, body })
    if (other) return other.run(res, { namespace, name, as, body })
    const at = { type, namespace, name, as, body }
    if (does === 'connect') return connect(res, at)
    if (does === 'me') return setMe(res, at)
    const spec = await current(res, type, namespace, name)
    if (!spec) return
    if (type.kind === 'DeployTarget' && !placeOf(spec))
      throw new Refused(403, 'Whoever runs the cluster sets this environment, not the UI')
    if (does === 'change') {
      const next = type.change(body, spec)
      if (!Object.keys(next).length) throw invalid('Nothing to change')
      return patch(res, { ...at, what: 'change', spec: next })
    }
    if (does === 'address') {
      const { to, credential } = read(body, 'the new address', { to: (v) => v, credential: (v) => v }, ['to'])
      return store(res, { ...at, what: 'change the address of', plan: type.address(to, spec), given: credential })
    }
    const { seen, credential } = read(body, 'the new token', { seen: (v) => v, credential: (v) => v }, ['seen'])
    // Someone else changed the address since the page was read: the token was typed for the old one.
    if (!isDeepStrictEqual(seen, type.seen(spec)))
      throw new Refused(
        409,
        'The address changed while this form was open. Look at the new one, then type the token again',
      )
    return store(res, { ...at, what: 'replace the token of', plan: type.kept(spec), given: credential })
  }

  return (req, res, url) => {
    if (url.pathname !== '/ui/settings' && !url.pathname.startsWith('/ui/settings/')) return false
    act(req, res, url).catch((err) => {
      if (err instanceof Refused)
        return fail(res, 'form', { code: err.code, reason: REASONS[err.code], message: err.message })
      log(`Settings: ${err.message}`)
      if (!res.headersSent) sendStatus(res, 502, 'BadGateway', `Cannot reach the Kubernetes API: ${err.message}`)
      else res.destroy()
    })
    return true
  }
}
