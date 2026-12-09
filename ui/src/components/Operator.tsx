// The operator's homes (docs/plans/done/ui-v2-roles.md, step 5; #571), across all
// projects: Health (a sentence first, then each stuck thing with its one fix,
// everything healthy in one line, the agent slots drawn once and the last
// hour's charts folded under them), Agents & models (the agents and the
// models they run, the crews, the work in progress and the releases) and Cost
// & performance (how well the agents work, where the time goes and what their
// runs use). They took the place of the Work and Factory areas, whose
// addresses open them. Nodes, pods and namespaces show only in Advanced mode
// (D1).

import { useContext, useMemo } from 'react'
import { troublesOf, readOf, type Connection, type FactoryData, type Trouble } from '../k8s/sources'
import type { FactoryHealth } from '../k8s/health'
import { RESOURCES, type Task } from '../k8s/types'
import { SessionContext, useNow } from '../lib/hooks'
import { boardColumns, COLUMNS, factoryStats, runningTasks } from '../model/factory'
import { titleOf } from '../model/describe'
import { crewSummaries } from '../model/crews'
import {
  agentRows,
  agentsSentence,
  costSentence,
  healthReport,
  runsUsage,
  type Stuck,
  type StuckKind,
} from '../model/operatorHealth'
import { WORDS, kindWord } from '../model/words'
import { HealthDashboard } from './factory/Health'
import { SlotsPanel } from './factory/Slots'
import { TaskBoard } from './factory/TaskBoard'
import { CrewsPanel } from './factory/Crews'
import { ModelKeysPanel } from './factory/ModelKeys'
import { ReleasesPanel } from './factory/Releases'
import { ContextPanel } from './factory/ContextPanel'
import { MetricsPanel } from './factory/MetricsPanel'
import { ScoresPanel } from './factory/ScoresPanel'
import { TimePanel } from './factory/TimePanel'
import { TokensPanel } from './factory/TokensPanel'
import type { ObjectHref } from './Factory'
import { CheckIcon } from './icons'
import { PanelState } from './PanelState'
import { ReadTroubles } from './Status'
import { Tabs } from './ui/Tabs'
import { Badge } from './ui/kit'
import './factory.css'
import './operator.css'

/** What every operator home is given: the work of every project, and how its reads went. */
interface OperatorProps {
  data: FactoryData
  connection: Connection
  /** Opens a Task, by namespace/name. */
  onSelectTask: (key: string) => void
  /** An object's page. */
  pageHref: ObjectHref
  /** Advanced mode: Kubernetes shows (D1). */
  advanced: boolean
}

/** A home's head: its name and its sentence, the first thing read (principle P4). */
function Head({ title, sentence, tone }: { title: string; sentence: string; tone?: string }) {
  return (
    <header className="work-head op-head">
      <div className="type-overline work-eyebrow">All projects</div>
      <h1 className="work-title">{title}</h1>
      <p className={`op-sentence${tone ? ` op-sentence-${tone}` : ''}`} role="status">
        {sentence}
      </p>
    </header>
  )
}

/* Health. */

const KIND_LABEL: Record<StuckKind, string> = {
  credentials: 'Credentials',
  capacity: 'Capacity',
  git: 'Git host',
  runners: 'CI runners',
  deploy: 'Deploys',
  agents: 'Agents',
  factory: 'The factory',
}

