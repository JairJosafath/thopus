// The UI's writes to a Problem: create one from an idea, add a follow-up prompt
// to one, pause or resume one or its running Tasks and, with actions on, set its autopilot,
// parallel and releases, answer an item of a request source and, as a person
// signed in, answer about a template. server.mjs passes exactly these requests on and
// nothing else; the CRD's rules decide whether they are accepted, so this file
// copies none of them: a refused write shows the API server's message.

import { signedFetch } from './account'
import {
  GROUP,
  VERSION,
  resourcePath,
  RESOURCES,
  type Layout,
  type ApprovalRule,
  type Problem,
  type ProblemAutopilot,
  type ProblemContextChange,
  type ProblemRelease,
  type ReleaseCadence,
} from './types'
import type { SourceAnswer } from '../model/requests'
import { ApiError, errorFromResponse, PATCH_REJECTED } from './watch'

/** What a new Problem may choose besides its idea; each unset leaves the factory's default. */
export interface ProblemOptions {
  autopilot?: ProblemAutopilot
  /** How many issues each of its Crews works on at once; sent as given, so the API server judges it. */
  parallel?: number | string
  /** Whether its Units share a repository; unset is the Project's. It counts from the first plan: a Unit keeps its place. */
  layout?: Layout
  /** The Git host its repositories go to, one of the project's by name; unset is the CRD's default, `gitea` (#982). */
  gitHost?: string
  /** The agent that plans it, one of the project's by name; unset is the CRD's default, `planner` (#962). */
  planner?: string
}

/**
 * The Problem to POST: only its name, idea and, when chosen, its autopilot mode,
 * parallel, layout, Git host and planner; the factory fills in the rest.
 */
export function problemManifest(namespace: string, name: string, idea: string, options: ProblemOptions = {}): Problem {
  const spec: Problem['spec'] = { idea }
  if (options.autopilot) spec.autopilot = options.autopilot
  if (options.parallel !== undefined && options.parallel !== '') spec.parallel = options.parallel as number
  if (options.layout) spec.layout = options.layout
  if (options.gitHost) spec.gitProviderRef = { name: options.gitHost }
  if (options.planner) spec.agents = { planner: { name: options.planner } }
  return {
    apiVersion: `${GROUP}/${VERSION}`,
    kind: 'Problem',
    metadata: { name, namespace },
    spec,
  }
}

/** The repository a person has already, as an app is made from it (#994); no checkCommand is `make check`. */
export interface AskedRepository {
  repository: string
  checkCommand?: string
  /** The project's Git host it is on; unset is the CRD's default. */
  gitHost?: string
}

/** The Problem to POST for a repository that is there: no idea, so nothing plans it. */
export function adoptionManifest(namespace: string, name: string, asked: AskedRepository): Problem {
  const { repository, checkCommand, gitHost } = asked
  return {
    apiVersion: `${GROUP}/${VERSION}`,
    kind: 'Problem',
    metadata: { name, namespace },
    spec: {
      adopt: checkCommand ? { repository, checkCommand } : { repository },
      ...(gitHost ? { gitProviderRef: { name: gitHost } } : {}),
    },
  }
}

/** The JSON patch that appends one prompt; server.mjs passes on only this, pausedPatch and pauseRunsPatch. */
export function promptPatch(prompt: string): [{ op: 'add'; path: '/spec/prompts/-'; value: string }] {
  return [{ op: 'add', path: '/spec/prompts/-', value: prompt }]
}

/** The JSON patch that asks for a change of the open context, which the operator makes (#808). */
export function contextChangePatch(
  change: ProblemContextChange,
): [{ op: 'add'; path: '/spec/contextChanges/-'; value: ProblemContextChange }] {
  return [{ op: 'add', path: '/spec/contextChanges/-', value: change }]
}

type PauseOp = { op: 'add'; path: '/spec/paused' | '/spec/pauseRuns'; value: boolean }

/**
 * The JSON patch that pauses (true) or resumes (false) a Problem and every Crew
 * it made. A resume while its runs are paused (`runsPaused`, spec.pauseRuns as
 * the page shows it) unsets pauseRuns too, as the CRD takes pauseRuns only
 * with paused: Resume resumes everything.
 */
export function pausedPatch(paused: boolean, runsPaused = false): PauseOp[] {
  const ops: PauseOp[] = [{ op: 'add', path: '/spec/paused', value: paused }]
  if (!paused && runsPaused) ops.push({ op: 'add', path: '/spec/pauseRuns', value: false })
  return ops
}

