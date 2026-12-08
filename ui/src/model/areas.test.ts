import { describe, expect, it } from 'vitest'
import {
  AREAS,
  areaLabel,
  crumbScope,
  groupLabel,
  inNamespace,
  isAdvanced,
  isArea,
  isAreaLink,
  redirectArea,
} from './areas'

describe('areas', () => {
  it('lists the nine areas in the order of the plan, Kubernetes for Advanced mode (#567, #569, #571)', () => {
    expect(AREAS.map((a) => a.label)).toEqual([
      'Decisions',
      'Overview',
      'Loop',
      'Problems',
      'Health',
      'Agents & models',
      'Cost & performance',
      'Kubernetes',
      'About',
    ])
    expect(AREAS.filter((a) => isAdvanced(a.key)).map((a) => a.key)).toEqual(['kubernetes'])
  })

  it('reads only known areas from the URL', () => {
    expect(isArea('health')).toBe(true)
    expect(isArea('work')).toBe(false)
    expect(isAreaLink('work')).toBe(true)
    expect(isAreaLink('factory')).toBe(true)
    // #569: Needs you's address is an old one now; it opens Decisions.
    expect(isArea('needs')).toBe(false)
    expect(isAreaLink('needs')).toBe(true)
    expect(redirectArea('needs', 'whatever')).toEqual({ area: 'decisions', tab: undefined })
    expect(isArea('units')).toBe(false)
    expect(isArea(null)).toBe(false)
  })

  it('sits each area in its sidebar group: Decisions and Overview, Build, Operate, About at the bottom', () => {
    expect(AREAS.map((a) => `${a.key}:${a.group}`)).toEqual([
      'decisions:needs',
      'overview:needs',
      'loop:build',
      'problems:build',
      'health:operate',
      'agents:operate',
      'cost:operate',
      'kubernetes:advanced',
      'about:bottom',
    ])
    expect([groupLabel('loop'), groupLabel('health'), groupLabel('decisions'), groupLabel('about')]).toEqual([
      'Build',
      'Operate',
      undefined,
      undefined,
    ])
  })

  it("names an area, and says which ones show one project's namespace", () => {
    expect(areaLabel('decisions')).toBe('Decisions')
    expect(AREAS.filter((a) => inNamespace(a.key)).map((a) => a.key)).toEqual([
      'overview',
      'loop',
      'problems',
      'kubernetes',
    ])
  })

  it('scopes the breadcrumb: the project, All projects, or nothing for About (R-013)', () => {
    expect(crumbScope('problems', 'Webshop')).toBe('Webshop')
    expect(crumbScope('overview', 'Webshop')).toBe('Webshop')
    expect(crumbScope('loop', undefined)).toBeUndefined()
    expect(crumbScope('decisions', 'Webshop')).toBe('All projects')
    expect(crumbScope('agents', 'Webshop')).toBe('All projects')
    expect(crumbScope('health', 'Webshop')).toBe('All projects')
    expect(crumbScope('about', 'Webshop')).toBeUndefined()
  })

  // #571: Factory's and Work's addresses open the operator's homes that replaced them.
  it.each([
    ['factory', undefined, 'health', undefined],
    ['factory', 'nodes', 'health', undefined],
    ['work', undefined, 'agents', 'work'],
    ['work', 'board', 'agents', 'work'],
    ['work', 'crews', 'agents', 'crews'],
    ['work', 'releases', 'agents', 'releases'],
    ['work', 'time', 'cost', undefined],
    ['problems', 'units', 'problems', 'units'],
  ] as const)('redirects %s (tab %s) to %s (tab %s) (#571)', (from, tab, area, toTab) => {
    expect(redirectArea(from, tab)).toEqual({ area, tab: toTab })
  })
})
