// A Problem card's prompt field, and the error line the Problem forms share.

import { useContext, useEffect, useId, useState, type FormEvent } from 'react'
import type { ProblemWriter } from '../../k8s/problems'
import { canWrite } from '../../k8s/session'
import { RefreshSession, SessionContext } from '../../lib/hooks'
import { SignInLink } from '../Account'
import { CantAct } from '../WhoActs'
import { ArrowUpIcon, WarningIcon } from '../icons'
import { writeError, type WriteError } from './errors'
import { isSendKey } from './keys'
import { Button, Kbd } from '../ui/kit'

/** A refused write's message; with a "Sign in" link when nobody signed in was the reason. */
export function FormError({ error }: { error: WriteError }) {
  // A 401 means the session the page knew of is gone: ask again, so the top bar agrees.
  const refresh = useContext(RefreshSession)
  useEffect(() => {
    if (error.signIn) refresh()
  }, [error, refresh])
  return (
    <p className="form-error" role="alert">
      <WarningIcon size={14} />
      <span>{error.message}</span>
      {error.signIn ? <SignInLink /> : null}
    </p>
  )
}

/**
 * A follow-up prompt for one Problem, as Figma's Composer: the planner takes
 * it in its next round. While the planner asks (needsInput) it is the page's
 * decision, so its button is Primary and says Answer (the UX review's R-026);
 * else it steers, a Secondary Add. Either stays off until there is text, and
 * ⌘↵ or Ctrl+↵ sends. A refused prompt shows the API server's message.
 */
export function PromptForm({
  namespace,
  name,
  writer,
  needsInput,
  round = 0,
  paused = false,
  app,
}: {
  namespace: string
  name: string
  writer: ProblemWriter
  needsInput: boolean
  /** The Problem's round, to say which round the prompt starts. */
  round?: number
  /** A paused Problem starts no round: its next round takes the prompt once it is resumed. */
  paused?: boolean
  /**
   * On the idea owner's app page (#570): the app's name as they read it. The
   * field then answers the planner and asks for a change in one, in the
   * product's words, and its button is the page's primary action.
   */
  app?: string
}) {
  const id = useId()
  const [prompt, setPrompt] = useState('')
  const [sending, setSending] = useState(false)
  const [error, setError] = useState<WriteError>()
  const signedOut = canWrite(useContext(SessionContext), 'prompt') === 'signIn'

  async function send() {
    if (!prompt.trim() || sending) return
    setSending(true)
    setError(undefined)
    try {
      await writer.addPrompt(namespace, name, prompt.trim())
      setPrompt('')
    } catch (err) {
      setError(writeError(err))
    } finally {
      setSending(false)
    }
  }

  function submit(e: FormEvent) {
    e.preventDefault()
    void send()
  }

  // Signed out with nothing typed there is nothing to lose: Sign in stands in the field's place (#935).
  if (signedOut && !prompt)
    return (
      <CantAct
        can="signIn"
        what={needsInput ? 'answer the planner' : app ? 'ask for a change' : 'add a prompt to steer it'}
      />
    )

  return (
    <form className="problem-prompt-form" onSubmit={submit}>
      <label className="visually-hidden" htmlFor={`${id}-prompt`}>
        {app
          ? needsInput
            ? `Answer the planner about ${app}`
            : `Ask for a change to ${app}`
          : needsInput
            ? `Answer problem ${name}`
            : `Add a prompt to problem ${name}`}
      </label>
      <div className="composer">
        <textarea
          id={`${id}-prompt`}
          className="composer-input"
          rows={needsInput ? 3 : 2}
          value={prompt}
          aria-describedby={`${id}-hint`}
          placeholder={
            needsInput
              ? `Answer the planner. Your answer is added as a prompt for round ${round + 1}…`
              : app
                ? 'Ask for a change, or answer what waits on you, in your own words…'
                : 'Add a prompt to steer it…'
          }
          onChange={(e) => setPrompt(e.target.value)}
          onKeyDown={(e) => {
            if (isSendKey(e)) {
              e.preventDefault()
              void send()
            }
          }}
          disabled={sending}
        />
        <div className="composer-foot">
          <Kbd hidden>⌘↵</Kbd>
          <Button
            variant={needsInput || app ? 'primary' : 'secondary'}
            size="s"
            type="submit"
            icon={<ArrowUpIcon size={14} />}
            loading={sending}
            disabled={!prompt.trim()}
          >
            {needsInput ? 'Answer' : app ? 'Ask' : 'Add'}
          </Button>
        </div>
      </div>
      <p className="composer-hint" id={`${id}-hint`}>
        {paused
          ? `Round ${round + 1} takes it once you resume the ${app ? 'app' : 'problem'}`
          : `Starts round ${round + 1}`}{' '}
        · ⌘↵ or Ctrl+↵ sends
      </p>
      {error ? <FormError error={error} /> : null}
    </form>
  )
}
