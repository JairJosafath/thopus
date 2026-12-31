// When releases go out (#994): on an app for all its crews, and on a crew that no app made for itself. The operator
// writes an app's choice on the crews it made, so on such a crew it is only read, with the way to where it is set.

import { useContext, useState, type FormEvent, type ReactNode } from 'react'
import type { CrewWriter } from '../../k8s/crews'
import type { ProblemWriter } from '../../k8s/problems'
import { canWrite } from '../../k8s/session'
import type { Crew, Problem, ReleaseCadence, Unit } from '../../k8s/types'
import { ApiError } from '../../k8s/watch'
import { SessionContext, useNow } from '../../lib/hooks'
import { useAdvanced } from '../../lib/prefs'
import { appOf } from '../../model/crewHelpers'
import { titleOf } from '../../model/describe'
import { DONE, dueAtOnce, momentText, seenCadence, toCadence, zoneHere } from '../../model/timing'
import { listed, withoutReleases } from '../../model/whereItGoes'
import { CantAct } from '../WhoActs'
import { pageHref } from '../objects/links'
import { writeError, type WriteError } from '../problems/errors'
import { useOpenForm } from '../settings/useOpenForm'
import { Button } from '../ui/kit'
import { SaveOrNot, SeenTiming, SeenZone, TimingFields, ZoneSaid } from './TimingFields'
import { useSeen, useTiming } from './useTiming'
import '../problems/whereItGoes.css'
import './crews.css'

/** What an app has that says nothing, and a crew (the CRD's defaults). */
const APP_DEFAULT: ReleaseCadence = { every: 'Day' }
const CREW_DEFAULT: ReleaseCadence = { every: 'Release' }

/** On an app's settings. */
export function AppReleases({
  problem,
  units,
  crews,
  writer,
}: {
  problem: Problem
  /** Its own parts. */
  units: Unit[]
  /** All of the project's. */
  crews: Crew[]
  writer: ProblemWriter
}) {
  const made = crews.filter((c) => appOf(c, [problem]))
  // An app somebody wrote by hand has no crews of its own: each says for itself.
  if (!problem.spec.idea && !made.length) return null
  const off = withoutReleases(units, made)
  const cuts = made.map((c) => c.status?.lastCut).filter((at) => at !== undefined)
  return (
    <section className="panel crew-panel" aria-labelledby="when-releases">
      <h2 className="panel-title small-title" id="when-releases">
        When releases go out
      </h2>
      <Cadence
        cadence={problem.spec.releaseCadence ?? APP_DEFAULT}
        read={problem.spec.releaseCadence}
        since={cuts.sort()[0]}
        what="change when releases go out"
        save={(was, next) => writer.setCadence(problem.metadata.namespace ?? '', problem.metadata.name, was, next)}
      >
        {off.length ? (
          <p className="where-fault">
            Releases are turned off for {listed(off.map((o) => titleOf(o.unit)))}. Turn them on under Where it goes.
          </p>
        ) : null}
      </Cadence>
    </section>
  )
}

/** On a crew's page, with its releases. */
export function CrewReleases({ crew, problems, writer }: { crew: Crew; problems: Problem[]; writer: CrewWriter }) {
  const app = appOf(crew, problems)
  const ns = crew.metadata.namespace ?? ''
  const cadence = crew.spec.releaseCadence ?? CREW_DEFAULT
  return (
    <div className="crew-cost" role="group" aria-labelledby="crew-when-releases">
      <h3 className="crew-heading" id="crew-when-releases">
        When releases go out
      </h3>
      {app ? (
        <>
          <Says cadence={cadence} next={crew.status?.nextCut} />
          <p className="panel-text">
            It is set for the whole app.{' '}
            <a href={pageHref(ns, 'Problem', app.metadata.name, 'settings')}>Change it in the app’s settings</a>
          </p>
        </>
      ) : (
        <Cadence
          cadence={cadence}
          read={crew.spec.releaseCadence}
          since={crew.status?.lastCut}
          next={crew.status?.nextCut}
          what="change when releases go out"
          save={(was, next) => writer.setCadence(ns, crew.metadata.name, was, next)}
        />
      )}
    </div>
  )
}

