// The projects a person makes in Settings and what each may spend a day (#945;
// docs/plans/done/settings-in-the-ui.md, decisions 2 and 3; docs/design.md, Settings and
// Account settings). Served by settings.mjs, to a person signed in:
//
//   POST  /ui/settings                  makes a project: its name, the name to show, its daily budget
//   PATCH /ui/settings/<project>        its daily budget; null is no limit
//   POST  /ui/settings/<project>/retry  sets it up again, after that failed
//   POST  /ui/settings/<project>/house-rules  { uid, seen, next }: how its apps are built (#994), below
//   POST  /ui/settings/<project>/remove, go-on, keep  settings-remove-project.mjs (#994): removes it, step by step
//
// A project is a namespace of its own and, once the operator let the person into it, a Project
// with the starter. Cut short in between, the namespace is there and empty. The same
// name again goes on from it, which is why one that is there is no refusal by itself:
//
//   - a project in it: the name is taken, by the person's own or by somebody else's;
//   - the person may make a Project in it: it was made for one. The operator gives that right
//     only where the label factory.thopus.io/made-in=ui is, and the policy
//     projects-in-their-own-namespaces asks for the label again. Who may read the namespace, such
//     as whoever runs the cluster, may make one anywhere, so there the label is looked at first;
//   - neither: something else has the name.

import { isDeepStrictEqual } from 'node:util'
import { createProjectRemoval, REMOVING } from './settings-remove-project.mjs'
import { invalid, isObject, matching, oneOf, read, Refused, statusOf } from './settings-read.mjs'
import { text } from './settings-remove.mjs'

const API = '/apis/factory.thopus.io/v1beta1'
const REVIEWS = '/apis/authorization.k8s.io/v1/selfsubjectaccessreviews'

const MADE_IN = 'factory.thopus.io/made-in'
/** Both are needed: the first lets the operator set the project up, the second brings the model key. */
const LABELS = { [MADE_IN]: 'ui', 'factory.thopus.io/shared-secrets': 'true' }
/** What makes the operator try a failed starter again, once for each value. */
const RETRY = 'factory.thopus.io/retry'
/** Why the condition Started asks for another try. */
const FAILED = ['StartFailed', 'UpdateFailed']

/** How long the operator has to let the person into a namespace: made just now, or there before. */
const WAIT = { made: 20_000, there: 5_000, every: 500 }

/** Names that Kubernetes and its distributions keep for themselves. */
const CLUSTERS = /^((kube|openshift)-.*|default|openshift)$/

const projectName = (value) => {
  const name = matching(
    /^[a-z0-9]([-a-z0-9]*[a-z0-9])?$/,
    63,
    'The name is small letters, digits and -, such as webshop, and starts and ends with a letter or digit',
  )(value)
  // What the built-in Git host takes: the project's organization there has the same name.
  if (name.length > 40) throw invalid('The name has at most 40 characters')
  if (name.includes('--')) throw invalid('The name has no two - in a row')
  if (CLUSTERS.test(name)) throw invalid(`The cluster keeps the name ${name} for itself. Choose another`)
  return name
}

const dollars = (value) => {
  if (!Number.isInteger(value) || value < 1 || value > 1_000_000)
    throw invalid('The daily budget is whole US dollars, 1 to 1000000')
  return value
}

/** The most sentences on how code is written, and the most characters of one: the CRD's caps. */
const SENTENCES = 20
const SENTENCE = 300

function sentences(value) {
  if (!Array.isArray(value) || value.length > SENTENCES)
    throw invalid(`How code is written here takes at most ${SENTENCES} lines`)
  for (const line of value) {
    if (typeof line !== 'string' || !line.trim()) throw invalid('A line of how code is written here is empty')
    // As the cluster counts them: a character outside the basic plane is one.
    if ([...line].length > SENTENCE) throw invalid(`A line has at most ${SENTENCE} characters`)
  }
  return value
}

