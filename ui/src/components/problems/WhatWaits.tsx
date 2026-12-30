// What waits for a person, on an app (#994): the rules in words for everybody, and their form for who may change
// the project's settings. Saying what waits decides who guards the app, so it takes more than the right to act.

import type { CrewWriter } from '../../k8s/crews'
import type { ProblemWriter } from '../../k8s/problems'
import type { SettingsWriter } from '../../k8s/settings'
import type { Agent, Crew, Problem, Project, Task, Unit } from '../../k8s/types'
import { crewsOf } from '../../model/approvalOutlook'
import { dependencyFiles } from '../../model/approvalRules'
import { appOutlook } from '../../model/changeRules'
import { titleOf } from '../../model/describe'
import { docs } from '../../model/versions'
import { pageHref } from '../objects/links'
import { MayChange } from '../settings/MayChange'
import { useOpenForm } from '../settings/useOpenForm'
import { useSettingsAccess } from '../settings/useSettings'
import { ApprovalRules, RulesInWords } from './ApprovalRules'
import { GiveTriager } from './GiveTriager'
import { riskWords } from './riskWords'

const GUIDE = docs('guides/approvals.md')

export function WhatWaits({
  problem,
  project,
  units,
  crews,
  tasks,
  agents,
  writer,
  crewWriter,
  settings,
}: {
  problem: Problem
  project: Project | undefined
  /** Its own parts. */
  units: Unit[]
  crews: Crew[]
  /** Unset where the changes under way, or whose crew has which rules, can't be read. */
  tasks: Task[] | undefined
  agents: Agent[]
  writer: ProblemWriter
  crewWriter: CrewWriter
  settings: SettingsWriter
}) {
  const { namespace: ns = '', name } = problem.metadata
  const can = useSettingsAccess(settings, project ? [project] : []).may(ns)
  const { open, done, doneRef, show, close } = useOpenForm<number>()
  const rules = problem.spec.crewDefaults?.approval ?? []
  const its = crewsOf(problem, units, crews)
  const followed = [...its.follows, ...its.unknown]
  const partOf = (crew: Crew) => titleOf(units.find((u) => u.metadata.name === crew.spec.unitRef.name) ?? crew)
  return (
    <section className="panel what-waits" aria-label={`What waits for you in ${titleOf(problem)}`}>
      <h2 className="panel-title small-title">What waits for you</h2>
      {open === undefined ? <RulesInWords rules={rules} /> : null}
      {its.own.length ? (
        <p className="field-hint">
          Not in{' '}
          {its.own.map((crew, i) => (
            <span key={crew.metadata.name}>
              {i ? (i === its.own.length - 1 ? ' and ' : ', ') : ''}
              <a href={pageHref(ns, 'Crew', crew.metadata.name)}>{partOf(crew)}</a>
            </span>
          ))}
          : {its.own.length > 1 ? 'their crews have rules of their own' : 'its crew has rules of its own'}, which count
          instead.
        </p>
      ) : null}
      {open !== undefined ? (
        <ApprovalRules
          key={open}
          rules={rules}
          dependencies={dependencyFiles(units)}
          risk={riskWords(followed)}
          riskMore={<GiveTriager crews={followed} agents={agents} writer={crewWriter} />}
          outlook={(next) => appOutlook(rules, next, units, its, tasks)}
          save={(was, next) => writer.setApproval(ns, name, was, next)}
          onDone={close}
          onCancel={() => close()}
          onAgain={() => show(open + 1)}
        />
      ) : (
        <MayChange
          can={can}
          project={project}
          to="change what waits for you"
          why="This decides who guards the app."
          also="You may still approve a change."
          guide={GUIDE}
          onOpen={() => show(0)}
        >
          Change what waits
        </MayChange>
      )}
      {done ? (
        <p ref={doneRef} className="form-done" role="status" tabIndex={-1}>
          {done}
        </p>
      ) : null}
    </section>
  )
}
