// A Unit's page: the object header (its scaffold lifecycle and
// conditions, the Units it uses and its Connectors with whether its scaffold
// took them, its Sessions,
// the repository, and on Failed the retry kubectl line), then its template
// refs and its Standard with the update pull request in flight, or the pull
// request that brings the Standard into a repository it adopted, and when CI
// runs its full check (UnitChecks, which sets it with UI actions on);
// where it ships and what runs there (UnitDeploys, which approves a
// version waiting with UI actions on), and what it promises (UnitOperations, #994);
// with UI actions on, a scaffold retry, an answer to the Standard's files left
// out, a Task from a goal and a Benchmark of the namespace's Agents (UnitActions). The files left out show what
// the Standard changed in each, beside the take and keep buttons, or on their
// own when nobody here may answer them. Its tabs: Overview (the actions, what
// it is made from, where it ships, what it promises), Status (conditions, checks
// and the Standard update), Activity (its Sessions) and Related (the Units it
// uses, its Connectors, links).

import type { ReactNode } from 'react'
import type { UnitWriter } from '../../k8s/units'
import type { Agent, CatalogEntry, Unit, Crew, DeployTarget, Domain, Problem, Project, Session } from '../../k8s/types'
import { choicesOf } from '../../model/choices'
import { describeUnitType, splitTemplateRef } from '../../model/describe'
import {
  unitNextStep,
  describeStandardAdoption,
  describeStandardUpdate,
  STANDARD_FIX_REASONS,
  standardAdoptionPullRequest,
  standardWaits,
} from '../../model/lifecycle'
import { removingSince } from '../../model/removing'
import { sessionsOf } from '../../model/units'
import { LeftOutFiles, SessionRow } from '../bits'
import { ExternalLinkIcon } from '../icons'
import { ObjectHeader, type OutLink } from '../ObjectHeader'
import { answerable, UnitActions, UnitNextAction } from './UnitActions'
import { UnitChecks } from './UnitChecks'
import { UnitOperations } from './UnitOperations'
import { UnitDeploys } from './DeployPages'
import { unitRefsOf } from './rows'
import { contextHref, pageHref, projectCrumb } from './links'
import '../problems.css'
import { useAdvanced, usePlain } from '../../lib/prefs'
import { spaced } from '../../model/words'

