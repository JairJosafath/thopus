// One list of what waits on a person (docs/plans/done/ui-v2-roles.md, step 2, #568).
// A Decision is one thing only a person settles, read from status alone, never
// from timing: the planner's question, a spec to review, a change its approval
// rules hold, a deploy to approve, a reviewer's suggestion, a failed issue, a
// learned preference, a reshape, a request from a tracker, and the troubles of
// a Unit, Task or Crew that a person fixes. Every view that counts what waits
// on a person reads this list (Decisions, the sidebar's count through
// needs.ts, an app's card and its page), so they give one count (audit
// finding 1).
//
// What a person reads (title, verb, where it is done, the evidence) is in
// product words; the condition's reason and message and any kubectl line are
// under `advanced`, for Advanced mode only (D1).

import type {
  Condition,
  Crew,
  DeployTarget,
  OpenCriterion,
  Problem,
  ProblemNeedsYou,
  Project,
  StandardFile,
  Task,
  Unit,
} from '../k8s/types'
import { findCondition } from '../k8s/types'
import { adoptedPart, adoptionStage, adoptionWords, repositoryOf } from './adoption'
import { failureAnswered } from './attention'
import { projectTodaySpend, todaySpend } from './dailyBudget'
import { approveCommand, deploysOf, tierOf, type DeployRow } from './deploys'
import { time } from './factory'
import { hasPage, STANDARD_FIX_REASONS, standardKeepCommand, standardTakeCommand, standardWaits } from './lifecycle'
import type { NeedKind, Place } from './needs'
import { compareText } from './order'
import { lateOffer, proposalSize, strangers } from './planOutside'
import { plannerLost, setupFaultOf, templateToRead } from './problem'
import { httpUrl } from './requests'
import { docs } from './versions'
import { capitalized, KIND_WORDS } from './words'

/** The product's words for a Problem and a Unit (words.ts). */
const APP = KIND_WORDS.Problem.one
const PART = KIND_WORDS.Unit.one

/** What kind of decision it is: what the person is asked to settle. */
export type DecisionKind =
  /** The planner asks the person something (NeedsInput, reason PlannerNeedsInput), or the Problem says only they decide and lists nothing. */
  | 'question'
  /** A plan that a person's own AI wrote waits for a person, or its offer waits for that AI for too long (#962). */
  | 'planReview'
  /** A Spec Task waits at its review point for a person's approval. */
  | 'specReview'
  /** A change its Crew's approval rules hold for a person. */
  | 'heldChange'
  /** A deploy waits for a person to approve its version. */
  | 'deploy'
  /** A reviewer's suggestion waits to be taken or skipped. */
  | 'suggestion'
  /** An issue handed back to a person: retry, close or wait. */
  | 'failedIssue'
  /** A preference the planner learned waits for a yes or a no. */
  | 'preference'
  /** A split, merge or move of a part waits for a yes. */
  | 'reshape'
  /** A template that an agent drafted, or that is from the shared list, waits for a yes: other agents would follow it. */
  | 'template'
  /** A request from a tracker waits to be accepted or declined. */
  | 'request'
  /** Something else the Problem's autopilot leaves to the person. */
  | 'problemItem'
  /** An app's setup, a part, a run, a release or the cluster in trouble that a person fixes. */
  | 'trouble'

/** The order Decisions' kinds are listed in, the approver's daily ones first. */
export const DECISION_KINDS: DecisionKind[] = [
  'question',
  'planReview',
  'specReview',
  'heldChange',
  'deploy',
  'suggestion',
  'failedIssue',
  'preference',
  'reshape',
  'template',
  'request',
  'problemItem',
  'trouble',
]

export interface Decision {
  /** Tells decisions apart: the resource's kind, namespace and name, then what is asked. */
  key: string
  kind: DecisionKind
  /** The project's namespace. */
  namespace: string
  /** The Problem (the app) it belongs to, when one does. */
  app?: string
  /** The resource it is about; its kind is for Advanced and for the page link, never shown as a word. */
  subject: { kind: NeedKind; name: string }
  /** What waits, as a heading in product words: "Approve v0.2.0 of Orders API for prod". */
  title: string
  /** What waits, after the resource's name, as Needs you's rows say it: "waits for your approval of v0.2.0 at prod". */
  phrase: string
  /** Since when, from status; unset when status says no time. */
  since?: string
  /** A production deploy looks different from routine (research note, principle: production looks different). */
  risk: 'production' | 'routine'
  /** What the person decides from: links to the Git host or a tracker, and fields the resources hold. */
  evidence: {
    links: { label: string; url: string }[]
    fields: { label: string; value: string }[]
    /** Lists the resources hold, such as a spec's acceptance criteria; set only when one has items. */
    lists?: { label: string; items: string[] }[]
  }
  /** The one primary action, as a verb: Answer, Review, Approve, Decide, Retry, Fix. */
  verb: string
  /**
   * Where it is done (decision 10): in the UI where a page can (`inUI`, which
   * may need the UI's actions on), else outside it, in words: the Git host, a
   * prompt, chat or a tracker. Never a command; that is under `advanced`.
   */
  done: {
    inUI?: { label: string; needsActions: boolean }
    elsewhere: string
    /** Where in the UI that is, when it isn't the place it is seen at (#935). */
    at?: Place
  }
  /** Where it is seen in the UI: the resource's page, or the area that shows it. */
  place: { label: string; to: Place }
  /** Advanced only: the condition's reason and message verbatim, and the command that does it when no page can. */
  advanced: { reason: string; message: string; command?: string }
  /**
   * A spec or a held change: the commit it waits at, which a person's word
   * from the UI names, as from chat (#574). Unset while status names none.
   */
  awaitsAt?: string
  /** A template that waits: the files a Yes or a No is to, which only a person signed in says (#935). */
  templateAnswer?: { digest: string }
  /** The app's setup stops all of it (#919): it leads the app's other decisions. */
  setup?: true
  /** A Standard's files left out of an update: the two answers, a button each with actions on. */
  standardAnswer?: { ref: string; take: string; keep: string; files: StandardFile[] }
}

export interface DecisionsInput {
  problems: Problem[]
  units: Unit[]
  crews: Crew[]
  tasks: Task[]
  /** To tell a production deploy from a routine one; without them a deploy waiting for approval counts as production. */
  deployTargets?: DeployTarget[]
  projects?: Project[]
}

/** The Crew's Released reasons that leave a release to a person (internal/model/release.go). */
export const RELEASE_HELD_BY_PERSON = ['NoMergedIssue', 'TagClash', 'MergedAfterPrepare', 'BehindPreviousRelease']

/** The StandardUpdated reasons whose update pull request waits on a person. */
export const STANDARD_UPDATE_HELD = ['ChecksFailed', 'UpdateRefused']

