// The button that opens a form which takes the right to change the project's settings, or what stands in its place
// for who hasn't it (#994): who may, where to sign in, or who does it where nobody signs in.

import type { ReactNode } from 'react'
import type { Project } from '../../k8s/types'
import { SignInButton } from '../Account'
import { Button } from '../ui/kit'
import { HowToChange } from './layout'
import { whoMay, type MayChange as May } from './useSettings'

interface CantProps {
  can: May
  project: Project | undefined
  /** Ends "Sign in to …". */
  to: string
  /** Why it takes more than the right to act. */
  why: string
  /** What who is refused may do. */
  also?: string
  guide: string
}

export function MayChange({
  onOpen,
  children,
  more,
  ...cant
}: CantProps & {
  onOpen: () => void
  /** The button's words. */
  children: ReactNode
  /** More buttons beside it. */
  more?: ReactNode
}) {
  if (cant.can !== 'act') return <CantChange {...cant} />
  return (
    <div className="form-row where-buttons">
      <Button variant="secondary" size="s" onClick={onOpen}>
        {children}
      </Button>
      {more}
    </div>
  )
}

/** What stands in the place of a change that the person may not make; nothing where they may. */
export function CantChange({ can, project, to, why, also, guide }: CantProps) {
  switch (can) {
    case 'signIn':
      return (
        <div className="cant-act">
          <SignInButton variant="primary" size="s" /> <span className="field-hint">to {to}.</span>
        </div>
      )
    case 'refused':
      return (
        <p className="field-hint">
          {why} {whoMay(project)}
          {also ? ` ${also}` : ''}
        </p>
      )
    case 'off':
      return (
        <HowToChange guide={guide}>
          Nobody signs in to this page, so it can’t tell who may change this. Whoever runs thopus does it for you.
        </HowToChange>
      )
    case 'asking':
    case 'act':
      return null
  }
}
