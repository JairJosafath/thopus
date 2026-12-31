// Signing in with the built-in account (ui/account.mjs, #934;
// docs/plans/done/settings-in-the-ui.md, "The first key"): the first time with the
// installer's setup code and a password of the person's own, later with that
// password. What was typed is sent once and kept nowhere.

import { useContext, useEffect, useId, useRef, useState, useSyncExternalStore, type FormEvent } from 'react'
import { AccountError, claimAccount, setupCodeStore, signInWith } from '../k8s/account'
import { signInHref, signInState } from '../k8s/session'
import { hrefFor, RefreshSession, SessionContext, useNow } from '../lib/hooks'
import { passwordHint, passwordProblem } from '../model/account'
import { WarningIcon } from './icons'
import { Button, ButtonLink } from './ui/kit'
import './problems.css'
import './settings/settings.css'

/** A refused try: what the server said, and when it takes another. */
export interface Refusal {
  message: string
  /** 409: the account isn't in the state the page thought. */
  stale: boolean
  until?: number
}

export function refusalOf(err: unknown): Refusal {
  const wait = err instanceof AccountError ? err.waitSeconds : undefined
  return {
    message: err instanceof Error ? err.message : String(err),
    stale: err instanceof AccountError && (err.code === 409 || err.code === 410),
    until: wait ? Date.now() + wait * 1000 : undefined,
  }
}

export function SignIn({ answered, onSignedIn }: { answered: boolean; onSignedIn: (first: boolean) => void }) {
  const session = useContext(SessionContext)
  const refresh = useContext(RefreshSession)
  const [refusal, setRefusal] = useState<Refusal>()
  /** What was sent, until the session's answer says so too. */
  const sent = useRef<'claim' | 'signin'>(undefined)
  const state = signInState(session)
  useEffect(() => {
    if (state !== 'in' || !sent.current) return
    onSignedIn(sent.current === 'claim')
    sent.current = undefined
  }, [state, onSignedIn])

  const send = async (what: 'claim' | 'signin', run: () => Promise<void>) => {
    setRefusal(undefined)
    try {
      await run()
      sent.current = what
      setupCodeStore.forget()
      refresh()
      return true
    } catch (err) {
      const no = refusalOf(err)
      setRefusal(no)
      // The other form may be the right one now.
      if (no.stale) refresh()
      return false
    }
  }

  const account = session?.account?.state
  if (!session && answered)
    return (
      <Card title="thopus did not answer">
        <p className="signin-about">Nobody can sign in until it does.</p>
        <div className="settings-form-actions">
          <Button variant="primary" onClick={refresh}>
            Try again
          </Button>
        </div>
      </Card>
    )
  if (!session)
    return (
      <Card title="Sign in">
        <p className="signin-about" role="status">
          Asking thopus who you are…
        </p>
      </Card>
    )
  if (state === 'in')
    return (
      <Card title="You are signed in">
        <p className="signin-about">What you change here is made as you.</p>
        <div className="settings-form-actions">
          <ButtonLink variant="secondary" href={hrefFor({ area: 'account', tab: undefined })}>
            Account settings
          </ButtonLink>
        </div>
      </Card>
    )
  if (state === 'none' || !account)
    return (
      <Card title="Sign in">
        {session.login ? (
          <div className="settings-form-actions">
            <ButtonLink variant="primary" href={signInHref(session.login, '/')}>
              Sign in
            </ButtonLink>
          </div>
        ) : (
          <p className="signin-about">This thopus signs nobody in.</p>
        )}
      </Card>
    )
  if (account === 'unavailable')
    return (
      <Card title="Nobody can sign in right now">
        <p className="signin-about">
          thopus can’t read its account, so it lets nobody in and changes nothing. You can still read every page.
        </p>
        <div className="settings-form-actions">
          <Button variant="primary" onClick={refresh}>
            Try again
          </Button>
        </div>
        <p className="signin-help">
          If it stays so, run the installer again with <span className="mono">--new-code</span>.
        </p>
      </Card>
    )
  if (account === 'missing')
    return (
      <Card title="The account is not set up">
        <p className="signin-about">
          The place where thopus keeps its account is missing, so it lets nobody in and changes nothing. You can still
          read every page.
        </p>
        <p className="signin-help">Run the installer again: it makes the place. Then open the link it prints.</p>
        <div className="settings-form-actions">
          <Button variant="secondary" onClick={refresh}>
            Try again
          </Button>
        </div>
      </Card>
    )
  if (account === 'expired')
    return (
      <Card title="The setup code is too old">
        <p className="signin-about">
          Nobody has signed in here yet, and the code from the installer works for a day only.
        </p>
        <p className="signin-help">
          Run the installer again with <span className="mono">--new-code</span>, and open the link it prints. Nothing
          else changes.
        </p>
      </Card>
    )
  if (account === 'unclaimed') return <Claim refusal={refusal} send={send} />
  return <Password refusal={refusal} send={send} />
}

type Send = (what: 'claim' | 'signin', run: () => Promise<void>) => Promise<boolean>

