// Who plans an app (#962): Let another agent plan, where a plan waits, and the same form among the app's settings.
// The agents an app works with are its settings, so it takes that right, as who helps its crews does (#994).

import { useContext, useId, useState, type FormEvent } from 'react'
import type { ProblemWriter } from '../../k8s/problems'
import type { SettingsWriter } from '../../k8s/settings'
import type { Agent, Problem, Project } from '../../k8s/types'
import { SessionContext } from '../../lib/hooks'
import { titleOf } from '../../model/describe'
import { outsideOf } from '../../model/outside'
import { plannerOf, plannersOf, plannerText } from '../../model/planners'
import { docs } from '../../model/versions'
import { ChevronDownIcon } from '../icons'
import { settingsHref } from '../objects/links'
import { MayChange } from '../settings/MayChange'
import { useOpenForm } from '../settings/useOpenForm'
import { useSettingsAccess } from '../settings/useSettings'
import { Button } from '../ui/kit'
import { writeError, type WriteError } from './errors'
import { FormError } from './PromptForm'

const GUIDE = docs('guides/external-agents.md')

interface Props {
  problem: Problem
  agents: Agent[]
  project: Project | undefined
  writer: ProblemWriter
  settings: SettingsWriter
}

/** Who plans the app, among its settings. */
export function PlannerSetting(props: Props) {
  const { problem, agents } = props
  const me = useContext(SessionContext)?.user?.name
  const now = agents.find((a) => a.metadata.name === plannerOf(problem))
  return (
    <section className="panel" aria-label={`Who plans ${titleOf(problem)}`}>
      <h2 className="panel-title small-title">Who plans it</h2>
      <p className="panel-text">
        {now ? plannerText(now, me) : <span className="mono">{plannerOf(problem)}</span>}
        {now ? '.' : ', which this project doesn’t have.'}
        {now && outsideOf(now) ? ' It runs outside thopus, and you approve each of its plans.' : ''}
      </p>
      <ChangePlanner {...props} to="change who plans it">
        Change who plans it
      </ChangePlanner>
    </section>
  )
}

/** The button and its form. `under` says that a round of the planner is under way, which starts again. */
export function ChangePlanner({
  problem,
  agents,
  project,
  writer,
  settings,
  to,
  under,
  children,
}: Props & {
  /** Ends "Sign in to …". */
  to: string
  under?: boolean
  children: string
}) {
  const id = useId()
  const { namespace: ns = '', name } = problem.metadata
  const me = useContext(SessionContext)?.user?.name
  const can = useSettingsAccess(settings, project ? [project] : []).may(ns)
  const { open, done, doneRef, show, close } = useOpenForm<true>()
  const was = plannerOf(problem)
  const others = plannersOf(agents, ns, me).filter((a) => a.metadata.name !== was)
  const [picked, setPicked] = useState<string>()
  const [sending, setSending] = useState(false)
  const [error, setError] = useState<WriteError>()
  const next = others.find((a) => a.metadata.name === picked) ?? others.find((a) => !outsideOf(a)) ?? others[0]

  async function submit(e: FormEvent) {
    e.preventDefault()
    if (!next) return
    setSending(true)
    setError(undefined)
    try {
      await writer.setPlanner(ns, name, was, next.metadata.name)
      close(`${plannerText(next, me)} plans it now.${under ? ' The round starts again with it.' : ''}`)
    } catch (err) {
      setError(writeError(err))
    } finally {
      setSending(false)
    }
  }

  return (
    <div className="plan-change">
      {open && next ? (
        <form className="decisions-changes" aria-label={children} onSubmit={(e) => void submit(e)}>
          <label className="decisions-changes-label" htmlFor={`${id}-planner`}>
            Who plans it from now on?
          </label>
          <span className="select-wrap">
            <select
              id={`${id}-planner`}
              className="select-chip"
              value={next.metadata.name}
              onChange={(e) => setPicked(e.target.value)}
              disabled={sending}
              data-autofocus
            >
              {others.map((a) => (
                <option key={a.metadata.name} value={a.metadata.name}>
                  {plannerText(a, me)}
                </option>
              ))}
            </select>
            <ChevronDownIcon size={14} className="select-chevron" />
          </span>
          <p className="field-hint">
            {under ? 'This round ends for the one who plans it now, and starts again. ' : ''}
            {outsideOf(next)
              ? 'It runs outside thopus: somebody starts it, and you approve each of its plans.'
              : 'It runs inside thopus, with a model key.'}
          </p>
          <div className="decisions-actions">
            <Button type="submit" size="s" loading={sending}>
              {under ? 'Start again with it' : 'Save'}
            </Button>
            <Button variant="secondary" size="s" onClick={() => close()} disabled={sending}>
              Cancel
            </Button>
          </div>
          {error ? <FormError error={error} /> : null}
        </form>
      ) : others.length ? (
        <MayChange
          can={can}
          project={project}
          to={to}
          why="The agents an app works with are its settings."
          guide={GUIDE}
          onOpen={() => show(true)}
        >
          {children}
        </MayChange>
      ) : (
        <p className="field-hint">
          No other agent here can plan. Add one in <a href={settingsHref('agents')}>Settings, under Agents</a>.
        </p>
      )}
      {done ? (
        <p ref={doneRef} className="form-done" role="status" tabIndex={-1}>
          {done}
        </p>
      ) : null}
    </div>
  )
}
