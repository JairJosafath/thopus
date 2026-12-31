// The agents a person sets up in Settings and Account settings (#942;
// docs/plans/done/settings-in-the-ui.md, decisions 4 and 5; docs/design.md, Settings and Account
// settings). Served by settings.mjs, to a person signed in:
//
//   POST  /ui/settings/<project>/agents                 makes one that thopus runs
//   PATCH /ui/settings/<project>/agents/<name>          its name, tool, model, model service and limits
//   POST  /ui/settings/<project>/agents/<name>/release  back to the release's choice of these
//
//   POST  /ui/settings/<project>/outside-agents              registers one that acts for the person
//   PATCH /ui/settings/<project>/outside-agents/<name>       its account, jobs and lease
//   POST  /ui/settings/<project>/outside-agents/<name>/work  gives it work of a crew
//   POST  /ui/settings/<project>/outside-agents/<name>/stop  takes it off every crew of the project
//
//   POST  /ui/settings/<project>/own-ai               connects the person's own AI (#962)
//   POST  /ui/settings/<project>/own-ai/<name>/again  a new code for it, or its own account let in again
//   POST  /ui/settings/<project>/own-ai/<name>/end    stops it: anyone who may change agents here
//
// An image, environment variables and where an agent runs are no fields here, and the
// policy agents-keep-image-and-secrets refuses them too. An outside agent acts for a person,
// and which person is never the browser's to say: `delegateOf` is the one signed in, a body that
// carries it is refused, and the three requests for one that exists first read it
// and refuse it unless it acts for them. The policy external-agents-by-a-person holds the same
// for spec.external. No request here takes, holds or answers a token.
//
// A code does come through: the page makes it, the body of one request brings it, and it goes on into
// a Secret in the order of settings.mjs (a dry run, a note on the project, the Secret, the agent). It is in no
// answer, no address and no log line; an answer names the Secret, so that the page can tell its own code
// from one made since. A code that nothing uses opens nothing, and the operator removes its Secret.

import { randomBytes } from 'node:crypto'
import { invalid, isObject, matching, NAME, oneOf, read, Refused, statusOf } from './settings-read.mjs'

const API = '/apis/factory.thopus.io/v1beta1'

/** What the release sets of one of the chart's agents, its whole spec as JSON (#941). */
const RELEASE_SPEC = 'factory.thopus.io/release-spec'
/** Who a field went back to the release as, and the UI's own manager, whose fields an upgrade leaves. */
const RELEASE_MANAGER = 'thopus-release'
const UI_MANAGER = 'thopus-ui'
/** The factory's shared model key where nothing says another (config/policy/settings_agent_policy.yaml). */
const SHARED_KEY = 'claude-credentials'

/** The most routes a crew takes. */
const MAX_ROUTES = 20

const text = (max, message) => (value) => {
  const said = typeof value === 'string' ? value.trim() : ''
  if (!said || said.length > max) throw invalid(message)
  return said
}
const whole = (min, max, message) => (value) => {
  if (!Number.isInteger(value) || value < min || value > max) throw invalid(message)
  return value
}
/** null takes the field away. */
const clearable = (check) => (value, key) => (value === null ? null : check(value, key))

const displayName = text(100, 'The name to show has at most 100 characters')
const description = text(1000, 'What it is for has at most 1000 characters')
const harness = oneOf('claude-code', 'codex', 'opencode', 'gemini-cli')
const model = matching(
  /^[A-Za-z0-9][A-Za-z0-9._:/[\]-]*$/,
  100,
  'The model is its name as the tool takes it, such as claude-sonnet-5-5: letters, digits and . _ : / [ ] -',
)
const upstream = matching(
  /^[a-z0-9]([a-z0-9-]*[a-z0-9])?$/,
  63,
  'The model service is the short name it was installed under, such as local: small letters, digits and -',
)
const LIMITS = {
  maxRounds: whole(1, 10, 'The rounds are a whole number, 1 to 10'),
  timeoutMinutes: whole(5, 240, 'The minutes a run may take are a whole number, 5 to 240'),
  sessionTokenLimit: whole(20_000, 1_000_000, 'The tokens a session may hold are a whole number, 20000 to 1000000'),
}

