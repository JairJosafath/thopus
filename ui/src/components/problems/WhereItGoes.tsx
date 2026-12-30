// Where an app goes (#994): one ordered list of environments for all its
// parts, "staging, then production" in one click, what still misses, and a
// line for each part that differs. PartGoes is the same on a part's own page.
// The list is written on each part (model/whereItGoes.ts); the CRD judges it.

import { useContext, useId, useState, type FormEvent, type ReactNode } from 'react'
import type { CrewWriter } from '../../k8s/crews'
import { canWrite } from '../../k8s/session'
import type { Crew, Problem, Unit } from '../../k8s/types'
import { setDeploys, type DeployChange, type DeployFailure, type UnitWriter } from '../../k8s/units'
import { SessionContext } from '../../lib/hooks'
import { deploysOf } from '../../model/deploys'
import { titleOf } from '../../model/describe'
import { environmentState } from '../../model/settingsState'
import {
  addStop,
  appRoute,
  asks,
  changeStop,
  clashOf,
  inWords,
  isStagingThenProduction,
  listed,
  MAX_STOPS,
  partRoute,
  reach,
  sameStops,
  setAfter,
  stagingThenProduction,
  stopsOf,
  takenOut,
  takeOut,
  tiers,
  whereToStop,
  whoLetsIn,
  withoutReleases,
  type Left,
  type PartRoute,
  type Places,
  type Stop,
} from '../../model/whereItGoes'
import { CantAct } from '../WhoActs'
import { pageHref, settingsHref } from '../objects/links'
import { useOpenForm } from '../settings/useOpenForm'
import { Button, ButtonLink } from '../ui/kit'
import { writeError, type WriteError } from './errors'
import { FormError } from './PromptForm'
import './whereItGoes.css'

const goes = (parts: unknown[], one: string, many: string) => (parts.length === 1 ? one : many)
const settingsLink = (label: string) => <a href={settingsHref('environments')}>{label}</a>

/** What stands in the form's place while a write from the summary runs, and what it answered. */
function useSend(writer: UnitWriter, ns: string) {
  const [sending, setSending] = useState<string>()
  const [failed, setFailed] = useState<DeployFailure[]>([])
  async function send(what: string, changes: DeployChange[]): Promise<boolean> {
    setSending(what)
    setFailed([])
    const answer = await setDeploys(writer, ns, changes)
    setFailed(answer.failed)
    setSending(undefined)
    return !answer.failed.length
  }
  return { sending, failed, send }
}

const changeOf = (unit: Unit, stops: Stop[]): DeployChange => ({
  name: unit.metadata.name,
  generation: unit.metadata.generation ?? 0,
  stops,
})