/**
 * The ModulePublished reasons that say nobody can fetch the Crew's Go module
 * (docs/plans/done/module-fetchable.md, decision 8); WaitsForRelease only counts
 * while the Published condition is False, else the publish is on its way.
 */
export const MODULE_NOT_FETCHABLE = ['InvalidModule', 'NotFetchable']

/** The Deployed reasons that wait on a person (docs/plans/done/deploy.md, decision 6). */
export const DEPLOY_HELD = ['WaitingForApproval', 'DeployFailed']

/** What is asked, in the key of the decision that an app made from a repository waits on (#994): its page shows it in full. */
export const ADOPTION = 'Adoption'

/** Condition reasons that say a Unit is on its way, not why it failed. */
const IN_PROGRESS = ['Scaffolding', 'WaitingForScaffold']

/** The needsYou kinds of a Problem's entries that name another resource the person may already see a decision for. */
const NAMES_A_RESOURCE: Record<string, NeedKind | undefined> = { Task: 'Task', Crew: 'Crew', Unit: 'Unit' }

/**
 * Every decision, grouped by namespace in name order, oldest first within
 * each. A Problem's needsYou entry naming a Task, Crew or Unit that has a
 * decision of its own adds its question to that one's evidence instead of
 * counting twice.
 */
export function decisions(input: DecisionsInput): Decision[] {
  const ctx = context(input)
  const own: Decision[] = [
    ...input.units.flatMap((u) => unitDecisions(u, ctx)),
    ...input.tasks.flatMap((t) => taskDecisions(t, input, ctx)),
    ...input.crews.flatMap((c) => crewDecisions(c, ctx)),
  ]
  const items = [
    ...(input.projects ?? []).flatMap(projectBudgetDecision),
    ...input.problems.flatMap((p) => problemDecisions(p, own, ctx)),
    ...own,
  ]
  items.sort(
    (a, b) =>
      compareText(a.namespace, b.namespace) ||
      (time(a.since) ?? Infinity) - (time(b.since) ?? Infinity) ||
      // Kind, then name, then the key: names order as everywhere else (#175).
      compareText(a.subject.kind, b.subject.kind) ||
      compareText(a.subject.name, b.subject.name) ||
      compareText(a.key, b.key),
  )
  return [...fenceDecisions(input.projects ?? []), ...items]
}

/** Where the docs say which network plugins enforce the fence. */
const NETWORK_PLUGIN_URL = docs('install/requirements.md#check-the-network-plugin')

/**
 * The cluster's own trouble, before any app's (#778): it ignores the network
 * rules that fence agents, or the factory couldn't find out. Every project
 * says the same of the one cluster, so the first by name speaks for all.
 */
function fenceDecisions(projects: Project[]): Decision[] {
  const said = projects
    .map((project) => ({ project, fence: findCondition(project.status?.conditions, 'FenceEnforced') }))
    .sort((a, b) => compareText(nsOf(a.project), nsOf(b.project)))
  const open = said.find(({ fence }) => fence?.status === 'False')
  const found = open ?? said.find(({ fence }) => fence?.reason === 'CouldNotCheck')
  if (!found) return []
  const ns = nsOf(found.project)
  const name = found.project.metadata.name
  return [
    {
      key: keyOf('Project', ns, name, 'FenceEnforced'),
      kind: 'trouble',
      namespace: ns,
      subject: { kind: 'Project', name },
      title: open
        ? 'Your cluster ignores the network rules that fence agents'
        : 'thopus can’t tell whether your cluster fences agents',
      phrase: open
        ? 'runs on a cluster that ignores the network rules that fence agents'
        : 'runs on a cluster whose fence couldn’t be checked',
      risk: 'routine',
      ...why(found.fence, 'FenceEnforced'),
      evidence: {
        links: [{ label: open ? 'Network plugins that enforce them' : 'Check it yourself', url: NETWORK_PLUGIN_URL }],
        fields: field('Why', found.fence?.message),
      },
      verb: open ? 'Fix' : 'Check',
      done: {
        elsewhere: open
          ? 'In your cluster, by whoever runs it: its network plugin'
          : 'In your cluster, by whoever runs it; the guide says how',
      },
      place: placeOf('Project', ns, name, { label: 'Open Health', to: { area: 'health' } }),
    },
  ]
}

/** Whether a decision is about the cluster, so about every app on it. */
export function ofCluster(d: Decision): boolean {
  return d.subject.kind === 'Project' && d.kind === 'trouble'
}

/** Whether a decision is about a whole project, so about every app in it: its daily budget (#943). */
export function ofProject(d: Decision): boolean {
  return d.subject.kind === 'Project' && !ofCluster(d)
}

/** Where the docs say how to raise a project's daily budget. */
const PROJECT_BUDGET_URL = docs('operate/cost.md#limit-the-day-of-a-whole-project')

/**
 * A project's daily budget is spent and work waits for it (#943): one item for
 * the project, however many of its apps wait. It goes on by itself, or once raised.
 */
function projectBudgetDecision(project: Project): Decision[] {
  const over = findCondition(project.status?.conditions, 'WithinDailyBudget')
  const waiting = project.status?.dailySpend?.waitingTasks
  const today = projectTodaySpend(project)
  if (over?.status !== 'False' || !waiting || !today) return []
  const ns = nsOf(project)
  const name = project.metadata.name
  const raise = JSON.stringify({ spec: { dailyBudgetUSD: 2 * (project.spec?.dailyBudgetUSD ?? 1) } })
  const { advanced, since } = why(over, 'WithinDailyBudget')
  return [
    {
      key: keyOf('Project', ns, name, 'WithinDailyBudget'),
      kind: 'problemItem',
      namespace: ns,
      subject: { kind: 'Project', name },
      title: `Raise today’s budget of project ${project.spec?.displayName || name}, or wait for tomorrow`,
      phrase: 'spent the project’s budget for today',
      risk: 'routine',
      since,
      advanced: { ...advanced, command: `kubectl -n ${ns} patch project ${name} --type merge -p '${raise}'` },
      evidence: {
        links: [{ label: 'How to raise it', url: PROJECT_BUDGET_URL }],
        fields: [
          ...field('Spent today', today.amount),
          ...field('Work that waits', waiting),
          ...field('Goes on by itself', today.goesOn),
        ],
      },
      verb: 'Raise the budget',
      // The form is there for who may set it; the others read who may (#945).
      done: { elsewhere: 'In Settings, under Projects & budgets', at: { area: 'settings', tab: 'projects' } },
      place: placeOf('Project', ns, name, { label: 'Open Cost', to: { area: 'cost' } }),
    },
  ]
}

/** The decisions of one project. */
export function projectDecisions(items: Decision[], namespace: string | undefined): Decision[] {
  return items.filter((d) => d.namespace === namespace)
}

