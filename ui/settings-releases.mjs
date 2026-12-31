// An app's releases on GitHub (#1046; docs/design.md, Settings and Account settings). Served by settings.mjs, to a
// person signed in, made as them:
//
//   POST /ui/settings/<project>/apps/<app>/releases        publishes a part's: { uid, unit, repository, ..., credential }
//   POST /ui/settings/<project>/apps/<app>/releases-token  a new token for one: { uid, unit, seen, credential }
//   POST /ui/settings/<project>/apps/<app>/releases-stop   stops publishing one: { uid, unit, seen }
//
// `uid` is the app the page showed, `unit` the part and `seen` the repository its releases go to: one that somebody
// changed since is refused. Each takes two rights, to change the project's settings and to act on its apps.
//
// The token is stored as every token of Settings is: the steps, their order and what is never said are at the top of
// settings.mjs. The operator sends it to github.com and nowhere else, and its Secret is named for that. An entry
// somebody wrote by hand names a Secret of theirs: it is kept until a person replaces the token here.
//
// The operator copies an entry to the part's crew, which publishes, and leaves it there when the entry goes. So to
// stop is two writes: the crew first, which then publishes nothing while its app says otherwise, and the entry last.
// Cut short in between, nothing is published and a second try finishes it.

import { createAppWrites } from './settings-app.mjs'
import { invalid, isObject, matching, NAME, oneOf, read, Refused, statusOf } from './settings-read.mjs'
import { text } from './settings-remove.mjs'

const API = '/apis/factory.thopus.io/v1beta1'
const RELEASES = '/spec/releases'
const MADE_BY = 'factory.thopus.io/problem'

/** The most entries an app has: the CRD's cap. */
const MOST = 10

/** Where the operator sends the token (internal/model/stored_token.go). */
const ORIGIN = 'https.443.github.com'

const repository = matching(
  /^[A-Za-z0-9-]+\/[A-Za-z0-9._-]+$/,
  140,
  'The repository is its owner and name on GitHub, owner/name',
)
const prefix = (max) =>
  matching(/^[A-Za-z0-9._/-]+$/, max, 'What goes before a version is letters, digits, dots, - and /, such as cli-')

/** Names a person typed, each checked, no two alike. */
const names = (one) => (value) => {
  if (!Array.isArray(value) || value.length > 50) throw invalid('Give at most 50 names')
  return [...new Set(value.map(one))]
}
const REQUESTS = {
  mode: oneOf('Off', 'Ask', 'On'),
  authors: names(matching(/^[A-Za-z0-9](-?[A-Za-z0-9])*$/, 39, 'An author is a name on GitHub, such as ada')),
  teams: names(
    matching(/^[A-Za-z0-9-]+\/[A-Za-z0-9._-]+$/, 140, 'A team is its organization and name, such as acme/makers'),
  ),
}

const FIELDS = {
  repository,
  tagPrefix: prefix(40),
  latest(value) {
    if (typeof value !== 'boolean') throw invalid('latest is true or false')
    return value
  },
  source: (value) =>
    read(
      value,
      'the source',
      {
        path: matching(
          /^([.]|[A-Za-z0-9._-]+(\/[A-Za-z0-9._-]+)*)$/,
          100,
          'The folder is its path in the repository, such as engine, or . for all of it',
        ),
        tagPrefix: prefix(101),
      },
      ['path'],
    ),
  requests(value) {
    const given = read(value, 'its requests', REQUESTS, ['mode'])
    if (given.mode !== 'Off' && !given.authors?.length && !given.teams?.length)
      throw invalid('Say whose issues are requests: the names of people on GitHub, or of teams')
    return given
  },
}

const unit = matching(NAME, 63, 'The part is its name, small letters, digits and -')
const anything = (value) => value
const TARGET = { uid: text, unit, seen: repository }

const alike = (a, b) => String(a).toLowerCase() === String(b).toLowerCase()
const takes = (entry) => (entry.requests?.mode ?? 'Off') !== 'Off'

