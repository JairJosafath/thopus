import { ACCOUNT_SECTIONS, SETTINGS_SECTIONS } from './areas'
import { describe, expect, it } from 'vitest'
import { emptyFactory, emptyStory } from '../k8s/sources'
import type { Project } from '../k8s/types'
import type { Need } from './needs'
import type { RoleChoice } from './roles'
import {
  groupPalette,
  matchPalette,
  matchRanges,
  objectTarget,
  OTHER_ROLE,
  paletteActions,
  paletteGroups,
  paletteItems,
  paletteSearches,
  wordScore,
} from './search'

const project = (ns: string, displayName?: string): Project =>
  ({ metadata: { name: ns, namespace: ns }, spec: { displayName } }) as Project
const obj = (name: string, namespace: string, displayName?: string) => ({
  metadata: { name, namespace },
  spec: { displayName },
})

function items() {
  const story = {
    ...emptyStory('webshop'),
    units: [obj('orders-api', 'webshop', 'Orders API'), obj('storefront', 'webshop')],
    problems: [obj('checkout', 'webshop', 'Customer checkout')],
    tasks: [obj('orders-api-21', 'webshop')],
  } as unknown as ReturnType<typeof emptyStory>
  const factory = {
    ...emptyFactory(),
    // The story's Task again, and a Crew and a Task of another project.
    tasks: [obj('orders-api-21', 'webshop'), obj('lens-api-3', 'lens')],
    crews: [obj('orders-api', 'webshop')],
    agents: [obj('implementer', 'webshop')],
  } as unknown as ReturnType<typeof emptyFactory>
  return paletteItems({ projects: [project('webshop', 'Webshop'), project('lens')], story, factory, area: 'agents' })
}

const labels = (query: string) => matchPalette(query, items()).map((i) => i.label)

describe('the command palette’s entries', () => {
  it('lists the areas, the projects, then every object once', () => {
    const all = items()
    expect(all.slice(0, 6).map((i) => i.label)).toEqual([
      'Decisions',
      'Apps',
      'Health',
      'Agents & models',
      'Cost & performance',
      'About',
    ])
    expect(all.filter((i) => i.type === 'project').map((i) => [i.label, i.hint])).toEqual([
      ['Webshop', 'Project · webshop'],
      ['lens', 'Project · lens'],
    ])
    const objects = all.filter((i) => i.type === 'object').map((i) => `${i.label} ${i.hint}`)
    expect(objects).toEqual([
      'App checkout webshop',
      'Part orders-api webshop',
      'Part storefront webshop',
      'Task orders-api-21 webshop',
      'Crew orders-api webshop',
      'Agent implementer webshop',
      'Task lens-api-3 lens',
    ])
  })

  it('goes to an object’s page in the drawer, a project’s apps, or the area that draws the kind', () => {
    expect(objectTarget('Task', 'orders-api-21', 'webshop')).toEqual({
      ns: 'webshop',
      kind: 'Task',
      name: 'orders-api-21',
      full: undefined,
    })
    expect(objectTarget('Connector', 'postgres', 'webshop')).toMatchObject({
      area: 'problems',
      project: 'webshop',
      kind: undefined,
    })
    // #558: an Agent has a page of its own: its harness and approach.
    expect(objectTarget('Agent', 'implementer', 'webshop')).toEqual({
      ns: 'webshop',
      kind: 'Agent',
      name: 'implementer',
      full: undefined,
    })
    const lens = items().find((i) => i.key === 'project/lens')!
    // From an area of every project, a project opens its apps (#576: the Overview left).
    expect(lens.target).toMatchObject({ area: 'problems', project: 'lens', kind: undefined })
    const apps = items().find((i) => i.key === 'area/problems')!
    expect(apps.target).toMatchObject({ area: 'problems', kind: undefined, name: undefined, tab: undefined })
    // #576: Overview and Loop are no longer areas to jump to.
    expect(items().some((i) => i.key === 'area/overview' || i.key === 'area/loop')).toBe(false)
  })

  it('keeps a project picked from an area of one project in that area', () => {
    const fromApps = paletteItems({ projects: [project('lens')], area: 'problems' })
    expect(fromApps.find((i) => i.type === 'project')!.target).toMatchObject({ area: 'problems', project: 'lens' })
    const fromKubernetes = paletteItems({ projects: [project('lens')], area: 'kubernetes', advanced: true })
    expect(fromKubernetes.find((i) => i.type === 'project')!.target).toMatchObject({ area: 'kubernetes' })
  })
})

