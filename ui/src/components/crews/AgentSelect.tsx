// The choice of an agent for a job, or of nobody (#994). An agent that can't have the job isn't offered; one that a
// crew names all the same stays in the list, so that the form says how things are.

import type { Agent } from '../../k8s/types'
import { agentRole } from '../../model/factory'
import { agentsFor, agentText, type Job } from '../../model/crewHelpers'

export function AgentSelect({
  id,
  label,
  describedBy,
  job,
  agents,
  namespace,
  value,
  now,
  none,
  asIs,
  onChange,
}: {
  id: string
  /** The accessible name, where no label element names it. */
  label?: string
  describedBy?: string
  job: Job
  agents: Agent[]
  namespace: string
  value: string
  /** What it was when the form opened. */
  now: string
  /** The choices that are no agent: a value and its words. */
  none: { value: string; words: string }
  asIs?: { value: string; words: string }
  onChange: (value: string) => void
}) {
  const list = agentsFor(agents, namespace, job)
  const known = [none.value, asIs?.value, ...list.map((a) => a.metadata.name)]
  const there = (name: string) => agentRole(agents, namespace, name).found
  return (
    <select
      id={id}
      className="input"
      aria-label={label}
      aria-describedby={describedBy}
      value={value}
      onChange={(e) => onChange(e.target.value)}
    >
      {asIs ? <option value={asIs.value}>{asIs.words}</option> : null}
      <option value={none.value}>{none.words}</option>
      {known.includes(now) ? null : (
        <option value={now}>
          {now} ({there(now) ? 'it can’t do this' : 'it isn’t there any more'})
        </option>
      )}
      {list.map((a) => (
        <option key={a.metadata.name} value={a.metadata.name}>
          {agentText(a)}
        </option>
      ))}
    </select>
  )
}
