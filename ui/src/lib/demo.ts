// Demo mode's sources, loaded only when the page asks for demo mode.

import { useEffect, useState } from 'react'
import type { UiSession } from '../k8s/session'
import type { Trouble } from '../k8s/sources'

export type DemoModule = typeof import('../demo/demoSource')

/**
 * Who the demo shows signed in: a made-up person, so Settings and the account
 * have something to show. Actions stay off, so no page offers a change the
 * demo can't make; what Settings changes stays in the page's memory.
 */
export const DEMO_SESSION: UiSession = {
  actions: false,
  mode: 'oidc',
  user: { name: 'ada@example.com', groups: [] },
  credentials: ['claude-credentials'],
  settings: true,
  alertsURL: 'https://alerts.example.com',
}

/** How long demo mode waits before it tries to load its chunk again. */
const DEMO_RETRY_MS = 5000

/**
 * Demo mode's sources, loaded only in demo mode: the fixture is a chunk of its
 * own, so a page on a cluster never downloads it. The module is undefined
 * until it arrives; a chunk that fails to load is a trouble, tried again.
 */
export function useDemo(demo: boolean): { module?: DemoModule; trouble?: Trouble } {
  const [module, setModule] = useState<DemoModule>()
  const [trouble, setTrouble] = useState<Trouble>()
  const [attempt, setAttempt] = useState(0)
  useEffect(() => {
    if (!demo || module) return
    let retry: ReturnType<typeof setTimeout> | undefined
    import('../demo/demoSource').then(
      (m) => {
        setTrouble(undefined)
        setModule(m)
      },
      (err: unknown) => {
        setTrouble({ what: 'the demo data', message: err instanceof Error ? err.message : String(err) })
        retry = setTimeout(() => setAttempt((n) => n + 1), DEMO_RETRY_MS)
      },
    )
    return () => clearTimeout(retry)
  }, [demo, module, attempt])
  return demo ? { module, trouble } : {}
}
