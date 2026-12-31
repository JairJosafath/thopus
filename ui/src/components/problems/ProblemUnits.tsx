// A Problem's Units, grouped by the repository they share (docs/plans/done/ontology.md,
// "The UI"): each repository a panel with its address, each Unit a row with
// its folder, type and phase, the Units it uses and that use it, its
// Connectors, who works on it now and how much of the context names it.
// Each Unit and each Unit it uses links to its page.

import type { Trouble } from '../../k8s/sources'
import type { Condition } from '../../k8s/types'
import { ReadTroubles } from '../Status'
import type { RepositoryGroup, UnitRow } from '../../model/units'
import { PhaseBadge } from '../bits'
import { ExternalLinkIcon } from '../icons'
import { Badge } from '../ui/kit'

/** Whether a Unit's Connectors went into its scaffold, when they didn't. */
function notApplied(applied: Condition | undefined) {
  if (applied?.status !== 'False') return null
  if (applied.reason === 'AddedAfterScaffold') {
    return (
      <Badge tone="waiting" title={applied.message}>
        Added after scaffolding, not applied
      </Badge>
    )
  }
  if (applied.reason === 'WaitingForScaffold') return <Badge tone="progress">Applied at scaffold</Badge>
  return (
    <Badge tone="neutral" title={applied.message}>
      Not applied
    </Badge>
  )
}

function UnitLink({ name, href }: { name: string; href?: string }) {
  return href ? (
    <a className="mono" href={href}>
      {name}
    </a>
  ) : (
    <span className="mono">{name}</span>
  )
}

function UnitItem({
  unit,
  href,
  unitHref,
  onContext,
  sessionsRead,
}: {
  sessionsRead: boolean
  unit: UnitRow
  href?: string
  unitHref: (name: string) => string | undefined
  onContext?: (unit: string) => void
}) {
  return (
    <li className="repo-unit" data-unit={unit.name}>
      <div className="repo-unit-head">
        <span className="repo-unit-path mono" title={unit.path ? `Its folder: ${unit.path}/` : 'The repository’s root'}>
          {unit.path ? `${unit.path}/` : '/'}
        </span>
        {href ? (
          <a className="repo-unit-title" href={href}>
            {unit.title}
          </a>
        ) : (
          <span className="repo-unit-title">{unit.title}</span>
        )}
        {unit.title !== unit.name ? <span className="mono muted small">{unit.name}</span> : null}
        <span className="repo-unit-type">{unit.typeLabel}</span>
        <PhaseBadge phase={unit.phase} />
      </div>
      {unit.description ? <p className="repo-unit-text">{unit.description}</p> : null}
      <dl className="repo-unit-facts">
        {unit.uses.length ? (
          <div className="facts-row">
            <dt>Uses</dt>
            <dd>
              <ul className="repo-unit-uses">
                {unit.uses.map((u) => (
                  <li key={u.unit}>
                    <UnitLink name={u.unit} href={u.inProblem ? unitHref(u.unit) : undefined} />
                    {u.bundles ? <span className="muted small"> · ships inside its releases</span> : null}
                    {u.inProblem ? null : <span className="muted small"> · another app’s</span>}
                  </li>
                ))}
              </ul>
            </dd>
          </div>
        ) : null}
        {unit.usedBy.length ? (
          <div className="facts-row">
            <dt>Used by</dt>
            <dd>
              <ul className="repo-unit-uses">
                {unit.usedBy.map((u) => (
                  <li key={u}>
                    <UnitLink name={u} href={unitHref(u)} />
                  </li>
                ))}
              </ul>
            </dd>
          </div>
        ) : null}
        {unit.connectors.length ? (
          <div className="facts-row">
            <dt>Connects to</dt>
            <dd>
              {unit.connectors.join(', ')} {notApplied(unit.applied)}
            </dd>
          </div>
        ) : null}
        {sessionsRead ? (
          <div className="facts-row">
            <dt>Working now</dt>
            <dd>{unit.working ? `${unit.working} ${unit.working === 1 ? 'session' : 'sessions'}` : 'Nobody'}</dd>
          </div>
        ) : null}
        {unit.inContext ? (
          <div className="facts-row">
            <dt>Context</dt>
            <dd>
              {onContext ? (
                <button type="button" className="link-button" onClick={() => onContext(unit.name)}>
                  {unit.inContext} {unit.inContext === 1 ? 'file names it' : 'files name it'}
                </button>
              ) : (
                `${unit.inContext} ${unit.inContext === 1 ? 'file names it' : 'files name it'}`
              )}
            </dd>
          </div>
        ) : null}
      </dl>
    </li>
  )
}

export function ProblemUnits({
  groups,
  handWritten,
  adopts,
  sessionTroubles = [],
  unitHref,
  onContext,
}: {
  groups: RepositoryGroup[]
  handWritten: boolean
  /** The repository its one part is for, where it was made from one (#994). */
  adopts?: string
  /** Why the Sessions can't be read: said once, and no Unit claims nobody works on it. */
  sessionTroubles?: Trouble[]
  /** A Unit's page. */
  unitHref: (name: string) => string | undefined
  /** Shows a Unit in the Context tab. */
  onContext?: (unit: string) => void
}) {
  if (!groups.length) {
    return (
      <section className="panel" aria-label="Its parts">
        <p className="muted">
          {adopts
            ? 'No part yet: thopus makes one for its repository.'
            : handWritten
              ? 'No parts yet: they are written by hand.'
              : 'No parts yet: its planner makes them.'}
        </p>
      </section>
    )
  }
  const count = groups.reduce((n, g) => n + g.units.length, 0)
  return (
    <div className="repo-groups">
      <p className="view-caption">
        {count} {count === 1 ? 'part' : 'parts'} in {groups.length}{' '}
        {groups.length === 1 ? 'repository' : 'repositories'}. Parts that share a repository share its stack, each in
        its own folder.
      </p>
      <ReadTroubles troubles={sessionTroubles} />
      {groups.map((g) => (
        <section key={g.repository} className="panel repo-group" aria-labelledby={`repo-${g.repository}`}>
          <header className="repo-group-head">
            <h2 className="repo-group-title" id={`repo-${g.repository}`}>
              <span className="repo-group-overline">Repository</span>
              <span className="mono">{g.repository}</span>
            </h2>
            <span className="repo-group-count">
              {g.units.length} {g.units.length === 1 ? 'part' : 'parts'}
            </span>
            {g.url ? (
              <a className="repo-group-link" href={g.url} target="_blank" rel="noreferrer">
                Open in Git <ExternalLinkIcon size={12} />
              </a>
            ) : (
              <span className="muted small">Not created yet</span>
            )}
          </header>
          <ul className="repo-units">
            {g.units.map((u) => (
              <UnitItem
                key={u.name}
                unit={u}
                href={unitHref(u.name)}
                unitHref={unitHref}
                onContext={onContext}
                sessionsRead={!sessionTroubles.length}
              />
            ))}
          </ul>
        </section>
      ))}
    </div>
  )
}
