// What a crew is asked for regularly (#994): each request with when it comes round in this person's own time, a form
// to ask for another or change one, and Run now, which says what it starts and what that may cost. The line that the
// operator reads is shown under Advanced alone. One whose times no choice says stays as somebody wrote it.

import { useContext, useEffect, useId, useRef, useState, type FormEvent, type MouseEvent } from 'react'
import { RUN_SCHEDULE, type CrewWriter } from '../../k8s/crews'
import { canWrite } from '../../k8s/session'
import type { Crew, CrewSchedule, CrewScheduleStatus, Problem } from '../../k8s/types'
import { ApiError } from '../../k8s/watch'
import { SessionContext, useNow } from '../../lib/hooks'
import { useAdvanced } from '../../lib/prefs'
import { appOf } from '../../model/crewHelpers'
import {
  dueAtOnce,
  EXAMPLES,
  MAX_REQUEST,
  MAX_SCHEDULES,
  momentText,
  nameFor,
  nextOf,
  oddDay,
  seenSchedule,
  timeText,
  toCron,
  UTC,
  zoneHere,
  type Timing,
} from '../../model/timing'
import { Said, When } from '../bits'
import { CantAct } from '../WhoActs'
import { writeError, type WriteError } from '../problems/errors'
import { FormError } from '../problems/PromptForm'
import { useOpenForm } from '../settings/useOpenForm'
import { Button } from '../ui/kit'
import { SaveOrNot, SeenTiming, SeenZone, TimingFields, ZoneSaid } from './TimingFields'
import { useSeen, useTiming } from './useTiming'
import '../problems/whereItGoes.css'
import './crews.css'

/** The form that is open: for a new request, or on the one of this name; another `turn` opens it anew. */
interface Open {
  name: string | undefined
  turn: number
}

export function Schedules({ crew, problems, writer }: { crew: Crew; problems: Problem[]; writer: CrewWriter }) {
  const can = canWrite(useContext(SessionContext), 'setting')
  const { open, done, doneRef, show, close } = useOpenForm<Open>()
  const schedules = crew.spec.schedules ?? []
  const scheduled = crew.status?.conditions?.find((c) => c.type === 'Scheduled')
  // The one a person asked to run now, while its issue isn't there yet.
  const asked = crew.metadata.annotations?.[RUN_SCHEDULE]
  const form = (schedule?: CrewSchedule) => (
    <ScheduleForm
      key={`${open?.name}|${open?.turn}`}
      {...{ crew, schedule, writer }}
      onDone={close}
      onCancel={() => close()}
      onAgain={() => show({ name: open?.name, turn: (open?.turn ?? 0) + 1 })}
    />
  )
  // The one a form is on may be gone meanwhile.
  const adding = open && open.name === undefined
  return (
    <section className="panel crew-panel" aria-labelledby="crew-schedules">
      <h2 className="panel-title small-title" id="crew-schedules">
        Ask for something regularly
      </h2>
      <p className="panel-text">
        Each time it comes round, the crew makes an issue of it and works on that like on any other. While the last one
        is still open, a time is passed over.{crew.spec.paused ? ' This crew is paused, so nothing starts now.' : ''}
      </p>
      {scheduled && (asked || scheduled.status !== 'True') ? (
        <p className="panel-text" role={scheduled.status === 'True' ? 'status' : 'alert'}>
          <Said text={scheduled.message} />
        </p>
      ) : null}
      {schedules.length ? (
        <ul className="timers">
          {schedules.map((s) => (
            <li key={s.name}>
              <Request
                crew={crew}
                schedule={s}
                status={crew.status?.schedules?.find((x) => x.name === s.name)}
                asked={asked === s.name}
                app={appOf(crew, problems)}
                writer={can === 'act' && !open ? writer : undefined}
                onChange={() => show({ name: s.name, turn: 0 })}
                onRemoved={() => close('Removed. What it asked for before goes on.')}
              />
              {open?.name === s.name ? form(s) : null}
            </li>
          ))}
        </ul>
      ) : (
        <p className="panel-text">
          <strong>Nothing yet.</strong> It works only on the issues it gets.
        </p>
      )}
      {schedules.length && !open ? (
        <p className="field-hint">
          <ZoneSaid />
        </p>
      ) : null}
      {adding ? (
        form()
      ) : can !== 'act' ? (
        <CantAct can={can} what="ask for something regularly" />
      ) : schedules.length >= MAX_SCHEDULES ? (
        <p className="field-hint">A crew takes {MAX_SCHEDULES} of these at most. Remove one to ask for another.</p>
      ) : open ? null : (
        <div className="form-row where-buttons">
          <Button variant="secondary" size="s" onClick={() => show({ name: undefined, turn: 0 })}>
            Ask for something
          </Button>
        </div>
      )}
      {done ? (
        <p className="form-done" role="status" tabIndex={-1} ref={doneRef}>
          {done}
        </p>
      ) : null}
    </section>
  )
}

