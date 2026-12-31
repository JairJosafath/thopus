// The tools whose alerts a project takes (#994; docs/plans/done/everyday-settings-in-the-ui.md, step 11;
// docs/design.md, Settings and Account settings). Served by settings.mjs, to a person signed in, made as them:
//
//   POST /ui/settings/<project>/alerts               connects one: { name, type, credential }
//   POST /ui/settings/<project>/alerts/<name>/word   a new word for one: { uid, generation, credential }
//   POST /ui/settings/<project>/alerts/<name>/remove settings-remove.mjs
//
// The word checks that a delivery comes from the tool. The browser makes it, so that it is in no answer here, and
// sends it once; a weak one is refused. Sentry makes its own, a client secret, which a person pastes. Either is stored
// as every token of Settings is: the steps, their order and what is never said are at the top of settings.mjs.
// It goes to no address, so its Secret is named for none, and nothing that sends a token somewhere can name it.
//
// `uid` and `generation` are the entry the page showed: a new word is refused for one that somebody changed since, so
// nobody's new word is replaced unseen. It changes the name of the Secret and leaves the rest as it is stored: the
// labels, the routes and the limits have no form. Both need UI_ALERTS_URL, the address the tools send to:
// without it nothing could arrive, so nothing is connected.

import { invalid, isObject, oneOf, read, Refused, statusOf } from './settings-read.mjs'
import { text } from './settings-remove.mjs'

const API = '/apis/factory.thopus.io/v1beta1'
const GENERATION = '/metadata/generation'

/** What the browser makes: 32 random bytes in base64url are 43 characters. */
const WORD = /^[A-Za-z0-9_-]{43,128}$/

const word = (value) => {
  if (typeof value !== 'string' || !WORD.test(value)) throw invalid('The word is made by the page, not typed')
  return value
}

const anything = (value) => value
const number = (value) => {
  if (!Number.isInteger(value)) throw invalid('Say which settings the page showed')
  return value
}

/** The key a type's word is stored under, as the receiver reads it (internal/model/alert_secret.go). */
const keyOf = (type, token) =>
  type === 'sentry'
    ? { credential: { secret: token }, needs: ['secret'] }
    : { credential: { token: word }, needs: ['token'] }

/**
 * The address tools send their alerts to, from UI_ALERTS_URL: http(s), without a / at its end; undefined without
 * one, and for one that is no address, which is logged.
 */
export function alertsURLFromEnv(env = process.env, log = () => {}) {
  const given = (env.UI_ALERTS_URL ?? '').trim()
  if (!given) return undefined
  try {
    const url = new URL(given)
    if (/^https?:$/.test(url.protocol) && !url.username && !url.password && !url.search && !url.hash)
      return `${url.origin}${url.pathname.replace(/\/+$/, '')}`
  } catch {
    // Said below.
  }
  log('UI_ALERTS_URL is not an http or https address, so Settings connects no alerts')
  return undefined
}

/**
 * The routes. `request` reads as the UI and `write` writes as the person; `store` stores a word and has the entry
 * written, `staying` refuses in a project that is being removed, and `url` is the address the tools send to.
 */
export function createAlertRoutes({ request, write, fail, store, staying, url }) {
  async function connect(res, { namespace, as, body }, token) {
    const { name, type, credential } = read(
      body,
      'where alerts come from',
      { name: text, type: oneOf('alertmanager', 'sentry', 'generic'), credential: anything },
      ['name', 'type'],
    )
    // The route checks a name in the path; this one is in the body.
    if (!/^[a-z0-9]([a-z0-9-]*[a-z0-9])?$/.test(name) || name.length > 63)
      throw invalid('The name is small letters, digits and -, at most 63, such as alertmanager')
    if (!(await staying(res, namespace))) return
    const metadata = { name, namespace }
    await store(res, {
      where: `AlertSource ${namespace}/${name}`,
      namespace,
      name,
      as,
      what: 'connect',
      plan: keyOf(type, token),
      given: credential,
      stored: 'the word',
      made: true,
      entry: (secretRef, options) =>
        write(
          'POST',
          `${API}/namespaces/${namespace}/alertsources`,
          { apiVersion: 'factory.thopus.io/v1beta1', kind: 'AlertSource', metadata, spec: { type, secretRef } },
          as,
          options,
        ),
    })
  }

  async function replaceWord(res, { namespace, name, as, body }, token) {
    const seen = read(body, 'the new word', { uid: text, generation: number, credential: anything }, [
      'uid',
      'generation',
    ])
    const path = `${API}/namespaces/${namespace}/alertsources/${name}`
    const changed = () =>
      new Refused(409, 'Somebody changed it while this was open, so its word is as it was. Look at it as it is now')
    const gone = () => new Refused(404, `There is no ${name} here any more`)
    const got = await request(path)
    if (got.status === 404) throw gone()
    if (got.status !== 200 || !isObject(got.body?.spec)) return fail(res, 'read', statusOf(got))
    const { metadata, spec } = got.body
    if (metadata.uid !== seen.uid || metadata.generation !== seen.generation) throw changed()
    if (metadata.deletionTimestamp) throw new Refused(409, `${name} is being removed, so nothing was saved`)
    if (!(await staying(res, namespace))) return
    await store(res, {
      where: `AlertSource ${namespace}/${name}`,
      namespace,
      name,
      as,
      what: 'replace the word of',
      plan: keyOf(spec.type, token),
      given: seen.credential,
      stored: 'the word',
      entry: async (secretRef, options) => {
        const ops = [
          { op: 'test', path: '/metadata/uid', value: seen.uid },
          { op: 'test', path: GENERATION, value: seen.generation },
          { op: 'replace', path: '/spec/secretRef', value: secretRef },
        ]
        const answered = await write('PATCH', path, ops, as, options)
        if (answered.status === 404) throw gone()
        if (answered.status !== 422) return answered
        // A failed test and a value the cluster refuses have the same answer: the entry tells them apart.
        const now = await request(path)
        if (now.status === 404) throw gone()
        const same = now.body?.metadata?.uid === seen.uid && now.body.metadata.generation === seen.generation
        if (now.status === 200 && !same) throw changed()
        return answered
      },
    })
  }

  return {
    /** The one method and handler of a path under alerts, or undefined. `token` checks a pasted secret. */
    route(plural, name, verb, token) {
      if (plural !== 'alerts') return undefined
      const run = name === undefined ? connect : verb === 'word' ? replaceWord : undefined
      if (!run) return undefined
      return {
        method: 'POST',
        async run(res, at) {
          if (!url)
            throw new Refused(409, 'thopus has no address that a tool can send alerts to yet, so nothing was saved')
          await run(res, at, token)
        },
      }
    },
  }
}
