// How Needs you draws an item (#487): the tone, chip and glyph of its row and
// review pane, read from what the item says waits; and the all-clear state's
// line on how much runs. Presentation only: the items come from needs.ts.

import type { Crew, Task } from '../k8s/types'
import { runningTasks } from './factory'
import type { Need } from './needs'

export type NeedTone = 'waiting' | 'error'
export type NeedGlyph = 'alert' | 'eye' | 'pause' | 'message' | 'clock'

/** An item's tone, its chip (the kind of wait, as Figma's Inbox item names it) and its glyph. */
export function needLook(item: Pick<Need, 'kind' | 'title'>): { tone: NeedTone; chip: string; glyph: NeedGlyph } {
  const t = item.title
  if (/degraded/.test(t)) return { tone: 'error', chip: 'Degraded', glyph: 'alert' }
  if (/fail|nobody can fetch/.test(t)) return { tone: 'error', chip: 'Failed', glyph: 'alert' }
  if (/approv/.test(t)) return { tone: 'waiting', chip: 'Approval', glyph: 'eye' }
  if (/blocked/.test(t)) return { tone: 'waiting', chip: 'Blocked', glyph: 'pause' }
  if (item.kind === 'Problem') return { tone: 'waiting', chip: 'Question', glyph: 'message' }
  return { tone: 'waiting', chip: 'Waiting', glyph: 'clock' }
}

/** How much runs: Tasks that hold an agent slot, and Crews at work on issues. */
export function runningLine(tasks: Task[], crews: Crew[]): string {
  const t = runningTasks(tasks).length
  const c = crews.filter((x) => x.status?.phase === 'Working').length
  if (!t && !c) return 'Nothing runs right now.'
  const tasksPart = `${t} ${t === 1 ? 'Task is' : 'Tasks are'} running`
  const crewsPart = `${c} ${c === 1 ? 'Crew works' : 'Crews work'} on issues`
  return `${tasksPart} and ${crewsPart}.`
}
