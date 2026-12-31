// A Problem's settings on its page: autopilot, parallel, the daily budget, what an attempt may cost and the apps whose
// releases are published to GitHub, each with whether it takes requests from
// the repository's issues. With actions on each is a write the UI
// server allows (spec.autopilot, spec.parallel, spec.dailyBudgetUSD, spec.crewDefaults.taskBudgetUSD, spec.releases); off, or with
// nobody signed in with OIDC, the page shows them and says why it can't
// change them. The CRD judges each value; a refusal shows the API's message.

import { useContext, useId, useState, type FormEvent } from 'react'
import type { ProblemSettings as Settings, ProblemWriter } from '../../k8s/problems'
import { sourceTagPrefix } from '../../k8s/crews'
import { canWrite } from '../../k8s/session'
import type { Problem, ProblemAutopilot, ProblemRelease, ProblemRequests, ProblemRequestsMode } from '../../k8s/types'
import { SessionContext } from '../../lib/hooks'
import { todaySpend } from '../../model/dailyBudget'
import { AUTOPILOT_MODES, DEFAULT_AUTOPILOT_HINT } from '../../model/problem'
import { REQUEST_MODES, entryWithRequests, requestsSummary, splitNames, withRequests } from '../../model/requests'
import { AttemptCost } from '../crews/AttemptCost'
import { CantAct, OwnRisk } from '../WhoActs'
import { FormError } from './PromptForm'
import { writeError, type WriteError } from './errors'
import { Button } from '../ui/kit'
import { useAdvanced, usePlain } from '../../lib/prefs'

const MODES = Object.keys(AUTOPILOT_MODES) as ProblemAutopilot[]

export function ProblemSettings({
  problem,
  writer,
  app,
}: {
  problem: Problem
  writer: ProblemWriter
  /** On the idea owner's app page (#570): the app's name, and the page says why it can't change them in plain words. */
  app?: string
}) {
  const session = useContext(SessionContext)
  const can = canWrite(session, 'setting')
  const [advanced] = useAdvanced()
  const name = problem.metadata.name
  const namespace = problem.metadata.namespace ?? ''
  const [sending, setSending] = useState<string>()
  const [error, setError] = useState<WriteError>()

  /** Sends one setting; resolves true when the API took it. */
  async function save(what: string, settings: Settings): Promise<boolean> {
    setSending(what)
    setError(undefined)
    try {
      await writer.setSettings(namespace, name, settings)
      return true
    } catch (err) {
      setError(writeError(err))
      return false
    } finally {
      setSending(undefined)
    }
  }

  const act = can === 'act'
  const busy = sending !== undefined
  const perAttempt = problem.spec.crewDefaults?.taskBudgetUSD
  return (
    <section className="panel problem-settings" aria-label={app ? `Settings of ${app}` : `Settings of problem ${name}`}>
      <h2 className="panel-title small-title">Settings</h2>
      {can !== 'act' ? <CantAct can={can} what="change these settings" /> : null}
      {can === 'off' && advanced && !app ? (
        <OwnRisk>
          <p className="field-hint">
            The UI changes these only with actions on (the chart’s <span className="mono">ui.actions.enabled</span>);
            until then, set them on the Problem with kubectl.
          </p>
        </OwnRisk>
      ) : null}

      <Autopilot problem={problem} act={act} busy={busy} save={save} sending={sending} />
      <Parallel problem={problem} act={act} busy={busy} save={save} />
      <DailyBudget problem={problem} act={act} busy={busy} save={save} />
      <AttemptCost
        says={
          <>
            {perAttempt ? <strong>${perAttempt}</strong> : 'no limit yet'}, for each of its crews that has none of its
            own
          </>
        }
        current={perAttempt}
        act={act}
        off={
          perAttempt
            ? { words: 'Remove limit', title: 'Its agents work with no limit per attempt, from now on' }
            : undefined
        }
        save={(usd) => writer.setTaskBudget(namespace, name, usd)}
      />
      <Releases problem={problem} act={act} busy={busy} save={save} sending={sending} />
      {error ? <FormError error={error} /> : null}
    </section>
  )
}

