// How an app's code is written, among its settings (#994): the sentences its planner follows, and whose they are. An
// app's own list replaces the project's, so it says so. The project's are changed in Settings, Projects & budgets.

import type { Problem, Project } from '../../k8s/types'
import { hrefFor } from '../../lib/hooks'
import { titleOf } from '../../model/describe'
import { Sentences } from '../settings/HouseRules'
import '../settings/settings.css'

export function HowWritten({ problem, project }: { problem: Problem; project: Project | undefined }) {
  // One written by hand has no planner, which alone reads them.
  if (!problem.spec.idea) return null
  const own = problem.spec.preferences?.length ? problem.spec.preferences : undefined
  const shared = project?.spec?.preferences?.length ? project.spec.preferences : undefined
  const list = own ?? shared
  const settings = (
    <a
      href={hrefFor({
        area: 'settings',
        tab: 'projects',
        kind: undefined,
        name: undefined,
        ns: undefined,
        full: undefined,
        otab: undefined,
        node: undefined,
      })}
    >
      the house rules of {project ? titleOf(project) : 'its project'}
    </a>
  )
  return (
    <section className="panel how-written" aria-label={`How code is written in ${titleOf(problem)}`}>
      <h2 className="panel-title small-title">How code is written here</h2>
      {list ? <Sentences list={list} /> : <p className="panel-text">Nothing is said, so thopus chooses.</p>}
      <p className="field-hint">
        {own ? (
          <>This app has a list of its own. It replaces the one in {settings}.</>
        ) : (
          <>This is what {settings} say. It counts from the next plan on.</>
        )}
      </p>
    </section>
  )
}
