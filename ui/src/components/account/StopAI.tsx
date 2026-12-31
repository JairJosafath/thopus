// Stopping an AI outside thopus (#962): by the person it acts for, in Account settings, and by anyone who may change a
// project's agents, in Settings. It only takes access away; starting it again is its person's.

import type { Agent, Crew, Problem } from '../../k8s/types'
import { workOf } from '../../model/agentSettings'
import { connectFailure } from '../../model/connect'
import { titleOf } from '../../model/describe'
import { whoseAI } from '../../model/planners'
import { SettingForm } from '../settings/SettingForm'
import type { SettingsAccess } from '../settings/useSettings'

export function StopAI({
  agent,
  data,
  me,
  access,
  onDone,
  onCancel,
}: {
  agent: Agent
  data: { crews: Crew[]; problems: Problem[] }
  /** The person signed in. */
  me?: string
  access: SettingsAccess
  onDone: (said: string) => void
  onCancel: () => void
}) {
  const { name, namespace } = agent.metadata
  const mine = agent.spec.external?.delegateOf === me
  const plans = data.problems.filter((p) => p.metadata.namespace === namespace && p.spec.agents?.planner?.name === name)
  const crews = [...new Set(workOf(agent, data.crews).map((w) => titleOf(w.crew)))]
  const waits = [...plans.map(titleOf), ...crews]
  return (
    <SettingForm
      title={`Stop ${name}`}
      about={
        <>
          {agent.spec.external?.codeSecretRef
            ? 'It gets no more work, and thopus ends its login on the Git host.'
            : `It gets no more work, and no access from thopus. Its token isn’t thopus’ to end: ${mine ? 'end it on the Git host yourself' : 'who it acts for ends it on the Git host'}.`}{' '}
          What it handed in stays. thopus can’t stop a program on somebody’s machine.
          {mine ? null : ` It is ${whoseAI(agent, me)}, and only that person can connect it again.`}
          {waits.length ? (
            <strong className="settings-state-detail">
              It still has work with {waits.join(' and ')}. That waits until you give it to another agent.
            </strong>
          ) : null}
        </>
      }
      fields={() => []}
      send={() => access.writer.stopAI(agent)}
      failed={connectFailure}
      sendLabel="Stop it"
      sendingLabel="Stopping…"
      sendVariant="danger"
      onDone={() => onDone(`${name} is stopped.`)}
      onCancel={onCancel}
    />
  )
}