describe('matching a query', () => {
  it('ignores case and matches kind, name and namespace', () => {
    expect(labels('ORDERS')).toContain('Task orders-api-21')
    expect(labels('task orders')).toEqual(['Task orders-api-21'])
    expect(labels('lens')).toEqual(['lens', 'Task lens-api-3'])
    // An area matches by what it is about, after the object named so.
    expect(labels('crew')).toEqual(['Crew orders-api', 'Agents & models'])
  })

  it('matches a display name too', () => {
    expect(labels('Orders API')).toContain('Part orders-api')
    expect(labels('customer')).toEqual(['App checkout'])
  })

  it('ranks the name’s start first, the closest name before a longer one, and an area before an object', () => {
    expect(labels('orders').slice(0, 3)).toEqual(['Crew orders-api', 'Part orders-api', 'Task orders-api-21'])
    expect(labels('health')[0]).toBe('Health')
  })

  it('orders two objects with one label the same from either input order (#175)', () => {
    const both = paletteItems({
      projects: [],
      factory: {
        ...emptyFactory(),
        tasks: [obj('orders-api-21', 'webshop'), obj('orders-api-21', 'lens')],
      } as unknown as ReturnType<typeof emptyFactory>,
      area: 'agents',
    })
    const keys = (list: typeof both) => matchPalette('orders-api-21', list).map((i) => i.key)
    expect(keys(both)).toEqual(['object/Task/lens/orders-api-21', 'object/Task/webshop/orders-api-21'])
    expect(keys([...both].reverse())).toEqual(keys(both))
  })

  it('finds a query’s letters in order, fuzzily, after the substring matches', () => {
    expect(labels('oapi21')).toEqual(['Task orders-api-21'])
    expect(labels('strfnt')).toEqual(['Part storefront'])
    expect(labels('zzz')).toEqual([])
  })

  it('scores a word: the label’s start, a word’s start, a substring, then letters in order', () => {
    expect(wordScore('ord', 'orders-api', 'orders-api webshop')).toBe(0)
    expect(wordScore('api', 'orders-api', 'orders-api webshop')).toBe(1)
    expect(wordScore('rder', 'orders-api', 'orders-api webshop')).toBe(2)
    expect(wordScore('oap', 'orders-api', 'orders-api webshop')).toBeGreaterThan(3)
    expect(wordScore('x', 'orders-api', 'orders-api webshop')).toBeUndefined()
  })

  it('lists everything in order for an empty query, up to the limit', () => {
    const listed = items().filter((i) => !i.onQuery)
    expect(matchPalette('  ', items()).map((i) => i.key)).toEqual(
      [...listed.filter((i) => !i.rank), ...listed.filter((i) => i.rank)].map((i) => i.key),
    )
    expect(matchPalette('', items(), 3)).toHaveLength(3)
  })
})

describe('the sections of the settings pages (#933)', () => {
  const sections = [
    ...SETTINGS_SECTIONS.map((s) => ['settings', s] as const),
    ...ACCOUNT_SECTIONS.map((s) => ['account', s] as const),
  ]
  it.each(sections)('finds %s’s section $label by its name, and not before something is typed', (area, section) => {
    for (const role of ['unset', 'owner', 'approver', 'operator'] as RoleChoice[]) {
      const all = paletteItems({ projects: [], area: 'decisions', role })
      const found = matchPalette(section.label, all).filter((i) => i.target.area === area)
      expect(found.map((i) => i.target.tab)).toContain(section.key)
      expect(matchPalette('', all).some((i) => i.target.tab === section.key)).toBe(false)
    }
  })
})

