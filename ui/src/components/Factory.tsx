// The Work area: is the factory healthy, what is it doing, where does the time
// go, and what needs a look. Across all projects; read-only. The headline
// numbers, then a one-line Needs a look strip, then tabs (docs/plans/done/ui-shell.md,
// step 2): Board, Crews, Releases, Time & tokens (with How well it works,
// docs/plans/done/measure-and-improve.md); the health and the agent
// slots are the Factory area's.

import { useMemo } from 'react'
import { troublesOf, readOf, type Connection, type FactoryData } from '../k8s/sources'
import type { FactoryHealth } from '../k8s/health'
import { RESOURCES, type Task } from '../k8s/types'
import { hrefFor, useNow } from '../lib/hooks'
import { boardColumns, COLUMNS, factoryStats, runningTasks, slotQueue } from '../model/factory'
import { attention } from '../model/attention'
import { formatDuration } from '../model/format'
import { crewSummaries } from '../model/crews'
import { AttentionPanel } from './factory/Attention'
import { TaskBoard } from './factory/TaskBoard'
import { CrewsPanel } from './factory/Crews'
import { ReleasesPanel } from './factory/Releases'
import { ContextPanel } from './factory/ContextPanel'
import { MetricsPanel } from './factory/MetricsPanel'
import { ScoresPanel } from './factory/ScoresPanel'
import { TimePanel } from './factory/TimePanel'
import { TokensPanel } from './factory/TokensPanel'
import { PanelState } from './PanelState'
import { Tabs } from './ui/Tabs'
import './factory.css'
import { Badge, MetricCard, type BadgeTone } from './ui/kit'

/** The page of an object, by namespace, kind and name; undefined for a kind without one. */
export type ObjectHref = (ns: string, kind: string, name: string) => string | undefined

export interface FactoryPageProps {
  data: FactoryData
  /** The reads behind the data: each panel says those of its kinds that failed. */
  connection: Connection
  health?: FactoryHealth
  healthLoaded: boolean
  /** Opens a Task, by namespace/name. */
  onSelectTask: (key: string) => void
  /** An object's page: Crews and Tasks link to theirs. */
  pageHref: ObjectHref
}

