// Who the UI acts as, in the top bar: the person's name, which opens their
// Account settings, and "Sign in" while nobody is. A write refused with 401
// shows the same link (SignInLink, under SessionContext), and a page puts
// SignInButton where a button would be that takes a person (#933).

import { useContext } from 'react'
import { shortName, signInHref, signInState, type UiSession } from '../k8s/session'
import { hrefFor, SessionContext } from '../lib/hooks'
import { WORDS } from '../model/words'
import { HumanIcon } from './icons'
import { ButtonLink } from './ui/kit'
import type { ButtonLook } from './ui/kitClasses'

/** The page's path, where a sign-in comes back to. */
function here(): string {
  return typeof window === 'undefined' ? '/' : `${window.location.pathname}${window.location.search}`
}

/** Where to sign in: at the provider, or on the built-in account's page (#934); unset where nobody can. */
function signInAt(session: UiSession | undefined): string | undefined {
  if (session?.login) return signInHref(session.login, here())
  if (session?.mode !== 'account') return undefined
  return hrefFor({ area: 'signin', tab: undefined, ns: undefined, kind: undefined, name: undefined, full: undefined })
}

/** The "Sign in" link, when the UI server signs people in; nothing otherwise. */
export function SignInLink() {
  const href = signInAt(useContext(SessionContext))
  if (!href) return null
  return (
    <a className="account-signin" href={href}>
      Sign in
    </a>
  )
}

/** The same as a button, in the place of one that needs a person; nothing where nobody can sign in. */
export function SignInButton({ variant, size }: Pick<ButtonLook, 'variant' | 'size'>) {
  const href = signInAt(useContext(SessionContext))
  if (!href) return null
  return (
    <ButtonLink variant={variant} size={size} href={href}>
      Sign in
    </ButtonLink>
  )
}

/** The top bar's account corner. */
export function Account({ current, signingIn }: { current?: boolean; signingIn?: boolean }) {
  const session = useContext(SessionContext)
  const name = session?.user?.name
  const state = signInState(session)
  return (
    <span className="account">
      {state === 'out' && !signingIn ? <SignInLink /> : null}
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
