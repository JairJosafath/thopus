// A round planned by a person's own AI (docs/plans/done/plan-with-your-own-ai.md, #962), as the app's page, its story and
// Decisions say it: how far the offer is, and what the plan that waits for a person would do. thopus can neither start
// that AI nor see it, so nothing here says that it runs, only what it was last seen to do.
//
// Every word of a proposal but `waits` is a stranger's: the page shows it as text, through `strangers`.

import {
  findCondition,
  type Agent,
  type K8sObject,
  type Problem,
  type ProblemProposal,
  type Task,
  type TaskTransition,
  type Unit,
} from '../k8s/types'
import { isFinal, time } from './factory'
import { HARNESS_EXTERNAL, outsideOf } from './outside'
import { plannerOf } from './planners'
import { plannerLost } from './problem'

/** Where a round that is planned outside stands. */
export type PlanStage =
  /** The offer isn't out: thopus gives the account its access, or gets the offer ready. */
  | 'preparing'
  /** The account was invited on the Git host and hasn't accepted. */
  | 'invited'
  /** The Git host's account of its agent may not get access, for the reason in `refused`. */
  | 'refused'
  /** Its agent is stopped, gone or not let, so nobody can take it. */
  | 'nobody'
  | 'offered'
  /** Offered again, as the AI that had taken it went silent. */
  | 'silent'
  | 'claimed'
  /** The AI handed a plan in, and thopus checks it. */
  | 'checking'
  /** A plan waits for a person. */
  | 'review'
  /** A plan waits, and nothing of it can be made any more: only another one can. */
  | 'moved'
  /** A person approved it, and it is being made. */
  | 'approved'

export interface OutsidePlan {
  stage: PlanStage
  /** Its Task; none while the round waits for a planner before it has one. */
  task?: Task
  round: number
  /** The agent's name, and the agent when it is there. */
  agent: string
  /** Since when it stands there. */
  since?: string
  /** The last sign of its AI, once it was seen. */
  lastSign?: string
  /** Why its agent's account is refused, by the operator's reason. */
  refused?: string
  /** Its agent was stopped, or is gone: else `nobody` is for how it is set up. */
  stopped?: boolean
  /** A person asked for changes, which the next plan answers. */
  asked: boolean
  /** Nobody took the offer for as long as a claim lasts. */
  late: boolean
  /** What the plan would do: set from `review` on. */
  proposal?: ProblemProposal
  /** Who approved it. */
  approvedBy?: string
}

const SEEN = ['RunningOutside', 'DoneNotHead']
const OFFERED = 'WaitingForAgent'
/** Why the operator gives an account no access (outside_run.go). */
const REFUSED = [
  'AccountIsOperators',
  'AccountInUse',
  'AccountAlreadyWrites',
  'AccountAdministers',
  'AccountNotFound',
  'CINotOff',
]

const inNamespaceOf = (a: K8sObject, b: K8sObject) => (a.metadata.namespace ?? '') === (b.metadata.namespace ?? '')

/** The Problem's words when the plan's branch holds another commit than the one it showed (planMoved, problem_proposal.go). */
const MOVED = / moved on after the plan at commit /

/** Whether nothing of a proposal can be made any more, so that approving it would only fail. */
export function planMoved(proposal: ProblemProposal): boolean {
  return MOVED.test(proposal.waits ?? '')
}

/** Whether an agent outside had a part in a Plan Task, from its record. */
function wentOutside(task: Task): boolean {
  const { runs, approval, history } = task.status ?? {}
  return (
    approval?.require === 'Person' ||
    Boolean(runs?.some((r) => r.harness === HARNESS_EXTERNAL)) ||
    Boolean(history?.some((h) => h.reason === OFFERED || SEEN.includes(h.reason ?? '')))
  )
}

/** The Plan Task of the round that is under way: the one its proposal names, else the newest that isn't over. */
function planTask(problem: Problem, tasks: Task[]): Task | undefined {
  const own = tasks.filter(
    (t) => t.spec.kind === 'Plan' && t.spec.problemRef?.name === problem.metadata.name && inNamespaceOf(t, problem),
  )
  const shown = problem.status?.proposal && own.find((t) => t.metadata.name === problem.status?.proposal?.task)
  if (shown) return shown
  return own
    .filter((t) => !isFinal(t.status?.phase))
    .sort((a, b) => (time(b.metadata.creationTimestamp) ?? 0) - (time(a.metadata.creationTimestamp) ?? 0))[0]
}