export function createReleaseRoutes({ store, staying, ...api }) {
  const { request, answer, fail, log } = api
  const { bothRights, current, patch, patchApp } = createAppWrites(api)
  const UNPLANNED = 'it has no releases to publish'

  /** The operations that add an entry. */
  const adds = (entry) => (spec) => {
    const entries = spec.releases ?? []
    const twin = entries.find((r) => r.unit === entry.unit)
    if (twin)
      throw new Refused(
        409,
        `The releases of ${entry.unit} go to ${twin.github?.repository} already, and each part’s go to one place. Stop that first`,
      )
    if (takes(entry) && entries.some((r) => takes(r) && alike(r.github?.repository, entry.github.repository)))
      throw new Refused(409, `This app takes requests from ${entry.github.repository} already, for another part`)
    if (entries.length >= MOST) throw new Refused(409, `An app publishes the releases of at most ${MOST} parts`)
    return entries.length
      ? [{ op: 'add', path: `${RELEASES}/-`, value: entry }]
      : [{ op: 'add', path: RELEASES, value: [entry] }]
  }

  /** The operations on the entry the page showed, by what `change` says of its path. */
  const onEntry = (name, seen, change) => (spec) => {
    const entries = spec.releases ?? []
    const i = entries.findIndex((r) => r.unit === name)
    if (i < 0) throw new Refused(409, `The releases of ${name} go nowhere by now, so there is nothing to change`)
    if (entries[i].github?.repository !== seen)
      throw new Refused(
        409,
        `Somebody sent the releases of ${name} elsewhere while this was open, so nothing was saved. ` +
          'Cancel, and look at it as it is now',
      )
    return change(`${RELEASES}/${i}`, entries)
  }

  const plan = (token) => ({ credential: { token }, needs: ['token'], origin: ORIGIN })

  async function connect(res, { namespace, name, as, body }, token) {
    const given = read(body, 'where the releases go', { uid: text, unit, ...FIELDS, credential: anything }, [
      'uid',
      'unit',
      'repository',
    ])
    const { uid, credential, repository: to, unit: part, ...options } = given
    const app = await current(res, { namespace, name, uid }, UNPLANNED)
    if (!app || !(await staying(res, namespace))) return
    await store(res, {
      where: `Problem ${namespace}/${name}`,
      namespace,
      name,
      as,
      what: `publish the releases of ${part} of`,
      plan: plan(token),
      given: credential,
      made: true,
      stored: 'the token you typed',
      entry: (tokenSecretRef, how) =>
        patchApp(app, adds({ unit: part, github: { repository: to, tokenSecretRef }, ...options }), as, how),
    })
  }

  async function replaceToken(res, { namespace, name, as, body }, token) {
    const given = read(body, 'the new token', { ...TARGET, credential: anything }, Object.keys(TARGET))
    const app = await current(res, { namespace, name, uid: given.uid }, UNPLANNED)
    if (!app || !(await staying(res, namespace))) return
    const sets = (tokenSecretRef) =>
      onEntry(given.unit, given.seen, (path) => [
        { op: 'replace', path: `${path}/github/tokenSecretRef`, value: tokenSecretRef },
      ])
    // Refused before the token is looked at where the entry is another by now: it was typed for the old one.
    sets({})(app.spec)
    await store(res, {
      where: `Problem ${namespace}/${name}`,
      namespace,
      name,
      as,
      what: `replace the release token of ${given.unit} of`,
      plan: plan(token),
      given: given.credential,
      stored: 'the token you typed',
      entry: (tokenSecretRef, how) => patchApp(app, sets(tokenSecretRef), as, how),
    })
  }

  /**
   * Takes the target the app gave its crew out of that crew: one that goes to the same repository, or names the same
   * token. A crew somebody made, or that they sent elsewhere, stays as it is. False once a refusal is sent.
   */
  async function crewStops(res, { namespace, app, as, entry, after }) {
    const got = await request(`${API}/namespaces/${namespace}/crews/${entry.unit}`)
    if (got.status === 404) return true
    const crew = got.body
    let status
    if (got.status !== 200 || !isObject(crew?.spec)) status = statusOf(got)
    else {
      if (crew.metadata.labels?.[MADE_BY] !== app) return true
      const its = ({ github } = {}) =>
        isObject(github) &&
        (alike(github.repository, entry.github?.repository) ||
          github.tokenSecretRef?.name === entry.github?.tokenSecretRef?.name)
      const done = await patch(
        'crews',
        crew,
        `crew ${entry.unit}`,
        ({ publishReleases }) => (its(publishReleases) ? [{ op: 'remove', path: '/spec/publishReleases' }] : []),
        as,
      )
      if (done.status === 200) return true
      status = statusOf(done)
    }
    log(
      `Settings write refused: stop the releases of Crew ${namespace}/${entry.unit} as ${as.user}: ${status.code} ${status.reason}`,
    )
    if (!after) fail(res, 'crew', status)
    else
      fail(res, 'form', {
        ...status,
        message: `The app publishes the releases of ${entry.unit} no more, but its crew still may. Stop it on the crew’s own page`,
      })
    return false
  }

  async function stop(res, { namespace, name, as, body }) {
    const given = read(body, 'what to stop', TARGET, Object.keys(TARGET))
    const app = await current(res, { namespace, name, uid: given.uid }, UNPLANNED)
    if (!app) return
    // The last one takes the empty list with it.
    const removes = onEntry(given.unit, given.seen, (path, entries) => [
      { op: 'remove', path: entries.length > 1 ? path : RELEASES },
    ])
    removes(app.spec)
    const entry = app.spec.releases.find((r) => r.unit === given.unit)
    const crew = { namespace, app: name, as, entry }
    if (!(await crewStops(res, crew))) return
    const got = await patchApp(app, removes, as)
    const said = `stop publishing the releases of ${given.unit} of Problem ${namespace}/${name} as ${as.user}`
    if (got.status !== 200) {
      const status = statusOf(got)
      log(`Settings write refused: ${said}: ${got.status} ${status.reason}`)
      const message = `Nothing of ${given.unit} is published any more, but it is still in the list. Stop it once more to finish`
      return fail(res, 'form', { ...status, message })
    }
    // The operator may have given the crew its target while the entry was still there.
    if (!(await crewStops(res, { ...crew, after: true }))) return
    log(`Settings write: ${said}`)
    answer(res, 200, { name })
  }

  const verbs = { releases: connect, 'releases-token': replaceToken, 'releases-stop': stop }

  return {
    /** The one method and handler of a path under an app, or undefined. `token` checks a token's value. */
    route(plural, name, verb, token) {
      if (plural !== 'apps' || name === undefined || !Object.hasOwn(verbs, verb ?? '')) return undefined
      return {
        method: 'POST',
        async run(res, at) {
          await bothRights(at.as, at.namespace, 'Where releases go')
          return verbs[verb](res, at, token)
        },
      }
    },
  }
}
