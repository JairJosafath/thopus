// An Agent's page (docs/plans/done/harness-choice.md, step 10): how it runs, its
// harness, approach and model, its image and limits, and what its runs' first
// sessions held by role; the Tasks it ran link to their pages. Its forms are in
// Settings, Agents (#942); its credentials and image are the cluster's to decide.

import type { Agent, Task } from '../../k8s/types'
import { agentTasks, describeApproach } from '../../model/agents'
import { contextByRole } from '../../model/contextRoles'
import { plural } from '../../model/describe'
import { describeTaskPhase } from '../../model/describe'
import { formatTokens } from '../../model/problem'
import { ObjectHeader } from '../ObjectHeader'
import { accountHref, pageHref, projectCrumb, settingsHref } from './links'
import '../factory/tokens.css'
import { Said } from '../bits'

const n = (v: number) => v.toLocaleString('en-US')

export function AgentPage({ agent, tasks }: { agent: Agent; tasks: Task[] }) {
  const ns = agent.metadata.namespace ?? ''
  const name = agent.metadata.name
  const spec = agent.spec
  // What the next run gets: without an image of its own, the release's (#941).
  const image = agent.status?.image || spec.image
  const harness = spec.harness || 'claude-code'
  const ran = agentTasks(agent, tasks)
  const context = contextByRole(tasks, { namespace: ns, name })
  return (
    <div className="shell-page object-page">
      <ObjectHeader
        kind="Agent"
        name={name}
        namespace={ns}
        title={spec.displayName?.trim() || undefined}
        breadcrumb={[projectCrumb(ns)]}
        childrenTitle="The Tasks it runs"
        children={ran.slice(0, 20).map((t) => ({
          kind: 'Task',
          name: t.metadata.name,
          href: pageHref(ns, 'Task', t.metadata.name),
          note: describeTaskPhase(t.status?.phase).label,
        }))}
        links={[]}
        sections={{
          overview: (
            <>
              <section className="panel" aria-labelledby="agent-how">
                <h2 className="panel-title small-title" id="agent-how">
                  How it runs
                </h2>
                {spec.description ? (
                  <p className="panel-text">
                    <Said text={spec.description} />
                  </p>
                ) : null}
                <dl className="facts">
                  <dt>Harness</dt>
                  <dd>
                    {harness}
                    {spec.harness ? null : <span className="muted small"> · the default</span>}
                  </dd>
                  <dt>Approach</dt>
                  <dd>{describeApproach(agent)}</dd>
                  <dt>Model</dt>
                  <dd className="mono">{spec.model || <span className="muted">the harness’s default</span>}</dd>
                  {spec.upstream ? (
                    <>
                      <dt>Upstream</dt>
                      <dd className="mono">{spec.upstream}</dd>
                    </>
                  ) : null}
                  {image ? (
                    <>
                      <dt>Image</dt>
                      <dd className="mono">{image}</dd>
                    </>
                  ) : null}
                  {spec.external ? (
                    <>
                      <dt>Outside the cluster</dt>
                      <dd>
                        As <span className="mono">{spec.external.account}</span>, for {spec.external.roles.join(', ')}
                      </dd>
                    </>
                  ) : null}
                  <dt>Limits</dt>
                  <dd>
                    {[
                      spec.maxRounds ? plural(spec.maxRounds, 'round') : undefined,
                      spec.sessionTokenLimit ? `${formatTokens(spec.sessionTokenLimit)} tokens a session` : undefined,
                      spec.timeoutMinutes ? `${spec.timeoutMinutes} min a run` : undefined,
                    ]
                      .filter(Boolean)
                      .join(', ') || <span className="muted">the defaults</span>}
                  </dd>
                </dl>
                <p className="panel-note">
                  Each run records the harness, model and approach it ran on, so a change here reaches only the runs
                  that start after it.{' '}
                  {spec.external ? (
                    <>
                      The person it acts for changes it, in <a href={accountHref('agents')}>Account settings</a>.
                    </>
                  ) : (
                    <>
                      Change it in <a href={settingsHref('agents')}>Settings</a>, and compare two from a part’s page.
                    </>
                  )}
                </p>
              </section>
              <section className="panel" aria-labelledby="agent-context">
                <h2 className="panel-title small-title" id="agent-context">
                  What its runs’ first sessions held
                </h2>
                {context.length ? (
                  <div className="tokens-table-wrap">
                    <table className="tokens-table">
                      <caption className="visually-hidden">
                        Its median first turn per role, harness and approach
                      </caption>
                      <thead>
                        <tr>
                          <th scope="col">Role</th>
                          <th scope="col">Harness</th>
                          <th scope="col">Approach</th>
                          <th scope="col">Runs</th>
                          <th scope="col">First turn</th>
                          <th scope="col">Overhead</th>
                        </tr>
                      </thead>
                      <tbody>
                        {context.map((r) => (
                          <tr key={r.key}>
                            <th scope="row">{r.role}</th>
                            <td>{r.harness}</td>
                            <td>{r.approach}</td>
                            <td>{r.runs}</td>
                            <td title="The median, in tokens">{n(r.firstTurn)}</td>
                            <td title="The median first turn less the prompt at four bytes a token: an estimate">
                              about {n(r.overhead)}
                            </td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                ) : (
                  <p className="muted small">None of its runs has reported its first turn yet.</p>
                )}
              </section>
            </>
          ),
        }}
      />
    </div>
  )
}
