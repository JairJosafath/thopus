// The Problems of a project (docs/plans/done/ui-shell.md, step 2): a card that opens
// the New problem modal to describe a new app, and a compact card per Problem (its
// name, phase, what it waits for, cost and latest round) that opens its page
// in the drawer. The page shows what the planner made of it, a field to steer
// it with a prompt and a button to pause or resume it. These are the UI's three
// writes when actions are off; the CRD decides what is accepted.

import { useState, type ReactNode } from 'react'
import type { ProblemWriter } from '../k8s/problems'
import type { Trouble } from '../k8s/sources'
import type { Agent, Problem } from '../k8s/types'
import { appDecisions, decisions as decisionsOf, type Decision } from '../model/decisions'
import {
  describeProblem,
  pauseAction,
  pauseRunsAction,
  sortProblems,
  SETUP_FIX,
  type ProblemView,
} from '../model/problem'
import { When } from './bits'
import { ChevronDownIcon, ExternalLinkIcon, LoaderIcon, PauseIcon, PlusIcon } from './icons'
import { PanelState } from './PanelState'
import { plannerLimit } from './objects/rows'
import { ProblemDetails } from './problems/ProblemDetails'
import { PromptForm } from './problems/PromptForm'
import { writeError, type WriteError } from './problems/errors'
import { AnswerButtons, type AnswerContext } from './problems/Answers'
import { TemplateWay } from './problems/AnswerTemplate'
import { SetUpLink } from './WhoActs'
import { RequestButtons } from './problems/RequestButtons'
import { failedAnswers } from '../model/answers'
import { pageHref as objectHref } from './objects/links'
import './problems.css'
import { ActorChip, Badge, Button } from './ui/kit'
import { buttonClass } from './ui/kitClasses'
import { Menu } from './ui/Menu'
import { capitalized, KIND_WORDS, WORDS } from '../model/words'

export function Problems({
  problems,
  canCreate,
  onNewProblem,
  agents = [],
  pageHref,
  loaded = true,
  troubles,
  decisions,
}: {
  problems: Problem[]
  /**
   * What waits on a person in the project (decisions.ts, #568), so a card
   * counts what Needs you counts for its app; unset, the Problems' own.
   */
  decisions?: Decision[]
  /** The Problems and the Project have loaded; unset where the caller waits for them. */
  loaded?: boolean
  /** The failed reads of Problems and the Project. */
  troubles?: Trouble[]
  /** Each Problem's object page. */
  pageHref: (name: string) => string
  /** The namespace's Agents, for each planner's sessionTokenLimit. */
  agents?: Agent[]
  /** False when the namespace holds no Project: the server makes no Problem there. */
  canCreate: boolean
  /** Opens the New problem modal (the form in problems/NewProblem.tsx). */
  onNewProblem?: () => void
}) {
  if (loaded && !troubles?.length && !canCreate && !problems.length) return null
  const sorted = sortProblems(problems)
  const waiting = decisions ?? decisionsOf({ problems, units: [], crews: [], tasks: [] })
  return (
    <section className="shell-page problems" aria-labelledby="problems-title">
      <header className="area-head">
        <div>
          {/* Apps, in every role (#572, D1): a Problem is an app, a Unit a part of it. */}
          <h1 className="area-title" id="problems-title">
            {capitalized(KIND_WORDS.Problem.many)}
          </h1>
          <p className="area-caption">
            Describe an app in plain words. A planner agent turns it into parts, crews and issues, round by round; open
            an app to steer it with a prompt, or to pause or resume it. Those, and creating an app, are the only changes
            this page can make.
          </p>
        </div>
      </header>
      <PanelState loaded={loaded} troubles={troubles} loading="Loading the apps…">
        <ul className="problems-grid">
          {canCreate ? (
            <li className="panel problem-new">
              <h2 className="panel-title small-title">Describe an app</h2>
              <p className="panel-caption">
                What is it for, and who uses it? A planner agent turns it into parts, crews and issues.
              </p>
              <Button className="problem-new-open" onClick={onNewProblem} disabled={!onNewProblem}>
                <PlusIcon size={16} /> {WORDS.newApp}
              </Button>
            </li>
          ) : null}
          {sorted.map((b) => (
            <ProblemCard
              key={b.metadata.uid ?? b.metadata.name}
              problem={b}
              plannerLimit={plannerLimit(agents, b)}
              href={pageHref(b.metadata.name)}
              waiting={appDecisions(waiting, b.metadata.namespace ?? '', b.metadata.name).length}
            />
          ))}
        </ul>
      </PanelState>
    </section>
  )
}

