// The Overview area (docs/plans/done/ui-overhaul.md, wave 5, #495): one project at a
// glance. These are its pure parts: what waits on a person in the project, the
// strip's few items, the runs, and the agent slots' meter. The numbers, the
// loop and the items themselves come from the models Work, the Loop and Needs
// you already use (factory.ts, loop.ts, needs.ts).

import type { AgentSlots } from '../k8s/health'
import type { Task } from '../k8s/types'
import { runningTasks, slotQueue, stageSince, taskKey, time } from './factory'
import type { Need } from './needs'
import { compareText } from './order'

/** How many items the Waiting on you strip shows; the rest are in Needs you. */
export const STRIP_ITEMS = 4

/** What waits on a person in one project, longest waiting first; an item that says no time goes last. */
export function projectNeeds(items: Need[], namespace: string | undefined): Need[] {
  return items
    .filter((i) => i.namespace === namespace)
    .sort((a, b) => (time(a.since) ?? Infinity) - (time(b.since) ?? Infinity) || compareText(a.key, b.key))
}

/** A run of the project: a Task that holds an agent slot, or waits for one. */
export interface Run {
  task: Task
  /** It holds a slot now; else it waits for one. */
  running: boolean
  /** Since when it is in its stage, for its clock. */
  since?: number
}

/**
 * The project's runs, as Figma's Live runs: the Tasks holding a slot, the one in
 * its stage longest first, then those waiting for one, in the order they get it.
 */
export function projectRuns(tasks: Task[]): Run[] {
  const running = runningTasks(tasks)
    .map((task) => ({ task, running: true, since: stageSince(task) }))
    .sort((a, b) => (a.since ?? Infinity) - (b.since ?? Infinity) || compareText(taskKey(a.task), taskKey(b.task)))
  const held = new Set(running.map((r) => taskKey(r.task)))
  const waiting = slotQueue(tasks)
    .filter((t) => !held.has(taskKey(t)))
    .map((task) => ({ task, running: false, since: stageSince(task) }))
  return [...running, ...waiting]
}

/** The agent slots' meter: the whole factory's, since the slots are shared by every project. */
export interface SlotMeter {
  /** Sandboxes running now, across the factory. */
  busy: number
  /** The most at once; undefined before the health is read, or with no limit. */
  max?: number
  unlimited: boolean
  /** Of busy out of max, 0 to 1; undefined without a max. */
  share?: number
  /** This project's Tasks waiting for a slot, and the longest wait. */
  waitingHere: number
  longestWaitMs?: number
}

export function slotMeter(agents: AgentSlots | undefined, all: Task[], here: Task[], now: number): SlotMeter {
  const busy = runningTasks(all).length
  const unlimited = Boolean(agents?.unlimited)
  const max = agents && !unlimited ? agents.maxSandboxes : undefined
  const queue = slotQueue(here)
  const first = time(queue[0]?.status?.slotWaitSince)
  return {
    busy,
    max,
    unlimited,
    share: max ? Math.min(1, busy / max) : undefined,
    waitingHere: queue.length,
    longestWaitMs: first === undefined ? undefined : Math.max(0, now - first),
  }
}
