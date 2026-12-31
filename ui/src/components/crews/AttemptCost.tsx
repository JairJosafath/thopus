// What one attempt at an issue may cost (#994): on the app for all its crews, beside its budget per day, and on a
// crew for itself. Like that budget it takes only the right to act.

import { useId, useState, type FormEvent, type ReactNode } from 'react'
import { writeError, type WriteError } from '../problems/errors'
import { FormError } from '../problems/PromptForm'
import { Button } from '../ui/kit'

export function AttemptCost({
  says,
  current,
  act,
  off,
  save,
}: {
  /** What holds now, after "…, until the limit is higher: ". */
  says: ReactNode
  current: number | undefined
  /** Whether the page can change it. */
  act: boolean
  /** The button that takes it away, where there is one to take. */
  off?: { words: string; title: string }
  save: (usd: number | string | null) => Promise<void>
}) {
  const id = useId()
  const [typed, setTyped] = useState('')
  const [sending, setSending] = useState(false)
  const [error, setError] = useState<WriteError>()

  async function send(usd: number | string | null) {
    setSending(true)
    setError(undefined)
    try {
      await save(usd)
      setTyped('')
    } catch (err) {
      setError(writeError(err))
    } finally {
      setSending(false)
    }
  }
  function submit(e: FormEvent) {
    e.preventDefault()
    const t = typed.trim()
    if (t && !sending) void send(/^-?\d+$/.test(t) ? Number(t) : t)
  }

  return (
    <form className="problem-setting" onSubmit={submit}>
      <label className="field" htmlFor={act ? id : undefined}>
        <span className="field-label">Cost per attempt, US dollars</span>
        <span className="field-hint">
          Once the work on an issue has cost this much it waits, until the limit is higher: {says}. An issue gets up to
          three attempts.
        </span>
      </label>
      {act ? (
        <div className="form-row where-buttons">
          <input
            id={id}
            className="input problem-setting-number"
            inputMode="numeric"
            value={typed}
            placeholder={current ? String(current) : 'such as 20'}
            onChange={(e) => setTyped(e.target.value)}
            disabled={sending}
          />
          <Button variant="secondary" type="submit" disabled={sending || !typed.trim()}>
            Set limit
          </Button>
          {off ? (
            <Button variant="secondary" title={off.title} disabled={sending} onClick={() => void send(null)}>
              {off.words}
            </Button>
          ) : null}
        </div>
      ) : null}
      {error ? <FormError error={error} /> : null}
    </form>
  )
}