/**
 * A Problem in a few lines: its name and phase, its idea, what it waits for,
 * its round and cost, and its latest round's summary cut short. The whole
 * card is a link to its page, which opens in the drawer.
 */
function ProblemCard({
  problem,
  plannerLimit,
  href,
  waiting,
}: {
  problem: Problem
  plannerLimit?: number
  /** How many decisions of its app wait on a person. */
  waiting: number
  /** The Problem's page. */
  href: string
}) {
  const view = describeProblem(problem, plannerLimit)
  const latest = view.rounds[0]
  const waits = waitsFor(view, waiting)
  return (
    <li className={`problem-card tone-${view.phase.tone}`}>
      {/* The card's text names the link (WCAG 2.5.3, label in name); what isn't shown, that it is a Problem, is
          said for a screen reader, so the name starts "Problem <name> <phase>". */}
      <a className="panel problem-card-link" href={href}>
        <span className="problem-card-head">
          <span className="visually-hidden">App </span>
          <span className="problem-card-name mono">{view.name}</span>
          <Badge tone={view.phase.tone} title={view.phase.explanation}>
            {view.phase.label}
          </Badge>
        </span>
        <span className="problem-card-idea" title={view.idea}>
          {view.idea}
        </span>
        {waits ? <span className={`problem-card-waits problem-card-waits-${waits.tone}`}>{waits.text}</span> : null}
        <span className="problem-card-meta">
          {view.round
            ? `Round ${view.round}`
            : view.adopts
              ? 'From a repository'
              : view.handWritten
                ? 'Hand-written'
                : 'No round yet'}
          {view.usage?.cost ? (
            <>
              <span className="sep">·</span>
              <span title="What planning cost over all rounds">{view.usage.cost}</span>
            </>
          ) : null}
          <span className="sep">·</span>
          <span title={view.autopilot.explanation}>{view.autopilot.label}</span>
          {problem.metadata.creationTimestamp ? (
            <>
              <span className="sep">·</span>
              <span title={problem.metadata.creationTimestamp}>
                created <When at={problem.metadata.creationTimestamp} />
              </span>
            </>
          ) : null}
        </span>
        {latest?.summary ? (
          <span className="problem-card-round" title={latest.summary}>
            <strong>
              Round {latest.round}
              {latest.outcome ? ` · ${latest.outcome}` : ''}:
            </strong>{' '}
            {latest.summary}
          </span>
        ) : null}
      </a>
    </li>
  )
}

/**
 * What a Problem waits for, in a line: a person, its pause, or a failed round;
 * nothing while it gets on. The count is its app's decisions, as Needs you
 * counts them (#568), a setup fault or the planner's question first when it has one.
 */
function waitsFor(view: ProblemView, waiting: number): { text: string; tone: 'waiting' | 'error' } | undefined {
  if (view.paused) return { text: view.pausedNote ?? 'Paused', tone: 'waiting' }
  if (view.setupFault)
    return {
      text: `${waiting > 1 ? `${waiting} waiting for you, first its` : 'Its'} setup needs a fix: ${view.setupFault}`,
      tone: 'waiting',
    }
  if (view.needsInput && waiting <= 1) return { text: `Waits for your answer: ${view.needsInput}`, tone: 'waiting' }
  if (view.needsInput)
    return { text: `${waiting} waiting for you, first your answer: ${view.needsInput}`, tone: 'waiting' }
  if (waiting) return { text: `${waiting} waiting for you`, tone: 'waiting' }
  if (view.failure) return { text: `The last round failed: ${view.failure}`, tone: 'error' }
  return undefined
}

/**
 * The Problem page's main column below its head: why the last round failed,
 * what needs the person (the planner's question first, as a callout with the
 * prompt field to answer it), what the planner made of it, and, while
 * nothing is asked, the prompt field to steer it. With `answering` each item
 * that waits for the person has its one-click answers.
 */
