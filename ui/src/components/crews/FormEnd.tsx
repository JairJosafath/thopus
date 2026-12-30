// The end of a form on one crew or more (#994): the button, what somebody else changed, and which crews said no.

import type { Crew } from '../../k8s/types'
import { titleOf } from '../../model/describe'
import { writeError } from '../problems/errors'
import { FormError } from '../problems/PromptForm'
import { Button } from '../ui/kit'
import type { CrewForm } from './useCrewForm'

export function FormEnd({
  form,
  crews,
  same,
  off,
  label = 'Save',
  onAgain,
  onCancel,
}: {
  form: CrewForm
  crews: Crew[]
  /** The form asks for nothing new. */
  same: boolean
  /** Something in it must be put right first. */
  off?: boolean
  label?: string
  onAgain: () => void
  onCancel: () => void
}) {
  const { moved, sending, failed, tried } = form
  return (
    <>
      <div className="form-row where-buttons">
        {moved ? (
          <Button variant="primary" size="s" onClick={onAgain}>
            Look again
          </Button>
        ) : (
          <Button
            variant="primary"
            size="s"
            type="submit"
            disabled={sending || same || off}
            // The second press of a double click is no second thought.
            onClick={(e) => {
              if (e.detail > 1) e.preventDefault()
            }}
          >
            {sending ? 'Saving…' : label}
          </Button>
        )}
        <Button variant="ghost" size="s" disabled={sending} onClick={onCancel}>
          Cancel
        </Button>
        {same && !moved && !off ? <span className="field-hint">That is how it is now.</span> : null}
      </div>
      {moved && !failed.length ? (
        <p className="where-fault">Somebody changed this while you had it open. Look at it as it is now.</p>
      ) : null}
      {tried && failed.length ? <p className="panel-text">Nothing was changed.</p> : null}
      {failed.map(({ name, error, stale }) => {
        const { message, signIn } = writeError(error)
        const title = titleOf(crews.find((c) => c.metadata.name === name) ?? { metadata: { name } })
        const about = crews.length > 1 ? `${title}: ` : ''
        const said = stale ? 'somebody changed this meanwhile, so it stays as it is now.' : message
        return (
          <FormError
            key={name}
            error={{ message: about ? about + said : said[0].toUpperCase() + said.slice(1), signIn }}
          />
        )
      })}
    </>
  )
}
