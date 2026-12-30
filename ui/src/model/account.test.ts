import { describe, expect, it } from 'vitest'
import { nearTime, passwordProblem } from './account'

describe('passwordProblem (#934)', () => {
  const long = crypto.randomUUID()
  it('takes a long one typed twice', () => expect(passwordProblem(long, long)).toBeUndefined())
  it('says what is wrong', () => {
    expect(passwordProblem(long.slice(0, 11), long.slice(0, 11))).toContain('12 characters or more')
    expect(passwordProblem(' '.repeat(14), ' '.repeat(14))).toContain('12 characters or more')
    expect(passwordProblem(long, `${long}x`)).toBe('The two passwords are not the same.')
  })
})

describe('nearTime', () => {
  const now = new Date(2026, 5, 1, 13, 58).getTime()
  const at = (day: number, hour: number) => new Date(2026, 5, day, hour, 5).toISOString()
  it('names the day beside today, and a date further off', () => {
    expect(nearTime(at(1, 9), now)).toMatch(/^today, .*05/)
    expect(nearTime(at(2, 1), now)).toMatch(/^tomorrow, .*05/)
    expect(nearTime(new Date(2026, 4, 31, 9, 5).toISOString(), now)).toMatch(/^yesterday, /)
    expect(nearTime(at(9, 1), now)).toMatch(/2026/)
    expect(nearTime(undefined, now)).toBe('')
  })
})
