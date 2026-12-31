// Removing an app, the last of its settings (#994): what goes and what stays, its name typed, and while it is
// going what is left and why. It takes the right to change the project's settings, as it can't be undone.

import type { SettingsWriter } from '../../k8s/settings'
import type { Problem, Project, Task, Unit } from '../../k8s/types'
import { titleOf } from '../../model/describe'
import { removeApp } from '../../model/removal'
import { appLeft, leftLines } from '../../model/removing'
import { docs } from '../../model/versions'
import { MayChange } from '../settings/MayChange'
import { RemoveFacts } from '../settings/RemoveFacts'
import { useOpenForm } from '../settings/useOpenForm'
import { useSettingsAccess } from '../settings/useSettings'

const GUIDE = docs('guides/ui.md')

export function RemoveApp({
  problem,
  project,
  units,
  tasks,
  settings,
}: {
  problem: Problem
  project: Project | undefined
  /** Its own parts. */
  units: Unit[]
  tasks: Task[]
  settings: SettingsWriter
}) {
  const { namespace = '', name, deletionTimestamp } = problem.metadata
  const can = useSettingsAccess(settings, project ? [project] : []).may(namespace)
  const { open, done, doneRef, show, close } = useOpenForm<true>()
  const title = titleOf(problem)
  if (open && !deletionTimestamp)
    return (
      <RemoveFacts
        facts={removeApp(problem, units, tasks)}
        name={name}
        send={(typed) => settings.removeApp(problem, typed)}
        onClose={close}
      />
    )
  return (
    <section className="panel" aria-label={`Remove ${title}`}>
      <h2 className="panel-title small-title">{deletionTimestamp ? 'Being removed' : 'Remove this app'}</h2>
      {deletionTimestamp ? (
        <>
          <p className="panel-text">It goes by itself, also when you leave this page. Its repositories stay.</p>
          <ul className="settings-uses">
            {leftLines(appLeft(problem, units)).map((line) => (
              <li key={line}>{line}</li>
            ))}
          </ul>
        </>
      ) : (
        <>
          <p className="panel-text">
            Its agents stop, and thopus forgets it with its plans and crews. Its repositories stay.
          </p>
          <MayChange
            can={can}
            project={project}
            to="remove this app"
            why="This can’t be undone."
            guide={GUIDE}
            onOpen={() => show(true)}
          >
            Remove {title}
          </MayChange>
        </>
      )}
      {done ? (
        <p ref={doneRef} className="form-done" role="status" tabIndex={-1}>
          {done}
        </p>
      ) : null}
    </section>
  )
}
