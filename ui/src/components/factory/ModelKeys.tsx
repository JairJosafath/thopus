// The Model keys tab of Agents & models (#614; docs/plans/hosted-dedicated.md,
// decision 8): each Secret of ui.credentials with its keys, set or not and
// when, and a form that sets one. Write-only: the server sends no value, and
// the form forgets what was typed once it is sent.

import { useCallback, useContext, useEffect, useId, useState, type FormEvent } from 'react'
import { fetchCredentials, setCredential, type CredentialSecret, type Credentials } from '../../k8s/credentials'
import { canWrite } from '../../k8s/session'
import { SessionContext } from '../../lib/hooks'
import { absoluteTime } from '../../model/format'
import { CLAUDE_KEYS, keyRows, secretSentence } from '../../model/modelKeys'
import { SignInLink } from '../Account'
import { FormError } from '../problems/PromptForm'
import { writeError, type WriteError } from '../problems/errors'
import { Button } from '../ui/kit'

/** One Secret's keys and the form that sets one. */
export function SecretKeys({ secret, onSet }: { secret: CredentialSecret; onSet: (secret: CredentialSecret) => void }) {
  const id = useId()
  const can = canWrite(useContext(SessionContext), 'setting')
  const [key, setKey] = useState<string>(CLAUDE_KEYS[0])
  const [value, setValue] = useState('')
  const [sending, setSending] = useState(false)
  const [error, setError] = useState<WriteError>()
  const [done, setDone] = useState<string>()
  const rows = keyRows(secret)

  async function submit(e: FormEvent) {
    e.preventDefault()
    if (!value.trim() || !key) return
    setSending(true)
    setError(undefined)
    setDone(undefined)
    try {
      const now = await setCredential(secret.name, key, value)
      setValue('')
      setDone(`${key} set`)
      onSet(now)
    } catch (err) {
      setError(writeError(err))
    } finally {
      setSending(false)
    }
  }

  return (
    <section className="panel" aria-labelledby={`${id}-title`}>
      <h3 className="panel-title" id={`${id}-title`}>
        Secret <span className="mono">{secret.name}</span>
      </h3>
      <p className="panel-caption">{secretSentence(secret)}</p>
      <table className="op-agents">
        <thead>
          <tr>
            <th scope="col">Key</th>
            <th scope="col">Set</th>
            <th scope="col">By</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((r) => (
            <tr key={r.key}>
              <th scope="row" className="mono">
                {r.key}
              </th>
              <td data-label="Set">
                {r.set ? r.setAt ? absoluteTime(r.setAt) : 'Set' : <span className="muted">Not set</span>}
              </td>
              <td data-label="By">{r.setBy ?? <span className="muted">–</span>}</td>
            </tr>
          ))}
        </tbody>
      </table>
      {can === 'signIn' ? (
        <p className="panel-caption">
          <SignInLink /> to set a key.
        </p>
      ) : can === 'act' ? (
        <form className="crew-form" onSubmit={submit} autoComplete="off">
          <label className="field" htmlFor={`${id}-key`}>
            <span className="field-label">Key</span>
            <span className="field-hint">CLAUDE_CODE_OAUTH_TOKEN from claude setup-token, or ANTHROPIC_API_KEY.</span>
          </label>
          <div className="form-row">
            <input
              id={`${id}-key`}
              className="input mono"
              list={`${id}-keys`}
              value={key}
              onChange={(e) => setKey(e.target.value.trim())}
              disabled={sending}
              spellCheck={false}
            />
            <datalist id={`${id}-keys`}>
              {rows.map((r) => (
                <option key={r.key} value={r.key} />
              ))}
            </datalist>
          </div>
          <label className="field" htmlFor={`${id}-value`}>
            <span className="field-label">New value</span>
            <span className="field-hint">Replaces the key. Nobody can read it back here.</span>
          </label>
          <div className="form-row">
            <input
              id={`${id}-value`}
              className="input mono"
              type="password"
              autoComplete="new-password"
              value={value}
              onChange={(e) => setValue(e.target.value)}
              disabled={sending}
              spellCheck={false}
            />
            <Button variant="secondary" type="submit" disabled={sending || !value.trim() || !key}>
              {sending ? 'Setting…' : 'Set key'}
            </Button>
            {done ? (
              <span className="form-done" role="status">
                {done}
              </span>
            ) : null}
          </div>
          {error ? <FormError error={error} /> : null}
        </form>
      ) : null}
    </section>
  )
}

/** The tab: every Secret of ui.credentials, read once when it opens and after each write. */
export function ModelKeysPanel({ load = fetchCredentials }: { load?: () => Promise<Credentials> }) {
  const [credentials, setCredentials] = useState<Credentials>()
  const [trouble, setTrouble] = useState<string>()
  const refresh = useCallback(() => {
    load().then(
      (c) => {
        setCredentials(c)
        setTrouble(undefined)
      },
      (err: unknown) => setTrouble(err instanceof Error ? err.message : String(err)),
    )
  }, [load])
  useEffect(refresh, [refresh])

  const replace = (secret: CredentialSecret) =>
    setCredentials((c) => c && { ...c, secrets: c.secrets.map((s) => (s.name === secret.name ? secret : s)) })

  return (
    <section className="panel" aria-labelledby="op-keys">
      <h2 className="panel-title" id="op-keys">
        Model keys
      </h2>
      <p className="panel-caption">
        The keys the agents reach their models with, kept in Secrets{' '}
        {credentials ? (
          <>
            in namespace <span className="mono">{credentials.namespace}</span>
          </>
        ) : null}
        . Set one here as yourself; nobody can read one back through this page.
      </p>
      {trouble ? (
        <p className="form-error" role="alert">
          Could not read the model keys: {trouble}
        </p>
      ) : null}
      {!credentials && !trouble ? <p className="muted">Loading the model keys…</p> : null}
      {credentials?.secrets.map((s) => (
        <SecretKeys key={s.name} secret={s} onSet={replace} />
      ))}
    </section>
  )
}