/** The decisions of one Problem (one app): its own, and those of the parts it made, their work and releases. */
export function appDecisions(items: Decision[], namespace: string | undefined, app: string): Decision[] {
  return items.filter((d) => d.namespace === namespace && d.app === app)
}

/** How many decisions there are of each kind that has any, in DECISION_KINDS order. */
export function decisionCounts(items: Decision[]): { kind: DecisionKind; count: number }[] {
  return DECISION_KINDS.map((kind) => ({ kind, count: items.filter((d) => d.kind === kind).length })).filter(
    (k) => k.count > 0,
  )
}

/** "1 waits on you", "3 wait on you": the one count every view says. */
export function waitingLine(count: number): string {
  return count ? `${count} wait${count === 1 ? 's' : ''} on you` : 'nothing waits on you'
}

// ---------------------------------------------------------------------------

interface Ctx {
  unitOf: (ns: string, name: string | undefined) => Unit | undefined
  /** The app (Problem) a Unit belongs to. */
  appOfUnit: (ns: string, name: string | undefined) => string | undefined
  problemOf: (ns: string, name: string) => Problem | undefined
  targets?: DeployTarget[]
}

function context(input: DecisionsInput): Ctx {
  const unitOf = (ns: string, name: string | undefined) =>
    name ? input.units.find((u) => (u.metadata.namespace ?? '') === ns && u.metadata.name === name) : undefined
  return {
    unitOf,
    appOfUnit: (ns, name) => unitOf(ns, name)?.spec.problemRef?.name,
    problemOf: (ns, name) =>
      input.problems.find((p) => (p.metadata.namespace ?? '') === ns && p.metadata.name === name),
    targets: input.deployTargets,
  }
}

function nsOf(obj: { metadata: { namespace?: string } }): string {
  return obj.metadata.namespace ?? ''
}

/** A part as a person names it: its display name, else its name. */
function partName(unit: Unit | undefined, name: string): string {
  return unit?.spec.displayName || name
}

/** An app as a person names it. */
function appName(problem: Problem | undefined, name: string): string {
  return problem?.spec.displayName || name
}

function keyOf(kind: NeedKind, ns: string, name: string, what: string): string {
  return `${kind}|${ns}|${name}|${what}`
}

/** The resource's page where its kind has one, else the area that shows it. */
function placeOf(kind: NeedKind, ns: string, name: string, fallback: Decision['place']): Decision['place'] {
  return hasPage(kind) ? { label: `Open the ${kind}`, to: { page: { ns, kind, name } } } : fallback
}

function why(c: Condition | undefined, fallback: string): { advanced: Decision['advanced']; since?: string } {
  return { advanced: { reason: c?.reason || fallback, message: c?.message ?? '' }, since: c?.lastTransitionTime }
}

const NO_EVIDENCE = (): Decision['evidence'] => ({ links: [], fields: [] })

function field(label: string, value: string | number | undefined): { label: string; value: string }[] {
  const v = value === undefined ? '' : String(value).trim()
  return v ? [{ label, value: v }] : []
}

/** In a prompt on the app's page: every Problem takes prompts, with the UI's actions on or off. */
const IN_A_PROMPT = (label: string): Decision['done'] => ({
  inUI: { label, needsActions: false },
  elsewhere: `In a prompt on the ${APP}’s page, or in chat`,
})

// --- Problems ---------------------------------------------------------------

