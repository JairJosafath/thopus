// Go back to a version at one place a part goes to, and follow new versions
// again (#994, model/goBack.ts). One write keeps the place on the version and
// approves it, so the form says first what it means: newer versions wait, and
// the data stays as it is. The operator ships it, and says when there is no
// such release.

import { useContext, useId, useState, type FormEvent, type ReactNode } from 'react'
import { canWrite } from '../../k8s/session'
import type { DeployTarget, Unit } from '../../k8s/types'
import { STALE_VERSION, type UnitWriter } from '../../k8s/units'
import { SessionContext } from '../../lib/hooks'
import type { DeployRow } from '../../model/deploys'
import { canGoBack, earlierVersions, firstBack, nextOf, waitingWith, whyNotBack, type Next } from '../../model/goBack'
import { asks, listed } from '../../model/whereItGoes'
import { writeError, type WriteError } from '../problems/errors'
import { FormError } from '../problems/PromptForm'
import '../problems/whereItGoes.css'
import { useOpenForm } from '../settings/useOpenForm'
import { Button } from '../ui/kit'

interface Place {
  unit: Unit
  row: DeployRow
  /** Every place of the part. */
  rows: DeployRow[]
  /** The environment; none where it is gone or can't be read. */
  target: DeployTarget | undefined
}

/** The version a place is kept on, and the two buttons. Nothing where there is nothing to go back to. */
export function GoBack({ writer, ...place }: Place & { writer: UnitWriter }) {
  const { row, target } = place
  const act = canWrite(useContext(SessionContext), 'setting') === 'act'
  const { open, done, doneRef, show, close } = useOpenForm<{ form: 'back' | 'follow'; time: number }>()
  const back = canGoBack(row, target ? [target] : [])
  if (!row.entry || !(row.pinned || back)) return null
  const first = firstBack(row)
  const gone = row.pinned && row.status?.reason === 'ReleaseNotFound' && row.status.wantedVersion === row.pinned
  const form = open && {
    ...place,
    writer,
    onDone: close,
    onCancel: () => close(),
    onAgain: () => show({ ...open, time: open.time + 1 }),
  }
  return (
    <div className="where-it-goes go-back">
      {row.pinned ? (
        <p className="where-fault">
          {gone ? (
            <>
              There is no release named {row.pinned}, so what is in {row.target} stays. Choose another version, or
              follow new versions again.
            </>
          ) : (
            <>
              <strong>Kept on {row.pinned}.</strong> Newer versions wait until you follow new versions again.
            </>
          )}
        </p>
      ) : null}
      {act && !form ? (
        <div className="form-row where-buttons">
          {row.pinned ? (
            <Button variant="secondary" size="s" onClick={() => show({ form: 'follow', time: 0 })}>
              Follow new versions again<span className="visually-hidden"> in {row.target}</span>
            </Button>
          ) : null}
          {back ? (
            <Button
              variant={row.pinned ? 'ghost' : 'secondary'}
              size="s"
              onClick={() => show({ form: 'back', time: 0 })}
            >
              {row.pinned ? 'Choose another version' : first ? `Go back to ${first}` : 'Go back to an earlier version'}
              <span className="visually-hidden"> in {row.target}</span>
            </Button>
          ) : null}
        </div>
      ) : null}
      {form && open.form === 'back' ? <BackForm key={open.time} {...form} /> : null}
      {form && open.form === 'follow' ? <FollowForm key={open.time} {...form} /> : null}
      {done ? (
        <p ref={doneRef} className="form-done" role="status" tabIndex={-1}>
          {done}
        </p>
      ) : null}
    </div>
  )
}

interface FormProps extends Place {
  writer: UnitWriter
  onDone: (said: string) => void
  onCancel: () => void
  /** Starts the form again from how things are now. */
  onAgain: () => void
}

/** Sends the form's one write, for the place as it was when the form opened. */
function useWrite({ unit, writer, onDone }: FormProps, { index, entry }: DeployRow) {
  const [sending, setSending] = useState(false)
  const [error, setError] = useState<WriteError>()
  async function write(version: string | undefined, said: string) {
    if (sending || !entry) return
    setSending(true)
    setError(undefined)
    try {
      await writer.setVersion(unit.metadata.namespace ?? '', unit.metadata.name, index, entry, version)
      onDone(said)
    } catch (err) {
      setError(writeError(err))
      setSending(false)
    }
  }
  return { sending, error, setError, write }
}

/** What both forms end with: the button, Look again once somebody else changed the place, Cancel. */
function Buttons({
  label,
  sending,
  disabled = false,
  error,
  onAgain,
  onCancel,
}: {
  label: string
  sending: boolean
  disabled?: boolean
  error: WriteError | undefined
  onAgain: () => void
  onCancel: () => void
}) {
  const stale = error?.message === STALE_VERSION
  return (
    <>
      <div className="form-row where-buttons">
        {stale ? (
          <Button variant="primary" size="s" onClick={onAgain}>
            Look again
          </Button>
        ) : (
          <Button variant="primary" size="s" type="submit" disabled={sending || disabled}>
            {sending ? 'Saving…' : label}
          </Button>
        )}
        <Button variant="ghost" size="s" disabled={sending} onClick={onCancel}>
          Cancel
        </Button>
      </div>
      {error ? <FormError error={error} /> : null}
    </>
  )
}