function Request({
  crew,
  schedule,
  status,
  asked,
  app,
  writer,
  onChange,
  onRemoved,
}: {
  crew: Crew
  schedule: CrewSchedule
  status: CrewScheduleStatus | undefined
  asked: boolean
  app: Problem | undefined
  /** Unset where the page can't change it, and while a form is open. */
  writer: CrewWriter | undefined
  onChange: () => void
  onRemoved: () => void
}) {
  const id = useId()
  const seen = useSeen(schedule, seenSchedule)
  const [advanced] = useAdvanced()
  const [sure, setSure] = useState<'run' | 'remove'>()
  const [sending, setSending] = useState(false)
  const [error, setError] = useState<WriteError>()
  // Asked for at this state of the schedule: the button is back once its issue is filed.
  const [ran, setRan] = useState<string>()
  const state = status?.lastFiled ?? 'none'
  const waits = asked || ran === state
  const ns = crew.metadata.namespace ?? ''
  const { name } = crew.metadata

  async function send(write: () => Promise<void>, then: () => void) {
    setSending(true)
    setError(undefined)
    try {
      await write()
      setSure(undefined)
      then()
    } catch (err) {
      setError(writeError(err))
    } finally {
      setSending(false)
    }
  }
  const run = (w: CrewWriter) =>
    send(
      () => w.runSchedule(ns, name, schedule.name),
      () => setRan(state),
    )
  const remove = (w: CrewWriter) => {
    const at = (crew.spec.schedules ?? []).indexOf(schedule)
    return send(() => w.setSchedule(ns, name, at, schedule, null), onRemoved)
  }
  const ask = (what: 'run' | 'remove') => {
    setError(undefined)
    setSure(what)
  }
  // The question takes the focus from the button it stands in for, and gives it back.
  const question = useRef<HTMLDivElement>(null)
  const buttons = useRef<HTMLDivElement>(null)
  const was = useRef(sure)
  useEffect(() => {
    if (sure) question.current?.focus()
    else if (was.current) buttons.current?.focus()
    was.current = sure
  }, [sure])
  // The second press of a double click is no answer.
  const once = (answer: () => Promise<void>) => (e: MouseEvent) => {
    if (e.detail < 2) void answer()
  }

  return (
    <div className="timer" role="group" aria-labelledby={`${id}-when`}>
      <strong id={`${id}-when`}>
        <SeenTiming seen={seen} />
      </strong>
      <p className="timer-goal">{schedule.goal}</p>
      <p className="field-hint">
        {status?.next ? (
          <>
            Next: <time dateTime={status.next}>{momentText(status.next)}</time>.{' '}
          </>
        ) : null}
        <SeenZone seen={seen} />
      </p>
      <p className="field-hint">
        {status?.lastIssue ? (
          <>
            Last asked in issue #{status.lastIssue}, <When at={status.lastFiled} />.
          </>
        ) : (
          'Not asked yet.'
        )}{' '}
        Its issues are called <span className="mono">{schedule.name}</span>.
      </p>
      {advanced ? (
        <p className="field-hint mono">
          {schedule.cron} ({schedule.timeZone || UTC})
        </p>
      ) : null}
      {writer && sure ? (
        <div className="where-fault timer-sure" tabIndex={-1} ref={question}>
          {sure === 'run' ? (
            <p>
              This starts one issue now, as when its time comes. <Cost crew={crew} app={app} />
              {crew.spec.paused
                ? ' The crew is paused, so it waits until you resume it.'
                : status?.lastIssue
                  ? ` If #${status.lastIssue} is still open, it waits until that is closed.`
                  : ''}
            </p>
          ) : (
            <p>The crew is not asked for this again. What it asked for before goes on.</p>
          )}
          <div className="form-row where-buttons">
            {sure === 'run' ? (
              <Button variant="primary" size="s" disabled={sending} onClick={once(() => run(writer))}>
                {sending ? 'Starting…' : 'Start one now'}
              </Button>
            ) : (
              <Button variant="danger" size="s" disabled={sending} onClick={once(() => remove(writer))}>
                {sending ? 'Removing…' : 'Remove it'}
              </Button>
            )}
            <Button variant="ghost" size="s" disabled={sending} onClick={() => setSure(undefined)}>
              Cancel
            </Button>
          </div>
        </div>
      ) : writer ? (
        <div className="form-row where-buttons" tabIndex={-1} ref={buttons}>
          <Button variant="secondary" size="s" disabled={waits} onClick={() => ask('run')}>
            {waits ? 'Asked to run now' : 'Run now'}
          </Button>
          <Button variant="secondary" size="s" onClick={onChange}>
            Change
          </Button>
          <Button variant="ghost" size="s" onClick={() => ask('remove')}>
            Remove
          </Button>
        </div>
      ) : null}
      {error ? <FormError error={error} /> : null}
    </div>
  )
}

