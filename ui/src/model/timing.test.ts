import { describe, expect, it } from 'vitest'
import type { ReleaseCadence } from '../k8s/types'
import {
  asSeenIn,
  difference,
  DONE,
  dueAtOnce,
  EXAMPLES,
  fromCadence,
  fromCron,
  nameFor,
  nextOf,
  oddDay,
  seenCadence,
  seenSchedule,
  timingText,
  toCadence,
  toCron,
  type ReleaseTiming,
  type Timing,
} from './timing'

const AMS = 'Europe/Amsterdam'
const NY = 'America/New_York'
const TOKYO = 'Asia/Tokyo'
const WINTER = Date.parse('2027-01-06T12:00:00Z')
const iso = (at: number | undefined) => (at === undefined ? undefined : new Date(at).toISOString().slice(0, 16))

describe('a choice and its cron line (#994)', () => {
  const both: [Timing, string][] = [
    [{ every: 'day', time: '06:00' }, '0 6 * * *'],
    [{ every: 'day', time: '00:00' }, '0 0 * * *'],
    [{ every: 'day', time: '23:59' }, '59 23 * * *'],
    [{ every: 'weekday', time: '07:30' }, '30 7 * * 1-5'],
    ...[0, 1, 2, 3, 4, 5, 6].map((day): [Timing, string] => [{ every: 'week', day, time: '09:05' }, `5 9 * * ${day}`]),
    ...[1, 15, 28].map((day): [Timing, string] => [{ every: 'month', day, time: '18:00' }, `0 18 ${day} * *`]),
  ]
  it.each(both)('%j is %s, and back', (timing, cron) => {
    expect(toCron(timing)).toBe(cron)
    expect(fromCron(cron)).toEqual(timing)
  })
  it('reads 7 as Sunday, as the operator does', () => {
    expect(fromCron('0 6 * * 7')).toEqual({ every: 'week', day: 0, time: '06:00' })
  })
  it.each([
    '*/15 * * * *',
    '0 6,18 * * *',
    '0 6 * * 1,3',
    '0 6 * * 1-4',
    '0 6 1 * 1',
    '0 6 1 1 *',
    '0 6 29 * *',
    '0 6 31 * *',
    '0 6 0 * *',
    '0 6 */2 * *',
    '0 24 * * *',
    '60 6 * * *',
    '0 6 * *',
    '',
  ])('%j is no choice', (cron) => expect(fromCron(cron)).toBeUndefined())
})

describe('a choice and its release cadence (#994)', () => {
  const both: [ReleaseTiming, ReleaseCadence][] = [
    [DONE, { every: 'Release' }],
    [
      { every: 'day', time: '18:00' },
      { every: 'Day', at: '18:00', timeZone: AMS },
    ],
    [
      { every: 'week', day: 0, time: '09:30' },
      { every: 'Week', at: '09:30', timeZone: AMS, weekday: 'Sunday' },
    ],
    [
      { every: 'week', day: 5, time: '16:00' },
      { every: 'Week', at: '16:00', timeZone: AMS, weekday: 'Friday' },
    ],
  ]
  it.each(both)('%j is %j, and back', (timing, cadence) => {
    expect(toCadence(timing, AMS)).toEqual(cadence)
    expect(fromCadence(cadence)).toEqual(timing)
  })
  it('reads what is left out as the operator does', () => {
    expect(fromCadence({ every: 'Day' })).toEqual({ every: 'day', time: '18:00' })
    expect(fromCadence({ every: 'Week' })).toEqual({ every: 'week', day: 5, time: '18:00' })
    expect(fromCadence({ every: 'Release', at: '18:00', timeZone: 'UTC' })).toEqual(DONE)
  })
  it('has no choice for what it doesn’t know', () => {
    expect(fromCadence({ every: 'Month' } as unknown as ReleaseCadence)).toBeUndefined()
    expect(fromCadence({ every: 'Day', at: '25:00' })).toBeUndefined()
    expect(toCadence({ every: 'month', day: 1, time: '18:00' }, AMS)).toBeUndefined()
  })
})

