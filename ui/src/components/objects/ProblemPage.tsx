// A Problem's page, after Figma's frame 10, the Problem page (in Figma's working
// names): the object header with the Problem's round, cost and autopilot in
// a line, its Pause menu, and a banner with Resume while it is paused; then
// Overview in two columns. The main one: the planner's question as a callout
// with the prompt field to answer it, what needs you with a one-click answer
// on each item, its rounds as a timeline, what the planner made of it, the
// prompt field to steer it, what it is (its idea, Domains, layout and
// preferences) and its settings (autopilot, parallel, releases and their
// requests), which it changes with actions on. The side one: what it made,
// its prompts (the ones the next round takes marked) and its repository and
// cost. The Units tab holds its Units grouped by the repository they live in,
// with what each uses; the Context tab its open context as a graph
// (docs/plans/done/ontology.md, "The UI"). The Rounds tab holds its whole
// history, Related its children.

import { useContext, useMemo, useState, type ReactNode } from 'react'
import type { ProblemWriter } from '../../k8s/problems'
import type { Agent, Problem, Session, Unit } from '../../k8s/types'
import type { Trouble } from '../../k8s/sources'
import { UrlContext } from '../../lib/hooks'
import { repositoryGroups, unitsOf } from '../../model/units'
import { ProblemUnits } from '../problems/ProblemUnits'
import { ContextTab } from '../problems/ContextTab'
import { describeProblem, type ProblemView } from '../../model/problem'
import { problemNextStep } from '../../model/lifecycle'
import { planStory } from '../../model/story'
import { usePlanPhase } from '../problems/PlanOutside'
import { ProblemBody, PauseMenu, PausedBanner } from '../Problems'
import { plannerLimit } from './rows'
import { FormError } from '../problems/PromptForm'
import type { WriteError } from '../problems/errors'
import { ObjectHeader } from '../ObjectHeader'
import { ProblemSettings } from '../problems/ProblemSettings'
import { ProblemRounds } from '../problems/ProblemRounds'
import { ProblemAside } from '../problems/ProblemAside'
import { DeclinedTemplate } from '../problems/AnswerTemplate'
import { madeBy } from '../problems/made'
import { problemTimeline } from './rows'
import type { AppPlan } from './appPlan'
import { problemsHref, pageHref, projectCrumb } from './links'
import '../problems.css'
import { useAdvanced, usePlain } from '../../lib/prefs'

/** The header's line of facts: its round, cost and autopilot, and that it is paused. */
function metaLine(view: ProblemView): string {
  return [
    view.adopts
      ? 'from a repository'
      : view.handWritten
        ? 'hand-written'
        : view.round
          ? `round ${view.round}`
          : 'no round yet',
    view.usage?.cost,
    view.handWritten ? undefined : view.autopilot.label.toLowerCase(),
    view.paused ? (view.pauseRuns ? 'paused, runs too' : 'paused') : undefined,
  ]
    .filter(Boolean)
    .join(' · ')
}

