// The shell's areas (docs/plans/done/ui-lifecycle.md, decisions 1 and 2): their
// order in the navigation, their names, what each one is about, and the
// sidebar's group they sit in (docs/plans/done/ui-shell.md). Each role's own
// navigation maps its places onto these areas (model/roles.ts; epic #566). The
// operator's three homes (#571) took the place of the Work and Factory areas,
// whose addresses still open them (redirectArea).

import { capitalized, KIND_WORDS, WORDS } from './words'

export type Area =
  'decisions' | 'overview' | 'loop' | 'problems' | 'health' | 'agents' | 'cost' | 'kubernetes' | 'about'

/**
 * The areas a home replaced: a link to one opens it (redirectArea). The
 * operator's homes replaced Work and Factory (#571); the approver's Decisions
 * replaced Needs you (#569).
 */
export type OldArea = 'work' | 'factory' | 'needs'

/** An area a link may name: one of today's, or an old one it redirects from. */
export type AreaLink = Area | OldArea

/**
 * Where an address opens, old ones redirected (#571): Needs you is
 * Decisions (#569); Factory is Health;
 * Work's Time & tokens tab is Cost & performance; its Board, Crews and
 * Releases tabs are Agents & models' Work in progress, Crews and Releases. Today's areas open as they are.
 */
export function redirectArea(area: AreaLink, tab?: string): { area: Area; tab?: string } {
  switch (area) {
    case 'factory':
      return { area: 'health', tab: undefined }
    case 'needs':
      return { area: 'decisions', tab: undefined }
    case 'work':
      if (tab === 'time') return { area: 'cost', tab: undefined }
      if (tab === 'releases') return { area: 'agents', tab: 'releases' }
      if (tab === 'crews') return { area: 'agents', tab: 'crews' }
      return { area: 'agents', tab: 'work' }
    default:
      return { area, tab }
  }
}

/**
 * The sidebar's groups: Decisions and Overview, Build, Operate, and About at
 * the bottom; Kubernetes sits in Advanced, shown only in Advanced mode.
 */
export type AreaGroup = 'needs' | 'build' | 'operate' | 'advanced' | 'bottom'

export const GROUP_LABELS: Record<AreaGroup, string | undefined> = {
  needs: undefined,
  build: 'Build',
  operate: 'Operate',
  advanced: 'Advanced',
  bottom: undefined,
}

export const AREAS: { key: Area; label: string; about: string; group: AreaGroup }[] = [
  {
    key: 'decisions',
    label: WORDS.decisions,
    about: 'Every decision that waits on a person, across projects, with its evidence',
    group: 'needs',
  },
  {
    key: 'overview',
    label: 'Overview',
    about: 'How one project is doing: what waits on you, its numbers, the loop now and what runs',
    group: 'needs',
  },
  {
    key: 'loop',
    label: 'Loop',
    about: "The project's software-development cycle, from an idea or a bug to a monitored release",
    group: 'build',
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
]

/** The label of the group an area sits in, for the breadcrumb; none for Decisions, Overview and About. */
export function groupLabel(area: Area): string | undefined {
  return GROUP_LABELS[AREAS.find((a) => a.key === area)!.group]
}

export function isArea(s: string | null | undefined): s is Area {
  return AREAS.some((a) => a.key === s)
}

/** Whether a link's area= is one of today's areas or an old one that redirects. */
export function isAreaLink(s: string | null | undefined): s is AreaLink {
  return isArea(s) || s === 'work' || s === 'factory' || s === 'needs'
}

export function areaLabel(area: Area): string {
  return AREAS.find((a) => a.key === area)!.label
}

/** Whether the area shows one project's namespace; the others show every namespace, or none. */
export function inNamespace(area: Area): boolean {
  return area === 'overview' || area === 'loop' || area === 'problems' || area === 'kubernetes'
}

/** Whether the area belongs to Advanced mode (D1): out of the navigation and search while it is off. */
export function isAdvanced(area: Area): boolean {
  return AREAS.find((a) => a.key === area)!.group === 'advanced'
}

/**
 * The breadcrumb's first segment, its scope (the UX review's R-013): the
 * project for an area of one project, All projects for an area that shows
 * every project, and none for About, which shows no project.
 */
export function crumbScope(area: Area, project?: string): string | undefined {
  if (area === 'about') return undefined
  return inNamespace(area) ? project : 'All projects'
}