describe('the time zone', () => {
  it('keeps the clock time where summer time begins and ends', () => {
    const daily: Timing = { every: 'day', time: '06:00' }
    expect(iso(nextOf(daily, AMS, Date.parse('2027-03-27T12:00:00Z')))).toBe('2027-03-28T04:00')
    expect(iso(nextOf(daily, AMS, Date.parse('2027-03-26T12:00:00Z')))).toBe('2027-03-27T05:00')
    expect(iso(nextOf(daily, AMS, Date.parse('2027-10-30T12:00:00Z')))).toBe('2027-10-31T05:00')
  })
  it('passes over a time that the clocks skip, and has both of one they show twice', () => {
    const night: Timing = { every: 'day', time: '02:30' }
    expect(iso(nextOf(night, AMS, Date.parse('2027-03-27T12:00:00Z')))).toBe('2027-03-29T00:30')
    const first = nextOf(night, AMS, Date.parse('2027-10-30T12:00:00Z'))!
    expect([iso(first), iso(nextOf(night, AMS, first))]).toEqual(['2027-10-31T00:30', '2027-10-31T01:30'])
  })
  it('finds the day on which the clocks skip a time or show it twice', () => {
    const odd = (t: Timing, zone = AMS) => {
      const day = oddDay(t, zone, WINTER)
      return day && [iso(day.shown), day.times]
    }
    expect(odd({ every: 'day', time: '02:30' })).toEqual(['2027-03-28T02:30', 0])
    expect(odd({ every: 'week', day: 0, time: '02:30' })).toEqual(['2027-03-28T02:30', 0])
    expect(odd({ every: 'weekday', time: '02:30' })).toBeUndefined()
    expect(odd({ every: 'day', time: '06:00' })).toBeUndefined()
    expect(odd({ every: 'day', time: '02:30' }, 'UTC')).toBeUndefined()
    expect(oddDay({ every: 'day', time: '02:30' }, AMS, Date.parse('2027-06-01T00:00:00Z'))?.times).toBe(2)
  })
  it('says how two zones differ', () => {
    expect(difference(AMS, 'Europe/Berlin', WINTER)).toBe('same')
    expect(difference(TOKYO, 'UTC', WINTER)).toBe('fixed')
    expect(difference(AMS, 'UTC', WINTER)).toBe('varies')
    expect(difference(AMS, NY, WINTER)).toBe('varies')
  })
  it('shows a choice on the clocks of who reads it, the day too', () => {
    const at = (t: Timing, zone: string, here: string, now = WINTER) => asSeenIn(t, zone, here, now)
    expect(at({ every: 'day', time: '18:00' }, 'UTC', AMS)).toEqual({ every: 'day', time: '19:00' })
    expect(at({ every: 'day', time: '18:00' }, 'UTC', AMS, Date.parse('2027-07-01T00:00:00Z'))).toEqual({
      every: 'day',
      time: '20:00',
    })
    expect(at({ every: 'week', day: 1, time: '06:00' }, TOKYO, AMS)).toEqual({ every: 'week', day: 0, time: '22:00' })
    expect(at({ every: 'week', day: 6, time: '20:00' }, NY, AMS)).toEqual({ every: 'week', day: 0, time: '02:00' })
    expect(at({ every: 'month', day: 15, time: '06:00' }, TOKYO, AMS)).toEqual({
      every: 'month',
      day: 14,
      time: '22:00',
    })
    // No choice says these there.
    expect(at({ every: 'weekday', time: '06:00' }, TOKYO, AMS)).toBeUndefined()
    expect(at({ every: 'month', day: 1, time: '06:00' }, TOKYO, AMS)).toBeUndefined()
    expect(at({ every: 'month', day: 28, time: '20:00' }, NY, AMS)).toBeUndefined()
  })
  it('keeps apart what is stored and what a person sees', () => {
    expect(seenSchedule({ cron: '0 6 * * 1', timeZone: TOKYO }, AMS, WINTER)).toEqual({
      here: { every: 'week', day: 0, time: '22:00' },
      there: { every: 'week', day: 1, time: '06:00' },
      zone: TOKYO,
      differs: 'varies',
    })
    expect(seenSchedule({ cron: '0 6 * * 1' }, 'UTC', WINTER).differs).toBe('same')
    const byHand = seenSchedule({ cron: '0 6,18 * * *', timeZone: AMS }, AMS, WINTER)
    expect([byHand.here, byHand.there]).toEqual([undefined, undefined])
    const mars = seenCadence({ every: 'Day', at: '18:00', timeZone: 'Mars/Olympus' }, AMS, WINTER)
    expect([mars.here, mars.there, mars.differs]).toEqual([undefined, { every: 'day', time: '18:00' }, undefined])
    expect(seenCadence({ every: 'Release', timeZone: 'UTC' }, AMS, WINTER).here).toEqual(DONE)
  })
  it('knows a new time that has passed since the last run, which starts it at once', () => {
    const now = Date.parse('2027-01-06T12:00:00Z') // a Wednesday
    const monday = '2027-01-04T05:00:00Z'
    expect(dueAtOnce({ every: 'day', time: '06:00' }, AMS, monday, now)).toBe(true)
    expect(dueAtOnce({ every: 'week', day: 5, time: '06:00' }, AMS, monday, now)).toBe(false)
    expect(dueAtOnce({ every: 'day', time: '06:00' }, AMS, undefined, now)).toBe(false)
  })
})

it('says a choice in words', () => {
  const text = (t: ReleaseTiming) => timingText(t).replace(/ at .*/, '')
  expect(text({ every: 'week', day: 1, time: '06:00' })).toBe('Every Monday')
  expect(text({ every: 'month', day: 22, time: '06:00' })).toBe('Every month on the 22nd')
  expect(text({ every: 'month', day: 11, time: '06:00' })).toBe('Every month on the 11th')
  expect(text({ every: 'weekday', time: '06:00' })).toBe('Every weekday')
  expect(text(DONE)).toBe('Each when it is done')
})

describe('the name of a request', () => {
  const NAME = /^[a-z0-9]([-a-z0-9]*[a-z0-9])?$/ // the CRD's
  it.each([
    ['Look for slow pages, and fix one of them', [], 'look-for-slow-pages-and'],
    ['Look for slow pages, and fix one', ['look-for-slow-pages-and'], 'look-for-slow-pages-and-2'],
    ['Prüfe die Übersetzungen!', [], 'prufe-die-ubersetzungen'],
    ['日本語', ['request'], 'request-2'],
    ['a'.repeat(200), [], 'a'.repeat(40)],
  ])('%j', (goal, taken, name) => {
    expect(nameFor(goal, taken)).toBe(name)
    expect(name).toMatch(NAME)
  })
  it('takes an example’s own', () => {
    for (const e of EXAMPLES) expect(nameFor(e.goal, [], e.name)).toMatch(NAME)
    expect(nameFor('x', ['docs'], 'docs')).toBe('docs-2')
  })
})