describe('the command palette’s groups, highlights and actions (#494)', () => {
  it('gives an object its namespace and its phase, as its page’s badge says it', () => {
    const list = paletteItems({
      projects: [],
      factory: {
        ...emptyFactory(),
        tasks: [{ metadata: { name: 't-1', namespace: 'webshop' }, status: { phase: 'Implementing' } }],
        units: [{ metadata: { name: 'u', namespace: 'webshop' } }],
      } as unknown as ReturnType<typeof emptyFactory>,
      area: 'agents',
    })
    const task = list.find((i) => i.key === 'object/Task/webshop/t-1')!
    expect(task.namespace).toBe('webshop')
    expect(task.status).toEqual({ label: expect.any(String), tone: 'progress' })
    // Before it reports a phase, no badge.
    expect(list.find((i) => i.key === 'object/Unit/webshop/u')!.status).toBeUndefined()
  })

  it('groups the entries as Areas, Projects, Objects and Actions, keeping their order within each', () => {
    const groups = groupPalette([
      ...matchPalette('orders', items()),
      ...paletteActions({ newProblem: { namespace: 'webshop' }, needs: [], acts: false }),
    ])
    expect(groups.map((g) => g.label)).toEqual(['Objects', 'Actions'])
    expect(groups[0].items.map((i) => i.label)).toEqual(matchPalette('orders', items()).map((i) => i.label))
    expect(groupPalette(items()).map((g) => g.label)).toEqual(['Areas', 'Projects', 'Objects'])
  })

  it('marks every place a query’s words appear, merged and case-insensitive, and not letters only in order', () => {
    expect(matchRanges('Add Stripe checkout to payments-api', 'pay')).toEqual([[23, 26]])
    expect(matchRanges('orders-api-21', 'API 21')).toEqual([
      [7, 10],
      [11, 13],
    ])
    expect(matchRanges('aaa', 'a aa')).toEqual([[0, 3]])
    expect(matchRanges('orders-api', 'oapi')).toEqual([])
    expect(matchRanges('anything', '  ')).toEqual([])
  })

  const need = (kind: Need['kind'], name: string, what: string, title: string): Need => ({
    key: `${kind}|webshop|${name}|${what}`,
    kind,
    namespace: 'webshop',
    name,
    title,
    reason: '',
    message: '',
    place: { label: '', to: { page: { ns: 'webshop', kind, name } } },
    links: [],
  })
  const waiting = [
    need('Unit', 'payments-api', 'Approve|prod', 'waits for your approval of v2 at prod'),
    need('Unit', 'storefront', 'Failed', 'failed to scaffold'),
    need('Unit', 'orders-api', 'StandardFilesBehind', 'has Standard files left out of an update'),
    need('Crew', 'orders', 'ReleaseRunFailed', 'has a failed release run, v1.2.0'),
    // Nothing a page writes answers these: no action.
    need('Task', 'orders-api-21', 'Blocked', 'is blocked'),
    need('Unit', 'lens-api', 'Degraded|prod', 'runs v1 degraded at prod'),
  ]

  it('offers New problem where a Project is open, and no write while actions are off', () => {
    expect(paletteActions({ needs: waiting, acts: false })).toEqual([])
    const [only] = paletteActions({ newProblem: { namespace: 'webshop' }, needs: waiting, acts: false })
    expect(only).toMatchObject({ type: 'action', label: 'New app', command: 'new-problem', namespace: 'webshop' })
  })

  it('with actions on, lists the writes a page offers, each opening that page to confirm it', () => {
    const actions = paletteActions({ needs: waiting, acts: true })
    expect(actions.map((a) => a.label)).toEqual([
      'Approve the deploy',
      'Retry the scaffold',
      'Answer the files an update left out',
      'Re-run the release',
    ])
    expect(actions.every((a) => a.command === undefined)).toBe(true)
    expect(actions[0].target).toEqual(objectTarget('Unit', 'payments-api', 'webshop'))
    expect(actions[0].hint).toContain('Part payments-api waits for your approval of v2 at prod')
    expect(actions[3].target).toEqual(objectTarget('Crew', 'orders', 'webshop'))
  })
})