/** What one issue of this crew may cost. */
function Cost({ crew, app }: { crew: Crew; app: Problem | undefined }) {
  const attempt = crew.spec.taskBudgetUSD ?? app?.spec.crewDefaults?.taskBudgetUSD
  const day = app?.spec.dailyBudgetUSD
  return (
    <>
      It costs what any issue does:{' '}
      {attempt
        ? `up to three attempts, and an attempt that has cost $${attempt} waits for you.`
        : 'up to three attempts, with no limit yet on what one may cost.'}
      {day ? ` All of the app’s work together stops for the day at $${day}.` : ''}
    </>
  )
}

const FIRST: Timing = { every: 'week', day: 1, time: '06:00' }

function ScheduleForm({
  crew,
  schedule,
  writer,
  onDone,
  onCancel,
  onAgain,
}: {
  crew: Crew
  /** The one to change, as it is now; unset for a new one. */
  schedule?: CrewSchedule
  writer: CrewWriter
  onDone: (said: string) => void
  onCancel: () => void
  onAgain: () => void
}) {
  const id = useId()
  const now = useNow()
  const zone = zoneHere()
  const [was] = useState(schedule)
  const [goal, setGoal] = useState(schedule?.goal ?? '')
  const [example, setExample] = useState<(typeof EXAMPLES)[number]>()
  const [seen] = useState(() => (schedule ? seenSchedule(schedule, zone.zone, now) : undefined))
  const form = useTiming(seen, FIRST)
  const [sending, setSending] = useState(false)
  const [error, setError] = useState<WriteError>()
  const [stale, setStale] = useState(false)
  const moved = !sending && (stale || JSON.stringify(was) !== JSON.stringify(schedule))
  const timing = form.changed && form.timing?.every !== 'done' ? form.timing : undefined
  const reworded = goal.trim() !== (was?.goal.trim() ?? '')
  const since = crew.status?.schedules?.find((s) => s.name === was?.name)?.since
  const atOnce = Boolean(was && timing && dueAtOnce(timing, zone.zone, since, now))
  const odd = timing && oddDay(timing, zone.zone, now)
  const first = timing && nextOf(timing, zone.zone, now)

  async function submit(e: FormEvent) {
    e.preventDefault()
    if (sending || moved || !goal.trim() || !form.whole || !(reworded || form.changed)) return
    setSending(true)
    setError(undefined)
    // Only what was chosen here is new: a time that was left alone stays as it is written.
    const when = timing ? { cron: toCron(timing), timeZone: zone.zone } : {}
    const said = reworded ? goal.trim() : (was?.goal ?? '')
    const { namespace = '', name } = crew.metadata
    const all = crew.spec.schedules ?? []
    try {
      if (was) {
        const at = all.findIndex((s) => s.name === was.name)
        await writer.setSchedule(namespace, name, at, was, { ...was, ...when, goal: said })
      } else if (timing) {
        const wanted = example && said === example.goal ? example.name : undefined
        const called = nameFor(
          said,
          all.map((s) => s.name),
          wanted,
        )
        await writer.addSchedule(namespace, name, {
          name: called,
          cron: toCron(timing),
          timeZone: zone.zone,
          goal: said,
        })
      }
      onDone(first && !atOnce ? `Saved. The next time is ${momentText(first)}.` : 'Saved.')
    } catch (err) {
      setStale(Boolean(was) && err instanceof ApiError && err.code === 409)
      setError(writeError(err))
      setSending(false)
    }
  }

  return (
    <form
      className="where-form"
      onSubmit={(e) => void submit(e)}
      aria-label={was ? 'Change what it is asked for' : 'Ask for something regularly'}
    >
      <fieldset disabled={sending} className="crew-fields">
        <div className="rules-field">
          <label className="field-label" htmlFor={`${id}-goal`}>
            What to ask for
          </label>
          <textarea
            id={`${id}-goal`}
            className="input"
            rows={4}
            required
            maxLength={MAX_REQUEST}
            value={goal}
            aria-describedby={was ? undefined : `${id}-examples`}
            onChange={(e) => setGoal(e.target.value)}
          />
          {was ? null : (
            <div className="timer-examples" id={`${id}-examples`}>
              <span className="field-hint">Say it as in an issue, or start from one of these:</span>
              {EXAMPLES.map((x) => (
                <Button
                  key={x.name}
                  variant="secondary"
                  size="s"
                  onClick={() => {
                    setExample(x)
                    setGoal(x.goal)
                  }}
                >
                  {x.title}
                </Button>
              ))}
            </div>
          )}
        </div>
        <TimingFields form={form} choices={['day', 'weekday', 'week', 'month']} />
      </fieldset>
      <div aria-live="polite" className="timer-notes">
        {atOnce ? (
          <p className="where-fault">
            This time has passed since it was last asked for, so one issue starts right after you save.
          </p>
        ) : first ? (
          <p className="field-hint">{`${was ? 'The next time' : 'The first time'} is ${momentText(first)}.`}</p>
        ) : null}
        {odd && timing ? (
          <p className="field-hint">
            {`On ${dayText(odd.shown)} the clocks change and ${timeText(timing.time)} `}
            {odd.times
              ? 'comes twice, so it is asked for twice that day.'
              : 'is skipped, so it is not asked for that day.'}
          </p>
        ) : null}
      </div>
      <SaveOrNot
        {...{ sending, moved, error, onCancel, onAgain }}
        same={Boolean(was) && !reworded && !form.changed}
        off={!goal.trim() || !form.whole}
        label={atOnce ? 'Save and start one now' : 'Save'}
      />
    </form>
  )
}

/** The day of a clock's time that is written as UTC. */
const dayText = (shown: number) =>
  new Intl.DateTimeFormat(undefined, { timeZone: UTC, day: 'numeric', month: 'long' }).format(shown)