export function HealthArea({
  data,
  connection,
  health,
  healthLoaded,
  healthTroubles,
  onSelectTask,
  pageHref,
  advanced,
}: OperatorProps & {
  health?: FactoryHealth
  healthLoaded: boolean
  healthTroubles: Trouble[]
}) {
  const now = useNow()
  const tasksLoaded = readOf(connection, RESOURCES.tasks)
  const report = useMemo(
    () =>
      healthReport({
        health,
        healthLoaded,
        tasks: data.tasks,
        tasksLoaded,
        units: data.units,
        crews: data.crews,
        now,
      }),
    [health, healthLoaded, data, tasksLoaded, now],
  )
  // The reads the stuck list is made of: a failure there may hide an item.
  const troubles = troublesOf(connection, RESOURCES.tasks, RESOURCES.units, RESOURCES.crews)
  return (
    <>
      <Head title={WORDS.health} sentence={report.sentence} tone={report.tone} />
      <div className="work op-health">
        <ReadTroubles troubles={[...troubles, ...healthTroubles]} />
        {report.stuck.length ? (
          <section className="panel op-stuck" aria-labelledby="op-stuck-title">
            <h2 className="panel-title" id="op-stuck-title">
              What is stuck
            </h2>
            <ol className="op-stuck-list">
              {report.stuck.map((s) => (
                <StuckItem key={s.key} item={s} advanced={advanced} pageHref={pageHref} onSelectTask={onSelectTask} />
              ))}
            </ol>
          </section>
        ) : null}
        {report.healthy ? (
          <p className="op-healthy">
            <CheckIcon size={16} aria-hidden="true" /> {report.healthy}
          </p>
        ) : null}
        <SlotsPanel
          tasks={data.tasks}
          count={report.slots}
          troubles={troublesOf(connection, RESOURCES.tasks)}
          health={health}
          now={now}
          advanced={advanced}
          onSelectTask={onSelectTask}
        />
        <details className="op-fold">
          <summary>
            {advanced
              ? 'The last hour, the nodes and each component'
              : 'The last hour: CPU, memory and the factory’s response time'}
          </summary>
          <HealthDashboard
            health={health}
            loaded={healthLoaded}
            troubles={healthTroubles}
            now={now}
            advanced={advanced}
          />
        </details>
      </div>
    </>
  )
}

function StuckItem({
  item,
  advanced,
  pageHref,
  onSelectTask,
}: {
  item: Stuck
  advanced: boolean
  pageHref: ObjectHref
  onSelectTask: (key: string) => void
}) {
  const page = item.page
  const href = page ? pageHref(page.ns, page.kind, page.name) : undefined
  const word = page ? (kindWord(page.kind) ?? (advanced ? page.kind : undefined)) : undefined
  return (
    <li className={`op-stuck-item op-stuck-${item.level}`}>
      <div className="op-stuck-head">
        <Badge tone={item.level === 'error' ? 'error' : 'waiting'}>{KIND_LABEL[item.kind]}</Badge>
        <span className="op-stuck-what">{item.what}</span>
      </div>
      <p className="op-stuck-fix">
        <span className="op-stuck-fix-label">Fix:</span> {item.fix}
        {href ? (
          <>
            {' '}
            <a href={href}>Open the {word ?? 'page'}</a>
          </>
        ) : page?.kind === 'Task' ? (
          <>
            {' '}
            <button type="button" className="link-button" onClick={() => onSelectTask(`${page.ns}/${page.name}`)}>
              Open it
            </button>
          </>
        ) : null}
      </p>
      {advanced && item.detail ? <p className="op-stuck-detail mono">{item.detail}</p> : null}
    </li>
  )
}

/* Agents & models. */