interface SettingProps {
  problem: Problem
  /** Whether the page can change it. */
  act: boolean
  /** Whether a setting is being sent. */
  busy: boolean
  save: (what: string, settings: Settings) => Promise<boolean>
  sending?: string
}

/** One button per mode, the Problem's own pressed; the factory's default when it has none. */
function Autopilot({ problem, act, busy, save, sending }: SettingProps) {
  const set = problem.spec.autopilot
  const hint = set
    ? AUTOPILOT_MODES[set].explanation
    : `${DEFAULT_AUTOPILOT_HINT}${problem.status?.autopilot ? ` It runs in ${problem.status.autopilot} now.` : ''}`
  return (
    <div className="problem-setting" role="group" aria-label="Autopilot">
      <span className="field-label">Autopilot</span>
      <span className="field-hint">{hint}</span>
      <div className="problem-setting-row">
        {MODES.map((mode) => (
          <Button
            key={mode}
            size="s"
            variant={mode === set ? 'primary' : 'secondary'}
            aria-pressed={mode === set}
            title={AUTOPILOT_MODES[mode].explanation}
            disabled={!act || busy || mode === set}
            onClick={() => save(`autopilot-${mode}`, { autopilot: mode })}
          >
            {sending === `autopilot-${mode}` ? 'Setting…' : mode}
          </Button>
        ))}
      </div>
    </div>
  )
}

/** A number and a Set button; sent as typed, so the API server judges it. */
function Parallel({ problem, act, busy, save }: SettingProps) {
  const id = useId()
  const [typed, setTyped] = useState('')
  const current = problem.spec.parallel

  async function submit(e: FormEvent) {
    e.preventDefault()
    const t = typed.trim()
    if (!t) return
    if (await save('parallel', { parallel: /^-?\d+$/.test(t) ? Number(t) : t })) setTyped('')
  }

  return (
    <form className="problem-setting" onSubmit={submit}>
      <label className="field" htmlFor={act ? `${id}-parallel` : undefined}>
        <span className="field-label">Parallel</span>
        <span className="field-hint">
          How many issues each of its crews works on at once:{' '}
          {current ? <strong>{current}</strong> : 'the factory’s default'}.
        </span>
      </label>
      {act ? (
        <div className="form-row">
          <input
            id={`${id}-parallel`}
            className="input problem-setting-number"
            inputMode="numeric"
            value={typed}
            placeholder={current ? String(current) : '1 to 5'}
            onChange={(e) => setTyped(e.target.value)}
            disabled={busy}
          />
          <Button variant="secondary" type="submit" disabled={busy || !typed.trim()}>
            Set parallel
          </Button>
        </div>
      ) : null}
    </form>
  )
}

/** What the app's agents may cost in a day (#755): raising it lets what waits go on at once. */
function DailyBudget({ problem, act, busy, save }: SettingProps) {
  const id = useId()
  const [typed, setTyped] = useState('')
  const current = problem.spec.dailyBudgetUSD
  const today = todaySpend(problem)

  async function submit(e: FormEvent) {
    e.preventDefault()
    const t = typed.trim()
    if (!t) return
    if (await save('dailyBudget', { dailyBudgetUSD: /^-?\d+$/.test(t) ? Number(t) : t })) setTyped('')
  }

  return (
    <form className="problem-setting" onSubmit={submit}>
      <label className="field" htmlFor={act ? `${id}-daily-budget` : undefined}>
        <span className="field-label">Budget per day, US dollars</span>
        <span className="field-hint">
          Once its agents have cost this much in a day (UTC), no new work starts until the next day or a higher budget:{' '}
          {current ? <strong>${current}</strong> : 'no limit yet'}
          {today ? `; ${today.line}` : ''}.
        </span>
      </label>
      {act ? (
        <div className="form-row">
          <input
            id={`${id}-daily-budget`}
            className="input problem-setting-number"
            inputMode="numeric"
            value={typed}
            placeholder={current ? String(current) : 'such as 50'}
            onChange={(e) => setTyped(e.target.value)}
            disabled={busy}
          />
          <Button variant="secondary" type="submit" disabled={busy || !typed.trim()}>
            Set budget
          </Button>
          {current ? (
            <Button
              variant="secondary"
              title="Its agents work with no limit per day, from now on"
              disabled={busy}
              onClick={() => save('dailyBudget', { dailyBudgetUSD: null })}
            >
              Remove budget
            </Button>
          ) : null}
        </div>
      ) : null}
    </form>
  )
}

