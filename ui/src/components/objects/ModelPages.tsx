// The read-only pages of the model's kinds: a Project (what it holds,
// conditions, versions and catalog) and a Session (who, on which Unit, and
// its heartbeat). Each opens with the object header; everything comes from
// the objects' spec and status.

import type { Connection, StoryData } from '../../k8s/sources'
import { GROUP, VERSION, type Project, type Session } from '../../k8s/types'
import { describeProblemPhase } from '../../model/problem'
import { ObjectHeader, type OutLink } from '../ObjectHeader'
import { CatalogList } from './CatalogPages'
import { DeployTargetList } from './DeployPages'
import { TestEnvironmentList } from './TestEnvironmentPages'
import { pageHref, problemsHref, projectCrumb } from './links'
import { When } from '../bits'

export function ProjectPage({
  project,
  data,
  connection,
}: {
  project: Project
  data: StoryData
  connection: Connection
}) {
  const ns = project.metadata.namespace ?? data.namespace
  const status = project.status
  const ready = data.units.filter((u) => u.status?.phase === 'Ready').length
  const active = data.sessions.filter((s) => s.status?.phase === 'Active').length
  return (
    <div className="shell-page object-page">
      <ObjectHeader
        kind="Project"
        name={project.metadata.name}
        namespace={ns}
        title={project.spec?.displayName}
        breadcrumb={[]}
        conditions={status?.conditions ?? []}
        childrenTitle="Problems"
        children={data.problems.map((p) => ({
          kind: 'Problem',
          name: p.metadata.name,
          href: pageHref(ns, 'Problem', p.metadata.name),
          note: describeProblemPhase(p.status?.phase ?? (p.spec.idea ? undefined : 'HandWritten'), p.status?.conditions)
            .label,
        }))}
        links={[]}
        sections={{
          overview: (
            <>
              <section className="panel" aria-labelledby="project-counts">
                <h2 className="panel-title small-title" id="project-counts">
                  What it holds
                </h2>
                {project.spec?.description ? <p className="panel-text">{project.spec.description}</p> : null}
                <dl className="facts">
                  <dt>Problems</dt>
                  <dd>{data.problems.length}</dd>
                  <dt>Units</dt>
                  <dd>{`${data.units.length}, ${ready} Ready`}</dd>
                  <dt>Active sessions</dt>
                  <dd>{active}</dd>
                  <dt>Layout</dt>
                  <dd>
                    {project.spec?.layout ?? 'monorepo'}
                    {project.spec?.layout ? null : <span className="muted"> (the default)</span>}
                  </dd>
                  <dt>Preferences</dt>
                  <dd>{list(project.spec?.preferences, 'None written down.')}</dd>
                  {project.spec?.license ? (
                    <>
                      <dt>License</dt>
                      <dd className="mono">{project.spec.license}</dd>
                    </>
                  ) : null}
                </dl>
                <p className="panel-text">
                  <a href={problemsHref(ns)}>See its apps</a>
                </p>
              </section>

              <section className="panel" aria-labelledby="project-versions">
                <h2 className="panel-title small-title" id="project-versions">
                  The factory that reconciles it
                </h2>
                <dl className="facts">
                  <dt>Operator</dt>
                  <dd className="mono">{status?.factory?.operatorVersion ?? 'not reported yet'}</dd>
                  <dt>Chart</dt>
                  <dd className="mono">{status?.factory?.chartVersion ?? 'not reported yet'}</dd>
                  <dt>API</dt>
                  <dd className="mono">{project.apiVersion ?? `${GROUP}/${VERSION}`}</dd>
                </dl>
              </section>
            </>
          ),
          related: (
            <>
              <CatalogList ns={ns} data={data} connection={connection} />
              <DeployTargetList ns={ns} data={data} connection={connection} />
              <TestEnvironmentList ns={ns} data={data} connection={connection} />
            </>
          ),
        }}
      />
    </div>
  )
}

function list(items: string[] | undefined, empty: string) {
  return items?.length ? (
    <ul className="object-list">
      {items.map((i) => (
        <li key={i}>{i}</li>
      ))}
    </ul>
  ) : (
    <span className="muted">{empty}</span>
  )
}

export function SessionPage({ session, data }: { session: Session; data: StoryData }) {
  const ns = session.metadata.namespace ?? data.namespace
  const unitName = session.spec.unitRef.name
  const unit = data.units.find((c) => c.metadata.name === unitName)
  const problem = unit?.spec.problemRef.name
  const heartbeat = session.status?.lastHeartbeat
  const links: OutLink[] = session.status?.openInEditor
    ? [{ href: session.status.openInEditor, label: 'Open in editor' }]
    : []
  return (
    <div className="shell-page object-page">
      <ObjectHeader
        kind="Session"
        name={session.metadata.name}
        namespace={ns}
        title={session.spec.summary}
        breadcrumb={[
          projectCrumb(ns),
          ...(problem ? [{ label: `Problem ${problem}`, href: pageHref(ns, 'Problem', problem) }] : []),
          { label: `Unit ${unitName}`, href: pageHref(ns, 'Unit', unitName) },
        ]}
        phase={session.status?.phase}
        childrenTitle="Where it works"
        children={[{ kind: 'Unit', name: unitName, href: pageHref(ns, 'Unit', unitName) }]}
        links={links}
        sections={{
          overview: (
            <>
              <section className="panel" aria-labelledby="session-who">
                <h2 className="panel-title small-title" id="session-who">
                  Who and when
                </h2>
                <dl className="facts">
                  <dt>Who</dt>
                  <dd>{session.spec.actor === 'agent' ? 'An agent' : 'A person'}</dd>
                  <dt>What</dt>
                  <dd>{session.spec.summary || <span className="muted">No summary given.</span>}</dd>
                  <dt>Last heartbeat</dt>
                  <dd>{heartbeat ? <When at={heartbeat} full /> : <span className="muted">None yet.</span>}</dd>
                  {session.metadata.creationTimestamp ? (
                    <>
                      <dt>Started</dt>
                      <dd>
                        <When at={session.metadata.creationTimestamp} full />
                      </dd>
                    </>
                  ) : null}
                </dl>
              </section>
            </>
          ),
        }}
      />
    </div>
  )
}