export function AgentsArea({ data, connection, onSelectTask, pageHref, advanced }: OperatorProps) {
  const now = useNow()
  const columns = useMemo(() => boardColumns(data.tasks), [data.tasks])
  const stats = useMemo(() => factoryStats(data.tasks, now), [data.tasks, now])
  const agents = useMemo(
    () => new Map(data.agents.map((a) => [`${a.metadata.namespace}/${a.metadata.name}`, a])),
    [data.agents],
  )
  const agentOf = (t: Task) => agents.get(`${t.metadata.namespace}/${t.spec.agentRef.name}`)
  const crews = useMemo(() => crewSummaries(data.crews, data.agents, data.tasks), [data])
  const rows = useMemo(() => agentRows(data.agents, data), [data])
  // The project an agent belongs to, by its title; Advanced mode names the namespace (D1).
  const projectTitle = (ns?: string) => {
    const project = data.projects.find((p) => p.metadata.namespace === ns)
    return advanced || !project ? ns : titleOf(project)
  }
  const troubles = (...resources: string[]) => troublesOf(connection, ...resources)
  const read = (...resources: string[]) => readOf(connection, ...resources)
  const running = runningTasks(data.tasks)
  // The Model keys tab, when the UI server takes them (ui.credentials, #614).
  const keySecrets = useContext(SessionContext)?.credentials ?? []
  return (
    <>
      <Head title={WORDS.agentsAndModels} sentence={agentsSentence(rows, data.crews.length)} />
      <div className="work">
        <Tabs
          label={WORDS.agentsAndModels}
          syncUrl
          className="work-tabs"
          tabs={[
            {
              id: 'agents',
              label: 'Agents',
              count: rows.length,
              panel: (
                <section className="panel" aria-labelledby="op-agents">
                  <h2 className="panel-title" id="op-agents">
                    Agents and their models
                  </h2>
                  <p className="panel-caption">
                    Each agent runs one program on one model; a crew names one to implement and one to review.
                  </p>
                  <PanelState
                    small
                    loaded={read(RESOURCES.agents) || rows.length > 0}
                    troubles={troubles(RESOURCES.agents)}
                    empty={!rows.length}
                    loading="Loading the agents…"
                    emptyText="No agents yet."
                  >
                    <table className="op-agents">
                      <thead>
                        <tr>
                          <th scope="col">Agent</th>
                          <th scope="col">Model</th>
                          <th scope="col">Program</th>
                          <th scope="col">Crews</th>
                          <th scope="col">Working now</th>
                        </tr>
                      </thead>
                      <tbody>
                        {rows.map((r) => {
                          const href = pageHref(r.agent.metadata.namespace ?? '', 'Agent', r.agent.metadata.name)
                          const name = r.agent.spec.displayName || r.agent.metadata.name
                          return (
                            <tr key={r.key}>
                              <th scope="row">
                                {href ? <a href={href}>{name}</a> : name}
                                <span className="op-agents-project">{projectTitle(r.agent.metadata.namespace)}</span>
                              </th>
                              <td data-label="Model">
                                <span className={r.agent.spec.model ? 'mono' : 'muted'}>{r.model}</span>
                              </td>
                              <td data-label="Program">{r.agent.spec.harness ?? 'claude-code'}</td>
                              <td data-label="Crews">{r.crews}</td>
                              <td data-label="Working now">{r.working || '–'}</td>
                            </tr>
                          )
                        })}
                      </tbody>
                    </table>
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
              id: 'work',
              label: 'Work in progress',
              count: COLUMNS.reduce((n, c) => n + columns[c.key].length, 0),
              panel: (
                <section className="panel" aria-labelledby="work-board">
                  <div className="panel-head">
                    <div>
                      <h2 className="panel-title" id="work-board">
                        Work in progress
                      </h2>
                      <p className="panel-caption">
                        Each piece of work moves left to right every round: an agent implements, CI checks, an agent
                        reviews. Open one for its page.
                      </p>
                    </div>
                    <p className="board-summary">
                      {stats.active} active · {running.length} working
                      {columns.approval.length
                        ? ` · ${columns.approval.length} ${columns.approval.length === 1 ? 'waits' : 'wait'} on a person`
                        : ''}
                    </p>
                  </div>
                  <PanelState
                    loaded={read(RESOURCES.tasks) || data.tasks.length > 0}
                    troubles={troubles(RESOURCES.tasks, RESOURCES.agents)}
                    empty={!data.tasks.length}
                    loading="Loading the work…"
                    emptyText="Nothing yet. Work shows up here as soon as it starts."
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
            ...(keySecrets.length ? [{ id: 'keys', label: 'Model keys', panel: <ModelKeysPanel /> }] : []),
          ]}
        />
      </div>
    </>
  )
}

/* Cost & performance. */

export function CostArea({ data, connection, pageHref }: OperatorProps) {
  const now = useNow()
  const stats = useMemo(() => factoryStats(data.tasks, now), [data.tasks, now])
  const usage = useMemo(() => runsUsage(data.tasks), [data.tasks])
  const troubles = (...resources: string[]) => troublesOf(connection, ...resources)
  const read = (...resources: string[]) => readOf(connection, ...resources)
  return (
    <>
      <Head title={WORDS.costAndPerformance} sentence={costSentence(stats, usage)} />
      <div className="work work-time">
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
        <ContextPanel tasks={data.tasks} loaded={read(RESOURCES.tasks)} troubles={troubles(RESOURCES.tasks)} />
      </div>
    </>
  )
}
