// The shell's areas (docs/plans/done/ui-lifecycle.md, decisions 1 and 2): their
// order in the navigation, their names, what each one is about, and the
// sidebar's group they sit in (docs/plans/done/ui-shell.md).

export type Area = 'needs' | 'overview' | 'loop' | 'problems' | 'story' | 'work' | 'factory' | 'about'

/** The sidebar's groups: Needs you and Overview, Build, Operate, and About at the bottom. */
export type AreaGroup = 'needs' | 'build' | 'operate' | 'bottom'

export const GROUP_LABELS: Record<AreaGroup, string | undefined> = {
  needs: undefined,
  build: 'Build',
  operate: 'Operate',
  bottom: undefined,
}

export const AREAS: { key: Area; label: string; about: string; group: AreaGroup }[] = [
  { key: 'needs', label: 'Needs you', about: 'What waits on a person, across projects', group: 'needs' },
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
  { key: 'problems', label: 'Problems', about: "The project's ideas, their plans and prompts", group: 'build' },
  {
    key: 'story',
    label: 'Story',
    about: "The project's Problems and the units that solve them",
    group: 'build',
  },
  { key: 'work', label: 'Work', about: 'Crews and their Tasks, across projects', group: 'build' },
  { key: 'factory', label: 'Factory', about: "The factory's health and agent slots", group: 'operate' },
  { key: 'about', label: 'About', about: 'Versions, docs and release notes', group: 'bottom' },
]

/** The label of the group an area sits in, for the breadcrumb; none for Needs you, Overview and About. */
export function groupLabel(area: Area): string | undefined {
  return GROUP_LABELS[AREAS.find((a) => a.key === area)!.group]
}

export function isArea(s: string | null | undefined): s is Area {
  return AREAS.some((a) => a.key === s)
}

export function areaLabel(area: Area): string {
  return AREAS.find((a) => a.key === area)!.label
}

/** Whether the area shows one project's namespace; the others show every namespace, or none. */
export function inNamespace(area: Area): boolean {
  return area === 'overview' || area === 'loop' || area === 'problems' || area === 'story'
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
