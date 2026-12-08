// The agent slots, drawn once (audit finding 5; #571): one number, how many
// are held of how many, then who holds one now and who waits for one. With
// Advanced mode on, each holder's sandbox pod too.

import type { FactoryHealth, PodHealth } from '../../k8s/health'
import { slotsCaption } from '../../model/slots'
import { slotsNumber, type SlotCount } from '../../model/operatorHealth'
import type { Task } from '../../k8s/types'
import { currentStage, runningTasks, slotQueue, stageLabel, taskKey, type Stage } from '../../model/factory'
import { formatBytes, formatDuration } from '../../model/format'
import type { Trouble } from '../../k8s/sources'
import { PanelState } from '../PanelState'
import './health.css'

export function SlotsPanel({
  tasks,
  count,
  troubles,
  health,
  now,
  advanced = false,
  onSelectTask,
}: {
  tasks: Task[]
  /** The slots in one number. */
  count: SlotCount
  /** The failed read of Tasks. */
  troubles?: Trouble[]
  health?: FactoryHealth
  now: number
  /** Advanced mode: each holder's sandbox pod (D1). */
  advanced?: boolean
  onSelectTask: (key: string) => void
}) {
  const running = runningTasks(tasks)
  const queue = slotQueue(tasks)
  const sandboxes = new Map(
    (health?.agents.sandboxes ?? []).map(
      (s) => [`${s.namespace}/${s.task}`, s] as [string, PodHealth & { task: string }],
    ),
  )
  return (
    <section className="panel slots-panel" aria-labelledby="slots-title">
      <div className="slots-top">
        <h2 className="dash-panel-title" id="slots-title">
          Agent slots
        </h2>
        <span className="slots-number">{slotsNumber(count)}</span>
      </div>
      <p className="slots-caption">{slotsCaption(health?.agents, advanced)}</p>
      <PanelState small loaded={count.loaded} troubles={troubles} loading="Loading the work…" empty={!tasks.length}>
        <h3 className="slots-head type-overline">Working</h3>
        {running.length ? (
          <ul className="slot-list">
            {running.map((t) => {
              const pod = advanced ? sandboxes.get(taskKey(t)) : undefined
              return (
                <li key={taskKey(t)}>
                  <button type="button" className="link-button" onClick={() => onSelectTask(taskKey(t))}>
                    {t.metadata.name}
                  </button>
                  <span className="slot-meta">
                    {stageLabel(currentStage(t) as Stage).toLowerCase()}
                    {pod
                      ? ` · ${pod.phase}${pod.memoryBytes !== undefined ? `, ${formatBytes(pod.memoryBytes)}` : ''}`
                      : ''}
                  </span>
                </li>
              )
            })}
          </ul>
        ) : (
          <p className="panel-note">No agent is working.</p>
        )}
        <h3 className="slots-head type-overline">Waiting</h3>
        {queue.length ? (
          <ol className="slot-list">
            {queue.map((t) => (
              <li key={taskKey(t)}>
                <button type="button" className="link-button" onClick={() => onSelectTask(taskKey(t))}>
                  {t.metadata.name}
                </button>
                <span className="slot-meta">
                  waits {formatDuration(now - Date.parse(t.status?.slotWaitSince ?? ''))}
                </span>
              </li>
            ))}
          </ol>
        ) : (
          <p className="panel-note">Nothing is waiting for a slot.</p>
        )}
      </PanelState>
    </section>
  )
}
