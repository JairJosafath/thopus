// An app's story for its idea owner (docs/plans/done/ui-v2-roles.md, step 4, #570):
// what it does now, what that means, and what comes next, as three sentences
// in the product's words (words.ts), never a kind name, a condition reason or
// a field (D1); the decision pinned on top of its page, read from the one list
// of decisions (decisions.ts, #568), the planner's question first; one cost
// line; and its rounds in words. My apps' cards and the app page both say it,
// so they agree.

import type { Agent, Problem, Task, Unit } from '../k8s/types'
import { adoptedPart, adoptionStage, adoptionWords, awaitsPerson } from './adoption'
import { todaySpend, waitsForProjectBudget } from './dailyBudget'
import { ADOPTION, appDecisions, DECISION_KINDS, type Decision } from './decisions'
import { plural, titleOf, type Tone } from './describe'
import { HARNESS_EXTERNAL } from './outside'
import { outsidePlan, type OutsidePlan } from './planOutside'
import { describeProblem, formatCost, SETUP_FIX, type ProblemRoundView } from './problem'
import { appLeft, leftLines } from './removing'
import { unitsOf } from './units'
import { KIND_WORDS } from './words'

const PART = KIND_WORDS.Unit

/** What an app is doing, in three sentences, and what waits on its owner. */
export interface AppStory {
  /** The app's name as its owner reads it: its display name, else its name. */
  title: string
  /** What it does now: "The planner is working on round 2." */
  now: string
  /** What that means: "It turns your idea and your requests into a plan." */
  means: string
  /** What comes next: the pinned decision, or what happens by itself. */
  next: string
  /** Whether what comes next waits on the owner. */
  yours: boolean
  tone: Tone
  /** The decision pinned on top of the app page: a setup fault first, then the planner's question, else the oldest. */
  pinned?: Decision
  /** How many decisions of the app wait on a person: the count Decisions gives it. */
  waiting: number
  /** One cost line: "$4.12 so far", or "Nothing spent yet". */
  cost: string
  /** Its rounds, newest first, each a sentence. */
  rounds: StoryRound[]
  /** Its idea as its owner wrote it; empty for a hand-written app. */
  idea: string
  /** Its parts, and how many are ready. */
  parts: { all: number; ready: number }
  /** Whether a prompt reaches a planner: a hand-written app has none. */
  steerable: boolean
  /** The repository it was made from, that was there already (#994). */
  adopts?: string
  paused: boolean
  /** It is on its way out: nothing is asked of it any more (#994). */
  removing: boolean
  /** The setup stops it, and no prompt helps: whoever runs thopus fixes that (#919). */
  setupFault: boolean
}

export interface StoryRound {
  round: number
  /** "Round 2: Planned the reorder button." */
  line: string
  tone: Tone
}

export interface StoryInput {
  /** Every decision of the project (decisions.ts); the app's are picked out. */
  decisions: Decision[]
  /** The project's parts: the app's are the ones that name it. */
  units: Unit[]
  /** The project's work: what the app's runs cost is added to what its planning cost. */
  tasks: Task[]
  /** The project's agents, for what is known of one that plans outside. */
  agents?: Agent[]
}