/** The app's section: on its page's Settings tab, and on the Problem's page in Advanced mode. */
export function WhereItGoes({
  problem,
  units,
  crews,
  places,
  placesRead = true,
  writer,
  crewWriter,
}: {
  problem: Problem
  /** Its own parts. */
  units: Unit[]
  crews: Crew[]
  places: Places
  /** Whether the environments could be read: "there is none" is said only then. */
  placesRead?: boolean
  writer: UnitWriter
  crewWriter: CrewWriter
}) {
  const ns = problem.metadata.namespace ?? ''
  const can = canWrite(useContext(SessionContext), 'setting')
  const act = can === 'act'
  const { open, done, doneRef, show, close } = useOpenForm<number>()
  const { sending, failed, send } = useSend(writer, ns)
  const { targets } = places
  const route = appRoute(units, places)
  const { first, last } = tiers(targets)
  // One of each: the one click needs no question.
  const two =
    !route.stops.length && first.length === 1 && last.length === 1
      ? stagingThenProduction(first[0].metadata.name, last[0].metadata.name)
      : undefined
  const quick = two && !clashOf(two, targets) ? two : undefined
  const parts = quick ? units.map((u) => partRoute(u, quick, places)) : route.parts
  const quickChanges = quick
    ? parts.filter((p) => p.app.length).map((p) => changeOf(p.unit, p.app))
    : ([] as DeployChange[])

  async function write(what: string, changes: DeployChange[], stops: Stop[]) {
    if (await send(what, changes)) close(saved(stops))
  }

  let body: ReactNode
  if (!units.length)
    body = <p className="panel-text">It has no parts yet. Once it has, choose here where their versions go.</p>
  else if (!placesRead) body = <p className="panel-text">The project’s environments can’t be read now.</p>
  else if (!targets.length && !route.stops.length)
    body = (
      <>
        <p className="panel-text">
          <strong>Nowhere yet.</strong> A version goes to an environment, such as a cloud account or a page of releases,
          and this project has none.
        </p>
        <div className="form-row">
          <ButtonLink variant="secondary" size="s" href={settingsHref('environments')}>
            Add an environment
          </ButtonLink>
        </div>
      </>
    )
  else
    body = (
      <>
        <p className="panel-text">
          {route.stops.length ? (
            <>
              <strong>{inWords(route.stops)}</strong>
              <span className="field-hint where-hint">{whoLetsIn(route.stops, targets)}</span>
            </>
          ) : (
            <>
              <strong>Nowhere yet.</strong> A version stays on the Git host until you choose where it goes.
            </>
          )}
        </p>
        {/* The form says the same of each part. */}
        {open === undefined ? (
          <PartLines
            ns={ns}
            parts={parts}
            stops={quick ?? route.stops}
            planned={Boolean(quick)}
            act={act}
            sending={sending}
            onSame={(p) => void write(p.unit.metadata.name, [changeOf(p.unit, p.app)], p.app)}
          />
        ) : null}
        <Faults stops={route.stops} places={places} />
        <Kept ns={ns} units={units} />
        {!route.stops.length && !(first.length && last.length) ? (
          <p className="field-hint">
            For staging, then production you need one environment for each: there is none for{' '}
            {first.length ? 'production' : 'development'} yet. {settingsLink('Add one in Settings')}, or choose from
            what there is.
          </p>
        ) : null}
        <ReleasesOff
          units={parts.filter((p) => p.standing !== 'cannot').map((p) => p.unit)}
          crews={crews}
          planned={Boolean(problem.spec.idea)}
          act={act}
          writer={crewWriter}
        />
        {act && open === undefined ? (
          <div className="form-row where-buttons">
            {quick && quickChanges.length ? (
              <Button
                variant="primary"
                size="s"
                disabled={sending !== undefined}
                onClick={() => void write('all', quickChanges, quick)}
              >
                {sending === 'all' ? 'Saving…' : `Send it to ${inWords(quick)}`}
              </Button>
            ) : null}
            <Button variant="secondary" size="s" disabled={sending !== undefined} onClick={() => show(0)}>
              {route.stops.length ? 'Change where it goes' : 'Choose where it goes'}
            </Button>
            {quick && quickChanges.length ? <span className="field-hint">{whoLetsIn(quick, targets)}</span> : null}
          </div>
        ) : null}
        <Failures failed={failed} units={units} />
        {done ? (
          <p ref={doneRef} className="form-done" role="status" tabIndex={-1}>
            {done}
          </p>
        ) : null}
        {open !== undefined ? (
          <RouteForm
            key={open}
            ns={ns}
            route={route}
            places={places}
            writer={writer}
            onDone={close}
            onCancel={() => close()}
            onAgain={() => show(open + 1)}
          />
        ) : null}
        {act ? null : <CantAct can={can} what="change where it goes" />}
      </>
    )
  return (
    <section className="panel where-it-goes" aria-label={`Where ${titleOf(problem)} goes`}>
      <h2 className="panel-title small-title">Where it goes</h2>
      {body}
    </section>
  )
}

/** The part's own list, under its deploys on its page. */
export function PartGoes({
  unit,
  crews,
  planned,
  places,
  placesRead = true,
  writer,
  crewWriter,
}: {
  unit: Unit
  crews: Crew[]
  /** Whether a planner works on its app. */
  planned: boolean
  places: Places
  placesRead?: boolean
  writer: UnitWriter
  crewWriter: CrewWriter
}) {
  const ns = unit.metadata.namespace ?? ''
  const can = canWrite(useContext(SessionContext), 'setting')
  const { open, done, doneRef, show, close } = useOpenForm<number>()
  const stops = stopsOf(unit)
  const none = !places.targets.length
  return (
    <div className="where-it-goes">
      {stops.length ? null : (
        <p className="panel-text">
          <strong>Nowhere yet.</strong> Its versions stay on the Git host.
        </p>
      )}
      <Faults stops={stops} places={places} />
      <ReleasesOff units={[unit]} crews={crews} planned={planned} act={can === 'act'} writer={crewWriter} />
      {!placesRead ? (
        <p className="panel-text">The project’s environments can’t be read now.</p>
      ) : none && !stops.length ? (
        <p className="field-hint">This project has no environment yet. {settingsLink('Add one in Settings')}.</p>
      ) : can !== 'act' ? (
        <CantAct can={can} what="change where it goes" />
      ) : open === undefined ? (
        <div className="form-row where-buttons">
          <Button variant="secondary" size="s" onClick={() => show(0)}>
            {stops.length ? 'Send it somewhere else' : 'Choose where it goes'}
          </Button>
          <a href={pageHref(ns, 'Problem', unit.spec.problemRef.name, 'settings')}>Choose for the whole app</a>
        </div>
      ) : (
        <RouteForm
          key={open}
          ns={ns}
          route={{ stops, parts: [partRoute(unit, stops, places)] }}
          places={places}
          writer={writer}
          onDone={close}
          onCancel={() => close()}
          onAgain={() => show(open + 1)}
        />
      )}
      {done ? (
        <p ref={doneRef} className="form-done" role="status" tabIndex={-1}>
          {done}
        </p>
      ) : null}
    </div>
  )
}

