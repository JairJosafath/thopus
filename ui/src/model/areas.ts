// The shell's areas (docs/plans/done/ui-lifecycle.md, decisions 1 and 2): their
// order in the navigation, their names, what each one is about, and the
// sidebar's group they sit in (docs/plans/done/ui-shell.md). Each role's own
// navigation maps its places onto these areas (model/roles.ts; epic #566). The
// operator's three homes (#571) took the place of the Work and Factory areas,
// and the role homes that of Overview and Loop (#576); their addresses still
// open the home that does their job (redirectArea).

import { capitalized, KIND_WORDS, WORDS } from './words'

export type Area =
  'decisions' | 'problems' | 'health' | 'agents' | 'cost' | 'kubernetes' | 'about' | 'settings' | 'account' | 'signin'

/**
 * The areas a home replaced: a link to one opens it (redirectArea). The
 * operator's homes replaced Work and Factory (#571); the approver's Decisions
 * replaced Needs you (#569); the role homes replaced Overview and Loop (#576).
 */
export type OldArea = 'work' | 'factory' | 'needs' | 'overview' | 'loop'

const OLD_AREAS: readonly string[] = ['work', 'factory', 'needs', 'overview', 'loop']

/** An area a link may name: one of today's, or an old one it redirects from. */
export type AreaLink = Area | OldArea

/**
 * Where an address opens, old ones redirected (#571): Needs you is
 * Decisions (#569); Factory is Health;
 * Work's Time & tokens tab is Cost & performance; its Board, Crews and
 * Releases tabs are Agents & models' Work in progress, Crews and Releases.
 * Overview, which said how a project was doing and what waited on you, opens
 * no area, so the page lands on the role's home, which does that job for the
 * role (#576; docs/plans/done/ui-v2-roles.md, decision 11); Loop, a project's cycle from an
 * idea to a release, opens its apps, each app's page the story of that cycle.
 * Agents & models' Model keys tab is a section of Settings (#933).
 * Today's areas open as they are.
 */
export function redirectArea(area: AreaLink, tab?: string): { area?: Area; tab?: string } {
  switch (area) {
    case 'overview':
      return { area: undefined, tab: undefined }
    case 'loop':
      return { area: 'problems', tab: undefined }
    case 'factory':
      return { area: 'health', tab: undefined }
    case 'needs':
      return { area: 'decisions', tab: undefined }
    case 'work':
      if (tab === 'time') return { area: 'cost', tab: undefined }
      if (tab === 'releases') return { area: 'agents', tab: 'releases' }
      if (tab === 'crews') return { area: 'agents', tab: 'crews' }
      return { area: 'agents', tab: 'work' }
    case 'agents':
      return tab === 'keys' ? { area: 'settings', tab: 'keys' } : { area, tab }
    default:
      return { area, tab }
  }
}

/**
 * The sidebar's groups: Decisions, Build, Operate, and About and Settings at
 * the bottom; Kubernetes sits in Advanced, shown only in Advanced mode. The
 * person's own page is reached from the top bar, not the sidebar.
 */
export type AreaGroup = 'needs' | 'build' | 'operate' | 'advanced' | 'bottom' | 'person'

export const GROUP_LABELS: Record<AreaGroup, string | undefined> = {
  needs: undefined,
  build: 'Build',
  operate: 'Operate',
  advanced: 'Advanced',
  bottom: undefined,
  person: undefined,
}

export const AREAS: { key: Area; label: string; about: string; group: AreaGroup }[] = [
  {
    key: 'decisions',
    label: WORDS.decisions,
    about: 'Every decision that waits on a person, across projects, with its evidence',
    group: 'needs',
  },
  {
    key: 'problems',
    // Apps outside Advanced too (#572, D1): a Problem is an app, a Unit a part of it.
    label: capitalized(KIND_WORDS.Problem.many),
    about: "The project's apps, the parts that make them and what thopus knows",
    group: 'build',
  },
  {
    key: 'health',
    label: WORDS.health,
    about: 'What is stuck in the factory and its one fix; the agent slots',
    group: 'operate',
  },
  {
    key: 'agents',
    label: WORDS.agentsAndModels,
    about: 'The crews, the agents in them, the models they run and the work in progress',
    group: 'operate',
  },
  {
    key: 'cost',
    label: WORDS.costAndPerformance,
    about: 'How well the agents work, where the time goes and what their runs use',
    group: 'operate',
  },
  {
    key: 'kubernetes',
    label: 'Kubernetes',
    about: "The project's custom resources by kind, each opening its object page",
    group: 'advanced',
  },
  { key: 'about', label: 'About', about: 'Versions, docs and release notes', group: 'bottom' },
  {
    key: 'settings',
    label: WORDS.settings,
    about: 'For everyone who uses this thopus: what is still missing, and how it is set up',
    group: 'bottom',
  },
  {
    key: 'account',
    label: WORDS.accountSettings,
    about: 'For you alone: who you are here, how the pages look, and what acts in your name',
    group: 'person',
  },
  {
    key: 'signin',
    label: 'Sign in',
    about: 'The password of this thopus, and the first time its setup code',
    group: 'person',
  },
]