/**
 * The JSON patch that pauses (true) the running Tasks of a Problem or a Crew at
 * their next tool boundary, or resumes them (false). Pausing them sets paused
 * too, which the CRD needs; resuming them leaves paused as it is, so a drained
 * Problem or Crew stays drained.
 */
export function pauseRunsPatch(pauseRuns: boolean): PauseOp[] {
  return pauseRuns
    ? [
        { op: 'add', path: '/spec/paused', value: true },
        { op: 'add', path: '/spec/pauseRuns', value: true },
      ]
    : [{ op: 'add', path: '/spec/pauseRuns', value: false }]
}

/** A Problem's settings the UI sets with actions on; each one given is set, the rest left as they are. */
export interface ProblemSettings {
  autopilot?: ProblemAutopilot
  /** Sent as given, so the API server judges it. */
  parallel?: number | string
  /** What the app's agents may cost in a UTC day, in US dollars; sent as given too, and null takes the budget off. */
  dailyBudgetUSD?: number | string | null
  /** The whole list: an entry added or removed is the list without or with it. */
  releases?: ProblemRelease[]
  /**
   * The resourceVersion of the Problem the releases were worked out from. A
   * releases write sends it as a precondition, so it never replaces a list
   * someone else changed meanwhile; server.mjs refuses releases without it.
   */
  resourceVersion?: string
}

type SettingsOp = { op: 'add' | 'test'; path: string; value: unknown } | { op: 'remove'; path: string }

/**
 * The JSON patch that sets each of the settings given; server.mjs passes on
 * only these paths. With releases it starts with a test of the Problem's
 * resourceVersion, so a patch worked out from a stale Problem is refused.
 */
export function settingsPatch(settings: ProblemSettings): SettingsOp[] {
  const ops: SettingsOp[] = []
  if (settings.releases !== undefined && settings.resourceVersion !== undefined)
    ops.push({ op: 'test', path: '/metadata/resourceVersion', value: settings.resourceVersion })
  if (settings.autopilot !== undefined) ops.push({ op: 'add', path: '/spec/autopilot', value: settings.autopilot })
  if (settings.parallel !== undefined) ops.push({ op: 'add', path: '/spec/parallel', value: settings.parallel })
  if (settings.dailyBudgetUSD === null) ops.push({ op: 'remove', path: '/spec/dailyBudgetUSD' })
  else if (settings.dailyBudgetUSD !== undefined)
    ops.push({ op: 'add', path: '/spec/dailyBudgetUSD', value: settings.dailyBudgetUSD })
  if (settings.releases !== undefined) ops.push({ op: 'add', path: '/spec/releases', value: settings.releases })
  return ops
}

/** A person's answer to a template that waits (spec.templateAnswer). */
export type TemplateAnswer = 'Yes' | 'No'

/**
 * The merge patch that answers about the template whose files have `digest`,
 * as status.draft names them; server.mjs passes on only this, for a person
 * signed in, while those files wait.
 */
export function templateAnswerPatch(digest: string, answer: TemplateAnswer) {
  return { spec: { templateAnswer: { digest, answer } } }
}

/**
 * The JSON patch that sets an app's approval rules (#994): a test of the whole list as the page read it, then
 * the whole new one. server.mjs compares the first with what is stored, so a stale page never undoes a rule.
 */
export function approvalPatch(was: ApprovalRule[], rules: ApprovalRule[]) {
  const path = '/spec/crewDefaults/approval'
  return [
    { op: 'test', path, value: was },
    { op: 'add', path, value: rules },
  ]
}

/** The JSON patch that names another agent that plans an app, as the page read who does (#962). */
export function plannerPatch(was: string, planner: string) {
  const path = '/spec/agents/planner'
  return [
    { op: 'test', path, value: { name: was } },
    { op: 'add', path, value: { name: planner } },
  ]
}

/**
 * The merge patch that sets what one attempt at an issue may cost in an app's crews (#994), or takes it away
 * with null. It makes crewDefaults where there is none, and leaves the rules in it.
 */
export function appTaskBudgetPatch(usd: number | string | null) {
  return { spec: { crewDefaults: { taskBudgetUSD: usd } } }
}

type SourceOp = { op: 'add' | 'remove' | 'test'; path: string; value?: unknown }

/**
 * What the UI says when the API server refuses an answer's tests: the entry
 * changed between the UI server's read and its write, answered by someone
 * else at the same moment (#272).
 */
export const STALE_SOURCE_ANSWER =
  'The page is out of date: this request source changed as it was answered, perhaps by someone else. Look again and answer once more if it still waits.'

