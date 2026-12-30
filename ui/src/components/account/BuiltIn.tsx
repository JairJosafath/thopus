// The built-in account's rows of Profile & sign-in (#934): its password, this
// sign-in, and every other one.

import { useContext, useId, useState, type FormEvent, type ReactNode } from 'react'
import { changePassword, signOutEverywhere } from '../../k8s/account'
import type { UiSession } from '../../k8s/session'
import { RefreshSession, useNow } from '../../lib/hooks'
import { nearTime, passwordProblem } from '../../model/account'
import { SettingRow } from '../settings/layout'
import { Field, NewPassword, refusalOf, Submit, type Refusal } from '../SignIn'
import { Button } from '../ui/kit'

export function BuiltInRows({ session, signOut }: { session: UiSession; signOut?: ReactNode }) {
  const now = useNow()
  const refresh = useContext(RefreshSession)
  const [open, setOpen] = useState(false)
  const [changed, setChanged] = useState(false)
  const [ending, setEnding] = useState(false)
  const [trouble, setTrouble] = useState<string>()

  async function endAll() {
    setEnding(true)
    setTrouble(undefined)
    try {
      await signOutEverywhere()
      refresh()
    } catch (err) {
      setTrouble(`Sign-out failed: ${err instanceof Error ? err.message : String(err)}`)
      setEnding(false)
    }
  }

  const { passwordSetAt, expiresAt } = session.account ?? {}
  return (
    <>
      <SettingRow
        label="Password"
        action={
          <Button
            variant="secondary"
            size="s"
            aria-expanded={open}
            onClick={() => {
              setOpen(!open)
              setChanged(false)
            }}
          >
            {open ? 'Close' : 'Change password'}
          </Button>
        }
        below={
          open ? (
            <PasswordForm
              onDone={() => {
                setOpen(false)
                setChanged(true)
                refresh()
              }}
            />
          ) : undefined
        }
      >
        {changed ? (
          <span role="status">Changed. Every other sign-in has ended.</span>
        ) : passwordSetAt ? (
          `Set ${nearTime(passwordSetAt, now)}`
        ) : (
          'Set'
        )}
      </SettingRow>
      <SettingRow label="This sign-in" action={signOut}>
        {expiresAt ? `Ends ${nearTime(expiresAt, now)}, or when you close the tab` : 'Ends when you close the tab'}
      </SettingRow>
      <SettingRow
        label="Other places"
        action={
          <Button variant="secondary" size="s" onClick={endAll} disabled={ending}>
            {ending ? 'Signing out…' : 'Sign out everywhere'}
          </Button>
        }
        below={
          trouble ? (
            <p className="form-error" role="alert">
              {trouble}
            </p>
          ) : undefined
        }
      >
        Ends every sign-in, this one too
      </SettingRow>
    </>
  )
}

function PasswordForm({ onDone }: { onDone: () => void }) {
  const id = useId()
  const [current, setCurrent] = useState('')
  const [password, setPassword] = useState('')
  const [again, setAgain] = useState('')
  const [sending, setSending] = useState(false)
  const [trouble, setTrouble] = useState<string>()
  const [refusal, setRefusal] = useState<Refusal>()

  async function submit(e: FormEvent) {
    e.preventDefault()
    const problem = current ? passwordProblem(password, again) : 'Enter the password you have now first.'
    setTrouble(problem)
    setRefusal(undefined)
    if (problem || sending) return
    setSending(true)
    try {
      await changePassword(current, password)
      onDone()
    } catch (err) {
      setRefusal(refusalOf(err))
      setSending(false)
    }
  }

  return (
    <form className="signin-form setting-row-form" onSubmit={submit}>
      <Field
        id={`${id}-current`}
        label="The password you have now"
        value={current}
        onChange={setCurrent}
        autoComplete="current-password"
        autoFocus
        disabled={sending}
      />
      <NewPassword
        id={id}
        password={password}
        again={again}
        onPassword={setPassword}
        onAgain={setAgain}
        disabled={sending}
      />
      <Submit label="Change password" busy="Changing…" sending={sending} trouble={trouble} refusal={refusal}>
        <span className="muted">Every other sign-in ends.</span>
      </Submit>
    </form>
  )
}
