// The Work area's Task board (#490, after Figma's 04 Work board): a column per
// stage, one row that scrolls sideways, a Board card per Task that links to its
// page. When columns sit off-screen, a fade at that edge and a cue above it say
// which stages and how many Tasks; the cue scrolls to them, and the board scrolls by
// keyboard once it has the focus.

import { useCallback, useEffect, useRef, useState, type ReactNode } from 'react'
import type { Agent, Task } from '../../k8s/types'
import { COLUMNS, isFinal, stageSince, taskHeadline, taskKey, taskSegments, type Column } from '../../model/factory'
import { formatDuration } from '../../model/format'
import { When } from '../bits'
import {
  AgentIcon,
  AlertIcon,
  CheckIcon,
  ChevronRightIcon,
  ClockIcon,
  CodeIcon,
  CpuIcon,
  EyeIcon,
  HumanIcon,
  ShieldCheckIcon,
  TerminalIcon,
  type IconProps,
} from '../icons'
import { Badge } from '../ui/kit'
import { cardMeta, cardStatus, overflowLabel, overflowOf, type ColumnBox, type Overflow } from './board'
import { usePlain } from '../../lib/prefs'

/** Each column's glyph, from Figma's Icon set. */
const COLUMN_ICON: Record<Column, (p: IconProps) => ReactNode> = {
  queued: ClockIcon,
  slot: CpuIcon,
  implement: CodeIcon,
  checks: TerminalIcon,
  review: EyeIcon,
  verify: ShieldCheckIcon,
  approval: HumanIcon,
  blocked: AlertIcon,
  done: CheckIcon,
}

/** The stages that wait on a person: their column is marked "you", as Figma's Review spec. */
const PERSON_COLUMNS = new Set<Column>(['approval'])

export function TaskBoard({
  columns,
  agentOf,
  now,
  hrefOf,
}: {
  columns: Record<Column, Task[]>
  agentOf: (t: Task) => Agent | undefined
  now: number
  hrefOf: (t: Task) => string | undefined
}) {
  const scroller = useRef<HTMLDivElement>(null)
  const [overflow, setOverflow] = useState<Overflow>({ before: [], after: [] })

  const measure = useCallback(() => {
    const el = scroller.current
    if (!el) return
    const boxes: ColumnBox[] = [...el.querySelectorAll<HTMLElement>('.board-col')].map((col) => ({
      key: col.dataset.stage ?? '',
      label: col.dataset.label ?? '',
      count: Number(col.dataset.count ?? 0),
      left: col.offsetLeft - el.offsetLeft,
      width: col.offsetWidth,
    }))
    // Without a layout (a test's DOM) every width is 0: nothing is hidden.
    if (!el.clientWidth) return setOverflow({ before: [], after: [] })
    const next = overflowOf(boxes, el.scrollLeft, el.clientWidth)
    setOverflow((prev) =>
      overflowLabel(prev.before) === overflowLabel(next.before) &&
      overflowLabel(prev.after) === overflowLabel(next.after)
        ? prev
        : next,
    )
  }, [])

  useEffect(() => {
    measure()
    const el = scroller.current
    if (!el || typeof ResizeObserver === 'undefined') return
    const ro = new ResizeObserver(measure)
    ro.observe(el)
    return () => ro.disconnect()
  }, [measure, columns])

  /** Scrolls the nearest hidden column on a side into view. */
  const reveal = (side: 'before' | 'after') => {
    const el = scroller.current
    const target = side === 'after' ? overflow.after[0] : overflow.before[overflow.before.length - 1]
    const col = target && el?.querySelector<HTMLElement>(`.board-col[data-stage="${target.key}"]`)
    col?.scrollIntoView({ behavior: 'smooth', block: 'nearest', inline: side === 'after' ? 'end' : 'start' })
  }

  return (
    <div className="board-frame">
      <div className="board-cues">
        {overflow.before.length ? (
          <button
            type="button"
            className="board-more board-more-before"
            onClick={() => reveal('before')}
            title="Scroll to the stages on the left"
          >
            <ChevronRightIcon size={14} className="board-more-back" />
            <span className="visually-hidden">More stages on the left: </span>
            {overflowLabel(overflow.before)}
          </button>
        ) : null}
        {overflow.after.length ? (
          <button
            type="button"
            className="board-more board-more-after"
            onClick={() => reveal('after')}
            title="Scroll to the stages on the right"
          >
            <span className="visually-hidden">More stages on the right: </span>
            {overflowLabel(overflow.after)}
            <ChevronRightIcon size={14} />
          </button>
        ) : null}
      </div>
      <div className="board-view">
        {overflow.before.length ? <span className="board-fade board-fade-before" aria-hidden="true" /> : null}
        {overflow.after.length ? <span className="board-fade board-fade-after" aria-hidden="true" /> : null}
        <div
          ref={scroller}
          className="board-scroll"
          // Scrolls by keyboard: the arrows move it once it has the focus.
          tabIndex={0}
          role="region"
          aria-label="Tasks by stage"
          onScroll={measure}
        >
          <div className="board" role="list">
            {COLUMNS.map((col) => {
              const Icon = COLUMN_ICON[col.key]
              const tasks = columns[col.key]
              const person = PERSON_COLUMNS.has(col.key)
              return (
                <div
                  key={col.key}
                  className={`board-col stage-${col.key}${person ? ' board-col-person' : ''}`}
                  role="listitem"
                  data-stage={col.key}
                  data-label={col.label}
                  data-count={tasks.length}
                >
                  <h3 className="board-head">
                    <Icon size={16} className="board-head-icon" />
                    <span className="board-head-label">{col.label}</span>
                    <span className="board-count">{tasks.length}</span>
                    {person ? (
                      <span className="board-you" title="These wait on a person">
                        you
                      </span>
                    ) : null}
                  </h3>
                  {tasks.map((t) => (
                    <TaskCard
                      key={taskKey(t)}
                      task={t}
                      column={col.key}
                      agent={agentOf(t)}
                      now={now}
                      href={hrefOf(t)}
                    />
                  ))}
                </div>
              )
            })}
          </div>
        </div>
      </div>
    </div>
  )
}