/**
 * The JSON patch that answers an item of a request source: a test of the whole
 * entry as the page read it, then, for each of accepted and declined that
 * changes, an add of the list it becomes, or a remove when it ends up empty
 * and the entry had it.
 * The test binds the index to the entry and fails a page that is out of date
 * (the operator never writes the spec, so nothing else moves it); server.mjs
 * checks the test against the stored Problem and passes on only these paths.
 */
export function sourceAnswerPatch(answer: SourceAnswer): SourceOp[] {
  const at = `/spec/requestSources/${answer.index}`
  const ops: SourceOp[] = [{ op: 'test', path: at, value: answer.entry }]
  for (const field of ['accepted', 'declined'] as const) {
    const list = answer[field]
    const was = answer.entry[field]
    if (list !== undefined) {
      if (JSON.stringify(list) !== JSON.stringify(was)) ops.push({ op: 'add', path: `${at}/${field}`, value: list })
    } else if (was !== undefined) {
      ops.push({ op: 'remove', path: `${at}/${field}` })
    }
  }
  return ops
}

// Words that say little about the app, skipped when naming it.
const FILLER = new Set(
  'a an the and or for to of in on at by with where which that who whose is are be can i we my our me us app apps want build make'.split(
    ' ',
  ),
)
const NAME_WORDS = 3
const NAME_MAX = 40

/**
 * A name for a new Problem from the first few telling words of its idea, such as
 * "plant-watering-reminders", made unique against the names taken; "app" when
 * the idea has no usable words.
 */
export function nameFromIdea(idea: string, taken: string[]): string {
  const words = (
    idea
      .toLowerCase()
      .normalize('NFKD')
      .replace(/[̀-ͯ]/g, '')
      .match(/[a-z0-9]+/g) ?? []
  ).filter((w) => !FILLER.has(w))
  let base = ''
  for (const word of words.slice(0, NAME_WORDS)) {
    const next = base ? `${base}-${word}` : word
    if (next.length > NAME_MAX) break
    base = next
  }
  base ||= 'app'
  const used = new Set(taken)
  if (!used.has(base)) return base
  for (let n = 2; ; n++) {
    const name = `${base}-${n}`
    if (!used.has(name)) return name
  }
}

/** The JSON patch that sets how often releases go out, on a Problem or a Crew, from what the page read. */
export function cadencePatch(was: ReleaseCadence | undefined, next: ReleaseCadence) {
  const path = '/spec/releaseCadence'
  return [
    { op: 'test', path, value: was ?? null },
    { op: 'add', path, value: next },
  ]
}

/** Creates Problems, adds prompts to them, pauses or resumes them and sets their settings; rejects with the API's message when it refuses. */
export interface ProblemWriter {
  /** Each unset option leaves the factory's default. */
  create(namespace: string, name: string, idea: string, options?: ProblemOptions): Promise<void>
  /** Creates one from a repository that is there; thopus writes nothing there before the repository says yes. */
  adopt(namespace: string, name: string, asked: AskedRepository): Promise<void>
  addPrompt(namespace: string, name: string, prompt: string): Promise<void>
  /**
   * Sets spec.paused: true pauses the Problem and its Crews, false resumes them;
   * with `runsPaused` (spec.pauseRuns is set) a resume unsets pauseRuns too.
   */
  setPaused(namespace: string, name: string, paused: boolean, runsPaused?: boolean): Promise<void>
  /** Sets spec.pauseRuns (with spec.paused when true): true pauses running Tasks, false resumes them. */
  setPauseRuns(namespace: string, name: string, pauseRuns: boolean): Promise<void>
  /** Sets spec.autopilot, spec.parallel, spec.dailyBudgetUSD or spec.releases; the UI server refuses it with actions off. */
  setSettings(namespace: string, name: string, settings: ProblemSettings): Promise<void>
  /**
   * Accepts or declines an item of a request source: sets that entry's accepted
   * and declined under spec.requestSources and nothing else of it; the UI
   * server refuses it with actions off.
   */
  answerSourceRequest(namespace: string, name: string, answer: SourceAnswer): Promise<void>
  /** Says Yes or No to the template whose files have `digest`; the UI server takes it only from a person signed in. */
  answerTemplate(namespace: string, name: string, digest: string, answer: TemplateAnswer): Promise<void>
  /**
   * Sets which changes of its parts wait for a person, from the list the page read (`was`); the UI server takes
   * it only from a person signed in who may change the project's settings, and refuses it once the list changed.
   */
  setApproval(namespace: string, name: string, was: ApprovalRule[], rules: ApprovalRule[]): Promise<void>
  /**
   * Names another agent that plans it, in place of the one the page read (`was`); the UI server takes it only from a
   * person signed in who may change the project's settings, and only an agent that can plan.
   */
  setPlanner(namespace: string, name: string, was: string, planner: string): Promise<void>
  /** Sets what one attempt at an issue may cost in all its crews, sent as given; null takes the limit off. */
  setTaskBudget(namespace: string, name: string, usd: number | string | null): Promise<void>
  /** Sets how often the releases of the crews it made go out, from what the page read (`was`). */
  setCadence(namespace: string, name: string, was: ReleaseCadence | undefined, next: ReleaseCadence): Promise<void>
  /** Asks for a change of the open context (spec.contextChanges); the UI server refuses it with actions off. */
  addContextChange(namespace: string, name: string, change: ProblemContextChange): Promise<void>
}