export function ProblemBody({
  view,
  namespace,
  writer,
  answering = false,
  rounds,
}: {
  view: ProblemView
  namespace: string
  writer: ProblemWriter
  answering?: boolean
  /** Its rounds, drawn after what needs you. */
  rounds?: ReactNode
}) {
  const answers: AnswerContext | undefined = answering
    ? { namespace, name: view.name, writer, prompts: view.prompts, written: view.promptsWritten }
    : undefined
  // A hand-written Problem has no planner to steer: the API server refuses its prompts.
  // Nor does a prompt fix a setup fault (#919): no field until it is fixed.
  const prompt =
    view.handWritten || view.setupFault ? null : (
      <PromptForm
        namespace={namespace}
        name={view.name}
        writer={writer}
        needsInput={Boolean(view.needsInput)}
        round={view.round}
        paused={view.paused}
      />
    )
  return (
    <>
      {view.failure ? (
        <div className="problem-note problem-note-error">
          <strong>The last round failed.</strong> {view.failure}
        </div>
      ) : null}

      {view.wait ? (
        <div className="problem-note problem-note-progress">
          <strong>Nothing to do.</strong> {view.wait}
        </div>
      ) : null}

      {view.needsYou.length ? (
        <NeedsYouBox view={view} namespace={namespace} answers={answers} composer={view.needsInput ? prompt : null} />
      ) : null}

      {rounds}

      {hasDetails(view) ? (
        <section className="panel problem-card-panel problem" aria-label="What the planner made of it">
          <header className="problem-panel-head">
            <h2 className="problem-panel-title">What the planner made of it</h2>
          </header>
          <ProblemDetails view={view} answers={answers} />
        </section>
      ) : null}

      {prompt && !view.needsInput ? (
        <section className="panel problem-card-panel problem-steer" aria-label="Steer it">
          <header className="problem-panel-head">
            <h2 className="problem-panel-title">Steer it</h2>
            <span className="problem-panel-hint">a prompt for its planner</span>
          </header>
          {prompt}
        </section>
      ) : null}
    </>
  )
}

/** Whether ProblemDetails has anything to show. */
function hasDetails(view: ProblemView): boolean {
  const r = view.requests
  return Boolean(
    view.tended.length ||
    view.choices.length ||
    view.issues.length ||
    view.failedWaiting ||
    view.suggestionsWaiting ||
    view.apps.length ||
    r.taking ||
    r.list.length ||
    r.failure,
  )
}

/**
 * The Problem page's Pause control while it runs (the UX review's R-006):
 * one Pause menu whose two items say what each stops, pausing the Problem
 * (spec.paused: running Tasks finish) or it and its runs (spec.pauseRuns too).
 * A paused Problem shows its banner instead, with Resume.
 */
export function PauseMenu({
  namespace,
  view,
  writer,
  onError,
}: {
  namespace: string
  view: ProblemView
  writer: ProblemWriter
  onError: (error: WriteError | undefined) => void
}) {
  const [sending, setSending] = useState(false)
  const pause = pauseAction(view)
  const runs = pauseRunsAction(view.pauseRuns, 'problem')

  async function run(write: () => Promise<void>) {
    setSending(true)
    onError(undefined)
    try {
      await write()
    } catch (err) {
      onError(writeError(err))
    } finally {
      setSending(false)
    }
  }

  return (
    <Menu
      className="problem-pause"
      buttonClassName={buttonClass({ variant: 'secondary', size: 's', className: 'problem-pause-button' })}
      button={
        <>
          {sending ? <LoaderIcon className="button-spinner" /> : <PauseIcon size={14} />}
          {sending ? 'Pausing…' : pause.label}
          <ChevronDownIcon size={14} />
        </>
      }
      buttonLabel={`${pause.label} problem ${view.name}`}
      label={`Pause problem ${view.name}`}
      align="end"
      items={[
        {
          id: 'pause',
          label: pause.label,
          hint: 'No new rounds or Tasks; running Tasks finish.',
          onSelect: () => void run(() => writer.setPaused(namespace, view.name, pause.paused, view.pauseRuns)),
        },
        {
          id: 'pause-runs',
          label: runs.label,
          hint: 'Also stops its running Tasks at their next tool call, each saved to resume where it stopped.',
          onSelect: () => void run(() => writer.setPauseRuns(namespace, view.name, runs.pauseRuns)),
        },
      ]}
    />
  )
}

