// Linear and Jira as a source of an app's requests (#994; docs/plans/done/everyday-settings-in-the-ui.md, step 10;
// docs/design.md, Settings and Account settings). Served by settings.mjs, to a person signed in, made as them:
//
//   POST /ui/settings/<project>/apps/<app>/requests       connects a team or a project: { uid, linear | jira, credential }
//   POST /ui/settings/<project>/apps/<app>/requests-key   a new key for one: { uid, name, seen, credential }
//   POST /ui/settings/<project>/apps/<app>/requests-mode  what happens with its requests: { uid, name, seen, was, mode }
//   POST /ui/settings/<project>/apps/<app>/requests-stop  takes one away: { uid, name, seen }
//
// `uid` is the app the page showed, `name` the source's own and `seen` the team or project it reads: one that
// somebody changed since is refused. Each takes two rights, to change the project's settings and to act on its apps.
//
// The key is stored as every token of Settings is: the steps, their order and what is never said are at the top of
// settings.mjs. The operator sends it to the tracker's own address and nowhere else, so each kind has one
// origin here and its Secret is named for it.
//
// Whether an item was accepted or declined, and the states a Jira project closes with, are not this module's: a
// write changes one field of one source and leaves the rest as it is stored. The CRD judges the whole.

import { isDeepStrictEqual } from 'node:util'
import { invalid, isObject, matching, oneOf, read, Refused, statusOf } from './settings-read.mjs'
import { REMOVING } from './settings-remove-project.mjs'
import { text } from './settings-remove.mjs'

const API = '/apis/factory.thopus.io/v1beta1'
const SOURCES = '/spec/requestSources'
const GENERATION = '/metadata/generation'

/** The most sources an app has: the CRD's cap. */
const MOST = 10
/** How often a write of somebody else's in between is tried past. */
const TRIES = 5

const label = (pattern, message) => matching(pattern, 100, message)

