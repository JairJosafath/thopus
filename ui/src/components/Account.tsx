// Who the UI acts as, in the top bar: the person's name, which opens their
// Account settings, and "Sign in" while nobody is. A write refused with 401
// shows the same link (SignInLink, under SessionContext), and a page puts
// SignInButton where a button would be that takes a person (#933).

import { useContext } from 'react'
import { shortName, signInHref, signInState } from '../k8s/session'
import { hrefFor, SessionContext } from '../lib/hooks'
import { WORDS } from '../model/words'
import { HumanIcon } from './icons'
import { ButtonLink } from './ui/kit'
import type { ButtonLook } from './ui/kitClasses'

/** The page's path, where a sign-in comes back to. */
function here(): string {
  return typeof window === 'undefined' ? '/' : `${window.location.pathname}${window.location.search}`
}

/** The "Sign in" link, when the UI server signs people in; nothing otherwise. */
export function SignInLink() {
  const session = useContext(SessionContext)
  if (!session?.login) return null
  return (
    <a className="account-signin" href={signInHref(session.login, here())}>
      Sign in
    </a>
  )
}

/** The same as a button, in the place of one that needs a person; nothing where nobody can sign in. */
export function SignInButton({ variant, size }: Pick<ButtonLook, 'variant' | 'size'>) {
  const session = useContext(SessionContext)
  if (!session?.login) return null
  return (
    <ButtonLink variant={variant} size={size} href={signInHref(session.login, here())}>
      Sign in
    </ButtonLink>
  )
}

/** The top bar's account corner. */
export function Account({ current }: { current?: boolean }) {
  const session = useContext(SessionContext)
  const name = session?.user?.name
  const state = signInState(session)
  return (
    <span className="account">
      {state === 'out' ? <SignInLink /> : null}
      <ButtonLink
        variant="secondary"
        size="s"
        className="account-button"
        icon={<HumanIcon size={16} />}
        href={hrefFor({
          area: 'account',
          tab: undefined,
          ns: undefined,
          kind: undefined,
          name: undefined,
          full: undefined,
        })}
        title={name ? `${name}: ${WORDS.accountSettings}` : WORDS.accountSettings}
        aria-current={current ? 'page' : undefined}
      >
        <span className="account-name">{name ? shortName(name) : 'Account'}</span>
        <span className="visually-hidden">: {WORDS.accountSettings}</span>
      </ButtonLink>
    </span>
  )
}