/**
 * A paused Problem's banner under its head (Figma's 10b): what still runs, in
 * the Paused condition's words, and Resume; with Pause runs or Resume runs
 * beside it, so its runs can be stopped or let go while it stays paused.
 */
export function PausedBanner({
  namespace,
  view,
  writer,
  onError,
}: {
  namespace: string
  view: ProblemView
  writer: ProblemWriter
  onError: (error: WriteError | undefined) => void
}) {
  return (
    <div className="problem-banner problem-paused" role="status">
      <PauseIcon size={16} className="problem-banner-icon" />
      <p className="problem-banner-text">
        {view.pausedNote ?? 'Paused: it starts no new round or Task.'}
        {view.pauseRuns ? ' Its running Tasks are paused too.' : ''}
      </p>
      <div className="problem-banner-actions">
        <PauseRunsButton namespace={namespace} view={view} writer={writer} onError={onError} />
        <PauseButton namespace={namespace} view={view} writer={writer} onError={onError} />
      </div>
    </div>
  )
}

/**
 * Pauses a running Problem or resumes a paused one by patching spec.paused, and
 * spec.pauseRuns when its runs are paused too; the card shows the API's refusal.
 */
export function PauseButton({
  namespace,
  view,
  writer,
  onError,
}: {
  namespace: string
  view: ProblemView
  writer: ProblemWriter
  onError: (error: WriteError | undefined) => void
}) {
  const [sending, setSending] = useState(false)
  const action = pauseAction(view)

  async function click() {
    setSending(true)
    onError(undefined)
    try {
      await writer.setPaused(namespace, view.name, action.paused, view.pauseRuns)
    } catch (err) {
      onError(writeError(err))
    } finally {
      setSending(false)
    }
  }

  return (
    <Button
      variant="secondary"
      size="s"
      title={action.explanation}
      aria-label={`${action.label} problem ${view.name}`}
      disabled={sending}
      onClick={click}
    >
      {sending ? (action.paused ? 'Pausing…' : 'Resuming…') : action.label}
    </Button>
  )
}

/**
 * Pauses the running Tasks of a Problem and its Crews at their next tool
 * boundary, or resumes them, by patching spec.pauseRuns (with spec.paused when
 * pausing); the card shows the API's refusal.
 */
export function PauseRunsButton({
  namespace,
  view,
  writer,
  onError,
}: {
  namespace: string
  view: ProblemView
  writer: ProblemWriter
  onError: (error: WriteError | undefined) => void
}) {
  const [sending, setSending] = useState(false)
  const action = pauseRunsAction(view.pauseRuns, 'problem')

  async function click() {
    setSending(true)
    onError(undefined)
    try {
      await writer.setPauseRuns(namespace, view.name, action.pauseRuns)
    } catch (err) {
      onError(writeError(err))
    } finally {
      setSending(false)
    }
  }

  return (
    <Button
      variant="secondary"
      size="s"
      title={action.explanation}
      aria-label={`${action.label} of problem ${view.name}`}
      aria-pressed={view.pauseRuns}
      disabled={sending}
      onClick={click}
    >
      {sending ? (action.pauseRuns ? 'Pausing runs…' : 'Resuming runs…') : action.label}
    </Button>
  )
}

/**
 * What only the person can decide, as a callout: a setup fault first, or the
 * planner's question with the prompt field to answer it (`composer`), then each other item
 * with what it would do and why.
 */