/** The story of one app. */
export function appStory(problem: Problem, input: StoryInput): AppStory {
  const view = describeProblem(problem)
  const ns = problem.metadata.namespace ?? ''
  const mine = appDecisions(input.decisions, ns, problem.metadata.name)
  // A setup fault leads, as nothing goes on before it is fixed (#919). Then the
  // planner's question, as answering it lets the app go on; then the
  // kinds in Decisions' order, the daily ones first, each oldest first.
  const pinned =
    mine.find((d) => d.setup) ??
    [...mine].sort((a, b) => DECISION_KINDS.indexOf(a.kind) - DECISION_KINDS.indexOf(b.kind))[0]
  const parts = unitsOf(problem, input.units)
  const ready = parts.filter((u) => u.status?.phase === 'Ready').length
  const base = {
    title: titleOf(problem),
    pinned,
    waiting: mine.length,
    cost: costLine(problem, input.units, input.tasks),
    rounds: view.rounds.map(storyRound),
    idea: view.idea,
    parts: { all: parts.length, ready },
    steerable: !view.handWritten,
    adopts: view.adopts,
    paused: view.paused,
    setupFault: Boolean(view.setupFault),
    removing: Boolean(problem.metadata.deletionTimestamp),
  }
  if (base.removing)
    return {
      ...base,
      pinned: undefined,
      waiting: 0,
      now: 'Being removed.',
      means: leftLines(appLeft(problem, input.units)).join(' '),
      next: 'Nothing to do: it goes by itself, and its repositories stay.',
      yours: false,
      tone: 'progress',
    }
  const asks = view.needsInput || view.setupFault || problem.status?.phase === 'Failed'
  const plan = asks ? undefined : outsidePlan(problem, input.tasks, input.agents)
  const day = asks || plan ? undefined : projectDay(problem, input)
  const adoption = adoptionStage(problem, adoptedPart(problem, input.units))
  const said = adoption
    ? adoptionStory(problem, adoption)
    : view.wait
      ? waitStory()
      : plan
        ? planStory(plan)
        : day
          ? projectDayStory(day)
          : phaseStory(problem, view.round, view.needsInput, parts.length, ready, view.waitingPrompts, view.setupFault)
  // What waits on the owner comes next, whatever the phase; a paused app waits for them to resume it.
  if (view.paused) {
    return {
      ...base,
      now: 'Paused.',
      means: view.pauseRuns
        ? 'It starts nothing new, and its running work is paused too.'
        : 'It starts nothing new; work already running finishes.',
      next: pinned ? `Resume it when you are ready. Then: ${lower(pinned.title)}.` : 'Resume it when you are ready.',
      yours: true,
      tone: 'waiting',
    }
  }
  // What to do about a plan is said by its story: the other decisions are counted beside it.
  if (pinned && pinned.kind !== 'question' && pinned.kind !== 'planReview' && !pinned.setup && !asksAdoption(pinned)) {
    return {
      ...base,
      ...said,
      next: mine.length > 1 ? `${pinned.title}, and ${plural(mine.length - 1, 'more decision')}.` : `${pinned.title}.`,
      yours: true,
      tone: said.tone === 'error' ? 'error' : 'waiting',
    }
  }
  return { ...base, ...said, yours: said.yours || Boolean(pinned) }
}

/**
 * A round that a person's own AI plans (#962). It says what thopus saw last, never that the AI is at work: who starts
 * it is a person.
 */
export function planStory({
  stage,
  round,
  stopped,
  refused,
}: OutsidePlan): Pick<AppStory, 'now' | 'means' | 'next' | 'yours' | 'tone'> {
  const NOTHING_YET = 'Nothing is made until you approve the plan.'
  const waits = { yours: false, tone: 'progress' as const, next: 'Nothing to do now: the plan comes to this page.' }
  const yours = { yours: true, tone: 'waiting' as const }
  switch (stage) {
    case 'review':
      return {
        now: `Round ${round} is planned, and waits for your approval.`,
        means: NOTHING_YET,
        next: 'Read the plan, then approve it or ask for changes.',
        ...yours,
      }
    case 'moved':
      return {
        now: `The plan of round ${round} can’t be made any more.`,
        means: 'Its AI changed it after thopus had checked it.',
        next: 'Ask for changes: the next plan is checked and shown anew.',
        ...yours,
      }
    case 'approved':
      return {
        now: `The plan of round ${round} is approved.`,
        means: `thopus makes its ${PART.many}, their repositories and the first issues.`,
        next: 'Nothing to do now: this page says when it needs you.',
        yours: false,
        tone: 'progress',
      }
    case 'offered':
    case 'silent':
      return {
        now:
          stage === 'offered'
            ? `Round ${round} is offered to an AI outside thopus. Nobody has taken it.`
            : `The AI that plans round ${round} went silent. The plan is offered again.`,
        means: 'thopus can’t start that AI.',
        next: 'Start the AI, or let another agent plan.',
        ...yours,
      }
    case 'nobody':
      return {
        now: `Nobody can plan round ${round || 1}.`,
        means: stopped ? 'The AI that plans it was stopped.' : 'The AI that plans it may not, as it is set up now.',
        next: 'Let another agent plan.',
        ...yours,
      }
    case 'invited':
      return {
        now: `Round ${round} waits for its AI’s account.`,
        means: 'The account was invited on the Git host, and hasn’t accepted yet.',
        next: 'Accept the invitation as that account, or let another agent plan.',
        ...yours,
      }
    case 'refused':
      return {
        now: `The AI of round ${round || 1} gets no access to it.`,
        ...(refused === 'CINotOff'
          ? {
              means: 'The Git host may still run workflows where the plans are kept.',
              next: 'Turn them off there, or let another agent plan.',
            }
          : {
              means: 'thopus refuses the account it has on the Git host.',
              next: 'Give it another account, or let another agent plan.',
            }),
        ...yours,
      }
    case 'claimed':
      return { now: `An AI outside thopus took round ${round}.`, means: NOTHING_YET, ...waits }
    case 'checking':
      return { now: `thopus checks the plan of round ${round}.`, means: NOTHING_YET, ...waits }
    case 'preparing':
      return {
        now: `thopus gets round ${round || 1} ready for an AI outside.`,
        means: 'It writes down what is asked, and gives the AI access to it.',
        ...waits,
        next: 'Nothing to do now: this page says when it needs you.',
      }
  }
}

