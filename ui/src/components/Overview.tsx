// The Overview area (docs/plans/done/ui-overhaul.md, wave 5, #495): one project at a
// glance, after Figma's 02 Dashboard and its UX review (R-008, R-009, R-010,
// R-016, R-017). Read only. Under the head, what waits on you in the project as
// a strip (R-009), then the headline numbers as Work draws them, the loop now
// as the Loop's rail, the agent slots as a meter (R-017), and the project's
// runs. Each part is the other areas' own: Needs you's items and their look,
// Work's Metric cards, the Loop's rail; a tile opens the Loop on its stage.

import { type MouseEvent } from 'react'
import type { FactoryHealth } from '../k8s/health'
import type { Trouble } from '../k8s/sources'
import type { Task } from '../k8s/types'
import { hrefFor, useNow, type UrlState } from '../lib/hooks'
import { plural } from '../model/describe'
import { waitingLine } from '../model/decisions'
import { currentStage, taskHeadline, taskKey } from '../model/factory'
import { formatDuration } from '../model/format'
import { loopStages, type LoopInput, type StageKey } from '../model/loop'
import type { Need } from '../model/needs'
import { projectRuns, slotMeter, STRIP_ITEMS, type Run } from '../model/overview'
import { cardStatus } from './factory/board'
import { HeadlineMetrics } from './Factory'
import { CheckIcon, ChevronRightIcon, FileTextIcon, LoopIcon } from './icons'
import { LoopRail } from './Loop'
import { lookOf, placeUrl } from './needItem'
import { PanelState } from './PanelState'
import { When } from './bits'
import { Badge, ButtonLink, Count } from './ui/kit'
import './overview.css'
import { useAdvanced } from '../lib/prefs'
import { capitalized, plainKind } from '../model/words'

/** Leaves an object page. */
const PLACE_ONLY = { ns: undefined, kind: undefined, name: undefined }

export interface OverviewProps {
  /** The project's name. */
  title: string
  namespace: string
  /** The project's Problems, Tasks, Units and Crews: the loop and the numbers. */
  data: LoopInput & { agents: { metadata: { name: string } }[] }
  /** What waits on a person in this project, longest first (projectNeeds). */
  needs: Need[]
  /** Every list Needs you reads has been read. */
  needsLoaded: boolean
  /** Every project's Tasks: the agent slots are shared. */
  allTasks: Task[]
  health?: FactoryHealth
  loaded: boolean
  /** The failed reads behind the project's parts. */
  troubles: Trouble[]
  setUrl: (next: Partial<UrlState>) => void
}

export function OverviewArea({
  title,
  namespace,
  data,
  needs,
  needsLoaded,
  allTasks,
  health,
  loaded,
  troubles,
  setUrl,
}: OverviewProps) {
  const now = useNow()
  const stages = loopStages(data)
  // The project's one count of what waits on a person: the items of the strip (decisions.ts, #568).
  const waiting = needs.length
  const runs = projectRuns(data.tasks)
  const meter = slotMeter(health?.agents, allTasks, data.tasks, now)
  const go = (next: Partial<UrlState>) => (e: MouseEvent) => {
    if (!plainClick(e)) return
    e.preventDefault()
    setUrl(next)
  }
  const loop = (tab?: StageKey) => ({ ...PLACE_ONLY, area: 'loop' as const, tab })
  return (
    <div className="shell-page overview">
      <header className="area-head">
        <div>
          <h1 className="area-title">How {title} is doing</h1>
          <p className="area-caption">
            {namespace} · {plural(data.crews.length, 'crew')} · {plural(data.agents.length, 'agent')} · now, as the
            resources say it
          </p>
        </div>
      </header>
      <PanelState loaded={loaded} troubles={troubles} loading="Loading the project…">
        <WaitingStrip items={needs} loaded={needsLoaded} go={go} />
        <HeadlineMetrics tasks={data.tasks} health={health} now={now} project />
        <section className="panel overview-loop" aria-labelledby="overview-loop">
          <div className="overview-head">
            <h2 className="type-title-s" id="overview-loop">
              The loop, now
            </h2>
            <span className="type-caption overview-sub">{waitingLine(waiting)}</span>
            <ButtonLink
              variant="ghost"
              size="s"
              className="overview-more"
              icon={<ChevronRightIcon size={14} />}
              href={hrefFor(loop())}
              onClick={go(loop())}
            >
              Open the Loop
            </ButtonLink>
          </div>
          <LoopRail stages={stages} onSelect={(key) => setUrl(loop(key))} />
          <p className="loop-return">
            <LoopIcon size={14} />
            <span>
              Dashed stages wait on a person; red means something in the stage failed. A stage opens the Loop on it.
            </span>
          </p>
        </section>
        <SlotsStrip meter={meter} go={go} />
        <RunsPanel runs={runs} now={now} go={go} />
      </PanelState>
    </div>
  )
}

type Go = (next: Partial<UrlState>) => (e: MouseEvent) => void

/**
 * What waits on you, first and full width (R-009): the oldest few items, each
 * with its look and age, opening its page over Decisions; then Open Decisions.
 */
