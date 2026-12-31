// A Crew's writes from its page (design.md, UI actions): pause or resume it or
// its running Tasks, its parallel and release settings, a re-run of its failed release runs,
// a run of one of its schedules now, and its schedules: one more, one changed or
// taken away; and when its releases go out, where no app says so. And who
// works on what (#994): its own approval rules, who helps, who takes which
// label, and what an attempt may cost.
// server.mjs passes on only these requests; the CRD's rules decide whether they
// are accepted, so this file copies none of them: a refused write shows the API
// server's message.

import { signedFetch } from './account'
import { cadencePatch, pausedPatch, pauseRunsPatch } from './problems'
import {
  type InheritedApproval,
  RESOURCES,
  findCondition,
  resourcePath,
  type ApprovalRule,
  type Problem,
  type ProblemRelease,
  type Crew,
  type CrewSchedule,
  type PublishSource,
  type ReleaseCadence,
} from './types'
import { ApiError, errorFromResponse } from './watch'

/** The annotation that asks the operator to re-run a failed release's runs, once per value. */
export const RERUN_RELEASE = 'factory.thopus.io/rerun-release'

/** The annotation that asks the operator to run one of the Crew's schedules now; its value is the schedule's name. */
export const RUN_SCHEDULE = 'factory.thopus.io/run-schedule'

/** The label naming the Problem that made a Crew. */
export const LABEL_PROBLEM = 'factory.thopus.io/problem'

/** The annotation holding the release target a Crew's Problem last set on it (docs/plans/done/brief-release-target.md). */
export const PROBLEM_PUBLISH_RELEASES = 'factory.thopus.io/problem-publish-releases'

/** Where a Crew publishes its releases; undefined publishes nowhere. */
export type PublishReleases = NonNullable<Crew['spec']['publishReleases']>

/** Whether both send the same token to the same repository: another of either is a setting, the rest is not. */
export function samePlace(a: PublishReleases | undefined, b: PublishReleases | undefined): boolean {
  return (
    a?.github.repository === b?.github.repository && a?.github.tokenSecretRef.name === b?.github.tokenSecretRef.name
  )
}

/**
 * A Crew whose Problem sets where it publishes, as its ReleaseTarget condition
 * says: `set` while the two agree; `held` while the Crew was changed under the
 * Problem and publishes nothing. `target` is the one the Problem last set,
 * undefined when it can't be read.
 */
export interface ProblemTarget {
  problem: string
  held: boolean
  target?: PublishReleases
}

/** Who sets the Crew's release target: its Problem, or undefined for the Crew itself. */
export function problemTarget(crew: Crew): ProblemTarget | undefined {
  const cond = findCondition(crew.status?.conditions, 'ReleaseTarget')
  const problem = crew.metadata.labels?.[LABEL_PROBLEM]
  if (!cond || !problem) return undefined
  let target: PublishReleases | undefined
  try {
    const mark = JSON.parse(crew.metadata.annotations?.[PROBLEM_PUBLISH_RELEASES] ?? '') as Partial<PublishReleases>
    if (mark?.github?.repository) target = mark as PublishReleases
  } catch {
    target = undefined
  }
  return { problem, held: cond.status === 'False', target }
}

/**
 * The Problem's spec.releases with `unit`'s entry set to `publish`, its
 * requests kept, or without it when `publish` is undefined. Undefined when the
 * Problem has no entry for it.
 */
export function problemReleases(
  problem: Problem,
  unit: string,
  publish: PublishReleases | undefined,
): ProblemRelease[] | undefined {
  const releases = problem.spec.releases ?? []
  const i = releases.findIndex((r) => r.unit === unit)
  if (i < 0) return undefined
  if (!publish) return releases.filter((_, j) => j !== i)
  const { requests } = releases[i]
  const entry: ProblemRelease = { unit, ...publish, ...(requests ? { requests } : {}) }
  return releases.map((r, j) => (j === i ? entry : r))
}

