// A Task's Activity tab (#491), after Figma's 03 Run detail: the timeline of
// its steps and agent runs (taskEvents.ts) on the left, and beside it what
// they came to: its checks, its review and verification, and the evidence (its
// branch, pull request and follow-ups). On a narrow page the cards fall under
// the timeline.

import { useState, type ReactNode } from 'react'
import type { Agent, Task } from '../../k8s/types'
import { useNow } from '../../lib/hooks'
import { formatCost, formatTokens } from '../../model/problem'
import { plural } from '../../model/describe'
import { followUpLinks } from '../../model/factory'
import { describeHandoffs, describeRunContext, totalTokens } from '../../model/tokens'
import { OutsideMark, Said, When } from '../bits'
import {
  AlertIcon,
  CheckIcon,
  ClockIcon,
  ExternalLinkIcon,
  MessageIcon,
  PullRequestIcon,
  RepoIcon,
  TerminalIcon,
} from '../icons'
import { Badge, Button } from '../ui/kit'
import { checksBadge, formatElapsed, recentEvents, taskEvents, verdictBadge, type TaskEvent } from './taskEvents'
import './task.css'
import { useAdvanced } from '../../lib/prefs'

export function TaskActivity({ task, agents }: { task: Task; agents: Agent[] }) {
  return (
    <div className="task-activity-wrap">
      <div className="task-activity">
        <TaskTimeline task={task} agents={agents} />
        <div className="task-rail">
          <ChecksCard task={task} />
          <ReviewCard task={task} />
          <EvidenceCard task={task} />
        </div>
      </div>
    </div>
  )
}

/** The timeline: the newest events, with the earlier ones a click away. */
export function TaskTimeline({ task, agents }: { task: Task; agents: Agent[] }) {
  const [all, setAll] = useState(false)
  const events = taskEvents(task)
  const { shown, hidden } = recentEvents(events, all)
  return (
    <section className="panel task-stream" aria-labelledby="task-timeline">
      <h2 className="object-section" id="task-timeline">
        Timeline
      </h2>
      {hidden ? (
        <div className="task-earlier">
          <Button variant="ghost" size="s" onClick={() => setAll(true)}>
            Show {plural(hidden, 'earlier event')}
          </Button>
        </div>
      ) : null}
      {shown.length ? (
        <ol className="task-events">
          {shown.map((e) => (
            <TimelineEvent key={e.key} event={e} task={task} agents={agents} />
          ))}
        </ol>
      ) : (
        <p className="muted small">Nothing has happened yet.</p>
      )}
    </section>
  )
}

const ICONS: Record<TaskEvent['type'], ReactNode> = {
  tool: <TerminalIcon size={14} />,
  question: <MessageIcon size={14} />,
  result: <PullRequestIcon size={14} />,
  error: <AlertIcon size={14} />,
  step: <span className="task-event-dot" />,
}

/** Figma's Timeline event: an icon on the line, the label and time, then what happened. */
function TimelineEvent({ event: e, task, agents }: { event: TaskEvent; task: Task; agents: Agent[] }) {
  const icon = e.type === 'step' && e.waiting ? <ClockIcon size={14} /> : ICONS[e.type]
  return (
    <li className={`task-event task-event-${e.type}${e.waiting ? ' task-event-waiting' : ''}`}>
      <span className="task-event-icon" aria-hidden="true">
        {icon}
      </span>
      <div className="task-event-body">
        <div className="task-event-head">
          <span className="task-event-label">
            {e.label}
            {e.run ? <span className="task-event-run">run {e.run.n}</span> : null}
          </span>
          {e.at ? (
            <span className="task-event-at">
              {e.run?.current && !e.run.outsideTurn ? (
                <>
                  running · <Elapsed since={e.at} />
                </>
              ) : (
                <When at={e.at} />
              )}
            </span>
          ) : null}
        </div>
        {e.run ? <RunBody event={e} task={task} agents={agents} /> : <StepBody event={e} />}
      </div>
    </li>
  )
}

function StepBody({ event: e }: { event: TaskEvent }) {
  const [advanced] = useAdvanced()
  return (
    <>
      {e.message ? (
        <p className="task-event-text">
          <Said text={e.message} />
        </p>
      ) : null}
      {/* The condition's reason is Advanced's (#572, D1). */}
      <span className="task-event-step">{advanced ? e.step : e.stepWords}</span>
    </>
  )
}

/** A run: its round, role and Agent, then what it used, when the Task recorded it. */
function RunBody({ event: e, task, agents }: { event: TaskEvent; task: Task; agents: Agent[] }) {
  const r = e.run!
  const ns = task.metadata.namespace ?? ''
  const account = agents.find((a) => a.metadata.name === r.agent && (a.metadata.namespace ?? '') === ns)?.spec.external
    ?.account
  const recorded = r.recorded ? task.status?.runs?.[r.n - 1] : undefined
  const tokens = totalTokens(recorded?.tokens)
  const context = describeRunContext(recorded?.context)
  const used = [
    recorded?.model,
    recorded?.approach ? `${recorded.approach} approach` : undefined,
    tokens ? `${formatTokens(tokens)} tokens` : undefined,
    recorded?.costMilliUSD !== undefined ? formatCost(recorded.costMilliUSD) : undefined,
  ].filter(Boolean)
  return (
    <>
      <p className="task-event-text">
        round {r.round}, {r.role} by {r.agent}
        {r.outside ? <OutsideMark account={account} /> : null} ·{' '}
        {r.outsideTurn ? `${r.outsideTurn}, since` : r.recorded ? 'ended' : 'started'} <When at={r.at} full />
        {r.current && !r.outsideTurn ? ' · running now' : ''}
        {r.outside && r.recorded ? ' · no cost recorded' : ''}
        {r.costEstimated ? ' · cost estimated from tokens' : ''}
        {r.handoffs?.length ? ` · ${describeHandoffs(r.handoffs)}` : ''}
      </p>
      {used.length ? <code className="task-event-code">{used.join(' · ')}</code> : null}
      {context ? (
        <p
          className="task-event-text muted small"
          title="What its first session held before the agent did anything. The first turn is measured; the harness’s own share is the first turn less the prompt at four bytes a token, an estimate."
        >
          Context: {context}
        </p>
      ) : null}
    </>
  )
}