/** Which version, and what going back means. */
function BackForm(props: FormProps) {
  const { rows, target, onAgain, onCancel } = props
  const id = useId()
  const [row] = useState(props.row)
  const versions = earlierVersions(row)
  const [chosen, setChosen] = useState(firstBack(row) ?? versions[0] ?? '')
  const [typed, setTyped] = useState('')
  const { sending, error, setError, write } = useWrite(props, row)
  const version = chosen || typed.trim()
  const wrong = !chosen && version ? whyNotBack(version, row) : undefined
  const others = waitingWith(row.target, rows)
  const { phase, wantedVersion, version: running } = row.status ?? {}
  function submit(e: FormEvent) {
    e.preventDefault()
    if (version && !wrong) void write(version, `Saved: ${row.target} goes to ${version}. Newer versions wait.`)
  }
  return (
    <form className="where-form" onSubmit={submit} aria-label={`Go back in ${row.target}`}>
      <div className="where-list-row">
        {versions.length ? (
          <label className="where-select">
            <span className="field-label">Version</span>
            <select
              className="input"
              value={chosen}
              disabled={sending}
              onChange={(e) => {
                setError(undefined)
                setChosen(e.target.value)
              }}
            >
              {versions.map((v) => (
                <option key={v}>{v}</option>
              ))}
              <option value="">another one…</option>
            </select>
          </label>
        ) : null}
        {chosen ? null : (
          <label className="where-select">
            <span className="field-label">{versions.length ? 'Which one' : 'Version'}</span>
            <input
              className="input"
              value={typed}
              disabled={sending}
              autoComplete="off"
              spellCheck={false}
              aria-invalid={wrong ? true : undefined}
              aria-describedby={`${id}-typed`}
              onChange={(e) => {
                setError(undefined)
                setTyped(e.target.value)
              }}
            />
          </label>
        )}
      </div>
      {chosen ? null : (
        <p className={wrong ? 'where-fault' : 'field-hint'} id={`${id}-typed`}>
          {wrong ?? (
            <>
              {versions.length ? '' : 'What ran there before isn’t known yet. '}
              Write it as the release is named{running ? `, such as ${running}` : ''}.
            </>
          )}
        </p>
      )}
      <ul className="go-back-means">
        <li>
          <strong>The data is not put back.</strong> A version that can’t read today’s data may fail.
        </li>
        <li>
          Newer versions wait until you follow new versions again
          {others.length ? `, also in ${listed(others)}, which ${others.length > 1 ? 'come' : 'comes'} after it` : ''}.
        </li>
        <li>
          It sets off at once{row.after ? `, whatever ${row.after} runs` : ''}
          {target && asks(target) ? '. This is your yes for it' : ''}.
        </li>
        {phase === 'Deploying' && wantedVersion ? (
          <li>{wantedVersion} is on its way there now, and has to end first.</li>
        ) : null}
      </ul>
      <Buttons
        label={version && !wrong ? `Go back to ${version}` : 'Go back'}
        sending={sending}
        disabled={!version || Boolean(wrong)}
        error={error}
        onAgain={onAgain}
        onCancel={onCancel}
      />
    </form>
  )
}

/** What a place does once it takes new versions again. */
function nextWords(next: Next, target: string): ReactNode {
  if (next.is === 'none') return `Nothing changes in ${target} now: there is no newer version yet.`
  const { version } = next
  const how =
    next.is === 'now'
      ? `${version}, the newest version, goes to ${target} at once.`
      : next.is === 'yes'
        ? `${version}, the newest version, then waits for your yes.`
        : `${version}, the newest version, goes to ${target} once ${next.after} runs it.`
  return (
    <>
      {how}
      {next.ranBefore ? ' It ran there before: if you left it because it was bad, wait for a newer one.' : ''}
    </>
  )
}

/** The second click that takes new versions again, with what follows from it. */
function FollowForm(props: FormProps) {
  const { unit, rows, target, onAgain, onCancel } = props
  const [row] = useState(props.row)
  const { sending, error, write } = useWrite(props, row)
  return (
    <form
      className="where-form"
      aria-label={`Follow new versions again in ${row.target}`}
      onSubmit={(e) => {
        e.preventDefault()
        void write(undefined, `Saved: ${row.target} follows new versions again.`)
      }}
    >
      <p className="panel-text">{nextWords(nextOf(row, rows, target, unit.status?.newestRelease), row.target)}</p>
      <Buttons label="Follow new versions" sending={sending} error={error} onAgain={onAgain} onCancel={onCancel} />
    </form>
  )
}
