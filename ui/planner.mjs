// Who plans an app (docs/plans/done/plan-with-your-own-ai.md, #962): the one write that names another planner, and why an
// agent can't be one. server.mjs passes on only what setsPlanner takes; the CRD takes any name, and the operator would
// find out only at the next round.

import { isDeepStrictEqual } from 'node:util'

export const PLANNER_PATH = '/spec/agents/planner'

/** The planner of an app that names none: the CRD's default. */
const USUAL = { name: 'planner' }

/** The states of an outside agent's connection that somebody has to end first (the page's planners.ts). */
const NOT_CONNECTABLE = ['AccountRefused', 'CodeRefused', 'CodeExpired', 'Stopped']

const isObject = (v) => v !== null && typeof v === 'object' && !Array.isArray(v)
/** Exactly { name }, an object's name. */
const isName = (v) =>
  isObject(v) &&
  Object.keys(v).join() === 'name' &&
  typeof v.name === 'string' &&
  /^[a-z0-9][a-z0-9.-]{0,252}$/.test(v.name)

/** A JSON patch of exactly a test of the planner as it was read, then an add of another one. Returns it, or undefined. */
export function setsPlanner(body) {
  if (!Array.isArray(body) || body.length !== 2) return undefined
  const ok = ['test', 'add'].every((op, i) => {
    const it = body[i]
    return (
      isObject(it) &&
      Object.keys(it).sort().join() === 'op,path,value' &&
      it.op === op &&
      it.path === PLANNER_PATH &&
      isName(it.value)
    )
  })
  return ok && body[0].value.name !== body[1].value.name ? body : undefined
}

/** The patch of a stored Problem's spec, or undefined where another planner is named there than the page read. */
export function plannerOps(spec, seen, wanted) {
  if (!isDeepStrictEqual(spec?.agents?.planner ?? USUAL, seen)) return undefined
  return spec?.agents
    ? [{ op: 'add', path: PLANNER_PATH, value: wanted }]
    : [{ op: 'add', path: '/spec/agents', value: { planner: wanted } }]
}

/** Why the agent named so can't plan in this project, or undefined when it can. `agents` are the project's. */
export function whyNotPlanner(agents, name, project) {
  const agent = agents.find((a) => a.metadata?.name === name)
  if (!agent) return `Project ${project} has no agent named ${name}`
  if (agent.spec?.harness !== 'external') return undefined
  const { roles = [], stopped } = agent.spec.external ?? {}
  if (!roles.includes('planner')) return `Agent ${name} works outside thopus and isn’t let to plan`
  const connected = agent.status?.conditions?.find((c) => c.type === 'Connected')
  const lost = connected && connected.status !== 'True' && NOT_CONNECTABLE.includes(connected.reason)
  if (stopped || lost) return `Agent ${name} is not connected any more`
  return undefined
}
