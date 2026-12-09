// The Unit page's actions, with UI actions on: retry a Failed scaffold,
// behind a dialog that says to empty the repository first, take or keep the
// Standard's files its updates left out, start a Task from a goal with the
// Unit's Crew, and start a Benchmark of the namespace's Agents on it
// (BenchmarkForm). In OIDC mode with nobody signed in it
// says to sign in instead. Each write shows the API server's message when it
// refuses one; nothing here judges a value (design.md, UI actions).

import { useContext, useId, useRef, useState, type FormEvent } from 'react'
import type { UnitWriter, StandardAnswer } from '../../k8s/units'
import type { UiSession } from '../../k8s/session'
import type { Agent, Unit, Crew } from '../../k8s/types'
import { SessionContext } from '../../lib/hooks'
import { SignInLink } from '../Account'
import { writeError, type WriteError } from '../problems/errors'
import { FormError } from '../problems/PromptForm'
import { LeftOutFiles } from '../bits'
import { ExternalLinkIcon } from '../icons'
import { pageHref } from './links'
import { Button } from '../ui/kit'
import { BenchmarkForm } from './BenchmarkForm'

export function UnitActions({
  unit,
  crew,
  agents,
  writer,
}: {
  unit: Unit
  crew: Crew | undefined
  /** The Agents a Benchmark's variants are picked from; the form takes its namespace's. */
  agents: Agent[]
  writer: UnitWriter
}) {
  const session = useContext(SessionContext)
  if (!session?.actions) return null
  const failed = unit.status?.phase === 'Failed'
  const behind = answerable(unit)
  const asks = [
    failed ? 'retry its scaffold' : '',
    behind ? 'take or keep its quality standard’s files left out' : '',
    'start a task or an agent comparison on it',
  ].filter(Boolean)
  return (
    <section className="panel unit-actions" aria-labelledby="unit-actions">
      <h2 className="panel-title small-title" id="unit-actions">
        Act on it
      </h2>
      {session.mode === 'oidc' && !session.user ? (
        <p className="panel-text">
          Sign in to {[asks.slice(0, -1).join(', '), asks.at(-1)].filter(Boolean).join(' or ')}. <SignInLink />
        </p>
      ) : (
        <>
          {failed ? <RetryScaffold unit={unit} writer={writer} /> : null}
          {behind ? <StandardFilesBehind unit={unit} writer={writer} /> : null}
          <TaskFromGoal unit={unit} crew={crew} writer={writer} />
          <BenchmarkForm unit={unit} agents={agents} writer={writer} />
        </>
      )}
    </section>
  )
}

/** The retry button, and its dialog: the repository must be empty first. */
function RetryScaffold({ unit, writer }: { unit: Unit; writer: UnitWriter }) {
  const dialog = useRef<HTMLDialogElement>(null)
  const [sending, setSending] = useState(false)
  const [sent, setSent] = useState(false)
  const [error, setError] = useState<WriteError>()
  const ns = unit.metadata.namespace ?? ''
  const name = unit.metadata.name
  const repo = unit.status?.repositoryURL

  function open() {
    setError(undefined)
    setSent(false)
    dialog.current?.showModal()
  }

  async function retry() {
    setSending(true)
    try {
      await writer.retry(ns, name)
      setSent(true)
    } catch (err) {
      setError(writeError(err))
    } finally {
      setSending(false)
      dialog.current?.close()
    }
  }

  return (
    <div className="unit-action">
      <h3 className="object-section">Retry the scaffold</h3>
      <p className="panel-text">
        Once its cause is fixed, the factory scaffolds it again. It scaffolds only an empty repository.
      </p>
      <Button variant="secondary" onClick={open} disabled={sending}>
        Retry the scaffold…
      </Button>
      {sent ? (
        <p className="form-done" role="status">
          Asked the factory to retry; the phase above follows it.
        </p>
      ) : null}
      {error ? <FormError error={error} /> : null}
      <dialog ref={dialog} className="dialog" aria-labelledby={`retry-${name}`}>
        <h2 className="panel-title small-title" id={`retry-${name}`}>
          Retry the scaffold of {name}?
        </h2>
        <p className="panel-text">
          Empty the repository first: delete every branch and commit in it, or delete and recreate it empty. If it still
          has commits the factory didn’t make, the retry fails again.
        </p>
        {repo ? (
          <p className="panel-text">
            <a href={repo} target="_blank" rel="noreferrer">
              Open the repository <ExternalLinkIcon size={12} />
            </a>
          </p>
        ) : null}
        <div className="form-row dialog-buttons">
          <Button variant="secondary" onClick={() => dialog.current?.close()}>
            Cancel
          </Button>
          <Button onClick={retry} disabled={sending}>
            {sending ? 'Retrying…' : 'It is empty: retry'}
          </Button>
        </div>
      </dialog>
    </div>
  )
}

