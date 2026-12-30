// Settings (#933; docs/plans/settings-in-the-ui.md, "The two pages"): for
// everyone who uses this thopus. One section at a time, each a component in
// ./settings, at area=settings&tab=<its key in model/areas.ts>.

import { SETTINGS_SECTIONS, sectionOf } from '../model/areas'
import type { SetupReport } from '../model/setup'
import { WORDS } from '../model/words'
import { SettingsPage } from './settings/layout'
import {
  AccessSection,
  AgentsSection,
  ChatSection,
  EnvironmentsSection,
  GitHostsSection,
  ProjectsSection,
  type SectionProps,
} from './settings/Lists'
import { ModelKeys } from './settings/ModelKeys'
import { SetUp } from './settings/SetUp'
import type { ModelKeysState } from './settings/useModelKeys'

export function Settings({
  tab,
  setup,
  setupTrouble,
  keys,
  onNewIdea,
  ...props
}: SectionProps & {
  tab?: string
  setup?: SetupReport
  setupTrouble?: boolean
  keys: ModelKeysState
  /** Opens the form for a new idea. */
  onNewIdea: () => void
}) {
  const { key } = sectionOf(SETTINGS_SECTIONS, tab)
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
        <AgentsSection {...props} />
      ) : key === 'git' ? (
        <GitHostsSection {...props} />
      ) : key === 'environments' ? (
        <EnvironmentsSection {...props} />
      ) : key === 'chat' ? (
        <ChatSection {...props} />
      ) : (
        <AccessSection />
      )}
    </SettingsPage>
  )
}