/** The Problem's releases list: each entry with a Remove, and a form that adds one. */
function Releases({ problem, act, busy, save, sending }: SettingProps) {
  const releases = problem.spec.releases ?? []
  const [advanced] = useAdvanced()
  // Each change sends the whole list, so it says which Problem it was worked
  // out from: one changed meanwhile refuses it rather than lose that change.
  const resourceVersion = problem.metadata.resourceVersion
  // The Units it made, and any it names already, to pick from.
  const units = [
    ...new Set([
      ...(problem.status?.created ?? []).filter((c) => c.kind === 'Unit').map((c) => c.name),
      ...(problem.status?.apps ?? []).map((a) => a.unit),
    ]),
  ].filter((c) => !releases.some((r) => r.unit === c))

  return (
    <div className="problem-setting" role="group" aria-label="Releases">
      <span className="field-label">Releases published to GitHub</span>
      <span className="field-hint">
        Each app here gets releases, published to its GitHub repository; removing one leaves its crew as it is.
      </span>
      {releases.length ? (
        <ul className="problem-list problem-setting-releases">
          {releases.map((r) => (
            <li key={r.unit}>
              <span className="mono">{r.unit}</span> to <span className="mono">{r.github.repository}</span>
              <span className="field-hint">
                {' '}
                {advanced ? ` · token Secret ${r.github.tokenSecretRef.name}` : ''}
                {r.tagPrefix ? ` · tags ${r.tagPrefix}v…` : ''}
                {r.latest === false ? ' · never Latest' : ''}
                {r.source ? ` · source in ${r.source.path}, tags ${sourceTagPrefix(r.source)}v…` : ''} ·{' '}
                {requestsSummary(r.requests)}
              </span>
              {act ? (
                <Button
                  variant="secondary"
                  size="s" // The name starts with what the button shows (WCAG 2.5.3, label in name).
                  aria-label={sending === `remove-${r.unit}` ? undefined : `Stop publishing ${r.unit}`}
                  disabled={busy}
                  onClick={() =>
                    save(`remove-${r.unit}`, {
                      releases: releases.filter((x) => x.unit !== r.unit),
                      resourceVersion,
                    })
                  }
                >
                  {sending === `remove-${r.unit}` ? 'Stopping…' : 'Stop publishing'}
                </Button>
              ) : null}
              {act ? (
                <EditRequests
                  // Its fields start from the entry's requests: one changed meanwhile starts them again.
                  key={JSON.stringify(r.requests ?? {})}
                  release={r}
                  releases={releases}
                  resourceVersion={resourceVersion}
                  busy={busy}
                  save={save}
                  sending={sending}
                />
              ) : null}
            </li>
          ))}
        </ul>
      ) : (
        <p className="field-hint">None yet.</p>
      )}
      {act ? (
        <AddRelease units={units} releases={releases} resourceVersion={resourceVersion} busy={busy} save={save} />
      ) : null}
    </div>
  )
}

