// The idea owner's app page (docs/plans/done/ui-v2-roles.md, step 4, #570; Figma
// page "UX v2 · Intent first", section 07, frame App page): today's Problem
// page told as a story, in the product's words, with no kind name, condition
// or field outside Advanced (D1). The head says what the app does now, what
// that means and what comes next (model/story.ts), its cost so far, and offers
// Pause or Resume. The first tab, Story, pins the decision that waits on the
// owner (model/decisions.ts), the planner's question first, then the one
// prompt field that answers the planner and asks for a change alike, then the
// story so far: its rounds in words. Parts of your app (the Units tab), What
// thopus knows (the Context tab) and Settings (where it goes, autopilot,
// parallel, budgets and publishing) are tabs of their own, so the first holds six controls at most.
//
// With Advanced mode on, the Problem's full page shows instead (ProblemPage).

import { useContext, useMemo, useState, type ReactNode } from 'react'
import type { ProblemWriter } from '../../k8s/problems'
import type { StoryData, Trouble } from '../../k8s/sources'
import type { Problem } from '../../k8s/types'
import { hrefFor, SessionContext, UrlContext } from '../../lib/hooks'
import { canWrite } from '../../k8s/session'
import { CantAct, SetUpLink } from '../WhoActs'
import { decisions as decisionsOf, type Decision } from '../../model/decisions'
import { describeNeedsYou, describeProblem, pauseAction, type ProblemView } from '../../model/problem'
import { adoptedPart, adoptionStage } from '../../model/adoption'
import { appStory, asksAdoption, type AppStory } from '../../model/story'
import { repositoryGroups, unitsOf } from '../../model/units'
import { capitalized, KIND_WORDS, WORDS } from '../../model/words'
import { ActorChip, Badge, Button, ButtonLink } from '../ui/kit'
import { Tabs } from '../ui/Tabs'
import { placeUrl } from '../needItem'
import { ContextTab } from '../problems/ContextTab'
import { ProblemSettings } from '../problems/ProblemSettings'
import { ProblemUnits } from '../problems/ProblemUnits'
import { FormError, PromptForm } from '../problems/PromptForm'
import { DeclinedTemplate, TemplateWay } from '../problems/AnswerTemplate'
import { RequestButtons } from '../problems/RequestButtons'
import { writeError, type WriteError } from '../problems/errors'
import { ExternalLinkIcon, PauseIcon, PlayIcon } from '../icons'
import type { AppPlan } from './appPlan'
import { pageHref } from './links'
import { plannerLimit } from './rows'
import '../apps.css'
import '../problems.css'

const APP = KIND_WORDS.Problem
const PART = KIND_WORDS.Unit

/** The app page's tabs: their ids are the Problem page's, so its links (otab=units, otab=context) still open them. */
const APP_TABS = {
  overview: 'Story',
  units: `${capitalized(PART.many)} of your ${APP.one}`,
  context: 'What thopus knows',
  settings: 'Settings',
} as const

/** How many rounds the story tells before it counts the rest. */
const ROUNDS_SHOWN = 5

