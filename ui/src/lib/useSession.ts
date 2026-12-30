import { useCallback, useEffect, useState } from 'react'
import { keepToken, sessionToken } from '../k8s/account'
import { fetchSession, signOut, withoutAnswer, type UiSession } from '../k8s/session'
import { DEMO_SESSION } from './demo'
/**
 * The UI server's session answer (a made-up person in demo mode), asked when the page
 * opens and again on refresh, such as after a write refused with 401; and a
 * sign-out. Without an answer the page shows no account.
 */
export function useSession(demo: boolean): {
  session: UiSession | undefined
  /** The server answered, or failed to: what the page knows of the session is settled. */
  answered: boolean
  onSignOut: () => Promise<void>
  refresh: () => void
} {
  const [session, setSession] = useState<UiSession>()
  const [answered, setAnswered] = useState(false)
  const [asked, setAsked] = useState(0)
  useEffect(() => {
    if (demo) return
    let live = true
    const token = sessionToken()
    const settle = (answer?: UiSession) => {
      if (!live) return
      // A token that no longer counts is of no use, nor is one in another mode. One that
      // can't be checked right now stays, and so does one that is newer than this question.
      if (answer && !answer.user && answer.account?.state !== 'unavailable' && sessionToken() === token)
        keepToken(undefined)
      setSession((last) => answer ?? withoutAnswer(last))
      setAnswered(true)
    }
    fetchSession().then(settle, () => settle())
    return () => {
      live = false
    }
  }, [demo, asked])
  const refresh = useCallback(() => setAsked((n) => n + 1), [])
  // A session of the built-in account has an end: the page then says so by itself.
  const expiresAt = session?.account?.expiresAt
  useEffect(() => {
    if (!expiresAt) return
    const timer = setTimeout(refresh, Math.max(0, Date.parse(expiresAt) - Date.now()) + 1000)
    return () => clearTimeout(timer)
  }, [expiresAt, refresh])
  const onSignOut = useCallback(async () => {
    if (!session?.logout) return
    try {
      await signOut(session.logout)
    } finally {
      // Whatever the server says, this tab holds no session any more.
      if (session.account) keepToken(undefined)
    }
    setSession({ ...session, user: null, ...(session.account ? { account: { state: session.account.state } } : {}) })
  }, [session])
  return { session: demo ? DEMO_SESSION : session, answered: demo || answered, onSignOut, refresh }
}
