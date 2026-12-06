// The Work area's releases (#490, after Figma's 07 Releases): a row per Crew's
// last release, newest first, with how its CI runs and publishing went, then a
// column per deploy target its Unit ships to, saying what runs there. Read
// only: a version waiting for a person is approved on its Unit's page.

import {
  crewReleases,
  deployCell,
  PUBLISH_TONE,
  RELEASE_RUN,
  RELEASE_RUN_TONE,
  releaseTargets,
  type CrewReleaseRow,
} from '../../model/releases'
import type { Crew, Unit } from '../../k8s/types'
import { ExternalLinkIcon } from '../icons'
import type { ObjectHref } from '../Factory'
import { PanelState } from '../PanelState'
import type { Trouble } from '../../k8s/sources'
import { When } from '../bits'
import { Badge } from '../ui/kit'

export function ReleasesPanel({
  crews,
  units,
  loaded,
  troubles,
  pageHref,
}: {
  crews: Crew[]
  /** The Units the Crews work: their deploys fill the target columns. */
  units: Unit[]
  loaded: boolean
  /** The failed reads of Crews, which carry the releases, and of Units, which carry the deploys. */
  troubles?: Trouble[]
  pageHref: ObjectHref
}) {
  const rows = crewReleases(crews)
  const targets = releaseTargets(rows, units)
  const published = rows.some((r) => r.release.publish)
  return (
    <section className="panel releases-panel" aria-label="Releases">
      <div className="releases-head">
        <h2 className="panel-title" id="releases-title">
          Each release, through each target
        </h2>
        <p className="panel-caption">
          The release each Crew tagged last, newest first: how its runs went, then a column per deploy target its Unit
          ships to. A Crew tags one once its milestone is done, if it is set to.
        </p>
      </div>
      <PanelState
        small
        loaded={loaded}
        troubles={troubles}
        empty={!rows.length}
        loading="Loading the releases…"
        emptyText="No release yet: a Crew tags one once its milestone is done."
      >
        <div className="releases-scroll" tabIndex={0} role="region" aria-labelledby="releases-title">
          <table className="releases-table">
            <thead>
              <tr>
                <th scope="col">Release</th>
                <th scope="col">Tagged</th>
                <th scope="col">CI runs</th>
                {published ? <th scope="col">Published</th> : null}
                {targets.map((t) => (
                  <th key={t} scope="col" className="mono">
                    {t}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {rows.map((row) => (
                <ReleaseRow
                  key={row.key}
                  row={row}
                  units={units}
                  targets={targets}
                  published={published}
                  pageHref={pageHref}
                />
              ))}
            </tbody>
          </table>
        </div>
      </PanelState>
    </section>
  )
}

function ReleaseRow({
  row,
  units,
  targets,
  published,
  pageHref,
}: {
  row: CrewReleaseRow
  units: Unit[]
  targets: string[]
  published: boolean
  pageHref: ObjectHref
}) {
  const { namespace, crew, unit, release } = row
  const crewHref = pageHref(namespace, 'Crew', crew)
  const unitHref = pageHref(namespace, 'Unit', unit)
  const failed = release.run === 'Failed' || release.publish?.state === 'Failed'
  return (
    <tr className={failed ? 'tone-error' : undefined}>
      <th scope="row" data-label="Release">
        <span className="release-name">
          {unitHref ? <a href={unitHref}>{unit}</a> : <span>{unit}</span>}{' '}
          <span className="release-tag mono">{release.tag}</span>
        </span>
        <span className="release-sub">
          {namespace} · Crew{' '}
          {crewHref ? (
            <a href={crewHref} aria-label={`Crew ${crew}`}>
              {crew}
            </a>
          ) : (
            <span className="mono">{crew}</span>
          )}
        </span>
      </th>
      <td data-label="Tagged">
        <When at={release.time} />
        <span className="release-sub mono">at {release.commit.slice(0, 7)}</span>
      </td>
      <td data-label="CI runs">
        {release.run ? (
          <Badge tone={RELEASE_RUN_TONE[release.run]}>{RELEASE_RUN[release.run]}</Badge>
        ) : (
          <span className="muted">Not reported yet</span>
        )}
        {release.runURL ? (
          <a className="release-sub" href={release.runURL} target="_blank" rel="noreferrer">
            Open the run <ExternalLinkIcon size={11} />
          </a>
        ) : null}
      </td>
      {published ? (
        <td data-label="Published">
          {release.publish ? (
            <>
              <Badge tone={PUBLISH_TONE[release.publish.state]}>{release.publish.state}</Badge>
              {release.publish.url ? (
                <a className="release-sub" href={release.publish.url} target="_blank" rel="noreferrer">
                  Open it <ExternalLinkIcon size={11} />
                </a>
              ) : null}
            </>
          ) : (
            <span className="muted">Not published</span>
          )}
        </td>
      ) : null}
      {targets.map((target) => {
        const cell = deployCell(row, units, target)
        return (
          <td key={target} data-label={target}>
            {cell.tone ? <Badge tone={cell.tone}>{cell.label}</Badge> : <span className="muted">{cell.label}</span>}
            {cell.detail ? <span className="release-sub">{cell.detail}</span> : null}
            {cell.issue ? (
              <span className="release-sub">
                {cell.issue.url ? (
                  <a href={cell.issue.url} target="_blank" rel="noreferrer">
                    bug #{cell.issue.number} <ExternalLinkIcon size={11} />
                  </a>
                ) : (
                  `bug #${cell.issue.number}`
                )}
              </span>
            ) : null}
            {cell.awaiting && unitHref ? (
              <a className="release-sub" href={unitHref}>
                Approve {cell.awaiting} on its page
              </a>
            ) : null}
          </td>
        )
      })}
    </tr>
  )
}
