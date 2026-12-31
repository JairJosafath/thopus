// Settings (#933; docs/plans/done/settings-in-the-ui.md, "The two pages"): for
// everyone who uses this thopus. One section at a time, each a component in
// ./settings, at area=settings&tab=<its key in model/areas.ts>.

import { useContext } from 'react'
import type { ProblemWriter } from '../k8s/problems'
import type { ModelServerStore } from '../k8s/modelServers'
import { canSetKeys } from '../k8s/session'
import type { SettingsWriter } from '../k8s/settings'
import { SessionContext } from '../lib/hooks'
import { SETTINGS_SECTIONS, sectionOf } from '../model/areas'
import type { SetupReport } from '../model/setup'
import { WORDS } from '../model/words'
import { SettingsPage } from './settings/layout'
import { AgentsSection } from './settings/Agents'
import { AlertsSection } from './settings/Alerts'
import { ChatSection } from './settings/Chats'
import { EnvironmentsSection } from './settings/Environments'
import { GitHostsSection } from './settings/GitHosts'
import { AccessSection, type SectionProps } from './settings/Lists'
import { ModelKeys } from './settings/ModelKeys'
import { ModelServersSection } from './settings/ModelServers'
import { ProjectsSection } from './settings/Projects'
import { SetUp } from './settings/SetUp'
import type { ModelKeysState } from './settings/useModelKeys'
import { useModelServers } from './settings/useModelServers'
import { useSettingsAccess } from './settings/useSettings'

export function Settings({
  tab,
  setup,
  setupTrouble,
  keys,
  serverStore,
  writer,
  problemWriter,
  onNewIdea,
  onNoLimit,
  onMade,
  ...props
}: SectionProps & {
  tab?: string
  setup?: SetupReport
  setupTrouble?: boolean
  keys: ModelKeysState
  /** Where the model servers are read and written; none while the demo is loading. */
  serverStore?: ModelServerStore
  /** Where projects, agents, Git hosts, environments, chats and alerts are written. */
  writer: SettingsWriter
  /** Where an app's own daily budget is written. */
  problemWriter: ProblemWriter
  /** Opens the form for a new idea. */
  onNewIdea: () => void
  /** The person wants no daily budget for this project. */
  onNoLimit: (project: string) => void
  /** A project was made. */
  onMade: (project: string) => void
}) {
  const { key } = sectionOf(SETTINGS_SECTIONS, tab)
  const access = useSettingsAccess(writer, props.data.projects)
  const mayServe = canSetKeys(useContext(SessionContext)) === 'act'
  const servers = useModelServers(serverStore, mayServe && (key === 'servers' || key === 'agents'))
  return (
    <SettingsPage
      area="settings"
      title={WORDS.settings}
      about="For everyone who uses this thopus. A change here is made as you, and thopus says when it takes effect."
      sections={SETTINGS_SECTIONS}
      current={key}
      notes={{ setup: setup?.left ? `${setup.left} left` : undefined }}
    >
      {key === 'setup' ? (
        <SetUp report={setup} trouble={setupTrouble} onNewIdea={onNewIdea} onNoLimit={onNoLimit} />
      ) : key === 'keys' ? (
        <ModelKeys keys={keys} />
      ) : key === 'servers' ? (
        <ModelServersSection {...props} servers={servers} />
      ) : key === 'projects' ? (
        <ProjectsSection {...props} access={access} problemWriter={problemWriter} onMade={onMade} />
      ) : key === 'agents' ? (
        <AgentsSection {...props} access={access} servers={servers.list} />
      ) : key === 'git' ? (
        <GitHostsSection {...props} access={access} />
      ) : key === 'environments' ? (
        <EnvironmentsSection {...props} access={access} />
      ) : key === 'chat' ? (
        <ChatSection {...props} access={access} />
      ) : key === 'alerts' ? (
        <AlertsSection {...props} access={access} />
      ) : (
        <AccessSection />
      )}
    </SettingsPage>
  )
}
