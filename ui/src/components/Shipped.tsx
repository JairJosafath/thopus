// The idea owner's Shipped (docs/plans/done/ui-v2-roles.md, step 7, #573; Figma
// page "UX v2 · Intent first", section 07, frame Shipped): what of each app is
// live, newest first, and what changed, in words (model/shipped.ts). Each live
// version says where it runs and how it is doing there, with its address
// (Open the app, or See the release where the address is a release's page);
// each app offers Ask for a change, its page's prompt field. Nothing here is
// done in place, so the screen has no primary action of its own.
//
// LiveNow is the same story told short for an app's page (AppPage's shipped
// slot): sentences only, so its first tab keeps six controls at most; an app
// that goes nowhere has a link to where that is chosen (#994).

import { useMemo } from 'react'
import type { Trouble } from '../k8s/sources'
import type { Problem } from '../k8s/types'
import { liveLine, shippedApps, type LivePlace, type LiveRelease, type ShippedInput } from '../model/shipped'
import { unitsOf } from '../model/units'
import { KIND_WORDS, WORDS } from '../model/words'
import { When } from './bits'
import { ExternalLinkIcon } from './icons'
import { pageHref } from './objects/links'
import { PanelState } from './PanelState'
import { Badge } from './ui/kit'
import './apps.css'

const APP = KIND_WORDS.Problem

/** The words Shipped uses. */
const SHIPPED = {
  caption: `What of each of your ${APP.many} is live, newest first, and what changed in it.`,
  ask: 'Ask for a change',
  changed: 'What changed',
  asked: 'Asked for',
  merged: 'The newest changes in it',
  none: 'Which changes it holds isn’t kept here',
}

export function Shipped({
  problems,
  pageHref,
  loaded = true,
  troubles,
  ...input
}: ShippedInput & {
  problems: Problem[]
  /** Each app's page, whose prompt field asks for a change. */
  pageHref: (name: string) => string
  loaded?: boolean
  troubles?: Trouble[]
}) {
  const { units, crews, tasks, deployTargets } = input
  const apps = useMemo(
    () => shippedApps(problems, { units, crews, tasks, deployTargets }),
    [problems, units, crews, tasks, deployTargets],
  )
  const live = apps.filter((a) => a.releases.length)
  const notYet = apps.filter((a) => !a.releases.length)
  return (
    <section className="shell-page shipped" aria-labelledby="shipped-title">
      <header className="area-head">
        <div>
          <h1 className="area-title" id="shipped-title">
            {WORDS.shipped}
          </h1>
          <p className="area-caption">{SHIPPED.caption}</p>
        </div>
      </header>
      <PanelState loaded={loaded} troubles={troubles} loading={`Loading what is live…`}>
        {live.length ? (
          <ul className="shipped-apps">
            {live.map((a) => (
              <li key={a.problem.metadata.uid ?? a.problem.metadata.name}>
                <section className="panel shipped-app" aria-label={`${a.title}: what is live`}>
                  <header className="shipped-app-head">
                    <h2 className="problem-panel-title">
                      <a href={pageHref(a.problem.metadata.name)}>{a.title}</a>
                    </h2>
                    <a className="shipped-ask" href={pageHref(a.problem.metadata.name)}>
                      {SHIPPED.ask}
                      <span className="visually-hidden"> to {a.title}</span>
                    </a>
                  </header>
                  <ol className="shipped-releases">
                    {a.releases.map((r) => (
                      <Release key={r.key} release={r} />
                    ))}
                  </ol>
                </section>
              </li>
            ))}
          </ul>
        ) : (
          <div className="panel apps-empty">
            <h2 className="panel-title small-title">Nothing is live yet</h2>
            <p className="panel-text">
              An {APP.one} goes live once a release of one of its parts runs somewhere. Each one that does shows here,
              with where it runs and what changed in it.
            </p>
          </div>
        )}
        {live.length && notYet.length ? (
          <p className="field-hint shipped-not-yet">
            Not live yet: {notYet.map((a) => a.title).join(', ')}
            {notYet.some((a) => a.ships) ? '' : ` (none of them names a place to ship to)`}.
          </p>
        ) : null}
      </PanelState>
    </section>
  )
}

