// Model keys (#614, #933; docs/plans/hosted-dedicated.md, decision 8): each key
// of ui.credentials, set or not, when and by whom, and a form that adds or
// replaces one. Write-only: the server sends no value, and the form forgets
// what was typed once it is sent.

import { useContext, useEffect, useId, useRef, useState, type FormEvent } from 'react'
import type { CredentialSecret } from '../../k8s/credentials'
import { canSetKeys } from '../../k8s/session'
import { SessionContext } from '../../lib/hooks'
import { useAdvanced } from '../../lib/prefs'
import { absoluteTime } from '../../model/format'
import { keyHint, keyLabel, keyRows, secretSentence, type KeyRow } from '../../model/modelKeys'
import { SECTION_GUIDES } from '../../model/settings'
import { SignInButton } from '../Account'
import { FormError } from '../problems/PromptForm'
import { writeError, type WriteError } from '../problems/errors'
import { Badge, Button } from '../ui/kit'
import { HowToChange, SettingsCard } from './layout'
import type { ModelKeysState } from './useModelKeys'

export function ModelKeys({ keys }: { keys: ModelKeysState }) {
  const can = canSetKeys(useContext(SessionContext))
  /** The key whose form is open; an empty name asks for it. */
  const [editing, setEditing] = useState<{ secret: string; key: string; set: boolean }>()
  const [done, setDone] = useState<string>()
  const secrets = keys.credentials?.secrets ?? []
  const about =
    'What the agents reach their models with. Nobody can read a key back, you included: you can only replace it.'

  if (can === 'off')
    return (
      <SettingsCard title="Model keys" about={about}>
        <p className="panel-text">This page takes no keys here, so it can’t tell which ones are set.</p>
        <HowToChange guide={SECTION_GUIDES.keys}>Whoever installed thopus sets them.</HowToChange>
      </SettingsCard>
    )
  const edit = (secret: string, row?: KeyRow) => {
    setDone(undefined)
    setEditing({ secret, key: row?.key ?? '', set: Boolean(row?.set) })
  }
  return (
    <>
      <SettingsCard title="Model keys" about={about}>
        {keys.trouble ? (
          <p className="form-error" role="alert">
            Could not read the model keys: {keys.trouble}
          </p>
        ) : null}
        {!keys.credentials && !keys.trouble ? (
          <p className="muted" role="status">
            Loading the model keys…
          </p>
        ) : null}
        {secrets.map((s) => (
          <SecretKeys key={s.name} secret={s} named={secrets.length > 1} onEdit={(row) => edit(s.name, row)} />
        ))}
        {done ? (
          <p className="form-done" role="status">
            {done}
          </p>
        ) : null}
      </SettingsCard>
      {editing && can === 'act' ? (
        <KeyForm
          key={`${editing.secret}/${editing.key}`}
          name={editing.key}
          replaces={editing.set}
          onSet={(key, value) => keys.set(editing.secret, key, value)}
          onDone={(key) => {
            setEditing(undefined)
            setDone(`The ${keyLabel(key)} key is set. The next run uses it, within about a minute.`)
          }}
          onCancel={() => setEditing(undefined)}
        />
      ) : null}
    </>
  )
}

