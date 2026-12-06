// The Story area's side panel: who is working right now. It folds,
// remembered in this browser, so the list of Problems takes the width
// (docs/plans/done/ui-shell.md, step 2).

import type { ReactNode } from 'react'
import type { Trouble } from '../k8s/sources'
import type { ActiveCrewTask } from '../model/crews'
import type { UnitCard } from '../model/units'
import { AgentName, PhaseBadge, SessionRow } from './bits'
import { AgentIcon, PanelRightIcon } from './icons'
import { PanelState } from './PanelState'
import './panels.css'

/** The Story's list and, beside it, its side panel, which folds away. */
export function StoryWorkspace({ open, stage, side }: { open: boolean; stage: ReactNode; side: ReactNode }) {
  return (
    <div className={`workspace story-workspace${open ? '' : ' panel-folded'}`}>
      {stage}
      <aside className="side" id="story-panel" aria-label="Who’s working" hidden={!open}>
        {side}
      </aside>
    </div>
  )
}

/** Shows or folds the Story's side panel. */
export function PanelToggle({ open, onToggle }: { open: boolean; onToggle: (open: boolean) => void }) {
  return (
    <button
      type="button"
      className="button button-secondary button-small panel-toggle"
      aria-expanded={open}
      aria-controls="story-panel"
      onClick={() => onToggle(!open)}
    >
      <PanelRightIcon size={15} />
      {open ? 'Hide the panel' : 'Show the panel'}
    </button>
  )
}

/** Who is working on what right now, grouped by unit. */
export function SessionsPanel({
  units,
  tasks,
  scope,
  loaded = true,
  troubles,
}: {
  units: UnitCard[]
  tasks: ActiveCrewTask[]
  scope: string
  /** The Sessions, Crews and Tasks have loaded; unset where the caller waits for them. */
  loaded?: boolean
  /** The failed reads of Sessions, Crews, Tasks and Agents. */
  troubles?: Trouble[]
}) {
  const withSessions = units.filter((c) => c.sessions.length)
  const all = withSessions.flatMap((c) => c.sessions)
  const active = all.filter((s) => s.status?.phase === 'Active').length
  const stale = all.filter((s) => s.status?.phase === 'Stale').length
  return (
    <section className="panel" aria-label="Who is working right now">
      <h2 className="panel-title small-title">Who&apos;s working right now</h2>
      <p className="panel-caption">
        People and AI agents working in a devcontainer on {scope}, each a Session that checks in while it works; the
        factory marks one stale when it stops checking in. Crews&apos; Tasks that run now are listed too.
      </p>
      <PanelState
        small
        loaded={loaded}
        troubles={troubles}
        loading="Loading who is working…"
        empty={!all.length && !tasks.length}
      >
        {tasks.length ? (
          <div className="session-group">
            <div className="session-group-head">
              <span className="session-group-title">Crew Tasks</span>
            </div>
            <ul className="sessions">
              {tasks.map((t) => (
                <li key={t.key} className="session session-compact">
                  <span className="session-avatar session-avatar-agent">
                    <AgentIcon size={14} title="Agent" />
                  </span>
                  <span className="session-body">
                    <span className="session-summary">
                      {t.issue ? `#${t.issue}` : t.name}
                      {t.issueTitle ? ` ${t.issueTitle}` : ''}
                    </span>
                    <span className="session-meta">
                      <AgentName role={t.agent} />
                      {t.phase ? (
                        <>
                          <span className="sep">·</span>
                          {t.phase}
                        </>
                      ) : null}
                    </span>
                  </span>
                </li>
              ))}
            </ul>
          </div>
        ) : null}
        {all.length ? (
          <>
            <p className="counts">
              <span className="count-active">{active} active</span>
              {stale ? <span className="count-stale">{stale} stale</span> : null}
            </p>
            {withSessions.map((c) => (
              <div key={c.name} className="session-group">
                <div className="session-group-head">
                  <span className="session-group-title">{c.title}</span>
                  <PhaseBadge phase={c.phase} size="sm" />
                </div>
                <ul className="sessions">
                  {c.sessions.map((s) => (
                    <SessionRow key={s.metadata.name} session={s} compact />
                  ))}
                </ul>
              </div>
            ))}
          </>
        ) : (
          !tasks.length && (
            <p className="muted small">
              Nobody is working right now. When someone opens a devcontainer, they show up here.
            </p>
          )
        )}
      </PanelState>
    </section>
  )
}