/** How long a run has run, as m:ss or h:mm:ss, ticking with the page's clock. */
export function Elapsed({ since }: { since: string }) {
  const now = useNow()
  const start = Date.parse(since)
  return <time dateTime={since}>{Number.isNaN(start) ? '' : formatElapsed(now - start)}</time>
}

function Card({ id, title, aside, children }: { id: string; title: string; aside?: ReactNode; children: ReactNode }) {
  return (
    <section className="panel task-card" aria-labelledby={id}>
      <div className="task-card-head">
        <h2 className="task-card-title" id={id}>
          {title}
        </h2>
        {aside}
      </div>
      {children}
    </section>
  )
}

function ChecksCard({ task }: { task: Task }) {
  const checks = task.status?.checks
  const badge = checksBadge(checks?.state)
  return (
    <Card id="task-checks" title="Checks" aside={checks?.state ? <Badge tone={badge.tone}>{badge.label}</Badge> : null}>
      {checks?.state ? (
        <ul className="task-card-list">
          {checks.commit ? (
            <li>
              On commit <span className="mono">{checks.commit.slice(0, 7)}</span>
            </li>
          ) : null}
          {checks.url ? (
            <li>
              <a href={checks.url} target="_blank" rel="noreferrer">
                Open the check run <ExternalLinkIcon size={12} />
              </a>
            </li>
          ) : null}
        </ul>
      ) : (
        <p className="muted small">No checks reported yet: they run once the agent pushes.</p>
      )}
    </Card>
  )
}

function ReviewCard({ task }: { task: Task }) {
  const status = task.status
  const review = status?.review
  const verification = status?.verification
  const badge = verdictBadge(review?.verdict)
  return (
    <Card
      id="task-review"
      title="Review"
      aside={review?.verdict ? <Badge tone={badge.tone}>{badge.label}</Badge> : null}
    >
      {review?.verdict ? null : <p className="muted small">The reviewer has not given a verdict yet.</p>}
      {status?.reviewAttempts ? (
        <p className="task-card-text">{plural(status.reviewAttempts, 'review attempt')} this round</p>
      ) : null}
      {review?.open?.length ? (
        <>
          <h3 className="task-card-sub">Left open for a person</h3>
          <ul className="task-card-list">
            {review.open.map((o) => (
              <li key={o.criterion}>
                {o.criterion}
                {o.why ? <span className="muted"> · {o.why}</span> : null}
              </li>
            ))}
          </ul>
        </>
      ) : null}
      {task.spec.verifierRef ? (
        <>
          <h3 className="task-card-sub">Verification</h3>
          {verification?.verdict ? (
            <>
              <Badge tone={verdictBadge(verification.verdict).tone}>{verdictBadge(verification.verdict).label}</Badge>
              {verification.open?.length ? (
                <ul className="task-card-list">
                  {verification.open.map((o) => (
                    <li key={o.criterion}>
                      {o.criterion}
                      {o.why ? <span className="muted"> · {o.why}</span> : null}
                    </li>
                  ))}
                </ul>
              ) : null}
            </>
          ) : (
            // The UX review: a verifier that has not run is status text, not a link.
            <p className="task-card-status">
              <ClockIcon size={14} /> Verifier {task.spec.verifierRef.name}: runs once the reviewer approves
            </p>
          )}
        </>
      ) : null}
    </Card>
  )
}

function EvidenceCard({ task }: { task: Task }) {
  const status = task.status
  const size = status?.pullRequestSize
  const follow = followUpLinks(task)
  const any = status?.branch || status?.pullRequestURL || follow.length
  return (
    <Card id="task-evidence" title="Evidence">
      {any ? (
        <ul className="task-card-list task-evidence">
          {status?.branch ? (
            <li>
              <RepoIcon size={14} /> <span className="mono">{status.branch}</span>
            </li>
          ) : null}
          {status?.pullRequestURL ? (
            <li>
              <PullRequestIcon size={14} />{' '}
              <a href={status.pullRequestURL} target="_blank" rel="noreferrer">
                PR #{status.pullRequest}
                {size?.additions !== undefined || size?.deletions !== undefined
                  ? ` · +${size?.additions ?? 0} −${size?.deletions ?? 0}`
                  : ''}{' '}
                <ExternalLinkIcon size={12} />
              </a>
            </li>
          ) : null}
          {follow.map((f) => (
            <li key={f.url}>
              <CheckIcon size={14} />{' '}
              <a href={f.url} target="_blank" rel="noreferrer">
                Filed {f.label} <ExternalLinkIcon size={12} />
              </a>
            </li>
          ))}
        </ul>
      ) : (
        <p className="muted small">No branch or pull request yet.</p>
      )}
    </Card>
  )
}