const saved = (stops: Stop[]) =>
  stops.length
    ? `Saved: ${inWords(stops)}. The newest release, if there is one, sets off now.`
    : 'Saved: no new version goes anywhere.'

const leftWords = (left: Left[]) => left.map((l) => `can’t go to ${l.target}: ${l.why}`).join('; ')

/** Each part that isn't simply on the app's way, and those that are. */
function PartLines({
  ns,
  parts,
  stops,
  planned,
  act,
  sending,
  onSame,
}: {
  ns: string
  parts: PartRoute[]
  stops: Stop[]
  /** The list is only what one click would write: a part that goes nowhere yet is no exception. */
  planned: boolean
  act: boolean
  sending: string | undefined
  onSame: (part: PartRoute) => void
}) {
  if (!stops.length) return null
  const same = parts.filter((p) => p.standing === 'same' && !p.left.length)
  const others = parts.filter((p) => !same.includes(p) && !(planned && !p.left.length))
  if (!others.length) return null
  return (
    <ul className="where-parts">
      {same.length ? (
        <li>
          {listed(same.map((p) => p.title))}: {inWords(stops)}.
        </li>
      ) : null}
      {others.map((p) => (
        <li key={p.unit.metadata.name}>
          <span>
            <a href={pageHref(ns, 'Unit', p.unit.metadata.name)}>{p.title}</a>{' '}
            {p.standing === 'differs' ? `goes its own way: ${inWords(p.stops)}` : null}
            {p.standing === 'nowhere' && !planned ? 'goes nowhere yet' : null}
            {p.left.length ? (
              <>
                {p.standing === 'differs' || (p.standing === 'nowhere' && !planned) ? '; it ' : ''}
                {leftWords(p.left)}
              </>
            ) : null}
            .
          </span>
          {act && !planned && p.app.length && !sameStops(p.stops, p.app) ? (
            <Button variant="secondary" size="s" disabled={sending !== undefined} onClick={() => onSame(p)}>
              {sending === p.unit.metadata.name ? 'Saving…' : 'Send it the same way'}
              <span className="visually-hidden">: {p.title}</span>
            </Button>
          ) : null}
        </li>
      ))}
    </ul>
  )
}

/** The places of the list that don't work now, and what to do. */
function Faults({ stops, places: { targets } }: { stops: Stop[]; places: Places }) {
  const clash = clashOf(stops, targets)
  return (
    <>
      {stops.map(({ target: name }) => {
        const target = targets.find((t) => t.metadata.name === name)
        if (!target)
          return (
            <p key={name} className="where-fault">
              There is no environment named {name} here: take it out, or {settingsLink('add it in Settings')}.
            </p>
          )
        const state = environmentState(target)
        return state.tone !== 'error' ? null : (
          <p key={name} className="where-fault">
            {name} isn’t ready. {state.detail} {settingsLink('Open Settings')}
          </p>
        )
      })}
      {clash ? <p className="where-fault">{clashWords(clash)}</p> : null}
    </>
  )
}

