// "I have a repository" in New idea (#994): the Git host, the repository and the command that checks it make an app.
// Then the same dialog shows the one file to commit, which is the repository's own yes; the app's page shows it too.

import { useEffect, useId, useRef, useState, type FormEvent } from 'react'
import type { ProblemWriter } from '../../k8s/problems'
import type { GitProvider, Problem } from '../../k8s/types'
import { askedRepository, firstHost, hostTitle } from '../../model/appHost'
import { AgentIcon, HumanIcon } from '../icons'
import { pageHref } from '../objects/links'
import { Button, ButtonLink } from '../ui/kit'
import { AddFile } from './Adoption'
import { writeError, type WriteError } from './errors'
import { GitHostField } from './GitHostField'
import { FormError } from './PromptForm'

export function RepositoryForm({
  namespace,
  problems,
  writer,
  hosts,
  hostsLoading = false,
  onMade,
  onClose,
}: {
  namespace: string
  /** The project's apps: their names are taken, and the new one says there which file it wants. */
  problems: Problem[]
  writer: ProblemWriter
  hosts?: GitProvider[]
  hostsLoading?: boolean
  /** The app is made: the form gives way to its file. */
  onMade?: () => void
  onClose?: () => void
}) {
  const id = useId()
  const [typed, setTyped] = useState('')
  const [command, setCommand] = useState('')
  const [typedName, setTypedName] = useState<string>()
  const [pickedHost, setPickedHost] = useState<string>()
  const host = hosts?.find((h) => h.metadata.name === pickedHost) ?? firstHost(hosts ?? [])
  const [sending, setSending] = useState(false)
  const [error, setError] = useState<WriteError>()
  const [made, setMade] = useState<{ name: string; host?: GitProvider }>()
  const { name: repository, why } = askedRepository(typed, host)
  const taken = problems.map((p) => p.metadata.name)
  const name = typedName ?? (repository ? freeName(repository, taken) : '')

  async function submit(e: FormEvent) {
    e.preventDefault()
    if (!repository || !name || hostsLoading) return
    setSending(true)
    setError(undefined)
    try {
      await writer.adopt(namespace, name, {
        repository,
        checkCommand: command.trim() || undefined,
        gitHost: host?.metadata.name,
      })
      setMade({ name, host })
      onMade?.()
    } catch (err) {
      setError(writeError(err))
    } finally {
      setSending(false)
    }
  }

  if (made)
    return (
      <Made
        namespace={namespace}
        name={made.name}
        host={made.host}
        problem={problems.find((p) => p.metadata.name === made.name)}
        onClose={onClose}
      />
    )
  return (
    <form className="problem-new problem-new-bare" onSubmit={(e) => void submit(e)}>
      <div className="problem-new-layout">
        <div className="problem-new-fields">
          {hostsLoading ? null : (
            <GitHostField
              hosts={hosts}
              host={host}
              onPick={setPickedHost}
              disabled={sending}
              hint="Where the repository is."
            />
          )}
          <label className="field" htmlFor={`${id}-repository`}>
            <span className="field-label">Which repository?</span>
          </label>
          <input
            id={`${id}-repository`}
            className="input mono"
            value={typed}
            placeholder={host ? `${host.spec.owner}/orders` : 'orders'}
            spellCheck={false}
            autoCapitalize="none"
            autoComplete="off"
            aria-invalid={why ? true : undefined}
            aria-describedby={`${id}-repository-hint`}
            onChange={(e) => setTyped(e.target.value)}
            disabled={sending}
            data-autofocus
          />
          <p className="field-hint" id={`${id}-repository-hint`} role={why ? 'status' : undefined}>
            {why ?? (
              <>
                Its name or its address.{' '}
                {host ? (
                  <>
                    It is one of <span className="mono">{host.spec.owner}</span> on {hostTitle(host)}, with a
                    branch{' '}
                  </>
                ) : (
                  'It has a branch '
                )}
                <span className="mono">main</span>.
              </>
            )}
          </p>
          <label className="field" htmlFor={`${id}-command`}>
            <span className="field-label">Which command checks it?</span>
          </label>
          <input
            id={`${id}-command`}
            className="input mono"
            value={command}
            placeholder="make check"
            maxLength={256}
            spellCheck={false}
            autoCapitalize="none"
            autoComplete="off"
            aria-describedby={`${id}-command-hint`}
            onChange={(e) => setCommand(e.target.value)}
            disabled={sending}
          />
          <p className="field-hint" id={`${id}-command-hint`}>
            One command, such as <span className="mono">npm test</span>. An agent runs it before it hands in a change.
            Left empty, it is <span className="mono">make check</span>.
          </p>
          <label className="field" htmlFor={`${id}-name`}>
            <span className="field-label">Name</span>
          </label>
          <input
            id={`${id}-name`}
            className="input mono"
            value={name}
            placeholder="from the repository"
            spellCheck={false}
            autoCapitalize="none"
            autoComplete="off"
            aria-describedby={`${id}-name-hint`}
            onChange={(e) => setTypedName(e.target.value)}
            disabled={sending}
          />
          <p className="field-hint" id={`${id}-name-hint`}>
            What the app is called here. The repository keeps its own name.
          </p>
          {error ? <FormError error={error} /> : null}
          <div className="form-row">
            <Button type="submit" size="s" loading={sending} disabled={!repository || !name || hostsLoading}>
              {sending ? 'Adding…' : 'Add the repository'}
            </Button>
          </div>
          <p className="field-hint">
            This writes nothing to the repository. Next you see the file that lets thopus in.
          </p>
        </div>
        <WhatHappens />
      </div>
    </form>
  )
}

