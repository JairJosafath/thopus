// The board's columns that sit off-screen, for the cue at its edge (#490):
// which stages scrolled out of view on each side, and how many Tasks each holds;
// and what each card says of its Task.

import type { Task } from '../../k8s/types'
import { agentBackAt, isFinal, type Column } from '../../model/factory'
import { formatClock } from '../../model/format'
import type { Actor, BadgeTone } from '../ui/kit'

/** A column as the board lays it out: where it starts and how wide it is, in the board's scroll space. */
export interface ColumnBox {
  key: string
  label: string
  count: number
  left: number
  width: number
}

export interface Overflow {
  /** The columns scrolled out on the left, nearest last. */
  before: ColumnBox[]
  /** The columns past the right edge, nearest first. */
  after: ColumnBox[]
}

/**
 * The columns more than half out of view of a board scrolled to `scrollLeft`
 * and `viewWidth` wide. A column cut by an edge but mostly in view counts as
 * shown: its head and cards can be read.
 */
export function overflowOf(columns: ColumnBox[], scrollLeft: number, viewWidth: number): Overflow {
  const right = scrollLeft + viewWidth
  const before: ColumnBox[] = []
  const after: ColumnBox[] = []
  for (const c of columns) {
    const middle = c.left + c.width / 2
    if (middle < scrollLeft) before.push(c)
    else if (middle > right) after.push(c)
  }
  return { before, after }
}

/** The cue's words: each hidden stage with its count, such as "Verifying 1 · Done 8". */
export function overflowLabel(columns: ColumnBox[]): string {
  return columns.map((c) => `${c.label} ${c.count}`).join(' · ')
}

/** The one status a board card shows, in Figma's Board card: a tone and a word or two. */
export interface CardStatus {
  tone: BadgeTone
  label: string
  /** Who acts on the Task now: an agent works it, or it waits on a person. */
  actor?: Actor
}

/**
 * A Task's status on its card: how it ended; else that it waits on a person,
 * on its agent's service, on a slot or a Standard change; else what runs.
 */
export function cardStatus(task: Task, column: Column, now: number): CardStatus {
  const phase = task.status?.phase
  if (phase === 'Merged') return { tone: 'ok', label: 'Merged' }
  if (phase === 'Approved') return { tone: 'ok', label: 'Approved' }
  if (phase === 'Failed') return { tone: 'error', label: 'Failed' }
  if (column === 'approval') return { tone: 'waiting', label: 'Needs you', actor: 'human' }
  const back = agentBackAt(task)
  if (back !== undefined) return { tone: 'waiting', label: `Agent back ${formatClock(back, now)}`, actor: 'agent' }
  switch (column) {
    case 'queued':
      return { tone: 'neutral', label: 'Queued' }
    case 'slot':
      return { tone: 'waiting', label: 'Waiting' }
    case 'blocked':
      return { tone: 'waiting', label: 'Blocked' }
    case 'checks': {
      const ci = task.status?.checks?.state
      if (ci && ci !== 'pending' && ci !== 'success') return { tone: 'error', label: 'CI failed' }
      return { tone: 'progress', label: 'CI running' }
    }
    default:
      return { tone: 'progress', label: 'Running', actor: 'agent' }
  }
}

/** The card's one meta line, after its status: the round, CI and review, and how long. */
export function cardMeta(task: Task, column: Column, maxRounds?: number): string[] {
  const parts = [`round ${task.status?.round ?? 0}${maxRounds ? `/${maxRounds}` : ''}`]
  if (isFinal(task.status?.phase)) return parts
  const ci = task.status?.checks?.state
  if (ci && column !== 'checks')
    parts.push(ci === 'success' ? 'CI passed' : ci === 'pending' ? 'CI running' : 'CI failed')
  const verdict = task.status?.review?.verdict
  if (verdict) parts.push(verdict === 'approve' ? 'approved' : 'changes asked')
  return parts
}
