// The form of the sections of Settings and Account settings (#940). A token's field is emptied
// the moment it is sent, whatever the answer: it is in the request and
// nowhere else. A failure says what is there now and what a second try does.

import { useEffect, useId, useRef, useState, type FormEvent, type ReactNode } from 'react'
import { useAdvanced } from '../../lib/prefs'
import { failureOf, type Failure } from '../../model/settingsFailure'
import { FormError } from '../problems/PromptForm'
import { Button, type ButtonVariant } from '../ui/kit'
import { SettingsCard } from './layout'

export interface SettingField {
  key: string
  label: string
  hint?: string
  /** `secret` and `file` are emptied once sent; the rest stays for a second try. `prose` is lines in plain words. */
  type?: 'text' | 'secret' | 'file' | 'lines' | 'prose' | 'number' | 'decimal' | 'checks'
  /** The choices; with `checks` any number of them, whose values are joined by commas. */
  options?: { value: string; label: string }[]
  optional?: boolean
  placeholder?: string
  /** What stands above the field, such as the rights a token needs. */
  above?: ReactNode
}

export type Values = Record<string, string>

/** The values a `checks` field holds. */
export const checked = (value: string | undefined): string[] => (value ? value.split(',') : [])

const isSecret = (f: SettingField) => f.type === 'secret' || f.type === 'file'