/** The repository's own name while it is free, else with a number. */
function freeName(repository: string, taken: string[]): string {
  if (!taken.includes(repository)) return repository
  for (let n = 2; ; n++) if (!taken.includes(`${repository}-${n}`)) return `${repository}-${n}`
}

/** The app is made: the file it waits for, and the way to its page. */
function Made({
  namespace,
  name,
  host,
  problem,
  onClose,
}: {
  namespace: string
  name: string
  host?: GitProvider
  problem?: Problem
  onClose?: () => void
}) {
  const heading = useRef<HTMLHeadingElement>(null)
  // The form that had the focus is gone.
  useEffect(() => heading.current?.focus(), [])
  return (
    <div className="adoption">
      <h3 ref={heading} tabIndex={-1} className="panel-title small-title">
        <span className="mono">{name}</span> is added. One file to go
      </h3>
      {problem ? <AddFile problem={problem} host={host} /> : <p role="status">thopus gets the file ready…</p>}
      <div className="form-row where-buttons">
        <ButtonLink variant="primary" size="s" href={pageHref(namespace, 'Problem', name)} onClick={onClose}>
          Open its page
        </ButtonLink>
        <span className="field-hint">The page shows this file too, and what comes next.</span>
      </div>
    </div>
  )
}

const STEPS: { title: string; text: string; person?: boolean }[] = [
  {
    title: 'You add one file',
    text: 'It is the repository’s own yes. thopus never writes to a repository without it.',
    person: true,
  },
  {
    title: 'A check guards main',
    text: 'One named check… does so at once. Otherwise you choose from the checks thopus finds. From then on only thopus or an administrator merges to main.',
    person: true,
  },
  {
    title: 'Agents open pull requests',
    text: 'Each works on a branch of its own, and another agent reviews the change.',
  },
  {
    title: 'You approve',
    text: 'Each change waits for your yes, and then thopus merges it. Only a separate fix to a protected file, such as .devcontainer/, goes on without you.',
    person: true,
  },
]

function WhatHappens() {
  return (
    <aside className="how-it-runs" aria-label="What happens then">
      <h3 className="how-it-runs-title">What happens then</h3>
      <ol className="how-it-runs-steps">
        {STEPS.map((s, i) => (
          <li key={s.title} className={s.person ? 'run-step run-step-person' : 'run-step'}>
            <span className="run-step-head">
              {s.person ? <HumanIcon size={14} /> : <AgentIcon size={14} />}
              <span className="run-step-title">
                <span className="visually-hidden">{i + 1}.</span>
                {s.title}
              </span>
            </span>
            <span className="run-step-text">{s.text}</span>
          </li>
        ))}
      </ol>
    </aside>
  )
}
