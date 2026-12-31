// How far a removal is that takes longer than a moment (#994): what is left of an app or a project that is
// going, what each thing waits for and until when, and since when a project is being removed. What holds a
// thing, and how long at most, is ui/settings-uses.mjs, which the server asks too.

import { leftOf, type Left } from '../../settings-uses.mjs'
import type { Problem, Project, Unit } from '../k8s/types'
import type { EntryState } from './settingsState'
import { unitsOf } from './units'

/** On a Project that is being removed: since when (ui/settings-remove-project.mjs). */
export const REMOVING = 'factory.thopus.io/removing'

export const removingSince = (project: Project | undefined): string | undefined =>
  project?.metadata.annotations?.[REMOVING]

/** What is left of an app that is going: its parts, then the app itself. */
export function appLeft(app: Problem, units: Unit[]): Left[] {
  return [...unitsOf(app, units).map((u) => leftOf('part', u)), leftOf('app', app)]
}

const WHAT = {
  app: ['app', 'apps'],
  part: ['part', 'parts'],
  agent: ['agent', 'agents'],
  machines: ['test machines', 'test machines'],
} as const

/** "14:10", in the reader's own time; with the day once that is another one. */
function clock(iso: string, now: number): string {
  const at = new Date(iso)
  const time = at.toLocaleTimeString('en-GB', { hour: '2-digit', minute: '2-digit' })
  if (at.toDateString() === new Date(now).toDateString()) return time
  return `${time} on ${at.toLocaleDateString('en-GB', { day: 'numeric', month: 'long' })}`
}

/** What follows the names of one or `many` things that go alike: what they wait for, and until when. */
function why(left: Left, many: boolean, now: number): string {
  const are = many ? 'are' : 'is'
  if (left.fresh) return `${many ? 'were' : 'was'} made after the removal began, so ${many ? 'they stay' : 'it stays'}.`
  if (!left.since) return `${are} still there.`
  const over = !left.until || Date.parse(left.until) <= now
  if (left.waits === 'git')
    return over
      ? `${are} going: the Git host didn’t answer in time, so thopus goes on without it. Access that is left there is yours to end.`
      : `${are} going: thopus ends the access that agents have on the Git host. If the Git host doesn’t answer, thopus goes on without it at ${clock(left.until!, now)}, and that access is yours to end there.`
  if (left.waits === 'machines')
    return over
      ? `${are} going any moment now.`
      : `${are} going: thopus gives the machines back. That is over by ${clock(left.until!, now)} at the latest.`
  if (left.what === 'app') return `${many ? 'go' : 'goes'} once all parts are gone.`
  return `${are} going.`
}

/** What is left, a sentence for all that go alike: "The parts Orders API and Website are going: …". */
export function leftLines(left: Left[], now = Date.now()): string[] {
  const alike = new Map<string, Left[]>()
  for (const l of left) {
    const key = `${l.what} ${why(l, true, now)}`
    alike.set(key, [...(alike.get(key) ?? []), l])
  }
  return [...alike.values()].map((group) => {
    const names = group.map((l) => l.title)
    const said = names.length > 1 ? `${names.slice(0, -1).join(', ')} and ${names.at(-1)}` : names[0]
    const [first] = group
    const word = WHAT[first.what][group.length > 1 ? 1 : 0]
    return `The ${word} ${said} ${why(first, group.length > 1 || first.what === 'machines', now)}`
  })
}

/** The state of a project that is being removed, in the list. */
export const REMOVING_STATE: EntryState = {
  works: false,
  label: 'Being removed',
  tone: 'progress',
  detail: 'What is left is said below.',
}

export interface RemovalStep {
  text: string
  state: 'done' | 'now' | 'next'
}

/** The order a project goes in. `left` is unset until the server said what is left. */
export function removalSteps(left: Left[] | undefined, closing: boolean): RemovalStep[] {
  const some = (...what: Left['what'][]) => left?.some((l) => what.includes(l.what))
  const state = (going: boolean | undefined): RemovalStep['state'] => (!left ? 'next' : going ? 'now' : 'done')
  return [
    { text: 'Its apps and their parts', state: state(some('app', 'part')) },
    { text: 'Its test machines, and the agents that work outside thopus', state: state(some('machines', 'agent')) },
    {
      text: 'The project itself, with its Git hosts, agents, chat and tokens',
      state: closing || left?.length === 0 ? 'now' : 'next',
    },
  ]
}
