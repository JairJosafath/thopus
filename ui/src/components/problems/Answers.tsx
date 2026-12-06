// One-click answers on a Problem's page: a button per answer to an item that
// waits for the person, each appending the prompt model/answers.ts words from
// the item. Once sent, the item says so until the next round takes the prompt.

import { useContext, useState } from 'react'
import type { ProblemWriter } from '../../k8s/problems'
import { canWrite } from '../../k8s/session'
import { SessionContext } from '../../lib/hooks'
import { shownAnswer, type Answer, type AnswerKind, type SentAnswer } from '../../model/answers'
import type { ProblemPrompt } from '../../model/problem'
import { SignInLink } from '../Account'
import { FormError } from './PromptForm'
import { writeError, type WriteError } from './errors'
import { Button } from '../ui/kit'

/** What every answer on one Problem shares: where it writes and the prompts it has. */
export interface AnswerContext {
  namespace: string
  name: string
  writer: ProblemWriter
  prompts: ProblemPrompt[]
  /** Every prompt the Problem was written, the retired ones too. */
  written: number
}

export function AnswerButtons({
  context,
  label,
  answers,
  recommended,
}: {
  context: AnswerContext
  /** The item, as its buttons name it: "storefront #3". */
  label: string
  answers: Answer[]
  /** The answer the Problem would give, shown first among equals. */
  recommended?: AnswerKind
}) {
  const session = useContext(SessionContext)
  const [sending, setSending] = useState<Answer>()
  // The answer sent, and how many prompts the Problem had written then: it shows
  // as answered until the watch brings the prompt, then the prompts say.
  const [sent, setSent] = useState<SentAnswer>()
  const [error, setError] = useState<WriteError>()
  const answered = shownAnswer(answers, context.prompts, context.written, sent)
  const can = canWrite(session, 'prompt')

  if (answered) {
    return (
      <div className="problem-answers" role="status">
        <span className="pill pill-waiting" title={answered.prompt}>
          Answered: {answered.label}, for the next round
        </span>
      </div>
    )
  }
  if (can === 'signIn') {
    return (
      <div className="problem-answers">
        <SignInLink /> <span className="field-hint">to answer here.</span>
      </div>
    )
  }

  async function answer(a: Answer) {
    setSending(a)
    setError(undefined)
    try {
      const written = context.written
      await context.writer.addPrompt(context.namespace, context.name, a.prompt)
      setSent({ answer: a, written })
    } catch (err) {
      setError(writeError(err))
    } finally {
      setSending(undefined)
    }
  }

  return (
    <div className="problem-answers">
      {answers.map((a) => (
        <Button
          key={a.kind}
          size="s"
          variant={a.kind === recommended ? 'primary' : 'secondary'}
          title={`${a.explanation}: adds the prompt "${a.prompt}"`}
          aria-label={`${a.label} ${label}${a.kind === recommended ? ', as it would' : ''}`}
          disabled={sending !== undefined}
          onClick={() => answer(a)}
        >
          {sending === a ? 'Answering…' : a.label}
        </Button>
      ))}
      {error ? <FormError error={error} /> : null}
    </div>
  )
}
