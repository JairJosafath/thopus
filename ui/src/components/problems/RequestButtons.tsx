// Accept and Decline on a request waiting in Ask. For a GitHub issue each
// sends the Problem's releases list with the issue's number added to the entry's
// accepted or declined requests, behind a test of the resourceVersion, as the
// other releases settings do. For an item of a request source each changes
// that entry's accepted and declined under spec.requestSources, behind a test
// of the entry as read, and never touches spec.releases (#163). It is a
// setting, so it needs actions on; the CRD judges it, and a refusal shows the
// API server's message.

import { useContext, useState } from 'react'
import type { ProblemWriter } from '../../k8s/problems'
import { canWrite } from '../../k8s/session'
import type { ProblemRelease, ProblemRequestSource } from '../../k8s/types'
import { SessionContext } from '../../lib/hooks'
import {
  answerRequest,
  answerSourceRequest,
  requestAnswered,
  sourceRequestAnswered,
  type RequestAnswer,
  type RequestRef,
} from '../../model/requests'
import { SignInLink } from '../Account'
import { FormError } from './PromptForm'
import { writeError, type WriteError } from './errors'
import { Button } from '../ui/kit'
import { useAdvanced } from '../../lib/prefs'

const ANSWERS: { answer: RequestAnswer; label: string; explanation: string }[] = [
  { answer: 'accept', label: 'Accept', explanation: 'Let it through to the planner' },
  {
    answer: 'decline',
    label: 'Decline',
    explanation: 'Turn it down: thopus says on the issue that it is not taken, and closes it',
  },
]

export function RequestButtons({
  namespace,
  name,
  writer,
  releases,
  requestSources,
  resourceVersion,
  request,
  label,
  settled,
}: {
  namespace: string
  name: string
  writer: ProblemWriter
  releases: ProblemRelease[]
  requestSources: ProblemRequestSource[]
  resourceVersion?: string
  request: RequestRef
  /** The request, as its buttons name it: "acme/cel-lens #12", "product:ENG-412". */
  label: string
  /** The repository's or source's answered numbers whose issues or items are closed, which an answer drops. */
  settled?: number[]
}) {
  const session = useContext(SessionContext)
  const [sending, setSending] = useState<RequestAnswer>()
  const [error, setError] = useState<WriteError>()
  // The resourceVersion an answer was sent from: until the watch brings the
  // Problem it made, a second click would send a stale list.
  const [sentFrom, setSentFrom] = useState<string>()
  const waitingForWatch = sentFrom !== undefined && sentFrom === resourceVersion
  const answered =
    'source' in request
      ? sourceRequestAnswered(requestSources, request.source, request.number)
      : requestAnswered(releases, request.repository, request.number)
  const can = canWrite(session, 'setting')
  const [advanced] = useAdvanced()

  if (answered) {
    return (
      <div className="problem-answers" role="status">
        <span className="pill pill-waiting">
          {answered === 'accepted' ? 'Accepted; it waits for a round' : 'Declined; thopus closes the issue'}
        </span>
      </div>
    )
  }
  if (can === 'signIn') {
    return (
      <div className="problem-answers">
        <SignInLink /> <span className="field-hint">to accept or decline it.</span>
      </div>
    )
  }
  if (can === 'off' && !advanced) {
    // Outside Advanced (#572, D1): who can answer it, never the field or kubectl.
    return (
      <div className="problem-answers">
        <span className="field-hint">
          This page answers requests only once whoever runs thopus turns its actions on; until then, ask them to.
        </span>
      </div>
    )
  }
  if (can === 'off') {
    return (
      <div className="problem-answers">
        <span className="field-hint">
          The UI answers requests only with actions on; until then, add {request.number} to the entry’s{' '}
          <span className="mono">{'source' in request ? 'accepted' : 'requests.accepted'}</span> or{' '}
          <span className="mono">{'source' in request ? 'declined' : 'requests.declined'}</span> with kubectl.
        </span>
      </div>
    )
  }

  // The write an answer makes, or undefined when no entry takes requests from there.
  const next = (answer: RequestAnswer): (() => Promise<void>) | undefined => {
    if ('source' in request) {
      const item = answerSourceRequest(requestSources, request.source, request.number, answer, settled)
      return item && (() => writer.answerSourceRequest(namespace, name, item))
    }
    const list = answerRequest(releases, request.repository, request.number, answer, settled)
    return list && (() => writer.setSettings(namespace, name, { releases: list, resourceVersion }))
  }

  async function send(answer: RequestAnswer) {
    const write = next(answer)
    if (!write) return
    setSending(answer)
    setError(undefined)
    try {
      await write()
      setSentFrom(resourceVersion)
    } catch (err) {
      setError(writeError(err))
    } finally {
      setSending(undefined)
    }
  }

  return (
    <div className="problem-answers">
      {ANSWERS.map((a) => (
        <Button
          key={a.answer}
          size="s"
          variant={a.answer === 'accept' ? 'primary' : 'secondary'}
          title={a.explanation}
          aria-label={`${a.label} ${label}`}
          // Off while one is sent and until the watch brings it, or when no entry takes requests from the repository.
          disabled={sending !== undefined || waitingForWatch || !next(a.answer)}
          onClick={() => send(a.answer)}
        >
          {sending === a.answer ? `${a.label === 'Accept' ? 'Accepting' : 'Declining'}…` : a.label}
        </Button>
      ))}
      {error ? <FormError error={error} /> : null}
    </div>
  )
}
