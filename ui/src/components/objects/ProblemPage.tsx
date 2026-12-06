// A Problem's page: the object header (its lifecycle, conditions, rounds as the
// timeline, its Units and what else it made, its repository and the pause
// buttons), then what it is (its idea, or that it is hand-written, its
// Domains, layout and preferences), then what its
// card shows: what needs you, with a one-click answer on each item, its
// rounds, prompts, issues and suggestions, and the prompt box; then its
// settings (autopilot, parallel, releases and their requests), which it
// changes with actions on. Its requests from GitHub show among its details.

import { useState } from 'react'
import type { ProblemWriter } from '../../k8s/problems'
import type { Agent, Problem, Unit } from '../../k8s/types'
import { describeProblem } from '../../model/problem'
import { ProblemBody, PauseButton, PauseRunsButton } from '../Problems'
import { plannerLimit } from './rows'
import { FormError } from '../problems/PromptForm'
import type { WriteError } from '../problems/errors'
import { ObjectHeader } from '../ObjectHeader'
import { ProblemSettings } from '../problems/ProblemSettings'
import { problemTimeline } from './rows'
import { problemsHref, pageHref, storyHref } from './links'
import '../problems.css'

export function ProblemPage({
  problem,
  agents,
  units = [],
  writer,
}: {
  problem: Problem
  agents: Agent[]
  /** The namespace's Units: its own are the ones that name it. */
  units?: Unit[]
  writer: ProblemWriter
}) {
  const ns = problem.metadata.namespace ?? ''
  const name = problem.metadata.name
  const view = describeProblem(problem, plannerLimit(agents, problem))
  const own = units.filter((u) => u.spec.problemRef?.name === name)
  // Its Units first, then whatever else its rounds made (Crews, and Units since gone).
  const made = [
    ...own.map((u) => ({ kind: 'Unit', name: u.metadata.name, note: u.status?.phase ?? 'no status yet' })),
    ...(problem.status?.created ?? []).filter(
      (c) => !(c.kind === 'Unit' && own.some((u) => u.metadata.name === c.name)),
    ),
  ]
  const spec = problem.spec
  const [pauseError, setPauseError] = useState<WriteError>()
  return (
    <div className="shell-page object-page">
      <ObjectHeader
        kind="Problem"
        name={problem.metadata.name}
        namespace={ns}
        title={spec.displayName}
        breadcrumb={[
          { label: `Project ${ns}`, href: storyHref(ns) },
          { label: 'Problems', href: problemsHref(ns) },
        ]}
        phase={problem.status?.phase}
        conditions={problem.status?.conditions ?? []}
        timeline={problemTimeline(problem)}
        childrenTitle="Its units, and what else it made"
        children={made.map((c) => ({ ...c, href: pageHref(ns, c.kind, c.name) }))}
        links={view.repositoryURL ? [{ href: view.repositoryURL, label: 'Its plans, in its repository' }] : []}
        actions={
          <>
            <PauseRunsButton namespace={ns} view={view} writer={writer} onError={setPauseError} />
            <PauseButton namespace={ns} view={view} writer={writer} onError={setPauseError} />
          </>
        }
        sections={{
          overview: (
            <>
              <section
                className={`panel problem problem-${view.phase.tone}`}
                aria-label={`Problem ${view.name}, its idea and rounds`}
              >
                <h2 className="panel-title small-title">{view.handWritten ? 'Hand-written' : 'The idea'}</h2>
                {view.handWritten ? (
                  <p className="panel-text">
                    It has no idea, so no planner runs: it and its units are written by hand.
                  </p>
                ) : null}
                {view.idea ? <p className="problem-idea">{view.idea}</p> : null}
                {spec.idea && spec.description ? <p className="panel-text">{spec.description}</p> : null}
                <dl className="facts">
                  <dt>Layout</dt>
                  <dd>
                    {spec.layout ?? 'the Project’s'}
                    <span className="muted small">
                      {' '}
                      ·{' '}
                      {(spec.layout ?? 'monorepo') === 'monorepo'
                        ? 'one repository for its units'
                        : 'a repository each'}
                    </span>
                  </dd>
                  <dt>Domains</dt>
                  <dd>
                    {spec.domainRefs?.length ? (
                      <ul className="object-list">
                        {spec.domainRefs.map((d) => (
                          <li key={d} className="mono">
                            <a href={pageHref(ns, 'Domain', d)}>{d}</a>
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
                {pauseError ? <FormError error={pauseError} /> : null}
                <ProblemBody view={view} namespace={ns} writer={writer} answering />
              </section>
              <ProblemSettings problem={problem} writer={writer} />
            </>
          ),
        }}
      />
    </div>
  )
}