/** A Crew's release settings as its form edits them; the token Secret by name only. */
export interface CrewReleaseSettings {
  tagReleases: boolean
  prepareReleases: boolean
  /**
   * Where releases are published; undefined publishes nowhere. latest says a
   * published release becomes the repository's Latest on GitHub; source,
   * the folder its source goes to, undefined publishing none.
   */
  publish?: { repository: string; tokenSecret: string; tagPrefix: string; latest: boolean; source?: PublishSource }
}

/** What goes before a release's tag in its source's tag: tagPrefix, else path + "/", and nothing for ".". */
export function sourceTagPrefix(source: PublishSource): string {
  if (source.tagPrefix !== undefined) return source.tagPrefix
  return source.path === '.' ? '' : `${source.path}/`
}

/** The settings a Crew has now, as its form starts. */
export function releaseSettings(crew: Crew): CrewReleaseSettings {
  const p = crew.spec.publishReleases
  return {
    tagReleases: Boolean(crew.spec.tagReleases),
    prepareReleases: Boolean(crew.spec.prepareReleases),
    publish: p
      ? {
          repository: p.github.repository,
          tokenSecret: p.github.tokenSecretRef.name,
          tagPrefix: p.tagPrefix ?? '',
          latest: p.latest !== false,
          source: p.source ? { ...p.source } : undefined,
        }
      : undefined,
  }
}

/** `edits` without those the Crew has now, so those fields follow the Crew again. */
export function settledEdits(crew: Crew, edits: Partial<CrewReleaseSettings>): Partial<CrewReleaseSettings> {
  const now = releaseSettings(crew)
  const left: Partial<CrewReleaseSettings> = { ...edits }
  for (const key of Object.keys(edits) as (keyof CrewReleaseSettings)[]) {
    if (JSON.stringify(edits[key]) === JSON.stringify(now[key])) delete left[key]
  }
  return Object.keys(left).length === Object.keys(edits).length ? edits : left
}

type Op = { op: 'add' | 'test'; path: string; value: unknown } | { op: 'remove'; path: string }

/**
 * The JSON patch from a Crew's settings to `next`: only what changed, so an
 * unchanged form sends nothing. Turning publishing off removes the field.
 * publishReleases is sent whole, so a patch that sets or removes it starts
 * with a test of `from`, the resourceVersion of the Crew its publish fields
 * were worked out from (the Crew's own by default): a Crew changed since is
 * refused rather than lose that change. server.mjs refuses it without one.
 */
export function releasePatch(crew: Crew, next: CrewReleaseSettings, from?: string): Op[] {
  const now = releaseSettings(crew)
  const ops: Op[] = []
  if (next.tagReleases !== now.tagReleases) ops.push({ op: 'add', path: '/spec/tagReleases', value: next.tagReleases })
  if (next.prepareReleases !== now.prepareReleases) {
    ops.push({ op: 'add', path: '/spec/prepareReleases', value: next.prepareReleases })
  }
  const same =
    next.publish?.repository === now.publish?.repository &&
    next.publish?.tokenSecret === now.publish?.tokenSecret &&
    next.publish?.tagPrefix === now.publish?.tagPrefix &&
    next.publish?.latest === now.publish?.latest &&
    next.publish?.source?.path === now.publish?.source?.path &&
    next.publish?.source?.tagPrefix === now.publish?.source?.tagPrefix
  if (same) return ops
  // The test leads the whole patch, where server.mjs looks for it, also when a
  // switch changed in the same save (thopus#31).
  const publish = publishPatch(crew, publishValue(next.publish), from)
  const test = publish[0].op === 'test' ? publish.slice(0, 1) : []
  return [...test, ...ops, ...publish.slice(test.length)]
}

/** The settings form's publish fields as a Crew's spec.publishReleases. */
export function publishValue(publish: CrewReleaseSettings['publish']): PublishReleases | undefined {
  if (!publish) return undefined
  const { repository, tokenSecret, tagPrefix, latest, source } = publish
  const value: PublishReleases = { github: { repository, tokenSecretRef: { name: tokenSecret } } }
  if (tagPrefix) value.tagPrefix = tagPrefix
  if (!latest) value.latest = false
  if (source) value.source = source.tagPrefix === undefined ? { path: source.path } : { ...source }
  return value
}

