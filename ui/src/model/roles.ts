// The roles and their navigation (docs/plans/done/ui-v2-roles.md, decisions 2, 3, 7
// and 9; #567). Three people use thopus: the idea owner, the approver and the
// operator. Each has a sidebar list of its own places and a home, the first of
// them. Anyone picks any role (D6): it is a browser preference, like the theme.
// Each place is one of today's areas, with a tab where the place is one of an
// area's tabs: the idea owner's My apps is the Problems area, drawn for that
// role (#570), and its Shipped that area's shipped tab (#573); the approver's
// Decisions and the operator's are areas of their own (#569, #571).

import { AREAS, GROUP_LABELS, areaLabel, type Area, type AreaGroup } from './areas'
import { WORDS } from './words'

export type Role = 'owner' | 'approver' | 'operator'

export const ROLES: Role[] = ['owner', 'approver', 'operator']

/**
 * The role chosen in this browser: one of the three; `later` when the first
 * visit's question was put off; `unset` before it is answered. Without a role
 * the sidebar lists today's areas.
 */
export type RoleChoice = Role | 'later' | 'unset'

export const ROLE_CHOICES: RoleChoice[] = [...ROLES, 'later', 'unset']

export function isRole(choice: string | null | undefined): choice is Role {
  return ROLES.includes(choice as Role)
}

/** What each role is for, in the person's words: the role question and the switcher say it. */
export const ROLE_ABOUT: Record<Role, string> = {
  owner: 'I have an idea for an app and steer it',
  approver: 'I decide what waits on a person',
  operator: 'I run the factory: its health, agents and cost',
}

/** A place in a role's navigation: a name, what it is for, and the area (and tab) it opens. */
export interface Place {
  key: string
  label: string
  about: string
  area: Area
  tab?: string
}

/** A group of the sidebar, with its label or none. */
export interface PlaceGroup {
  label?: string
  places: Place[]
}

/** Each role's places, in the order the sidebar lists them. */
export const PLACES = {
  apps: {
    key: 'apps',
    label: WORDS.myApps,
    about: 'Your apps: what each one does now and its next step',
    area: 'problems',
  },
  // What is live and what changed (#573): a tab of the Problems area, drawn for the idea owner.
  shipped: {
    key: 'shipped',
    label: WORDS.shipped,
    about: 'What of each of your apps is live, where it runs, and what changed',
    area: 'problems',
    tab: 'shipped',
  },
  decisions: {
    key: 'decisions',
    label: WORDS.decisions,
    about: 'Every decision that waits on a person, across projects, with its evidence',
    area: 'decisions',
  },
  health: {
    key: 'health',
    label: WORDS.health,
    about: 'What is stuck in the factory and its one fix; the agent slots',
    area: 'health',
  },
  agents: {
    key: 'agents',
    label: WORDS.agentsAndModels,
    about: 'The crews, the agents in them, the models they run and the work in progress',
    area: 'agents',
  },
  cost: {
    key: 'cost',
    label: WORDS.costAndPerformance,
    about: 'How well the agents work, where the time goes and what their runs use',
    area: 'cost',
  },
  kubernetes: {
    key: 'kubernetes',
    label: WORDS.kubernetes,
    about: "The project's custom resources by kind, each opening its object page",
    area: 'kubernetes',
  },
} as const satisfies Record<string, Place>

/** Today's areas as places: the navigation before a role is chosen. */
function areaPlaces(group: AreaGroup): Place[] {
  return AREAS.filter((a) => a.group === group).map((a) => ({
    key: a.key,
    label: a.label,
    about: a.about,
    area: a.key,
  }))
}

/**
 * The sidebar's groups for a role, About and Settings aside (they stay for
 * every role). Advanced mode adds Advanced ▸ Kubernetes to the operator's
 * navigation and to today's areas; no other role has it.
 */
export function navigationOf(role: RoleChoice, advanced: boolean): PlaceGroup[] {
  const kubernetes: PlaceGroup[] = advanced ? [{ label: WORDS.advanced, places: [PLACES.kubernetes] }] : []
  switch (role) {
    case 'owner':
      return [{ places: [PLACES.apps, PLACES.shipped] }]
    case 'approver':
      return [{ places: [PLACES.decisions] }]
    case 'operator':
      return [{ places: [PLACES.health, PLACES.agents, PLACES.cost] }, ...kubernetes]
    default:
      return [
        ...(['needs', 'build', 'operate'] as AreaGroup[]).map((g) => ({
          label: GROUP_LABELS[g],
          places: areaPlaces(g),
        })),
        ...kubernetes,
      ]
  }
}

/** Where a role lands: the first place of its navigation. */
export function homeOf(role: Role): Place {
  return navigationOf(role, false)[0].places[0]
}

/**
 * The place of the navigation that is on screen: the one for the area and
 * its tab, else the area's place without a tab, else the area's first place.
 */
export function currentPlace(groups: PlaceGroup[], area: Area, tab?: string): Place | undefined {
  const places = groups.flatMap((g) => g.places).filter((p) => p.area === area)
  return places.find((p) => p.tab !== undefined && p.tab === tab) ?? places.find((p) => !p.tab) ?? places[0]
}

/** The name of where you are, for the breadcrumb and the page's title: the role's word for it, else the area's. */
export function placeLabel(role: RoleChoice, advanced: boolean, area: Area, tab?: string): string {
  return currentPlace(navigationOf(role, advanced), area, tab)?.label ?? areaLabel(area)
}