// Search or jump by role, in product words (docs/plans/done/ui-v2-roles.md, decisions 8 and 12; #575).
describe('Search or jump by role, Advanced off and on (#575)', () => {
  const story = {
    ...emptyStory('webshop'),
    problems: [obj('checkout', 'webshop', 'Customer checkout')],
    units: [obj('orders-api', 'webshop'), obj('storefront', 'webshop')],
    tasks: [obj('orders-api-21', 'webshop')],
    crews: [obj('orders', 'webshop')],
    agents: [obj('implementer', 'webshop')],
    standards: [obj('go-service', 'webshop')],
  } as unknown as ReturnType<typeof emptyStory>
  const waiting: Need[] = [
    {
      key: 'Unit|webshop|storefront|Failed',
      kind: 'Unit',
      namespace: 'webshop',
      name: 'storefront',
      title: 'failed to scaffold',
      reason: '',
      message: '',
      place: { label: '', to: { page: { ns: 'webshop', kind: 'Unit', name: 'storefront' } } },
      links: [],
    },
  ]
  const entries = (role: RoleChoice, advanced: boolean) => [
    ...paletteItems({
      projects: [project('webshop', 'Webshop')],
      story,
      area: 'problems',
      advanced,
      role,
      decisions: [{ namespace: 'webshop', subject: { kind: 'Unit', name: 'storefront' } }],
    }),
    ...paletteActions({ newProblem: { namespace: 'webshop' }, needs: waiting, acts: true, advanced, role }),
  ]
  /** Each group of an empty query, with its entries' labels. */
  const listed = (role: RoleChoice, advanced: boolean) =>
    groupPalette(matchPalette('', entries(role, advanced)), paletteGroups(role, advanced)).map(
      (g) => `${g.label}: ${g.items.map((i) => i.label).join(' | ')}`,
    )
  const found = (query: string, role: RoleChoice, advanced: boolean) =>
    matchPalette(query, entries(role, advanced)).map((i) => i.label)

  const today = ['Decisions', 'Apps', 'Health', 'Agents & models', 'Cost & performance']
  it.each<[RoleChoice, boolean, string[]]>([
    [
      'unset',
      false,
      [
        `Areas: ${[...today, 'About', 'Settings', 'Account settings'].join(' | ')}`,
        'Projects: Webshop',
        'Apps, parts and work: App checkout | Part orders-api | Part storefront | Crew orders | Agent implementer | Task orders-api-21',
        'Actions: New app | Retry the scaffold',
      ],
    ],
    [
      'unset',
      true,
      [
        `Areas: ${[...today, 'Kubernetes', 'About', 'Settings', 'Account settings'].join(' | ')}`,
        'Projects: Webshop',
        'Objects: Problem checkout | Unit orders-api | Unit storefront | Crew orders | Agent implementer | Task orders-api-21 | Standard go-service',
        'Actions: New app | Retry the scaffold',
      ],
    ],
    [
      'owner',
      false,
      [
        'Places: My apps | Shipped | Decisions | Health | Agents & models | Cost & performance | About | Settings | Account settings',
        'Apps, parts and work: App checkout | Part orders-api | Part storefront | Crew orders | Agent implementer | Task orders-api-21',
        'Actions: New app | Retry the scaffold',
        'Projects: Webshop',
      ],
    ],
    [
      'owner',
      true,
      [
        'Places: My apps | Shipped | Decisions | Health | Agents & models | Cost & performance | Kubernetes | About | Settings | Account settings',
        'Objects: Problem checkout | Unit orders-api | Unit storefront | Crew orders | Agent implementer | Task orders-api-21 | Standard go-service',
        'Actions: New app | Retry the scaffold',
        'Projects: Webshop',
      ],
    ],
    [
      'approver',
      false,
      [
        'Places: Decisions | My apps | Shipped | Health | Agents & models | Cost & performance | About | Settings | Account settings',
        'Actions: Retry the scaffold | New app',
        // What waits on a person first: the part that failed to scaffold.
        'Apps, parts and work: Part storefront | App checkout | Part orders-api | Crew orders | Agent implementer | Task orders-api-21',
        'Projects: Webshop',
      ],
    ],
    [
      'approver',
      true,
      [
        'Places: Decisions | My apps | Shipped | Health | Agents & models | Cost & performance | Kubernetes | About | Settings | Account settings',
        'Actions: Retry the scaffold | New app',
        'Objects: Unit storefront | Problem checkout | Unit orders-api | Crew orders | Agent implementer | Task orders-api-21 | Standard go-service',
        'Projects: Webshop',
      ],
    ],
    [
      'operator',
      false,
      [
        'Places: Health | Agents & models | Cost & performance | My apps | Shipped | Decisions | About | Settings | Account settings',
        'Apps, parts and work: Crew orders | Agent implementer | Task orders-api-21 | App checkout | Part orders-api | Part storefront',
        'Actions: New app | Retry the scaffold',
        'Projects: Webshop',
      ],
    ],
    [
      'operator',
      true,
      [
        'Places: Health | Agents & models | Cost & performance | Kubernetes | My apps | Shipped | Decisions | About | Settings | Account settings',
        'Objects: Crew orders | Agent implementer | Task orders-api-21 | Standard go-service | Problem checkout | Unit orders-api | Unit storefront',
        'Actions: New app | Retry the scaffold',
        'Projects: Webshop',
      ],
    ],
  ])('lists for %s, Advanced %s, the role’s own first', (role, advanced, groups) => {
    expect(listed(role, advanced)).toEqual(groups)
  })

  it.each<[RoleChoice, boolean, string[]]>([
    ['unset', false, ['Crew orders', 'Part orders-api', 'Task orders-api-21']],
    ['owner', false, ['Part orders-api', 'Crew orders', 'Task orders-api-21']],
    ['owner', true, ['Unit orders-api', 'Crew orders', 'Task orders-api-21']],
    ['approver', false, ['Crew orders', 'Part orders-api', 'Task orders-api-21']],
    ['operator', false, ['Crew orders', 'Task orders-api-21', 'Part orders-api']],
  ])('finds "orders" for %s, Advanced %s, the role’s own first', (role, advanced, labels) => {
    expect(found('orders', role, advanced)).toEqual(labels)
  })

  it('says no kind name and finds no kind without a word while Advanced is off (D1)', () => {
    for (const role of ['unset', 'owner', 'approver', 'operator'] as const) {
      const shown = entries(role, false).flatMap((i) => [i.label, i.hint, i.noun ?? ''])
      for (const kind of ['Problem', 'Unit', 'Standard', 'Kubernetes'])
        expect(
          shown.filter((t) => t.split(/[\s·]+/).includes(kind)),
          `${role}: ${kind}`,
        ).toEqual([])
      expect(found('go-service', role, false)).toEqual([])
      expect(found('kubernetes', role, false)).toEqual([])
    }
    expect(found('go-service', 'operator', true)).toEqual(['Standard go-service'])
    expect(found('kubernetes', 'operator', true)[0]).toBe('Kubernetes')
  })

  it('finds a role’s place by today’s name of its area, and every place lands on a page the navigation reaches (D4)', () => {
    expect(found('needs', 'approver', false)[0]).toBe('Decisions')
    expect(found('problems', 'owner', false)[0]).toBe('My apps')
    expect(found('factory', 'operator', false)[0]).toBe('Health')
    expect(found('new problem', 'owner', false)).toEqual(['New app'])
    const cost = entries('operator', false).find((i) => i.key === 'place/cost')!
    expect(cost.target).toMatchObject({ area: 'cost', kind: undefined })
    // The areas the operator's homes replaced (#571) are found by their old names.
    expect(found('work', 'operator', false)[0]).toBe('Agents & models')
  })

  it('still finds another role’s entry, first where it is the better match', () => {
    // A task is the operator's, but the owner who types its name gets it first.
    expect(found('orders-api-21', 'owner', false)[0]).toBe('Task orders-api-21')
    expect(found('health', 'owner', false)[0]).toBe('Health')
    // Less than one step of a word's score: a role's entry wins only a tie of kind of match.
    expect(OTHER_ROLE).toBeGreaterThan(0)
    expect(OTHER_ROLE).toBeLessThan(1)
  })

  it('says what the box searches in the role’s order', () => {
    expect(paletteSearches('unset', true)).toBe('areas, projects, objects, actions')
    expect(paletteSearches('approver', false)).toBe('places, actions, apps, parts and work, projects')
  })
})