/**
 * The JSON patch that sets the Crew's spec.publishReleases to `value`, or
 * removes it, after a test of `from` (the Crew's resourceVersion by default).
 */
export function publishPatch(crew: Crew, value: PublishReleases | undefined, from?: string): Op[] {
  const ops: Op[] = [
    value ? { op: 'add', path: '/spec/publishReleases', value } : { op: 'remove', path: '/spec/publishReleases' },
  ]
  const resourceVersion = from ?? crew.metadata.resourceVersion
  if (resourceVersion !== undefined)
    ops.unshift({ op: 'test', path: '/metadata/resourceVersion', value: resourceVersion })
  return ops
}

/**
 * A Standard's proposal as the schedule a Crew takes it as: its name, cron and
 * goal as they are written, in the time zone the person gave. The proposal's
 * own zone is not copied: a Standard can't know where its Crews are, and the
 * API server writes UTC into a proposal that names none.
 */
export function takenSchedule(proposal: CrewSchedule, timeZone: string): CrewSchedule {
  return { name: proposal.name, cron: proposal.cron, timeZone: timeZone.trim(), goal: proposal.goal }
}

/**
 * The JSON patch that adds one schedule to a Crew: an append, so it changes
 * and drops none of the schedules the Crew has. server.mjs makes the list for
 * a Crew without one; a name the Crew already uses is the API server's to refuse.
 */
export function addSchedulePatch(schedule: CrewSchedule): Op[] {
  return [{ op: 'add', path: '/spec/schedules/-', value: schedule }]
}

/**
 * The JSON patch that makes `next` of the Crew's schedule at `at`, which the
 * page read as `was`, or takes it away when null. server.mjs compares `was`
 * with what is stored, so nobody's change of it is lost.
 */
export function schedulePatch(at: number, was: CrewSchedule, next: CrewSchedule | null) {
  const path = `/spec/schedules/${at}`
  return [{ op: 'test', path, value: was }, next ? { op: 'replace', path, value: next } : { op: 'remove', path }]
}

/** The fields that say who helps a Crew and who takes which label. */
export type CrewChoices = Pick<Crew['spec'], 'triager' | 'specWriter' | 'specApproval' | 'verifier' | 'routes'>

/** What to make of some of them: null takes one away, and one left out stays as it is. */
export type CrewChange = { [K in keyof CrewChoices]?: NonNullable<CrewChoices[K]> | null }

/** What a Crew has of one choice; undefined for none. The API server keeps an empty list as one. */
function chosen<K extends keyof CrewChoices>(crew: CrewChoices, key: K): CrewChoices[K] {
  const value = crew[key]
  return Array.isArray(value) && !value.length ? undefined : value
}

/**
 * The JSON patch that makes `change` of the Crew the page read, `was`: a test of each field that differs, null
 * for none, then what it becomes. server.mjs compares the tests with what is stored, so a stale page never undoes
 * a choice. Who approves a plan goes with the agent that writes it. Empty when nothing differs.
 */
export function choicesPatch(was: CrewChoices, change: CrewChange): Op[] {
  const writer = change.specWriter === undefined ? was.specWriter : change.specWriter
  const next: CrewChange = writer ? change : { ...change, specApproval: null }
  const keys = (Object.keys(next) as (keyof CrewChoices)[]).filter(
    (key) => next[key] !== undefined && JSON.stringify(next[key]) !== JSON.stringify(chosen(was, key) ?? null),
  )
  return [
    ...keys.map((key): Op => ({ op: 'test', path: `/spec/${key}`, value: chosen(was, key) ?? null })),
    ...keys.map((key): Op =>
      next[key] === null
        ? { op: 'remove', path: `/spec/${key}` }
        : { op: 'add', path: `/spec/${key}`, value: next[key] },
    ),
  ]
}

