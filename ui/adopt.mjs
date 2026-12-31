// The checks that guard the main of a repository a person had already (#994, docs/design.md, "Adopting from the
// Problem"). The operator proposes some and never takes its own proposal; the UI writes only a choice of those it
// proposes now, so main is guarded by nothing that nobody saw and chose. The CRD takes any text.

import { isDeepStrictEqual } from 'node:util'

export const CHECKS_PATH = '/spec/checkContexts'

const isObject = (v) => v !== null && typeof v === 'object' && !Array.isArray(v)
const isChecks = (v) =>
  Array.isArray(v) &&
  v.length > 0 &&
  v.length <= 8 &&
  new Set(v).size === v.length &&
  v.every((c) => typeof c === 'string' && c.length > 0 && c.length <= 255)

/** A JSON patch of exactly a test of the checks as they were read, null for none, then an add of others. Returns it, or undefined. */
export function choosesChecks(body) {
  if (!Array.isArray(body) || body.length !== 2) return undefined
  const ok = ['test', 'add'].every(
    (op, i) =>
      isObject(body[i]) &&
      Object.keys(body[i]).sort().join() === 'op,path,value' &&
      body[i].op === op &&
      body[i].path === CHECKS_PATH &&
      (isChecks(body[i].value) || (op === 'test' && body[i].value === null)),
  )
  return ok && !isDeepStrictEqual(body[0].value, body[1].value) ? body : undefined
}

/** The patch of a stored Unit, or undefined where it names other checks than the page read, or is going. */
export function checksOps(unit, seen, wanted) {
  if (unit.metadata.deletionTimestamp || !isDeepStrictEqual(unit.spec?.checkContexts ?? null, seen)) return undefined
  return [{ op: 'add', path: CHECKS_PATH, value: wanted }]
}

/** Why these checks can't be taken for the Unit now, or undefined when they can. `problem` is the one it names, if it is there. */
export function whyNotChecks(unit, problem, wanted) {
  const name = unit.metadata.name
  if (unit.metadata.deletionTimestamp || problem?.metadata.deletionTimestamp)
    return `${name} is being removed, so nothing was saved`
  const proposed =
    unit.spec?.adopt === true && problem?.spec?.adopt?.repository === name
      ? (problem.status?.adoption?.checkContexts ?? [])
      : []
  return wanted.every((check) => proposed.includes(check))
    ? undefined
    : `thopus proposes other checks for ${name} now, so nothing was saved: look at them as they are and choose again`
}
