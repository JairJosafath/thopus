import { versionSkew, versionSummary, type Versions } from '../model/versions'
import { WarningIcon } from './icons'

const UNKNOWN = 'unknown'

/**
 * The version line: the UI's, the operator's, the chart's and the CRD API's
 * versions, and a warning when the UI and the operator differ. `compact` is
 * the sidebar foot's, as Figma draws it: a dot and the short line
 * ("1.4.0 · in sync"), the whole line kept for screen readers and its tooltip.
 */
export function VersionLine({
  versions,
  compact,
  advanced = true,
}: {
  versions: Versions
  compact?: boolean
  /** The API group and version are Kubernetes words: only Advanced mode shows them (#572, D1). */
  advanced?: boolean
}) {
  const skew = versionSkew(versions)
  const full = `UI ${versions.ui} · operator ${versions.operator ?? UNKNOWN} · chart ${versions.chart ?? UNKNOWN}${advanced ? ` · API ${versions.api}` : ''}`
  const summary = versionSummary(versions)
  return (
    <div className={compact ? 'versions versions-compact' : 'versions'}>
      {compact ? (
        <p className={`versions-line tone-${summary.tone}`} title={full}>
          <span className="tone-dot" aria-hidden="true" />
          <span className="versions-short" aria-hidden="true">
            {summary.text}
          </span>
          <span className="visually-hidden">{full}</span>
        </p>
      ) : (
        <p className="versions-line">{full}</p>
      )}
      {skew && (
        <p className="versions-skew" role="alert">
          <WarningIcon />
          {skew}
        </p>
      )}
    </div>
  )
}
