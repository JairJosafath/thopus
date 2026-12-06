// The Story area's list: the namespace's Problems, each with its Units (name,
// display name, type and phase, what it uses and its Connectors), each Unit
// a link to its page. Plain text, no diagram.

import type { Condition } from '../k8s/types'
import type { ProblemGroup, UnitRow } from '../model/units'
import { PhaseBadge } from './bits'
import { WarningIcon } from './icons'

/** Whether a Unit's Connectors went into its scaffold, when they didn't. */
function notApplied(applied: Condition | undefined) {
  if (applied?.status !== 'False') return null
  if (applied.reason === 'AddedAfterScaffold') {
    return (
      <span className="pill pill-warn" title={applied.message}>
        <WarningIcon size={11} /> Added after scaffolding, not applied
      </span>
    )
  }
  if (applied.reason === 'WaitingForScaffold') return <span className="pill pill-waiting">Applied at scaffold</span>
  return (
    <span className="pill pill-muted" title={applied.message}>
      Not applied
    </span>
  )
}

function UnitItem({ unit, href }: { unit: UnitRow; href?: string }) {
  return (
    <li className="unit-row" data-unit={unit.name}>
      <div className="unit-row-head">
        {href ? (
          <a className="unit-row-title" href={href}>
            {unit.title}
          </a>
        ) : (
          <span className="unit-row-title">{unit.title}</span>
        )}
        {unit.title !== unit.name ? <span className="mono muted small">{unit.name}</span> : null}
        <span className="unit-row-type muted small">{unit.typeLabel}</span>
        <PhaseBadge phase={unit.phase} size="sm" />
      </div>
      {unit.description ? <p className="unit-row-text">{unit.description}</p> : null}
      {unit.uses.length || unit.connectors.length ? (
        <dl className="unit-row-facts">
          {unit.uses.length ? (
            <div className="facts-row">
              <dt>Uses</dt>
              <dd>{unit.uses.join(', ')}</dd>
            </div>
          ) : null}
          {unit.connectors.length ? (
            <div className="facts-row">
              <dt>Connectors</dt>
              <dd>
                {unit.connectors.join(', ')} {notApplied(unit.applied)}
              </dd>
            </div>
          ) : null}
        </dl>
      ) : null}
    </li>
  )
}

export function ProblemList({
  groups,
  pageHref,
}: {
  groups: ProblemGroup[]
  /** An object's page, where its kind has one. */
  pageHref?: (kind: string, name: string) => string | undefined
}) {
  return (
    <ul className="problem-groups">
      {groups.map((g) => {
        const href = g.name ? pageHref?.('Problem', g.name) : undefined
        return (
          <li key={g.name ?? ''} className="problem-group" data-problem={g.name}>
            <div className="problem-group-head">
              <h3 className="problem-group-title">{href ? <a href={href}>{g.title}</a> : g.title}</h3>
              {g.name && g.name !== g.title ? <span className="mono muted small">{g.name}</span> : null}
              {g.phase ? (
                <span className={`badge badge-${g.phase.tone} badge-sm`} title={g.phase.explanation}>
                  <span className="badge-dot" aria-hidden="true" />
                  {g.phase.label}
                </span>
              ) : null}
            </div>
            {g.description ? <p className="problem-group-text">{g.description}</p> : null}
            {g.units.length ? (
              <ul className="unit-rows">
                {g.units.map((u) => (
                  <UnitItem key={u.name} unit={u} href={pageHref?.('Unit', u.name)} />
                ))}
              </ul>
            ) : (
              <p className="muted small">
                {g.handWritten ? 'No units yet: they are written by hand.' : 'No units yet: its planner makes them.'}
              </p>
            )}
          </li>
        )
      })}
    </ul>
  )
}
