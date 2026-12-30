// Settings (#933; docs/plans/settings-in-the-ui.md, "The two pages"): for
// everyone who uses this thopus. One section at a time, each a component in
// ./settings, at area=settings&tab=<its key in model/areas.ts>.

import type { SettingsWriter } from '../k8s/settings'
import { SETTINGS_SECTIONS, sectionOf } from '../model/areas'
import type { SetupReport } from '../model/setup'
import { WORDS } from '../model/words'
import { SettingsPage } from './settings/layout'
import { AgentsSection } from './settings/Agents'
import { ChatSection } from './settings/Chats'
import { EnvironmentsSection } from './settings/Environments'
import { GitHostsSection } from './settings/GitHosts'
import { AccessSection, ProjectsSection, type SectionProps } from './settings/Lists'
import { ModelKeys } from './settings/ModelKeys'
import { SetUp } from './settings/SetUp'
import type { ModelKeysState } from './settings/useModelKeys'
import { useSettingsAccess } from './settings/useSettings'

export function Settings({
  tab,
  setup,
  setupTrouble,
  keys,
  writer,
  onNewIdea,
  ...props
}: SectionProps & {
  tab?: string
  setup?: SetupReport
  setupTrouble?: boolean
  keys: ModelKeysState
  /** Where agents, Git hosts, environments and chats are written. */
  writer: SettingsWriter
  /** Opens the form for a new idea. */
  onNewIdea: () => void
}) {
  const { key } = sectionOf(SETTINGS_SECTIONS, tab)
  const access = useSettingsAccess(writer, props.data.projects)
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
        <SetUp report={setup} trouble={setupTrouble} onNewIdea={onNewIdea} />
      ) : key === 'keys' ? (
        <ModelKeys keys={keys} />
      ) : key === 'projects' ? (
        <ProjectsSection {...props} />
      ) : key === 'agents' ? (
        <AgentsSection {...props} access={access} />
      ) : key === 'git' ? (
        <GitHostsSection {...props} access={access} />
      ) : key === 'environments' ? (
        <EnvironmentsSection {...props} access={access} />
      ) : key === 'chat' ? (
        <ChatSection {...props} access={access} />
      ) : (
        <AccessSection />
      )}
    </SettingsPage>
  )
}
