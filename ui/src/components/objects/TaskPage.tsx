// A Task's page: the object header (its stepper from Pending to Merged, with
// Blocked and Failed off the path; status.history as the timeline; its agent
// runs; its issue, pull request and follow-ups), then its rounds against the
// implementer's maxRounds, what its agent runs used and how often one handed
// off at the token limit, which runs did and at what sizes, and the agents'
// own words. Its tabs: Overview (rounds, the agents' words), Status, Activity
// (one timeline of its steps and agent runs beside its checks, review and
// evidence: TaskActivity, #491) and Related (issue, pull request, follow-ups).

import { LABEL_CREW, type Agent, type Task } from '../../k8s/types'
import { describeUsage, formatTokens } from '../../model/problem'
import { plural } from '../../model/describe'
import { followUpLinks, taskHeadline, taskRoles } from '../../model/factory'
import { taskNextStep } from '../../model/lifecycle'
import { useAdvanced } from '../../lib/prefs'
import { AgentName, OutsideLosses, UsageLine, When } from '../bits'
import { CommandLine, ObjectHeader, type OutLink } from '../ObjectHeader'
import { OwnRisk } from '../WhoActs'
import { ActorChip } from '../ui/kit'
import { pageHref, projectCrumb } from './links'
import { agentRuns } from './rows'
import { TaskActivity } from './TaskActivity'
import { taskEvents } from './taskEvents'
import { describeHandoffs } from '../../model/tokens'
import { ScoreTaskVerdicts, TaskScores } from './Scores'
import { TaskEnvironments } from './TestEnvironmentPages'
import { usePlain } from '../../lib/prefs'

export function TaskPage({ task, agents, tasks = [] }: { task: Task; agents: Agent[]; tasks?: Task[] }) {
  const say = usePlain()
  const ns = task.metadata.namespace ?? ''
  const name = task.metadata.name
  const status = task.status
  const headline = taskHeadline(task)
  const roles = taskRoles(task, agents)
  const implementer = agents.find(
    (a) => a.metadata.name === task.spec.agentRef.name && (a.metadata.namespace ?? '') === ns,
  )
  const crew = task.metadata.labels?.[LABEL_CREW]
  const unit = task.spec.unitRef?.name
  const problem = task.spec.problemRef?.name
  const limit = implementer?.spec.sessionTokenLimit
  const estimated = (status?.runs ?? []).filter((r) => r.costEstimated).length
  const usage = describeUsage(status?.costMilliUSD, status?.runsWithoutCost, status?.tokens, limit, estimated)

  const links: OutLink[] = []
  if (headline.url) links.push({ href: headline.url, label: `Issue #${headline.issue}` })
  if (status?.pullRequestURL) links.push({ href: status.pullRequestURL, label: `Pull request #${status.pullRequest}` })
  if (status?.checks?.url) links.push({ href: status.checks.url, label: `Checks: ${status.checks.state ?? 'unknown'}` })
  for (const f of followUpLinks(task)) links.push({ href: f.url, label: `Follow-up ${f.label}` })

  const all = agentRuns(task)
  const rounds = (
    <>
      <ScoreTaskVerdicts task={task} />
      <TaskOverview task={task} implementer={implementer} roles={roles} usage={usage} limit={limit} all={all} />
      <TaskEnvironments task={task} />
      <TaskScores task={task} tasks={tasks} />
    </>
  )

  return (
    <div className="shell-page object-page">
      <ObjectHeader
        kind="Task"
        name={name}
        namespace={ns}
        // A scoring Task's goal is the operator's own sentence, with kind names (#572); an issue's title is a person's.
        title={task.spec.score ? say(headline.text) : headline.text}
        breadcrumb={[
          projectCrumb(ns),
          ...(unit ? [{ label: `Unit ${unit}`, href: pageHref(ns, 'Unit', unit) }] : []),
          ...(problem ? [{ label: `Problem ${problem}`, href: pageHref(ns, 'Problem', problem) }] : []),
          ...(crew ? [{ label: `Crew ${crew}`, href: pageHref(ns, 'Crew', crew) }] : []),
          ...(task.spec.benchmark
            ? [
                {
                  label: `Benchmark ${task.spec.benchmark.benchmarkRef.name}`,
                  href: pageHref(ns, 'Benchmark', task.spec.benchmark.benchmarkRef.name),
                },
              ]
            : []),
          ...(task.spec.score
            ? [
                {
                  label: `Task ${task.spec.score.taskRef.name}`,
                  href: pageHref(ns, 'Task', task.spec.score.taskRef.name),
                },
              ]
            : []),
        ]}
        phase={status?.phase}
        conditions={status?.conditions ?? []}
        meta={
          <span className="task-meta">
            <ActorChip actor="agent" name={roles.implementer.title} />
            <span>
              Round {status?.round ?? 0}
              {implementer?.spec.maxRounds ? ` of ${implementer.spec.maxRounds}` : ''}
            </span>
            {task.metadata.creationTimestamp ? (
              <span>
                Started <When at={task.metadata.creationTimestamp} />
              </span>
            ) : null}
          </span>
        }
        childrenTitle="Agent runs"
        children={[]}
        childrenTab={null}
        tabCounts={{ activity: taskEvents(task).length }}
        links={links}
        next={taskNextStep(task)}
        sections={{ overview: rounds, activity: <TaskActivity task={task} agents={agents} /> }}
      />
    </div>
  )
}

