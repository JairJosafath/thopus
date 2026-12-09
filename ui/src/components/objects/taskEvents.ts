// A Task's Activity as one timeline (#491, after Figma's Timeline event, 9:285):
// its status.history steps and its agent runs, oldest first, each as one of
// the event types the resources can produce.
//
// Figma draws six types. A Task records four of them, and this adds a fifth
// for a step that is none of them:
//   - Tool call: an agent run (status.runs, or one the history started);
//   - Question: a step that waits on a person (AwaitingApproval, or Blocked
//     on a Standard change);
//   - Result: the change merged, or a Benchmark run approved;
//   - Error: the Task failed, or a round was not accepted;
//   - Step: any other move along the lifecycle (app-only).
// Thought and Human message are not here: the Task keeps no live agent
// thoughts and no steering messages (the agents' own words are the
// Overview's, untimed), so the page shows neither.

import type { CheckStatus, Task, TaskTransition } from '../../k8s/types'
import type { BadgeTone } from '../ui/kitClasses'
import { describeTaskPhase } from '../../model/describe'
import { agentRuns, NOT_RUNNING as WAITING, type AgentRun } from './rows'

export type TaskEventType = 'tool' | 'question' | 'result' | 'error' | 'step'

export interface TaskEvent {
  key: string
  type: TaskEventType
  /** The event's label, in its type's colour: "Ran implement", "Failed", "Waits for your approval". */
  label: string
  at?: string
  /** For a history step: what the operator said about it. */
  message?: string
  /** For a history step: its phase, round and reason, as `Failed, round 3 · RoundsExhausted`. */
  step?: string
  /** For a history step: its phase and round without the reason, as `Failed, round 3` (outside Advanced, #572). */
  stepWords?: string
  /** For a history step that only waits (for a slot, the agent, its budget or an environment). */
  waiting?: boolean
  /** For a Tool call: the run. */
  run?: AgentRun
}

/** The words a step's line carries: its phase, round and reason. */
export function stepLine(h: TaskTransition): string {
  return `${stepWords(h)}${h.reason ? ` · ${h.reason}` : ''}`
}

/** A step's phase and round, without the reason only Advanced shows. */
export function stepWords(h: TaskTransition): string {
  return `${describeTaskPhase(h.phase).label}${h.round ? `, round ${h.round}` : ''}`
}

/** One history step as an event: what type it is and its label. */
export function stepEvent(h: TaskTransition, i: number): TaskEvent {
  const base = {
    key: `step-${i}`,
    at: h.at,
    message: h.message || undefined,
    step: stepLine(h),
    stepWords: stepWords(h),
  }
  if (h.phase === 'Failed') return { ...base, type: 'error', label: 'Failed' }
  if (h.reason === 'NextRound') {
    const before = (h.round ?? 0) - 1
    return { ...base, type: 'error', label: before > 0 ? `Round ${before} not accepted` : 'Round not accepted' }
  }
  if (h.phase === 'Merged') return { ...base, type: 'result', label: 'Merged' }
  if (h.phase === 'Approved') return { ...base, type: 'result', label: 'Approved, not merged' }
  if (h.phase === 'AwaitingApproval') return { ...base, type: 'question', label: 'Waits for your approval' }
  if (h.phase === 'Blocked') return { ...base, type: 'question', label: 'Waits for a Standard change' }
  const phase = describeTaskPhase(h.phase).label
  if (h.reason && WAITING.has(h.reason)) return { ...base, type: 'step', label: `${phase} · waiting`, waiting: true }
  return { ...base, type: 'step', label: phase }
}

/** An agent run as a Tool call event. */
export function runEvent(r: AgentRun): TaskEvent {
  return {
    key: `run-${r.n}`,
    type: 'tool',
    label: `${r.current ? 'Running' : 'Ran'} ${r.role}`,
    at: r.at,
    run: r,
  }
}

/**
 * The Task's steps and runs, oldest first. A run the history started (the
 * Task recorded none) sits at the step that started it and takes that step's
 * place, unless the step says more than its phase (a round not accepted),
 * when the run follows it; a recorded run sits where it ended. On the same instant a step comes
 * before a run.
 */
export function taskEvents(task: Task): TaskEvent[] {
  const history = task.status?.history ?? []
  const runs = agentRuns(task)
  // The steps a run took the place of: a run that the Task did not record
  // starts at a step's time, in the role that step's phase runs.
  const startedBy = new Set(runs.filter((r) => !r.recorded).map((r) => r.at))
  // A step that says more than its phase (a round not accepted) stays, before the run.
  const steps = history
    .map((h, i) => stepEvent(h, i))
    .filter((e, i) => !(e.type === 'step' && startedBy.has(history[i].at) && runsAgent(history[i])))
  const all = [...steps, ...runs.map(runEvent)]
  const order = (e: TaskEvent) => (e.at ? Date.parse(e.at) : Number.POSITIVE_INFINITY)
  return all
    .map((e, i) => ({ e, i }))
    .sort((a, b) => order(a.e) - order(b.e) || a.i - b.i)
    .map(({ e }) => e)
}

/** Whether the step's phase runs an agent (and it doesn't only wait). */
function runsAgent(h: TaskTransition): boolean {
  if (h.reason && WAITING.has(h.reason)) return false
  return h.phase === 'Implementing' || h.phase === 'Reviewing' || h.phase === 'Verifying'
}

/** How many events the timeline shows before "Show earlier events". */
export const RECENT_EVENTS = 20

/** The events the timeline shows: all, or the newest `RECENT_EVENTS`, and how many it hides. */
export function recentEvents(events: TaskEvent[], all: boolean): { shown: TaskEvent[]; hidden: number } {
  if (all || events.length <= RECENT_EVENTS) return { shown: events, hidden: 0 }
  return { shown: events.slice(-RECENT_EVENTS), hidden: events.length - RECENT_EVENTS }
}

export function formatElapsed(ms: number): string {
  const s = Math.max(0, Math.floor(ms / 1000))
  const h = Math.floor(s / 3600)
  const m = Math.floor((s % 3600) / 60)
  const ss = String(s % 60).padStart(2, '0')
  return h ? `${h}:${String(m).padStart(2, '0')}:${ss}` : `${m}:${ss}`
}

/** A check state as a badge's tone and words. */
export function checksBadge(state: CheckStatus['state']): { tone: BadgeTone; label: string } {
  switch (state) {
    case 'success':
      return { tone: 'ok', label: 'Passed' }
    case 'failure':
      return { tone: 'error', label: 'Failed' }
    case 'error':
      return { tone: 'error', label: 'Errored' }
    case 'pending':
      return { tone: 'progress', label: 'Running' }
    default:
      return { tone: 'neutral', label: state ? state : 'Not reported' }
  }
}

/** A review or verification verdict as a badge's tone and words. */
export function verdictBadge(verdict: string | undefined): { tone: BadgeTone; label: string } {
  switch (verdict?.toLowerCase()) {
    case 'approve':
    case 'approved':
    case 'pass':
    case 'passed':
      return { tone: 'ok', label: 'Approved' }
    case 'changes':
    case 'fail':
    case 'failed':
      return { tone: 'error', label: verdict?.toLowerCase() === 'changes' ? 'Changes asked' : 'Failed' }
    default:
      return { tone: 'neutral', label: verdict ? verdict : 'No verdict yet' }
  }
}
