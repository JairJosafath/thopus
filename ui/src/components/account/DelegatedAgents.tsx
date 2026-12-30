// Agents acting for you: the outside agents whose delegateOf is the person
// signed in (docs/guides/external-agents.md). Read only: their tokens stay
// with them, so the page says where to end one.

import { useContext } from 'react'
import { signInState } from '../../k8s/session'
import { readOf, troublesOf, type Connection } from '../../k8s/sources'
import { RESOURCES, type Agent } from '../../k8s/types'
import { SessionContext } from '../../lib/hooks'
import { delegatesOf, OUTSIDE_AGENTS_GUIDE, spotsOf } from '../../model/settings'
import type { ObjectHref } from '../Factory'
import { PanelState } from '../PanelState'
import { HowToChange, SettingsCard } from '../settings/layout'

export function DelegatedAgents({
  id,
  agents,
  connection,
  pageHref,
}: {
  id: string
  agents: Agent[]
  connection: Connection
  pageHref: ObjectHref
}) {
  const session = useContext(SessionContext)
  const mine = delegatesOf(agents, session?.user?.name)
  const state = signInState(session)
  return (
    <SettingsCard
      id={id}
      title="Agents acting for you"
      about="Agents on your own machine that take work from thopus in your name. Their tokens stay with them."
    >
      {state !== 'in' ? (
        <p className="panel-text">
          {state === 'out'
            ? 'Sign in to see which agents act for you.'
            : 'Nobody signs in here, so thopus can’t tell which agents are yours.'}
        </p>
      ) : (
        <PanelState
          small
          loaded={readOf(connection, RESOURCES.agents)}
          troubles={troublesOf(connection, RESOURCES.agents)}
          empty={!mine.length}
          loading="Loading the agents…"
          emptyText="None act for you."
        >
          <table className="op-agents">
            <thead>
              <tr>
                <th scope="col">Agent</th>
                <th scope="col">Account on the Git host</th>
                <th scope="col">May do</th>
              </tr>
            </thead>
            <tbody>
              {mine.map((a) => {
                const href = pageHref(a.metadata.namespace ?? '', 'Agent', a.metadata.name)
                const name = a.spec.displayName || a.metadata.name
                return (
                  <tr key={`${a.metadata.namespace}/${a.metadata.name}`}>
                    <th scope="row">{href ? <a href={href}>{name}</a> : name}</th>
                    <td data-label="Account on the Git host">
                      <span className="mono">{a.spec.external?.account}</span>
                    </td>
                    <td data-label="May do">{spotsOf(a)}</td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </PanelState>
      )}
      <HowToChange guide={OUTSIDE_AGENTS_GUIDE}>
        Whoever installed thopus adds one of yours. To end one, end its token on the Git host.
      </HowToChange>
    </SettingsCard>
  )
}
