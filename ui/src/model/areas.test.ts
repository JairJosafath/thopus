import { describe, expect, it } from 'vitest'
import {
  ACCOUNT_SECTIONS,
  AREAS,
  areaLabel,
  crumbScope,
  groupLabel,
  inNamespace,
  isAdvanced,
  isArea,
  isAreaLink,
  redirectArea,
  sectionOf,
  SETTINGS_SECTIONS,
} from './areas'

describe('areas', () => {
  it('lists the areas in the order of the plan, Kubernetes for Advanced mode (#567, #569, #571, #576)', () => {
    expect(AREAS.map((a) => a.label)).toEqual([
      'Decisions',
      'Apps',
      'Health',
      'Agents & models',
      'Cost & performance',
      'Kubernetes',
      'About',
      'Settings',
      'Account settings',
      'Sign in',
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
    // #576: Overview and Loop left the navigation; their addresses still open something.
    expect([isArea('overview'), isArea('loop')]).toEqual([false, false])
    expect([isAreaLink('overview'), isAreaLink('loop')]).toEqual([true, true])
    expect(isArea('units')).toBe(false)
    expect(isArea(null)).toBe(false)
  })

  it('sits each area in its sidebar group: Decisions, Build, Operate, About at the bottom', () => {
    expect(AREAS.map((a) => `${a.key}:${a.group}`)).toEqual([
      'decisions:needs',
      'problems:build',
      'health:operate',
      'agents:operate',
      'cost:operate',
      'kubernetes:advanced',
      'about:bottom',
      'settings:bottom',
      'account:person',
      'signin:person',
    ])
    expect([groupLabel('problems'), groupLabel('health'), groupLabel('decisions'), groupLabel('about')]).toEqual([
      'Build',
      'Operate',
      undefined,
      undefined,
    ])
  })

  it("names an area, and says which ones show one project's namespace", () => {
    expect(areaLabel('decisions')).toBe('Decisions')
    expect(AREAS.filter((a) => inNamespace(a.key)).map((a) => a.key)).toEqual(['problems', 'kubernetes'])
  })

  it('scopes the breadcrumb: the project, All projects, or nothing for About and the settings (R-013)', () => {
    expect(crumbScope('problems', 'Webshop')).toBe('Webshop')
    expect(crumbScope('kubernetes', undefined)).toBeUndefined()
    expect(crumbScope('decisions', 'Webshop')).toBe('All projects')
    expect(crumbScope('agents', 'Webshop')).toBe('All projects')
    expect(crumbScope('health', 'Webshop')).toBe('All projects')
    expect(crumbScope('about', 'Webshop')).toBeUndefined()
    expect(crumbScope('settings', 'Webshop')).toBeUndefined()
    expect(crumbScope('account', 'Webshop')).toBeUndefined()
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
    // #576: Overview's address opens no area, so the page lands on the role's home; Loop's opens the apps.
    ['overview', undefined, undefined, undefined],
    ['overview', 'whatever', undefined, undefined],
    ['loop', undefined, 'problems', undefined],
    ['loop', 'implement', 'problems', undefined],
    // #933: Agents & models' Model keys tab is a section of Settings.
    ['agents', 'keys', 'settings', 'keys'],
    ['agents', 'crews', 'agents', 'crews'],
  ] as const)('redirects %s (tab %s) to %s (tab %s) (#571, #576)', (from, tab, area, toTab) => {
    expect(redirectArea(from, tab)).toEqual({ area, tab: toTab })
  })

  it('opens the first section of a settings page without a tab, or with one it does not have (#933)', () => {
    expect(sectionOf(SETTINGS_SECTIONS, undefined).key).toBe('setup')
    expect(sectionOf(SETTINGS_SECTIONS, 'crews').key).toBe('setup')
    expect(sectionOf(SETTINGS_SECTIONS, 'git').label).toBe('Git hosts')
    expect(sectionOf(ACCOUNT_SECTIONS, undefined).key).toBe('profile')
  })
})
