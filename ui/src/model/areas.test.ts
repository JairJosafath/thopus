import { describe, expect, it } from 'vitest'
import { AREAS, areaLabel, crumbScope, groupLabel, inNamespace, isAdvanced, isArea } from './areas'

describe('areas', () => {
  it('lists the eight areas in the order of the plan, Kubernetes for Advanced mode (#567)', () => {
    expect(AREAS.map((a) => a.label)).toEqual([
      'Needs you',
      'Overview',
      'Loop',
      'Problems',
      'Work',
      'Factory',
      'Kubernetes',
      'About',
    ])
    expect(AREAS.filter((a) => isAdvanced(a.key)).map((a) => a.key)).toEqual(['kubernetes'])
  })

  it('reads only known areas from the URL', () => {
    expect(isArea('work')).toBe(true)
    expect(isArea('units')).toBe(false)
    expect(isArea(null)).toBe(false)
  })

  it('sits each area in its sidebar group: Needs you and Overview, Build, Operate, About at the bottom', () => {
    expect(AREAS.map((a) => `${a.key}:${a.group}`)).toEqual([
      'needs:needs',
      'overview:needs',
      'loop:build',
      'problems:build',
      'work:build',
      'factory:operate',
      'kubernetes:advanced',
      'about:bottom',
    ])
    expect([groupLabel('work'), groupLabel('factory'), groupLabel('needs'), groupLabel('about')]).toEqual([
      'Build',
      'Operate',
      undefined,
      undefined,
    ])
  })

  it("names an area, and says which ones show one project's namespace", () => {
    expect(areaLabel('needs')).toBe('Needs you')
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
    expect(crumbScope('needs', 'Webshop')).toBe('All projects')
    expect(crumbScope('work', 'Webshop')).toBe('All projects')
    expect(crumbScope('factory', 'Webshop')).toBe('All projects')
    expect(crumbScope('about', 'Webshop')).toBeUndefined()
  })
})
