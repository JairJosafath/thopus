// A Problem's settings on its page: autopilot, parallel, the daily budget and what an attempt may cost. An app from a
// repository has all but the first (#1046): it has no planner. Its releases are ReleasesToGitHub's. With actions on
// each is a write the UI server allows (spec.autopilot, spec.parallel, spec.dailyBudgetUSD,
// spec.crewDefaults.taskBudgetUSD); off, or with
// nobody signed in with OIDC, the page shows them and says why it can't
// change them. The CRD judges each value; a refusal shows the API's message.

import { useContext, useId, useState, type FormEvent } from 'react'
import type { ProblemSettings as Settings, ProblemWriter } from '../../k8s/problems'
import { canWrite } from '../../k8s/session'
import type { Problem, ProblemAutopilot } from '../../k8s/types'
import { SessionContext } from '../../lib/hooks'
import { todaySpend } from '../../model/dailyBudget'
import { AUTOPILOT_MODES, DEFAULT_AUTOPILOT_HINT } from '../../model/problem'
import { AttemptCost } from '../crews/AttemptCost'
import { CantAct, OwnRisk } from '../WhoActs'
import { FormError } from './PromptForm'
import { writeError, type WriteError } from './errors'
import { Button } from '../ui/kit'
import { useAdvanced } from '../../lib/prefs'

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
  const planned = Boolean(problem.spec.idea)
  const adopts = Boolean(problem.spec.adopt)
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

      {planned ? (
        <Autopilot problem={problem} act={act} busy={busy} save={save} sending={sending} />
      ) : adopts ? (
        <p className="field-hint">thopus plans nothing here: it works on the issues that you mark as ready.</p>
      ) : null}
      <Parallel problem={problem} act={act} busy={busy} save={save} />
      <DailyBudget problem={problem} act={act} busy={busy} save={save} />
      <AttemptCost
        says={
          <>
            {perAttempt ? <strong>${perAttempt}</strong> : 'no limit yet'},{' '}
            {adopts ? 'unless its crew has one of its own' : 'for each of its crews that has none of its own'}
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
          How many issues {problem.spec.adopt ? 'its crew' : 'each of its crews'} works on at once:{' '}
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