/** What an app's round that is planned outside waits for; undefined for a round planned inside, or none. */
export function outsidePlan(problem: Problem, tasks: Task[], agents: Agent[] = []): OutsidePlan | undefined {
  const task = planTask(problem, tasks)
  if (problem.metadata.deletionTimestamp) return undefined
  const lost = plannerLost(problem.status?.conditions)
  if (!task) return lost ? without(problem, lost, agents) : undefined
  const status = task.status ?? {}
  const proposal = problem.status?.proposal
  const name = proposal?.agent ?? task.spec.agentRef.name
  const agent = agents.find((a) => a.metadata.name === name && inNamespaceOf(a, task))
  if (!proposal && !wentOutside(task) && !(agent && outsideOf(agent))) return undefined
  const history = status.history ?? []
  const last = history.at(-1)
  const reason = findCondition(status.conditions, 'Progressing')?.reason ?? last?.reason ?? ''
  const claims = history.filter((h) => h.reason === 'RunningOutside')
  const plan: Omit<OutsidePlan, 'stage'> = {
    task,
    round: proposal?.round ?? problem.status?.round ?? 0,
    agent: name,
    since: lastly(history, reason)?.at ?? status.phaseChangedAt,
    lastSign: newest(claims.at(-1)?.at, claims.length ? agent?.status?.external?.lastSignAt : undefined),
    asked: Boolean(status.changesAsked),
    late: lateOffer(task),
  }
  const same = proposal?.task === task.metadata.name && proposal.commit === status.commit ? proposal : undefined
  if (same?.mergedAs || (same && status.phase === 'Merged')) {
    return { ...plan, stage: 'approved', proposal: same, approvedBy: status.approval?.approvedBy }
  }
  if (isFinal(status.phase)) return undefined
  if (status.phase === 'AwaitingApproval') {
    // The page shows the plan of the commit that waits, and nothing of another one.
    if (!same) return { ...plan, stage: 'checking' }
    return { ...plan, stage: planMoved(same) ? 'moved' : 'review', proposal: same, since: same.since ?? plan.since }
  }
  if (reason === 'AccountNotInvited') return { ...plan, stage: 'invited' }
  if (REFUSED.includes(reason)) return { ...plan, stage: 'refused', refused: reason }
  const stopped = isStopped(name, agent, agents)
  if (stopped || lost === name || (reason === 'ExternalNotAllowed' && plannerOf(problem) === name))
    return { ...plan, stage: 'nobody', stopped }
  if (SEEN.includes(reason)) return { ...plan, stage: 'claimed', since: claims.at(-1)?.at }
  if (reason === OFFERED) return { ...plan, stage: SEEN.includes(before(history)?.reason ?? '') ? 'silent' : 'offered' }
  return { ...plan, stage: SEEN.includes(last?.reason ?? '') || status.phase === 'Checking' ? 'checking' : 'preparing' }
}

/** A round that has no Task yet, as its planner outside can't plan. */
function without(problem: Problem, name: string, agents: Agent[]): OutsidePlan {
  const agent = agents.find((a) => a.metadata.name === name && inNamespaceOf(a, problem))
  const stopped = isStopped(name, agent, agents)
  return { stage: 'nobody', stopped, round: problem.status?.round ?? 0, agent: name, asked: false, late: false }
}

const isStopped = (name: string, agent: Agent | undefined, agents: Agent[]) =>
  Boolean(name && (agent ? agent.spec.external?.stopped : agents.length))

/** Whether an offer of a Plan Task waits for longer than a claim lasts, as the operator says it. */
export function lateOffer(task: Task): boolean {
  const needs = findCondition(task.status?.conditions, 'NeedsYou')
  return needs?.status === 'True' && needs.reason === OFFERED
}

const lastly = (history: TaskTransition[], reason: string) =>
  history.at(-1)?.reason === reason ? history.at(-1) : undefined

/** The step before the offer that waits now, in the same round of the Task: another round is another plan. */
function before(history: TaskTransition[]): TaskTransition | undefined {
  const [was, now] = history.slice(-2)
  return now && was.round === now.round ? was : undefined
}

function newest(a: string | undefined, b: string | undefined): string | undefined {
  return (time(a) ?? 0) >= (time(b) ?? 0) ? a : b
}