/** A Crew that wasn't changed, and why; `stale` when somebody changed it meanwhile. */
export interface CrewFailure {
  name: string
  error: unknown
  stale: boolean
}

/**
 * Makes `change` of several Crews. With more than one, each is tried first, and when the API server would refuse
 * one, none is written (`tried`); then each is written, and one that fails keeps what it had.
 */
export async function setChoicesOfAll(
  writer: CrewWriter,
  crews: Crew[],
  change: CrewChange,
): Promise<{ failed: CrewFailure[]; tried: boolean }> {
  const patches = crews
    .map(({ metadata, spec }) => ({
      ns: metadata.namespace ?? '',
      name: metadata.name,
      ops: choicesPatch(spec, change),
    }))
    .filter((p) => p.ops.length)
  const send = async (dryRun: boolean) => {
    const answers = await Promise.all(
      patches.map(async ({ ns, name, ops }): Promise<CrewFailure | undefined> => {
        try {
          await writer.setChoices(ns, name, ops, dryRun)
          return undefined
        } catch (error) {
          return { name, error, stale: error instanceof ApiError && error.code === 409 }
        }
      }),
    )
    return answers.filter((f) => f !== undefined)
  }
  const refused = patches.length > 1 ? await send(true) : []
  return refused.length ? { failed: refused, tried: true } : { failed: await send(false), tried: false }
}

/** Pauses, sets and re-runs a Crew; each rejects with the API's message when it refuses. */
export interface CrewWriter {
  /**
   * Sets spec.paused: true stops the Crew picking up issues, false resumes it;
   * with `runsPaused` (spec.pauseRuns is set) a resume unsets pauseRuns too.
   */
  setPaused(namespace: string, name: string, paused: boolean, runsPaused?: boolean): Promise<void>
  /** Sets spec.pauseRuns (with spec.paused when true): true pauses the Crew's running Tasks, false resumes them. */
  setPauseRuns(namespace: string, name: string, pauseRuns: boolean): Promise<void>
  /** Sets spec.parallel, sent as given so the API server judges it. */
  setParallel(namespace: string, name: string, parallel: number): Promise<void>
  /** Sends a JSON patch of releasePatch; an empty one sends nothing. */
  setReleases(namespace: string, name: string, ops: Op[]): Promise<void>
  /** Sets the re-run annotation to `value`, new on each click. */
  rerunRelease(namespace: string, name: string, value: string): Promise<void>
  /** Asks the operator to run the Crew's schedule `schedule` now: sets the run-schedule annotation to its name. */
  runSchedule(namespace: string, name: string, schedule: string): Promise<void>
  /** Adds `schedule` to the Crew's spec.schedules, sent as given so the API server judges it. */
  addSchedule(namespace: string, name: string, schedule: CrewSchedule): Promise<void>
  /** Changes the schedule at `at`, which the page read as `was`, or takes it away when null. */
  setSchedule(namespace: string, name: string, at: number, was: CrewSchedule, next: CrewSchedule | null): Promise<void>
  /** Sets how often its releases go out, from what the page read. An app writes its own on the crews it made. */
  setCadence(namespace: string, name: string, was: ReleaseCadence | undefined, next: ReleaseCadence): Promise<void>
  /**
   * Sends a JSON patch of choicesPatch; with `dryRun` the API server only says whether it would take it. The UI
   * server takes it only from a person signed in who may change the project's settings.
   */
  setChoices(namespace: string, name: string, ops: Op[], dryRun?: boolean): Promise<void>
  /** Sets the Crew's own approval rules, from those the page read (`was`), by the same right; none takes them away. */
  setApproval(namespace: string, name: string, was: ApprovalRule[], rules: ApprovalRule[]): Promise<void>
  /** Leaves `keep` of the rules that came with other parts' code, from those the page read (`was`), by the same right. */
  setInherited(namespace: string, name: string, was: InheritedApproval[], keep: InheritedApproval[]): Promise<void>
  /** Sets what one attempt at an issue may cost, sent as given; null takes the Crew's own limit away. */
  setTaskBudget(namespace: string, name: string, usd: number | string | null): Promise<void>
}

