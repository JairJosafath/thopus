// What the writes of Settings on one app share (settings-requests.mjs, settings-releases.mjs): the two rights they
// take, the app as the page showed it, and a JSON patch that lets nothing land in between unseen.

import { isObject, Refused, statusOf } from './settings-read.mjs'

const API = '/apis/factory.thopus.io/v1beta1'
const GENERATION = '/metadata/generation'

/** How often a write of somebody else's in between is tried past. */
const TRIES = 5

export function createAppWrites({ request, write, fail, mayChange, mayAct }) {
  /** `what` begins the sentence that says it takes both. */
  async function bothRights(as, namespace, what) {
    const [settings, apps] = await Promise.all([mayChange(as, namespace), mayAct(as, namespace)])
    if (settings && apps) return
    const why = settings
      ? 'You may change the settings of this project, but not act on its apps'
      : apps
        ? 'You may act on the apps of this project, but not change its settings'
        : 'You may neither change the settings of this project nor act on its apps'
    throw new Refused(
      403,
      `${why}. ${what} takes both, so nothing was saved. Whoever installed thopus gives that right`,
    )
  }

  /** The app as it is now, the one the page showed; undefined once the refusal is sent. `unplanned` ends the refusal of one without a planner. */
  async function current(res, { namespace, name, uid }, unplanned) {
    const got = await request(`${API}/namespaces/${namespace}/problems/${name}`)
    if (got.status === 404) throw new Refused(404, `There is no app ${name} here any more`)
    if (got.status !== 200 || !isObject(got.body?.spec) || !Number.isInteger(got.body.metadata?.generation)) {
      fail(res, 'read', statusOf(got))
      return undefined
    }
    const { metadata, spec } = got.body
    if (metadata.uid !== uid) throw new Refused(409, `${name} is another app by now, so nothing was saved`)
    if (metadata.deletionTimestamp) throw new Refused(409, `${name} is being removed, so nothing was saved`)
    if (!spec.idea) throw new Refused(409, `Nobody plans this app, so ${unplanned}`)
    return got.body
  }

  /**
   * Writes what `change` makes of an object's spec: the operations of a JSON patch, none for nothing to do, or a
   * refusal thrown. Tests of the object's uid and generation go with it, so nothing lands in between unseen; when
   * something did, `change` looks again. No test of a value itself is sent: the cluster never finds a text with & in
   * it equal. `called` is what a refusal calls the object.
   */
  async function patch(plural, object, called, change, as, { dryRun } = {}) {
    const path = `${API}/namespaces/${object.metadata.namespace}/${plural}/${object.metadata.name}`
    for (let [now, left] = [object, TRIES]; ; left--) {
      const { uid, generation } = now.metadata
      const ops = change(now.spec)
      if (!ops.length) return { status: 200, body: now }
      const body = [
        { op: 'test', path: '/metadata/uid', value: uid },
        { op: 'test', path: GENERATION, value: generation },
        ...ops,
      ]
      const got = await write('PATCH', path, body, as, { dryRun })
      if (got.status !== 422 || left <= 1) return got
      // A failed test and values the cluster refuses have the same answer: the generation tells them apart.
      const again = await request(path)
      if (again.status === 404) throw new Refused(404, `There is no ${called} here any more`)
      if (again.status !== 200 || !isObject(again.body?.spec)) return again
      if (again.body.metadata.uid !== uid) throw new Refused(409, `${object.metadata.name} is another one by now`)
      if (again.body.metadata.generation === generation) return got
      now = again.body
    }
  }

  const patchApp = (app, change, as, options) => patch('problems', app, `app ${app.metadata.name}`, change, as, options)

  return { bothRights, current, patch, patchApp }
}