/** Figma's Board card: the Task's name, its issue or goal, one status and one meta line, its project and timeline. */
export function TaskCard({
  task,
  column,
  agent,
  now,
  href,
}: {
  task: Task
  column: Column
  agent?: Agent
  now: number
  /** The Task's page. */
  href?: string
}) {
  const phase = task.status?.phase
  const since = stageSince(task)
  const say = usePlain()
  const headline = taskHeadline(task)
  // A scoring Task's goal is the operator's own sentence, with kind names (#572); an issue's title is a person's.
  const title = task.spec.score ? say(headline.text) : headline.text
  const status = cardStatus(task, column, now)
  const meta = cardMeta(task, column, agent?.spec.maxRounds)
  const where = `${task.metadata.namespace} · ${task.spec.unitRef?.name ?? `app ${task.spec.problemRef?.name ?? ''}`}`
  const className = `task-card tone-${status.tone}${status.actor === 'human' ? ' is-person' : ''}${phase === 'Failed' ? ' is-failed' : ''}`
  return (
    <a className={className} href={href}>
      <span className="task-card-top">
        <span className="task-card-name" title={task.metadata.name}>
          {task.metadata.name}
        </span>
        {status.actor ? (
          <span className={`task-card-actor actor-${status.actor}`}>
            {status.actor === 'human' ? (
              <HumanIcon size={14} title="Waits on a person" />
            ) : (
              <AgentIcon size={14} title="An agent works it" />
            )}
          </span>
        ) : null}
      </span>
      {title ? (
        <span className="task-card-issue" title={title}>
          {title}
        </span>
      ) : null}
      <span className="task-card-meta">
        <Badge tone={status.tone}>{status.label}</Badge>
        <span className="task-card-detail" title={meta.join(' · ')}>
          {meta.join(' · ')}
          {' · '}
          {isFinal(phase) ? (
            <When at={task.status?.completedAt} />
          ) : since !== undefined ? (
            `for ${formatDuration(now - since)}`
          ) : (
            'not started'
          )}
        </span>
      </span>
      <span className="task-card-sub" title={where}>
        {where}
      </span>
      <MiniTimeline task={task} now={now} />
    </a>
  )
}

/** A thin bar of the Task's stages, proportional to their time. */
function MiniTimeline({ task, now }: { task: Task; now: number }) {
  const segments = taskSegments(task, now)
  if (!segments.length) return null
  const start = segments[0].start
  const total = Math.max(1, segments[segments.length - 1].end - start)
  return (
    <span className="mini-timeline" aria-hidden="true">
      {segments.map((s, i) => (
        <span
          key={i}
          className={`mini-seg stage-${s.stage}${s.current ? ' is-current' : ''}`}
          style={{ width: `${((s.end - s.start) / total) * 100}%` }}
        />
      ))}
    </span>
  )
}