/** A title inside a sentence: its first letter small. */
function lower(s: string): string {
  return s.charAt(0).toLowerCase() + s.slice(1)
}

/**
 * The three sentences of a wait that ends by itself, whatever the phase (#922).
 * What is being removed is for the Problem's page: its owner has nothing to do with it.
 */
function waitStory(): Pick<AppStory, 'now' | 'means' | 'next' | 'yours' | 'tone'> {
  return {
    now: 'Waiting for thopus to finish removing something.',
    means: 'What had a name this app needs is still going away, which mostly takes seconds.',
    next: 'Nothing to do: it goes on by itself.',
    yours: false,
    tone: 'progress',
  }
}

/** What the first of the app's work that waits for its project's daily budget says; undefined when none does (#943). */
function projectDay(problem: Problem, input: StoryInput): string | undefined {
  for (const t of workOf(problem, input.units, input.tasks)) {
    const said = waitsForProjectBudget(t)
    if (said) return said
  }
  return undefined
}

/** The whole project spent its day: its one item is in Decisions, so the app asks nothing of its own. */
function projectDayStory(said: string): Pick<AppStory, 'now' | 'means' | 'next' | 'yours' | 'tone'> {
  return {
    now: 'Waiting: today’s budget of its project is spent.',
    means: `${said}.`,
    next: 'Nothing to do: it goes on by itself then.',
    yours: false,
    tone: 'waiting',
  }
}

/** Whether a decision is what an app made from a repository asks next (#994): its page shows that in full. */
export const asksAdoption = (d: Decision): boolean => d.key.endsWith(`|${ADOPTION}`)

/** The three sentences of an app made from a repository that was there (#994). */
function adoptionStory(
  problem: Problem,
  stage: NonNullable<ReturnType<typeof adoptionStage>>,
): Pick<AppStory, 'now' | 'means' | 'next' | 'yours' | 'tone'> {
  const { now, means, next, tone } = adoptionWords(problem, stage)
  return { now, means, next, tone, yours: awaitsPerson(stage) }
}