function problemDecisions(problem: Problem, own: Decision[], ctx: Ctx): Decision[] {
  const ns = nsOf(problem)
  const name = problem.metadata.name
  const app = appName(problem, name)
  const status = problem.status ?? {}
  const place = placeOf('Problem', ns, name, { label: 'Open its Problem', to: { area: 'problems', project: ns } })
  const base = (what: string) => ({
    key: keyOf('Problem', ns, name, what),
    namespace: ns,
    app: name,
    subject: { kind: 'Problem' as const, name },
    risk: 'routine' as const,
    place,
  })
  const items: Decision[] = []

  const input = findCondition(status.conditions, 'NeedsInput')
  const setupFault = setupFaultOf(status.conditions)
  if (setupFault) {
    items.push({
      ...base('NeedsInput'),
      kind: 'trouble',
      setup: true,
      title: `Fix the setup of ${app}`,
      phrase: 'needs its setup fixed',
      ...why(input, 'NeedsInput'),
      evidence: { links: [], fields: field('What stops it', setupFault) },
      verb: 'Fix',
      done: {
        elsewhere: 'In your cluster, by whoever runs thopus; Set up says what is missing',
        at: { area: 'settings', tab: 'setup' },
      },
    })
  } else if (plannerLost(status.conditions)) {
    items.push({
      ...base('NeedsInput'),
      kind: 'planReview',
      title: `Nobody can plan ${app}`,
      phrase: 'waits for another agent to plan it',
      ...why(input, 'NeedsInput'),
      evidence: NO_EVIDENCE(),
      verb: 'See what to do',
      done: { elsewhere: `On the ${APP}’s page`, at: place.to },
    })
  } else if (input?.status === 'True') {
    items.push({
      ...base('NeedsInput'),
      kind: 'question',
      title: `Answer the planner’s question about ${app}`,
      phrase: 'needs your input',
      ...why(input, 'NeedsInput'),
      evidence: { links: repoLink(status.repositoryURL), fields: field('The question', input.message) },
      verb: 'Answer',
      done: IN_A_PROMPT('Answer'),
    })
  }

  // An app made from a repository that was there (#994): what its page asks next. A part that failed asks for itself.
  const part = ctx.unitOf(ns, repositoryOf(problem))
  const itsPart = part && adoptedPart(problem, [part])
  const stage = problem.metadata.deletionTimestamp ? undefined : adoptionStage(problem, itsPart)
  const adoption = stage && adoptionWords(problem, stage)
  if (stage && adoption?.decide && !(stage === 'stuck' && itsPart?.status?.phase === 'Failed')) {
    const { title, phrase, verb } = adoption.decide
    items.push({
      ...base(ADOPTION),
      kind: 'trouble',
      title,
      phrase,
      ...why(
        findCondition(status.conditions, stage === 'choose' || stage === 'noChecks' ? 'ChecksProposed' : 'Adopted'),
        stage,
      ),
      evidence: { links: [], fields: field('What to do', adoption.next) },
      verb,
      done: { elsewhere: `On the ${APP}’s page`, at: place.to },
    })
  }

  const listed = status.needsYou ?? []
  for (const entry of listed) {
    const named = NAMES_A_RESOURCE[entry.kind]
    if (named) {
      // The autopilot asks about a resource that may have a decision of its own: one decision, with the question.
      const same = own.find((d) => d.namespace === ns && d.subject.kind === named && d.subject.name === entry.name)
      if (same) {
        same.evidence.fields.push(...entryFields(entry))
        continue
      }
    }
    items.push(needsYouDecision(problem, entry, base, ctx))
  }
  // Proposals past the needsYou list's cap still wait for a yes or a no.
  const asked = new Set(listed.filter((e) => e.kind === 'Preference').map((e) => e.name))
  for (const p of status.preferenceProposals ?? []) {
    if (asked.has(p.name)) continue
    items.push(
      needsYouDecision(
        problem,
        { kind: 'Preference', name: p.name, question: p.sentence, why: p.evidence, since: p.proposedAt },
        base,
        ctx,
      ),
    )
  }

  // The Problem says only the person decides, and lists nothing (yet): one decision from the condition.
  const needsYou = findCondition(status.conditions, 'NeedsYou')
  if (needsYou?.status === 'True' && !items.some((d) => d.kind !== 'question') && !listed.length) {
    items.push({
      ...base('NeedsYou'),
      kind: 'question',
      title: `Decide what only you can for ${app}`,
      phrase: 'has something only you can decide',
      ...why(needsYou, 'NeedsYou'),
      evidence: { links: [], fields: field('What it asks', needsYou.message) },
      verb: 'Decide',
      done: IN_A_PROMPT('Answer'),
    })
  }

  // A reviewer's suggestion waits for a take or a skip, in a prompt, whatever the autopilot.
  for (const s of status.suggestions ?? []) {
    const part = partName(ctx.unitOf(ns, s.unit), s.unit)
    items.push({
      ...base(`Suggestion|${s.unit}#${s.number}`),
      kind: 'suggestion',
      title: `Take or skip a suggestion for ${part}${s.title ? `: ${s.title}` : ` (#${s.number})`}`,
      phrase: `has a reviewer’s suggestion waiting, ${s.unit}#${s.number}`,
      advanced: { reason: 'Suggestion', message: `${s.unit}#${s.number}${s.title ? ` ${s.title}` : ''}` },
      evidence: {
        links: s.url ? [{ label: `Suggestion #${s.number}`, url: s.url }] : [],
        fields: [...field(capitalized(PART), part), ...field('Suggestion', s.title)],
      },
      verb: 'Decide',
      done: IN_A_PROMPT('Take or skip'),
    })
  }

  // With autopilot Off the failed issues wait for a prompt; in Ask or On the
  // ones that need the person are under needsYou already (kind Issue).
  const mode = problem.spec.autopilot ?? status.autopilot
  if (mode === 'Off') {
    for (const f of status.failed ?? []) {
      const part = partName(ctx.unitOf(ns, f.unit), f.unit)
      items.push({
        ...base(`Failed|${f.unit}#${f.number}`),
        kind: 'failedIssue',
        title: `Decide on a failed issue in ${part}${f.title ? `: ${f.title}` : ` (#${f.number})`}`,
        phrase: `has a failed issue waiting, ${f.unit}#${f.number}`,
        advanced: { reason: f.kind, message: f.reason ?? '' },
        evidence: {
          links: f.url ? [{ label: `Issue #${f.number}`, url: f.url }] : [],
          fields: [...field(capitalized(PART), part), ...field('Why it failed', f.reason), ...field('Tries', f.tries)],
        },
        verb: 'Decide',
        done: IN_A_PROMPT('Retry, close or wait'),
      })
    }
  }
  return items
}

function entryFields(entry: ProblemNeedsYou): { label: string; value: string }[] {
  return [
    ...field('The question', entry.question),
    ...field('It recommends', entry.recommend),
    ...field('Why', entry.why),
  ]
}

function repoLink(url: string | undefined): { label: string; url: string }[] {
  return url ? [{ label: 'Its repository', url }] : []
}

/** One entry of a Problem's status.needsYou, by its kind. */
function needsYouDecision(
  problem: Problem,
  entry: ProblemNeedsYou,
  base: (what: string) => Omit<Decision, 'kind' | 'title' | 'phrase' | 'advanced' | 'evidence' | 'verb' | 'done'>,
  ctx: Ctx,
): Decision {
  const ns = nsOf(problem)
  const fields = entryFields(entry)
  const common = {
    ...base(`${entry.kind}|${entry.name}`),
    since: entry.since,
    advanced: { reason: entry.kind, message: entry.question },
    evidence: { links: [] as { label: string; url: string }[], fields },
  }
  switch (entry.kind) {
    case 'Issue': {
      const [unit, number] = entry.name.split('#')
      const part = partName(ctx.unitOf(ns, unit), unit)
      const failed = problem.status?.failed?.find((f) => f.unit === unit && String(f.number) === number)
      if (failed?.url) common.evidence.links.push({ label: `Issue #${number}`, url: failed.url })
      return {
        ...common,
        kind: 'failedIssue',
        title: `Decide on a failed issue in ${part}${failed?.title ? `: ${failed.title}` : ` (#${number})`}`,
        phrase: `has a failed issue waiting, ${entry.name}`,
        verb: 'Decide',
        done: IN_A_PROMPT('Retry, close or wait'),
      }
    }
    case 'Preference':
      return {
        ...common,
        kind: 'preference',
        title: `Keep a learned preference? ${entry.question}`,
        phrase: `proposes a preference, ${entry.name}`,
        evidence: { links: [], fields: [...field('Preference', entry.question), ...field('Learned from', entry.why)] },
        verb: 'Decide',
        done: IN_A_PROMPT('Say yes or no'),
      }
    case 'Reshape': {
      const part = partName(ctx.unitOf(ns, entry.name), entry.name)
      return {
        ...common,
        kind: 'reshape',
        title: `Reshape ${part}?`,
        evidence: {
          links: [],
          fields: [
            ...field('The plan', entry.question),
            ...field('It recommends', entry.recommend),
            ...field('Why', entry.why),
          ],
        },
        phrase: `proposes to reshape ${entry.name}`,
        verb: 'Decide',
        done: IN_A_PROMPT('Say yes in a prompt'),
      }
    }
    case 'Template': {
      const draft = problem.status?.draft
      const { read, digest } = templateToRead(problem.status ?? {})
      const listed = draft?.listed && !draft.listed.refused ? draft.listed : undefined
      const kind = listed ? 'shared' : 'drafted'
      return {
        ...common,
        kind: 'template',
        title: `Read a ${kind} template: ${entry.name}`,
        evidence: {
          links: read ? [{ label: 'Read its files', url: read }] : [],
          fields: [
            ...field('What it is', entry.question),
            ...field('Written in', listed?.repository),
            ...field('Why it waits', entry.why),
            ...field('Not installed yet', draft?.why),
          ],
          lists: [
            { label: 'What other agents would follow', items: draft?.guides ?? [] },
            { label: 'For you to check', items: (draft?.forAPerson ?? []).map((c) => `${c.needs}: ${c.what}`) },
          ].filter((l) => l.items.length > 0),
        },
        phrase: `has a ${kind} template waiting, ${entry.name}`,
        verb: 'Read it',
        done: {
          elsewhere: `Read it in the ${APP}’s repository${draft?.branch ? `, on the branch ${draft.branch}` : ''}. Only a person signed in here says yes or no`,
        },
        ...(digest ? { templateAnswer: { digest } } : {}),
        advanced: {
          ...common.advanced,
          command: draft?.digest
            ? `kubectl -n ${ns} patch problem ${problem.metadata.name} --type merge -p '{"spec":{"templateAnswer":{"digest":"${draft.digest}","answer":"Yes"}}}'`
            : undefined,
        },
      }
    }
    case 'Request': {
      const request = (problem.status?.requests ?? []).find(
        (r) => (r.source ? `${r.source}:${r.key}` : `${r.repository}#${r.number}`) === entry.name,
      )
      if (request?.url) common.evidence.links.push({ label: `Request ${request.key ?? ''}`.trim(), url: request.url })
      return {
        ...common,
        kind: 'request',
        title: `Accept or decline a request${request?.title ? `: ${request.title}` : ` (${entry.name})`}`,
        phrase: `has a request waiting, ${entry.name}`,
        evidence: {
          links: common.evidence.links,
          fields: [...field('Request', request?.title), ...field('From', request?.author), ...fields],
        },
        verb: 'Decide',
        done: {
          inUI: { label: 'Accept or decline', needsActions: true },
          elsewhere: `In a prompt on the ${APP}’s page, or in the tracker`,
        },
      }
    }
    case 'Problem': {
      // Its daily budget is spent (docs/plans/done/daily-budget.md): it goes on by itself, or once raised.
      const today = todaySpend(problem)
      const waiting = problem.status?.dailySpend?.waitingTasks
      const raise = JSON.stringify({ spec: { dailyBudgetUSD: 2 * (problem.spec.dailyBudgetUSD ?? 1) } })
      return {
        ...common,
        kind: 'problemItem',
        title: `Raise today’s budget of ${appName(problem, entry.name)}, or wait for tomorrow`,
        phrase: 'spent today’s budget',
        advanced: {
          ...common.advanced,
          command: `kubectl -n ${ns} patch problem ${entry.name} --type merge -p '${raise}'`,
        },
        evidence: {
          links: [],
          fields: [
            ...field('Spent today', today?.amount),
            ...field('Work that waits', waiting),
            ...field('Goes on by itself', today?.goesOn),
          ],
        },
        verb: 'Decide',
        done: {
          inUI: { label: 'Raise the budget', needsActions: true },
          elsewhere: `In the ${APP}’s settings, on its page`,
        },
      }
    }
    default:
      return {
        ...common,
        kind: 'problemItem',
        title: entry.question || `Decide on ${entry.name}`,
        phrase: `asks about ${entry.name}`,
        verb: 'Decide',
        done: IN_A_PROMPT('Answer'),
      }
  }
}

// --- Units ------------------------------------------------------------------

function unitDecisions(c: Unit, ctx: Ctx): Decision[] {
  const ns = nsOf(c)
  const name = c.metadata.name
  const part = partName(c, name)
  const place = placeOf('Unit', ns, name, { label: 'Find it in Problems', to: { area: 'problems', project: ns } })
  const repo = c.status?.repositoryURL
  const base = (what: string) => ({
    key: keyOf('Unit', ns, name, what),
    namespace: ns,
    app: c.spec.problemRef?.name,
    subject: { kind: 'Unit' as const, name },
    risk: 'routine' as const,
    place,
  })
  const trouble = (phrase: string, verb: string, links: { label: string; url: string }[]) => ({
    kind: 'trouble' as const,
    title: `${part} ${phrase}`,
    phrase,
    verb,
    evidence: { links, fields: [] },
  })
  const items: Decision[] = []
  if (c.status?.phase === 'Failed') {
    const unmet = (c.status.conditions ?? []).filter((cond) => cond.status === 'False')
    const failed = unmet.find((cond) => !IN_PROGRESS.includes(cond.reason ?? '')) ?? unmet[0]
    const w = why(failed, 'Failed')
    items.push({
      ...base('Failed'),
      ...trouble('failed to scaffold', 'Retry', repoLink(repo)),
      since: w.since,
      advanced: {
        ...w.advanced,
        command: `kubectl -n ${ns} annotate unit ${name} factory.thopus.io/retry=$(date +%s) --overwrite`,
      },
      done: {
        inUI: { label: 'Retry the scaffold', needsActions: true },
        elsewhere: 'Fix the cause in its repository, then retry it on its page',
      },
    })
  }
  // #95: a repository adopted with no Standard is protected by its own checks,
  // and only a person can name them when main reports none the Unit asks for.
  // A part that its app was made from asks for them on the app's page (#994).
  const protection = findCondition(c.status?.conditions, 'Protected')
  const app = ctx.problemOf(ns, c.spec.problemRef?.name ?? '')
  const asked = app && adoptedPart(app, [c]) && adoptionStage(app, c) !== 'works'
  if (protection?.status === 'False' && !asked) {
    items.push({
      ...base('Unprotected'),
      ...trouble('needs its checks named before agents can work on it', 'Fix', [
        ...repoLink(repo),
        { label: 'How to name them', url: docs('guides/adopt.md') },
      ]),
      ...why(protection, 'NoMatchingCheck'),
      done: { elsewhere: 'Name the checks its main branch runs, on the Git host' },
    })
  }
  // #172: the Standard of an adopted repository arrives as a pull request a person merges or
  // closes, and no agent works there until main holds its files (lifecycle.ts, standardWaits).
  const waits = standardWaits(c)
  if (waits) {
    // A pull request still open while the Standard doesn't fit is no way out (unitNextStep).
    const pr = waits.reason === 'PullRequestOpen' ? waits.pullRequest : undefined
    // #183: a Standard that is missing, doesn't fit or doesn't render is fixed on the Standard.
    const fixed = STANDARD_FIX_REASONS.some((r) => r === waits.reason)
    items.push({
      ...base('StandardWaits'),
      ...trouble(
        'has a Standard waiting on you',
        pr ? 'Review' : 'Fix',
        pr
          ? [{ label: `The Standard’s pull request${pr.number ? ` #${pr.number}` : ''}`, url: pr.href }]
          : repo && !fixed
            ? repoLink(repo)
            : [],
      ),
      ...why(waits.condition, waits.reason),
      done: {
        elsewhere: pr
          ? 'Merge or close the Standard’s pull request on the Git host'
          : fixed
            ? 'Fix the Standard it names'
            : 'In its repository, on the Git host',
      },
    })
  }
  const updated = findCondition(c.status?.conditions, 'StandardUpdated')
  if (updated?.status === 'False' && STANDARD_UPDATE_HELD.includes(updated.reason ?? '')) {
    const url = c.status?.standard?.update?.pullRequestURL
    items.push({
      ...base('StandardUpdated'),
      ...trouble(
        'has a Standard update waiting on you',
        'Review',
        url ? [{ label: 'The update pull request', url }] : [],
      ),
      ...why(updated, 'StandardUpdated'),
      done: { elsewhere: 'Fix or merge the update pull request on the Git host' },
    })
  }
  if (updated?.status === 'False' && updated.reason === 'FilesBehind') {
    const urls = [...new Set((c.status?.standard?.behind ?? []).flatMap((b) => b.pullRequestURL ?? []))]
    items.push({
      ...base('StandardFilesBehind'),
      ...trouble(
        'has Standard files left out of an update',
        'Decide',
        urls.map((url) => ({ label: 'The update pull request', url })),
      ),
      ...why(updated, 'FilesBehind'),
      done: {
        inUI: { label: 'Take or keep the files', needsActions: true },
        elsewhere: 'Here, or on its page',
      },
      standardAnswer: {
        ref: c.status?.standard?.ref ?? '',
        take: standardTakeCommand(c),
        keep: standardKeepCommand(c),
        files: c.status?.standard?.behind ?? [],
      },
    })
  }
  items.push(...deployDecisions(c, base, part, ctx))
  return items
}

/** A deploy row the operator says waits for approval of `awaiting`, whose spec entry is known. */
export type AwaitingRow = DeployRow & { entry: NonNullable<DeployRow['entry']>; awaiting: string }

/**
 * The Unit's deploys that wait for a person's approval: the entries the
 * operator says wait (rows, each with the version in awaiting), and whether
 * Deployed says a deploy waits while no entry names it.
 */
export function approvalWaits(c: Unit): { rows: AwaitingRow[]; unnamed: boolean } {
  const deployed = findCondition(c.status?.conditions, 'Deployed')
  const all = deploysOf(c)
  const rows = all.filter((r): r is AwaitingRow => Boolean(r.awaiting && r.entry))
  const unnamed =
    deployed?.status === 'False' && deployed.reason === 'WaitingForApproval' && !all.some((r) => r.awaiting)
  return { rows, unnamed }
}

/**
 * Whether a deploy to the target is a production one: by its tier when the
 * target is known; unknown, a deploy that waits for approval counts as one,
 * as only production asks for a person by default, and the safe side of a
 * wrong guess is the one that looks careful.
 */
function riskOf(ns: string, target: string | undefined, ctx: Ctx, approval: boolean): Decision['risk'] {
  const known = target
    ? ctx.targets?.find((t) => (t.metadata.namespace ?? '') === ns && t.metadata.name === target)
    : undefined
  if (known) return tierOf(known) === 'production' ? 'production' : 'routine'
  return approval ? 'production' : 'routine'
}

/**
 * A Unit's deploys that wait on a person: a decision per entry waiting for
 * approval, per entry Failed, and per deploy whose target's tool reports it
 * Degraded. Each is read from its own entry, not from Deployed, which names
 * only the first reason in its order. A Deployed that waits for approval or
 * says a deploy failed with no entry saying which is one decision from the
 * condition.
 */
function deployDecisions(
  c: Unit,
  base: (what: string) => Omit<Decision, 'kind' | 'title' | 'phrase' | 'advanced' | 'evidence' | 'verb' | 'done'>,
  part: string,
  ctx: Ctx,
): Decision[] {
  const ns = nsOf(c)
  const deployed = findCondition(c.status?.conditions, 'Deployed')
  const held = deployed?.status === 'False' && DEPLOY_HELD.includes(deployed.reason ?? '') ? deployed.reason : undefined
  const rows = deploysOf(c)
  const approvals = approvalWaits(c)
  const items: Decision[] = []
  const entry = (row: DeployRow) => ({
    since: row.status?.since ?? deployed?.lastTransitionTime,
    advanced: { reason: row.status?.reason || deployed?.reason || 'Deployed', message: row.status?.message ?? '' },
  })
  const link = (row: DeployRow) => (row.status?.url ? [{ label: `At ${row.target}`, url: row.status.url }] : [])
  for (const row of rows) {
    const approval = approvals.rows.find((r) => r.target === row.target)
    if (approval) {
      const e = entry(row)
      const risk = riskOf(ns, row.target, ctx, true)
      items.push({
        ...base(`Approve|${row.target}`),
        kind: 'deploy',
        risk,
        title: `Approve ${approval.awaiting} of ${part} for ${row.target}`,
        phrase: `waits for your approval of ${approval.awaiting} at ${row.target}`,
        ...e,
        advanced: { ...e.advanced, command: approveCommand(c, row.index, approval.entry, approval.awaiting) },
        evidence: {
          links: [...link(row), ...releaseLink(c, approval.awaiting)],
          fields: [
            ...field('Version', approval.awaiting),
            ...field('Where', row.target),
            ...field('Runs there now', row.status?.version),
            ...field(
              'What changes',
              row.status?.version
                ? `From ${row.status.version} to ${approval.awaiting}`
                : `${approval.awaiting} is its first version there`,
            ),
            ...field('Risk', risk === 'production' ? 'Production' : 'Routine'),
            ...(risk === 'production' ? field('Who it affects', `Everyone who uses ${part} at ${row.target}`) : []),
          ],
        },
        verb: 'Approve',
        done: {
          inUI: { label: 'Approve the deploy', needsActions: true },
          elsewhere: `On the ${PART}’s page`,
        },
      })
    }
    if (row.status?.phase === 'Failed') {
      const phrase = `failed to deploy${row.status.wantedVersion ? ` ${row.status.wantedVersion}` : ''} to ${row.target}`
      items.push({
        ...base(`DeployFailed|${row.target}`),
        kind: 'trouble',
        risk: riskOf(ns, row.target, ctx, false),
        title: `${part} ${phrase}`,
        phrase,
        ...entry(row),
        evidence: { links: link(row), fields: field('Why', row.status.message) },
        verb: 'Fix',
        done: { elsewhere: 'Where it deploys to, then ship a new version' },
      })
    }
  }
  // Status that names no entry in that state still says the Unit waits: one decision from the condition.
  const named =
    held === 'WaitingForApproval' ? rows.some((r) => r.awaiting) : rows.some((r) => r.status?.phase === 'Failed')
  if (held && !named) {
    const approval = held === 'WaitingForApproval'
    const phrase = approval ? 'has a deploy waiting for your approval' : 'has a deploy that failed'
    items.push({
      ...base(`Deployed|${held}`),
      kind: approval ? 'deploy' : 'trouble',
      risk: riskOf(ns, undefined, ctx, approval),
      title: approval ? `Approve a deploy of ${part}` : `${part} ${phrase}`,
      phrase,
      ...why(deployed, held),
      evidence: NO_EVIDENCE(),
      verb: approval ? 'Approve' : 'Fix',
      done: { elsewhere: approval ? `On the ${PART}’s page` : 'Where it deploys to' },
    })
  }
  for (const row of rows) {
    if (row.status?.health !== 'Degraded') continue
    const phrase = `runs ${row.status.version || 'a version'} degraded at ${row.target}`
    items.push({
      ...base(`Degraded|${row.target}`),
      kind: 'trouble',
      risk: riskOf(ns, row.target, ctx, false),
      title: `${part} ${phrase}`,
      phrase,
      since: row.status.since,
      advanced: {
        reason: 'Degraded',
        message: row.status.message || `The tool of DeployTarget ${row.target} reports what runs there Degraded`,
      },
      evidence: {
        links: link(row),
        fields: [
          ...field('What it says', row.status.message),
          ...(row.status.issue ? field('Bug filed', `#${row.status.issue.number}, ${row.status.issue.state}`) : []),
        ],
      },
      verb: 'Fix',
      done: { elsewhere: 'Where it runs; a bug is filed for it' },
    })
  }
  return items
}

// --- Tasks ------------------------------------------------------------------

/**
 * A round that a person's own AI plans (#962), when it waits for a person: the plan it wrote, or its offer, which
 * nobody took for as long as a claim lasts. Both are settled on the app's page, where all of the plan is shown.
 */
function planDecision(task: Task, ctx: Ctx): Decision | undefined {
  const waits = task.status?.phase === 'AwaitingApproval'
  const name = task.spec.problemRef?.name
  if (!name || !(waits || lateOffer(task))) return undefined
  const ns = nsOf(task)
  const problem = ctx.problemOf(ns, name)
  const app = appName(problem, name)
  const shown = problem?.status?.proposal
  const proposal = shown?.commit === task.status?.commit ? shown : undefined
  const place = placeOf('Problem', ns, name, { label: 'Open its Problem', to: { area: 'problems', project: ns } })
  const text = httpUrl(proposal?.url)
  return {
    key: keyOf('Task', ns, task.metadata.name, waits ? 'AwaitingApproval' : 'WaitingForAgent'),
    kind: 'planReview',
    namespace: ns,
    app: name,
    subject: { kind: 'Task', name: task.metadata.name },
    risk: 'routine',
    place,
    title: waits ? `Approve the plan for ${app}` : `Nobody has taken the plan for ${app}`,
    phrase: waits ? 'waits for you to approve its plan' : 'waits for an AI outside thopus to take it',
    ...why(findCondition(task.status?.conditions, 'NeedsYou'), waits ? 'WaitingForApproval' : 'WaitingForAgent'),
    evidence: {
      links: waits && text ? [{ label: 'All of its text', url: text }] : [],
      fields: waits
        ? [
            ...field('Summary', proposal?.summary && strangers(proposal.summary)),
            ...field('What it would make', proposal && proposalSize(proposal)),
          ]
        : [],
    },
    verb: waits ? 'Read the plan' : 'See what to do',
    done: { elsewhere: `On the ${APP}’s page`, at: place.to },
  }
}

function taskDecisions(task: Task, input: DecisionsInput, ctx: Ctx): Decision[] {
  const ns = nsOf(task)
  const name = task.metadata.name
  const s = task.status
  const app = task.spec.problemRef?.name ?? ctx.appOfUnit(ns, task.spec.unitRef?.name)
  const what = s?.issueTitle || task.spec.goal || (task.spec.issue ? `Issue #${task.spec.issue}` : name)
  const base = (w: string) => ({
    key: keyOf('Task', ns, name, w),
    namespace: ns,
    app,
    subject: { kind: 'Task' as const, name },
    risk: 'routine' as const,
    place: placeOf('Task', ns, name, { label: 'Open the work in progress', to: { area: 'agents' } }),
  })
  const prLink = (label: string) =>
    s?.pullRequestURL ? [{ label: `${label} #${s.pullRequest ?? ''}`, url: s.pullRequestURL }] : []
  if (s?.phase === 'Blocked') {
    const change = s.standardChange
    return [
      {
        ...base('Blocked'),
        kind: 'trouble',
        title: `“${what}” is blocked`,
        phrase: 'is blocked',
        ...why(findCondition(s.conditions, 'Progressing'), 'Blocked'),
        evidence: {
          links: change?.issueURL
            ? [{ label: `The Standard change, issue #${change.issue}`, url: change.issueURL }]
            : [],
          fields: [],
        },
        verb: 'Fix',
        done: { elsewhere: 'On the Git host: the change it waits for' },
      },
    ]
  }
  if (task.spec.kind === 'Plan') {
    // Nobody approves a plan for an app that is being removed (#994).
    if (ctx.problemOf(nsOf(task), task.spec.problemRef?.name ?? '')?.metadata.deletionTimestamp) return []
    const plan = planDecision(task, ctx)
    if (plan) return [plan]
  }
  // AwaitingApproval is the phase of a spec at its review point, or a change
  // its Crew's approval rules hold: both wait for a person (design.md, Spec),
  // whatever the NeedsYou condition says yet.
  if (s?.phase === 'AwaitingApproval') {
    const spec = task.spec.kind === 'Spec'
    const condition = findCondition(s.conditions, 'NeedsYou') ?? findCondition(s.conditions, 'Progressing')
    return [
      {
        ...base('AwaitingApproval'),
        kind: spec ? 'specReview' : 'heldChange',
        title: spec ? `Review the spec for “${what}”` : `Approve the change “${what}”`,
        phrase: spec ? 'waits for you to approve its spec' : 'waits for you to approve its change',
        ...why(condition, 'WaitingForApproval'),
        evidence: {
          links: [
            ...prLink(spec ? 'The spec’s pull request' : 'Its pull request'),
            ...(s.issueURL
              ? [{ label: `Its issue${task.spec.issue ? ` #${task.spec.issue}` : ''}`, url: s.issueURL }]
              : []),
          ],
          fields: [
            ...field('Summary', s.summary),
            ...(spec ? [] : approvalFields(s.approval)),
            ...field('Reviewer', s.review?.summary),
            ...field('Verifier', s.verification?.summary),
          ],
          ...criteriaLists(spec ? s.spec?.criteria : undefined, [
            ...(s.review?.open ?? []),
            ...(s.verification?.open ?? []),
          ]),
        },
        verb: spec ? 'Review' : 'Approve',
        done: { elsewhere: 'Approve the pull request on the Git host, or in chat' },
        ...(s.commit ? { awaitsAt: s.commit } : {}),
      },
    ]
  }
  // A budget limits its runs, and nobody said what its model server costs (design.md, Model servers).
  const progressing = findCondition(s?.conditions, 'Progressing')
  if (progressing?.reason === 'ModelNotPriced') {
    const server = progressing.message?.match(/model server (\S+) has no price/)?.[1]
    return [
      {
        ...base('ModelNotPriced'),
        kind: 'trouble',
        title: `Say what the model server ${server ? `${server} ` : ''}costs`,
        phrase: 'waits for the price of its model server',
        ...why(progressing, 'ModelNotPriced'),
        evidence: {
          links: [],
          fields: [
            ...field('Work that waits', what),
            ...field('Why it waits', 'A budget is set, and without a price thopus can’t count what this costs.'),
          ],
        },
        verb: 'Give a price',
        done: { elsewhere: 'In Settings, under Model servers', at: { area: 'settings', tab: 'servers' } },
      },
    ]
  }
  if (s?.phase === 'Failed') {
    if (failureAnswered(task, time(s.completedAt) ?? 0, input.tasks, input.problems)) return []
    const links = []
    if (s.issueURL) links.push({ label: `Its issue${task.spec.issue ? ` #${task.spec.issue}` : ''}`, url: s.issueURL })
    links.push(...prLink('Its pull request'))
    return [
      {
        ...base('Failed'),
        kind: 'trouble',
        title: `“${what}” failed`,
        phrase: 'failed',
        ...why(findCondition(s.conditions, 'Succeeded'), 'Failed'),
        evidence: { links, fields: field('Last summary', s.summary) },
        verb: 'Decide',
        done: {
          elsewhere: `In a prompt on the ${APP}’s page: retry, close or wait`,
          ...(app ? { at: { page: { ns, kind: 'Problem', name: app } } } : {}),
        },
      },
    ]
  }
  return []
}

// --- Crews ------------------------------------------------------------------

function crewDecisions(crew: Crew, ctx: Ctx): Decision[] {
  const ns = nsOf(crew)
  const name = crew.metadata.name
  const unit = ctx.unitOf(ns, crew.spec.unitRef.name)
  const part = partName(unit, crew.spec.unitRef.name)
  const base = (what: string) => ({
    key: keyOf('Crew', ns, name, what),
    namespace: ns,
    app: unit?.spec.problemRef?.name,
    subject: { kind: 'Crew' as const, name },
    risk: 'routine' as const,
    place: placeOf('Crew', ns, name, { label: 'Open the crews', to: { area: 'agents' } }),
  })
  const items: Decision[] = []
  const released = findCondition(crew.status?.conditions, 'Released')
  if (released?.status === 'False' && RELEASE_HELD_BY_PERSON.includes(released.reason ?? '')) {
    const repo = unit?.status?.repositoryURL
    items.push({
      ...base('Released'),
      kind: 'trouble',
      title: `Release ${part} by hand`,
      phrase: 'left a release to you',
      ...why(released, 'Released'),
      evidence: {
        links: repo ? [{ label: 'Its milestones', url: `${repo.replace(/\/$/, '')}/milestones` }] : [],
        fields: field('Why', released.message),
      },
      verb: 'Release',
      done: { elsewhere: 'Tag the release on the Git host' },
    })
  }
  const module = findCondition(crew.status?.conditions, 'ModulePublished')
  const published = findCondition(crew.status?.conditions, 'Published')
  if (
    module?.status === 'False' &&
    (MODULE_NOT_FETCHABLE.includes(module.reason ?? '') ||
      (module.reason === 'WaitsForRelease' && published?.status === 'False'))
  ) {
    const source = crew.status?.lastRelease?.publish?.source?.url
    items.push({
      ...base('ModulePublished'),
      kind: 'trouble',
      title: `${part}’s Go module can’t be fetched`,
      phrase: 'has a Go module nobody can fetch',
      ...why(module, 'ModulePublished'),
      evidence: {
        links: [
          ...(source ? [{ label: 'Its source on GitHub', url: source }] : []),
          { label: 'How releases are published', url: docs('guides/publish-releases.md') },
        ],
        fields: [],
      },
      verb: 'Fix',
      done: { elsewhere: 'Where its releases are published, on GitHub' },
    })
  }
  const last = crew.status?.lastRelease
  if (last?.run === 'Failed') {
    items.push({
      ...base('ReleaseRunFailed'),
      kind: 'trouble',
      title: `${part}’s release ${last.tag} failed to build`,
      phrase: `has a failed release run, ${last.tag}`,
      since: last.time,
      // No condition says it: the reason is the operator's Event's, the message status.lastRelease's.
      advanced: {
        reason: 'ReleaseRunFailed',
        message: `status.lastRelease.run is Failed for ${last.tag} at ${last.commit.slice(0, 12)}`,
        command: `kubectl -n ${ns} annotate crew ${name} factory.thopus.io/rerun-release=$(date +%s) --overwrite`,
      },
      evidence: {
        links: last.runURL ? [{ label: 'The failed run', url: last.runURL }] : [],
        fields: field('Release', last.tag),
      },
      verb: 'Re-run',
      done: {
        inUI: { label: 'Re-run the release', needsActions: true },
        elsewhere: 'On its page, or re-run it on the Git host',
      },
    })
  }
  return items
}

// --- Evidence helpers ---------------------------------------------------------

/** The release page of a version, on the part's repository, when it has one. */
function releaseLink(unit: Unit, version: string): { label: string; url: string }[] {
  const repo = unit.status?.repositoryURL
  return repo ? [{ label: `Release ${version}`, url: `${repo.replace(/\/$/, '')}/releases/tag/${version}` }] : []
}

/** Why a held change waits for a person: the approval rule that holds it, or the reviewer that raised it. */
function approvalFields(approval: NonNullable<Task['status']>['approval']): { label: string; value: string }[] {
  if (!approval) return []
  const rule = approval.raisedByReviewer
    ? 'The reviewer called it high-risk and asked for a person'
    : approval.rule !== undefined
      ? `Approval rule ${approval.rule + 1} asks for a person${approval.reason ? `: ${approval.reason}` : ''}`
      : approval.reason
  return field('Why it is held', rule)
}

/** A spec's acceptance criteria, and the criteria the reviewer or verifier left open for a person. */
function criteriaLists(
  criteria: string[] | undefined,
  open: OpenCriterion[],
): { lists?: { label: string; items: string[] }[] } {
  const lists = [
    { label: 'Acceptance criteria', items: (criteria ?? []).filter(Boolean) },
    {
      label: 'Left open for you',
      items: open.flatMap((o) => (o.criterion ? [o.why ? `${o.criterion} (${o.why})` : o.criterion] : [])),
    },
  ].filter((l) => l.items.length)
  return lists.length ? { lists } : {}
}
