// What a part promises, on its page (#994, model/operations.ts): how much data may be lost, how fast it must be back,
// who is told, and its backups. Only for a stack that reads it. A change is one write; the operator's pull request
// brings it into the code, and it counts once a version with it has shipped, so the form says so.

import { Fragment, useContext, useId, useState, type FormEvent, type ReactNode } from 'react'
import { canWrite } from '../../k8s/session'
import type { CatalogEntry, DeployTarget, Unit } from '../../k8s/types'
import type { UnitWriter } from '../../k8s/units'
import { ApiError } from '../../k8s/watch'
import { SessionContext } from '../../lib/hooks'
import { useAdvanced } from '../../lib/prefs'
import {
  operationsOf,
  optionsOf,
  placeNotes,
  promisesOf,
  promisesPatch,
  TYPED,
  whyNotTyped,
  type OperationsView,
  type PromiseKey,
  type Standing,
} from '../../model/operations'
import { docs } from '../../model/versions'
import { ExternalLinkIcon } from '../icons'
import { writeError, type WriteError } from '../problems/errors'
import { FormError } from '../problems/PromptForm'
import '../problems/approvalRules.css'
import '../problems/whereItGoes.css'
import '../crews/crews.css'
import './unitOperations.css'
import { useOpenForm } from '../settings/useOpenForm'
import { Button } from '../ui/kit'
import { CantAct } from '../WhoActs'

const REGION_GUIDE = docs('advanced/aws.md#copy-the-backups-to-a-second-region')

export function UnitOperations({
  unit,
  frameworks,
  targets,
  going,
  writer,
}: {
  unit: Unit
  frameworks: CatalogEntry[]
  /** The project's environments. */
  targets: DeployTarget[]
  /** The part is being removed, alone or with its app or project. */
  going: boolean
  writer: UnitWriter
}) {
  const can = canWrite(useContext(SessionContext), 'setting')
  const { open, done, doneRef, show, close } = useOpenForm<number>()
  const view = operationsOf(unit, frameworks)
  if (!view) return null
  const notes = view.read ? placeNotes(unit, targets) : []
  const fixed = going ? 'This part is being removed, so this can’t be changed any more.' : view.fixed
  const form = view.read && !fixed && can === 'act'
  return (
    <section className="panel" aria-labelledby="unit-operations">
      <div className="crew-panel">
        <h2 className="panel-title small-title" id="unit-operations">
          Backups and recovery
        </h2>
        <p className="panel-text">
          {view.read
            ? 'What this part promises when something breaks.'
            : 'Somebody wrote this down for the part, but its tech stack doesn’t read it. So none of it counts.'}
        </p>
        <dl className="facts">
          {view.rows
            .filter((row) => view.read || !row.isDefault)
            .map((row) => (
              <Fragment key={row.key}>
                <dt>{row.label}</dt>
                <dd>
                  {row.value}
                  {row.next ? <div className="field-hint">Asked for, and not in the code yet: {row.next}</div> : null}
                </dd>
              </Fragment>
            ))}
        </dl>
        {notes.map((note) => (
          <p className="panel-text" key={note}>
            {note}
          </p>
        ))}
        {view.standing ? <Stands standing={view.standing} /> : null}
        {fixed && view.read ? <p className="panel-text">{fixed}</p> : null}
        {view.read && !fixed && can !== 'act' ? <CantAct can={can} what="change what this part promises" /> : null}
        {form && open === undefined ? (
          <div className="form-row where-buttons">
            <Button variant="secondary" size="s" onClick={() => show(0)}>
              Change what it promises
            </Button>
          </div>
        ) : null}
        {form && open !== undefined ? (
          <PromisesForm
            key={open}
            unit={unit}
            view={view}
            writer={writer}
            onDone={close}
            onCancel={() => close()}
            onAgain={() => show(open + 1)}
          />
        ) : null}
        {done ? (
          <p ref={doneRef} className="form-done" role="status" tabIndex={-1}>
            {done}
          </p>
        ) : null}
      </div>
    </section>
  )
}

/** Where the last change stands, with its pull request. */
function Stands({ standing }: { standing: Standing }) {
  const [advanced] = useAdvanced()
  const { text, tone, pullRequest, detail } = standing
  return (
    <div className={tone === 'fault' ? 'where-fault' : 'panel-text'}>
      {text}{' '}
      {pullRequest ? (
        <a href={pullRequest.url} target="_blank" rel="noreferrer">
          Pull request{pullRequest.number ? ` #${pullRequest.number}` : ''} <ExternalLinkIcon size={12} />
        </a>
      ) : null}
      {advanced && detail ? <div className="field-hint">{detail}</div> : null}
    </div>
  )
}