/** The parts that a person keeps on a version (GoBack), so that nobody forgets that newer ones wait. */
function Kept({ ns, units }: { ns: string; units: Unit[] }) {
  const kept = units.flatMap((unit) => deploysOf(unit).flatMap((d) => (d.pinned ? [{ unit, ...d }] : [])))
  return kept.map(({ unit, target, pinned }) => (
    <p key={`${unit.metadata.name}/${target}`} className="where-fault">
      {titleOf(unit)} is kept on {pinned} in {target}: newer versions wait.{' '}
      <a href={pageHref(ns, 'Unit', unit.metadata.name)}>
        Change that on its page<span className="visually-hidden">: {titleOf(unit)}</span>
      </a>
    </p>
  ))
}

const clashWords = ([a, b]: [string, string]) =>
  `${a} and ${b} share one Argo CD, which keeps one of them: what goes to ${b} would replace what runs in ${a}, or the other way round. Use only one.`

/** The parts that make no versions, with the button that turns them on. */
function ReleasesOff({
  units,
  crews,
  planned,
  act,
  writer,
}: {
  units: Unit[]
  crews: Crew[]
  planned: boolean
  act: boolean
  writer: CrewWriter
}) {
  const [sending, setSending] = useState(false)
  const [done, setDone] = useState(false)
  const [error, setError] = useState<WriteError>()
  const off = withoutReleases(units, crews)
  async function turnOn() {
    setSending(true)
    setError(undefined)
    try {
      for (const { crew } of off)
        await writer.setReleases(crew.metadata.namespace ?? '', crew.metadata.name, [
          { op: 'add', path: '/spec/tagReleases', value: true },
          { op: 'add', path: '/spec/prepareReleases', value: true },
        ])
      setDone(true)
    } catch (err) {
      setError(writeError(err))
    } finally {
      setSending(false)
    }
  }
  if (!off.length)
    return done ? (
      <p className="form-done" role="status">
        Releases are on.{' '}
        {planned
          ? 'What its agents finish from the next change you ask for goes out as a version.'
          : 'An issue goes out in the version whose milestone it is in, such as v0.1.0 with a due date.'}
      </p>
    ) : null
  return (
    <div className="where-fault">
      <p>
        Releases are turned off for {listed(off.map((o) => titleOf(o.unit)))}, so{' '}
        {goes(off, 'it makes no new versions to send', 'they make no new versions to send')}.
      </p>
      {act ? (
        <Button variant="secondary" size="s" disabled={sending} onClick={() => void turnOn()}>
          {sending ? 'Turning on…' : 'Turn releases on'}
        </Button>
      ) : null}
      {error ? <FormError error={error} /> : null}
    </div>
  )
}

function Failures({ failed, units, tried }: { failed: DeployFailure[]; units: Unit[]; tried?: boolean }) {
  if (!failed.length) return null
  return (
    <div className="where-failed">
      {tried ? <p className="panel-text">Nothing was changed.</p> : null}
      {failed.map(({ name, error, stale }) => {
        const title = titleOf(units.find((u) => u.metadata.name === name) ?? { metadata: { name } })
        const { message, signIn } = writeError(error)
        return (
          <FormError
            key={name}
            error={{
              message: stale
                ? `${title} was changed by somebody else meanwhile, so it stays as it is now. Look again.`
                : `${title} stays as it was: ${message}`,
              signIn,
            }}
          />
        )
      })}
    </div>
  )
}

type Mode = 'nowhere' | 'two' | 'choose'

