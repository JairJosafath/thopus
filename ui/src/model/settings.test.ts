import { describe, expect, it } from 'vitest'
import { accessRows } from './settings'

const texts = (s: Parameters<typeof accessRows>[0]) =>
  accessRows(s)
    .map((r) => r.text)
    .join('\n')

describe('accessRows: who can do what (#933, #934)', () => {
  it('says that a built-in account guards changes, and not reads', () => {
    const said = texts({ signIn: 'out', builtIn: true, actions: true, keys: true })
    expect(said).toContain('can open this address can read everything')
    expect(said).not.toMatch(/group|provider/)
  })

  it('says nothing of it without one', () => {
    expect(texts({ signIn: 'in', actions: true, keys: true })).not.toContain('One person, with a password')
    expect(texts({ signIn: 'none', actions: false, keys: false })).not.toContain('One person, with a password')
  })
})
