// What the top bar's connection pill says (the UX review's R-044, #496): Live,
// Connecting…, Reconnecting… for a short loss, and Offline since <time> once
// the connection has been gone a minute, so "Live" is never green while the
// page is stale and a long loss reads as one, in status/error.

import { formatClock } from './format'

export type ConnectionPhase = 'demo' | 'connecting' | 'live' | 'reconnecting'

/** How long a loss reads as Reconnecting… before it reads as Offline. */
export const OFFLINE_AFTER_MS = 60_000

export interface ConnectionLook {
  /** The class after `status-`: the phase, or `offline`. */
  tone: ConnectionPhase | 'offline'
  label: string
  title: string
}

/** The pill for a phase; `lostAt` is when the page lost the cluster, if it has. */
export function connectionLook(phase: ConnectionPhase, lostAt: number | undefined, now: number): ConnectionLook {
  switch (phase) {
    case 'demo':
      return { tone: 'demo', label: 'Demo data', title: 'Built-in example data, not a cluster' }
    case 'live':
      return { tone: 'live', label: 'Live', title: 'Watching the cluster: changes show up as they happen' }
    case 'connecting':
      return { tone: 'connecting', label: 'Connecting…', title: 'Loading the story from the cluster' }
    case 'reconnecting':
      if (lostAt !== undefined && now - lostAt >= OFFLINE_AFTER_MS) {
        const since = formatClock(lostAt, now)
        return {
          tone: 'offline',
          label: `Offline since ${since}`,
          title: `Lost the connection to the cluster at ${since}; what the page shows may be out of date. Retrying.`,
        }
      }
      return { tone: 'reconnecting', label: 'Reconnecting…', title: 'Lost the connection to the cluster; retrying' }
  }
}
