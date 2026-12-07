// What the page says about its connection to the cluster: the status pill,
// and a banner for what could not be read.

import { useEffect, useState } from 'react'
import type { Connection, Trouble } from '../k8s/sources'
import { connectionLook, OFFLINE_AFTER_MS } from '../model/connection'
import { WarningIcon } from './icons'
import './bits.css'

export function ConnectionStatus({ connection }: { connection: Connection }) {
  const { phase, lostAt } = connection
  // A clock that turns Reconnecting… into Offline since <time> once the loss
  // has lasted (R-044); nothing ticks while the page is connected.
  const [now, setNow] = useState(() => Date.now())
  useEffect(() => {
    if (lostAt === undefined) return
    const timer = setTimeout(() => setNow(Date.now()), Math.max(0, lostAt + OFFLINE_AFTER_MS - Date.now()))
    return () => clearTimeout(timer)
  }, [lostAt])
  const { tone, label, title } = connectionLook(phase, lostAt, Math.max(now, lostAt ?? 0))
  return (
    <span className={`status status-${tone}`} title={title} role="status">
      <span className="status-dot" aria-hidden="true" />
      {label}
    </span>
  )
}

/** The usual fix for a read that failed, by its HTTP code. */
function troubleHint(p: Trouble): string {
  if (p.code === 403)
    return 'The UI is not allowed to read these. Its ClusterRole (config/ui) needs get, list and watch on them.'
  if (p.code === 404) return 'This kind is not installed in the cluster. Are the thopus CRDs installed?'
  if (p.code === 502 || p.code === 503 || p.code === 504) return 'The UI server cannot reach the Kubernetes API.'
  return 'Retrying automatically.'
}

/** One line per distinct failure, so nine failing watches read as one trouble. */
function distinctTroubles(troubles: Trouble[]): { trouble: Trouble; what: string }[] {
  const distinct = [...new Map(troubles.map((p) => [`${p.code}|${p.message}`, p])).values()]
  return distinct.map((trouble) => ({
    trouble,
    what: [...new Set(troubles.filter((q) => q.message === trouble.message).map((q) => q.what))].join(', '),
  }))
}

function TroubleLine({ trouble, what }: { trouble: Trouble; what: string }) {
  return (
    <p>
      <strong>Could not read {what}.</strong> {troubleHint(trouble)}{' '}
      <span className="muted">
        ({trouble.code ? `${trouble.code}: ` : ''}
        {trouble.message})
      </span>
    </p>
  )
}

/** Explains why something couldn't be read, with a hint at the usual fix. */
export function TroublesBanner({ troubles }: { troubles: Trouble[] }) {
  if (!troubles.length) return null
  return (
    <div className="banner banner-trouble" role="alert">
      <WarningIcon size={16} />
      <div>
        {distinctTroubles(troubles).map((d) => (
          <TroubleLine key={`${d.trouble.code}|${d.trouble.message}`} {...d} />
        ))}
      </div>
    </div>
  )
}

/**
 * What the API server warned about the page's reads, such as a read at a
 * deprecated version (#1618). The reads worked, so it is a status, not an alert.
 */
export function WarningsBanner({ warnings }: { warnings: string[] }) {
  const texts = [...new Set(warnings.filter(Boolean))]
  if (!texts.length) return null
  return (
    <div className="banner banner-warning" role="status">
      <WarningIcon size={16} />
      <div>
        {texts.map((text) => (
          <p key={text}>
            <strong>The API server warns:</strong> {text}
          </p>
        ))}
      </div>
    </div>
  )
}

/** The reads behind one panel that failed, said in the panel, with the usual fix. */
export function ReadTroubles({ troubles }: { troubles: Trouble[] }) {
  if (!troubles.length) return null
  return (
    <div className="read-trouble" role="alert">
      {distinctTroubles(troubles).map((d) => (
        <TroubleLine key={`${d.trouble.code}|${d.trouble.message}`} {...d} />
      ))}
    </div>
  )
}