function AddRelease({
  units,
  releases,
  resourceVersion,
  busy,
  save,
}: {
  units: string[]
  releases: ProblemRelease[]
  resourceVersion?: string
  busy: boolean
  save: SettingProps['save']
}) {
  const id = useId()
  const say = usePlain()
  const [unit, setUnit] = useState('')
  const [repository, setRepository] = useState('')
  const [secret, setSecret] = useState('')
  const [tagPrefix, setTagPrefix] = useState('')
  const [latest, setLatest] = useState(true)
  const [sourcePath, setSourcePath] = useState('')
  const [sourcePrefix, setSourcePrefix] = useState('')
  const [requests, setRequests] = useState<RequestsFields>(NO_REQUESTS)
  const picked = unit || units[0] || ''

  async function submit(e: FormEvent) {
    e.preventDefault()
    const entry: ProblemRelease = {
      unit: picked,
      github: { repository: repository.trim(), tokenSecretRef: { name: secret.trim() } },
    }
    if (tagPrefix.trim()) entry.tagPrefix = tagPrefix.trim()
    if (!latest) entry.latest = false
    if (sourcePath.trim()) {
      entry.source = { path: sourcePath.trim() }
      if (sourcePrefix.trim()) entry.source.tagPrefix = sourcePrefix.trim()
    }
    const set = requestsOf(undefined, requests)
    if (set) entry.requests = set
    if (await save('add-release', { releases: [...releases, entry], resourceVersion })) {
      setUnit('')
      setRepository('')
      setSecret('')
      setTagPrefix('')
      setLatest(true)
      setSourcePath('')
      setSourcePrefix('')
      setRequests(NO_REQUESTS)
    }
  }

  if (!units.length) return null
  return (
    <form className="problem-setting-add" onSubmit={submit} aria-label="Publish an app's releases">
      <label className="field" htmlFor={`${id}-unit`}>
        <span className="field-label">App</span>
      </label>
      <select
        id={`${id}-unit`}
        className="input"
        value={picked}
        onChange={(e) => setUnit(e.target.value)}
        disabled={busy}
      >
        {units.map((c) => (
          <option key={c} value={c}>
            {c}
          </option>
        ))}
      </select>
      <label className="field" htmlFor={`${id}-repository`}>
        <span className="field-label">GitHub repository</span>
        <span className="field-hint">owner/name</span>
      </label>
      <input
        id={`${id}-repository`}
        className="input mono"
        value={repository}
        onChange={(e) => setRepository(e.target.value)}
        disabled={busy}
      />
      <label className="field" htmlFor={`${id}-secret`}>
        <span className="field-label">{say('Token Secret')}</span>
        <span className="field-hint">
          {say('The Secret in this project with the GitHub token; the UI never sees it.')}
        </span>
      </label>
      <input
        id={`${id}-secret`}
        className="input mono"
        value={secret}
        onChange={(e) => setSecret(e.target.value)}
        disabled={busy}
      />
      <label className="field" htmlFor={`${id}-prefix`}>
        <span className="field-label">Tag prefix</span>
        <span className="field-hint">Optional, such as cli- when two apps publish to one repository.</span>
      </label>
      <input
        id={`${id}-prefix`}
        className="input mono"
        value={tagPrefix}
        onChange={(e) => setTagPrefix(e.target.value)}
        disabled={busy}
      />
      <label className="crew-check">
        <input type="checkbox" checked={latest} onChange={(e) => setLatest(e.target.checked)} disabled={busy} />
        <span>
          <span className="field-label">Latest on GitHub</span>{' '}
          <span className="field-hint">
            Its releases become the repository’s Latest. Turn it off for every app but the one people install.
          </span>
        </span>
      </label>
      <label className="field" htmlFor={`${id}-source-path`}>
        <span className="field-label">Source folder</span>
        <span className="field-hint">
          Optional, such as engine (. is the whole repository): each release puts the app’s source there, without the
          factory’s own files, so go install finds it.
        </span>
      </label>
      <input
        id={`${id}-source-path`}
        className="input mono"
        value={sourcePath}
        onChange={(e) => setSourcePath(e.target.value)}
        disabled={busy}
      />
      {sourcePath.trim() ? (
        <>
          <label className="field" htmlFor={`${id}-source-prefix`}>
            <span className="field-label">Source tag prefix</span>
            <span className="field-hint">
              Optional. The source is tagged{' '}
              {sourceTagPrefix({ path: sourcePath.trim(), tagPrefix: sourcePrefix.trim() || undefined })}vX.Y.Z.
            </span>
          </label>
          <input
            id={`${id}-source-prefix`}
            className="input mono"
            value={sourcePrefix}
            placeholder={sourceTagPrefix({ path: sourcePath.trim() })}
            onChange={(e) => setSourcePrefix(e.target.value)}
            disabled={busy}
          />
        </>
      ) : null}
      <RequestsInputs fields={requests} onChange={setRequests} busy={busy} />
      <div className="form-row">
        <Button variant="secondary" type="submit" disabled={busy || !picked}>
          Publish its releases
        </Button>
      </div>
    </form>
  )
}