/** Writes through the /k8s proxy, relative to the page like the watches. */
export class LiveProblemWriter implements ProblemWriter {
  private readonly baseUrl: string
  private readonly fetchImpl: typeof fetch

  constructor(baseUrl: string, fetchImpl: typeof fetch = signedFetch) {
    this.baseUrl = baseUrl
    this.fetchImpl = fetchImpl
  }

  async create(namespace: string, name: string, idea: string, options?: ProblemOptions): Promise<void> {
    await this.post(problemManifest(namespace, name, idea, options))
  }

  async adopt(namespace: string, name: string, asked: AskedRepository): Promise<void> {
    await this.post(adoptionManifest(namespace, name, asked))
  }

  private async post(problem: Problem): Promise<void> {
    await this.send(`${this.baseUrl}${resourcePath(RESOURCES.problems, problem.metadata.namespace)}`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
      body: JSON.stringify(problem),
    })
  }

  async addPrompt(namespace: string, name: string, prompt: string): Promise<void> {
    await this.patch(namespace, name, promptPatch(prompt))
  }

  async setPaused(namespace: string, name: string, paused: boolean, runsPaused?: boolean): Promise<void> {
    await this.patch(namespace, name, pausedPatch(paused, runsPaused))
  }

  async setPauseRuns(namespace: string, name: string, pauseRuns: boolean): Promise<void> {
    await this.patch(namespace, name, pauseRunsPatch(pauseRuns))
  }

  async setSettings(namespace: string, name: string, settings: ProblemSettings): Promise<void> {
    await this.patch(namespace, name, settingsPatch(settings))
  }

  async answerSourceRequest(namespace: string, name: string, answer: SourceAnswer): Promise<void> {
    try {
      await this.patch(namespace, name, sourceAnswerPatch(answer))
    } catch (err) {
      if (err instanceof ApiError && err.code === 422 && err.message === PATCH_REJECTED) {
        throw new ApiError(err.code, STALE_SOURCE_ANSWER)
      }
      throw err
    }
  }

  async addContextChange(namespace: string, name: string, change: ProblemContextChange): Promise<void> {
    await this.patch(namespace, name, contextChangePatch(change))
  }

  async setApproval(namespace: string, name: string, was: ApprovalRule[], rules: ApprovalRule[]): Promise<void> {
    await this.patch(namespace, name, approvalPatch(was, rules))
  }

  async setPlanner(namespace: string, name: string, was: string, planner: string): Promise<void> {
    await this.patch(namespace, name, plannerPatch(was, planner))
  }

  async setTaskBudget(namespace: string, name: string, usd: number | string | null): Promise<void> {
    await this.patch(namespace, name, appTaskBudgetPatch(usd), 'application/merge-patch+json')
  }

  async setCadence(
    namespace: string,
    name: string,
    was: ReleaseCadence | undefined,
    next: ReleaseCadence,
  ): Promise<void> {
    await this.patch(namespace, name, cadencePatch(was, next))
  }

  async answerTemplate(namespace: string, name: string, digest: string, answer: TemplateAnswer): Promise<void> {
    await this.patch(namespace, name, templateAnswerPatch(digest, answer), 'application/merge-patch+json')
  }

  private async patch(
    namespace: string,
    name: string,
    ops: unknown,
    type = 'application/json-patch+json',
  ): Promise<void> {
    const path = `${resourcePath(RESOURCES.problems, namespace)}/${encodeURIComponent(name)}`
    await this.send(`${this.baseUrl}${path}`, {
      method: 'PATCH',
      headers: { 'Content-Type': type, Accept: 'application/json' },
      body: JSON.stringify(ops),
    })
  }

  private async send(url: string, init: RequestInit): Promise<void> {
    const res = await this.fetchImpl(url, init)
    if (!res.ok) throw await errorFromResponse(res)
  }
}
