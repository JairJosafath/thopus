// A person's Yes or No to a template that agents drafted, or a shared one
// (spec.templateAnswer, #935): other agents would follow it, so only a person
// signed in says so, never the UI as itself (the admission policy
// config/policy/template_answer_policy.yaml). The answer is to the files whose
// digest the page showed; server.mjs refuses one to any other. A No stands on the app's page, where a
// person may say yes after all (#994).

import { useContext, useState } from 'react'
import type { ProblemWriter, TemplateAnswer } from '../../k8s/problems'
import { signInState } from '../../k8s/session'
import type { Problem } from '../../k8s/types'
import { SessionContext } from '../../lib/hooks'
import { useAdvanced } from '../../lib/prefs'
import { templateToRead } from '../../model/problem'
import { CantAct, WhoMay } from '../WhoActs'
import { FormError } from './PromptForm'
import { writeError, type WriteError } from './errors'
import { Button } from '../ui/kit'

/** The answer on an app's page: the buttons for a person signed in, else Sign in, or who may. */
export function TemplateWay({
  namespace,
  name,
  digest,
  writer,
  read,
  declined,
}: {
  namespace: string
  name: string
  /** Unset once it is answered, or while status names no files. */
  digest?: string
  /** Unset where the page answers nothing. */
  writer?: ProblemWriter
  /** Where its files are read. */
  read?: string
  /** Somebody said no to it: only a yes is left to say. */
  declined?: boolean
}) {
  const session = useContext(SessionContext)
  const to = declined ? 'say yes to it' : 'say yes or no to it'
  const who = signInState(session)
  return (
    <div className={declined ? 'app-decision' : undefined}>
      {read ? (
        <p>
          <a href={read} target="_blank" rel="noreferrer">
            Read its files
          </a>
        </p>
      ) : null}
      {!digest ? null : who === 'out' ? (
        <CantAct can="signIn" what={to} />
      ) : who === 'in' && session?.actions && writer ? (
        <AnswerTemplate
          key={digest}
          namespace={namespace}
          name={name}
          digest={digest}
          writer={writer}
          size="s"
          declined={declined}
        />
      ) : (
        <p className="field-hint">
          Only a person signed in says {declined ? 'yes to it' : 'yes or no to it'}. <WhoMay />
        </p>
      )}
    </div>
  )
}

/**
 * The template somebody said no to, on the app's page for as long as that answer stands: what it is, and a yes after
 * all. Nothing where there is none.
 */
export function DeclinedTemplate({ problem, writer }: { problem: Problem; writer?: ProblemWriter }) {
  const [advanced] = useAdvanced()
  const { draft } = problem.status ?? {}
  if (draft?.state !== 'Declined' || !draft.digest) return null
  const { templateAnswer: said } = problem.spec
  const yes = said?.answer === 'Yes' && said.digest === draft.digest
  const { read, digest } = templateToRead(problem.status ?? {})
  return (
    <section className="panel problem-card-panel" aria-label="A template somebody said no to">
      <header className="problem-panel-head">
        <h2 className="problem-panel-title">
          {yes ? 'You get this template after all' : 'Somebody said no to a template'}
        </h2>
      </header>
      <div className="app-decision">
        <p className="panel-text">
          {yes
            ? `Somebody said yes to ${draft.framework} after all. thopus installs it, and the app goes on.`
            : `Nothing installed fits a part of this app, and ${draft.framework}, the template thopus drafted for it, got a no. So it isn’t installed.`}
        </p>
        {yes && draft.why ? <p className="panel-text">That didn’t work so far. thopus tries again by itself.</p> : null}
        {yes && draft.why && advanced ? <p className="field-hint mono">{draft.why}</p> : null}
        <TemplateWay
          namespace={problem.metadata.namespace ?? ''}
          name={problem.metadata.name}
          digest={yes ? undefined : digest}
          writer={writer}
          read={read}
          declined
        />
      </div>
    </section>
  )
}

export function AnswerTemplate({
  namespace,
  name,
  digest,
  writer,
  size,
  declined,
}: {
  namespace: string
  /** The Problem that waits with it. */
  name: string
  digest: string
  writer: ProblemWriter
  size?: 's'
  /** Somebody said no to it: only a yes is left to say. */
  declined?: boolean
}) {
  const [sending, setSending] = useState<TemplateAnswer>()
  const [said, setSaid] = useState<TemplateAnswer>()
  const [error, setError] = useState<WriteError>()

  async function say(answer: TemplateAnswer) {
    setSending(answer)
    setError(undefined)
    try {
      await writer.answerTemplate(namespace, name, digest, answer)
      setSaid(answer)
    } catch (err) {
      setError(writeError(err))
    } finally {
      setSending(undefined)
    }
  }

  if (said)
    return (
      <p className="form-done" role="status">
        {said === 'Yes'
          ? 'You said yes. thopus installs it, and the app goes on.'
          : 'You said no. thopus does not install it.'}
      </p>
    )
  return (
    <>
      <div className="form-row">
        <Button size={size} onClick={() => void say('Yes')} loading={sending === 'Yes'} disabled={!!sending}>
          {declined ? 'Say yes after all' : 'Yes, install it'}
        </Button>
        {declined ? null : (
          <Button
            size={size}
            variant="secondary"
            onClick={() => void say('No')}
            loading={sending === 'No'}
            disabled={!!sending}
          >
            No
          </Button>
        )}
      </div>
      <p className="field-hint">
        Read its files first: other agents follow what they say. Your answer is to the files as they are now.
      </p>
      {error ? <FormError error={error} /> : null}
    </>
  )
}
