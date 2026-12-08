// The headline numbers a project's Overview shows, and the type of an object's
// link the factory's panels take. The Work area that showed them for every
// project became the operator's homes (components/Operator.tsx, #571).

import { useMemo } from 'react'
import type { FactoryHealth } from '../k8s/health'
import type { Task } from '../k8s/types'
import { factoryStats, runningTasks, slotQueue } from '../model/factory'
import { formatDuration } from '../model/format'
import './factory.css'
import { MetricCard } from './ui/kit'

/** The page of an object, by namespace, kind and name; undefined for a kind without one. */
export type ObjectHref = (ns: string, kind: string, name: string) => string | undefined

/**
 * The headline numbers as Metric cards: Tasks under way, the agent slots, what
 * merged and the lead time, for a project's Overview: its own Tasks, its slot card counting them against the
 * factory's shared slots.
 */
export function HeadlineMetrics({
  tasks,
  health,
  now,
  project = false,
}: {
  tasks: Task[]
  health?: FactoryHealth
  now: number
  /** The Tasks are one project's. */
  project?: boolean
}) {
  const stats = useMemo(() => factoryStats(tasks, now), [tasks, now])
  const running = runningTasks(tasks)
  const maxSlots = health?.agents.maxSandboxes
  const queued = slotQueue(tasks).length
  return (
    <div className="work-metrics" role="group" aria-label="The headline numbers">
      <MetricCard label="Active tasks" value={stats.active} detail={`of ${stats.total} Tasks`} />
      <MetricCard
        label="Agent slots"
        value={
          maxSlots === undefined
            ? '–'
            : health?.agents.unlimited
              ? `${running.length}`
              : `${running.length} / ${maxSlots}`
        }
        delta={queued ? { text: `${queued} waiting`, tone: 'neutral' } : undefined}
        detail={
          maxSlots === undefined
            ? 'Not read yet'
            : health?.agents.unlimited
              ? project
                ? "this project's running; no limit is set"
                : 'running; no limit is set'
              : project
                ? "this project's running, of the most the factory allows"
                : 'running of the most the factory allows'
        }
      />
      <MetricCard
        label="Merged"
        value={stats.merged}
        detail={
          stats.successRate === undefined
            ? 'None finished yet'
            : `${Math.round(stats.successRate * 100)}% of the finished Tasks`
        }
      />
      <MetricCard
        label="Lead time"
        value={stats.medianLeadMs === undefined ? '–' : formatDuration(stats.medianLeadMs)}
        detail="median, from start to merge"
      />
    </div>
  )
}