function TaskOverview({
  task,
  implementer,
  roles,
  usage,
  limit,
  all,
}: {
  task: Task
  implementer?: Agent
  roles: ReturnType<typeof taskRoles>
  usage: ReturnType<typeof describeUsage>
  limit?: number
  all: ReturnType<typeof agentRuns>
}) {
  const ns = task.metadata.namespace ?? ''
  const name = task.metadata.name
  const status = task.status
  const [advanced] = useAdvanced()
  const handoffs = status?.tokens?.sessionHandoffs ?? 0
  // A Task that records its runs names the ones that handed off; an older one
  // has only the count, and the sizes in its events.
  const recorded = all.some((r) => r.recorded)
  const handedOff = all.filter((r) => r.handoffs?.length)
  return (
    <>
      <section className="panel" aria-labelledby="task-rounds">
        <h2 className="panel-title small-title" id="task-rounds">
          Rounds and agent runs
        </h2>
        <dl className="facts">
          <dt>Round</dt>
          <dd>
            {status?.round ?? 0}
            {implementer?.spec.maxRounds
              ? ` of ${implementer.spec.maxRounds}`
              : ' of the implementer’s maxRounds, not read yet'}
            {status?.reviewAttempts ? (
              <span className="muted"> · {plural(status.reviewAttempts, 'review attempt')} this round</span>
            ) : null}
          </dd>
          <dt>Implements</dt>
          <dd>
            <AgentName role={roles.implementer} />
          </dd>
          <dt>Reviews</dt>
          <dd>
            <AgentName role={roles.reviewer} />
          </dd>
          {roles.implementer.outside ? (
            <>
              <dt>Outside</dt>
              <dd>
                Its turns are offered on the issue to account{' '}
                <span className="mono">{roles.implementer.outside.account}</span>, which works outside the cluster; each
                run counts as one without cost.
              </dd>
            </>
          ) : null}
          <dt>Used</dt>
          <dd>{usage ? <UsageLine usage={usage} /> : <span className="muted">Nothing reported yet.</span>}</dd>
          <dt>Handoffs</dt>
          <dd>
            {handoffs
              ? `${plural(handoffs, 'time')} an agent run handed off to a fresh one at the token limit${limit ? ` of ${formatTokens(limit)}` : ''}`
              : 'No agent run handed off.'}
          </dd>
        </dl>
        {handedOff.length ? (
          <ul className="panel-text small">
            {handedOff.map((r) => (
              <li key={r.n}>
                Run {r.n} (round {r.round}, {r.role}) {describeHandoffs(r.handoffs ?? [])}.
              </li>
            ))}
          </ul>
        ) : null}
        {handoffs && !recorded ? (
          <>
            <p className="panel-text small">
              This counts the handoffs of all its runs together; thopus kept no record of which run handed off, or at
              how many tokens.
            </p>
            {advanced ? (
              <OwnRisk>
                <p className="panel-text small">Its events may still say, for as long as the cluster keeps them:</p>
                <CommandLine
                  command={`kubectl -n ${ns} get events --field-selector involvedObject.kind=Task,involvedObject.name=${name},reason=SessionHandedOff`}
                />
              </OwnRisk>
            ) : null}
          </>
        ) : null}
        {roles.implementer.outside ? (
          <>
            <h3 className="object-section">What its outside runs lose</h3>
            <OutsideLosses />
          </>
        ) : null}
      </section>

      {status?.review?.summary || status?.summary || status?.feedback ? (
        <section className="panel" aria-labelledby="task-words">
          <h2 className="panel-title small-title" id="task-words">
            In the agents’ words
          </h2>
          {status.review?.summary ? (
            <>
              <h3 className="object-section">The review{status.review.verdict ? `: ${status.review.verdict}` : ''}</h3>
              <pre className="pre">{status.review.summary}</pre>
            </>
          ) : null}
          {status.summary ? (
            <>
              <h3 className="object-section">The implementer’s account</h3>
              <pre className="pre">{status.summary}</pre>
            </>
          ) : null}
          {status.feedback ? (
            <>
              <h3 className="object-section">Feedback for the next round</h3>
              <pre className="pre">{status.feedback}</pre>
            </>
          ) : null}
        </section>
      ) : null}
    </>
  )
}