export function FactoryPage({ data, connection, health, healthLoaded, onSelectTask, pageHref }: FactoryPageProps) {
  const now = useNow()
  const stats = useMemo(() => factoryStats(data.tasks, now), [data.tasks, now])
  const columns = useMemo(() => boardColumns(data.tasks), [data.tasks])
  const items = useMemo(
    () =>
      attention({
        tasks: data.tasks,
        units: data.units,
        sessions: data.sessions,
        crews: data.crews,
        problems: data.problems,
        health,
        now,
      }),
    [data, health, now],
  )
  const agents = useMemo(
    () => new Map(data.agents.map((a) => [`${a.metadata.namespace}/${a.metadata.name}`, a])),
    [data.agents],
  )
  const agentOf = (t: Task) => agents.get(`${t.metadata.namespace}/${t.spec.agentRef.name}`)
  const crews = useMemo(() => crewSummaries(data.crews, data.agents, data.tasks), [data])
  const running = runningTasks(data.tasks)
  const troubles = (...resources: string[]) => troublesOf(connection, ...resources)
  const read = (...resources: string[]) => readOf(connection, ...resources)
  // The kinds only Needs a look reads: a failure there would hide its items.
  const attentionTroubles = troubles(RESOURCES.projects, RESOURCES.units, RESOURCES.sessions, RESOURCES.problems)

  return (
    <>
      <header className="work-head">
        <div className="work-head-main">
          <div className="type-overline work-eyebrow">All projects</div>
          <h1 className="work-title">
            The factory <OverallBadge health={health} loaded={healthLoaded} />
          </h1>
          <p className="work-desc">
            What it is working on, and where the time goes. Tasks from every project, live; health every 10 seconds.
          </p>
        </div>
      </header>
      <HeadlineMetrics tasks={data.tasks} health={health} now={now} />

      <div className="work">
        {items.length || attentionTroubles.length ? (
          <AttentionPanel items={items} troubles={attentionTroubles} onSelectTask={onSelectTask} />
        ) : null}

        <Tabs
          label="Work"
          syncUrl
          className="work-tabs"
          tabs={[
            {
              id: 'board',
              label: 'Board',
              count: COLUMNS.reduce((n, c) => n + columns[c.key].length, 0),
              panel: (
                <section className="panel" aria-labelledby="work-board">
                  <div className="panel-head">
                    <div>
                      <h2 className="panel-title" id="work-board">
                        Tasks
                      </h2>
                      <p className="panel-caption">
                        Each Task moves left to right every round: an agent implements, CI checks, an agent reviews.
                        Open one for its page.
                      </p>
                    </div>
                    <p className="board-summary">
                      {stats.active} active · {running.length} running
                      {columns.approval.length
                        ? ` · ${columns.approval.length} ${columns.approval.length === 1 ? 'waits' : 'wait'} on a person`
                        : ''}
                    </p>
                  </div>
                  <PanelState
                    loaded={read(RESOURCES.tasks) || data.tasks.length > 0}
                    troubles={troubles(RESOURCES.tasks, RESOURCES.agents)}
                    empty={!data.tasks.length}
                    loading="Loading the Tasks…"
                    emptyText="No Tasks yet. They show up here as soon as one is created."
                  >
                    <TaskBoard
                      columns={columns}
                      agentOf={agentOf}
                      now={now}
                      hrefOf={(t) => pageHref(t.metadata.namespace ?? '', 'Task', t.metadata.name)}
                    />
                  </PanelState>
                </section>
              ),
            },
            {
              id: 'crews',
              label: 'Crews',
              count: data.crews.length,
              panel: (
                <CrewsPanel
                  crews={crews}
                  loaded={read(RESOURCES.crews)}
                  troubles={troubles(RESOURCES.crews, RESOURCES.agents)}
                  onSelectTask={onSelectTask}
                  pageHref={pageHref}
                />
              ),
            },
            {
              id: 'releases',
              label: 'Releases',
              panel: (
                <ReleasesPanel
                  crews={data.crews}
                  units={data.units}
                  loaded={read(RESOURCES.crews)}
                  troubles={troubles(RESOURCES.crews, RESOURCES.units)}
                  pageHref={pageHref}
                />
              ),
            },
            {
              id: 'time',
              label: 'Time & tokens',
              panel: (
                <div className="work-time">
                  <MetricsPanel
                    tasks={data.tasks}
                    now={now}
                    loaded={read(RESOURCES.tasks)}
                    troubles={troubles(RESOURCES.tasks)}
                  />
                  <ScoresPanel tasks={data.tasks} loaded={read(RESOURCES.tasks)} troubles={troubles(RESOURCES.tasks)} />
                  <TimePanel stats={stats} />
                  <TokensPanel
                    tasks={data.tasks}
                    agents={data.agents}
                    loaded={read(RESOURCES.tasks, RESOURCES.agents)}
                    troubles={troubles(RESOURCES.tasks, RESOURCES.agents)}
                    pageHref={pageHref}
                  />
                  <ContextPanel
                    tasks={data.tasks}
                    loaded={read(RESOURCES.tasks)}
                    troubles={troubles(RESOURCES.tasks)}
                  />
                </div>
              ),
            },
          ]}
        />
      </div>
    </>
  )
}

/**
 * The headline numbers as Metric cards: Tasks under way, the agent slots, what
 * merged and the lead time. Work shows them for every project; a project's
 * Overview for its own Tasks, its slot card counting them against the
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

const OVERALL: Record<FactoryHealth['state'], [string, BadgeTone]> = {
  ok: ['Healthy', 'ok'],
  degraded: ['Unsteady', 'waiting'],
  down: ['Down', 'error'],
  unknown: ['Unknown', 'neutral'],
}

/** The factory's health in a word, linking to the Factory area that shows it. */
function OverallBadge({ health, loaded }: { health?: FactoryHealth; loaded: boolean }) {
  if (!loaded || !health) return <Badge tone="neutral">Checking…</Badge>
  const [label, tone] = OVERALL[health.state]
  return (
    <Badge
      tone={tone}
      role="status"
      href={hrefFor({ area: 'factory', tab: undefined, ns: undefined, kind: undefined, name: undefined })}
      title="The factory’s health, in the Factory area"
    >
      {label}
    </Badge>
  )
}