/**
 * The house rules, the four fields of a Project that say how its apps are built: how to say each, and what a new value
 * must look like. Which licences there are is the CRD's to say. null is unset, and so is an empty list.
 */
const HOUSE_RULES = {
  preferences: { word: 'how code is written here', check: sentences },
  license: {
    word: 'the licence',
    check: matching(/^[A-Za-z0-9][A-Za-z0-9.+-]*$/, 64, 'The licence is its short name, such as MIT'),
  },
  layout: { word: 'the repositories', check: oneOf('monorepo', 'multirepo') },
  templateDrafts: { word: 'missing templates', check: oneOf('On', 'Off') },
}
const unsetOr = (check) => (value, key) =>
  value === null || (Array.isArray(value) && !value.length) ? null : check(value, key)
const RULE_CHECKS = Object.fromEntries(Object.entries(HOUSE_RULES).map(([key, { check }]) => [key, unsetOr(check)]))
const RULES_SEEN = Object.fromEntries(Object.keys(HOUSE_RULES).map((key) => [key, unsetOr((value) => value)]))

/** How often a write of somebody else's in between, such as the operator's status, is tried past. */
const TRIES = 4

const pause = (ms) => new Promise((resolve) => setTimeout(resolve, ms))

/**
 * The routes of projects. `request` reads as the UI, or as the person with `as`; `write` writes as the
 * person; `answer` and `fail` answer as settings.mjs does; `wait` replaces WAIT, for tests.
 */
