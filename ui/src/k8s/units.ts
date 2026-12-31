// The Unit page's writes, with actions on (design.md, UI actions): retry
// a Failed scaffold through factory.thopus.io/retry annotation, answer the
// Standard's files left out through factory.thopus.io/standard-take or
// factory.thopus.io/standard-keep, set when CI runs the full check (spec.checks),
// approve the version waiting at one of its deploy targets (spec.deploy[i].approved),
// go back to a version there and follow new ones again (spec.deploy[i].version, #994),
// set where it ships and in what order (spec.deploy, #994), set what it
// promises (spec.operations, #994),
// start a Task from a goal with the Unit's Crew, and start a Benchmark on it
// (docs/plans/done/harness-choice.md, step 11). server.mjs passes on
// exactly these requests; the CRDs decide the rest, so a refused write shows
// the API server's message and nothing here copies their rules.

import { signedFetch } from './account'
import type { NewBenchmark } from '../model/benchmarkForm'
import { approvePatch } from '../model/deploys'
import { versionPatch } from '../model/goBack'
import type { PromiseOp } from '../model/operations'
import type { Stop } from '../model/whereItGoes'
import {
  GROUP,
  VERSION,
  resourcePath,
  RESOURCES,
  type ChecksMode,
  type UnitDeploy,
  type Benchmark,
  type Crew,
  type Task,
} from './types'
import { ApiError, errorFromResponse, PATCH_REJECTED } from './watch'

/** What the UI says when the approval's tests fail: the entry changed since the page read it (#1461). */
export const STALE_APPROVAL =
  'The page is out of date: this deploy changed since it was read, perhaps approved by someone else. Look again and approve once more if it still waits.'

/** What the UI says when the entry a person goes back at changed since the page read it (#994). */
export const STALE_VERSION =
  'Somebody changed where this goes meanwhile, so nothing was saved. Look again at how it is now.'

/** The annotation whose new value makes the operator try a Failed Unit's scaffold again. */
export const RETRY_ANNOTATION = 'factory.thopus.io/retry'

/** The merge patch that retries a scaffold: the annotation set to `at`, a value it never had. */
export function retryPatch(at: Date): { metadata: { annotations: Record<string, string> } } {
  return { metadata: { annotations: { [RETRY_ANNOTATION]: at.toISOString() } } }
}

/** The annotation that makes the operator take the Standard's version, at its value's ref, of the files left out. */
export const STANDARD_TAKE_ANNOTATION = 'factory.thopus.io/standard-take'

/** The annotation that makes the operator keep the repository's version, at its value's ref, of the files left out. */
export const STANDARD_KEEP_ANNOTATION = 'factory.thopus.io/standard-keep'

/** A person's answer to the Standard's files left out: take the Standard's version, or keep the repository's. */
export type StandardAnswer = 'take' | 'keep'

/**
 * The merge patch that answers the files left out: the answer's annotation set
 * to `ref`, the Standard's ref in the Unit's status, which the operator
 * checks it against.
 */
export function standardAnswerPatch(
  answer: StandardAnswer,
  ref: string,
): { metadata: { annotations: Record<string, string> } } {
  const key = answer === 'take' ? STANDARD_TAKE_ANNOTATION : STANDARD_KEEP_ANNOTATION
  return { metadata: { annotations: { [key]: ref } } }
}

/** A Task before the API server names it. */
export type NewTask = Omit<Task, 'metadata'> & { metadata: { generateName: string; namespace: string } }

/**
 * The Task to POST for a goal: kind Implement, the Unit, and the
 * implementer and reviewer of its Crew; named by the API server after the
 * Unit. The goal goes as given, so the CRD judges an empty one.
 */
export function taskManifest(namespace: string, unit: string, crew: Crew, goal: string): NewTask {
  return {
    apiVersion: `${GROUP}/${VERSION}`,
    kind: 'Task',
    metadata: { generateName: `${unit}-`, namespace },
    spec: {
      kind: 'Implement',
      unitRef: { name: unit },
      agentRef: { name: crew.spec.implementer.name },
      reviewerRef: { name: crew.spec.reviewer.name },
      goal,
    },
  }
}

/** The JSON patch that sets spec.checks; the CRD's enum judges the value. */
export function checksPatch(checks: ChecksMode): { op: 'add'; path: '/spec/checks'; value: ChecksMode }[] {
  return [{ op: 'add', path: '/spec/checks', value: checks }]
}