/** The form: nowhere, staging then production, or a list; for which parts; and what it means before it is saved. */
function RouteForm({
  ns,
  route: now,
  places,
  writer,
  onDone,
  onCancel,
  onAgain,
}: {
  ns: string
  route: { stops: Stop[]; parts: PartRoute[] }
  places: Places
  writer: UnitWriter
  onDone: (said: string) => void
  onCancel: () => void
  /** Starts the form again from how things are now. */
  onAgain: () => void
}) {
  const id = useId()
  // As they were when it opened: the server refuses a change of a part that changed since.
  const [route] = useState(now)
  const { targets } = places
  const { first, last } = tiers(targets)
  const [mode, setMode] = useState<Mode>(() =>
    !route.stops.length
      ? first.length && last.length
        ? 'two'
        : 'choose'
      : isStagingThenProduction(route.stops, targets)
        ? 'two'
        : 'choose',
  )
  const started = mode === 'two' && route.stops.length === 2 ? route.stops.map((s) => s.target) : []
  const [pair, setPair] = useState<[string, string]>([
    started[0] ?? first[0]?.metadata.name ?? '',
    started[1] ?? last[0]?.metadata.name ?? '',
  ])
  const [list, setList] = useState<Stop[]>(route.stops)
  // A part that goes its own way stays there unless it is ticked.
  const [ticked, setTicked] = useState(() =>
    route.parts.filter((p) => p.standing !== 'differs' || route.parts.length === 1).map((p) => p.unit.metadata.name),
  )
  const [sending, setSending] = useState(false)
  const [answer, setAnswer] = useState<{ failed: DeployFailure[]; tried: boolean }>()
  const stops = mode === 'nowhere' ? [] : mode === 'two' ? stagingThenProduction(...pair) : list
  const units = route.parts.map((p) => p.unit)
  const parts = route.parts.map(({ unit, title }) => ({ unit, title, ...reach(stops, unit, places) }))
  const canGo = (p: (typeof parts)[number]) => !stops.length || p.stops.length > 0
  const chosen = parts.filter((p) => ticked.includes(p.unit.metadata.name) && canGo(p))
  // Once some parts are written, only the others are left to send.
  const partly = answer && !answer.tried
  const changes = chosen.filter((p) =>
    partly
      ? answer.failed.some((f) => f.name === p.unit.metadata.name && !f.stale)
      : !sameStops(stopsOf(p.unit), p.stops),
  )
  const clash = clashOf(stops, targets)
  const unread = mode === 'choose' && !list.length
  const away = takenOut(chosen)
  const unasked = stops
    .map((s) => targets.find((t) => t.metadata.name === s.target))
    .filter((t) => t?.spec.tier === 'production' && !asks(t))

  async function submit(e: FormEvent) {
    e.preventDefault()
    if (sending || !changes.length || clash) return
    setSending(true)
    const got = await setDeploys(
      writer,
      ns,
      changes.map((p) => changeOf(p.unit, p.stops)),
    )
    setSending(false)
    if (!got.failed.length && !(partly && answer.failed.some((f) => f.stale))) return onDone(saved(stops))
    // What another try can't change stays said.
    setAnswer({
      tried: got.tried && !partly,
      failed: [...(partly ? answer.failed.filter((f) => f.stale) : []), ...got.failed],
    })
  }
  const edit =
    <T,>(set: (v: T) => void) =>
    (v: T) => {
      setAnswer(undefined)
      set(v)
    }
  const choose = edit(setMode)
  const pick = edit(setPair)
  const relist = edit(setList)
  const tick = edit(setTicked)
  const radio = (value: Mode, label: ReactNode, hint?: ReactNode, disabled = false) => (
    <div className="where-choice">
      <input
        type="radio"
        id={`${id}-${value}`}
        name={`${id}-mode`}
        checked={mode === value}
        disabled={disabled}
        aria-describedby={hint ? `${id}-${value}-hint` : undefined}
        onChange={() => choose(value)}
      />
      <label htmlFor={`${id}-${value}`}>{label}</label>
      {hint ? (
        <span className="field-hint" id={`${id}-${value}-hint`}>
          {hint}
        </span>
      ) : null}
    </div>
  )
  const select = (label: string, value: string, options: string[], onChange: (v: string) => void) => (
    <label className="where-select">
      <span className="field-label">{label}</span>
      <select className="input" value={value} onChange={(e) => onChange(e.target.value)}>
        {options.map((o) => (
          <option key={o}>{o}</option>
        ))}
      </select>
    </label>
  )
  const names = (some: typeof targets) => some.map((t) => t.metadata.name)
  const free = names(targets).filter((n) => !list.some((s) => s.target === n))

  return (
    <form className="where-form" onSubmit={submit} aria-label="Where it goes">
      <fieldset disabled={sending || partly}>
        <legend className="visually-hidden">Where it goes</legend>
        {radio('nowhere', 'Nowhere', 'no new version ships')}
        {radio(
          'two',
          'Staging, then production',
          first.length && last.length ? (
            whoLetsIn(stagingThenProduction(...pair), targets)
          ) : (
            <>
              you have no {first.length ? 'production' : 'development'} environment yet. {settingsLink('Add one')}
            </>
          ),
          !(first.length && last.length),
        )}
        {mode === 'two' && (first.length > 1 || last.length > 1) ? (
          <div className="where-under">
            {select('Staging', pair[0], names(first), (v) => pick([v, pair[1]]))}
            {select('Production', pair[1], names(last), (v) => pick([pair[0], v]))}
          </div>
        ) : null}
        {radio('choose', 'Choose the places', `up to ${MAX_STOPS}, at once or one after the other`)}
        {mode === 'choose' ? (
          <div className="where-under">
            <ol className="where-list">
              {list.map((stop, i) => (
                <li key={i}>
                  {select(`Place ${i + 1}`, stop.target, [stop.target, ...free], (v) => relist(changeStop(list, i, v)))}
                  {i ? (
                    <label className="where-select">
                      <span className="field-label">When</span>
                      <select
                        className="input"
                        value={stop.after ?? ''}
                        onChange={(e) => relist(setAfter(list, i, e.target.value))}
                      >
                        <option value="">at once</option>
                        {list.slice(0, i).map((s) => (
                          <option key={s.target} value={s.target}>
                            once {s.target} runs it
                          </option>
                        ))}
                      </select>
                    </label>
                  ) : null}
                  <Button variant="ghost" size="s" onClick={() => relist(takeOut(list, i))}>
                    Take out<span className="visually-hidden"> {stop.target}</span>
                  </Button>
                </li>
              ))}
            </ol>
            {free.length && list.length < MAX_STOPS ? (
              <Button variant="secondary" size="s" onClick={() => relist(addStop(list, free[0]))}>
                Add a place
              </Button>
            ) : (
              <p className="field-hint">
                {list.length >= MAX_STOPS ? (
                  `That is the most: ${MAX_STOPS} places.`
                ) : (
                  <>All your environments are in the list. {settingsLink('Add one in Settings')}</>
                )}
              </p>
            )}
          </div>
        ) : null}
      </fieldset>
      {parts.length > 1 ? (
        <fieldset className="where-ticks" disabled={sending || partly}>
          <legend className="field-label">For these parts</legend>
          {parts.map((p) => {
            const name = p.unit.metadata.name
            const own = route.parts.find((r) => r.unit === p.unit)
            return (
              <label key={name}>
                <input
                  type="checkbox"
                  checked={ticked.includes(name) && canGo(p)}
                  disabled={!canGo(p)}
                  onChange={(e) => tick(e.target.checked ? [...ticked, name] : ticked.filter((t) => t !== name))}
                />
                <span>
                  {p.title}
                  {own?.standing === 'differs' ? (
                    <span className="field-hint"> goes its own way now: {inWords(own.stops)}</span>
                  ) : null}
                  {p.left.length ? <span className="field-hint"> {leftWords(p.left)}</span> : null}
                </span>
              </label>
            )
          })}
        </fieldset>
      ) : parts[0]?.left.length ? (
        <p className="where-fault">
          {parts[0].title} {leftWords(parts[0].left)}.
        </p>
      ) : null}
      {mode === 'choose' && stops.length ? <p className="field-hint">{whoLetsIn(stops, targets)}</p> : null}
      {unasked.length ? (
        <p className="where-fault">
          Nobody is asked before a version reaches {listed(names(unasked.filter((t) => t !== undefined)))}.{' '}
          {settingsLink('Change that in Settings')}
        </p>
      ) : null}
      {clash ? <p className="where-fault">{clashWords(clash)}</p> : null}
      {away.map(({ target, parts: from }) => {
        const running = from.filter((p) => p.version)
        return (
          <p key={target} className="where-fault">
            No new version of {listed(from.map((p) => p.title))} goes to {target}.{' '}
            {running.length
              ? `What is there stays: ${listed(running.map((p) => `${p.title} ${p.version}`))}. To end it, go to where it is: ${whereToStop(targets.find((t) => t.metadata.name === target))}.`
              : null}
          </p>
        )
      })}
      <div className="form-row where-buttons">
        <Button variant="primary" size="s" type="submit" disabled={sending || !changes.length || Boolean(clash)}>
          {sending ? 'Saving…' : partly ? 'Try again' : 'Save'}
        </Button>
        {answer?.failed.some((f) => f.stale) ? (
          <Button variant="secondary" size="s" disabled={sending} onClick={onAgain}>
            Look again
          </Button>
        ) : null}
        <Button variant="ghost" size="s" disabled={sending} onClick={onCancel}>
          {partly ? 'Close' : 'Cancel'}
        </Button>
        {!changes.length && !partly ? (
          <span className="field-hint">{unread ? 'Add a place first.' : 'That is how it is now.'}</span>
        ) : null}
      </div>
      {answer ? <Failures failed={answer.failed} units={units} tried={answer.tried} /> : null}
    </form>
  )
}