function NeedsYouBox({
  view,
  namespace,
  answers,
  composer,
}: {
  view: ProblemView
  namespace: string
  answers?: AnswerContext
  composer: ReactNode
}) {
  const asks = Boolean(view.needsInput)
  const setup = Boolean(view.setupFault)
  // The planner's question, or the setup fault, leads the callout; the list holds the rest.
  const items = view.needsYou.filter((n) => n.kind !== 'Input' && n.kind !== 'Setup')
  const prompted = items.some((n) => !n.request && !n.unit && n.kind !== 'Problem' && n.kind !== 'Template')
  const hint = [
    prompted
      ? answers && items.some((n) => n.issue)
        ? `Answer with a button, which adds a prompt saying so${setup ? '.' : ', or in a prompt of your own, such as "do what you suggest".'}`
        : setup
          ? 'Answer in a prompt once its setup is fixed.'
          : 'Answer in a prompt, such as "do what you suggest" or "close the CLI issue instead".'
      : '',
    items.some((n) => n.kind === 'Problem') ? 'A spent budget is raised in the app’s settings, not by a prompt.' : '',
    items.some((n) => n.unit) ? 'A Unit is settled on its page, which says what to do.' : '',
    items.some((n) => n.request)
      ? 'A request from GitHub or a tracker is answered by accepting or declining it, not by a prompt: its words reach the planner only once you said yes.'
      : '',
  ]
    .filter(Boolean)
    .join(' ')
  const input = view.needsYou.find((n) => n.kind === 'Input')
  return (
    <section
      className="problem-callout problem-needs-you"
      aria-label={asks ? 'The planner asks' : setup ? 'Its setup needs a fix' : 'Needs you'}
    >
      <header className="problem-callout-head">
        {asks ? (
          <>
            <ActorChip actor="agent" name="planner" />
            <span className="problem-callout-over">
              The planner asks{view.round ? ` · round ${view.round}` : ''}
              {input?.since ? (
                <>
                  {' · '}
                  <When at={input.since} />
                </>
              ) : null}
            </span>
          </>
        ) : (
          <span className="problem-callout-over">
            {setup ? 'Its setup needs a fix' : `Needs you · ${view.needsYouWaiting}`}
          </span>
        )}
      </header>
      {asks || setup ? <p className="problem-callout-question">{view.needsInput ?? view.setupFault}</p> : null}
      {setup ? (
        <>
          <p className="field-hint">{SETUP_FIX}</p>
          <SetUpLink />
        </>
      ) : null}
      {composer}
      {items.length ? (
        <>
          {asks || setup ? <h3 className="problem-callout-sub">Also waiting for you</h3> : null}
          <ul className="problem-list problem-issues problem-callout-items">
            {items.map((n) => (
              <li key={`${n.kind}|${n.label}`}>
                {/* The operator's question names the item already. */}
                <span>{n.question}</span>
                {n.url ? (
                  <>
                    {' '}
                    <a href={n.url} target="_blank" rel="noreferrer" title={n.label}>
                      open <ExternalLinkIcon size={11} />
                    </a>
                  </>
                ) : null}
                {n.unit ? (
                  <>
                    {' '}
                    <a href={objectHref(namespace, 'Unit', n.unit)} title={n.label}>
                      open the Unit
                    </a>
                  </>
                ) : null}
                {n.since ? (
                  <span className="section-hint" title={n.since}>
                    {' '}
                    · <When at={n.since} />
                  </span>
                ) : null}
                {n.recommend ? (
                  <div className="field-hint">
                    It would: {n.recommend}
                    {n.why ? ` — ${n.why}` : ''}
                  </div>
                ) : null}
                {answers && n.issue ? (
                  <AnswerButtons
                    context={answers}
                    label={n.label}
                    answers={failedAnswers(n.issue)}
                    recommended={n.recommended}
                  />
                ) : null}
                {n.kind === 'Template' ? (
                  <TemplateWay
                    namespace={namespace}
                    name={view.name}
                    digest={n.digest}
                    writer={answers?.writer}
                    read={n.read}
                  />
                ) : null}
                {answers && n.request ? (
                  <RequestButtons
                    namespace={answers.namespace}
                    name={answers.name}
                    writer={answers.writer}
                    releases={view.releases}
                    requestSources={view.requestSources}
                    resourceVersion={view.resourceVersion}
                    request={n.request}
                    label={n.label}
                    settled={
                      'source' in n.request
                        ? view.requests.settledSources[n.request.source]
                        : view.requests.settled[n.request.repository.toLowerCase()]
                    }
                  />
                ) : null}
              </li>
            ))}
          </ul>
        </>
      ) : null}
      {view.needsYouWaiting > view.needsYou.length ? (
        <p className="field-hint">{view.needsYouWaiting - view.needsYou.length} more wait than are listed here.</p>
      ) : null}
      {hint ? <p className="field-hint">{hint}</p> : null}
    </section>
  )
}
