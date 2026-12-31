// The Problem page's side column, after Figma's frame 10, the Problem page: what it
// made (its Units with their phase, then what else its rounds made), its
// prompts with the ones the next round takes marked, and its repository and
// what planning cost.

import type { ReactNode } from 'react'
import type { Problem } from '../../k8s/types'
import type { ProblemView } from '../../model/problem'
import { todaySpend } from '../../model/dailyBudget'
import { PhaseBadge } from '../bits'
import { ExternalLinkIcon } from '../icons'
import { pageHref } from '../objects/links'
import { Badge } from '../ui/kit'
import { Clipped } from './ProblemDetails'
import { madeSummary, type MadeRow } from './made'
import { useAdvanced, usePlain } from '../../lib/prefs'
import { capitalized, plainKind } from '../../model/words'

function Panel({ title, hint, children }: { title: string; hint?: ReactNode; children: ReactNode }) {
  return (
    <section className="panel problem-card-panel" aria-label={title}>
      <header className="problem-panel-head">
        <h2 className="problem-panel-title">{title}</h2>
        {hint ? <span className="problem-panel-hint">{hint}</span> : null}
      </header>
      {children}
    </section>
  )
}

export function ProblemAside({
  view,
  problem,
  made,
  namespace,
  first,
}: {
  view: ProblemView
  problem: Problem
  made: MadeRow[]
  namespace: string
  /** Above the rest. */
  first?: ReactNode
}) {
  const planner = problem.spec.agents?.planner?.name
  const today = todaySpend(problem)
  const [advanced] = useAdvanced()
  const say = usePlain()
  return (
    <div className="problem-aside">
      {first}
      <Panel title="What it made" hint={made.length ? say(madeSummary(made)) : undefined}>
        {made.length ? (
          <Clipped
            className="problem-made"
            items={made.map((m) => (
              <li key={`${m.kind}/${m.name}`} className="problem-made-row">
                <span className="problem-made-kind">{advanced ? m.kind : capitalized(plainKind(m.kind))}</span>
                <MaybeLink className="problem-made-name mono" href={pageHref(namespace, m.kind, m.name)}>
                  {m.name}
                </MaybeLink>
                {m.unit ? <PhaseBadge phase={m.unit.status?.phase} /> : null}
              </li>
            ))}
          />
        ) : (
          <p className="problem-panel-empty">
            {view.adopts
              ? 'Nothing yet: thopus makes a part for its repository.'
              : view.handWritten
                ? 'Its units are written by hand; none names it yet.'
                : 'Nothing yet: its planner makes it.'}
          </p>
        )}
      </Panel>

      {view.handWritten ? null : (
        <Panel title="Prompts" hint={view.prompts.length || undefined}>
          {view.prompts.length ? (
            <Clipped
              className="problem-prompts"
              items={view.prompts.map((p, i) => (
                <li key={i} className={p.planned ? 'problem-prompt' : 'problem-prompt problem-prompt-waiting'}>
                  <span className="problem-prompt-text">{p.text}</span>
                  {p.planned ? (
                    <span className="problem-prompt-note">planned</span>
                  ) : (
                    <Badge tone="progress" className="problem-prompt-next">
                      next round
                    </Badge>
                  )}
                </li>
              ))}
            />
          ) : (
            <p className="problem-panel-empty">
              {view.setupFault ? 'No prompt yet.' : 'No prompt yet: add one to steer the next round.'}
            </p>
          )}
        </Panel>
      )}

      <Panel title="Repository & cost">
        <dl className="problem-facts">
          <div>
            <dt>Repository</dt>
            <dd>
              {view.repositoryURL ? (
                <a className="mono" href={view.repositoryURL} target="_blank" rel="noreferrer">
                  {repoLabel(view.repositoryURL)} <ExternalLinkIcon size={12} />
                </a>
              ) : (
                <span className="muted">not made yet</span>
              )}
            </dd>
          </div>
          {view.handWritten ? null : (
            <div>
              <dt>Cost</dt>
              <dd>{view.usage?.cost ?? 'none yet'}</dd>
            </div>
          )}
          {today ? (
            <div>
              <dt>Today</dt>
              <dd>{today.amount}</dd>
            </div>
          ) : null}
          {view.usage?.tokens ? (
            <div>
              <dt>Tokens</dt>
              <dd title={view.usage.line}>{view.usage.tokens}</dd>
            </div>
          ) : null}
          {planner ? (
            <div>
              <dt>Planner</dt>
              <dd>
                <MaybeLink className="mono" href={pageHref(namespace, 'Agent', planner)}>
                  {planner}
                </MaybeLink>
              </dd>
            </div>
          ) : null}
        </dl>
      </Panel>
    </div>
  )
}

/** A link to an object's page, or its name alone for a kind without one. */
function MaybeLink({ href, className, children }: { href?: string; className: string; children: ReactNode }) {
  return href ? (
    <a className={className} href={href}>
      {children}
    </a>
  ) : (
    <span className={className}>{children}</span>
  )
}

/** A repository URL without its scheme and host: "webshop/problem-webshop". */
function repoLabel(url: string): string {
  try {
    return new URL(url).pathname.replace(/^\/|\/$/g, '') || url
  } catch {
    return url
  }
}
