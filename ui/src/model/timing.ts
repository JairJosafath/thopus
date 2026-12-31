// When something comes round (#994): the few choices of the forms of schedules and of releases, the cron line or
// the release cadence each one is, and back. A line that no choice says is undefined here, and stays as somebody
// wrote it. A person reads and gives a time in their own time zone; what is stored names the zone it is in, so the
// clock time there stays through summer time. The operator (internal/model/schedule.go, release_cadence.go) decides
// what is due; nothing here does.

import type { CrewSchedule, ReleaseCadence } from '../k8s/types'

/** The choices of a form: a day of the week from 0, Sunday, or a day of the month, and a time as HH:MM. */
export type Timing =
  | { every: 'day'; time: string }
  | { every: 'weekday'; time: string }
  | { every: 'week'; day: number; time: string }
  | { every: 'month'; day: number; time: string }
export type Every = Timing['every']

export const DAYS = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday']

/** The last day of the month in the list: every month has it. */
export const LAST_DAY = 28

/** What the operator takes where nothing is said. */
export const UTC = 'UTC'
const CUT_AT = '18:00'
const CUT_DAY = 'Friday'

const two = (n: number) => String(n).padStart(2, '0')
const TIME = /^([01]\d|2[0-3]):([0-5]\d)$/
export const isTime = (time: string): boolean => TIME.test(time)

export function toCron(t: Timing): string {
  const [hour, minute] = t.time.split(':').map(Number)
  const at = `${minute} ${hour}`
  if (t.every === 'day') return `${at} * * *`
  if (t.every === 'weekday') return `${at} * * 1-5`
  return t.every === 'week' ? `${at} * * ${t.day}` : `${at} ${t.day} * *`
}

/** The choice that a cron line is, or undefined when none is. */
export function fromCron(cron: string): Timing | undefined {
  const m = /^(\d{1,2}) (\d{1,2}) (\*|\d{1,2}) \* (\*|1-5|[0-7])$/.exec(cron)
  if (!m) return undefined
  const time = `${two(Number(m[2]))}:${two(Number(m[1]))}`
  if (!isTime(time)) return undefined
  const [, , , month, week] = m
  if (month === '*') {
    if (week === '*') return { every: 'day', time }
    return week === '1-5' ? { every: 'weekday', time } : { every: 'week', day: Number(week) % 7, time }
  }
  const day = Number(month)
  return week === '*' && day >= 1 && day <= LAST_DAY ? { every: 'month', day, time } : undefined
}

/** Releases, each when it is done. */
export const DONE = { every: 'done' } as const
export type ReleaseTiming = Timing | typeof DONE

export function toCadence(t: ReleaseTiming, timeZone: string): ReleaseCadence | undefined {
  if (t.every === 'done') return { every: 'Release' }
  if (t.every === 'day') return { every: 'Day', at: t.time, timeZone }
  return t.every === 'week' ? { every: 'Week', at: t.time, timeZone, weekday: DAYS[t.day] } : undefined
}

/** The choice that a cadence is, or undefined when none is. */
export function fromCadence(c: ReleaseCadence): ReleaseTiming | undefined {
  if (c.every === 'Release') return DONE
  const time = c.at || CUT_AT
  if (!isTime(time)) return undefined
  if (c.every === 'Day') return { every: 'day', time }
  const day = DAYS.indexOf(c.weekday || CUT_DAY)
  return c.every === 'Week' && day >= 0 ? { every: 'week', day, time } : undefined
}

/** The time zone of this browser; UTC, and `known` false, where it doesn't say. */
export function zoneHere(): { zone: string; known: boolean } {
  try {
    const zone = Intl.DateTimeFormat().resolvedOptions().timeZone
    if (zone && zone !== 'Etc/Unknown') return { zone, known: true }
  } catch {
    // A browser without zones: UTC.
  }
  return { zone: UTC, known: false }
}

const MINUTE = 60_000
const DAY = 86_400_000

const clocks = new Map<string, Intl.DateTimeFormat>()
function clockOf(zone: string): Intl.DateTimeFormat {
  let clock = clocks.get(zone)
  if (!clock) {
    clock = new Intl.DateTimeFormat('en-GB', {
      timeZone: zone,
      hourCycle: 'h23',
      year: 'numeric',
      month: 'numeric',
      day: 'numeric',
      hour: 'numeric',
      minute: 'numeric',
      second: 'numeric',
    })
    clocks.set(zone, clock)
  }
  return clock
}