/** The JSON patch that chooses the checks that guard its main, as the page read them; server.mjs takes only proposed ones. */
export function checkContextsPatch(was: string[] | undefined, checks: string[]) {
  const path = '/spec/checkContexts'
  return [
    { op: 'test', path, value: was ?? null },
    { op: 'add', path, value: checks },
  ]
}

/** The JSON patch of where a Unit ships: the whole list, after a test of the generation it was worked out from. */
export function deployPatch(generation: number, stops: Stop[]) {
  return [
    { op: 'test', path: '/metadata/generation', value: generation },
    { op: 'add', path: '/spec/deploy', value: stops },
  ]
}

/** One Unit's new list, and the generation the page worked it out from. */
export interface DeployChange {
  name: string
  generation: number
  stops: Stop[]
}

/** A Unit whose list wasn't changed, and why; `stale` when somebody changed the Unit meanwhile. */
export interface DeployFailure {
  name: string
  error: unknown
  stale: boolean
}

/**
 * Sets where several Units ship. Each is tried first, and when the API server
 * would refuse one, none is written (`tried`); then each is written, and one
 * that fails keeps the list it had.
 */
export async function setDeploys(
  writer: UnitWriter,
  namespace: string,
  changes: DeployChange[],
): Promise<{ failed: DeployFailure[]; tried: boolean }> {
  const send = async (dryRun: boolean) => {
    const answers = await Promise.all(
      changes.map(async ({ name, generation, stops }): Promise<DeployFailure | undefined> => {
        try {
          await writer.setDeploy(namespace, name, generation, stops, dryRun)
          return undefined
        } catch (error) {
          return { name, error, stale: error instanceof ApiError && error.code === 409 }
        }
      }),
    )
    return answers.filter((f) => f !== undefined)
  }
  const refused = await send(true)
  return refused.length ? { failed: refused, tried: true } : { failed: await send(false), tried: false }
}

/**
 * Retries a Unit's scaffold, answers its Standard's files left out, sets
 * its checks and starts Tasks on it; rejects with the API's message when it
 * refuses.
 */
export interface UnitWriter {
  retry(namespace: string, name: string): Promise<void>
  /** Takes or keeps the files left out at `ref`, the Standard's ref in the Unit's status. */
  answerStandard(namespace: string, name: string, answer: StandardAnswer, ref: string): Promise<void>
  setChecks(namespace: string, name: string, checks: ChecksMode): Promise<void>
  /**
   * Chooses, of the checks proposed for its repository, those that guard main (#994), from what the page read
   * (`was`). The UI server takes it only from a person who may change the project's settings; it rejects with a 409
   * when the checks or the proposal changed.
   */
  setCheckContexts(namespace: string, name: string, was: string[] | undefined, checks: string[]): Promise<void>
  /**
   * Approves `version` at spec.deploy's entry `index`, which must still be as
   * the page read it, `entry`: its target, and its approval or that it had
   * none. Rejects with STALE_APPROVAL when it no longer is.
   */
  approveDeploy(namespace: string, name: string, index: number, entry: UnitDeploy, version: string): Promise<void>
  /**
   * Keeps spec.deploy's entry `index` on `version`, approved in the same
   * write, or without one lets it follow new versions again. The entry must
   * still be as the page read it; rejects with STALE_VERSION when it isn't.
   */
  setVersion(namespace: string, name: string, index: number, entry: UnitDeploy, version?: string): Promise<void>
  /**
   * Sets where the Unit ships, whole, if its spec is still at `generation`; the
   * server keeps each entry's pin and approval. With `dryRun` the API server
   * only says whether it would take it.
   */
  setDeploy(namespace: string, name: string, generation: number, stops: Stop[], dryRun?: boolean): Promise<void>
  /**
   * Sets what the Unit promises (model/operations' promisesPatch), if each is
   * still as the page read it; rejects with a 409 when somebody changed one.
   */
  setPromises(namespace: string, name: string, patch: PromiseOp[]): Promise<void>
  /** Resolves to the new Task's name. */
  startTask(namespace: string, unit: string, crew: Crew, goal: string): Promise<string>
  /** Creates the Benchmark (model/benchmarkForm's benchmarkManifest); resolves to its name. */
  startBenchmark(benchmark: NewBenchmark): Promise<string>
}

/** Writes through the /k8s proxy, relative to the page like the watches. */
export class LiveUnitWriter implements UnitWriter {
  private readonly baseUrl: string
  private readonly fetchImpl: typeof fetch
  private readonly now: () => Date

  constructor(baseUrl: string, fetchImpl: typeof fetch = signedFetch, now: () => Date = () => new Date()) {
    this.baseUrl = baseUrl
    this.fetchImpl = fetchImpl
    this.now = now
  }