export function AppPage({
  problem,
  data,
  decisions,
  writer,
  sessionTroubles = [],
  shipped,
  goes,
  waits,
  planned,
  adoption,
  crews,
  releases,
  requests,
  written,
  remove,
}: {
  problem: Problem
  /** The project's story: its decisions, parts, work and sessions. */
  data: StoryData
  /** Every decision, the list Decisions shows (#569); unset, the project's own, worked out from `data`. */
  decisions?: Decision[]
  writer: ProblemWriter
  /** Why the sessions can't be read, if they can't: its parts then say nothing of who works on them. */
  sessionTroubles?: Trouble[]
  /**
   * What is live (#573, Shipped's LiveNow): drawn on the Story tab between
   * what waits on the owner and the story so far, in sentences only.
   */
  shipped?: ReactNode
  /** Where it goes (#994, WhereItGoes): the first of its settings. */
  goes?: ReactNode
  /** What waits for a person (#994, WhatWaits), after it. */
  waits?: ReactNode
  /** A round that a person's own AI plans, and who plans it (#962). */
  planned?: AppPlan
  /** The repository it was made from (#994, Adoption): what a person does next leads its story. */
  adoption?: ReactNode
  /** Its crews (#994, AppCrews), after that. */
  crews?: ReactNode
  /** Its releases on GitHub (#1046, ReleasesToGitHub), after its settings. */
  releases?: ReactNode
  /** Linear and Jira as a source of requests (#994, RequestSources), after its settings. */
  requests?: ReactNode
  /** How its code is written (#994, HowWritten), after them. */
  written?: ReactNode
  /** Its removal (#994, RemoveApp), the last of its settings, and the only thing once it is going. */
  remove?: ReactNode
}) {
  const ns = problem.metadata.namespace ?? ''
  const own = useMemo(() => (decisions ? undefined : decisionsOf(data)), [decisions, data])
  const all = decisions ?? own ?? []
  const story = appStory(problem, { decisions: all, units: data.units, tasks: data.tasks, agents: data.agents })
  const view = describeProblem(problem, plannerLimit(data.agents, problem))
  const groups = useMemo(
    () => repositoryGroups(problem, data.units, data.sessions),
    [problem, data.units, data.sessions],
  )
  const parts = useMemo(() => unitsOf(problem, data.units), [problem, data.units])
  // One from a repository has a crew to steer, though no planner (#1046), unless its part was never made or is gone.
  const stage = adoptionStage(problem, adoptedPart(problem, data.units))
  const steers = story.steerable || (stage !== undefined && stage !== 'taken' && stage !== 'removed')
  const known = Math.max(problem.status?.contextFiles ?? 0, problem.status?.context?.length ?? 0)
  const [error, setError] = useState<WriteError>()
  // The graph's selected node is the address's node=, so a part's page can link to it.
  const url = useContext(UrlContext)
  const partHref = (u: string) => pageHref(ns, 'Unit', u)
  const label = `${capitalized(APP.one)} ${story.title}`
  return (
    <div className="shell-page object-page app-page">
      <section className="object-main" aria-label={label}>
        <div className="app-head">
          <div className="app-head-row">
            <h1 className="object-heading">{story.title}</h1>
            {steers && !story.removing ? (
              <PauseToggle namespace={ns} view={view} title={story.title} writer={writer} onError={setError} />
            ) : null}
          </div>
          <p className={`app-status app-status-${story.tone}`} role="status">
            <strong>{story.now}</strong>
            {/* The planner's question, or the setup fault, is pinned below word for word: the head doesn't say it twice. */}
            {story.pinned?.setup || (story.pinned?.kind === 'question' && view.needsInput) ? null : <> {story.means}</>}
          </p>
          <p className={story.yours ? 'app-next app-next-yours' : 'app-next'}>
            <span className="app-card-label">Next</span> {story.next}
          </p>
          <p className="app-cost">{story.cost}</p>
          {error ? <FormError error={error} /> : null}
        </div>
        <Tabs
          className="object-tabs"
          label={label}
          syncUrl
          urlKey="otab"
          keepMounted
          tabs={[
            {
              id: 'overview',
              label: APP_TABS.overview,
              panel: <StoryTab {...{ story, view, problem, writer, shipped, planned, adoption }} />,
            },
            {
              id: 'units',
              label: APP_TABS.units,
              count: parts.length,
              panel: (
                <ProblemUnits
                  groups={groups}
                  handWritten={view.handWritten}
                  adopts={view.adopts}
                  sessionTroubles={sessionTroubles}
                  unitHref={partHref}
                  onContext={(u) => url?.[1]({ otab: 'context', node: `unit:${u}` }, true)}
                />
              ),
            },
            {
              id: 'context',
              label: APP_TABS.context,
              count: known,
              panel: (
                <ContextTab
                  problem={problem}
                  units={parts}
                  writer={writer}
                  selected={url?.[0].node}
                  onSelect={(id) => url?.[1]({ node: id }, true)}
                  unitHref={partHref}
                />
              ),
            },
            {
              id: 'settings',
              label: APP_TABS.settings,
              panel: story.removing ? (
                <div className="app-settings">{remove}</div>
              ) : (
                <div className="app-settings">
                  {goes}
                  {waits}
                  {planned?.setting}
                  {crews}
                  {steers ? (
                    <ProblemSettings problem={problem} writer={writer} app={story.title} />
                  ) : (
                    <section className="panel" aria-label={`Settings of ${story.title}`}>
                      <p className="panel-text">
                        {story.adopts
                          ? 'It has no part, so there is nothing to set.'
                          : 'It is written by hand, so it has no planner to set.'}
                      </p>
                    </section>
                  )}
                  {releases}
                  {requests}
                  {written}
                  {remove}
                </div>
              ),
            },
          ]}
        />
      </section>
    </div>
  )
}