/** A Jira site: https and a host, as people copy it from the address bar, without what comes after. */
function site(value) {
  const given = typeof value === 'string' ? value.trim() : ''
  let url
  try {
    url = new URL(/^[a-z]+:\/\//i.test(given) ? given : `https://${given}`)
  } catch {
    url = undefined
  }
  if (
    given.length > 2048 ||
    url?.protocol !== 'https:' ||
    url.username ||
    url.password ||
    url.origin.length > 253 ||
    !/^[a-z0-9]([a-z0-9.-]*[a-z0-9])?$/.test(url.hostname)
  )
    throw invalid('The site is its address, such as https://your-site.atlassian.net')
  return url.origin
}

/** An address of an account, which is sent with the token and shows in no answer either. */
const email = (value) => {
  const given = typeof value === 'string' ? value.trim() : ''
  if (!/^[^\s@:]+@[^\s@:]+$/.test(given) || given.length > 254)
    throw invalid('The e-mail address is the one the account signs in with')
  return given
}

/**
 * The trackers: what says which items are read, the fields of the key, and the origin the operator sends it to
 * (internal/adapters/linear and jira). `called` is what a person calls the place, `same` whether two are one place.
 */
const TRACKERS = {
  linear: {
    fields: {
      team: matching(/^[A-Za-z0-9_]+$/, 100, 'The team is its short name, such as ENG in ENG-412'),
      label: label(/^\S(.*\S)?$/, 'The label is its name in Linear, at most 100 characters'),
    },
    credential: (token) => ({ token }),
    needs: ['token'],
    origin: 'https.443.api.linear.app',
    key: (at) => at.team,
    called: (at) => `the Linear team ${at.team}`,
    same: (a, b) => alike(a.team, b.team),
  },
  jira: {
    fields: {
      site,
      cloudID: matching(
        /^[A-Za-z0-9][A-Za-z0-9-]*$/,
        64,
        'The cloud ID is letters, digits and -, as the page of your site shows it',
      ),
      project: matching(/^[A-Za-z][A-Za-z0-9_]*$/, 100, 'The project is its short name, such as SHOP in SHOP-7'),
      label: label(/^\S+$/, 'A label in Jira has no spaces, and at most 100 characters'),
    },
    credential: (token) => ({ email, token }),
    needs: ['email', 'token'],
    origin: 'https.443.api.atlassian.com',
    key: (at) => at.project,
    called: (at) => `the Jira project ${at.project}`,
    same: (a, b) => (alike(a.site, b.site) || alike(a.cloudID, b.cloudID)) && alike(a.project, b.project),
  },
}

const alike = (a, b) => String(a).toLowerCase() === String(b).toLowerCase()

/** A source's tracker: the one member it has. */
const trackerOf = (source) => Object.keys(TRACKERS).find((kind) => isObject(source?.[kind]))

/** Where a source reads, as the page shows it: the tracker and its fields, without what only a file sets. */
function placeOf(source) {
  const kind = trackerOf(source)
  if (!kind) return undefined
  const { [kind]: at } = source
  return { [kind]: Object.fromEntries(Object.keys(TRACKERS[kind].fields).map((key) => [key, at[key]])) }
}

const called = (source) => {
  const kind = trackerOf(source)
  return kind ? TRACKERS[kind].called(source[kind]) : 'this source'
}

/** One member, linear or jira, with all its fields. */
function readPlace(body) {
  const kinds = Object.keys(TRACKERS).filter((kind) => body[kind] !== undefined)
  if (kinds.length !== 1) throw new Refused(400, 'Say where requests come from as one of linear, jira')
  const [kind] = kinds
  const { fields } = TRACKERS[kind]
  return { kind, at: read(body[kind], 'where requests come from', fields, Object.keys(fields)) }
}

/**
 * A name for a new source, which every request from it carries: the tracker and the team or project, such as
 * linear-eng. The tracker is in it, so that ENG-4 of Linear is never taken for ENG-4 of Jira.
 */
function nameFor(kind, at, sources) {
  const short = TRACKERS[kind].key(at).toLowerCase().replaceAll('_', '-')
  const base = `${kind}-${short}`.slice(0, 60).replace(/-+$/, '')
  const free = (name) => !sources.some((s) => s.name === name)
  if (free(base)) return base
  for (let n = 2; ; n++) if (free(`${base}-${n}`)) return `${base}-${n}`
}

const anything = (value) => value
const TARGET = { uid: text, name: text, seen: anything }

/**
 * The routes. `request` reads as the UI and `write` writes as the person; `store` stores a key and has the entry
 * written, as settings.mjs does for every token; `mayChange` and `mayAct` ask for the two rights.
 */
export function createRequestRoutes({ request, write, answer, fail, log, store, mayChange, mayAct }) {
  async function bothRights(as, namespace) {
    const [settings, apps] = await Promise.all([mayChange(as, namespace), mayAct(as, namespace)])
    if (settings && apps) return
    const why = settings
      ? 'You may change the settings of this project, but not act on its apps'
      : apps
        ? 'You may act on the apps of this project, but not change its settings'
        : 'You may neither change the settings of this project nor act on its apps'
    throw new Refused(
      403,
      `${why}. Where requests come from takes both, so nothing was saved. Whoever installed thopus gives that right`,
    )
  }

  /** The app as it is now, the one the page showed; undefined once the refusal is sent. */
  async function current(res, { namespace, name, uid }) {
    const got = await request(`${API}/namespaces/${namespace}/problems/${name}`)
    if (got.status === 404) throw new Refused(404, `There is no app ${name} here any more`)
    if (got.status !== 200 || !isObject(got.body?.spec) || !Number.isInteger(got.body.metadata?.generation)) {
      fail(res, 'read', statusOf(got))
      return undefined
    }
    const { metadata, spec } = got.body
    if (metadata.uid !== uid) throw new Refused(409, `${name} is another app by now, so nothing was saved`)
    if (metadata.deletionTimestamp) throw new Refused(409, `${name} is being removed, so nothing was saved`)
    if (!spec.idea) throw new Refused(409, 'Nobody plans this app, so it takes no requests')
    return got.body
  }

  /** Refuses in a project that is being removed: the removal takes all of it, and a new key would only stay behind. */
  async function staying(res, namespace) {
    const got = await request(`${API}/namespaces/${namespace}/projects/${namespace}`)
    if (got.status !== 200) {
      fail(res, 'read', statusOf(got))
      return false
    }
    const { deletionTimestamp, annotations } = got.body?.metadata ?? {}
    if (deletionTimestamp || annotations?.[REMOVING])
      throw new Refused(409, `${namespace} is being removed, so nothing was saved`)
    return true
  }

  /**
   * Writes what `change` makes of the app's sources: the operations of a JSON patch, or a refusal thrown. Tests of
   * the app's uid and generation go with it, so nothing lands in between unseen; when something did, `change`
   * looks again. No test of a source itself is sent: the cluster never finds a text with & in it equal.
   */
  async function patch(app, change, as, { dryRun } = {}) {
    const path = `${API}/namespaces/${app.metadata.namespace}/problems/${app.metadata.name}`
    for (let [now, left] = [app, TRIES]; ; left--) {
      const { uid, generation } = now.metadata
      const body = [
        { op: 'test', path: '/metadata/uid', value: uid },
        { op: 'test', path: GENERATION, value: generation },
        ...change(now.spec.requestSources ?? []),
      ]
      const got = await write('PATCH', path, body, as, { dryRun })
      if (got.status !== 422 || left <= 1) return got
      // A failed test and values the cluster refuses have the same answer: the generation tells them apart.
      const again = await request(path)
      if (again.status === 404) throw new Refused(404, `There is no app ${app.metadata.name} here any more`)
      if (again.status !== 200 || !isObject(again.body?.spec)) return again
      if (again.body.metadata.uid !== uid) throw new Refused(409, `${app.metadata.name} is another app by now`)
      if (again.body.metadata.generation === generation) return got
      now = again.body
    }
  }

  /** The operations that add a source: a second one for the same team or project is refused in words. */
  const adds = (source) => (sources) => {
    const kind = trackerOf(source)
    const twin = sources.find((s) => isObject(s[kind]) && TRACKERS[kind].same(s[kind], source[kind]))
    if (twin)
      throw new Refused(
        409,
        `This app takes requests from ${called(twin)} already, and from each only once. Change that one instead`,
      )
    if (sources.length >= MOST)
      throw new Refused(409, `An app takes requests from at most ${MOST} places. Disconnect one first`)
    if (sources.some((s) => s.name === source.name))
      throw new Refused(409, 'Somebody connected another one at the same time. Try again')
    return sources.length
      ? [{ op: 'add', path: `${SOURCES}/-`, value: source }]
      : [{ op: 'add', path: SOURCES, value: [source] }]
  }

  /** The operations on the source the page showed, by what `change` says of it and its path. */
  const onSource = (name, seen, change) => (sources) => {
    const i = sources.findIndex((s) => s.name === name)
    if (i < 0) throw new Refused(409, 'Somebody disconnected it while this was open, so there is nothing to change')
    if (!isDeepStrictEqual(placeOf(sources[i]), seen))
      throw new Refused(
        409,
        'Somebody changed where it reads while this was open, so nothing was saved. Cancel, and look at it as it is now',
      )
    return change(sources[i], `${SOURCES}/${i}`, sources)
  }

  /** The credential a tracker's key is: its fields, and the only origin it is for. */
  const keyOf = (kind, token) => ({
    credential: TRACKERS[kind].credential(token),
    needs: TRACKERS[kind].needs,
    origin: TRACKERS[kind].origin,
  })

  async function connect(res, { namespace, name, as, body }, token) {
    const kinds = Object.fromEntries(Object.keys(TRACKERS).map((kind) => [kind, anything]))
    const given = read(body, 'a source of requests', { uid: text, credential: anything, ...kinds }, ['uid'])
    const { kind, at } = readPlace(given)
    const app = await current(res, { namespace, name, uid: given.uid })
    if (!app || !(await staying(res, namespace))) return
    const source = { name: nameFor(kind, at, app.spec.requestSources ?? []), [kind]: at, mode: 'Ask' }
    await store(res, {
      where: `Problem ${namespace}/${name}`,
      namespace,
      name,
      as,
      what: `connect ${kind} to`,
      plan: keyOf(kind, token),
      given: given.credential,
      made: true,
      entry: (credentialsSecretRef, options) => patch(app, adds({ ...source, credentialsSecretRef }), as, options),
    })
  }

  async function replaceKey(res, { namespace, name, as, body }, token) {
    const given = read(body, 'the new key', { ...TARGET, credential: anything }, ['uid', 'name', 'seen'])
    const app = await current(res, { namespace, name, uid: given.uid })
    if (!app || !(await staying(res, namespace))) return
    const sets = (credentialsSecretRef) =>
      onSource(given.name, given.seen, (_, path) => [
        { op: 'replace', path: `${path}/credentialsSecretRef`, value: credentialsSecretRef },
      ])
    // Refused before the key is looked at where the source is another by now: the key was typed for the old one.
    sets({})(app.spec.requestSources ?? [])
    const kind = trackerOf(given.seen)
    await store(res, {
      where: `Problem ${namespace}/${name}`,
      namespace,
      name,
      as,
      what: `replace the ${kind} key of`,
      plan: keyOf(kind, token),
      given: given.credential,
      entry: (credentialsSecretRef, options) => patch(app, sets(credentialsSecretRef), as, options),
    })
  }

  /** A change that needs no key. */
  async function change(res, { namespace, name, as, uid }, what, ops) {
    const app = await current(res, { namespace, name, uid })
    if (!app) return
    const got = await patch(app, ops, as)
    const said = `${what} Problem ${namespace}/${name} as ${as.user}`
    if (got.status !== 200) {
      const status = statusOf(got)
      log(`Settings write refused: ${said}: ${got.status} ${status.reason}`)
      return fail(res, 'entry', status)
    }
    log(`Settings write: ${said}`)
    answer(res, 200, { name })
  }

  async function setMode(res, { body, ...at }) {
    const modes = oneOf('Off', 'Ask', 'On')
    const given = read(body, 'what happens with its requests', { ...TARGET, was: modes, mode: modes }, [
      ...Object.keys(TARGET),
      'was',
      'mode',
    ])
    const sets = onSource(given.name, given.seen, (source, path) => {
      if ((source.mode ?? 'Ask') !== given.was)
        throw new Refused(
          409,
          'Somebody changed what happens with its requests while this was open, so nothing was saved. ' +
            'Cancel, and look at it as it is now',
        )
      return [{ op: 'add', path: `${path}/mode`, value: given.mode }]
    })
    await change(res, { ...at, uid: given.uid }, `set requests to ${given.mode} in`, sets)
  }

  async function stop(res, { body, ...at }) {
    const given = read(body, 'what to disconnect', TARGET, Object.keys(TARGET))
    // The last one takes the empty list with it.
    const removes = onSource(given.name, given.seen, (_, path, sources) => [
      { op: 'remove', path: sources.length > 1 ? path : SOURCES },
    ])
    await change(res, { ...at, uid: given.uid }, 'disconnect a source of requests from', removes)
  }

  const verbs = {
    requests: connect,
    'requests-key': replaceKey,
    'requests-mode': setMode,
    'requests-stop': stop,
  }

  return {
    /** The one method and handler of a path under an app, or undefined. `token` checks a key's value. */
    route(plural, name, verb, token) {
      if (plural !== 'apps' || name === undefined || !Object.hasOwn(verbs, verb ?? '')) return undefined
      return {
        method: 'POST',
        async run(res, at) {
          await bothRights(at.as, at.namespace)
          return verbs[verb](res, at, token)
        },
      }
    },
  }
}
