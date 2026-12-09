// What the planner made of a Problem: its choices, issues, apps, releases and
// requests, folded to a few of each. Its rounds, prompts, what it made and its
// repository are the page's timeline and side column (ProblemRounds, ProblemAside).

import type { ReactNode } from 'react'
import { describeNextRelease, type ProblemAppView, type ProblemView } from '../../model/problem'
import { useNow } from '../../lib/hooks'
import type { RequestView } from '../../model/requests'
import { plural } from '../../model/describe'
import { Said, When } from '../bits'
import { ExternalLinkIcon } from '../icons'
import { failedAnswers, suggestionAnswers } from '../../model/answers'
import { AnswerButtons, type AnswerContext } from './Answers'
import { Badge } from '../ui/kit'
import { useAdvanced } from '../../lib/prefs'
import { spaced } from '../../model/words'

/** How many items of a long list show before "N more". */
const SHOWN = 3

/** With `answers`, each failed issue Needs you doesn't list and each suggestion has its one-click answers. */
export function ProblemDetails({ view, answers }: { view: ProblemView; answers?: AnswerContext }) {
  return (
    <>
      {view.tended.length ? (
        <>
          <h4 className="section-title">
            What it did by itself <span className="section-hint">{plural(view.tended.length, 'tending round')}</span>
          </h4>
          <Clipped
            className="problem-list problem-issues problem-tended"
            items={view.tended.map((t) => (
              <li key={t.round}>
                <span className="mono">Round {t.round}</span>
                {t.summary ? <span className="problem-issue-title"> {t.summary}</span> : null}
                {t.answers.map((a) => (
                  <div key={a.label} className="field-hint">
                    {a.url ? (
                      <a href={a.url} target="_blank" rel="noreferrer">
                        {a.label}
                      </a>
                    ) : (
                      <span className="mono">{a.label}</span>
                    )}{' '}
                    {a.text}
                  </div>
                ))}
              </li>
            ))}
          />
        </>
      ) : null}
      {view.choices.length ? (
        <>
          <h4 className="section-title">Choices in the last round</h4>
          <Clipped
            items={view.choices.map((c) => (
              <li key={c}>{c}</li>
            ))}
            className="bullets problem-list"
          />
        </>
      ) : null}
      {view.issues.length ? (
        <>
          <h4 className="section-title">
            Issues <span className="section-hint">{view.issues.length}</span>
          </h4>
          <Clipped
            className="problem-list problem-issues"
            items={view.issues.map((i) => {
              const label = `${i.repository}#${i.number}`
              return (
                <li key={label}>
                  {i.url ? (
                    <a href={i.url} target="_blank" rel="noreferrer">
                      {label}
                    </a>
                  ) : (
                    <span className="mono">{label}</span>
                  )}
                  {i.title ? <span className="problem-issue-title"> {i.title}</span> : null}
                  {i.failed ? (
                    <Badge tone="error" className="problem-issue-failed" title="Handed back to a person">
                      failed
                    </Badge>
                  ) : null}
                </li>
              )
            })}
          />
        </>
      ) : null}
      {view.failedWaiting ? (
        <>
          <h4 className="section-title">Failed issues ({view.failedWaiting})</h4>
          <Clipped
            className="problem-list problem-issues problem-failed"
            items={view.failed.map((f) => {
              const label = `${f.unit} #${f.number}`
              return (
                <li key={label}>
                  {f.url ? (
                    <a href={f.url} target="_blank" rel="noreferrer">
                      {label}
                    </a>
                  ) : (
                    <span className="mono">{label}</span>
                  )}
                  {f.title ? <span className="problem-issue-title"> {f.title}</span> : null}
                  <div className="problem-failed-reason">{f.reason}</div>
                  {f.note ? <div className="field-hint">{f.note}</div> : null}
                  {answers && !f.asked ? (
                    <AnswerButtons context={answers} label={label} answers={failedAnswers(f)} />
                  ) : null}
                </li>
              )
            })}
          />
          {view.failedWaiting > view.failed.length ? (
            <p className="field-hint">{view.failedWaiting - view.failed.length} more wait than are listed here.</p>
          ) : null}
          <p className="field-hint">{view.failedHint}</p>
        </>
      ) : null}
      {view.suggestionsWaiting ? (
        <>
          <h4 className="section-title">Reviewer suggestions ({view.suggestionsWaiting})</h4>
          <Clipped
            className="problem-list problem-issues"
            items={view.suggestions.map((g) => {
              const label = `${g.unit} #${g.number}`
              return (
                <li key={label}>
                  {g.url ? (
                    <a href={g.url} target="_blank" rel="noreferrer">
                      {label}
                    </a>
                  ) : (
                    <span className="mono">{label}</span>
                  )}
                  {g.title ? <span className="problem-issue-title"> {g.title}</span> : null}
                  {answers ? <AnswerButtons context={answers} label={label} answers={suggestionAnswers(g)} /> : null}
                </li>
              )
            })}
          />
          {view.suggestionsWaiting > view.suggestions.length ? (
            <p className="field-hint">
              {view.suggestionsWaiting - view.suggestions.length} more wait than are listed here.
            </p>
          ) : null}
          <p className="field-hint">
            {answers ? 'Take or skip each with a button, or answer' : 'Answer'} in a prompt, such as "take the
            input-safety ones, skip the rest".
          </p>
        </>
      ) : null}
      {view.apps.length ? (
        <>
          <h4 className="section-title">
            Releases <span className="section-hint">{view.apps.length}</span>
          </h4>
          <Clipped
            className="problem-list problem-apps"
            items={view.apps.map((a) => (
              <AppLine key={a.unit} app={a} />
            ))}
          />
        </>
      ) : null}
      <Requests view={view} />
    </>
  )
}