/** The three sentences of a phase, before what waits on the owner. */
function phaseStory(
  problem: Problem,
  round: number,
  question: string | undefined,
  parts: number,
  ready: number,
  waitingPrompts: number,
  setupFault: string | undefined,
): Pick<AppStory, 'now' | 'means' | 'next' | 'yours' | 'tone'> {
  const next = round + 1
  switch (problem.status?.phase) {
    case 'HandWritten':
      return {
        now: 'Written by hand.',
        means: `No planner works on it: people write it and its ${PART.many}.`,
        next: 'Nothing waits on you here.',
        yours: false,
        tone: 'ok',
      }
    case 'Pending':
      return {
        now: 'Waiting for its first round.',
        means: `A planner agent turns your idea into ${PART.many} and the work to build them.`,
        next: 'Nothing to do: the first round starts by itself.',
        yours: false,
        tone: 'progress',
      }
    case 'Planning':
      return {
        now: `The planner is working on round ${round || 1}.`,
        means: 'It turns your idea and what you asked for into a plan.',
        next: 'Nothing to do now: this page says when it needs you.',
        yours: false,
        tone: 'progress',
      }
    case 'Applying':
      return {
        now: `thopus is setting up what round ${round} planned.`,
        means: `It makes the ${PART.many}, the crews and the work the plan names.`,
        next: 'Nothing to do now: the crews start on the work by themselves.',
        yours: false,
        tone: 'progress',
      }
    case 'NeedsInput':
      if (setupFault)
        return {
          now: 'It can’t go on: its setup needs a fix.',
          means: setupFault,
          next: SETUP_FIX,
          yours: true,
          tone: 'waiting',
        }
      return {
        now: 'The planner has a question for you.',
        means: question ?? 'It can’t go on until you answer.',
        next: `Answer it: your answer starts round ${next}.`,
        yours: true,
        tone: 'waiting',
      }
    case 'Failed':
      return {
        now: `Round ${round || 1} failed.`,
        means: 'The planner could not finish its plan, so nothing changed.',
        next: 'Ask for a change to try again.',
        yours: true,
        tone: 'error',
      }
    case 'Planned': {
      const built = parts
        ? ready === parts
          ? parts === 1
            ? `its ${PART.one} is ready`
            : `all ${parts} ${PART.many} are ready`
          : `${ready} of ${plural(parts, PART.one, PART.many)} ready`
        : `no ${PART.many} yet`
      return {
        now: `Round ${round} is planned: ${built}.`,
        means: waitingPrompts
          ? `What you asked for last waits for round ${next}, which starts by itself.`
          : 'The crews build it, issue by issue, and ship what passes review.',
        next: waitingPrompts
          ? `Nothing to do: round ${next} starts by itself.`
          : 'Nothing waits on you. Ask for a change any time.',
        yours: false,
        tone: 'ok',
      }
    }
    default:
      return {
        now: 'Not looked at yet.',
        means: 'thopus has not reported on it yet; it does within a minute.',
        next: 'Nothing to do yet.',
        yours: false,
        tone: 'unknown',
      }
  }
}

/** A round in a sentence: how it ended, then what it did. */
function storyRound(r: ProblemRoundView): StoryRound {
  const ending: Record<string, { said: string; tone: Tone }> = {
    Applied: { said: 'planned', tone: 'ok' },
    Tended: { said: 'looked after its work', tone: 'ok' },
    PlannerNeedsInput: { said: 'asked you a question', tone: 'waiting' },
    RoundFailed: { said: 'failed', tone: 'error' },
  }
  const how = r.ending ? ending[r.ending] : undefined
  const what = r.summary ?? r.question
  const line = [`Round ${r.round}`, how?.said].filter(Boolean).join(' ')
  return { round: r.round, line: what ? `${line}: ${what}` : `${line}.`, tone: how?.tone ?? 'progress' }
}

/**
 * What the app cost so far, in one line: its planning and the agent runs of
 * its work (the work that names it, or one of its parts). One line per app,
 * as the design review settled for the idea owner. With a daily budget it says
 * today's too.
 */
export function costLine(problem: Problem, units: Unit[], tasks: Task[]): string {
  const milli = appCostMilliUSD(problem, units, tasks)
  // An AI outside reports no cost: that is not nothing (#962).
  const untold =
    Boolean(problem.status?.runsWithoutCost) ||
    workOf(problem, units, tasks).some((t) => t.status?.runs?.some((r) => r.harness === HARNESS_EXTERNAL))
  const total = milli ? `${formatCost(milli)} so far` : untold ? 'Cost not reported' : 'Nothing spent yet'
  const today = todaySpend(problem)
  return today ? `${total} · ${today.line}` : total
}

/** What planning and the app's work cost, in thousandths of a US dollar. */
export function appCostMilliUSD(problem: Problem, units: Unit[], tasks: Task[]): number {
  const work = workOf(problem, units, tasks)
  const runs = work.flatMap((t) => t.status?.runs ?? []).reduce((sum, r) => sum + (r.costMilliUSD ?? 0), 0)
  return (problem.status?.costMilliUSD ?? 0) + runs
}

/** The app's work: what names it, and what names one of its parts. */
/** The app's work: on the app itself and on its parts. */
export function workOf(problem: Problem, units: Unit[], tasks: Task[]): Task[] {
  const ns = problem.metadata.namespace ?? ''
  const name = problem.metadata.name
  const parts = new Set(unitsOf(problem, units).map((u) => u.metadata.name))
  return tasks.filter(
    (t) =>
      (t.metadata.namespace ?? '') === ns &&
      (t.spec.problemRef?.name === name || (t.spec.unitRef?.name !== undefined && parts.has(t.spec.unitRef.name))),
  )
}
