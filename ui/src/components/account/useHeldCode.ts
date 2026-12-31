// The one-time code of a person's own AI, on the page that made it (#962): in this memory and nowhere else.

import { useCallback, useContext, useEffect, useState } from 'react'
import { SessionContext } from '../../lib/hooks'
import type { MadeCode } from '../../model/connect'

/** The code this page made, for one AI. */
export interface HeldCode extends MadeCode {
  namespace: string
  name: string
  /** Who made it: another person who signs in here doesn't get it. */
  user?: string
}

/** The one code the page holds, forgotten once the page is left, also by a browser that keeps it to go back to. */
export function useHeldCode(): [HeldCode | undefined, (code: HeldCode | undefined) => void] {
  const user = useContext(SessionContext)?.user?.name
  const [code, setCode] = useState<HeldCode>()
  if (code && code.user !== user) setCode(undefined)
  const hold = useCallback((next: HeldCode | undefined) => setCode(next && { ...next, user }), [user])
  useEffect(() => {
    const forget = () => setCode(undefined)
    window.addEventListener('pagehide', forget)
    return () => window.removeEventListener('pagehide', forget)
  }, [])
  return [code?.user === user ? code : undefined, hold]
}