/** A live version: the part and version, when it was cut, where it runs, and what changed. */
function Release({ release: r }: { release: LiveRelease }) {
  return (
    <li className="shipped-release">
      <div className="shipped-release-head">
        <h3 className="shipped-version">
          {r.partTitle} <span className="shipped-tag">{r.version}</span>
        </h3>
        {r.time ? (
          <span className="field-hint">
            Cut <When at={r.time} />
          </span>
        ) : null}
      </div>
      <ul className="shipped-places" aria-label={`Where ${r.partTitle} ${r.version} runs`}>
        {r.places.map((p) => (
          <Place key={p.target} place={p} />
        ))}
      </ul>
      <div className="shipped-changes">
        <span className="app-card-label">
          {r.changes.from === 'requests'
            ? SHIPPED.asked
            : r.changes.from === 'issues'
              ? SHIPPED.merged
              : SHIPPED.changed}
        </span>
        {r.changes.items.length ? (
          <ul className="shipped-change-list">
            {r.changes.items.map((c, i) => (
              <li key={i}>
                {c.url ? (
                  <a href={c.url} target="_blank" rel="noreferrer">
                    {c.title}
                  </a>
                ) : (
                  c.title
                )}
                {c.by ? <span className="field-hint"> · {c.by}</span> : null}
              </li>
            ))}
            {r.changes.more ? <li className="field-hint">and {r.changes.more} more</li> : null}
          </ul>
        ) : (
          <p className="field-hint">
            {SHIPPED.none}
            {r.releaseUrl ? (
              <>
                {'; '}
                <a href={r.releaseUrl} target="_blank" rel="noreferrer">
                  its release page lists it <ExternalLinkIcon size={11} />
                </a>
              </>
            ) : null}
            .
          </p>
        )}
      </div>
    </li>
  )
}

/** One place it runs: the place, production marked, how it does there, what comes next, and its address. */
function Place({ place: p }: { place: LivePlace }) {
  return (
    <li className={p.production ? 'shipped-place shipped-place-production' : 'shipped-place'}>
      <span className="shipped-place-name">
        {p.target}
        {p.production ? (
          <Badge tone="error" glyph={false} className="shipped-production">
            Production
          </Badge>
        ) : null}
      </span>
      <Badge tone={p.tone}>{p.state}</Badge>
      {p.since ? (
        <span className="field-hint">
          since <When at={p.since} />
        </span>
      ) : null}
      {p.bug ? (
        <span className="shipped-bug">
          A bug was filed:{' '}
          {p.bug.url ? (
            <a href={p.bug.url} target="_blank" rel="noreferrer">
              #{p.bug.number}
            </a>
          ) : (
            `#${p.bug.number}`
          )}
        </span>
      ) : null}
      {p.next ? <span className={`shipped-next tone-text-${p.nextTone ?? 'unknown'}`}>{p.next}</span> : null}
      {p.kept ? <span className="field-hint">Kept on {p.kept}: newer versions wait</span> : null}
      {p.url ? (
        <a className="shipped-open" href={p.url} target="_blank" rel="noreferrer">
          {p.open}
          <span className="visually-hidden"> on {p.target}</span> <ExternalLinkIcon size={11} />
        </a>
      ) : null}
    </li>
  )
}

/**
 * What of one app is live, in sentences, for its page's Story tab: nothing
 * when none of its parts ships anywhere. Shipped, in the menu, has the links.
 */
export function LiveNow({ problem, ...input }: ShippedInput & { problem: Problem }) {
  const app = shippedApps([problem], input)[0]
  if (!app.releases.length && !app.ships) {
    if (!unitsOf(problem, input.units).length) return null
    return (
      <section className="panel problem-card-panel app-live" aria-label="Live now">
        <h2 className="problem-panel-title">Live now</h2>
        <p className="problem-panel-empty">
          Nothing: it goes nowhere yet.{' '}
          <a href={pageHref(problem.metadata.namespace ?? '', 'Problem', problem.metadata.name, 'settings')}>
            Choose where it goes
          </a>
        </p>
      </section>
    )
  }
  return (
    <section className="panel problem-card-panel app-live" aria-label="Live now">
      <header className="problem-panel-head">
        <h2 className="problem-panel-title">Live now</h2>
        <span className="problem-panel-hint">{WORDS.shipped} has the addresses and what changed</span>
      </header>
      {app.releases.length ? (
        <ul className="app-live-list">
          {app.releases.map((r) => (
            <li key={r.key}>
              {liveLine(r)}
              {r.places
                .filter((p) => p.next)
                .map((p) => (
                  <span key={p.target} className="field-hint">
                    {' '}
                    On {p.target}, {p.next}.
                  </span>
                ))}
              {r.places
                .filter((p) => p.kept)
                .map((p) => (
                  <span key={p.target} className="field-hint">
                    {' '}
                    On {p.target} it is kept on {p.kept}: newer versions wait.
                  </span>
                ))}
            </li>
          ))}
        </ul>
      ) : (
        <p className="problem-panel-empty">
          Nothing is live yet: it goes live once a release of one of its parts ships.
        </p>
      )}
    </section>
  )
}