/** When they go out, in words: what everybody sees. */
function Says({ cadence, next }: { cadence: ReleaseCadence; next?: NonNullable<Crew['status']>['nextCut'] }) {
  const seen = useSeen(cadence, seenCadence)
  const [advanced] = useAdvanced()
  const done = seen.there?.every === 'done'
  return (
    <>
      <p className="panel-text">
        <strong>
          <SeenTiming seen={seen} />.
        </strong>{' '}
        {done ? 'It waits for no set time.' : 'What is finished by then goes out in one release, the rest in the next.'}
      </p>
      {done ? null : (
        <p className="field-hint">
          {seen.differs === 'same' ? <ZoneSaid /> : <SeenZone seen={seen} />}
          {next?.time ? (
            <>
              {' '}
              Next: <time dateTime={next.time}>{momentText(next.time)}</time>
              {next.release ? '.' : ', if anything is finished by then.'}
            </>
          ) : null}
        </p>
      )}
      {advanced && !done ? (
        <p className="field-hint mono">
          {[cadence.every, cadence.weekday, cadence.at, cadence.timeZone].filter(Boolean).join(' · ')}
        </p>
      ) : null}
    </>
  )
}

function Cadence({
  cadence,
  read,
  since,
  next,
  what,
  save,
  children,
}: {
  cadence: ReleaseCadence
  /** As it is stored, which may be nothing. */
  read: ReleaseCadence | undefined
  since: string | undefined
  next?: NonNullable<Crew['status']>['nextCut']
  what: string
  save: (was: ReleaseCadence | undefined, next: ReleaseCadence) => Promise<void>
  children?: ReactNode
}) {
  const can = canWrite(useContext(SessionContext), 'setting')
  const { open, done, doneRef, show, close } = useOpenForm<number>()
  return (
    <>
      <Says cadence={cadence} next={next} />
      {children}
      {can !== 'act' ? (
        <CantAct can={can} what={what} />
      ) : open !== undefined ? (
        <CadenceForm
          key={open}
          {...{ cadence, read, since, save }}
          onDone={close}
          onCancel={() => close()}
          onAgain={() => show(open + 1)}
        />
      ) : (
        <div className="form-row where-buttons">
          <Button variant="secondary" size="s" onClick={() => show(0)}>
            Change when
          </Button>
        </div>
      )}
      {done ? (
        <p className="form-done" role="status" tabIndex={-1} ref={doneRef}>
          {done}
        </p>
      ) : null}
    </>
  )
}

function CadenceForm({
  cadence,
  read,
  since,
  save,
  onDone,
  onCancel,
  onAgain,
}: {
  cadence: ReleaseCadence
  read: ReleaseCadence | undefined
  since: string | undefined
  save: (was: ReleaseCadence | undefined, next: ReleaseCadence) => Promise<void>
  onDone: (said: string) => void
  onCancel: () => void
  onAgain: () => void
}) {
  const now = useNow()
  const zone = zoneHere()
  const [was] = useState(read)
  const form = useTiming(useSeen(cadence, seenCadence), { every: 'week', day: 5, time: '18:00' })
  const [sending, setSending] = useState(false)
  const [error, setError] = useState<WriteError>()
  const [stale, setStale] = useState(false)
  const moved = !sending && (stale || JSON.stringify(was) !== JSON.stringify(read))
  const { timing, changed, whole } = form
  const atOnce =
    changed && timing && (timing.every === DONE.every || dueAtOnce(timing, zone.zone, since, now)) ? timing : undefined

  async function submit(e: FormEvent) {
    e.preventDefault()
    const next = timing && toCadence(timing, zone.zone)
    if (sending || moved || !changed || !next) return
    setSending(true)
    setError(undefined)
    try {
      await save(was, next)
      onDone('Saved. It counts from now on.')
    } catch (err) {
      setStale(err instanceof ApiError && err.code === 409)
      setError(writeError(err))
      setSending(false)
    }
  }

  return (
    <form className="where-form" onSubmit={(e) => void submit(e)} aria-label="When releases go out">
      <fieldset disabled={sending} className="crew-fields">
        <TimingFields form={form} choices={['done', 'day', 'week']} />
      </fieldset>
      <div aria-live="polite">
        {atOnce ? (
          <p className="where-fault">
            {atOnce.every === DONE.every
              ? 'A release that is done by now goes out right after you save.'
              : 'This time has passed since releases last went out, so what is finished now goes out right after you save.'}
          </p>
        ) : null}
      </div>
      <SaveOrNot {...{ sending, moved, error, onCancel, onAgain }} same={!changed} off={!whole} />
    </form>
  )
}