export function SettingForm({
  title,
  about,
  children,
  fields,
  initial = {},
  send,
  sendLabel,
  sendingLabel,
  sendingNote,
  sendVariant = 'primary',
  secretCalled,
  explain,
  blocked = false,
  onDone,
  onCancel,
}: {
  title: string
  about?: ReactNode
  /** Read before the fields, where a line of text isn't enough. */
  children?: ReactNode
  /** The fields for what is chosen so far. */
  fields: (values: Values) => SettingField[]
  initial?: Values
  /** Only the values of the fields on screen, trimmed; an empty one is left out. */
  send: (values: Values) => Promise<void>
  sendLabel: string
  sendingLabel: string
  /** What happens meanwhile, for a write that takes longer than a moment. */
  sendingNote?: string
  sendVariant?: ButtonVariant
  /** What its secret is called where a failure asks for it again: a token, unless said. */
  secretCalled?: 'key'
  /** What a refusal left behind, where the form knows better than failureOf(). */
  explain?: (err: unknown) => Failure
  /** Nothing can be sent now, and the text says why: only Cancel is there. */
  blocked?: boolean
  onDone: () => void
  onCancel: () => void
}) {
  const id = useId()
  const [advanced] = useAdvanced()
  const form = useRef<HTMLFormElement>(null)
  const [values, setValues] = useState<Values>(initial)
  const [sending, setSending] = useState(false)
  const [sent, setSent] = useState(0)
  const [failure, setFailure] = useState<Failure>()
  const shown = fields(values)
  // The form opens under the list: its first field takes the focus, and the page goes to it.
  // One without a field takes it itself, not its button.
  useEffect(() => (form.current?.querySelector<HTMLElement>('input, select, textarea') ?? form.current)?.focus(), [])
  const set = (key: string, value: string) => setValues((v) => ({ ...v, [key]: value }))
  const missing = shown.some((f) => !f.optional && !values[f.key]?.trim())

  async function submit(e: FormEvent) {
    e.preventDefault()
    if (missing || sending || blocked) return
    const out: Values = {}
    for (const f of shown) if (values[f.key]?.trim()) out[f.key] = values[f.key].trim()
    const secrets = shown.filter(isSecret)
    setValues((v) => ({ ...v, ...Object.fromEntries(secrets.map((f) => [f.key, ''])) }))
    setSent((n) => n + 1)
    setSending(true)
    setFailure(undefined)
    try {
      await send(out)
      onDone()
    } catch (err) {
      setFailure(explain ? explain(err) : failureOf(err, secrets.length > 0, false, secretCalled))
      setSending(false)
    }
  }

  return (
    <SettingsCard small title={title} about={about}>
      <form ref={form} className="crew-form" onSubmit={submit} autoComplete="off" tabIndex={-1}>
        {children}
        {shown.map((f) => {
          const at = `${id}-${f.key}`
          const common = {
            id: at,
            disabled: sending,
            placeholder: f.placeholder,
            'aria-describedby': f.hint ? `${at}-hint` : undefined,
            'aria-required': !f.optional,
            spellCheck: false,
          }
          if (f.type === 'checks') {
            const on = checked(values[f.key])
            return (
              <fieldset key={f.key} className="settings-checks" disabled={sending}>
                <legend className="field-label">{f.label}</legend>
                {f.options?.map((o) => (
                  <label key={o.value}>
                    <input
                      type="checkbox"
                      checked={on.includes(o.value)}
                      onChange={(e) =>
                        set(
                          f.key,
                          f.options
                            ?.map((x) => x.value)
                            .filter((x) => (x === o.value ? e.target.checked : on.includes(x)))
                            .join(',') ?? '',
                        )
                      }
                    />
                    <span>{o.label}</span>
                  </label>
                ))}
                {f.hint ? <p className="field-hint">{f.hint}</p> : null}
              </fieldset>
            )
          }
          return (
            <div key={f.key} className="settings-field">
              {f.above}
              <label className="field" htmlFor={at}>
                <span className="field-label">
                  {f.label}
                  {f.optional ? <span className="settings-optional"> (optional)</span> : null}
                </span>
              </label>
              {f.options ? (
                <select
                  {...common}
                  className="input"
                  value={values[f.key] ?? ''}
                  onChange={(e) => set(f.key, e.target.value)}
                >
                  {f.options.map((o) => (
                    <option key={o.value} value={o.value}>
                      {o.label}
                    </option>
                  ))}
                </select>
              ) : f.type === 'lines' || f.type === 'prose' ? (
                <textarea
                  {...common}
                  {...(f.type === 'prose' ? { className: 'input', rows: 6 } : { className: 'input mono' })}
                  value={values[f.key] ?? ''}
                  onChange={(e) => set(f.key, e.target.value)}
                />
              ) : f.type === 'file' ? (
                <input
                  {...common}
                  // A new one after each send: a file field can't be emptied by its value.
                  key={sent}
                  className="input"
                  type="file"
                  accept=".pem"
                  onChange={(e) => {
                    const file = e.target.files?.[0]
                    if (!file) return set(f.key, '')
                    void file.text().then((text) => set(f.key, text))
                  }}
                />
              ) : (
                <input
                  {...common}
                  className="input mono"
                  type={f.type === 'secret' ? 'password' : 'text'}
                  inputMode={f.type === 'number' ? 'numeric' : f.type === 'decimal' ? 'decimal' : undefined}
                  autoComplete={f.type === 'secret' ? 'new-password' : 'off'}
                  autoCapitalize="none"
                  value={values[f.key] ?? ''}
                  onChange={(e) => set(f.key, e.target.value)}
                />
              )}
              {f.hint ? (
                <p className="field-hint" id={`${at}-hint`}>
                  {f.hint}
                </p>
              ) : null}
            </div>
          )
        })}
        <div className="settings-form-actions">
          {blocked ? null : (
            <Button variant={sendVariant} type="submit" disabled={sending || missing}>
              {sending ? sendingLabel : sendLabel}
            </Button>
          )}
          <Button variant="ghost" onClick={onCancel} disabled={sending}>
            Cancel
          </Button>
        </div>
        {sendingNote ? (
          <p className="field-hint" role="status">
            {sending ? sendingNote : ''}
          </p>
        ) : null}
        {failure ? (
          <>
            <FormError error={failure} />
            {advanced && failure.detail ? <p className="field-hint mono settings-detail">{failure.detail}</p> : null}
          </>
        ) : null}
      </form>
    </SettingsCard>
  )
}