/**
 * Whether these actions show the Standard's files left out, with their take
 * and keep buttons: actions are on, someone may write, and the files are
 * answerable. Otherwise the Unit page lists them itself.
 */
export function answersLeftOut(session: UiSession | undefined, unit: Unit): boolean {
  return !!session?.actions && !(session.mode === 'oidc' && !session.user) && answerable(unit)
}

/**
 * Whether a person may answer the Standard's files left out: some are behind
 * and no take runs or waits. The operator ignores an answer while a take is in
 * flight, stopped or not.
 */
function answerable(unit: Unit): boolean {
  const standard = unit.status?.standard
  const update = standard?.update
  return !!standard?.behind?.length && (!update || (!!update.stopped && !update.take))
}

/** The Standard's files left out, and the take and keep buttons, each one write. */
function StandardFilesBehind({ unit, writer }: { unit: Unit; writer: UnitWriter }) {
  const [sending, setSending] = useState<StandardAnswer>()
  const [sent, setSent] = useState<StandardAnswer>()
  const [error, setError] = useState<WriteError>()
  const ns = unit.metadata.namespace ?? ''
  const name = unit.metadata.name
  const standard = unit.status!.standard!

  async function answer(a: StandardAnswer) {
    setSending(a)
    setSent(undefined)
    setError(undefined)
    try {
      await writer.answerStandard(ns, name, a, standard.ref)
      setSent(a)
    } catch (err) {
      setError(writeError(err))
    } finally {
      setSending(undefined)
    }
  }

  return (
    <div className="unit-action">
      <h3 className="object-section">Quality standard files left out</h3>
      <p className="panel-text">
        {standard.name}’s updates left these out, as the repository changed them in the same lines:
      </p>
      <LeftOutFiles files={standard.behind ?? []} className="panel-text" />
      <p className="panel-text">
        Taking opens a pull request with {standard.name} {standard.ref}’s version that keeps the repository’s other
        changes and lists the lines it drops. Keeping leaves the repository’s version until the quality standard changes
        the file again.
      </p>
      <div className="form-row">
        <Button onClick={() => answer('take')} disabled={!!sending}>
          {sending === 'take' ? 'Asking…' : 'Take the quality standard’s version'}
        </Button>
        <Button variant="secondary" onClick={() => answer('keep')} disabled={!!sending}>
          {sending === 'keep' ? 'Asking…' : 'Keep ours'}
        </Button>
      </div>
      {sent ? (
        <p className="form-done" role="status">
          Asked the factory to{' '}
          {sent === 'take' ? 'take the quality standard’s version' : 'keep the repository’s version'}; the part’s status
          above follows it.
        </p>
      ) : null}
      {error ? <FormError error={error} /> : null}
    </div>
  )
}

/** A goal box that starts a Task with the Crew's implementer and reviewer, then links to it. */
function TaskFromGoal({ unit, crew, writer }: { unit: Unit; crew: Crew | undefined; writer: UnitWriter }) {
  const id = useId()
  const [goal, setGoal] = useState('')
  const [sending, setSending] = useState(false)
  const [started, setStarted] = useState<string>()
  const [error, setError] = useState<WriteError>()
  const ns = unit.metadata.namespace ?? ''
  const name = unit.metadata.name

  if (!crew) {
    return (
      <div className="unit-action">
        <h3 className="object-section">Start a Task</h3>
        <p className="panel-text">
          A Task takes its implementer and reviewer from the Unit’s Crew, and this page sees no Crew for {name} (none
          yet, or one it can’t read).
        </p>
      </div>
    )
  }

  async function submit(e: FormEvent) {
    e.preventDefault()
    setSending(true)
    setError(undefined)
    setStarted(undefined)
    try {
      // The goal goes as typed, trimmed: the CRD, not the UI, refuses an empty one.
      setStarted(await writer.startTask(ns, name, crew!, goal.trim()))
      setGoal('')
    } catch (err) {
      setError(writeError(err))
    } finally {
      setSending(false)
    }
  }

  return (
    <form className="unit-action" onSubmit={submit}>
      <h3 className="object-section">
        <label htmlFor={`${id}-goal`}>Start a task</label>
      </h3>
      <p className="panel-text">
        <span className="mono">{crew.spec.implementer.name}</span> implements it and{' '}
        <span className="mono">{crew.spec.reviewer.name}</span> reviews it, as in crew{' '}
        <span className="mono">{crew.metadata.name}</span>.
      </p>
      <textarea
        id={`${id}-goal`}
        className="input"
        value={goal}
        placeholder="What the change must achieve, in plain words…"
        onChange={(e) => setGoal(e.target.value)}
        disabled={sending}
      />
      <Button type="submit" disabled={sending}>
        {sending ? 'Starting…' : 'Start the Task'}
      </Button>
      {started ? (
        <p className="form-done" role="status">
          Started Task <a href={pageHref(ns, 'Task', started)}>{started}</a>.
        </p>
      ) : null}
      {error ? <FormError error={error} /> : null}
    </form>
  )
}