/** A section of Settings or Account settings: its address is the area with tab=<key>. */
export interface Section<K extends string = string> {
  key: K
  label: string
  /** What it is for, in a line: Search or jump says it. */
  about: string
}

export type SettingsSection =
  'setup' | 'keys' | 'servers' | 'projects' | 'agents' | 'git' | 'environments' | 'chat' | 'alerts' | 'access'

/** The sections of Settings, in their order; the first opens without a tab= (docs/plans/done/settings-in-the-ui.md). */
export const SETTINGS_SECTIONS: Section<SettingsSection>[] = [
  { key: 'setup', label: 'Set up', about: 'What is still missing for a first real app' },
  { key: 'keys', label: 'Model keys', about: 'The keys the agents reach their models with' },
  { key: 'servers', label: 'Model servers', about: 'Servers of your own that agents get models from, and their price' },
  {
    key: 'projects',
    label: 'Projects & budgets',
    about: 'Make a project, and say what it and its apps may spend a day',
  },
  { key: 'agents', label: 'Agents', about: 'Each agent: its tool, its model and its limits' },
  { key: 'git', label: 'Git hosts', about: 'Where the code goes, and whether the host answers' },
  { key: 'environments', label: 'Environments', about: 'Where releases go, and whether a person approves' },
  { key: 'chat', label: 'Chat', about: 'Slack or Matrix, for questions and approvals' },
  { key: 'alerts', label: 'Alerts', about: 'Alertmanager, Sentry or a tool of yours, whose alerts become issues' },
  { key: 'access', label: 'Access', about: 'How people sign in, and who may do what' },
]

export type AccountSection = 'profile' | 'preferences' | 'agents'

/** The sections of Account settings, all on one page; tab= goes to one. */
export const ACCOUNT_SECTIONS: Section<AccountSection>[] = [
  { key: 'profile', label: 'Profile & sign-in', about: 'Who you are here, the password, and signing out' },
  { key: 'preferences', label: 'Preferences', about: 'Role, appearance, density, sidebar and Advanced mode' },
  { key: 'agents', label: 'Agents acting for you', about: 'Agents outside thopus that work in your name' },
]

/** The section a tab= names, else the first. */
export function sectionOf<K extends string>(sections: Section<K>[], tab: string | undefined): Section<K> {
  return sections.find((s) => s.key === tab) ?? sections[0]
}

/** Whether the area is about the factory or the person as a whole: it shows no project and no scope. */
export function hasNoScope(area: Area): boolean {
  return area === 'about' || area === 'settings' || area === 'account' || area === 'signin'
}

/** The label of the group an area sits in, for the breadcrumb; none for Decisions, About and the settings. */
export function groupLabel(area: Area): string | undefined {
  return GROUP_LABELS[AREAS.find((a) => a.key === area)!.group]
}

export function isArea(s: string | null | undefined): s is Area {
  return AREAS.some((a) => a.key === s)
}

/** Whether a link's area= is one of today's areas or an old one that redirects. */
export function isAreaLink(s: string | null | undefined): s is AreaLink {
  return isArea(s) || OLD_AREAS.includes(s ?? '')
}

export function areaLabel(area: Area): string {
  return AREAS.find((a) => a.key === area)!.label
}

/** Whether the area shows one project's namespace; the others show every namespace, or none. */
export function inNamespace(area: Area): boolean {
  return area === 'problems' || area === 'kubernetes'
}

/** Whether the area belongs to Advanced mode (D1): out of the navigation and search while it is off. */
export function isAdvanced(area: Area): boolean {
  return AREAS.find((a) => a.key === area)!.group === 'advanced'
}

/**
 * The breadcrumb's first segment, its scope (the UX review's R-013): the
 * project for an area of one project, All projects for an area that shows
 * every project, and none for About and the two settings pages.
 */
export function crumbScope(area: Area, project?: string): string | undefined {
  if (hasNoScope(area)) return undefined
  return inNamespace(area) ? project : 'All projects'
}
