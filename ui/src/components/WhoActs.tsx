// What stands in the place of an action the page can't take now (#935), so no
// step is a dead end: "Sign in" where people sign in and nobody is, else a link
// to who may change things here. And the one sentence over every kubectl line,
// which only Advanced shows.

import type { ReactNode } from 'react'
import { settingsHref } from './objects/links'
import { SignInButton } from './Account'
import { ButtonLink } from './ui/kit'
import './whoActs.css'

/** `can` is what canWrite said; `what` ends "Sign in to …" and "This page can’t …". */
export function CantAct({ can, what }: { can: 'signIn' | 'off'; what: string }) {
  if (can === 'signIn')
    return (
      <div className="cant-act">
        <SignInButton variant="primary" size="s" /> <span className="field-hint">to {what}.</span>
      </div>
    )
  return (
    <p className="cant-act field-hint">
      This page can’t {what}: changes are turned off here. <WhoMay />
    </p>
  )
}

/** The way from a setup fault to what is missing. */
export function SetUpLink() {
  return (
    <p>
      <ButtonLink variant="secondary" size="s" href={settingsHref('setup')}>
        Open Set up
      </ButtonLink>
    </p>
  )
}

/** The link to who may change things here. */
export function WhoMay() {
  return <a href={settingsHref('access')}>See who may change things</a>
}

/** A kubectl line or more, under whose risk it is. Only for Advanced mode. */
export function OwnRisk({ children }: { children: ReactNode }) {
  return (
    <div className="own-risk">
      <p className="own-risk-note">For people who know Kubernetes, at your own risk.</p>
      {children}
    </div>
  )
}