export function createProjectRoutes({ request, write, answer, fail, log, wait = WAIT }) {
  const projectAt = (namespace) => `${API}/namespaces/${namespace}/projects`

  async function allowed(as, resourceAttributes) {
    const got = await request(REVIEWS, {
      method: 'POST',
      contentType: 'application/json',
      as,
      body: { apiVersion: 'authorization.k8s.io/v1', kind: 'SelfSubjectAccessReview', spec: { resourceAttributes } },
    })
    return got.body?.status?.allowed === true
  }

  /** Whether the person may change the project's settings: the question the policies ask. */
  const mayChange = (as, namespace) =>
    allowed(as, { group: 'ui.thopus.io', resource: 'settings', verb: 'use', namespace })

  /** Whether the person may act on the project's apps. */
  const mayAct = (as, namespace) =>
    allowed(as, { group: 'factory.thopus.io', resource: 'problems', verb: 'patch', namespace })

  /** Whether the person may make a project: the policy projects-in-their-own-namespaces knows them by it. */
  const mayMake = (as) => allowed(as, { group: 'ui.thopus.io', resource: 'projects', verb: 'use' })

  /** Refuses a name whose namespace has a project. False when the refusal was sent. */
  async function free(res, name, as) {
    const got = await request(projectAt(name))
    if (got.status !== 200) {
      fail(res, 'read', statusOf(got))
      return false
    }
    if (!got.body?.items?.length) return true
    throw new Refused(
      409,
      (await mayChange(as, name))
        ? `There is a project ${name} already, and you may change it: it is in the list. Choose another name for a new one`
        : `Somebody else’s project has the name ${name}. Choose another`,
    )
  }

  /** Refuses a namespace that was there and isn't for a project, where the person can see that. */
  async function forProject(name, as) {
    const got = await request(`/api/v1/namespaces/${name}`, { as })
    if (got.status !== 200) return
    const { labels, deletionTimestamp } = got.body?.metadata ?? {}
    if (deletionTimestamp) throw new Refused(409, goingAway(name))
    if (labels?.[MADE_IN] !== 'ui') throw new Refused(409, taken(name))
  }

  const taken = (name) => `Something else on this cluster has the name ${name}. Choose another`
  const goingAway = (name) =>
    `What had the name ${name} was deleted a moment ago and is still going away. Try again in a few minutes, or choose another`

  async function make(res, { as, body }) {
    const { name, displayName, dailyBudgetUSD } = read(
      body,
      'a project',
      {
        name: projectName,
        displayName: matching(/\S/, 100, 'The name to show has at most 100 characters'),
        dailyBudgetUSD: dollars,
      },
      ['name'],
    )
    if (!(await free(res, name, as))) return
    // Where it stands when the cluster stops answering: what is there by then differs.
    let step = 'place'
    const refused = (got) => {
      const status = statusOf(got)
      log(`Settings write refused: make project ${name}, at ${step}, as ${as.user}: ${got.status} ${status.reason}`)
      return fail(res, step, status)
    }
    try {
      const space = await write(
        'POST',
        '/api/v1/namespaces',
        { apiVersion: 'v1', kind: 'Namespace', metadata: { name, labels: LABELS } },
        as,
      )
      const there = space.status === 409 && space.body?.reason === 'AlreadyExists'
      if (space.status !== 201 && !there) return refused(space)
      if (there) await forProject(name, as)
      else log(`Settings write: make namespace ${name} as ${as.user}`)

      step = 'opened'
      const until = Date.now() + (there ? wait.there : wait.made)
      const right = { group: 'factory.thopus.io', resource: 'projects', verb: 'create', namespace: name }
      while (!(await allowed(as, right))) {
        if (Date.now() >= until) {
          if (there)
            throw new Refused(
              409,
              `${taken(name)}. If you made ${name} here a moment ago, thopus is still opening it: try again in a minute`,
            )
          return refused({ status: 504, body: { reason: 'Timeout', message: `${as.user} got no right in ${name}` } })
        }
        await pause(wait.every)
      }

      step = 'project'
      const project = await write(
        'POST',
        projectAt(name),
        {
          apiVersion: 'factory.thopus.io/v1beta1',
          kind: 'Project',
          metadata: { name, namespace: name },
          spec: {
            ...(displayName ? { displayName } : {}),
            ...(dailyBudgetUSD ? { dailyBudgetUSD } : {}),
            starter: 'Default',
          },
        },
        as,
      )
      if (project.status !== 201) {
        const { reason, message } = statusOf(project)
        if (/being terminated/.test(message)) throw new Refused(409, goingAway(name))
        // Somebody was faster, or this is the second press of one button.
        if (reason === 'AlreadyExists') throw new Refused(409, `There is a project ${name} by now: look at the list`)
        return refused(project)
      }
      log(`Settings write: make project ${name} as ${as.user}`)
      answer(res, 201, { name })
    } catch (err) {
      if (err instanceof Refused) throw err
      log(`Settings write unanswered: make project ${name}, at ${step}, as ${as.user}: ${err.message}`)
      fail(res, step, {
        code: 502,
        reason: 'BadGateway',
        message: `Cannot reach the Kubernetes API: ${err.message}`,
      })
    }
  }

  async function patch(res, { namespace, as, what, body }) {
    const got = await write('PATCH', `${projectAt(namespace)}/${namespace}`, body, as)
    if (got.status !== 200) {
      const status = statusOf(got)
      log(`Settings write refused: ${what} project ${namespace} as ${as.user}: ${got.status} ${status.reason}`)
      return fail(res, 'entry', status)
    }
    log(`Settings write: ${what} project ${namespace} as ${as.user}`)
    answer(res, 200, { name: namespace })
  }

  async function budget(res, { namespace, as, body }) {
    const spec = read(body, 'a project', { dailyBudgetUSD: (value) => (value === null ? null : dollars(value)) }, [
      'dailyBudgetUSD',
    ])
    await patch(res, { namespace, as, what: 'set the daily budget of', body: { spec } })
  }

  async function retry(res, { namespace, as, body }) {
    read(body, 'another try', {})
    const got = await request(`${projectAt(namespace)}/${namespace}`)
    if (got.status === 404) throw new Refused(404, `There is no project ${namespace} here any more`)
    if (got.status !== 200 || !isObject(got.body)) return fail(res, 'read', statusOf(got))
    const started = got.body.status?.conditions?.find((c) => c.type === 'Started')
    if (!FAILED.includes(started?.reason))
      throw new Refused(409, `Nothing failed that ${namespace} could try again. Look at the list`)
    const annotations = { [RETRY]: new Date().toISOString() }
    await patch(res, { namespace, as, what: 'set up again', body: { metadata: { annotations } } })
  }

  /**
   * Changes house rules. The request has only the ones the person changed, each as the page showed it and as it is to
   * be: a rule that somebody else changed since refuses the whole, and one they changed beside it stays theirs. The
   * write names the version just read, so nothing comes in between unseen.
   */
  async function houseRules(res, { namespace, as, body }) {
    const page = read(body, 'the house rules', { uid: text, seen: (v) => v, next: (v) => v }, ['uid', 'seen', 'next'])
    const seen = read(page.seen, 'what the page showed', RULES_SEEN)
    const next = read(page.next, 'the house rules', RULE_CHECKS)
    const keys = Object.keys(next)
    if (!keys.length) throw invalid('Nothing to change')
    if (!isDeepStrictEqual(Object.keys(seen), keys)) throw invalid('Say of each rule how the page showed it')
    const own = Array.isArray(seen.preferences) ? seen.preferences : []
    // The form has a line for each. One with a break inside was written by hand, and only stays.
    if (next.preferences?.some((line) => /[\r\n]/.test(line) && !own.includes(line)))
      throw invalid('A line of how code is written here has a line break inside it')

    const path = `${projectAt(namespace)}/${namespace}`
    for (let left = TRIES; ; left--) {
      const got = await request(path)
      if (got.status === 404) throw new Refused(404, `There is no project ${namespace} here any more`)
      if (got.status !== 200 || !isObject(got.body?.metadata)) return fail(res, 'read', statusOf(got))
      const { metadata, spec = {} } = got.body
      if (metadata.uid !== page.uid)
        throw new Refused(409, `${namespace} is another project by now, so nothing was saved. Look at the list`)
      if (metadata.deletionTimestamp || metadata.annotations?.[REMOVING])
        throw new Refused(409, `${namespace} is being removed, so nothing was saved`)
      const now = read(Object.fromEntries(keys.map((key) => [key, spec[key] ?? null])), 'the project', RULES_SEEN)
      const moved = keys.filter((key) => !isDeepStrictEqual(now[key], seen[key]))
      if (moved.length)
        throw new Refused(
          409,
          `Somebody changed ${moved.map((key) => HOUSE_RULES[key].word).join(' and ')} while this was open, so nothing ` +
            'was saved. Cancel, and open it again to see it as it is now',
        )
      const change = { metadata: { uid: metadata.uid, resourceVersion: metadata.resourceVersion }, spec: next }
      const done = await write('PATCH', path, change, as)
      // Something was written since it was read: look whether it was one of these.
      if (done.status === 409 && left > 1) continue
      const what = `change ${keys.join(', ')} of project ${namespace} as ${as.user}`
      if (done.status !== 200) {
        const status = statusOf(done)
        log(`Settings write refused: ${what}: ${done.status} ${status.reason}`)
        return fail(res, 'entry', status)
      }
      log(`Settings write: ${what}`)
      return answer(res, 200, { name: namespace })
    }
  }

  const steps = { retry, 'house-rules': houseRules, ...createProjectRemoval({ request, write, answer, fail, log }) }

  return {
    mayMake,
    mayChange,
    mayAct,
    /** The one method and handler of a path of at most two parts, or undefined. */
    route(parts) {
      if (!parts.length) return { method: 'POST', run: make }
      if (parts.length === 1) return { method: 'PATCH', run: budget }
      return parts.length === 2 && Object.hasOwn(steps, parts[1]) ? { method: 'POST', run: steps[parts[1]] } : undefined
    },
  }
}