function WaitingStrip({ items, loaded, go }: { items: Need[]; loaded: boolean; go: Go }) {
  const needsArea = { ...PLACE_ONLY, area: 'decisions' as const, tab: undefined }
  const rest = items.length - STRIP_ITEMS
  const [advanced] = useAdvanced()
  // The kind in words outside Advanced (#572, D1): "App webshop", "Part storefront".
  const kindOf = (kind: string) => (advanced ? kind : capitalized(plainKind(kind)))
  return (
    <section
      className={`overview-waiting${items.length ? ' overview-waiting-some' : ''}`}
      aria-labelledby="overview-waiting"
    >
      <div className="overview-head">
        <h2 className="type-title-s" id="overview-waiting">
          Waiting on you
        </h2>
        {items.length ? <Count n={items.length} /> : null}
        <ButtonLink
          variant="ghost"
          size="s"
          className="overview-more"
          icon={<ChevronRightIcon size={14} />}
          href={hrefFor(needsArea)}
          onClick={go(needsArea)}
        >
          Open Decisions
        </ButtonLink>
      </div>
      {items.length ? (
        <ul className="overview-waits">
          {items.slice(0, STRIP_ITEMS).map((item) => {
            const look = lookOf(item)
            const to = { ...PLACE_ONLY, area: 'decisions' as const, tab: undefined, ...placeUrl(item.place.to) }
            return (
              <li key={item.key} className={`overview-wait tone-${look.tone}`} data-need={item.key}>
                <span className="overview-wait-icon" aria-hidden="true">
                  {look.icon}
                </span>
                <a
                  className="overview-wait-title"
                  href={hrefFor(to)}
                  onClick={go(to)}
                  title={`${kindOf(item.kind)} ${item.name}: ${item.title}`}
                >
                  {kindOf(item.kind)} {item.name}: {item.title}
                </a>
                {item.since ? (
                  <span className="overview-wait-age type-mono-s">
                    <When at={item.since} />
                  </span>
                ) : null}
              </li>
            )
          })}
          {rest > 0 ? <li className="overview-wait-rest type-caption">and {rest} more in Decisions</li> : null}
        </ul>
      ) : !loaded ? (
        <p className="overview-clear" role="status">
          Reading what waits…
        </p>
      ) : (
        <p className="overview-clear">
          <CheckIcon size={16} />
          <span>Nothing in this project waits on you.</span>
        </p>
      )}
    </section>
  )
}

/** The agent slots as a meter (R-017): the factory's busy slots, and who of this project waits for one. */
function SlotsStrip({ meter, go }: { meter: ReturnType<typeof slotMeter>; go: Go }) {
  const factory = { ...PLACE_ONLY, area: 'health' as const, tab: undefined }
  const busy = meter.unlimited
    ? `${meter.busy} busy, no limit`
    : meter.max === undefined
      ? 'not read yet'
      : `${meter.busy} of ${meter.max} busy`
  return (
    <section className="panel overview-slots" aria-labelledby="overview-slots">
      <h2 className="type-title-s" id="overview-slots">
        Agent slots
      </h2>
      <span className="type-body-s overview-sub">{busy}</span>
      {meter.share !== undefined ? (
        <span
          className={`overview-meter${meter.share >= 1 ? ' overview-meter-full' : ''}`}
          role="meter"
          aria-label="Agent slots busy, across the factory"
          aria-valuemin={0}
          aria-valuemax={meter.max}
          aria-valuenow={Math.min(meter.busy, meter.max ?? meter.busy)}
        >
          <span style={{ width: `${Math.round(meter.share * 100)}%` }} />
        </span>
      ) : (
        <span className="overview-meter-none" />
      )}
      <a className="overview-slots-link type-body-s" href={hrefFor(factory)} onClick={go(factory)}>
        {meter.waitingHere
          ? `${plural(meter.waitingHere, 'Task')} of this project ${meter.waitingHere === 1 ? 'waits' : 'wait'} for a slot${
              meter.longestWaitMs !== undefined ? ` · ${formatDuration(meter.longestWaitMs)}` : ''
            }`
          : 'Nothing of this project waits for a slot'}
        <ChevronRightIcon size={14} />
      </a>
    </section>
  )
}

/** The project's runs: the Tasks that hold a slot or wait for one, as Run rows (R-016). */
function RunsPanel({ runs, now, go }: { runs: Run[]; now: number; go: Go }) {
  const work = { ...PLACE_ONLY, area: 'agents' as const, tab: 'work' }
  const running = runs.filter((r) => r.running).length
  return (
    <section className="panel overview-runs" aria-labelledby="overview-runs">
      <div className="overview-head">
        <h2 className="type-title-s" id="overview-runs">
          Runs
        </h2>
        <span className="type-caption overview-sub">
          {running} running · {runs.length - running} waiting for a slot
        </span>
        <ButtonLink
          variant="ghost"
          size="s"
          className="overview-more"
          icon={<ChevronRightIcon size={14} />}
          href={hrefFor(work)}
          onClick={go(work)}
        >
          Open the work in progress
        </ButtonLink>
      </div>
      {runs.length ? (
        <ul className="overview-run-list">
          {runs.map((run) => {
            const t = run.task
            const status = cardStatus(t, currentStage(t), now)
            const headline = taskHeadline(t).text || t.metadata.name
            const page = { ...PLACE_ONLY, ns: t.metadata.namespace, kind: 'Task', name: t.metadata.name }
            return (
              <li key={taskKey(t)} className="overview-run">
                <span className="overview-run-icon" aria-hidden="true">
                  <FileTextIcon size={16} />
                </span>
                <span className="overview-run-name type-mono-s">{t.metadata.name}</span>
                <a className="overview-run-title" href={hrefFor(page)} onClick={go(page)} title={headline}>
                  {headline}
                </a>
                <Badge tone={status.tone}>{status.label}</Badge>
                <span className="overview-run-time type-mono-s">
                  {run.since !== undefined ? formatDuration(Math.max(0, now - run.since)) : ''}
                </span>
              </li>
            )
          })}
        </ul>
      ) : (
        <p className="panel-note">Nothing of this project runs or waits for a slot.</p>
      )}
    </section>
  )
}

function plainClick(e: MouseEvent) {
  return e.button === 0 && !e.metaKey && !e.ctrlKey && !e.shiftKey && !e.altKey
}