/** Pause or Resume, the head's one control: a paused app starts nothing new; what runs finishes. */
function PauseToggle({
  namespace,
  view,
  title,
  writer,
  onError,
}: {
  namespace: string
  view: ProblemView
  title: string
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
      className="app-pause"
      icon={action.paused ? <PauseIcon size={14} /> : <PlayIcon size={14} />}
      aria-label={`${action.label} ${title}`}
      title={action.paused ? 'It starts nothing new; work already running finishes.' : 'It goes on where it stopped.'}
      loading={sending}
      onClick={() => void click()}
    >
      {action.label}
    </Button>
  )
}

/** The first tab: what waits on the owner, the one prompt field, then the story so far. */
function StoryTab({
  story,
  view,
  problem,
  writer,
  shipped,
  planned,
  adoption,
}: {
  story: AppStory
  view: ProblemView
  problem: Problem
  writer: ProblemWriter
  shipped?: ReactNode
  planned?: AppPlan
  adoption?: ReactNode
}) {
  const ns = problem.metadata.namespace ?? ''
  // A plan that waits is decided right here, above everything else (#962).
  // So is what an app made from a repository asks next (#994).
  const shownAbove =
    story.pinned && ((story.pinned.kind === 'planReview' && planned?.waits) || (asksAdoption(story.pinned) && adoption))
  const pinned = shownAbove ? undefined : story.pinned
  const question = pinned?.kind === 'question' ? view.needsInput : undefined
  // Nothing typed fixes the setup: no prompt field until it is fixed (#919). Nor while a plan waits: what should
  // change goes to that plan, beside Approve, and a prompt would only wait for the round after it (#962).
  const planWaits = planned?.plan?.stage === 'review' || planned?.plan?.stage === 'moved'
  const prompt =
    story.steerable && !story.setupFault && !story.removing && !planWaits ? (
      <PromptForm
        namespace={ns}
        name={view.name}
        writer={writer}
        needsInput={Boolean(view.needsInput)}
        round={view.round}
        paused={view.paused}
        app={story.title}
      />
    ) : null
  const earlier = story.rounds.length - ROUNDS_SHOWN
  return (
    <div className="app-story">
      {planned?.waits}
      {adoption}
      {shownAbove && story.waiting > 1 ? (
        <p className="field-hint">
          <a href={hrefFor(DECISIONS)}>
            All {story.waiting} {WORDS.decisions.toLowerCase()}
          </a>
        </p>
      ) : null}
      {pinned ? (
        <section className="app-pinned" aria-label="Waits on you">
          <header className="problem-callout-head">
            {question ? <ActorChip actor="agent" name="planner" /> : null}
            <span className="problem-callout-over">
              {question ? 'The planner asks' : pinned.setup ? 'Its setup needs a fix' : 'Waits on you'}
            </span>
            {story.waiting > 1 ? (
              <a className="app-pinned-all" href={hrefFor(DECISIONS)}>
                All {story.waiting} {WORDS.decisions.toLowerCase()}
              </a>
            ) : null}
          </header>
          {question || pinned.setup ? (
            <>
              <p className="problem-callout-question">{question ?? view.setupFault}</p>
              {pinned.setup ? <SetUpLink /> : null}
            </>
          ) : (
            <PinnedDecision decision={pinned} problem={problem} view={view} writer={writer} />
          )}
          {/* The planner's question is answered right here, in the one prompt field. */}
          {question ? prompt : null}
        </section>
      ) : null}

      {prompt && !question ? (
        <section className="panel problem-card-panel app-ask" aria-label="Ask for a change">
          <header className="problem-panel-head">
            <h2 className="problem-panel-title">Ask for a change</h2>
            <span className="problem-panel-hint">
              {pinned && answeredHere(pinned, problem) ? 'or answer what waits on you' : 'in your own words'}
            </span>
          </header>
          {prompt}
        </section>
      ) : null}

      {planned?.by}
      {story.removing ? null : <DeclinedTemplate problem={problem} writer={writer} />}

      {/* What is live (#573): Shipped's LiveNow, sentences only. */}
      {shipped}

      <section className="panel problem-card-panel app-so-far" aria-label="The story so far">
        <header className="problem-panel-head">
          <h2 className="problem-panel-title">The story so far</h2>
        </header>
        {story.rounds.length ? (
          <ol className="app-rounds">
            {story.rounds.slice(0, ROUNDS_SHOWN).map((r) => (
              <li key={r.round} className={`app-round app-round-${r.tone}`}>
                {r.line}
              </li>
            ))}
          </ol>
        ) : (
          <p className="problem-panel-empty">
            {story.adopts
              ? 'It has no planner: its issues and pull requests tell its story, in its repository.'
              : !story.steerable
                ? 'It is written by hand: no planner tells its story.'
                : view.round
                  ? `${view.round} ${view.round === 1 ? 'round' : 'rounds'} so far; thopus kept no account of them.`
                  : 'No round yet: the first starts by itself, and the planner says here what it did.'}
          </p>
        )}
        {earlier > 0 ? <p className="field-hint">And {earlier} earlier rounds.</p> : null}
        {story.idea ? (
          <p className="app-idea">
            <span className="app-card-label">Your idea</span> {story.idea}
          </p>
        ) : null}
      </section>
    </div>
  )
}

