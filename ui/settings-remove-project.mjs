// Removing a whole project in Settings (#994; docs/plans/done/everyday-settings-in-the-ui.md, Remove). Served
// by settings-projects.mjs, to a person signed in, and made as them:
//
//   POST /ui/settings/<project>/remove   { uid, name, apps }  begins: the name as the person typed it, and
//                                        the uids of the apps the page said go with it
//   POST /ui/settings/<project>/go-on    { uid }  the next step, and what is left; the page asks until all is gone
//   POST /ui/settings/<project>/keep     { uid }  ends the removal: what is gone stays gone
//
// The operator needs the project's Git host and its token to clean up outside, so what it cleans up goes
// first: apps, parts, test machines and the agents that work outside thopus. The namespace, which takes
// all the rest at once, goes only when a fresh list of each is empty. That can take ten minutes when a Git
// host doesn't answer and a day for a rented Mac, longer than a page stays open. So nothing is kept here:
// that the removal began, and when, is an annotation on the Project, and each step looks at what is there.
// Closed in between, the page goes on where it was.
//
// Only what the person said yes to goes. The first step refuses an app the page didn't name, and what is
// made after it is left alone, and named, until somebody begins again or keeps the project.
//
// The label factory.thopus.io/made-in=ui says that the namespace was made for the project. The UI may not
// read namespaces, so a dry run of the delete tells, before anything is touched and again before the
// real one: the policy projects-in-their-own-namespaces refuses any other, and the answer holds the label,
// for a person whom that policy doesn't hold. RBAC and that policy decide; this module enforces the order.

import { invalid, isObject, read, Refused, statusOf } from './settings-read.mjs'
import { deleteOptions, text, typed } from './settings-remove.mjs'
import { leftOf, whyKept } from './settings-uses.mjs'

const API = '/apis/factory.thopus.io/v1beta1'
/** On the Project: since when it is being removed. */
export const REMOVING = 'factory.thopus.io/removing'
const MADE_IN = 'factory.thopus.io/made-in'

/** What goes before the namespace: the list, the word for one, and which of them. */
const FIRST = [
  { plural: 'problems', what: 'app', more: { propagationPolicy: 'Foreground' } },
  { plural: 'units', what: 'part' },
  { plural: 'testenvironments', what: 'machines' },
  { plural: 'agents', what: 'agent', only: (agent) => agent.spec?.harness === 'external' },
]

/** The most apps one project can have named. */
const APPS = 1000
const uids = (value) => {
  if (!Array.isArray(value) || value.length > APPS) throw invalid('Say which apps the page showed')
  return value.map(text)
}

/**
 * Refuses, for the other writes of Settings, in a project that is being removed: the removal takes all of it, and a
 * new key would only stay behind. False once another refusal is sent.
 */
