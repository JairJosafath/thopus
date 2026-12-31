// Who plans a new app (#962): a question only where several agents can, and a word when none can.

import { useContext, useId } from 'react'
import type { Agent } from '../../k8s/types'
import { SessionContext } from '../../lib/hooks'
import { outsideOf } from '../../model/outside'
import { plannerText } from '../../model/planners'
import { ChevronDownIcon } from '../icons'
import { accountHref } from '../objects/links'
import { Note } from './GitHostField'

export function PlannerField({
  planners,
  planner,
  onPick,
  disabled,
}: {
  /** The project's agents that can plan; unset when they can't be read. */
  planners?: Agent[]
  /** The one that plans it now. */
  planner?: Agent
  onPick: (name: string) => void
  disabled: boolean
}) {
  const id = useId()
  const me = useContext(SessionContext)?.user?.name
  if (!planners) return null
  if (!planner)
    return (
      <Note>
        No agent of this project can plan, so the app waits for one.{' '}
        <a href={accountHref('agents')}>Connect your own AI</a>, or add an agent in Settings, under Agents, before or
        after you create it.
      </Note>
    )
  const outside = outsideOf(planner)
  const hint = outside
    ? 'It runs outside thopus: somebody starts it, and you approve each plan before anything is made.'
    : 'It turns your idea into parts and the first work.'
  if (planners.length === 1)
    return (
      <p className="field-hint">
        Planned by {plannerText(planner, me)}. {outside ? hint : ''}
      </p>
    )
  return (
    <>
      <label className="field" htmlFor={id}>
        <span className="field-label">Planned by</span>
      </label>
      <span className="select-wrap">
        <select
          id={id}
          className="select-chip"
          value={planner.metadata.name}
          aria-describedby={`${id}-hint`}
          onChange={(e) => onPick(e.target.value)}
          disabled={disabled}
        >
          {planners.map((a) => (
            <option key={a.metadata.name} value={a.metadata.name}>
              {plannerText(a, me)}
            </option>
          ))}
        </select>
        <ChevronDownIcon size={14} className="select-chevron" />
      </span>
      <p className="field-hint" id={`${id}-hint`}>
        {hint}
      </p>
    </>
  )
}