export function UnitPage({
  unit,
  problem: problemObject,
  sessions,
  frameworks,
  crews,
  agents,
  deployTargets,
  domains,
  project,
  goes,
  writer,
}: {
  unit: Unit
  /** Its Problem, for the context that names it; unset while it can't be read. */
  problem?: Problem
  sessions: Session[]
  frameworks: CatalogEntry[]
  crews: Crew[]
  /** The Agents a Benchmark started here picks its variants from. */
  agents: Agent[]
  deployTargets: DeployTarget[]
  /** The catalog's Domains, for their pinned refs; the ones in the repository are status.scaffoldedDomains. */
  domains: Domain[]
  /** Its Project, for the license it is scaffolded with when the Unit names none. */
  project?: Project
  /** What changes where it ships (#994, PartGoes), under its deploys. */
  goes?: ReactNode
  writer: UnitWriter
}) {
  const [advanced] = useAdvanced()
  const say = usePlain()
  const ns = unit.metadata.namespace ?? ''
  const name = unit.metadata.name
  const status = unit.status
  const behind = status?.standard?.behind ?? []
  const problem = unit.spec.problemRef.name
  const own = sessionsOf(sessions, name)
  const update = status?.standard?.update
  const described = describeStandardUpdate(unit)
  const next = unitNextStep(unit)
  const links: OutLink[] = []
  if (status?.repositoryURL) links.push({ href: status.repositoryURL, label: 'Its repository' })
  if (status?.checks?.url) links.push({ href: status.checks.url, label: `Checks on main: ${status.checks.state}` })
  if (update?.pullRequestURL)
    links.push({
      href: update.pullRequestURL,
      label: `Standard ${update.take ? 'take' : 'update'} pull request #${update.pullRequest ?? ''}`,
    })
  // #172: the pull request that brings its Standard into the repository it adopted, while it is open.
  const adoption = status?.standardAdoption
  const adopting = describeStandardAdoption(unit)
  // #183: not linked while the Standard waits on a fix (UnsupportedFramework keeps one open as it
  // is): merging it unblocks nothing. Under any other condition, a transient GitError included,
  // an open pull request is still the one a person merges.
  const waits = standardWaits(unit)
  const adoptionPR =
    waits && STANDARD_FIX_REASONS.some((r) => r === waits.reason) ? undefined : standardAdoptionPullRequest(unit)
  if (adoptionPR)
    links.push({
      href: adoptionPR.href,
      label: `Standard pull request${adoptionPR.number ? ` #${adoptionPR.number}` : ''}`,
    })
  // Its spec's refs, or what its Bundle expanded to (status.bundle); the UI enforces nothing.
  const choices = choicesOf(unit)
  const framework = frameworks.find((f) => f.metadata.name === choices.framework)
  const fromBundle = choices.bundle ? <span className="muted small"> · from bundle {choices.bundle}</span> : null
  // The license the scaffold writes: the Unit's own, else the Project's (docs/plans/done/license.md).
  const license = unit.spec.license ?? project?.spec?.license
  return (
    <div className="shell-page object-page">
      <ObjectHeader
        kind="Unit"
        name={name}
        namespace={ns}
        title={unit.spec.displayName}
        breadcrumb={[projectCrumb(ns), { label: `Problem ${problem}`, href: pageHref(ns, 'Problem', problem) }]}
        phase={status?.phase}
        conditions={status?.conditions ?? []}
        childrenTitle="What it uses"
        children={unitRefsOf(unit).map((r) => ({ ...r, href: pageHref(ns, r.kind, r.name) }))}
        links={links}
        next={next}
        actions={next?.action ? <UnitNextAction unit={unit} action={next.action} writer={writer} /> : undefined}
        sections={{
          overview: (
            <>
              <UnitActions
                unit={unit}
                crew={crews.find((c) => c.spec.unitRef.name === name)}
                agents={agents}
                writer={writer}
              />

              {behind.length ? (
                <section className="panel" aria-labelledby="unit-left-out">
                  <h2 className="panel-title small-title" id="unit-left-out">
                    {say('Standard files left out')}
                  </h2>
                  <p className="panel-text">
                    {say(
                      `${status!.standard!.name}’s updates left these out, as the repository changed them in the same lines:`,
                    )}
                  </p>
                  <LeftOutFiles files={behind} className="panel-text" />
                  <p className="panel-text">
                    {say(
                      `Taking opens a pull request with ${status!.standard!.name} ${status!.standard!.ref}’s version that keeps the repository’s other changes and lists the lines it drops. Keeping leaves the repository’s version until the Standard changes the file again.`,
                    )}
                  </p>
                  {/* While something else is what a person does now, such as a stopped update, they are answered here. */}
                  {next?.action !== 'leftOut' && answerable(unit) ? (
                    <UnitNextAction unit={unit} action="leftOut" writer={writer} />
                  ) : null}
                </section>
              ) : null}

              <section className="panel" aria-labelledby="unit-templates">
                <h2 className="panel-title small-title" id="unit-templates">
                  What it is made from
                </h2>
                <dl className="facts">
                  <dt>Type</dt>
                  <dd>{describeUnitType(unit.spec.type)}</dd>
                  <dt>{say('Problem')}</dt>
                  <dd className="mono">
                    <a href={pageHref(ns, 'Problem', problem)}>{problem}</a>
                  </dd>
                  <dt>Place</dt>
                  <dd className="mono">
                    {unit.spec.place?.repository ?? name}
                    {unit.spec.place?.path ? ` · ${unit.spec.place.path}` : ''}
                    {unit.spec.place?.repository ? null : <span className="muted small"> · its own name</span>}
                  </dd>
                  {unit.spec.uses?.length ? (
                    <>
                      <dt>Uses</dt>
                      <dd className="mono">
                        {unit.spec.uses.map((u) => (u.bundles ? `${u.unit} (bundled)` : u.unit)).join(', ')}
                      </dd>
                    </>
                  ) : null}
                  {unit.spec.connectorRefs?.length ? (
                    <>
                      <dt>{advanced ? 'Connectors' : 'Connects to'}</dt>
                      <dd className="mono">{unit.spec.connectorRefs.join(', ')}</dd>
                    </>
                  ) : null}
                  {choices.bundle ? (
                    <>
                      <dt>{say('Bundle')}</dt>
                      <dd className="mono">
                        <Ref ns={ns} kind="Bundle" name={choices.bundle} />
                        {status?.bundle ? null : <span className="muted small"> · not expanded yet</span>}
                      </dd>
                    </>
                  ) : null}
                  {choices.framework ? (
                    <>
                      <dt>{say('Framework')}</dt>
                      <dd className="mono">
                        {choices.framework}
                        {framework ? ` @ ${framework.spec.template.ref}` : ''}
                        {fromBundle}
                      </dd>
                    </>
                  ) : null}
                  {choices.standard ? (
                    <>
                      <dt>{say('Standard')}</dt>
                      <dd className="mono">
                        <Ref ns={ns} kind="Standard" name={choices.standard} />
                        {status?.standard ? ` @ ${status.standard.ref}` : ''}
                        {fromBundle}
                      </dd>
                    </>
                  ) : null}
                  {choices.compute ? (
                    <>
                      <dt>{say('Compute')}</dt>
                      <dd className="mono">
                        <Ref ns={ns} kind="Compute" name={choices.compute} />
                        {fromBundle}
                      </dd>
                    </>
                  ) : null}
                  {choices.deployment ? (
                    <>
                      <dt>{say('Deployment')}</dt>
                      <dd className="mono">
                        <Ref ns={ns} kind="Deployment" name={choices.deployment} />
                        {fromBundle}
                      </dd>
                    </>
                  ) : null}
                  {license ? (
                    <>
                      <dt>License</dt>
                      <dd className="mono">
                        {license}
                        {unit.spec.license ? null : <span className="muted small"> · from the project</span>}
                      </dd>
                    </>
                  ) : null}
                  <dt>{advanced ? 'Git provider' : 'Git host'}</dt>
                  <dd className="mono">
                    <Ref ns={ns} kind="GitProvider" name={unit.spec.gitProviderRef.name} />
                  </dd>
                  <dt>{say('Domains')}</dt>
                  <dd>
                    {/* What the repository holds (status.scaffoldedDomains), not what its Problem names now:
                a Domain is rendered once, at the scaffold; DomainsApplied above says when they differ. */}
                    {!status?.scaffoldedFrom?.length ? (
                      <span className="muted">Not scaffolded yet.</span>
                    ) : status.scaffoldedDomains?.length ? (
                      <ul className="object-list">
                        {status.scaffoldedDomains.map((d) => {
                          // The Domains come last in scaffoldedFrom, after the Connectors, the Framework
                          // and the Standard, so the Domain's entry is the last one of its name (#1933).
                          const from = status.scaffoldedFrom?.map(splitTemplateRef).findLast((t) => t.name === d)
                          const version = from?.version ?? domains.find((e) => e.metadata.name === d)?.spec.template.ref
                          return (
                            <li key={d} className="mono">
                              <Ref ns={ns} kind="Domain" name={d} />
                              {version ? <span className="muted"> @ {version}</span> : null}
                            </li>
                          )
                        })}
                      </ul>
                    ) : (
                      <span className="muted">None.</span>
                    )}
                  </dd>
                  <dt>Scaffolded from</dt>
                  <dd>
                    {status?.scaffoldedFrom?.length ? (
                      <ol className="object-templates">
                        {status.scaffoldedFrom.map((ref) => {
                          const t = splitTemplateRef(ref)
                          return (
                            <li key={ref} className="mono">
                              {t.name}
                              {t.version ? <span className="muted"> @ {t.version}</span> : null}
                            </li>
                          )
                        })}
                      </ol>
                    ) : (
                      <span className="muted">Not scaffolded yet.</span>
                    )}
                  </dd>
                </dl>
              </section>

              <UnitDeploys unit={unit} targets={deployTargets} writer={writer} goes={goes} />

              <UnitOperations
                unit={unit}
                frameworks={frameworks}
                targets={deployTargets}
                going={Boolean(
                  unit.metadata.deletionTimestamp ||
                  problemObject?.metadata.deletionTimestamp ||
                  removingSince(project),
                )}
                writer={writer}
              />

              <UnitContext ns={ns} unit={unit} problem={problemObject} />
            </>
          ),
          status: (
            <>
              {choices.standard ? <UnitChecks unit={unit} writer={writer} /> : null}
              {adoption && adopting ? (
                <section className="panel" aria-labelledby="unit-standard-adoption">
                  <h2 className="panel-title small-title" id="unit-standard-adoption">
                    {say(adopting.title)}
                  </h2>
                  <p className="panel-text">{say(adopting.text)}</p>
                  {adoptionPR ? (
                    <p className="panel-text">
                      <a href={adoptionPR.href} target="_blank" rel="noreferrer">
                        Pull request{adoptionPR.number ? ` #${adoptionPR.number}` : ''} <ExternalLinkIcon size={12} />
                      </a>
                    </p>
                  ) : null}
                  {/* What the open pull request writes; once it stopped, the condition names what main still lacks. */}
                  {adoptionPR && adoption.paths?.length ? (
                    <p className="panel-text">
                      The files it writes: <span className="mono">{adoption.paths.join(', ')}</span>
                    </p>
                  ) : null}
                </section>
              ) : null}
              {update && described ? (
                <section className="panel" aria-labelledby="unit-standard">
                  <h2 className="panel-title small-title" id="unit-standard">
                    {say(described.title)}
                  </h2>
                  <p className="panel-text">{say(described.text)}</p>
                  {update.pullRequestURL ? (
                    <p className="panel-text">
                      <a href={update.pullRequestURL} target="_blank" rel="noreferrer">
                        Pull request #{update.pullRequest} <ExternalLinkIcon size={12} />
                      </a>
                    </p>
                  ) : null}
                  {update.leftOut?.length ? (
                    <p className="panel-text">
                      Left out, as the repository changed them:{' '}
                      <span className="mono">{update.leftOut.join(', ')}</span>
                    </p>
                  ) : null}
                </section>
              ) : null}
            </>
          ),
          activity: own.length ? (
            <section className="panel" aria-labelledby="unit-sessions">
              <h2 className="panel-title small-title" id="unit-sessions">
                Sessions
              </h2>
              <ul className="sessions">
                {own.map((s) => (
                  <SessionRow key={s.metadata.name} session={s} href={pageHref(ns, 'Session', s.metadata.name)} />
                ))}
              </ul>
            </section>
          ) : null,
        }}
      />
    </div>
  )
}