/** One Secret's keys, each with its button. */
export function SecretKeys({
  secret,
  named,
  onEdit,
}: {
  secret: CredentialSecret
  /** Say which Secret it is: there is more than one. */
  named?: boolean
  onEdit: (row?: KeyRow) => void
}) {
  const session = useContext(SessionContext)
  const [advanced] = useAdvanced()
  const can = canSetKeys(session)
  // Only with the built-in account: with OIDC the server makes it (credentials.mjs).
  if (!secret.exists)
    return (
      <p className="form-error" role="alert">
        The place for these keys, <span className="mono">{secret.name}</span>, is missing, so none can be set. Run the
        installer again: it makes it.
      </p>
    )
  return (
    <>
      {named || advanced ? <h3 className="panel-title small-title mono">{secret.name}</h3> : null}
      <table className="op-agents">
        <thead>
          <tr>
            <th scope="col">Key</th>
            <th scope="col">State</th>
            <th scope="col">Set by</th>
            <th scope="col">
              <span className="visually-hidden">Change it</span>
            </th>
          </tr>
        </thead>
        <tbody>
          {keyRows(secret).map((r) => (
            <tr key={r.key}>
              <th scope="row">
                {keyLabel(r.key)}
                {advanced && keyLabel(r.key) !== r.key ? <span className="op-agents-project mono">{r.key}</span> : null}
              </th>
              <td data-label="State">
                {r.set ? (
                  <Badge tone="ok">{r.setAt ? `Set ${absoluteTime(r.setAt)}` : 'Set'}</Badge>
                ) : (
                  <span className="muted">Not set</span>
                )}
              </td>
              <td data-label="Set by">
                {r.setBy ? r.setBy === session?.user?.name ? 'you' : r.setBy : <span className="muted">–</span>}
              </td>
              <td className="settings-table-action">
                {can === 'act' ? (
                  <Button variant="secondary" size="s" onClick={() => onEdit(r)}>
                    {r.set ? 'Replace' : 'Add'}
                    <span className="visually-hidden"> the {keyLabel(r.key)} key</span>
                  </Button>
                ) : null}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      <p className="settings-how">{secretSentence(secret)}</p>
      <div className="settings-form-actions">
        {can === 'act' ? (
          <Button variant="ghost" size="s" onClick={() => onEdit()}>
            Add a key for another model
          </Button>
        ) : can === 'signIn' ? (
          <>
            <SignInButton variant="secondary" size="s" />
            <span className="muted">to add or replace a key.</span>
          </>
        ) : null}
      </div>
    </>
  )
}

function KeyForm({
  name,
  replaces,
  onSet,
  onDone,
  onCancel,
}: {
  name: string
  replaces: boolean
  onSet: (key: string, value: string) => Promise<void>
  onDone: (key: string) => void
  onCancel: () => void
}) {
  const id = useId()
  const form = useRef<HTMLFormElement>(null)
  const [key, setKey] = useState(name)
  const [value, setValue] = useState('')
  const [sending, setSending] = useState(false)
  const [error, setError] = useState<WriteError>()
  // The form opens under the table: the first field takes the focus, and the page goes to it.
  useEffect(() => form.current?.querySelector('input')?.focus(), [])

  async function submit(e: FormEvent) {
    e.preventDefault()
    if (!value.trim() || !key) return
    setSending(true)
    setError(undefined)
    try {
      await onSet(key, value)
      setValue('')
      onDone(key)
    } catch (err) {
      setError(writeError(err))
      setSending(false)
    }
  }

  return (
    <SettingsCard small title={name ? `${replaces ? 'Replace' : 'Add'} the ${keyLabel(name)} key` : 'Add another key'}>
      <form ref={form} className="crew-form" onSubmit={submit} autoComplete="off">
        {name ? null : (
          <>
            <label className="field" htmlFor={`${id}-key`}>
              <span className="field-label">Name of the key</span>
              <span className="field-hint">The name the install gives that model’s key</span>
            </label>
            <input
              id={`${id}-key`}
              className="input mono"
              value={key}
              onChange={(e) => setKey(e.target.value.trim())}
              disabled={sending}
              spellCheck={false}
            />
          </>
        )}
        <label className="field" htmlFor={`${id}-value`}>
          <span className="field-label">New key</span>
          <span className="field-hint">{keyHint(name)}</span>
        </label>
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
        <div className="settings-form-actions">
          <Button variant="primary" type="submit" disabled={sending || !value.trim() || !key}>
            {sending ? 'Setting…' : 'Set key'}
          </Button>
          <Button variant="ghost" onClick={onCancel} disabled={sending}>
            Cancel
          </Button>
          <span className="muted">The next run uses it, within about a minute. Runs on this key cost money.</span>
        </div>
        {error ? <FormError error={error} /> : null}
      </form>
    </SettingsCard>
  )
}
