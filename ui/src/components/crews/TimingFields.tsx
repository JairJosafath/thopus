// How often something comes round and at what time, as a person chooses it (#994): the same fields for what a crew
// is asked for regularly and for when releases go out. What the choices can't show stays as it is until another is
// picked.

import { useId } from 'react'
import type { WriteError } from '../problems/errors'
import { FormError } from '../problems/PromptForm'
import { Button } from '../ui/kit'
import { AS_IS, type Picked, type PickedTiming } from './useTiming'
import {
  DAYS,
  type DONE,
  LAST_DAY,
  sameTiming,
  timingText,
  zoneHere,
  zoneText,
  type Every,
  type ReleaseTiming,
  type Seen,
} from '../../model/timing'

const WORDS: Record<Every | typeof DONE.every, string> = {
  done: 'Each when it is done',
  day: 'Every day',
  weekday: 'Every weekday, Monday to Friday',
  week: 'Every week',
  month: 'Every month',
}

export function TimingFields({ form, choices }: { form: PickedTiming; choices: (Every | typeof DONE.every)[] }) {
  const id = useId()
  const { picked, pick, stored } = form
  const timed = picked.every !== AS_IS && picked.every !== 'done'
  // The same time as stored, by clocks that don't move with this person's.
  const drifts = stored?.differs === 'varies' && stored.here && sameTiming(form.timing, stored.here)
  return (
    <>
      <div className="timing">
        <div className="rules-field">
          <label className="field-label" htmlFor={`${id}-every`}>
            How often
          </label>
          <select
            id={`${id}-every`}
            className="input"
            value={picked.every}
            onChange={(e) => pick({ every: e.target.value as Picked['every'] })}
          >
            {stored && !stored.here ? <option value={AS_IS}>As it is now</option> : null}
            {choices.map((every) => (
              <option key={every} value={every}>
                {WORDS[every]}
              </option>
            ))}
          </select>
        </div>
        {picked.every === 'week' ? (
          <div className="rules-field">
            <label className="field-label" htmlFor={`${id}-week`}>
              Day
            </label>
            <select
              id={`${id}-week`}
              className="input"
              value={picked.week}
              onChange={(e) => pick({ week: Number(e.target.value) })}
            >
              {/* Monday first. */}
              {[1, 2, 3, 4, 5, 6, 0].map((day) => (
                <option key={day} value={day}>
                  {DAYS[day]}
                </option>
              ))}
            </select>
          </div>
        ) : null}
        {picked.every === 'month' ? (
          <div className="rules-field">
            <label className="field-label" htmlFor={`${id}-month`}>
              Day of the month
            </label>
            <select
              id={`${id}-month`}
              className="input"
              value={picked.month}
              onChange={(e) => pick({ month: Number(e.target.value) })}
            >
              {Array.from({ length: LAST_DAY }, (_, i) => i + 1).map((day) => (
                <option key={day} value={day}>
                  {day}
                </option>
              ))}
            </select>
          </div>
        ) : null}
        {timed ? (
          <div className="rules-field">
            <label className="field-label" htmlFor={`${id}-time`}>
              Time
            </label>
            <input
              id={`${id}-time`}
              className="input"
              type="time"
              required
              aria-describedby={`${id}-zone`}
              value={picked.time}
              onChange={(e) => pick({ time: e.target.value })}
            />
          </div>
        ) : null}
      </div>
      {timed ? (
        <p className="field-hint" id={`${id}-zone`}>
          <ZoneSaid always={!drifts || form.mine} />
        </p>
      ) : null}
      {drifts ? (
        <label className="crew-check">
          <input type="checkbox" checked={form.mine} onChange={(e) => form.setMine(e.target.checked)} />
          <span>
            <span className="field-label">Keep it at this time on my clock, summer and winter</span>{' '}
            <span className="field-hint">Now it follows the clocks of {zoneText(stored.zone)}.</span>
          </span>
        </label>
      ) : null}
    </>
  )
}

/** When it comes round, in this person's time where that can be said. */
export function SeenTiming({ seen: { here, there, zone } }: { seen: Seen<ReleaseTiming> }) {
  if (here) return timingText(here)
  return there ? `${timingText(there)} in ${zoneText(zone)}` : 'At times somebody wrote by hand'
}

/** Whose time that is, and what a change of the clocks does to it. */
export function SeenZone({ seen: { here, there, zone, differs } }: { seen: Seen<ReleaseTiming> }) {
  if (there?.every === 'done') return null
  if (!there) return 'The choices here can’t show these times. They stay as they are until you choose another.'
  if (!differs) return 'This browser doesn’t know that time zone.'
  if (differs === 'same') return null
  const set = here ? `It is set to ${lower(timingText(there))} in ${zoneText(zone)}.` : ''
  if (differs === 'fixed') return set || null
  return `${set} Clocks there don’t change when yours do, so here it can come an hour earlier or later in part of the year.`.trim()
}
const lower = (text: string) => text[0].toLowerCase() + text.slice(1)

/** Whose time it is. */
export function ZoneSaid({ always }: { always?: boolean }) {
  const { zone, known } = zoneHere()
  return known
    ? `Times are in your time zone, ${zoneText(zone)}${always ? ', also when its clocks change' : ''}.`
    : 'Times are in UTC: this browser doesn’t say which time zone you are in.'
}

/** The end of a form on one thing: its button, and what somebody else changed meanwhile. */
export function SaveOrNot({
  sending,
  moved,
  same,
  off,
  error,
  label = 'Save',
  onCancel,
  onAgain,
}: {
  sending: boolean
  /** Somebody changed it since the form opened: only a fresh look goes on from here. */
  moved: boolean
  /** The form asks for nothing new. */
  same: boolean
  /** Something in it is missing. */
  off: boolean
  error: WriteError | undefined
  label?: string
  onCancel: () => void
  onAgain: () => void
}) {
  return (
    <>
      <div className="form-row where-buttons">
        {moved ? (
          <Button variant="primary" size="s" onClick={onAgain}>
            Look again
          </Button>
        ) : (
          <Button variant="primary" size="s" type="submit" disabled={sending || same || off}>
            {sending ? 'Saving…' : label}
          </Button>
        )}
        <Button variant="ghost" size="s" disabled={sending} onClick={onCancel}>
          Cancel
        </Button>
        {same && !moved && !off ? <span className="field-hint">That is how it is now.</span> : null}
      </div>
      {moved ? (
        <p className="where-fault" role="alert">
          Somebody changed this while you had it open. Look at it as it is now.
        </p>
      ) : error ? (
        <FormError error={error} />
      ) : null}
    </>
  )
}
