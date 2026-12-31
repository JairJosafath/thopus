// The writes of when work and releases come round (docs/design.md, "UI actions"; #994): how often an app's releases
// go out, or those of a crew that no app made, and one of a crew's schedules changed or taken away. server.mjs
// lists them in ACTIONS and hands over what they share with its own writes. As there, a check is of the shape alone:
// which times and zones may be, the CRD and the operator say. They take the right to act, as adding a schedule does.

import { isDeepStrictEqual } from 'node:util'

const CADENCE_PATH = '/spec/releaseCadence'
const CADENCE_FIELDS = ['every', 'at', 'timeZone', 'weekday']
export const SCHEDULE_FIELDS = ['name', 'cron', 'timeZone', 'goal']

const isObject = (value) => typeof value === 'object' && value !== null && !Array.isArray(value)
const isOp = (op, name, keys = 'op,path,value') =>
  isObject(op) && op.op === name && Object.keys(op).sort().join() === keys

/** Whether `value` is an object of only `fields`, each a string, with the `needed` ones. */
const hasOnly = (value, fields, needed) =>
  isObject(value) &&
  needed.every((k) => Object.hasOwn(value, k)) &&
  Object.entries(value).every(([k, v]) => fields.includes(k) && typeof v === 'string')

const isCadence = (value) => hasOnly(value, CADENCE_FIELDS, ['every'])
const isSchedule = (value) => hasOnly(value, SCHEDULE_FIELDS, ['name', 'cron', 'goal'])

/**
 * A JSON patch of how often releases go out: a `test` of it as the page read
 * it, null for none, then an `add` of another, whole. Returns it, or undefined.
 */
export function setsCadence(body) {
  if (!Array.isArray(body) || body.length !== 2) return undefined
  const [test, set] = body
  if (!isOp(test, 'test') || !isOp(set, 'add') || test.path !== CADENCE_PATH || set.path !== CADENCE_PATH)
    return undefined
  if (test.value !== null && !isCadence(test.value)) return undefined
  return isCadence(set.value) && !isDeepStrictEqual(test.value, set.value) ? body : undefined
}

/**
 * A JSON patch of one schedule: a `test` of the whole entry at N as the page
 * read it, then a `replace` of it by another of the same name, or its
 * `remove`. The name stays, as the operator knows by it what the schedule
 * filed. Returns the patch, or undefined.
 */
export function changesSchedule(body) {
  if (!Array.isArray(body) || body.length !== 2) return undefined
  const [test, set] = body
  if (!isOp(test, 'test') || !isSchedule(test.value)) return undefined
  if (typeof test.path !== 'string' || !/^\/spec\/schedules\/(0|[1-9]\d?)$/.test(test.path)) return undefined
  if (!isObject(set) || set.path !== test.path) return undefined
  if (isOp(set, 'remove', 'op,path')) return body
  const other = isOp(set, 'replace') && isSchedule(set.value) && set.value.name === test.value.name
  return other && !isDeepStrictEqual(test.value, set.value) ? body : undefined
}

/**
 * The entries of ACTIONS. `writeAsRead` writes what a function makes of the
 * stored object, or refuses as a Conflict where that makes nothing of it.
 */
export function scheduleActions({ resourcePath, writeAsRead }) {
  const writeCadence = (kind) => (args) => {
    const { namespace, name, body } = args
    const [{ value: seen }, set] = body
    const change = ({ spec }) => (isDeepStrictEqual(spec?.releaseCadence ?? null, seen) ? [set] : undefined)
    const doing = `Setting when releases go out in ${kind} ${namespace}/${name}`
    return writeAsRead(args, change, doing, `When releases go out in ${name}`)
  }
  const writeSchedule = (args) => {
    const { namespace, name, body } = args
    const [{ path, value: seen }, set] = body
    const at = Number(path.split('/').pop())
    const change = ({ spec }) => (isDeepStrictEqual(spec?.schedules?.[at], seen) ? [set] : undefined)
    const doing = `${set.op === 'remove' ? 'Removing' : 'Changing'} schedule ${seen.name} of Crew ${namespace}/${name}`
    return writeAsRead(args, change, doing, `What ${name} is asked for regularly`)
  }
  const patch = { method: 'PATCH', type: 'application/json-patch+json' }
  const cadence =
    `(a test of ${CADENCE_PATH} as it was read, null for none, then an add of the whole new one, only ` +
    `${CADENCE_FIELDS.join(', ')})`
  return [
    {
      ...patch,
      what: `set when the releases of a Problem's Crews go out ${cadence}`,
      path: resourcePath('problems', true),
      check: setsCadence,
      write: writeCadence('Problem'),
    },
    {
      ...patch,
      what: `set when a Crew's releases go out ${cadence}`,
      path: resourcePath('crews', true),
      check: setsCadence,
      write: writeCadence('Crew'),
    },
    {
      ...patch,
      what:
        'change or remove one schedule of a Crew (a test of the whole entry /spec/schedules/N as it was read, then a ' +
        `replace of it, only ${SCHEDULE_FIELDS.join(', ')} and the same name, or its remove)`,
      path: resourcePath('crews', true),
      check: changesSchedule,
      write: writeSchedule,
    },
  ]
}
