import { describe, expect, it } from 'vitest'
import { emptyFactory, emptyStory } from '../k8s/sources'
import type { Project } from '../k8s/types'
import type { Need } from './needs'
import {
  groupPalette,
  matchPalette,
  matchRanges,
  objectTarget,
  paletteActions,
  paletteItems,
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
    expect(all.slice(0, 8).map((i) => i.label)).toEqual([
      'Decisions',
      'Overview',
      'Loop',
      'Problems',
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
      'Problem checkout webshop',
      'Unit orders-api webshop',
      'Unit storefront webshop',
      'Task orders-api-21 webshop',
      'Crew orders-api webshop',
      'Agent implementer webshop',
      'Task lens-api-3 lens',
    ])
  })

  it('goes to an object’s page in the drawer, a project’s Overview, or the area that draws the kind', () => {
    expect(objectTarget('Task', 'orders-api-21', 'webshop')).toEqual({
      ns: 'webshop',
      kind: 'Task',
      name: 'orders-api-21',
      full: undefined,
    })
    expect(objectTarget('Connector', 'postgres', 'webshop')).toMatchObject({
      area: 'overview',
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
    // From Work, an area of every project, a project opens its Overview.
    expect(lens.target).toMatchObject({ area: 'overview', project: 'lens', kind: undefined })
    const loop = items().find((i) => i.key === 'area/loop')!
    expect(loop.target).toMatchObject({ area: 'loop', kind: undefined, name: undefined, tab: undefined })
  })

  it('keeps a project picked from Loop or Problems in that area', () => {
    const fromLoop = paletteItems({ projects: [project('lens')], area: 'loop' })
    expect(fromLoop.find((i) => i.type === 'project')!.target).toMatchObject({ area: 'loop', project: 'lens' })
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
    expect(labels('Orders API')).toContain('Unit orders-api')
    expect(labels('customer')).toEqual(['Problem checkout'])
  })

  it('ranks the name’s start first, the closest name before a longer one, and an area before an object', () => {
    expect(labels('orders').slice(0, 3)).toEqual(['Crew orders-api', 'Unit orders-api', 'Task orders-api-21'])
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
    expect(labels('strfnt')).toEqual(['Unit storefront'])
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
    expect(matchPalette('  ', items()).map((i) => i.label)).toEqual(items().map((i) => i.label))
    expect(matchPalette('', items(), 3)).toHaveLength(3)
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
    expect(only).toMatchObject({ type: 'action', label: 'New problem', command: 'new-problem', namespace: 'webshop' })
  })

  it('with actions on, lists the writes a page offers, each opening that page to confirm it', () => {
    const actions = paletteActions({ needs: waiting, acts: true })
    expect(actions.map((a) => a.label)).toEqual([
      'Approve the deploy',
      'Retry the scaffold',
      'Answer the Standard’s files left out',
      'Re-run the release',
    ])
    expect(actions.every((a) => a.command === undefined)).toBe(true)
    expect(actions[0].target).toEqual(objectTarget('Unit', 'payments-api', 'webshop'))
    expect(actions[0].hint).toContain('Unit payments-api waits for your approval of v2 at prod')
    expect(actions[3].target).toEqual(objectTarget('Crew', 'orders', 'webshop'))
  })
})
