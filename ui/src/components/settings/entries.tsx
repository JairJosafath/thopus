// What the sections with forms share (#940): an entry's state in words, where its buttons are
// and what stands there for who may not press them, and the rights a token needs.

import { useContext, type ReactNode } from 'react'
import type { Project } from '../../k8s/types'
import { useAdvanced } from '../../lib/prefs'
import type { EntryState } from '../../model/settingsState'
import type { TokenHelp } from '../../model/settingsTokens'
import { titleOf } from '../../model/describe'
import { SessionContext } from '../../lib/hooks'
import { SignInButton } from '../Account'
import { ExternalLinkIcon } from '../icons'
import { Badge } from '../ui/kit'
import { HowToChange } from './layout'
import type { SettingField } from './SettingForm'
import { whoMay, type SettingsAccess } from './useSettings'

/** Whether it works, what to do when it doesn't, and in Advanced the condition's own words. */
export function StateOf({ state }: { state: EntryState }) {
  const [advanced] = useAdvanced()
  const { condition } = state
  return (
    <>
      <Badge tone={state.tone}>{state.label}</Badge>
      {state.detail ? <span className="settings-state-detail">{state.detail}</span> : null}
      {advanced && condition ? (
        <span className="settings-state-detail mono">
          {condition.type} {condition.status}
          {condition.reason ? `, ${condition.reason}` : ''}
          {condition.message ? `: ${condition.message}` : ''}
        </span>
      ) : null}
    </>
  )
}

/** What a token must be allowed to do, and the page that makes one. */
export function TokenNeeds({ help }: { help: TokenHelp }) {
  return (
    <div className="settings-needs">
      {help.needs.map((need) => (
        <p key={need}>{need}</p>
      ))}
      {help.links.map((l) => (
        <a key={l.href} href={l.href} target="_blank" rel="noreferrer">
          {l.label} <ExternalLinkIcon size={12} />
        </a>
      ))}
    </div>
  )
}

/**
 * What stands under a section's list where the buttons are not: "Sign in", who may, or who changes it where
 * nobody signs in. Nothing for a person who may change every project here.
 */
export function WhoChanges({
  access,
  projects,
  guide,
  what,
  children,
}: {
  access: SettingsAccess
  projects: Project[]
  guide: string
  /** Ends "Sign in to …". */
  what: string
  /** Who changes it where nobody signs in. */
  children: ReactNode
}) {
  const session = useContext(SessionContext)
  const [first] = projects
  const can = access.may(first?.metadata.namespace)
  if (!session?.settings || can === 'off') return <HowToChange guide={guide}>{children}</HowToChange>
  if (can === 'signIn')
    return (
      <div className="settings-form-actions">
        <SignInButton variant="secondary" size="s" />
        <span className="muted">to {what}.</span>
      </div>
    )
  const refused = projects.filter((p) => access.may(p.metadata.namespace) === 'refused')
  return (
    <>
      {refused.map((p) => (
        <p key={p.metadata.name} className="settings-how">
          {projects.length > 1 ? `${titleOf(p)}: ` : ''}
          {whoMay(p)}
        </p>
      ))}
    </>
  )
}

/** The projects the person may change. */
export function mayIn(access: SettingsAccess, projects: Project[]): Project[] {
  return projects.filter((p) => access.may(p.metadata.namespace) === 'act')
}

/** Which project a new entry is for: asked only when there is more than one. */
export function projectField(projects: Project[]): SettingField[] {
  if (projects.length < 2) return []
  return [
    {
      key: 'project',
      label: 'Project',
      options: projects.map((p) => ({ value: p.metadata.namespace ?? '', label: titleOf(p) })),
    },
  ]
}

/** What every form that sends a new address for something already there says first. */
export const NEW_ADDRESS =
  'A new address needs its token again: the stored one is only ever sent to the address it was given for.'
export const NEW_TOKEN =
  'Nobody can read the stored token, so the new one takes its place whole. The old one stays in use until this is done.'