/** What the clocks of `zone` show at `at`, as if they were UTC's. It throws for a zone this browser doesn't know. */
function wall(at: number, zone: string): number {
  const p = Object.fromEntries(
    clockOf(zone)
      .formatToParts(at)
      .map(({ type, value }) => [type, Number(value)]),
  )
  return Date.UTC(p.year, p.month - 1, p.day, p.hour, p.minute, p.second)
}
/** How far a zone's clocks are ahead of UTC at `at`. */
const ahead = (at: number, zone: string) => wall(at, zone) - Math.floor(at / 1000) * 1000

export function knowsZone(zone: string): boolean {
  try {
    clockOf(zone)
    return true
  } catch {
    return false
  }
}

/** The moments at which the clocks of `zone` show `shown`: none when they skip it, two when they go back over it. */
function moments(shown: number, zone: string): number[] {
  const offsets = new Set([ahead(shown - DAY, zone), ahead(shown + DAY, zone)])
  return [...offsets]
    .map((offset) => shown - offset)
    .filter((at) => wall(at, zone) === shown)
    .sort((a, b) => a - b)
}

/** Whether a choice names the day of `shown`, a clock's time as UTC. */
function names(t: Timing, shown: number): boolean {
  const date = new Date(shown)
  if (t.every === 'day') return true
  if (t.every === 'weekday') return date.getUTCDay() >= 1 && date.getUTCDay() <= 5
  return t.day === (t.every === 'week' ? date.getUTCDay() : date.getUTCDate())
}

/** The clock times that a choice names, from the day of `from` in `zone` on, as UTC. */
function* shownFrom(t: Timing, zone: string, from: number, days: number): Generator<number> {
  const [hour, minute] = t.time.split(':').map(Number)
  const first = Math.floor(wall(from, zone) / DAY) * DAY
  for (let i = 0; i <= days; i++) {
    const shown = first + i * DAY + (hour * 60 + minute) * MINUTE
    if (names(t, shown)) yield shown
  }
}

/** The first moment after `after` that a choice names on the clocks of `zone`. */
export function nextOf(t: Timing, zone: string, after: number): number | undefined {
  for (const shown of shownFrom(t, zone, after, 70)) {
    const at = moments(shown, zone).find((m) => m > after)
    if (at !== undefined) return at
  }
  return undefined
}

/** How two zones' clocks differ in the year from `now`: not at all, always as much, or not always. */
export function difference(zone: string, other: string, now: number): 'same' | 'fixed' | 'varies' {
  if (zone === other) return 'same'
  const apart = new Set<number>()
  for (let i = 0; i <= 366; i++) apart.add(ahead(now + i * DAY, zone) - ahead(now + i * DAY, other))
  if (apart.size > 1) return 'varies'
  return apart.has(0) ? 'same' : 'fixed'
}

/**
 * A choice made in `zone` as the clocks of `here` have it the next time. Undefined where that is no choice: a
 * weekday that starts on Sunday here, or the first of a month that is the last of another.
 */
export function asSeenIn(t: Timing, zone: string, here: string, now: number): Timing | undefined {
  const at = nextOf(t, zone, now)
  if (at === undefined) return undefined
  const [there, shown] = [new Date(wall(at, zone)), new Date(wall(at, here))]
  const time = `${two(shown.getUTCHours())}:${two(shown.getUTCMinutes())}`
  const moved = Math.floor(shown.getTime() / DAY) - Math.floor(there.getTime() / DAY)
  if (t.every === 'week') return { ...t, time, day: (t.day + moved + 7) % 7 }
  if (t.every === 'month') {
    const day = t.day + moved
    return day >= 1 && day <= LAST_DAY ? { ...t, time, day } : undefined
  }
  return moved && t.every === 'weekday' ? undefined : { ...t, time }
}

/** What is stored as a person reads it. */
export interface Seen<T> {
  /** The choice on this person's clocks; undefined for one that no choice says there. */
  here: T | undefined
  /** The choice in the zone it is stored in; undefined for one that no choice says at all. */
  there: T | undefined
  /** The zone it is stored in. */
  zone: string
  /** How that zone's clocks differ from theirs; undefined for a zone that this browser doesn't know. */
  differs: 'same' | 'fixed' | 'varies' | undefined
}

function seen<T extends ReleaseTiming>(there: T | undefined, zone: string, here: string, now: number): Seen<T> {
  if (there?.every === 'done') return { here: there, there, zone, differs: 'same' }
  if (!knowsZone(zone)) return { here: undefined, there, zone, differs: undefined }
  const differs = difference(zone, here, now)
  if (!there || differs === 'same') return { here: there, there, zone, differs }
  return { here: asSeenIn(there as Timing, zone, here, now) as T | undefined, there, zone, differs }
}

