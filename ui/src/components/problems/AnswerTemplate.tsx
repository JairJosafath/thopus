// A person's Yes or No to a template that agents drafted, or a shared one
// (spec.templateAnswer, #935): other agents would follow it, so only a person
// signed in says so, never the UI as itself (the admission policy
// config/policy/template_answer_policy.yaml). The answer is to the files whose
// digest the page showed; server.mjs refuses one to any other.

import { useContext, useState } from 'react'
import type { ProblemWriter, TemplateAnswer } from '../../k8s/problems'
import { signInState } from '../../k8s/session'
import { SessionContext } from '../../lib/hooks'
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
}: {
  namespace: string
  name: string
  /** Unset once it is answered, or while status names no files. */
  digest?: string
  /** Unset where the page answers nothing. */
  writer?: ProblemWriter
  /** Where its files are read. */
  read?: string
}) {
  const session = useContext(SessionContext)
  const who = signInState(session)
  return (
    <div>
      {read ? (
        <p>
          <a href={read} target="_blank" rel="noreferrer">
            Read its files
          </a>
        </p>
      ) : null}
      {!digest ? null : who === 'out' ? (
        <CantAct can="signIn" what="say yes or no to it" />
      ) : who === 'in' && session?.actions && writer ? (
        <AnswerTemplate key={digest} namespace={namespace} name={name} digest={digest} writer={writer} size="s" />
      ) : (
        <p className="field-hint">
          Only a person signed in says yes or no to it. <WhoMay />
        </p>
      )}
    </div>
  )
}

export function AnswerTemplate({
  namespace,
  name,
  digest,
  writer,
  size,
}: {
  namespace: string
  /** The Problem that waits with it. */
  name: string
  digest: string
  writer: ProblemWriter
  size?: 's'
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
          Yes, install it
        </Button>
        <Button
          size={size}
          variant="secondary"
          onClick={() => void say('No')}
          loading={sending === 'No'}
          disabled={!!sending}
        >
          No
        </Button>
      </div>
      <p className="field-hint">
        Read its files first: other agents follow what they say. Your answer is to the files as they are now.
      </p>
      {error ? <FormError error={error} /> : null}
    </>
  )
}
