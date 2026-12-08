// The roles and their navigation (docs/plans/ui-v2-roles.md, decisions 7 and 9;
// #567): each role's places, its home, the place on screen, and Advanced ▸
// Kubernetes only in Advanced mode.

import { describe, expect, it } from 'vitest'
import { currentPlace, homeOf, isRole, navigationOf, placeLabel, ROLES, type RoleChoice } from './roles'

const labels = (role: RoleChoice, advanced: boolean) =>
  navigationOf(role, advanced).map((g) => [g.label ?? '', g.places.map((p) => p.label)])

describe('the roles (#567)', () => {
  it.each([
    ['owner', [['', ['My apps', 'Shipped']]], 'problems', undefined],
    ['approver', [['', ['Decisions']]], 'decisions', undefined],
    ['operator', [['', ['Health', 'Agents & models', 'Cost & performance']]], 'health', undefined],
  ] as const)('%s: its navigation and home', (role, nav, area, tab) => {
    expect(labels(role, false)).toEqual(nav)
    expect(homeOf(role).area).toBe(area)
    expect(homeOf(role).tab).toBe(tab)
  })

  it("gives the operator's places areas of their own (#571)", () => {
    const [group] = navigationOf('operator', false)
    expect(group.places.map((p) => [p.area, p.tab])).toEqual([
      ['health', undefined],
      ['agents', undefined],
      ['cost', undefined],
    ])
  })

  it.each([
    ['owner', false],
    ['approver', false],
    ['operator', true],
    ['later', true],
    ['unset', true],
  ] as const)('%s: Advanced ▸ Kubernetes only with Advanced mode on (gains it: %s)', (role, gains) => {
    const off = navigationOf(role, false).flatMap((g) => g.places.map((p) => p.area))
    const on = navigationOf(role, true)
    expect(off).not.toContain('kubernetes')
    const advanced = on.find((g) => g.label === 'Advanced')
    expect(advanced?.places.map((p) => p.label)).toEqual(gains ? ['Kubernetes'] : undefined)
  })

  it("lists today's areas before a role is chosen, or when the question is put off", () => {
    for (const role of ['unset', 'later'] as const)
      expect(labels(role, false)).toEqual([
        ['', ['Decisions', 'Overview']],
        ['Build', ['Loop', 'Problems']],
        ['Operate', ['Health', 'Agents & models', 'Cost & performance']],
      ])
  })

  it('finds the place on screen by area and tab, else the area without a tab', () => {
    const operator = navigationOf('operator', false)
    expect(currentPlace(operator, 'cost')?.key).toBe('cost')
    // Any of the area's tabs, such as the work in progress, stays under its place.
    expect(currentPlace(operator, 'agents', 'work')?.key).toBe('agents')
    expect(currentPlace(operator, 'health')?.key).toBe('health')
    // An old area the role does not list is reachable by address, with no place marked.
    expect(currentPlace(operator, 'loop')).toBeUndefined()
  })

  it("names where you are in the role's words, else the area's", () => {
    expect(placeLabel('approver', false, 'decisions')).toBe('Decisions')
    expect(placeLabel('owner', false, 'problems')).toBe('My apps')
    // Shipped is the Problems area's shipped tab, drawn for the idea owner (#573).
    expect(placeLabel('owner', false, 'problems', 'shipped')).toBe('Shipped')
    expect(currentPlace(navigationOf('owner', false), 'problems', 'shipped')?.key).toBe('shipped')
    expect(placeLabel('owner', false, 'loop')).toBe('Loop')
    expect(placeLabel('unset', false, 'decisions')).toBe('Decisions')
  })

  it('knows its roles', () => {
    expect(ROLES).toEqual(['owner', 'approver', 'operator'])
    expect(isRole('approver')).toBe(true)
    expect(isRole('later')).toBe(false)
    expect(isRole(null)).toBe(false)
  })
})