export function ProblemPage({
  problem,
  agents,
  units = [],
  sessions = [],
  sessionTroubles = [],
  goes,
  waits,
  planned,
  adoption,
  remove,
  crews,
  releases,
  requests,
  written,
  writer,
}: {
  problem: Problem
  agents: Agent[]
  /** The namespace's Units: its own are the ones that name it. */
  units?: Unit[]
  /** The namespace's Sessions: who works on its Units now. */
  sessions?: Session[]
  /** Why the Sessions can't be read, if they can't: its Units then say nothing of who works on them. */
  sessionTroubles?: Trouble[]
  /** Where it goes (#994, WhereItGoes), above its settings. */
  goes?: ReactNode
  /** What waits for a person (#994, WhatWaits), after it. */
  waits?: ReactNode
  /** A round that a person's own AI plans, and who plans it (#962). */
  planned?: AppPlan
  /** The repository it was made from (#994, Adoption). */
  adoption?: ReactNode
  /** Its removal (#994, RemoveApp), the last. */
  remove?: ReactNode
  /** Its crews (#994, AppCrews), after that. */
  crews?: ReactNode
  /** Its releases on GitHub (#1046, ReleasesToGitHub), after its settings. */
  releases?: ReactNode
  /** Linear and Jira as a source of requests (#994, RequestSources), after its settings. */
  requests?: ReactNode
  /** How its code is written (#994, HowWritten), after its settings. */
  written?: ReactNode
  writer: ProblemWriter
}) {
  const ns = problem.metadata.namespace ?? ''
  const [advanced] = useAdvanced()
  const say = usePlain()
  const view = describeProblem(problem, plannerLimit(agents, problem))
  const made = madeBy(problem, units)
  // While its round is planned outside, that says more than the phase does (#962); a pause and a setup fault come first.
  const plan = view.paused || view.setupFault ? undefined : planned?.plan
  const now = usePlanPhase(plan, agents)
  const said = plan && planStory(plan)
  const next = said
    ? {
        text: `${said.now} ${said.next}`,
        ...(said.yours
          ? {
              page: {
                kind: 'Problem',
                name: problem.metadata.name,
                tab: 'overview',
                label: plan?.proposal ? 'Read the plan' : 'See what you can do',
              },
            }
          : { rest: true as const }),
      }
    : problemNextStep(problem, units)
  const spec = problem.spec
  const [pauseError, setPauseError] = useState<WriteError>()
  const groups = useMemo(() => repositoryGroups(problem, units, sessions), [problem, units, sessions])
  const own = useMemo(() => unitsOf(problem, units), [problem, units])
  const contextFiles = Math.max(problem.status?.contextFiles ?? 0, problem.status?.context?.length ?? 0)
  // The graph's selected node is the address's node=, so a Unit's page can link to it.
  const url = useContext(UrlContext)
  const node = url?.[0].node
  const selectNode = (id: string | undefined) => url?.[1]({ node: id }, true)
  const unitHref = (u: string) => pageHref(ns, 'Unit', u)
  return (
    <div className="shell-page object-page">
      <ObjectHeader
        kind="Problem"
        name={problem.metadata.name}
        namespace={ns}
        title={spec.displayName}
        breadcrumb={[projectCrumb(ns), { label: 'Problems', href: problemsHref(ns) }]}
        phase={problem.status?.phase}
        now={now ?? (view.adopts ? view.phase : undefined)}
        next={next}
        conditions={problem.status?.conditions ?? []}
        timeline={problemTimeline(problem)}
        childrenTitle="Its units, and what else it made"
        children={made.map((c) => ({
          kind: c.kind,
          name: c.name,
          href: pageHref(ns, c.kind, c.name),
          note: c.unit ? (c.unit.status?.phase ?? 'no status yet') : undefined,
        }))}
        links={view.repositoryURL ? [{ href: view.repositoryURL, label: 'Its plans, in its repository' }] : []}
        meta={metaLine(view)}
        headActions={
          view.paused ? undefined : <PauseMenu namespace={ns} view={view} writer={writer} onError={setPauseError} />
        }
        banner={
          <>
            {view.paused ? <PausedBanner namespace={ns} view={view} writer={writer} onError={setPauseError} /> : null}
            {pauseError ? <FormError error={pauseError} /> : null}
          </>
        }
        tabLabels={{ activity: 'Rounds' }}
        tabCounts={{ units: own.length, context: contextFiles }}
        sections={{
          units: (
            <ProblemUnits
              groups={groups}
              handWritten={view.handWritten}
              adopts={view.adopts}
              sessionTroubles={sessionTroubles}
              unitHref={unitHref}
              onContext={(u) => url?.[1]({ otab: 'context', node: `unit:${u}` }, true)}
            />
          ),
          context: (
            <ContextTab
              problem={problem}
              units={own}
              writer={writer}
              selected={node}
              onSelect={selectNode}
              unitHref={unitHref}
            />
          ),
          overview: (
            <div className="problem-page-grid">
              <div className="problem-page-main">
                {planned?.waits}
                {adoption}
                <ProblemBody
                  view={view}
                  namespace={ns}
                  writer={writer}
                  answering
                  rounds={<ProblemRounds view={view} />}
                />
                {problem.metadata.deletionTimestamp ? null : <DeclinedTemplate problem={problem} writer={writer} />}
                <section
                  className={`panel problem-card-panel problem problem-${view.phase.tone}`}
                  aria-label={`Problem ${view.name}, its idea`}
                >
                  <header className="problem-panel-head">
                    <h2 className="problem-panel-title">
                      {view.adopts ? 'From a repository' : view.handWritten ? 'Hand-written' : 'The idea'}
                    </h2>
                  </header>
                  {view.handWritten ? (
                    <p className="panel-text">
                      {view.adopts
                        ? `It was made for the repository ${view.adopts}, so no planner runs.`
                        : 'It has no idea, so no planner runs: it and its units are written by hand.'}
                    </p>
                  ) : null}
                  {view.idea ? <p className="problem-idea">{view.idea}</p> : null}
                  {spec.idea && spec.description ? <p className="panel-text">{spec.description}</p> : null}
                  <dl className="facts">
                    <dt>Layout</dt>
                    <dd>
                      {spec.layout ?? 'the project’s'}
                      <span className="muted small">
                        {' '}
                        ·{' '}
                        {(spec.layout ?? 'monorepo') === 'monorepo'
                          ? 'one repository for its units'
                          : 'a repository each'}
                      </span>
                    </dd>
                    <dt>{say('Domains')}</dt>
                    <dd>
                      {spec.domainRefs?.length ? (
                        <ul className="object-list">
                          {spec.domainRefs.map((d) => (
                            <li key={d} className="mono">
                              {advanced ? <a href={pageHref(ns, 'Domain', d)}>{d}</a> : d}
                            </li>
                          ))}
                        </ul>
                      ) : (
                        <span className="muted">None.</span>
                      )}
                    </dd>
                    {spec.preferences?.length ? (
                      <>
                        <dt>Preferences</dt>
                        <dd>
                          <ul className="object-list">
                            {spec.preferences.map((p) => (
                              <li key={p}>{p}</li>
                            ))}
                          </ul>
                        </dd>
                      </>
                    ) : null}
                  </dl>
                </section>
                {goes}
                {waits}
                {planned?.setting}
                {crews}
                <ProblemSettings problem={problem} writer={writer} />
                {releases}
                {requests}
                {written}
                {remove}
              </div>
              <ProblemAside view={view} problem={problem} made={made} namespace={ns} first={planned?.by} />
            </div>
          ),
        }}
      />
    </div>
  )
}
