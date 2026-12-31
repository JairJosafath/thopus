// What the forms of when something comes round keep (#994): what is stored as this person reads it, and what they
// chose instead.

import { useMemo, useState } from 'react'
import { useNow } from '../../lib/hooks'
import {
  DONE,
  isTime,
  sameTiming,
  zoneHere,
  type Every,
  type ReleaseTiming,
  type Seen,
  type Timing,
} from '../../model/timing'

export const AS_IS = 'as-is'

export interface Picked {
  every: Every | typeof DONE.every | typeof AS_IS
  week: number
  month: number
  time: string
}

export interface PickedTiming {
  picked: Picked
  pick: (next: Partial<Picked>) => void
  /** What is chosen; undefined for as it is, and for a time that isn't whole yet. */
  timing: ReleaseTiming | undefined
  /** Something else than what is stored is chosen, or the same time on this person's own clock. */
  changed: boolean
  /** Nothing is wrong or missing. */
  whole: boolean
  /** To keep it at the time shown, by this person's clock all year. */
  mine: boolean
  setMine: (on: boolean) => void
  stored: Seen<ReleaseTiming> | undefined
}

/** `stored` is what holds now, unset for something new, which starts from `first`. */
export function useTiming(stored: Seen<ReleaseTiming> | undefined, first: Timing): PickedTiming {
  const [was] = useState(stored)
  const [mine, setMine] = useState(false)
  const [picked, setPicked] = useState<Picked>(() => {
    const from = was ? was.here : first
    return {
      every: from?.every ?? AS_IS,
      week: from?.every === 'week' ? from.day : first.every === 'week' ? first.day : 1,
      month: from?.every === 'month' ? from.day : 1,
      time: from && from.every !== 'done' ? from.time : first.time,
    }
  })
  const timing = timingOf(picked)
  const kept = picked.every === AS_IS || Boolean(was?.here && sameTiming(timing, was.here))
  return {
    picked,
    pick: (next) => setPicked({ ...picked, ...next }),
    timing,
    changed: was ? !kept || mine : true,
    whole: picked.every === AS_IS || Boolean(timing),
    mine,
    setMine,
    stored: was,
  }
}

function timingOf({ every, week, month, time }: Picked): ReleaseTiming | undefined {
  if (every === AS_IS) return undefined
  if (every === 'done') return DONE
  if (!isTime(time)) return undefined
  if (every === 'week') return { every, day: week, time }
  return every === 'month' ? { every, day: month, time } : { every, time }
}

const HOUR = 3_600_000

/** What is stored as `read` makes it out, worked out again each hour: clocks change on one. `read` is one of the model's. */
export function useSeen<S, T extends ReleaseTiming>(
  stored: S,
  read: (stored: S, here: string, now: number) => Seen<T>,
): Seen<T> {
  const hour = Math.floor(useNow() / HOUR) * HOUR
  const text = JSON.stringify(stored)
  return useMemo(() => read(JSON.parse(text) as S, zoneHere().zone, hour), [read, text, hour])
}