/** What goes with the tool: each is right for one tool only. */
const WITH_TOOL = ['harness', 'model', 'upstream', 'approach']
/** The fields a person can take back to the release's choice: those the form has, and what goes with the tool. */
const TAKEN_BACK = [...WITH_TOOL, 'displayName', 'description', ...Object.keys(LIMITS)]

const JOBS = ['implementer', 'specWriter', 'triager']
/** What an outside agent may do: the jobs of a crew, and to plan apps. */
const ROLES = [...JOBS, 'planner']
const JOB_WORDS = { implementer: 'build', specWriter: 'write specs', triager: 'triage' }

const account = matching(
  /^[A-Za-z0-9][A-Za-z0-9._-]*$/,
  40,
  'The account is the agent’s login on the Git host, at most 40 characters',
)
const roles = (value) => {
  if (!Array.isArray(value) || !value.length || value.some((r) => !ROLES.includes(r)))
    throw invalid(`Choose what it may do: one or more of ${ROLES.join(', ')}`)
  return ROLES.filter((r) => value.includes(r))
}
const leaseMinutes = whole(10, 1440, 'The minutes a claim holds are a whole number, 10 to 1440')
const agentName = matching(NAME, 63, 'An agent’s name is small letters, digits and -')

/** A one-time code, as the page makes it. The message never says what came. */
const oneTimeCode = matching(/^[A-Za-z0-9_-]{32,}$/, 128, 'The code is 32 to 128 letters, digits, - and _')
/** What the page showed of a connection when the person asked for the next step. */
const SEEN = ['uid', 'account', 'code', 'stopped']
const connectionOf = ({ metadata, spec: { external = {} } }) => ({
  uid: metadata.uid,
  account: external.account,
  code: external.codeSecretRef?.name ?? null,
  stopped: external.stopped === true,
})
/** How often the last write is made again when only the operator's status came in between. */
const TRIES = 3

const harnessOf = (spec) => spec.harness ?? 'claude-code'
const isOutside = (agent) => agent.spec.harness === 'external'

/** What the release sets of an agent, or undefined for one it doesn't make. */
function releaseOf(agent) {
  try {
    const spec = JSON.parse(agent.metadata?.annotations?.[RELEASE_SPEC])
    return isObject(spec) ? spec : undefined
  } catch {
    return undefined
  }
}

/** The jobs a crew gives an agent: its own three, and the labels whose issues go to it. */
export function jobsIn(crew, name) {
  const { spec } = crew
  return {
    spots: JOBS.filter((job) => spec[job]?.name === name),
    labels: (spec.routes ?? []).filter((r) => r.implementer?.name === name).map((r) => r.label),
  }
}

/** The managedFields without the UI's hold on `fields` of the spec; an entry left without a field goes. */
function released(managedFields, fields) {
  return (managedFields ?? []).flatMap((entry) => {
    if (entry.manager !== UI_MANAGER || entry.subresource || !isObject(entry.fieldsV1?.['f:spec'])) return [entry]
    const { 'f:spec': spec, ...others } = entry.fieldsV1
    const left = Object.fromEntries(Object.entries(spec).filter(([key]) => !fields.includes(key.slice(2))))
    const fieldsV1 = { ...others, ...(Object.keys(left).some((k) => k !== '.') ? { 'f:spec': left } : {}) }
    return Object.keys(fieldsV1).length ? [{ ...entry, fieldsV1 }] : []
  })
}

/**
 * The routes of agents. `request` reads as the UI, `write` writes as the person, `answer` and
 * `fail` answer as settings.mjs does; `credentials` are the Secrets of the model keys the UI takes,
 * `notePrefix` starts the note on a project that names a Secret the UI stores, and `metadataOnly` asks for an answer without it.
 */