/** Writes through the /k8s proxy, relative to the page like the watches. */
export class LiveCrewWriter implements CrewWriter {
  private readonly baseUrl: string
  private readonly fetchImpl: typeof fetch

  constructor(baseUrl: string, fetchImpl: typeof fetch = signedFetch) {
    this.baseUrl = baseUrl
    this.fetchImpl = fetchImpl
  }

  setPaused(namespace: string, name: string, paused: boolean, runsPaused?: boolean): Promise<void> {
    return this.patch(namespace, name, 'application/json-patch+json', pausedPatch(paused, runsPaused))
  }

  setPauseRuns(namespace: string, name: string, pauseRuns: boolean): Promise<void> {
    return this.patch(namespace, name, 'application/json-patch+json', pauseRunsPatch(pauseRuns))
  }

  setParallel(namespace: string, name: string, parallel: number): Promise<void> {
    return this.patch(namespace, name, 'application/json-patch+json', [
      { op: 'add', path: '/spec/parallel', value: parallel },
    ])
  }

  async setReleases(namespace: string, name: string, ops: Op[]): Promise<void> {
    if (ops.length) await this.patch(namespace, name, 'application/json-patch+json', ops)
  }

  rerunRelease(namespace: string, name: string, value: string): Promise<void> {
    return this.patch(namespace, name, 'application/merge-patch+json', {
      metadata: { annotations: { [RERUN_RELEASE]: value } },
    })
  }

  runSchedule(namespace: string, name: string, schedule: string): Promise<void> {
    return this.patch(namespace, name, 'application/merge-patch+json', {
      metadata: { annotations: { [RUN_SCHEDULE]: schedule } },
    })
  }

  addSchedule(namespace: string, name: string, schedule: CrewSchedule): Promise<void> {
    return this.patch(namespace, name, 'application/json-patch+json', addSchedulePatch(schedule))
  }

  setSchedule(
    namespace: string,
    name: string,
    at: number,
    was: CrewSchedule,
    next: CrewSchedule | null,
  ): Promise<void> {
    return this.patch(namespace, name, 'application/json-patch+json', schedulePatch(at, was, next))
  }

  setCadence(namespace: string, name: string, was: ReleaseCadence | undefined, next: ReleaseCadence): Promise<void> {
    return this.patch(namespace, name, 'application/json-patch+json', cadencePatch(was, next))
  }

  setChoices(namespace: string, name: string, ops: Op[], dryRun = false): Promise<void> {
    return this.patch(namespace, name, 'application/json-patch+json', ops, dryRun)
  }

  setApproval(namespace: string, name: string, was: ApprovalRule[], rules: ApprovalRule[]): Promise<void> {
    return this.patch(namespace, name, 'application/json-patch+json', [
      { op: 'test', path: '/spec/approval', value: was },
      { op: 'add', path: '/spec/approval', value: rules },
    ])
  }

  setInherited(namespace: string, name: string, was: InheritedApproval[], keep: InheritedApproval[]): Promise<void> {
    return this.patch(namespace, name, 'application/json-patch+json', [
      { op: 'test', path: '/spec/inheritedApproval', value: was },
      { op: 'add', path: '/spec/inheritedApproval', value: keep },
    ])
  }

  setTaskBudget(namespace: string, name: string, usd: number | string | null): Promise<void> {
    return this.patch(namespace, name, 'application/merge-patch+json', { spec: { taskBudgetUSD: usd } })
  }

  private async patch(namespace: string, name: string, type: string, body: unknown, dryRun = false): Promise<void> {
    const path = `${resourcePath(RESOURCES.crews, namespace)}/${encodeURIComponent(name)}${dryRun ? '?dryRun=All' : ''}`
    const res = await this.fetchImpl(`${this.baseUrl}${path}`, {
      method: 'PATCH',
      headers: { 'Content-Type': type, Accept: 'application/json' },
      body: JSON.stringify(body),
    })
    if (!res.ok) throw await errorFromResponse(res)
  }
}
