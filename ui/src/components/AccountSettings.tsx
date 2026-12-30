// Account settings (#933; docs/plans/settings-in-the-ui.md, "The two pages"):
// for the person alone. Every section is on the page, each a component in
// ./account; area=account&tab=<its key in model/areas.ts> goes to one.

import { useEffect } from 'react'
import type { Connection } from '../k8s/sources'
import type { Agent } from '../k8s/types'
import { ACCOUNT_SECTIONS, sectionOf } from '../model/areas'
import { WORDS } from '../model/words'
import { DelegatedAgents } from './account/DelegatedAgents'
import { Preferences } from './account/Preferences'
import { Profile } from './account/Profile'
import type { ObjectHref } from './Factory'
import { SettingsPage } from './settings/layout'

export function AccountSettings({
  tab,
  agents,
  connection,
  pageHref,
  onSignOut,
}: {
  tab?: string
  agents: Agent[]
  connection: Connection
  pageHref: ObjectHref
  onSignOut: () => Promise<void>
}) {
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
      <DelegatedAgents id="account-agents" agents={agents} connection={connection} pageHref={pageHref} />
    </SettingsPage>
  )
}