/**
 * The context that names the Unit (docs/plans/done/ontology.md, "The UI"): the
 * files of its Problem's open context whose units name it, each linking to
 * its node in the Problem's graph, and the slice its agents read.
 */
function UnitContext({ ns, unit, problem }: { ns: string; unit: Unit; problem?: Problem }) {
  const name = unit.metadata.name
  const problemName = unit.spec.problemRef.name
  const files = (problem?.status?.context ?? []).filter((f) => f.units?.includes(name))
  const slice = unit.status?.context
  const say = usePlain()
  return (
    <section className="panel" aria-labelledby="unit-context">
      <h2 className="panel-title small-title" id="unit-context">
        The context that names it
      </h2>
      {files.length ? (
        <ul className="object-list">
          {files.map((f) => (
            <li key={f.name}>
              <span className="muted small">{spaced(f.kind)}</span>{' '}
              <a className="mono" href={contextHref(ns, problemName, `file:${f.name}`)}>
                {f.name}
              </a>
            </li>
          ))}
        </ul>
      ) : (
        <p className="panel-text muted">
          {say(
            problem ? `No file of Problem ${problemName}’s context names it.` : `Problem ${problemName} can’t be read.`,
          )}
        </p>
      )}
      <p className="panel-text">
        <a href={contextHref(ns, problemName, files.length ? `unit:${name}` : undefined)}>
          See it in {problemName}’s context
        </a>
        {slice ? (
          <span className="muted small">
            {' '}
            · its agents read <span className="mono">{slice.path}</span> in {slice.repository}
          </span>
        ) : null}
      </p>
    </section>
  )
}

/** A catalog entry the Unit names: a link to its page with Advanced on, its name alone with it off (#572, D1). */
function Ref({ ns, kind, name }: { ns: string; kind: string; name: string }) {
  const [advanced] = useAdvanced()
  return advanced ? <a href={pageHref(ns, kind, name)}>{name}</a> : <>{name}</>
}