/** Whether an app's rounds go to an agent outside. */
export function plansOutside(problem: Problem, agents: Agent[]): Agent | undefined {
  return agents.find((a) => a.metadata.name === plannerOf(problem) && inNamespaceOf(a, problem) && outsideOf(a))
}

/**
 * Text of a stranger as the page shows it: what would hide in it, or turn its order around, stands there as a mark.
 * What a person approves is what they saw.
 */
export function strangers(text: string): string {
  return text.replace(HIDDEN, '\ufffd')
}

/** Controls but tab and line feed, soft hyphens, zero-width spaces, and the characters that turn text around or tag it. */
const HIDDEN =
  // eslint-disable-next-line no-control-regex
  /[\u0000-\u0008\u000b-\u001f\u007f-\u009f\u00ad\u200b\u2028-\u202e\u2060-\u206f\ufeff\u{e0000}-\u{e007f}]/gu

/** A proposal's own words, each through `strangers`; the operator's `waits` and the facts stay as they are. */
export function shownProposal(p: ProblemProposal): ProblemProposal {
  const clean = <T>(value: T): T => {
    if (typeof value === 'string') return strangers(value) as T
    if (Array.isArray(value)) return value.map(clean) as T
    if (value && typeof value === 'object')
      return Object.fromEntries(Object.entries(value).map(([k, v]) => [k, clean(v)])) as T
    return value
  }
  const { summary, removes, parts, issues, effects, choices, questions, context } = p
  return { ...p, ...clean({ summary, removes, parts, issues, effects, choices, questions, context }) }
}

/** "4 parts · 6 issues", those that were left out counted too. */
export function proposalSize(p: ProblemProposal): string {
  const count = (n: number, one: string, many: string) => (n ? `${n} ${n === 1 ? one : many}` : '')
  return [
    count((p.parts?.length ?? 0) + (p.leftOut?.parts ?? 0), 'part', 'parts'),
    count((p.issues?.length ?? 0) + (p.leftOut?.issues ?? 0), 'issue', 'issues'),
  ]
    .filter(Boolean)
    .join(' · ')
}

/** The app as it would be after the plan, for the explorer: the proposal's context, and the parts with it. */
export function proposedApp(problem: Problem, units: Unit[], p: ProblemProposal): { problem: Problem; units: Unit[] } {
  const gone = new Set((p.removes ?? []).map((r) => r.unit))
  const kept = units.filter((u) => !gone.has(u.metadata.name))
  const known = new Set(kept.map((u) => u.metadata.name))
  const added = (p.parts ?? [])
    .filter((part) => !known.has(part.name))
    .map((part): Unit => ({
      metadata: { name: part.name, namespace: problem.metadata.namespace },
      spec: { type: part.type as Unit['spec']['type'], problemRef: { name: problem.metadata.name } } as Unit['spec'],
    }))
  const context = p.context ?? []
  return {
    problem: {
      ...problem,
      status: {
        ...problem.status,
        context,
        contextFiles: context.length,
        contextSeen: undefined,
        contextSeenTotal: undefined,
        contextChanges: undefined,
      },
    },
    units: [...kept, ...added],
  }
}

/** Why building waits after the approval, in the page's words, and where that is mended; undefined when it doesn't. */
export function buildingWaits(
  problem: Problem,
  p: ProblemProposal,
  agents: Agent[],
): { text: string; tab: 'keys' | 'agents' | 'setup' } | undefined {
  if (!p.waits || planMoved(p)) return undefined
  const name = /\bAgent ([a-z0-9][a-z0-9.-]*)/.exec(p.waits)?.[1]
  const agent = agents.find((a) => a.metadata.name === name && inNamespaceOf(a, problem))
  const spec = problem.spec.agents
  const who =
    name === (spec?.reviewer?.name ?? 'reviewer')
      ? 'the reviewer'
      : name === (spec?.implementer?.name ?? 'implementer')
        ? 'the agent that builds'
        : 'an agent it needs'
  if (/^Nothing is built yet: Agent \S+ is missing/.test(p.waits)) {
    return { text: `this project has no agent named ${name}, which is ${who}.`, tab: 'agents' }
  }
  if (/ is on the factory's shared Secret /.test(p.waits)) {
    return { text: `${who} may not use the shared model key in this project yet.`, tab: 'setup' }
  }
  if (agent || name) {
    return { text: `${who} runs inside thopus and has no model key. Add one when you want it built.`, tab: 'keys' }
  }
  return { text: 'an agent it needs is not ready.', tab: 'setup' }
}
