// The product's words (docs/plans/done/ui-v2-roles.md, decision 8; #567).

import { describe, expect, it } from 'vitest'
import { capitalized, fieldWord, kindWord, WORDS } from './words'

describe('the words table (#567)', () => {
  it.each([
    ['Problem', 1, 'app'],
    ['Problem', 2, 'apps'],
    ['Unit', 1, 'part'],
    ['Unit', 0, 'parts'],
    ['Crew', 1, 'crew'],
    ['Agent', 2, 'agents'],
    ['Task', 2, 'tasks'],
  ] as const)('calls %s ×%d "%s"', (kind, n, word) => {
    expect(kindWord(kind, n)).toBe(word)
  })

  it('has no word for a kind only Advanced shows', () => {
    expect(kindWord('Sandbox')).toBeUndefined()
    expect(kindWord('Standard')).toBeUndefined()
    expect(fieldWord('Unit', 'spec.template')).toBeUndefined()
  })

  it("calls a Problem's open context what thopus knows, and Needs you Decisions", () => {
    expect(fieldWord('Problem', 'status.context')).toBe('what thopus knows')
    expect(WORDS.decisions).toBe('Decisions')
    expect(WORDS.myApps).toBe('My apps')
    expect(capitalized(fieldWord('Problem', 'status.context')!)).toBe('What thopus knows')
  })

  it('names the roles', () => {
    expect(Object.values(WORDS.roles)).toEqual(['Idea owner', 'Approver', 'Operator'])
  })
})
