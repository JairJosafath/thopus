// What waits for a person, on an app (#994): the rules in words for everybody, and their form for who may change
// the project's settings. Saying what waits decides who guards the app, so it takes more than the right to act.

import type { ProblemWriter } from '../../k8s/problems'
import type { SettingsWriter } from '../../k8s/settings'
import type { Crew, Problem, Project, Task, Unit } from '../../k8s/types'
import { appOutlook, crewsOf } from '../../model/approvalOutlook'
import { dependencyFiles } from '../../model/approvalRules'
import { titleOf } from '../../model/describe'
import { docs } from '../../model/versions'
import { SignInButton } from '../Account'
import { pageHref } from '../objects/links'
import { HowToChange } from '../settings/layout'
import { useOpenForm } from '../settings/useOpenForm'
import { useSettingsAccess, whoMay } from '../settings/useSettings'
import { Button } from '../ui/kit'
import { ApprovalRules, RulesInWords } from './ApprovalRules'

const GUIDE = docs('guides/approvals.md')

export function WhatWaits({
  problem,
  project,
  units,
  crews,
  tasks,
  writer,
  settings,
}: {
  problem: Problem
  project: Project | undefined
  /** Its own parts. */
  units: Unit[]
  crews: Crew[]
  /** Unset where the changes under way, or whose crew has which rules, can't be read. */
  tasks: Task[] | undefined
  writer: ProblemWriter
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
          risk={
            followed.some((c) => c.spec.triager)
              ? 'You put it on, or the triager does.'
              : 'You put it on: no crew here has a triager, who could do it for you.'
          }
          outlook={(next) => appOutlook(rules, next, its, tasks)}
          save={(was, next) => writer.setApproval(ns, name, was, next)}
          onDone={close}
          onCancel={() => close()}
          onAgain={() => show(open + 1)}
        />
      ) : can === 'act' ? (
        <div className="form-row">
          <Button variant="secondary" size="s" onClick={() => show(0)}>
            Change what waits
          </Button>
        </div>
      ) : can === 'signIn' ? (
        <div className="cant-act">
          <SignInButton variant="primary" size="s" /> <span className="field-hint">to change what waits for you.</span>
        </div>
      ) : can === 'refused' ? (
        <p className="field-hint">This decides who guards the app. {whoMay(project)} You may still approve a change.</p>
      ) : can === 'off' ? (
        <HowToChange guide={GUIDE}>
          Nobody signs in to this page, so it can’t tell who may change this. Whoever runs thopus does it for you.
        </HowToChange>
      ) : null}
      {done ? (
        <p ref={doneRef} className="form-done" role="status" tabIndex={-1}>
          {done}
        </p>
      ) : null}
    </section>
  )
}
