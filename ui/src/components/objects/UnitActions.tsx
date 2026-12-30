// The Unit page's actions, with UI actions on: start a Task from a goal with
// the Unit's Crew, and start a Benchmark of the namespace's Agents on it
// (BenchmarkForm); and what its "What you do now" does (UnitNextAction, #935):
// retry a Failed scaffold, behind a dialog that says to empty the repository
// first, or take or keep the Standard's files its updates left out. With
// nobody signed in where people sign in, "Sign in" stands in their place. Each
// write shows the API server's message when it refuses one; nothing here judges
// a value (design.md, UI actions).

import { useContext, useId, useRef, useState, type FormEvent } from 'react'
import type { UnitWriter, StandardAnswer } from '../../k8s/units'
import { canWrite } from '../../k8s/session'
import type { Agent, Unit, Crew } from '../../k8s/types'
import { SessionContext } from '../../lib/hooks'
import { usePlain } from '../../lib/prefs'
import type { NextStep } from '../../model/lifecycle'
import { CantAct } from '../WhoActs'
import { writeError, type WriteError } from '../problems/errors'
import { FormError } from '../problems/PromptForm'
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
  const can = canWrite(session, 'setting')
  return (
    <section className="panel unit-actions" aria-labelledby="unit-actions">
      <h2 className="panel-title small-title" id="unit-actions">
        Act on it
      </h2>
      {can === 'act' ? (
        <>
          <TaskFromGoal unit={unit} crew={crew} writer={writer} />
          <BenchmarkForm unit={unit} agents={agents} writer={writer} />
        </>
      ) : (
        <CantAct can={can} what="start a task or an agent comparison on it" />
      )}
    </section>
  )
}

/** What the Unit's next step does right in "What you do now", or what stands in its place (#935). */
export function UnitNextAction({
  unit,
  action,
  writer,
}: {
  unit: Unit
  action: NextStep['action']
  writer: UnitWriter
}) {
  const can = canWrite(useContext(SessionContext), 'setting')
  if (action === 'retry')
    return can === 'act' ? (
      <RetryScaffold unit={unit} writer={writer} />
    ) : (
      <CantAct can={can} what="retry its scaffold" />
    )
  if (action === 'leftOut')
    return can === 'act' ? (
      <TakeOrKeep
        namespace={unit.metadata.namespace ?? ''}
        name={unit.metadata.name}
        at={unit.status?.standard?.ref ?? ''}
        writer={writer}
      />
    ) : (
      <CantAct can={can} what="take or keep those files" />
    )
  return null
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
    <div>
      <Button size="s" onClick={open} disabled={sending}>
        Retry the scaffold…
      </Button>
      {sent ? (
        <p className="form-done" role="status">
          Asked the factory to retry; the steps above follow it.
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
 * Whether a person may answer the Standard's files left out: some are behind
 * and no take runs or waits. The operator ignores an answer while a take is in
 * flight, stopped or not.
 */
export function answerable(unit: Unit): boolean {
  const standard = unit.status?.standard
  const update = standard?.update
  return !!standard?.behind?.length && (!update || (!!update.stopped && !update.take))
}

/** Take the Standard's version of the files left out, or keep the repository's: a button each, one write each. */
export function TakeOrKeep({
  namespace,
  name,
  at,
  writer,
}: {
  namespace: string
  /** The Unit. */
  name: string
  /** The Standard's ref the answer is to. */
  at: string
  writer: UnitWriter
}) {
  const [sending, setSending] = useState<StandardAnswer>()
  const [sent, setSent] = useState<StandardAnswer>()
  const [error, setError] = useState<WriteError>()

  async function answer(a: StandardAnswer) {
    setSending(a)
    setSent(undefined)
    setError(undefined)
    try {
      await writer.answerStandard(namespace, name, a, at)
      setSent(a)
    } catch (err) {
      setError(writeError(err))
    } finally {
      setSending(undefined)
    }
  }

  return (
    <div>
      <div className="form-row">
        <Button size="s" onClick={() => answer('take')} disabled={!!sending}>
          {sending === 'take' ? 'Asking…' : 'Take the quality standard’s version'}
        </Button>
        <Button size="s" variant="secondary" onClick={() => answer('keep')} disabled={!!sending}>
          {sending === 'keep' ? 'Asking…' : 'Keep ours'}
        </Button>
      </div>
      {sent ? (
        <p className="form-done" role="status">
          Asked the factory to{' '}
          {sent === 'take' ? 'take the quality standard’s version' : 'keep the repository’s version'}; the part’s status
          follows it.
        </p>
      ) : null}
      {error ? <FormError error={error} /> : null}
    </div>
  )
}

/** A goal box that starts a Task with the Crew's implementer and reviewer, then links to it. */
function TaskFromGoal({ unit, crew, writer }: { unit: Unit; crew: Crew | undefined; writer: UnitWriter }) {
  const id = useId()
  const say = usePlain()
  const [goal, setGoal] = useState('')
  const [sending, setSending] = useState(false)
  const [started, setStarted] = useState<string>()
  const [error, setError] = useState<WriteError>()
  const ns = unit.metadata.namespace ?? ''
  const name = unit.metadata.name

  if (!crew) {
    return (
      <div className="unit-action">
        <h3 className="object-section">{say('Start a Task')}</h3>
        <p className="panel-text">
          {say(
            `A Task takes its implementer and reviewer from the Unit’s Crew, and this page sees no Crew for ${name} (none yet, or one it can’t read).`,
          )}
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
        {sending ? 'Starting…' : say('Start the Task')}
      </Button>
      {started ? (
        <p className="form-done" role="status">
          {say('Started Task')} <a href={pageHref(ns, 'Task', started)}>{started}</a>.
        </p>
      ) : null}
      {error ? <FormError error={error} /> : null}
    </form>
  )
}
