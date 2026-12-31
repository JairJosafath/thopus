// Account settings (#933; docs/plans/done/settings-in-the-ui.md, "The two pages"):
// for the person alone. Every section is on the page, each a component in
// ./account; area=account&tab=<its key in model/areas.ts> goes to one.

import { useEffect } from 'react'
import type { SettingsWriter } from '../k8s/settings'
import { ACCOUNT_SECTIONS, sectionOf } from '../model/areas'
import { WORDS } from '../model/words'
import { DelegatedAgents } from './account/DelegatedAgents'
import { Preferences } from './account/Preferences'
import { Profile } from './account/Profile'
import { SettingsPage } from './settings/layout'
import type { SectionProps } from './settings/Lists'
import { useSettingsAccess } from './settings/useSettings'

export function AccountSettings({
  tab,
  make,
  onMake,
  writer,
  onSignOut,
  ...props
}: SectionProps & {
  tab?: string
  /** The address asks for the form that connects an AI (#962). */
  make?: boolean
  onMake: () => void
  /** Where the agents that act for the person are written. */
  writer: SettingsWriter
  onSignOut: () => Promise<void>
}) {
  const access = useSettingsAccess(writer, props.data.projects)
  useEffect(() => {
    if (tab) document.getElementById(`account-${tab}`)?.scrollIntoView?.()
  }, [tab])
  return (
    <SettingsPage
      area="account"
      title={WORDS.accountSettings}
      about="For you alone: who you are here, how the pages look, and what acts in your name."
      sections={ACCOUNT_SECTIONS}
      current={sectionOf(ACCOUNT_SECTIONS, tab).key}
    >
      <Profile id="account-profile" onSignOut={onSignOut} />
      <Preferences id="account-preferences" />
      <DelegatedAgents id="account-agents" {...props} {...{ access, make, onMake }} />
    </SettingsPage>
  )
}
