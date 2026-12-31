// The app's crews (#994): one choice of who helps and of who takes which label for all of them at once, as Where it
// goes does for its parts. Each crew's own page changes that crew alone.

import type { CrewWriter } from '../../k8s/crews'
import type { SettingsWriter } from '../../k8s/settings'
import type { Agent, Crew, Problem, Project, Task, Unit } from '../../k8s/types'
import { crewsOf } from '../../model/approvalOutlook'
import { common, rowsOf } from '../../model/crewHelpers'
import { titleOf } from '../../model/describe'
import { compareText } from '../../model/order'
import { docs } from '../../model/versions'
import { Done } from '../crews/CrewChoices'
import { HelpersForm, HelpersInWords } from '../crews/WhoHelps'
import { LabelsForm, LabelsInWords } from '../crews/WhichLabel'
import { pageHref } from '../objects/links'
import { MayChange } from '../settings/MayChange'
import { useOpenForm } from '../settings/useOpenForm'
import { useSettingsAccess } from '../settings/useSettings'
import '../crews/crews.css'

const GUIDE = docs('guides/models.md')

export function AppCrews({
  problem,
  project,
  units,
  crews,
  agents,
  tasks,
  writer,
  settings,
}: {
  problem: Problem
  project: Project | undefined
  /** Its own parts. */
  units: Unit[]
  crews: Crew[]
  agents: Agent[]
  /** Unset where the work under way can't be read. */
  tasks: Task[] | undefined
  writer: CrewWriter
  settings: SettingsWriter
}) {
  const ns = problem.metadata.namespace ?? ''
  const can = useSettingsAccess(settings, project ? [project] : []).may(ns)
  const helpers = useOpenForm<number>()
  const labels = useOpenForm<number>()
  const its = Object.values(crewsOf(problem, units, crews))
    .flat()
    .sort((a, b) => compareText(titleOf(a), titleOf(b)))
  const label = `The crews of ${titleOf(problem)}`
  if (!its.length)
    return (
      <section className="panel crew-panel" aria-label={label}>
        <h2 className="panel-title small-title">The app’s crews</h2>
        <p className="panel-text">It has none yet. Each of its parts gets one when it is made.</p>
      </section>
    )
  const one = its.length === 1
  const sameHelp = common(its, ({ spec }) => [
    spec.triager?.name,
    spec.specWriter?.name,
    spec.specWriter ? (spec.specApproval ?? 'Person') : '',
    spec.verifier?.name,
  ])
  const sameLabels = common(its, (c) => rowsOf(c.spec.routes))
  const shared = (form: typeof helpers) => ({
    key: form.open,
    crews: its,
    agents,
    writer,
    onDone: form.close,
    onCancel: () => form.close(),
    onAgain: () => form.show((form.open ?? 0) + 1),
  })
  const differs = (
    <p className="panel-text">
      It isn’t the same in each:{' '}
      {its.map((crew, i) => (
        <span key={crew.metadata.name}>
          {i ? ', ' : ''}
          <a href={pageHref(ns, 'Crew', crew.metadata.name)}>{titleOf(crew)}</a>
        </span>
      ))}
      .
    </p>
  )
  const { key: helpersKey, ...helpersForm } = shared(helpers)
  const { key: labelsKey, ...labelsForm } = shared(labels)
  return (
    <section className="panel crew-panel" aria-label={label}>
      <h2 className="panel-title small-title">The app’s crews</h2>
      <p className="field-hint">
        A crew is who works on one part. {one ? 'This app has one' : `This is for all ${its.length} at once`}; you can
        choose for one crew on its own page.
      </p>
      <h3 className="field-label crew-heading">Who helps</h3>
      {helpers.open === undefined ? (
        <>
          {sameHelp ? <HelpersInWords crew={its[0]} agents={agents} /> : differs}
          <MayChange
            can={can}
            project={project}
            to="change who helps"
            why="Which agents work here is one of the project’s settings."
            guide={GUIDE}
            onOpen={() => helpers.show(0)}
          >
            {one ? 'Change who helps' : 'Change who helps in all'}
          </MayChange>
        </>
      ) : (
        <HelpersForm
          key={helpersKey}
          guard={{ crews: its, app: problem.spec.crewDefaults?.approval ?? [] }}
          tasks={tasks}
          {...helpersForm}
        />
      )}
      <Done form={helpers} />
      <h3 className="field-label crew-heading">Who takes which label</h3>
      {labels.open === undefined ? (
        <>
          {sameLabels ? <LabelsInWords routes={its[0].spec.routes ?? []} agents={agents} ns={ns} /> : differs}
          {/* Who may is said once, above. */}
          {can === 'act' ? (
            <MayChange can={can} project={project} to="" why="" guide={GUIDE} onOpen={() => labels.show(0)}>
              {one ? 'Change the labels' : 'Change the labels for all'}
            </MayChange>
          ) : null}
        </>
      ) : (
        <LabelsForm key={labelsKey} {...labelsForm} />
      )}
      <Done form={labels} />
    </section>
  )
}