export function createAgentRoutes({ request, write, answer, fail, log, credentials, notePrefix, metadataOnly }) {
  const at = (namespace, plural, name) => `${API}/namespaces/${namespace}/${plural}${name ? `/${name}` : ''}`

  /** An object as it is now, or a list's items, read as the UI; a refusal is thrown with its step. */
  async function get(namespace, plural, name, word) {
    const got = await request(at(namespace, plural, name))
    if (got.status === 404 && name) throw new Refused(404, `There is no ${word} ${name} here any more`)
    if (got.status !== 200) throw new Stopped('read', statusOf(got))
    return name ? got.body : (got.body?.items ?? [])
  }

  async function agentOf(namespace, name, outside, as) {
    const agent = await get(namespace, 'agents', name, 'agent')
    if (!outside) {
      if (isOutside(agent))
        throw new Refused(403, 'This agent works outside thopus: who it acts for changes it, in Account settings')
      return agent
    }
    if (!isOutside(agent) || agent.spec.external?.delegateOf !== as.user)
      throw new Refused(403, `${name} doesn’t act for you, so it isn’t yours to change`)
    return agent
  }

  /** The form was filled in for one version of the agent: what changed since would be written over unseen. */
  function unchanged(agent, version) {
    if (agent.metadata?.resourceVersion !== version)
      throw new Refused(
        409,
        'The agent changed while this form was open. Cancel, and open it again to see it as it is now',
      )
  }

  /** One write, its refusal thrown with the step, and a log line that holds names alone; `held` is in neither. */
  async function send(what, step, method, path, body, as, { held = [], ...options } = {}) {
    const got = await write(method, path, body, as, options)
    const where = path.slice(path.indexOf('/namespaces/') + 1)
    if (got.status !== 200 && got.status !== 201) {
      const status = statusOf(got, held)
      log(`Settings write refused: ${what} ${where} as ${as.user}: ${got.status} ${status.reason}`)
      throw new Stopped(step, status)
    }
    if (!options.dryRun) log(`Settings write: ${what} ${where} as ${as.user}`)
  }

  async function make(res, namespace, name, spec, as) {
    if (typeof name !== 'string' || !NAME.test(name))
      throw invalid('The name is small letters, digits and -, at most 63, such as fast-builder')
    await send(
      `make agent ${name} in`,
      'check',
      'POST',
      at(namespace, 'agents'),
      { apiVersion: 'factory.thopus.io/v1beta1', kind: 'Agent', metadata: { name, namespace }, spec },
      as,
    )
    answer(res, 201, { name })
  }

  /** The Secret of the factory's shared model key: the one the release's own agents name. */
  async function sharedKey(namespace) {
    const agents = await get(namespace, 'agents')
    const named = agents.map((a) => releaseOf(a)?.credentialsSecretRef?.name).find((n) => typeof n === 'string' && n)
    return named ?? credentials[0] ?? SHARED_KEY
  }

  const needsModel = (tool, name) => {
    if (tool === 'opencode' && !name) throw invalid('OpenCode has no model of its own: name one')
  }

  async function add(res, { namespace, as, body }) {
    const { name, ...spec } = read(
      body,
      'an agent',
      { name: String, displayName, description, harness, model, upstream, ...LIMITS },
      ['name', 'harness'],
    )
    needsModel(spec.harness, spec.model)
    await make(res, namespace, name, { ...spec, credentialsSecretRef: { name: await sharedKey(namespace) } }, as)
  }

  async function change(res, { namespace, name, as, body }) {
    const { version, ...given } = read(
      body,
      'an agent',
      {
        version: String,
        displayName: clearable(displayName),
        description: clearable(description),
        harness,
        model: clearable(model),
        upstream: clearable(upstream),
        ...Object.fromEntries(Object.entries(LIMITS).map(([key, check]) => [key, clearable(check)])),
      },
      ['version'],
    )
    const agent = await agentOf(namespace, name, false, as)
    unchanged(agent, version)
    const { spec } = agent
    const tool = given.harness ?? harnessOf(spec)
    const moves = tool !== harnessOf(spec)
    if (spec.harness === 'stand-in' && (moves || given.model || given.upstream))
      throw new Refused(403, 'This agent is scripted and has no model. Add another agent instead')
    const next = {}
    for (const [key, value] of Object.entries(given))
      if (key !== 'harness' && value !== (spec[key] ?? null)) next[key] = value
    if (moves) {
      // The old tool's model, service and way of working mean nothing to the new one.
      Object.assign(next, { harness: tool, model: given.model ?? null, upstream: given.upstream ?? null })
      if (spec.approach === 'lean' && tool !== 'claude-code') next.approach = 'default'
    }
    needsModel(tool, 'model' in next ? next.model : spec.model)
    // A cleared field is nobody's choice, so the next upgrade would set it again.
    const release = releaseOf(agent)
    const own = release && tool !== harnessOf(release) ? WITH_TOOL : []
    const cleared = Object.keys(next).find((k) => next[k] === null && release?.[k] !== undefined && !own.includes(k))
    if (cleared)
      throw invalid(
        'The release sets what you emptied, and would set it again. Choose a value, or go back to its choice',
      )
    if (!Object.keys(next).length) throw invalid('Nothing to change')
    await send('change', 'entry', 'PATCH', at(namespace, 'agents', name), locked(version, next), as)
    answer(res, 200, { name })
  }

  const locked = (version, spec) => ({ metadata: { resourceVersion: version }, spec })

  async function back(res, { namespace, name, as, body }) {
    const { version, fields } = read(
      body,
      'what goes back',
      {
        version: String,
        fields: (value) => {
          if (!Array.isArray(value) || !value.length || value.some((f) => !TAKEN_BACK.includes(f)))
            throw invalid(`What goes back is one or more of ${TAKEN_BACK.join(', ')}`)
          return value
        },
      },
      ['version', 'fields'],
    )
    const agent = await agentOf(namespace, name, false, as)
    unchanged(agent, version)
    const release = releaseOf(agent)
    if (!release) throw new Refused(409, 'The release didn’t make this agent, so it has no choice to go back to')
    // While the UI holds one of these, an upgrade leaves all of them as they are (hack/seed/catalog.sh).
    const together = fields.some((f) => WITH_TOOL.includes(f)) ? WITH_TOOL : []
    const all = [...new Set([...fields, ...together])]
    const { resourceVersion, managedFields } = agent.metadata
    await send(
      'take back to the release',
      'entry',
      'PATCH',
      at(namespace, 'agents', name),
      {
        metadata: { resourceVersion, ...(managedFields ? { managedFields: released(managedFields, all) } : {}) },
        spec: Object.fromEntries(all.map((f) => [f, release[f] ?? null])),
      },
      as,
      { manager: RELEASE_MANAGER },
    )
    answer(res, 200, { name })
  }

  async function register(res, { namespace, as, body }) {
    const { name, displayName, ...external } = read(
      body,
      'an agent of yours',
      {
        name: String,
        displayName: text(100, 'The name to show has at most 100 characters'),
        account,
        roles,
        leaseMinutes,
      },
      ['name', 'account', 'roles'],
    )
    await make(
      res,
      namespace,
      name,
      { ...(displayName ? { displayName } : {}), harness: 'external', external: { ...external, delegateOf: as.user } },
      as,
    )
  }

  async function changeOutside(res, { namespace, name, as, body }) {
    const { version, ...external } = read(
      body,
      'an agent of yours',
      { version: String, account, roles, leaseMinutes },
      ['version'],
    )
    const agent = await agentOf(namespace, name, true, as)
    unchanged(agent, version)
    if (!Object.keys(external).length) throw invalid('Nothing to change')
    const { codeSecretRef, roles: had = [], account: is } = agent.spec.external
    if (codeSecretRef && external.account && external.account !== is)
      throw new Refused(409, 'thopus made its account for a code, so another account takes a new code')
    if (external.roles && had.includes('planner') && !external.roles.includes('planner')) {
      const apps = await get(namespace, 'problems')
      const plans = apps.find((app) => app.spec.agents?.planner?.name === name)
      if (plans)
        throw new Refused(
          409,
          `It plans the app ${plans.metadata.name}. Let another agent plan that first, then change what it may do`,
        )
    }
    if (external.roles) {
      // A crew that gives it a job it no longer takes would stop.
      const crews = await get(namespace, 'crews')
      for (const crew of crews) {
        const { spots, labels } = jobsIn(crew, name)
        const lost = [...spots, ...(labels.length ? ['implementer'] : [])].find((job) => !external.roles.includes(job))
        if (lost)
          throw new Refused(
            409,
            `The crew ${crew.metadata.name} has it ${JOB_WORDS[lost]}. Stop its work first, then change what it may do`,
          )
      }
    }
    await send('change', 'entry', 'PATCH', at(namespace, 'agents', name), locked(version, { external }), as)
    answer(res, 200, { name })
  }

  async function giveWork(res, { namespace, name, as, body }) {
    const { crew, job, label, replaces } = read(
      body,
      'the work',
      {
        crew: agentName,
        job: oneOf(...JOBS),
        label: text(100, 'The label has at most 100 characters'),
        replaces: agentName,
      },
      ['crew', 'job'],
    )
    const agent = await agentOf(namespace, name, true, as)
    if (!agent.spec.external.roles?.includes(job))
      throw invalid(`${name} may not ${JOB_WORDS[job]}: change what it may do first`)
    const found = await get(namespace, 'crews', crew, 'crew')
    const spec = {}
    if (job === 'implementer') {
      if (!label) throw invalid('Say which label’s issues it builds')
      const routes = found.spec.routes ?? []
      const has = routes.find((r) => r.label === label)
      if (has?.implementer?.name === name) throw new Refused(409, `It has the issues labelled ${label} already`)
      if (has?.implementer)
        throw new Refused(409, `Issues labelled ${label} go to ${has.implementer.name}. Choose another label`)
      if (!has && routes.length >= MAX_ROUTES)
        throw invalid(`A crew sends at most ${MAX_ROUTES} labels to agents of their own`)
      spec.routes = has
        ? routes.map((r) => (r === has ? { ...r, implementer: { name } } : r))
        : [...routes, { label, implementer: { name } }]
    } else {
      const now = found.spec[job]?.name
      if (now === name) throw new Refused(409, 'It has that job already')
      if (now !== replaces)
        throw new Refused(409, now ? `${now} has that job now. Look again, then choose` : 'Nobody has that job now')
      spec[job] = { name }
    }
    // A list in a merge patch is replaced whole, so the version it was read at goes along.
    const path = at(namespace, 'crews', crew)
    await send('give work of', 'crew', 'PATCH', path, locked(found.metadata.resourceVersion, spec), as)
    answer(res, 200, { name })
  }

  /** What takes the agent off a crew, or undefined where the crew doesn't name it. */
  function without(crew, name, instead) {
    const { spots, labels } = jobsIn(crew, name)
    if (!spots.length && !labels.length) return undefined
    const spec = {}
    for (const job of spots) {
      if (!instead[job] && (job === 'implementer' || (job === 'specWriter' && crew.spec.specApproval)))
        throw invalid(`The crew ${crew.metadata.name} needs someone to ${JOB_WORDS[job]}: choose who does it instead`)
      spec[job] = instead[job] ? { name: instead[job] } : null
    }
    if (labels.length)
      spec.routes = crew.spec.routes.flatMap((route) => {
        if (route.implementer?.name !== name) return [route]
        const rest = Object.fromEntries(Object.entries(route).filter(([key]) => key !== 'implementer'))
        return rest.reviewer || rest.verifier ? [rest] : []
      })
    return spec
  }

  async function stop(res, { namespace, name, as, body }) {
    const { instead = {} } = read(body, 'the stop', {
      instead: (value) => read(value, 'who does it instead', Object.fromEntries(JOBS.map((job) => [job, agentName]))),
    })
    await agentOf(namespace, name, true, as)
    for (const other of new Set(Object.values(instead)))
      if (isOutside(await get(namespace, 'agents', other, 'agent')))
        throw invalid(`${other} works outside thopus: choose an agent that thopus runs`)
    const crews = await get(namespace, 'crews')
    const writes = crews.flatMap((crew) => {
      const spec = without(crew, name, instead)
      const { name: called, resourceVersion } = crew.metadata
      return spec ? [{ called, path: at(namespace, 'crews', called), body: locked(resourceVersion, spec) }] : []
    })
    // What would be refused is refused before the first crew changes.
    for (const { path, body } of writes) await send('stop work of', 'crew', 'PATCH', path, body, as, { dryRun: true })
    const done = []
    for (const { called, path, body } of writes) {
      try {
        await send('stop work of', 'crew', 'PATCH', path, body, as)
      } catch (err) {
        const status =
          err instanceof Stopped
            ? err.status
            : { code: 502, reason: 'BadGateway', message: 'The cluster didn’t answer' }
        if (!(err instanceof Stopped)) log(`Settings write unanswered: stop work of ${called}: ${err.message}`)
        throw new Stopped('crew', status, done)
      }
      done.push(called)
    }
    answer(res, 200, { name, crews: done })
  }

  /**
   * Stores the code and makes the write that names its Secret: `entry(ref, last)` makes that write, `last` false for
   * the dry run before anything is stored. Whatever stops it, the code is in no answer and no log line.
   */
  async function withCode(code, what, namespace, as, entry) {
    const secret = `ui-${randomBytes(10).toString('hex')}`
    const held = [code]
    const steps = [
      ['check', () => entry(secret, false)],
      [
        'note',
        () =>
          send(
            what,
            'note',
            'PATCH',
            at(namespace, 'projects', namespace),
            { metadata: { annotations: { [`${notePrefix}${secret}`]: secret } } },
            as,
          ),
      ],
      [
        'token',
        () =>
          send(
            what,
            'token',
            'POST',
            `/api/v1/namespaces/${namespace}/secrets`,
            {
              apiVersion: 'v1',
              kind: 'Secret',
              metadata: { name: secret, namespace, labels: { 'factory.thopus.io/made-in': 'ui' } },
              type: 'Opaque',
              immutable: true,
              data: { code: Buffer.from(code, 'utf8').toString('base64') },
            },
            as,
            { accept: metadataOnly, held },
          ),
      ],
      ['entry', () => entry(secret, true)],
    ]
    for (const [step, run] of steps) await answered(step, what, held, run)
    return secret
  }

  /** `run`, with a request that got no answer thrown as a refusal at `step`: the write may have been made. */
  async function answered(step, what, held, run) {
    try {
      return await run()
    } catch (err) {
      if (err instanceof Stopped || err instanceof Refused) throw err
      const why = held.some((v) => err.message.includes(v)) ? 'no answer' : err.message
      log(`Settings write unanswered: ${what}, at ${step}: ${why}`)
      throw new Stopped(step, { code: 502, reason: 'BadGateway', message: `Cannot reach the Kubernetes API: ${why}` })
    }
  }

  /** Connects the person's own AI: with a code, thopus makes its account; without one the account is theirs. */
  async function connect(res, { namespace, as, body }) {
    const {
      name,
      displayName: shown,
      code,
      ...external
    } = read(body, 'your AI', { name: agentName, displayName, account, roles, code: oneTimeCode }, [
      'name',
      'account',
      'roles',
    ])
    const agent = (secret) => ({
      apiVersion: 'factory.thopus.io/v1beta1',
      kind: 'Agent',
      metadata: { name, namespace },
      spec: {
        ...(shown ? { displayName: shown } : {}),
        harness: 'external',
        external: { ...external, delegateOf: as.user, ...(secret ? { codeSecretRef: { name: secret } } : {}) },
      },
    })
    const what = `connect AI ${name} in`
    const entry = (secret, last) =>
      send(what, last ? 'entry' : 'check', 'POST', at(namespace, 'agents'), agent(secret), as, { dryRun: !last })
    let secret
    if (code) secret = await withCode(code, what, namespace, as, entry)
    // One write: refused, it left nothing behind.
    else await answered('entry', what, [], () => send(what, 'check', 'POST', at(namespace, 'agents'), agent(), as))
    answer(res, 201, { name, ...(secret ? { codeSecret: secret } : {}) })
  }

  /** Connects it again: with a new code, or without one where the account is the person's own. */
  async function again(res, { namespace, name, as, body }) {
    const {
      seen,
      code,
      account: other,
    } = read(
      body,
      'the new connection',
      {
        seen: (value) => read(value, 'what you saw', Object.fromEntries(SEEN.map((k) => [k, (v) => v]))),
        code: oneTimeCode,
        account,
      },
      ['seen'],
    )
    const what = `connect AI ${name} again in`
    const entry = async (secret, last) => {
      for (let tries = 1; ; tries++) {
        const agent = await agentOf(namespace, name, true, as)
        const now = connectionOf(agent)
        // Two tabs, or a Stop by somebody else: what the person didn't see isn't written over.
        if (SEEN.some((k) => now[k] !== seen[k]))
          throw new Refused(
            409,
            'Its connection changed since this page showed it, here or on another page. Look at it as it is now, then try again',
          )
        const external = {
          codeSecretRef: secret ? { name: secret } : null,
          ...(now.stopped ? { stopped: null } : {}),
          ...(other ? { account: other } : {}),
        }
        try {
          const version = agent.metadata.resourceVersion
          const step = last ? 'entry' : 'check'
          return await send(what, step, 'PATCH', at(namespace, 'agents', name), locked(version, { external }), as, {
            dryRun: !last,
          })
        } catch (err) {
          // The operator writes the status every few seconds: read again, and compare again.
          if (!(err instanceof Stopped && err.status.code === 409) || tries >= TRIES) throw err
        }
      }
    }
    let secret
    if (code) secret = await withCode(code, what, namespace, as, entry)
    else await answered('entry', what, [], () => entry(undefined, true))
    answer(res, 200, { name, ...(secret ? { codeSecret: secret } : {}) })
  }

  /** Stops an outside agent, whoever it acts for: it only takes access away, so nothing that changed meanwhile stands in its way. */
  async function end(res, { namespace, name, as, body }) {
    read(body, 'the stop', {})
    const agent = await get(namespace, 'agents', name, 'agent')
    if (!isOutside(agent)) throw new Refused(403, 'This agent runs in thopus, so there is no connection to stop')
    if (!agent.spec.external?.stopped)
      await answered('entry', `stop AI ${name}`, [], () =>
        send('stop AI', 'entry', 'PATCH', at(namespace, 'agents', name), { spec: { external: { stopped: true } } }, as),
      )
    answer(res, 200, { name })
  }

  const ROUTES = {
    'own-ai': { new: ['POST', connect], again: ['POST', again], end: ['POST', end] },
    agents: { new: ['POST', add], one: ['PATCH', change], release: ['POST', back] },
    'outside-agents': {
      new: ['POST', register],
      one: ['PATCH', changeOutside],
      work: ['POST', giveWork],
      stop: ['POST', stop],
    },
  }

  return {
    /** The one method and handler of a path under <project>, or undefined. */
    route(kind, name, verb) {
      const routes = Object.hasOwn(ROUTES, kind ?? '') ? ROUTES[kind] : undefined
      const key = name === undefined ? 'new' : (verb ?? 'one')
      if (!routes || !Object.hasOwn(routes, key) || ((verb === 'new' || verb === 'one') && name !== undefined))
        return undefined
      const [method, handle] = routes[key]
      return {
        method,
        run: (res, asked) =>
          handle(res, asked).catch((err) => {
            if (!(err instanceof Stopped)) throw err
            fail(res, err.step, err.status, err.done)
          }),
      }
    },
  }
}

/** The API's refusal, the step it was at, and the crews that were changed before it. */
class Stopped extends Error {
  constructor(step, status, done) {
    super(status.message)
    this.step = step
    this.status = status
    this.done = done
  }
}