export const seenSchedule = (s: Pick<CrewSchedule, 'cron' | 'timeZone'>, here: string, now: number): Seen<Timing> =>
  seen(fromCron(s.cron), s.timeZone || UTC, here, now)

export const seenCadence = (c: ReleaseCadence, here: string, now: number): Seen<ReleaseTiming> =>
  seen(fromCadence(c), c.timeZone || UTC, here, now)

/** The day in the coming year on which the clocks skip this time, or show it twice; the first of them. */
export function oddDay(t: Timing, zone: string, now: number): { shown: number; times: 0 | 2 } | undefined {
  for (const shown of shownFrom(t, zone, now, 366)) {
    const { length } = moments(shown, zone)
    if (length !== 1) return { shown, times: length === 0 ? 0 : 2 }
  }
  return undefined
}

/** A time of day as this person's language writes it. */
export function timeText(time: string): string {
  const at = Date.parse(`2000-01-01T${time}:00Z`)
  return new Intl.DateTimeFormat(undefined, { timeZone: UTC, timeStyle: 'short' }).format(at)
}

/** A moment to come, on this person's clock: "Mon, 4 Jan 2027, 06:00". */
export function momentText(at: string | number): string {
  const moment = new Date(at)
  const day = { weekday: 'short', day: 'numeric', month: 'short', year: 'numeric' } as const
  return `${moment.toLocaleDateString(undefined, day)}, ${moment.toLocaleTimeString(undefined, { timeStyle: 'short' })}`
}

const nth = (n: number) =>
  `${n}${n % 10 === 1 && n !== 11 ? 'st' : n % 10 === 2 && n !== 12 ? 'nd' : n % 10 === 3 && n !== 13 ? 'rd' : 'th'}`

/** "Every Monday at 06:00". */
export function timingText(t: ReleaseTiming): string {
  if (t.every === 'done') return 'Each when it is done'
  const at = `at ${timeText(t.time)}`
  if (t.every === 'day') return `Every day ${at}`
  if (t.every === 'weekday') return `Every weekday ${at}`
  return t.every === 'week' ? `Every ${DAYS[t.day]} ${at}` : `Every month on the ${nth(t.day)} ${at}`
}

/** A zone's name as a person writes it: "America/New York". */
export const zoneText = (zone: string): string => zone.replaceAll('_', ' ')

export const sameTiming = (a: ReleaseTiming | undefined, b: ReleaseTiming | undefined): boolean =>
  JSON.stringify(a && Object.entries(a).sort()) === JSON.stringify(b && Object.entries(b).sort())

/** Whether a time of a new choice has passed since `since`: the operator counts from there, so it is due at once. */
export function dueAtOnce(t: Timing, zone: string, since: string | undefined, now: number): boolean {
  const from = since ? Date.parse(since) : NaN
  if (Number.isNaN(from)) return false
  const next = nextOf(t, zone, from)
  return next !== undefined && next <= now
}

/** The most schedules of a crew, and the longest request: the CRD's caps. */
export const MAX_SCHEDULES = 8
export const MAX_REQUEST = 4000

/** Requests to start from. The name of the first is that of the standards' own, so that no crew does it twice. */
export const EXAMPLES = [
  {
    name: 'dependencies',
    title: 'Update the dependencies',
    goal: 'Update the dependencies that have a new minor or patch version, in one pull request. Say what you updated, and what you left and why.',
  },
  {
    name: 'slow-pages',
    title: 'Look for slow pages',
    goal: 'Find the page or request that takes the longest. Make it faster, in one pull request, and say how long it took before and after.',
  },
  {
    name: 'docs',
    title: 'Tidy the docs',
    goal: 'Read the README and the docs against the code. Fix what no longer holds, in one pull request.',
  },
]

/** A name for a new request, from its first words: its issues are called by it, and no other of the crew has it. */
export function nameFor(goal: string, taken: string[], wanted?: string): string {
  const words = goal
    .normalize('NFKD')
    .toLowerCase()
    .replace(/[\u0300-\u036f'’]/g, '')
    .split(/[^a-z0-9]+/)
    .filter(Boolean)
  const base = wanted ?? (words.slice(0, 5).join('-').slice(0, 40).replace(/-+$/, '') || 'request')
  for (let n = 1; ; n++) {
    const name = n === 1 ? base : `${base}-${n}`
    if (!taken.includes(name)) return name
  }
}