/** The requests fields of a releases entry, as typed. */
interface RequestsFields {
  mode: ProblemRequestsMode
  authors: string
  teams: string
}

const NO_REQUESTS: RequestsFields = { mode: 'Off', authors: '', teams: '' }

/** The entry's requests from the fields, keeping what previous accepted and declined. */
function requestsOf(previous: ProblemRequests | undefined, f: RequestsFields): ProblemRequests | undefined {
  return withRequests(previous, f.mode, splitNames(f.authors), splitNames(f.teams))
}

/** Whether to take requests from the repository's GitHub issues, and whose. */
function RequestsInputs({
  fields,
  onChange,
  busy,
}: {
  fields: RequestsFields
  onChange: (f: RequestsFields) => void
  busy: boolean
}) {
  const id = useId()
  return (
    <>
      <label className="field" htmlFor={`${id}-mode`}>
        <span className="field-label">Requests from its GitHub issues</span>
        <span className="field-hint">
          {REQUEST_MODES[fields.mode].explanation} The token then needs Issues: read and write, and Organization
          members: read for teams.
        </span>
      </label>
      <select
        id={`${id}-mode`}
        className="input"
        value={fields.mode}
        onChange={(e) => onChange({ ...fields, mode: e.target.value as ProblemRequestsMode })}
        disabled={busy}
      >
        {REQUEST_MODE_KEYS.map((m) => (
          <option key={m} value={m}>
            {REQUEST_MODES[m].label}
          </option>
        ))}
      </select>
      <label className="field" htmlFor={`${id}-authors`}>
        <span className="field-label">Authors</span>
        <span className="field-hint">GitHub logins whose issues are requests, separated by commas.</span>
      </label>
      <input
        id={`${id}-authors`}
        className="input mono"
        value={fields.authors}
        onChange={(e) => onChange({ ...fields, authors: e.target.value })}
        disabled={busy}
      />
      <label className="field" htmlFor={`${id}-teams`}>
        <span className="field-label">Teams</span>
        <span className="field-hint">GitHub teams, org/slug, whose members’ issues are requests.</span>
      </label>
      <input
        id={`${id}-teams`}
        className="input mono"
        value={fields.teams}
        onChange={(e) => onChange({ ...fields, teams: e.target.value })}
        disabled={busy}
      />
    </>
  )
}

const REQUEST_MODE_KEYS = Object.keys(REQUEST_MODES) as ProblemRequestsMode[]

/** Changes whether an entry takes requests, and whose; the numbers already accepted or declined stay. */
function EditRequests({
  release,
  releases,
  resourceVersion,
  busy,
  save,
  sending,
}: {
  release: ProblemRelease
  releases: ProblemRelease[]
  resourceVersion?: string
  busy: boolean
  save: SettingProps['save']
  sending?: string
}) {
  const current = release.requests
  const initial = (): RequestsFields => ({
    mode: current?.mode ?? 'Off',
    authors: (current?.authors ?? []).join(', '),
    teams: (current?.teams ?? []).join(', '),
  })
  const [fields, setFields] = useState<RequestsFields>(initial)
  const what = `requests-${release.unit}`

  async function submit(e: FormEvent) {
    e.preventDefault()
    const requests = requestsOf(current, fields)
    const next = releases.map((r) => (r.unit === release.unit ? entryWithRequests(r, requests) : r))
    await save(what, { releases: next, resourceVersion })
  }

  return (
    <details className="problem-setting-requests">
      <summary>Requests of {release.unit}</summary>
      <form className="problem-setting-add" onSubmit={submit} aria-label={`Requests of ${release.unit}`}>
        <RequestsInputs fields={fields} onChange={setFields} busy={busy} />
        <div className="form-row">
          <Button variant="secondary" type="submit" disabled={busy}>
            {sending === what ? 'Setting…' : 'Set requests'}
          </Button>
        </div>
      </form>
    </details>
  )
}
