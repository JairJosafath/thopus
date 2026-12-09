// The Work area's Crews: who implements and reviews, and what each Crew is doing.

import { AgentName, CrewPhaseBadge, Said, When } from '../bits'
import { WarningIcon } from '../icons'
import { PanelState } from '../PanelState'
import type { Trouble } from '../../k8s/sources'
import { crewDoing, issueList, type CrewSummary } from '../../model/crews'
import type { ObjectHref } from '../Factory'
import { Badge } from '../ui/kit'

export function CrewsPanel({
  crews,
  loaded,
  troubles,
  onSelectTask,
  pageHref,
}: {
  crews: CrewSummary[]
  loaded: boolean
  /** The failed reads of Crews and their Agents. */
  troubles?: Trouble[]
  /** Opens a Task, by namespace/name. */
  onSelectTask: (key: string) => void
  pageHref: ObjectHref
}) {
  return (
    <div className="panel">
      <h2 className="panel-title">Crews</h2>
      <p className="panel-caption">
        A crew picks up its part’s ready issues one at a time, lowest number first, once their dependencies are closed.
        One agent implements, another reviews.
      </p>
      <PanelState
        small
        loaded={loaded}
        troubles={troubles}
        empty={!crews.length}
        loading="Loading the Crews…"
        emptyText="No Crews yet: Tasks are only started by hand."
      >
        <ul className="crews">
          {crews.map((crew) => (
            <CrewCard
              key={crew.key}
              crew={crew}
              onSelectTask={onSelectTask}
              href={pageHref(crew.namespace, 'Crew', crew.name)}
            />
          ))}
        </ul>
      </PanelState>
    </div>
  )
}

function CrewCard({
  crew,
  onSelectTask,
  href,
}: {
  crew: CrewSummary
  onSelectTask: (key: string) => void
  /** The Crew's page. */
  href?: string
}) {
  const tone = crew.notReady ? 'error' : crew.paused ? 'waiting' : undefined
  return (
    <li className={`crew-card${tone ? ` tone-${tone}` : ''}`}>
      <div className="crew-head">
        {href ? (
          <a className="crew-title" href={href}>
            {crew.title}
          </a>
        ) : (
          <span className="crew-title">{crew.title}</span>
        )}
        <CrewPhaseBadge phase={crew.phase} />
        {crew.paused && crew.phase !== 'Paused' ? (
          <Badge tone="waiting" title="A person paused it">
            Paused
          </Badge>
        ) : null}
      </div>
      <div className="crew-sub">
        {crew.namespace} · <span className="mono">{crew.unit}</span>
      </div>
      {crew.notReady ? (
        <p className="crew-note tone-error">
          <WarningIcon size={13} /> <Said text={crew.notReady.message ?? 'It can’t pick up issues.'} />
        </p>
      ) : null}
      {crew.paused ? (
        <p className="crew-note tone-waiting">
          Paused: picks up no new issues
          {crew.active.length > 1
            ? '; the current Tasks run to their end'
            : crew.active.length
              ? '; the current Task runs to its end'
              : ''}
          .
        </p>
      ) : null}
      <dl className="facts crew-facts">
        <dt>Implements</dt>
        <dd>
          <AgentName role={crew.implementer} />
        </dd>
        <dt>Reviews</dt>
        <dd>
          <AgentName role={crew.reviewer} />
        </dd>
        <dt>Now</dt>
        <dd>
          {crew.active.length ? (
            <>
              {crew.active.map((a) => (
                <div key={a.key}>
                  <button
                    type="button"
                    className="link-button crew-active"
                    onClick={() => onSelectTask(a.key)}
                    title={a.name}
                  >
                    {a.headline ?? a.name}
                  </button>
                </div>
              ))}
              {crew.parallel > 1 ? (
                <span className="muted small">
                  {crew.active.length} of {crew.parallel} places busy
                </span>
              ) : null}
            </>
          ) : (
            <span className="muted">{crewDoing(crew)}</span>
          )}
        </dd>
        <dt>Issues</dt>
        <dd>
          <span title={crew.ready.length ? `Ready: ${issueList(crew.ready)}` : undefined}>
            {crew.ready.length} ready
          </span>
          <span className="muted"> · </span>
          <span title={crew.waiting.length ? `Waiting: ${issueList(crew.waiting)}` : undefined}>
            {crew.waiting.length} waiting
          </span>
        </dd>
      </dl>
      <div className="crew-time">
        {crew.lastPolled ? (
          <>
            Read the issues <When at={crew.lastPolled} />
          </>
        ) : (
          'Has not read the issues yet'
        )}
      </div>
    </li>
  )
}
