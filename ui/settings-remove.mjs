// Removing an entry of Settings (#983, #994; docs/plans/done/everyday-settings-in-the-ui.md, Remove). Served
// by settings.mjs, to a person signed in, and made as them:
//
//   POST /ui/settings/<project>/<kind>/<name>/remove   { uid, generation } of what the page showed
//
// <kind> is chats, environments, git-hosts, alerts, agents or outside-agents. It can't be undone, so the entry
// has to be the one the person read about: the same object (uid) with the same settings (generation).
// One in use is refused with the names of what uses it, and so is one that this page can't bring back.
// The delete names the uid and the version just read, so a change in between stops it. The generation
// and not the version is the page's, as the operator writes an entry's status all the time.
//
// The entry's token is not touched: the operator removes one that nothing names for a day.
//
// An app goes the same way, from its own page (#994):
//
//   POST /ui/settings/<project>/apps/<name>/remove   { uid, name } with its name as the person typed it
//
// The uid alone says that it is the one they read about: a prompt or a round changes the rest of it, and
// nothing they read. It stays until its parts and crews are gone (Foreground), so that its page can
// say what is left. A whole project is settings-remove-project.mjs's.

import { invalid, isObject, read, Refused, statusOf } from './settings-read.mjs'
import { USED_BY, usesOf, whyKept } from './settings-uses.mjs'

const API = '/apis/factory.thopus.io/v1beta1'

const KINDS = {
  chats: { plural: 'chats', word: 'chat' },
  environments: { plural: 'deploytargets', word: 'environment' },
  'git-hosts': { plural: 'gitproviders', word: 'Git host' },
  alerts: { plural: 'alertsources', word: 'connection' },
  agents: { plural: 'agents', word: 'agent' },
  'outside-agents': { plural: 'agents', word: 'agent' },
  apps: { plural: 'problems', word: 'app' },
}

/** How often a status write in between is tried past. */
const TRIES = 4
/** The most names a refusal lists. */
const NAMED = 5

/** What was typed is the name, so that no slip and no other page removes an app or a project. */
export const typed = (name) => (value) => {
  if (typeof value !== 'string' || value.trim() !== name) throw invalid(`Type ${name} to remove it`)
  return value
}
export const text = (value) => {
  if (typeof value !== 'string' || value.length > 128) throw invalid('Say which entry the page showed')
  return value
}
const count = (value) => {
  if (!Number.isInteger(value)) throw invalid('Say which settings the page showed')
  return value
}

/** The body of a delete: of this very object, as it was just read. */
export const deleteOptions = ({ uid, resourceVersion }, more = {}) => ({
  apiVersion: 'v1',
  kind: 'DeleteOptions',
  preconditions: { uid, resourceVersion },
  ...more,
})

/** "the part Orders API and the part Web shop". */
function listed(uses) {
  const names = uses.slice(0, NAMED).map((u) => `the ${u.what} ${u.title}`)
  if (uses.length > NAMED) names.push(`${uses.length - NAMED} more`)
  return names.length < 2 ? names[0] : `${names.slice(0, -1).join(', ')} and ${names.at(-1)}`
}

/** `request` reads as the UI and deletes as the person; `answer` and `fail` answer as settings.mjs does. */
export function createRemoval({ request, answer, fail, log }) {
  /** Whether the person may remove it here at all: a refusal in a sentence, or nothing. */
  function check(kind, name, entry, as) {
    const { spec } = entry
    const outside = spec.harness === 'external'
    if (kind === 'agents' && outside)
      throw new Refused(403, 'This agent works outside thopus: who it acts for removes it, in Account settings')
    if (kind === 'outside-agents' && !(outside && spec.external?.delegateOf === as.user))
      throw new Refused(403, `${name} doesn’t act for you, so it isn’t yours to remove`)
    const kept = whyKept(kind === 'outside-agents' ? 'agents' : kind, entry)
    if (kept) throw new Refused(403, kept)
  }

  async function remove(res, { kind, namespace, name, as, body }) {
    const app = kind === 'apps'
    const seen = app
      ? read(body, 'what to remove', { uid: text, name: typed(name) }, ['uid', 'name'])
      : read(body, 'what to remove', { uid: text, generation: count }, ['uid', 'generation'])
    const { plural, word } = KINDS[kind]
    const used = kind === 'outside-agents' ? 'agents' : kind
    const path = `${API}/namespaces/${namespace}/${plural}/${name}`
    for (let left = TRIES; ; left--) {
      const got = await request(path)
      if (got.status === 404) throw new Refused(404, `The ${word} is gone already`)
      if (got.status !== 200 || !isObject(got.body?.spec)) return fail(res, 'read', statusOf(got))
      const { metadata } = got.body
      if (metadata.uid === seen.uid && metadata.deletionTimestamp)
        throw new Refused(409, `The ${word} is being removed already`)
      if (metadata.uid !== seen.uid || (!app && metadata.generation !== seen.generation))
        throw new Refused(
          409,
          `The ${word} changed while this was open, so nothing was removed. Cancel, and open it again to see it as it is now`,
        )
      check(kind, name, got.body, as)
      const lists = {}
      for (const list of app ? [] : USED_BY[used]) {
        const items = await request(`${API}/namespaces/${namespace}/${list}`)
        // Unread is not unused.
        if (items.status !== 200 || !Array.isArray(items.body?.items)) return fail(res, 'read', statusOf(items))
        lists[list] = items.body.items
      }
      const uses = app ? [] : usesOf(used, namespace, name, lists)
      if (uses.length) throw new Refused(409, `Nothing was removed: the ${word} is still used by ${listed(uses)}`)

      const { uid, resourceVersion } = metadata
      const gone = await request(path, {
        method: 'DELETE',
        contentType: 'application/json',
        body: deleteOptions({ uid, resourceVersion }, app ? { propagationPolicy: 'Foreground' } : {}),
        as,
      })
      // Something was written since it was read: look at it again, and at what uses it.
      if (gone.status === 409 && left > 1) continue
      if (gone.status !== 200 && gone.status !== 202) {
        const status = statusOf(gone)
        log(
          `Settings write refused: remove ${plural} ${namespace}/${name} as ${as.user}: ${gone.status} ${status.reason}`,
        )
        return fail(res, 'remove', status)
      }
      log(`Settings write: remove ${plural} ${namespace}/${name} as ${as.user}`)
      return answer(res, 200, { name })
    }
  }

  return {
    /** Whether <kind> is one whose entries can be removed. */
    takes: (kind) => Object.hasOwn(KINDS, kind ?? ''),
    remove,
  }
}