function Claim({ refusal, send }: { refusal?: Refusal; send: Send }) {
  const id = useId()
  const fromLink = useSyncExternalStore(setupCodeStore.subscribe, setupCodeStore.get, setupCodeStore.get)
  const [typed, setTyped] = useState<string>()
  const [password, setPassword] = useState('')
  const [again, setAgain] = useState('')
  const [trouble, setTrouble] = useState<string>()
  const [sending, setSending] = useState(false)
  const code = typed ?? fromLink

  async function submit(e: FormEvent) {
    e.preventDefault()
    const problem = !code.trim() ? 'Enter the setup code first.' : passwordProblem(password, again)
    setTrouble(problem)
    if (problem || sending) return
    setSending(true)
    await send('claim', () => claimAccount(code.trim(), password))
    setSending(false)
  }

  return (
    <Card title="Make this thopus yours">
      <p className="signin-about">
        Nobody has signed in here yet. The setup code shows that you are the one who installed it. It works once.
      </p>
      <form className="signin-form" onSubmit={submit}>
        <Field
          id={`${id}-code`}
          label="Setup code"
          hint="From the link that the installer printed"
          value={code}
          onChange={setTyped}
          autoComplete="off"
          autoFocus={!code}
          disabled={sending}
        />
        <NewPassword
          id={id}
          password={password}
          again={again}
          onPassword={setPassword}
          onAgain={setAgain}
          autoFocus={Boolean(code)}
          disabled={sending}
        />
        <Submit
          label="Set the password and sign in"
          busy="Setting the password…"
          sending={sending}
          trouble={trouble}
          refusal={trouble ? undefined : refusal}
        />
      </form>
      <p className="signin-help">
        No code, or it was used already by someone else? Run the installer again with{' '}
        <span className="mono">--new-code</span>. It ends every sign-in and asks for a new password. Nothing else
        changes.
      </p>
    </Card>
  )
}

function Password({ refusal, send }: { refusal?: Refusal; send: Send }) {
  const id = useId()
  const [password, setPassword] = useState('')
  const [sending, setSending] = useState(false)

  async function submit(e: FormEvent) {
    e.preventDefault()
    if (!password || sending) return
    setSending(true)
    if (!(await send('signin', () => signInWith(password)))) setPassword('')
    setSending(false)
  }

  return (
    <Card title="Sign in">
      <p className="signin-about">Everyone who opens this address can read it. To change something, sign in.</p>
      <form className="signin-form" onSubmit={submit}>
        <UserName />
        <Field
          id={`${id}-password`}
          label="Password"
          value={password}
          onChange={setPassword}
          autoComplete="current-password"
          autoFocus
          disabled={sending}
        />
        <Submit label="Sign in" busy="Signing in…" sending={sending} refusal={refusal} />
      </form>
      <p className="signin-help">
        Lost the password? Run the installer again with <span className="mono">--new-code</span>. It ends every sign-in
        and asks for a new password. Nothing else changes.
      </p>
    </Card>
  )
}

function Card({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <section className="panel signin-card">
      <h1 className="signin-title">{title}</h1>
      {children}
    </section>
  )
}

/** The account's one name, for the browser's password manager. */
function UserName() {
  return <input type="text" name="username" autoComplete="username" value="owner" readOnly hidden />
}

/** A new password, twice. */
export function NewPassword({
  id,
  password,
  again,
  onPassword,
  onAgain,
  autoFocus,
  disabled,
}: {
  id: string
  password: string
  again: string
  onPassword: (value: string) => void
  onAgain: (value: string) => void
  autoFocus?: boolean
  disabled?: boolean
}) {
  return (
    <>
      <UserName />
      <Field
        id={`${id}-new`}
        label="Choose a password"
        hint={passwordHint}
        value={password}
        onChange={onPassword}
        autoComplete="new-password"
        autoFocus={autoFocus}
        disabled={disabled}
      />
      <Field
        id={`${id}-again`}
        label="The same password again"
        value={again}
        onChange={onAgain}
        autoComplete="new-password"
        disabled={disabled}
      />
    </>
  )
}

/** One secret field: what is in it never shows. */
export function Field({
  id,
  label,
  hint,
  value,
  onChange,
  autoComplete,
  autoFocus,
  disabled,
}: {
  id: string
  label: string
  hint?: string
  value: string
  onChange: (value: string) => void
  autoComplete: string
  autoFocus?: boolean
  disabled?: boolean
}) {
  const input = useRef<HTMLInputElement>(null)
  // Once, as the form opens.
  const focus = useRef(autoFocus)
  useEffect(() => {
    if (focus.current) input.current?.focus()
  }, [])
  return (
    <div>
      <label className="field" htmlFor={id}>
        <span className="field-label">{label}</span>
        {hint ? <span className="field-hint">{hint}</span> : null}
      </label>
      <input
        ref={input}
        id={id}
        className="input"
        type="password"
        autoComplete={autoComplete}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        disabled={disabled}
        spellCheck={false}
      />
    </div>
  )
}

/** The form's button, shut while the server takes no more tries, and why the last one failed. */
export function Submit({
  label,
  busy,
  sending,
  trouble,
  refusal,
  children,
}: {
  label: string
  busy: string
  sending: boolean
  trouble?: string
  refusal?: Refusal
  children?: React.ReactNode
}) {
  const now = useNow()
  const left = refusal?.until ? Math.ceil((refusal.until - now) / 1000) : 0
  const message =
    trouble ?? (refusal?.until ? 'Too many tries. This keeps someone from guessing the password.' : refusal?.message)
  return (
    <>
      {message ? (
        <p className="form-error" role="alert">
          <WarningIcon size={14} />
          <span>{message}</span>
        </p>
      ) : null}
      <div className="settings-form-actions">
        <Button variant="primary" type="submit" disabled={sending || left > 0}>
          {sending ? busy : left > 0 ? `Try again in ${left} s` : label}
        </Button>
        {children}
      </div>
    </>
  )
}