/** Decisions, the approver's home, where every decision is listed (#569). */
const DECISIONS = {
  area: 'decisions' as const,
  ns: undefined,
  kind: undefined,
  name: undefined,
  otab: undefined,
  node: undefined,
}

/** Whether a decision is answered on this page, in its prompt field: one about the app itself. */
function answeredHere(d: Decision, problem: Problem): boolean {
  const to = d.place.to
  return 'page' in to && to.page.kind === 'Problem' && to.page.name === problem.metadata.name
}

/**
 * A decision other than the planner's question: what waits, what it is
 * decided from, and its one action: a request's Accept and Decline, a link to
 * the page where it is decided, or the prompt field below.
 */
function PinnedDecision({
  decision,
  problem,
  view,
  writer,
}: {
  decision: Decision
  problem: Problem
  view: ProblemView
  writer: ProblemWriter
}) {
  const here = answeredHere(decision, problem)
  // A request is answered with Accept or Decline, a setting: only with the UI's actions on (#163).
  const can = canWrite(useContext(SessionContext), 'setting')
  const asked = decision.kind === 'request' ? requestOf(decision, problem) : undefined
  const request = can === 'act' ? asked : undefined
  const link = request ? undefined : decision.evidence.links[0]
  return (
    <div className="app-decision">
      <p className="problem-callout-question">
        {decision.risk === 'production' ? (
          <Badge tone="error" className="app-risk">
            Production
          </Badge>
        ) : null}
        {decision.title}
      </p>
      {decision.evidence.fields.length ? (
        <dl className="app-evidence">
          {decision.evidence.fields.slice(0, 2).map((f) => (
            <div key={f.label}>
              <dt>{f.label}</dt>
              <dd>{f.value}</dd>
            </div>
          ))}
        </dl>
      ) : null}
      {link ? (
        <p>
          <a href={link.url} target="_blank" rel="noreferrer">
            {link.label} <ExternalLinkIcon size={11} />
          </a>
        </p>
      ) : null}
      {request ? (
        <RequestButtons
          namespace={problem.metadata.namespace ?? ''}
          name={problem.metadata.name}
          writer={writer}
          releases={view.releases}
          requestSources={view.requestSources}
          resourceVersion={view.resourceVersion}
          request={request.request!}
          label={request.label}
          settled={
            'source' in request.request!
              ? view.requests.settledSources[request.request.source]
              : view.requests.settled[request.request!.repository.toLowerCase()]
          }
        />
      ) : asked ? (
        <CantAct can={can === 'signIn' ? 'signIn' : 'off'} what="accept or decline it" />
      ) : decision.kind === 'template' ? (
        <TemplateWay
          namespace={problem.metadata.namespace ?? ''}
          name={problem.metadata.name}
          digest={decision.templateAnswer?.digest}
          writer={writer}
        />
      ) : here && decision.done.inUI?.needsActions ? (
        // The budget: raised in the Settings tab of this page.
        <p>
          <ButtonLink variant="secondary" size="s" href={hrefFor({ otab: 'settings' })}>
            {decision.done.inUI.label}
          </ButtonLink>
        </p>
      ) : here ? (
        <p className="field-hint">Answer in the field below, such as “do what you suggest”; the next round takes it.</p>
      ) : (
        <p>
          <ButtonLink variant="secondary" size="s" href={hrefFor(placeUrl(decision.place.to))}>
            {decision.verb}
          </ButtonLink>
          <span className="field-hint">
            {' '}
            {decision.done.inUI?.needsActions ? 'on its page' : decision.done.elsewhere}
          </span>
        </p>
      )}
    </div>
  )
}

/** The request a request decision is about, as the Problem's own list says it. */
function requestOf(decision: Decision, problem: Problem) {
  const status = problem.status ?? {}
  const entry = (status.needsYou ?? []).find((e) => e.kind === 'Request' && decision.key.endsWith(`|Request|${e.name}`))
  if (!entry) return undefined
  const view = describeNeedsYou(entry, status)
  return view.request ? view : undefined
}