/**
 * The GitHub issues the Problem takes as requests, each with how far it got,
 * and why it can't read or answer them while it can't.
 */
function Requests({ view }: { view: ProblemView }) {
  const { list, waiting, taking, failure, fromSources } = view.requests
  const [advanced] = useAdvanced()
  if (!taking && !list.length && !failure) return null
  // "from GitHub" while GitHub is the only place it takes them from.
  const title = fromSources || list.some((r) => r.source) ? 'Requests' : 'Requests from GitHub'
  return (
    <section aria-label={title}>
      <h4 className="section-title">
        {title} <span className="section-hint">{waiting ? `${waiting} open` : 'none open'}</span>
      </h4>
      {failure ? (
        <div className="problem-note problem-note-error" role="status">
          <strong>It can’t read or answer requests{advanced ? ` (${failure.reason})` : ''}.</strong>{' '}
          <Said text={failure.message} />
        </div>
      ) : null}
      {list.length ? (
        <Clipped
          className="problem-list problem-apps problem-requests"
          items={list.map((r) => (
            <RequestLine key={r.key} request={r} />
          ))}
        />
      ) : (
        <p className="field-hint">
          {fromSources
            ? 'No open request: an issue of an author it allows, in a repository it takes requests from, or an item with the label of a request source, shows here.'
            : 'No open request: an issue of an author it allows, in a repository it takes requests from, shows here.'}
        </p>
      )}
      {waiting > list.length ? (
        <p className="field-hint">{waiting - list.length} more wait than are listed here.</p>
      ) : null}
    </section>
  )
}

/** A request: its issue or item, title and author (when it names one), its stage and what happened to it. */
function RequestLine({ request: r }: { request: RequestView }) {
  return (
    <li className="problem-app problem-request">
      <div className="problem-app-head">
        {r.url ? (
          <a
            className="mono"
            href={r.url}
            target="_blank"
            rel="noreferrer"
            title={r.source ? `Item ${r.label} on its tracker` : `Issue ${r.label} on GitHub`}
          >
            {r.label} <ExternalLinkIcon size={11} />
          </a>
        ) : (
          <span className="mono">{r.label}</span>
        )}
        <Badge tone={r.tone}>{r.stageLabel}</Badge>
        <span className="problem-issue-title">
          {r.title} {r.author ? <span className="section-hint">by {r.author}</span> : null}
        </span>
      </div>
      <p className="problem-app-message">{r.detail}</p>
    </li>
  )
}

/** An app of the Problem: releases on or off, its latest release and where it was published. */
function AppLine({ app }: { app: ProblemAppView }) {
  const now = useNow()
  return (
    <li className="problem-app">
      <div className="problem-app-head">
        <span className="mono">{app.unit}</span>
        <Badge tone={app.tone}>{app.label}</Badge>
        {app.release ? (
          <span className="problem-app-release">
            {app.release.url ? (
              <a href={app.release.url} target="_blank" rel="noreferrer" title={`Release ${app.release.tag} on Gitea`}>
                {app.release.tag}
              </a>
            ) : (
              <span className="mono">{app.release.tag}</span>
            )}
            {app.release.time ? (
              <span className="problem-issue-title">
                {' '}
                <When at={app.release.time} />
              </span>
            ) : null}
          </span>
        ) : null}
        {app.nextRelease ? (
          <span className="problem-app-next" title="What the next cut of the app's release cadence ships, and when">
            {describeNextRelease(app.nextRelease, new Date(now))}
          </span>
        ) : null}
        {app.publishedURL ? (
          <a
            className="problem-app-published"
            href={app.publishedURL}
            target="_blank"
            rel="noreferrer"
            title={`Release ${app.release?.tag ?? ''} on GitHub`}
          >
            {app.publishTo ?? 'GitHub'} <ExternalLinkIcon size={11} />
          </a>
        ) : app.publishTo ? (
          <span className="problem-app-published" title="Where its releases are published">
            to {app.publishTo}
          </span>
        ) : null}
        {app.parallel ? (
          <span className="problem-app-parallel" title="How many issues its crew works on at once">
            {app.parallel}
          </span>
        ) : null}
      </div>
      <p className="problem-app-message">
        <Said text={app.message} />
      </p>
      {app.module ? (
        <p className="problem-app-module">
          Go module <Badge tone={app.module.tone}>{spaced(app.module.state)}</Badge>
          {app.module.path ? <span className="mono"> {app.module.path}</span> : null}
          {app.module.message ? (
            <span className="muted">
              {' '}
              · <Said text={app.module.message} />
            </span>
          ) : null}
        </p>
      ) : null}
    </li>
  )
}

/** A list that shows its first few items and folds the rest behind "N more". */
export function Clipped({
  items,
  className,
  shown = SHOWN,
}: {
  items: ReactNode[]
  className: string
  shown?: number
}) {
  // Folding away a single item saves nothing.
  if (items.length <= shown + 1) return <ul className={className}>{items}</ul>
  return (
    <>
      <ul className={className}>{items.slice(0, shown)}</ul>
      <details className="problem-more">
        <summary>{items.length - shown} more</summary>
        <ul className={className}>{items.slice(shown)}</ul>
      </details>
    </>
  )
}