function PromisesForm({
  unit,
  view: now,
  writer,
  onDone,
  onCancel,
  onAgain,
}: {
  unit: Unit
  view: OperationsView
  writer: UnitWriter
  onDone: (said: string) => void
  onCancel: () => void
  /** Starts the form again from how things are now. */
  onAgain: () => void
}) {
  const id = useId()
  // As it was when the form opened: the server refuses a promise that somebody changed since.
  const [was] = useState(() => promisesOf(unit.spec.operations))
  const [view] = useState(now)
  const [next, setNext] = useState(was)
  const [sending, setSending] = useState(false)
  const [error, setError] = useState<WriteError & { stale: boolean }>()
  const patch = promisesPatch(was, next)
  // One written by hand that stays as it is isn't judged.
  const wrong = (key: keyof typeof TYPED) =>
    next[key].trim() === was[key] ? undefined : whyNotTyped(key, next[key].trim())
  const site = unit.spec.type === 'static-site'
  const set = (key: PromiseKey, value: string) => {
    setError(undefined)
    setNext({ ...next, [key]: value })
  }

  async function submit(e: FormEvent) {
    e.preventDefault()
    if (sending || !patch.length || wrong('email') || wrong('region')) return
    setSending(true)
    setError(undefined)
    try {
      await writer.setPromises(unit.metadata.namespace ?? '', unit.metadata.name, patch)
      onDone('Saved. It counts once its pull request is merged and a version with it has shipped.')
    } catch (err) {
      setError({ ...writeError(err), stale: err instanceof ApiError && err.code === 409 })
      setSending(false)
    }
  }

  const field = (
    key: PromiseKey,
    label: string,
    hint: ReactNode,
    control: (at: object) => ReactNode,
    fault?: string,
  ) => (
    <div className="rules-field">
      <label className="field-label" htmlFor={`${id}-${key}`}>
        {label}
      </label>
      {control({
        id: `${id}-${key}`,
        className: 'input',
        value: next[key],
        'aria-describedby': `${id}-${key}-hint`,
        'aria-invalid': fault ? true : undefined,
        onChange: (e: { target: { value: string } }) => set(key, e.target.value),
      })}
      <div className="field-hint promise-hint" id={`${id}-${key}-hint`}>
        {fault ? <p className="where-fault">{fault}</p> : null}
        {hint}
      </div>
    </div>
  )
  const choice = (key: 'rpo' | 'rto' | 'days', label: string, hint: ReactNode) =>
    field(key, label, hint, (at) => (
      <select {...at}>
        {optionsOf(key, was, view).map((o) => (
          <option key={o.value} value={o.value}>
            {o.label}
          </option>
        ))}
      </select>
    ))
  const text = (key: keyof typeof TYPED, label: string, hint: ReactNode) =>
    field(
      key,
      label,
      hint,
      (at) => <input {...at} type="text" autoComplete="off" autoCapitalize="none" spellCheck={false} />,
      wrong(key),
    )

  return (
    <form className="where-form" onSubmit={(e) => void submit(e)} aria-label="What this part promises" noValidate>
      <fieldset disabled={sending} className="crew-fields">
        {choice(
          'rpo',
          'How much data may be lost',
          'What was entered in that time before something broke may be gone. It costs nothing: it is a goal, written in the part’s guide for emergencies. In production, data can be brought back up to about five minutes ago, whatever you choose here.',
        )}
        {choice(
          'rto',
          'How fast it must be back',
          'A goal for whoever brings it back, in the same guide. It makes nothing faster: only a practice run shows whether it can be met.',
        )}
        {text(
          'email',
          'Who is told when something is wrong (optional)',
          <>
            One email address, for the alarms of every environment. AWS first sends it a link to confirm. The address
            stands in the part’s code, for everyone who can read that. Empty means that nobody is told.
          </>,
        )}
        {choice(
          'days',
          site ? 'How long earlier versions of its files are kept' : 'How long daily backups are kept',
          site
            ? 'In production, and never less than 35 days. AWS bills what is kept, so longer costs more.'
            : 'Production can always go back to any moment of the last 35 days. Only a daily backup kept longer reaches further. AWS bills what is kept, so longer costs more. Backups that are there already keep the end they have.',
        )}
        {site && !was.region
          ? null
          : text(
              'region',
              'Copy them to another AWS region (optional)',
              <>
                {site ? 'For a website nothing is copied. ' : 'So that data outlives the loss of a whole region. '}
                AWS bills the copies too. Whoever looks after the AWS account has to{' '}
                <a href={REGION_GUIDE} target="_blank" rel="noreferrer">
                  prepare that region
                </a>{' '}
                first: until then no new version ships to production.
                {next.region.trim() && next.days === '0' ? ' Without daily backups there is nothing to copy.' : ''}
                {was.region && next.region.trim() !== was.region
                  ? ` The copies in ${was.region} stay, and cost money, until you delete them there.`
                  : ''}
              </>,
            )}
      </fieldset>
      <p className="panel-text">
        <strong>It doesn’t count at once.</strong> Saving starts a pull request, which thopus merges once its checks
        pass. The promise holds from the next version that ships to production.
      </p>
      <div className="form-row where-buttons">
        {error?.stale ? (
          <Button variant="primary" size="s" onClick={onAgain}>
            Look again
          </Button>
        ) : (
          <Button
            variant="primary"
            size="s"
            type="submit"
            disabled={sending || !patch.length || Boolean(wrong('email') || wrong('region'))}
          >
            {sending ? 'Saving…' : 'Save'}
          </Button>
        )}
        <Button variant="ghost" size="s" disabled={sending} onClick={onCancel}>
          Cancel
        </Button>
        {patch.length ? null : <span className="field-hint">That is how it is now.</span>}
      </div>
      {error ? <FormError error={error} /> : null}
    </form>
  )
}