export const createStaying =
  ({ request, fail }) =>
  async (res, namespace) => {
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

/** `request`, `write`, `answer`, `fail` and `log` are those of settings-projects.mjs. */
export function createProjectRemoval({ request, write, answer, fail, log }) {
  /** The project the page means, or nothing once the refusal is sent; undefined in `project` when it is gone. */
  async function find(res, namespace, uid) {
    const got = await request(`${API}/namespaces/${namespace}/projects/${namespace}`)
    if (got.status === 404) return {}
    if (got.status !== 200 || !isObject(got.body?.metadata)) return void fail(res, 'read', statusOf(got))
    if (got.body.metadata.uid !== uid)
      throw new Refused(409, `${namespace} is another project by now, so nothing was removed. Look at the list`)
    return { project: got.body }
  }

  /** What is there of FIRST, as { path, plural, what, more, object }; undefined once the refusal is sent. */
  async function first(res, namespace) {
    const found = []
    for (const { plural, only = () => true, ...kind } of FIRST) {
      const at = `${API}/namespaces/${namespace}/${plural}`
      const got = await request(at)
      // Unread is not gone.
      if (got.status !== 200 || !Array.isArray(got.body?.items)) return void fail(res, 'read', statusOf(got))
      for (const object of got.body.items.filter(only))
        found.push({ ...kind, plural, path: `${at}/${object.metadata.name}`, object })
    }
    return found
  }

  const erase = (path, as, body) => request(path, { method: 'DELETE', contentType: 'application/json', body, as })
  const taken = (got) => got.status === 200 || got.status === 202

  function refused(res, what, as, got) {
    const status = statusOf(got)
    log(`Settings write refused: remove ${what} as ${as.user}: ${got.status} ${status.reason}`)
    return fail(res, 'remove', status)
  }

  /**
   * The namespace as a dry run of its delete answers it, which is made as the person: whether they may, and whether
   * it was made for the project. `gone` when there is none, `closing` when it is going; undefined once the refusal is sent.
   */
  async function place(res, namespace, as) {
    const got = await erase(`/api/v1/namespaces/${namespace}`, as, {
      apiVersion: 'v1',
      kind: 'DeleteOptions',
      dryRun: ['All'],
    })
    if (got.status === 404) return { gone: true }
    // What the API server says of one that is going already.
    if (got.status === 409) return { closing: true }
    const notOurs = () =>
      new Refused(403, `${namespace} wasn’t made for a project on this page, so whoever runs the cluster removes it`)
    if (got.status === 403 && /was not made in the UI/.test(got.body?.message ?? '')) throw notOurs()
    if (!taken(got)) return void refused(res, `namespace ${namespace}, a dry run,`, as, got)
    const { metadata } = got.body ?? {}
    if (metadata?.labels?.[MADE_IN] !== 'ui' || !metadata.uid || !metadata.resourceVersion) throw notOurs()
    return { metadata, closing: Boolean(metadata.deletionTimestamp) }
  }

  const mark = (project, as, since) =>
    write(
      'PATCH',
      `${API}/namespaces/${project.metadata.namespace}/projects/${project.metadata.name}`,
      // The uid refuses a project that took its name meanwhile.
      { metadata: { uid: project.metadata.uid, annotations: { [REMOVING]: since } } },
      as,
    )

  /** Does what can be done now, and answers what is left. `since` is when the person said yes. */
  async function step(res, namespace, as, since) {
    const found = await first(res, namespace)
    if (!found) return
    const apps = new Set(found.filter((f) => f.what === 'app').map((f) => f.object.metadata.uid))
    const left = []
    for (const { path, plural, what, more, object } of found) {
      const { metadata } = object
      const its = metadata.ownerReferences?.some((o) => apps.has(o.uid))
      const fresh = !metadata.deletionTimestamp && !its && !(Date.parse(metadata.creationTimestamp ?? 0) < since)
      left.push({ ...leftOf(what, object), ...(fresh ? { fresh } : {}) })
      // A part goes with its app.
      if (metadata.deletionTimestamp || its || fresh) continue
      const got = await erase(path, as, deleteOptions(metadata, more))
      // Gone meanwhile, or written to: the next step looks again.
      if (got.status === 404 || got.status === 409) continue
      if (!taken(got)) return refused(res, `${plural} ${namespace}/${metadata.name}`, as, got)
      log(`Settings write: remove ${plural} ${namespace}/${metadata.name} as ${as.user}`)
    }
    if (left.length) return answer(res, 200, { state: 'waiting', left })

    const at = await place(res, namespace, as)
    if (!at) return
    if (at.gone) return answer(res, 200, { state: 'gone', left })
    if (at.closing) return answer(res, 200, { state: 'closing', left })
    const got = await erase(`/api/v1/namespaces/${namespace}`, as, deleteOptions(at.metadata))
    if (got.status === 404) return answer(res, 200, { state: 'gone', left })
    // Written to since the dry run: the next step looks again.
    if (got.status === 409) return answer(res, 200, { state: 'waiting', left })
    if (!taken(got)) return refused(res, `namespace ${namespace}`, as, got)
    log(`Settings write: remove namespace ${namespace} as ${as.user}`)
    return answer(res, 200, { state: 'closing', left })
  }

  async function begin(res, { namespace, as, body }) {
    const seen = read(body, 'what to remove', { uid: text, name: typed(namespace), apps: uids }, [
      'uid',
      'name',
      'apps',
    ])
    const at = await find(res, namespace, seen.uid)
    if (!at) return
    const { project } = at
    if (!project) throw new Refused(404, 'The project is gone already')
    const kept = whyKept('projects', project)
    if (kept) throw new Refused(403, kept)
    // To the second, as the cluster says when a thing was made, and from before the look at what is there.
    const since = Math.floor(Date.now() / 1000) * 1000
    const found = await first(res, namespace)
    if (!found) return
    const more = found.find(
      ({ what, object: { metadata } }) =>
        what === 'app' && !metadata.deletionTimestamp && !seen.apps.includes(metadata.uid),
    )
    if (more)
      throw new Refused(
        409,
        `Somebody made the app ${leftOf('app', more.object).title} here meanwhile, so nothing was removed. Look at the list of apps, and remove the project again if that one may go too`,
      )
    // Before anything goes: whether the end can be reached at all.
    if (!(await place(res, namespace, as))) return
    const got = await mark(project, as, new Date(since).toISOString())
    if (got.status !== 200) return refused(res, `project ${namespace}, at its mark,`, as, got)
    log(`Settings write: begin to remove project ${namespace} as ${as.user}`)
    return step(res, namespace, as, since)
  }

  async function goOn(res, { namespace, as, body }) {
    const { uid } = read(body, 'what to remove', { uid: text }, ['uid'])
    const at = await find(res, namespace, uid)
    if (!at) return
    if (!at.project) return answer(res, 200, { state: 'gone', left: [] })
    // Its namespace is going, and takes the person's rights in it along: there is nothing left to do.
    if (at.project.metadata.deletionTimestamp) return answer(res, 200, { state: 'closing', left: [] })
    const since = Date.parse(at.project.metadata.annotations?.[REMOVING])
    if (Number.isNaN(since)) throw new Refused(409, `${namespace} isn’t being removed any more: somebody kept it`)
    return step(res, namespace, as, since)
  }

  async function keep(res, { namespace, as, body }) {
    const { uid } = read(body, 'what to keep', { uid: text }, ['uid'])
    const at = await find(res, namespace, uid)
    if (!at) return
    if (!at.project) throw new Refused(404, 'The project is gone already')
    const got = await mark(at.project, as, null)
    if (got.status !== 200) return refused(res, `the mark of project ${namespace}`, as, got)
    log(`Settings write: keep project ${namespace} as ${as.user}`)
    return answer(res, 200, { name: namespace })
  }

  return { remove: begin, 'go-on': goOn, keep }
}