  async retry(namespace: string, name: string): Promise<void> {
    const path = `${resourcePath(RESOURCES.units, namespace)}/${encodeURIComponent(name)}`
    await this.send(`${this.baseUrl}${path}`, {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/merge-patch+json', Accept: 'application/json' },
      body: JSON.stringify(retryPatch(this.now())),
    })
  }

  async answerStandard(namespace: string, name: string, answer: StandardAnswer, ref: string): Promise<void> {
    const path = `${resourcePath(RESOURCES.units, namespace)}/${encodeURIComponent(name)}`
    await this.send(`${this.baseUrl}${path}`, {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/merge-patch+json', Accept: 'application/json' },
      body: JSON.stringify(standardAnswerPatch(answer, ref)),
    })
  }

  async setChecks(namespace: string, name: string, checks: ChecksMode): Promise<void> {
    const path = `${resourcePath(RESOURCES.units, namespace)}/${encodeURIComponent(name)}`
    await this.send(`${this.baseUrl}${path}`, {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json-patch+json', Accept: 'application/json' },
      body: JSON.stringify(checksPatch(checks)),
    })
  }

  async setCheckContexts(namespace: string, name: string, was: string[] | undefined, checks: string[]): Promise<void> {
    const path = `${resourcePath(RESOURCES.units, namespace)}/${encodeURIComponent(name)}`
    await this.send(`${this.baseUrl}${path}`, {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json-patch+json', Accept: 'application/json' },
      body: JSON.stringify(checkContextsPatch(was, checks)),
    })
  }

  async approveDeploy(
    namespace: string,
    name: string,
    index: number,
    entry: UnitDeploy,
    version: string,
  ): Promise<void> {
    await this.patchEntry(namespace, name, approvePatch(index, entry, version), STALE_APPROVAL)
  }

  async setVersion(namespace: string, name: string, index: number, entry: UnitDeploy, version?: string): Promise<void> {
    await this.patchEntry(namespace, name, versionPatch(index, entry, version), STALE_VERSION)
  }

  async setDeploy(namespace: string, name: string, generation: number, stops: Stop[], dryRun = false): Promise<void> {
    const path = `${resourcePath(RESOURCES.units, namespace)}/${encodeURIComponent(name)}`
    await this.send(`${this.baseUrl}${path}${dryRun ? '?dryRun=All' : ''}`, {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json-patch+json', Accept: 'application/json' },
      body: JSON.stringify(deployPatch(generation, stops)),
    })
  }

  async setPromises(namespace: string, name: string, patch: PromiseOp[]): Promise<void> {
    const path = `${resourcePath(RESOURCES.units, namespace)}/${encodeURIComponent(name)}`
    await this.send(`${this.baseUrl}${path}`, {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json-patch+json', Accept: 'application/json' },
      body: JSON.stringify(patch),
    })
  }

  async startTask(namespace: string, unit: string, crew: Crew, goal: string): Promise<string> {
    const res = await this.send(`${this.baseUrl}${resourcePath(RESOURCES.tasks, namespace)}`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
      body: JSON.stringify(taskManifest(namespace, unit, crew, goal)),
    })
    const task = (await res.json()) as Task
    return task.metadata.name
  }

  async startBenchmark(benchmark: NewBenchmark): Promise<string> {
    const path = resourcePath(RESOURCES.benchmarks, benchmark.metadata.namespace)
    const res = await this.send(`${this.baseUrl}${path}`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
      body: JSON.stringify(benchmark),
    })
    const created = (await res.json()) as Benchmark
    return created.metadata.name
  }

  /** Patches one spec.deploy entry, saying `stale` when a test of what the page read fails. */
  private async patchEntry(namespace: string, name: string, patch: object[], stale: string): Promise<void> {
    const path = `${resourcePath(RESOURCES.units, namespace)}/${encodeURIComponent(name)}`
    try {
      await this.send(`${this.baseUrl}${path}`, {
        method: 'PATCH',
        headers: { 'Content-Type': 'application/json-patch+json', Accept: 'application/json' },
        body: JSON.stringify(patch),
      })
    } catch (err) {
      if (err instanceof ApiError && err.code === 422 && err.message === PATCH_REJECTED) {
        throw new ApiError(err.code, stale)
      }
      throw err
    }
  }

  private async send(url: string, init: RequestInit): Promise<Response> {
    const res = await this.fetchImpl(url, init)
    if (!res.ok) throw await errorFromResponse(res)
    return res
  }
}
