// The roles and their navigation (docs/plans/ui-v2-roles.md, decisions 7 and 9;
// #567): each role's places, its home, the place on screen, and Advanced ▸
// Kubernetes only in Advanced mode.

import { describe, expect, it } from 'vitest'
import { currentPlace, homeOf, isRole, navigationOf, placeLabel, ROLES, type RoleChoice } from './roles'

const labels = (role: RoleChoice, advanced: boolean) =>
  navigationOf(role, advanced).map((g) => [g.label ?? '', g.places.map((p) => p.label)])

describe('the roles (#567)', () => {
  it.each([
    ['owner', [['', ['My apps']]], 'problems', undefined],
    ['approver', [['', ['Decisions']]], 'needs', undefined],
    ['operator', [['', ['Health', 'Agents & models', 'Cost & performance']]], 'factory', undefined],
  ] as const)('%s: its navigation and home', (role, nav, area, tab) => {
    expect(labels(role, false)).toEqual(nav)
    expect(homeOf(role).area).toBe(area)
    expect(homeOf(role).tab).toBe(tab)
  })

  it("maps the operator's places onto today's Factory and Work tabs", () => {
    const [group] = navigationOf('operator', false)
    expect(group.places.map((p) => [p.area, p.tab])).toEqual([
      ['factory', undefined],
      ['work', 'crews'],
      ['work', 'time'],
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
        ['', ['Needs you', 'Overview']],
        ['Build', ['Loop', 'Problems', 'Work']],
        ['Operate', ['Factory']],
      ])
  })

  it('finds the place on screen by area and tab, else the area without a tab', () => {
    const operator = navigationOf('operator', false)
    expect(currentPlace(operator, 'work', 'time')?.key).toBe('cost')
    expect(currentPlace(operator, 'work', 'crews')?.key).toBe('agents')
    // Another of Work's tabs, such as the Board, stays under the first of its places.
    expect(currentPlace(operator, 'work', 'board')?.key).toBe('agents')
    expect(currentPlace(operator, 'factory')?.key).toBe('health')
    // An old area the role does not list is reachable by address, with no place marked.
    expect(currentPlace(operator, 'loop')).toBeUndefined()
  })

  it("names where you are in the role's words, else the area's", () => {
    expect(placeLabel('approver', false, 'needs')).toBe('Decisions')
    expect(placeLabel('owner', false, 'problems')).toBe('My apps')
    expect(placeLabel('owner', false, 'loop')).toBe('Loop')
    expect(placeLabel('unset', false, 'needs')).toBe('Needs you')
  })

  it('knows its roles', () => {
    expect(ROLES).toEqual(['owner', 'approver', 'operator'])
    expect(isRole('approver')).toBe(true)
    expect(isRole('later')).toBe(false)
    expect(isRole(null)).toBe(false)
  })
})
