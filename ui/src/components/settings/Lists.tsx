// The sections of Settings that have no form yet (#933): each shows what
// exists, read only, and says who changes it today.

import { useContext, type ReactNode } from 'react'
import { canSetKeys, signInState } from '../../k8s/session'
import type { Connection, FactoryData } from '../../k8s/sources'
import type { K8sObject } from '../../k8s/types'
import { SessionContext } from '../../lib/hooks'
import { titleOf } from '../../model/describe'
import { accessRows, SECTION_GUIDES } from '../../model/settings'
import type { ObjectHref } from '../Factory'
import { HowToChange, SettingRow, SettingsCard } from './layout'

/** What every section is given: the work of every project, and how its reads went. */
export interface SectionProps {
  data: FactoryData
  connection: Connection
  pageHref: ObjectHref
}

/** The project an object is in, by its title. */
export function projectTitle(data: FactoryData, o: K8sObject): string {
  const project = data.projects.find((p) => p.metadata.namespace === o.metadata.namespace)
  return project ? titleOf(project) : (o.metadata.namespace ?? '')
}

export function Table({ heads, children }: { heads: string[]; children: ReactNode }) {
  return (
    <table className="op-agents">
      <thead>
        <tr>
          {heads.map((h) => (
            <th key={h} scope="col">
              {h}
            </th>
          ))}
        </tr>
      </thead>
      <tbody>{children}</tbody>
    </table>
  )
}

export function AccessSection() {
  const session = useContext(SessionContext)
  const rows = accessRows({
    signIn: signInState(session),
    builtIn: session?.mode === 'account',
    actions: Boolean(session?.actions),
    keys: canSetKeys(session) !== 'off',
  })
  return (
    <SettingsCard title="Access" about="How people sign in, and who may do what.">
      <ul className="setting-rows">
        {rows.map((r) => (
          <SettingRow key={r.key} label={r.label}>
            {r.text}
          </SettingRow>
        ))}
      </ul>
      <HowToChange guide={SECTION_GUIDES.access}>
        Letting more people in takes your sign-in provider and an address with a certificate. Whoever runs the install
        does it.
      </HowToChange>
    </SettingsCard>
  )
}
