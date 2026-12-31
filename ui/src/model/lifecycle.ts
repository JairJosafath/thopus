// Each kind's lifecycle (docs/plans/done/ui-lifecycle.md, decision 3; #705's table,
// "Lifecycle of each level"): the phases on its path, the side exits off it,
// what moves it along, and what a person does at each step. Object pages read
// it from here, so no page invents its own. Pure, and read only from status.

import type {
  Problem,
  ProblemPhase,
  Condition,
  Unit,
  UnitPhase,
  Crew,
  CrewPhase,
  SessionPhase,
  Task,
  TaskPhase,
} from '../k8s/types'
import { adoptedPart, adoptionStage, adoptionWords, awaitsPerson } from './adoption'
import { problemTarget } from '../k8s/crews'
import { findCondition, LABEL_CREW } from '../k8s/types'
import { describeProblemPhase, plannerLost, SETUP_FIX, setupFaultOf, waitOf } from './problem'
import { httpUrl } from './requests'
import type { Area } from './areas'
import { choicesOf } from './choices'
import { isFinal } from './factory'
import { agentLeft, outsideTurn } from './outside'
import { lateOffer } from './planOutside'
import { unitsOf } from './units'
import { docs } from './versions'
import { describeUnitPhase, describeCrewPhase, describeSessionPhase, describeTaskPhase, type Tone } from './describe'

export type LifecycleKind =
  | 'Problem'
  | 'Unit'
  | 'Crew'
  | 'Task'
  | 'Project'
  | 'Session'
  | 'Standard'
  | 'Compute'
  | 'Bundle'
  | 'Domain'
  | 'Deployment'
  | 'GitProvider'
  | 'DeployTarget'
  | 'Benchmark'
  | 'TestEnvironment'
  | 'Agent'

interface StepDef {
  phase: string
  /** What a person does while the object is at this step. */
  person: string
}

/** A state of one step of the path, such as a Problem's NeedsInput on Planning. */
interface SideStateDef extends StepDef {
  /** The path's step it waits on. */
  on: string
}

interface LifecycleDef {
  path: StepDef[]
  /** Phases off the path, such as Failed. */
  exits: StepDef[]
  /**
   * Phases that hold the object on a step rather than leave the path: drawn as
   * a badge on that step, not as a step of their own (the UX review's R-024).
   */
  sides?: SideStateDef[]
  /** What moves the object along its path. */
  moves: string
  describe: (phase: string | undefined, conditions?: Condition[]) => { label: string; tone: Tone; explanation: string }
  /** What a person does instead of the step's own words, when the conditions say something else holds it. */
  stuck?: (phase: string | undefined, conditions?: Condition[]) => string | undefined
  /** For a kind with no phases (an empty path): what a person does with it, always. */
  still?: string
}

/** A kind with no phases: no path, no exits, and the same thing to do always. */
function phaseless(moves: string, still: string): LifecycleDef {
  return {
    path: [],
    exits: [],
    moves,
    still,
    describe: () => ({ label: '', tone: 'unknown', explanation: '' }),
  }
}

const SESSION_TONES: Record<SessionPhase, Tone> = { Active: 'ok', Stale: 'waiting' }

const CATALOG_STILL =
  'Nothing: Units name it, and it is rendered into their repositories when they are scaffolded. A new template ref reaches only new Units.'

const LIFECYCLES: Record<LifecycleKind, LifecycleDef> = {
  Problem: {
    path: [
      {
        phase: 'Pending',
        person: 'Nothing yet: the first round starts by itself. You can add a prompt, or pause the Problem.',
      },
      {
        phase: 'Planning',
        person: 'Nothing: wait for the round. A prompt you add now waits for the next round.',
      },
      {
        phase: 'Applying',
        person: 'Nothing: wait for the round. A prompt you add now waits for the next round.',
      },
      {
        phase: 'Planned',
        person:
          'Add a prompt to steer the next round; take or skip suggestions; answer what needs you; pause or resume.',
      },
    ],
    // The planner asked during a round: the Problem waits on its Planning step (R-024).
    sides: [
      {
        phase: 'NeedsInput',
        on: 'Planning',
        person: "Answer the planner's question in a prompt; it starts the next round.",
      },
    ],
    exits: [
      { phase: 'Failed', person: 'Read why the round failed, then add a prompt; it starts the next round.' },
      { phase: 'HandWritten', person: 'Write its Units by hand: it has no idea, so no planner runs.' },
    ],
    moves: 'A new prompt starts a round; with autopilot on, the Problem starts tending rounds by itself.',
    describe: (phase, conditions) => describeProblemPhase(phase as ProblemPhase | undefined, conditions),
    stuck: (phase, conditions) =>
      waitOf(conditions)
        ? 'Nothing: it waits for something to be removed, and goes on by itself.'
        : phase === 'NeedsInput' && setupFaultOf(conditions)
          ? `Read what its setup lacks. ${SETUP_FIX}`
          : phase === 'NeedsInput' && plannerLost(conditions)
            ? 'Let another agent plan it.'
            : undefined,
  },
  Unit: {
    path: [
      { phase: 'Pending', person: 'Nothing, unless a condition below names something missing: create it.' },
      { phase: 'Scaffolding', person: 'Nothing: the factory is creating the repository.' },
      {
        phase: 'Ready',
        person: 'Work in its repository. When a Standard update pull request leaves files out, bring them up to date.',
      },
    ],
    exits: [{ phase: 'Failed', person: 'Fix what the failed condition names, then retry the scaffold.' }],
    moves: 'Scaffolded once, when created; a bump of its Standard’s ref opens an update pull request.',
    describe: (phase) => describeUnitPhase(phase as UnitPhase | undefined),
  },
  Crew: {
    path: [
      {
        phase: 'Waiting',
        person: 'Fix what its Ready condition names, such as a Unit that isn’t Ready yet; the Crew goes on by itself.',
      },
      {
        phase: 'Idle',
        person:
          'Nothing is ready to pick up. Label an issue with acceptance criteria status/ready in its Unit’s repository, and the Crew takes it.',
      },
      { phase: 'Working', person: 'Nothing: its Tasks run. Follow them below.' },
    ],
    exits: [
      {
        phase: 'Paused',
        person: 'Resume it when it should pick up issues again; a Task already started runs to its end.',
      },
    ],
    moves:
      'Ready issues and free places: it starts a Task per ready issue, urgent and lowest number first, as many at once as its parallel count.',
    describe: (phase) => describeCrewPhase(phase as CrewPhase | undefined),
  },
  Task: {
    path: [
      { phase: 'Pending', person: 'Nothing: it waits for its Unit, an earlier Task or a free agent slot.' },
      { phase: 'Implementing', person: 'Nothing: the agent writes the change in a sandbox.' },
      {
        phase: 'Checking',
        person: 'Nothing: CI runs on the pull request; failed checks go back to the agent in the next round.',
      },
      {
        phase: 'Reviewing',
        person: 'Nothing: an agent reviews the pull request; changes it asks for start the next round.',
      },
      {
        phase: 'Verifying',
        person:
          'Nothing: where the Crew names a verifier, it runs the change against each acceptance criterion; a failure starts the next round.',
      },
      { phase: 'Merged', person: 'Nothing: the change is in. Take or skip the follow-up issues the review proposed.' },
    ],
    exits: [
      {
        phase: 'AwaitingApproval',
        person:
          'A spec, or a change the Crew’s approval rules hold for a person: read it and approve its pull request on the Git host; then it merges.',
      },
      {
        phase: 'Blocked',
        person: 'Review and merge the Standard change it filed; the Task goes on when it merges.',
      },
      {
        phase: 'Failed',
        person: 'Read why it failed. To try again, give the work a new Task, or do it by hand.',
      },
      {
        phase: 'Approved',
        person: 'Nothing: a Benchmark’s run ends here instead of merging; its Benchmark compares it with the others.',
      },
    ],
    moves: 'The agent, CI and the reviewer, round by round, up to its implementer’s maxRounds.',
    describe: (phase) => describeTaskPhase(phase as TaskPhase | undefined),
  },
  Project: phaseless(
    'One per namespace, made by the chart or the planner; its layout and preferences apply to each Problem that sets none.',
    'Nothing: pick it to see its story. Its conditions say when something about the namespace is wrong.',
  ),
  Session: {
    path: [{ phase: 'Active', person: 'Open it in the editor to join the work.' }],
    exits: [
      {
        phase: 'Stale',
        person: 'Nothing: its client stopped sending heartbeats. It turns Active again when they come back.',
      },
    ],
    moves: 'Its client (thopus-session) sends heartbeats; the operator marks it Stale when they stop.',
    describe: (phase) => ({
      ...describeSessionPhase(phase as SessionPhase | undefined),
      tone: SESSION_TONES[phase as SessionPhase] ?? 'unknown',
    }),
  },
  Benchmark: phaseless(
    'It makes its runs in turn, has its Scorers judge each, cleans up after them and compares its variants; Done says when every run finished.',
    'Nothing: read what it found. It can’t change: to compare again, make a new one.',
  ),
  Standard: phaseless(
    'A catalog entry. A new template ref opens an update pull request on each Ready Unit that names it; the factory merges it once its checks pass.',
    'Nothing: its Units’ update pull requests carry a new ref; open a Unit to see its own.',
  ),
  Compute: phaseless('A catalog entry, rendered into a Unit once, at its scaffold.', CATALOG_STILL),
  Deployment: phaseless('A catalog entry, rendered into a Unit once, at its scaffold.', CATALOG_STILL),
  Bundle: phaseless(
    'The four catalog entries a team picked together. A Unit names it instead of the four; the factory expands it into the Unit’s status until the scaffold, and marks a Ready Unit BundleCurrent=False when the Bundle changes afterwards.',
    'Nothing: a Ready Unit keeps what the Bundle named when it was scaffolded, and a Bundle fix reaches a Unit not yet scaffolded by itself. To follow a changed Bundle after the scaffold, create a new Unit.',
  ),
  Domain: phaseless(
    'A catalog entry: what a Problem is about. Its Problem names it, and it is rendered into each of the Problem’s Units once, at their scaffold, under docs/agents/domain/<name>/.',
    'Nothing: a scaffolded Unit keeps the Domains it was scaffolded with, and a new template ref or a Domain named later reaches only new Units; the Unit reports the difference as DomainsApplied.',
  ),
  GitProvider: phaseless(
    'Where the factory creates each Unit’s repository, with the credentials of the Secret it names.',
    'Nothing, unless a Unit fails to create its repository: then check the Secret it names, in the cluster.',
  ),
  DeployTarget: phaseless(
    'A place Units ship to. The factory checks the credential of the Secret it names, and ships each release of the Units that name it, through the tool that owns the place.',
    'Nothing while it is Ready. Otherwise its Ready condition says what to fix: the Secret it names, in the cluster, or what the target refused.',
  ),
  Agent: phaseless(
    'Crews, Problems and Benchmarks name it. Each of its runs records the harness, model and approach it ran on, so a change reaches only the runs that start after it.',
    'Nothing here: the UI edits no Agent. To change how it runs, apply a changed one in the cluster; to compare two, start a Benchmark from a Unit’s page.',
  ),
  TestEnvironment: phaseless(
    'Tools the agents’ runs and CI lease. A run of an issue labelled env/<name>, or of a Unit whose Standard or Framework names it, takes a lease before its sandbox and returns it when it ends or is suspended; the provider ends a lease past its time.',
    'Nothing while it is Ready. Otherwise its Ready condition says what to fix: an image that isn’t pinned, the project’s fence for its pods, or a remote one’s credential, whose CredentialsValid condition says what is wrong with the Secret it names; past the day’s budget, raise limits.budgetUSDPerDay or wait for tomorrow.',
  ),
}

/** Whether the kind has phases to show on a stepper. */
export function hasPhases(kind: LifecycleKind): boolean {
  return LIFECYCLES[kind].path.length > 0
}

/** Whether the shell has an object page for this kind. */
export function hasPage(kind: string): kind is LifecycleKind {
  return Object.hasOwn(LIFECYCLES, kind)
}

/** done: passed; current: here now; next: still ahead; off: a side exit it isn't on. */
export type StepState = 'done' | 'current' | 'next' | 'off'

export interface StepView {
  phase: string
  label: string
  explanation: string
  tone: Tone
  state: StepState
  /** A side state the object is in on this step, shown as a badge on it (R-024). */
  side?: { phase: string; label: string; tone: Tone; explanation: string }
}

export interface LifecycleView {
  kind: LifecycleKind
  path: StepView[]
  exits: StepView[]
  /** The phase the object reported, as a step; undefined before it reports one. */
  current?: StepView
  /** What a person does now. */
  person: string
  moves: string
}

/**
 * Where an object of this kind is on its lifecycle. On a side exit no step of
 * the path is marked done: status says which exit, not where it left the path.
 * The conditions tell apart what one phase holds two of: a Problem's NeedsInput
 * is the planner's question or a setup fault (#919).
 */
export function lifecycleOf(kind: LifecycleKind, phase: string | undefined, conditions?: Condition[]): LifecycleView {
  const def = LIFECYCLES[kind]
  const side = def.sides?.find((s) => s.phase === phase)
  const at = def.path.findIndex((s) => s.phase === (side ? side.on : phase))
  const exit = def.exits.find((s) => s.phase === phase)
  const view = (s: StepDef, state: StepState): StepView => ({
    phase: s.phase,
    ...def.describe(s.phase, conditions),
    state,
  })
  const path = def.path.map((s, i) =>
    view(s, at < 0 ? (exit ? 'off' : 'next') : i < at ? 'done' : i === at ? 'current' : 'next'),
  )
  if (side && at >= 0) path[at] = { ...path[at], side: { phase: side.phase, ...def.describe(side.phase, conditions) } }
  const exits = def.exits.map((s) => view(s, s === exit ? 'current' : 'off'))
  // The phase the object reported: a side state is itself, though the path marks its step.
  const current = side
    ? view(side, 'current')
    : (path.find((s) => s.state === 'current') ?? exits.find((s) => s.state === 'current'))
  const step = side ?? def.path[at] ?? exit
  return {
    kind,
    path,
    exits,
    current,
    person:
      def.stuck?.(phase, conditions) ??
      step?.person ??
      def.still ??
      `Nothing yet: the factory has not reported on this ${kind} yet.`,
    moves: def.moves,
  }
}

/** The conditions that decide a Unit's scaffold, in the order the operator checks them. */
const SCAFFOLD_CONDITIONS = ['ReferencesResolved', 'ChoicesValid', 'RepositoryCreated', 'Scaffolded']

/** The condition a Failed Unit failed on: the first scaffold condition that is False. */
export function failedCondition(unit: Unit): Condition | undefined {
  if (unit.status?.phase !== 'Failed') return undefined
  for (const type of SCAFFOLD_CONDITIONS) {
    const c = unit.status.conditions?.find((x) => x.type === type)
    if (c?.status === 'False') return c
  }
  return undefined
}

/** The command that makes the operator try a Failed Unit's scaffold again. */
export function retryCommand(unit: Unit): string {
  const ns = unit.metadata.namespace ?? 'default'
  return `kubectl -n ${ns} annotate units.factory.thopus.io ${unit.metadata.name} factory.thopus.io/retry=$(date +%s) --overwrite`
}

/** The exact next step for a person on a Unit, when there is one. */
export interface NextStep {
  /** What to do, in a sentence. */
  text: string
  /** Nothing waits on a person: the step only says where a change starts (#957). */
  rest?: true
  /** What the page itself does about it, for whoever may write (#935): the page has the button. */
  action?: 'retry' | 'leftOut' | 'rerun' | 'resume'
  /** The commands that do it, each with a copy button: Advanced mode only. */
  commands?: string[]
  /** Where to do it, or the guide that says how: a pull request, the repository, the docs. */
  link?: { href: string; label: string }
  /** Where to do it in the UI: an object's page, in the same namespace, at one of its tabs. */
  page?: { kind: string; name: string; tab?: string; label: string }
  /** Where to do it in the UI: an area, at one of its tabs. */
  area?: { area: Area; tab?: string; label: string }
}

/** The guides a next step links to when it is done where no page of the UI is (#935). */
const GUIDES = {
  byHand: { href: docs('getting-started/first-app.md'), label: 'How to build an app by hand' },
  templates: { href: docs('guides/template-authoring.md'), label: 'How templates work' },
  shared: { href: docs('guides/shared-templates.md'), label: 'How to read and accept a shared template' },
  releases: { href: docs('guides/publish-releases.md'), label: 'How releases are published' },
}

/**
 * The StandardUpdated reasons of a Standard that waits to come into an adopted repository (#97)
 * and is fixed on the Standard, not in a pull request or the repository (#183): the Standard
 * doesn't exist, doesn't fit, or can't be fetched or rendered, and only a person changes it.
 */
export const STANDARD_FIX_REASONS = [
  'UnsupportedFramework',
  'NotFound',
  'UnpinnedRef',
  'GuidesNotAccepted',
  'TemplatePathNotFound',
  'Failed',
] as const

/** The StandardUpdated reasons of a Standard that waits to come into an adopted repository (#97). */
export const STANDARD_WAITS_REASONS = [
  'PullRequestOpen',
  'StandardFilesDiffer',
  'UpdateClosed',
  ...STANDARD_FIX_REASONS,
] as const

export type StandardWaitsReason = (typeof STANDARD_WAITS_REASONS)[number]

/** A Standard that waits to come into the repository its Unit adopted. */
export interface StandardWaits {
  /** The Standard the Unit names. */
  standard: string
  reason: StandardWaitsReason
  /** StandardUpdated, False: why it waits, in the operator's words. */
  condition: Condition
  /** The pull request that brings it, while that is open. */
  pullRequest?: { href: string; number?: number }
}

/**
 * The pull request that brings a Standard into an adopted repository, while it
 * is open: status.standardAdoption has one and didn't stop.
 */
export function standardAdoptionPullRequest(unit: Unit): { href: string; number?: number } | undefined {
  const adoption = unit.status?.standardAdoption
  return adoption?.pullRequestURL && !adoption.stopped
    ? { href: adoption.pullRequestURL, number: adoption.pullRequest }
    : undefined
}

/**
 * "Its Standard waits to come in" (#172): the Unit adopted its
 * repository, is Ready, names a Standard that status doesn't record (the
 * operator's awaitsStandard), and StandardUpdated is False with one of the
 * reasons that wait on a person: a pull request to merge or close, files to
 * bring to main, or a Standard that is missing, doesn't fit or doesn't render (#183). Until a person acts no agent works on
 * the repository. The Unit's page, its next step and Needs you all read
 * this one rule. An ordinary update that a person closed says UpdateClosed
 * too, on a Unit whose Standard is recorded: that one is not this.
 */
export function standardWaits(unit: Unit): StandardWaits | undefined {
  const status = unit.status
  const standard = choicesOf(unit).standard
  if (!unit.spec.adopt || !standard || status?.phase !== 'Ready' || status.standard) return undefined
  const condition = findCondition(status.conditions, 'StandardUpdated')
  const reason = STANDARD_WAITS_REASONS.find((r) => r === condition?.reason)
  if (condition?.status !== 'False' || !reason) return undefined
  return { standard, reason, condition, pullRequest: standardAdoptionPullRequest(unit) }
}

/**
 * What a person does next on this Unit: on Failed, fix the cause and
 * retry; while its Standard waits to come into the repository it adopted
 * (standardWaits), what that takes, with no retry line: the operator reads
 * main again when it moves; on a Standard update that waits (failed checks,
 * refused), its pull request; after one that left files out, those files.
 * Undefined when nothing waits on a person.
 */
export function unitNextStep(unit: Unit): NextStep | undefined {
  const status = unit.status
  if (status?.phase === 'Failed') {
    const why = failedCondition(unit)
    // The repository is the Unit's once scaffolded; until then the condition says where it is.
    const href =
      status.repositoryURL ??
      httpUrl(findCondition(status.conditions, 'RepositoryCreated')?.message?.replace(/^Repository /, ''))
    const repo = href ? { href, label: 'Open the repository' } : undefined
    const retry = { action: 'retry' as const, commands: [retryCommand(unit)] }
    switch (why?.reason) {
      case 'ForeignCommits':
        return {
          text: 'The repository has commits the factory didn’t make. Empty it, then retry the scaffold.',
          ...retry,
          link: repo,
        }
      case 'LayerConflict':
        return {
          text: 'Two templates write the same file. Change the templates or the catalog entries so each file has one, then retry.',
          ...retry,
          link: GUIDES.templates,
        }
      case 'NothingToAdopt':
        return {
          text: 'The repository to adopt is empty. Push its history first, then retry.',
          ...retry,
          link: repo,
        }
      case 'IdentityMismatch':
        return {
          text: 'Make main’s .thopus.yaml name this project and unit, then retry.',
          ...retry,
          link: repo,
        }
      case 'GuidesNotAccepted':
        return {
          text: 'A shared template tells agents something nobody said yes to. Read it and accept it as the guide says, then retry.',
          ...retry,
          link: GUIDES.shared,
        }
      case 'UnpinnedRef':
        return {
          text: 'Pin the template’s ref to a tag or commit, never a branch, then retry.',
          ...retry,
          link: GUIDES.templates,
        }
      case 'TemplatePathNotFound':
        return {
          text: 'Point the template’s path at a directory its repository has at the pinned ref, or pin a ref that has it, then retry.',
          ...retry,
          link: GUIDES.templates,
        }
      case 'UnsupportedCI':
        return {
          text: 'A template has CI files, but none for the Git host’s CI system. Pick a template that supports it, or one without CI files, then retry.',
          ...retry,
          link: GUIDES.templates,
        }
      case 'UnsupportedType':
      case 'UnsupportedFramework':
        return {
          text: 'Pick catalog entries that support this Unit’s type; the change retries by itself.',
          ...retry,
          link: GUIDES.templates,
        }
      case 'NotWired':
        return {
          text: 'A Connector it reaches is wired only by the Frameworks the condition names. Pick one of them; the change retries by itself.',
          ...retry,
          link: GUIDES.templates,
        }
      case 'DeploysItself':
        return {
          text: 'Its Framework is its own deployment: remove the Compute, and any Deployment but gitea-release; the change retries by itself.',
          ...retry,
          link: GUIDES.templates,
        }
      default:
        return { text: 'Fix what the failed condition names, then retry the scaffold.', ...retry, link: repo }
    }
  }
  const waits = standardWaits(unit)
  if (waits) {
    const repo = status?.repositoryURL ? { href: status.repositoryURL, label: 'Open the repository' } : undefined
    switch (waits.reason) {
      case 'PullRequestOpen':
        return {
          text: `Its Standard ${waits.standard} arrives as a pull request. Read it like any change, push to it what the repository must keep, and merge it, or close it to stay without the Standard’s files. The factory never merges it, and no agent works on the repository until it is merged.`,
          link: waits.pullRequest
            ? {
                href: waits.pullRequest.href,
                label: `Open pull request${waits.pullRequest.number ? ` #${waits.pullRequest.number}` : ''}`,
              }
            : repo,
        }
      case 'StandardFilesDiffer':
        return {
          text: `The pull request with ${waits.standard}’s files merged, but main holds files the Standard protects with other content. Bring the files the condition names to what the Standard renders; the factory finds them when main moves. No agent works on the repository until then.`,
          link: repo,
        }
      case 'UpdateClosed':
        return {
          text: `The pull request was closed without ${waits.standard}’s files, so no agent works on the repository. Bring the files the condition names to main, or name no Standard. A new pull request comes when the Standard’s ref or the Unit’s checks change.`,
          link: repo,
        }
      case 'UnsupportedFramework': {
        const page = { kind: 'Standard', name: waits.standard, label: `Open Standard ${waits.standard}` }
        // A Unit that names a Bundle can name neither a frameworkRef nor another Standard
        // beside it, and its bundleRef can't change (the API refuses each): it gets here only
        // when the Standard's list changed under it, and that list is where it is fixed.
        if (choicesOf(unit).bundle) {
          return {
            text: `${waits.standard} no longer lists the Framework this Unit’s Bundle named, and a Unit that names a Bundle can name no other Framework or Standard. Fix it in the Standard’s supportedFrameworks. No pull request opens and no agent works on the repository until then.`,
            page,
          }
        }
        return {
          text: `${waits.standard} fits only the Frameworks it lists. Name one of them as the Unit’s frameworkRef (nothing is scaffolded from it), or name another Standard. No pull request opens and no agent works on the repository until then.`,
          page,
        }
      }
      // #183: a Standard a person fixes. The operator reads it again when it changes.
      case 'NotFound':
        // A Unit that names a Bundle can name no other Standard (its bundleRef can't change),
        // so only creating this one fixes it. The Standard's own page does not exist to link.
        if (choicesOf(unit).bundle) {
          return {
            text: `The Standard ${waits.standard}, which this Unit’s Bundle names, does not exist, and a Unit that names a Bundle can name no other Standard. Create it. No pull request opens and no agent works on the repository until then.`,
            link: GUIDES.templates,
          }
        }
        return {
          text: `The Unit names the Standard ${waits.standard}, which does not exist. Create it, or name another Standard. No pull request opens and no agent works on the repository until then.`,
          link: GUIDES.templates,
        }
      case 'GuidesNotAccepted':
        return {
          text: `${waits.standard} is a shared template that tells agents something nobody said yes to. Read it and accept it as the guide says. No pull request opens and no agent works on the repository until then.`,
          link: GUIDES.shared,
          page: { kind: 'Standard', name: waits.standard, label: `Open Standard ${waits.standard}` },
        }
      case 'UnpinnedRef':
        return {
          text: `${waits.standard}’s template’s ref is a branch, or a tag or commit its repository does not have. Pin its ref to a tag or commit the repository has, on the Standard. No pull request opens and no agent works on the repository until then.`,
          page: { kind: 'Standard', name: waits.standard, label: `Open Standard ${waits.standard}` },
        }
      case 'TemplatePathNotFound':
        return {
          text: `${waits.standard}’s template path is not a directory its repository has at the pinned ref. Point the path at one that exists, or pin a ref that has it, on the Standard. No pull request opens and no agent works on the repository until then.`,
          page: { kind: 'Standard', name: waits.standard, label: `Open Standard ${waits.standard}` },
        }
      case 'Failed':
        return {
          text: `${waits.standard}’s files could not be rendered: the condition says why. Fix its templates and pin the Standard’s ref to the fixed one. No pull request opens and no agent works on the repository until then.`,
          page: { kind: 'Standard', name: waits.standard, label: `Open Standard ${waits.standard}` },
        }
    }
  }
  const standard = status?.standard
  const update = standard?.update
  const updated = status?.conditions?.find((c) => c.type === 'StandardUpdated')
  const pr = update?.pullRequestURL
    ? { href: update.pullRequestURL, label: `Open pull request${update.pullRequest ? ` #${update.pullRequest}` : ''}` }
    : status?.repositoryURL
      ? { href: status.repositoryURL, label: 'Open the repository' }
      : undefined
  if (update?.take && updated?.status === 'False' && updated.reason === 'ChecksFailed') {
    return {
      text: `Taking ${standard!.name} ${update.ref}’s version waits: its checks failed. Fix them in its pull request, or close it to leave the files behind.`,
      link: pr,
    }
  }
  if (update && updated?.status === 'False' && updated.reason === 'ChecksFailed') {
    return {
      text: `The Standard update to ${update.ref} waits: its checks failed. Fix them in its pull request, or close it to drop the update.`,
      link: pr,
    }
  }
  if (update?.take && updated?.status === 'False' && updated.reason === 'UpdateRefused') {
    return {
      text: `The factory stopped taking ${standard!.name} ${update.ref}’s version; the condition says why. Look at its pull request; the files stay behind until the Standard’s ref changes again.`,
      link: pr,
    }
  }
  if (update && updated?.status === 'False' && updated.reason === 'UpdateRefused') {
    return {
      text: `The factory stopped the Standard update to ${update.ref}; the condition says why. Look at its pull request; the update waits until the Standard’s ref changes again.`,
      link: pr,
    }
  }
  const behind = standard?.behind ?? []
  if (standard && behind.length && !update) {
    const n = behind.length
    const files = behind.map((b) => `${b.path} (at ${b.ref})`).join(', ')
    const url = behind.findLast((b) => b.pullRequestURL)?.pullRequestURL
    return {
      text: `${standard.name}’s updates left ${n === 1 ? 'a file' : `${n} files`} out that the repository changed in the same lines: ${files}. Take ${standard.name} ${standard.ref}’s version, or keep the repository’s.`,
      action: 'leftOut',
      commands: [standardTakeCommand(unit), standardKeepCommand(unit)],
      link: url ? { href: url, label: 'Open the update pull request' } : undefined,
    }
  }
  return undefined
}

/** The command that takes the Standard's version of the files its updates left out (design.md, *A Standard's fixes reach its Units*). */
export function standardTakeCommand(unit: Unit): string {
  const ns = unit.metadata.namespace ?? 'default'
  return `kubectl -n ${ns} annotate unit ${unit.metadata.name} factory.thopus.io/standard-take=${unit.status?.standard?.ref ?? ''}`
}

/** The command that keeps the repository's version of the files the Standard's updates left out. */
export function standardKeepCommand(unit: Unit): string {
  const ns = unit.metadata.namespace ?? 'default'
  return `kubectl -n ${ns} annotate unit ${unit.metadata.name} factory.thopus.io/standard-keep=${unit.status?.standard?.ref ?? ''}`
}

/**
 * The Standard update in flight or stopped, in a heading and a sentence: a
 * take of the Standard's version of the files left out reads as a take, any
 * other as an update to its ref.
 */
export function describeStandardUpdate(unit: Unit): { title: string; text: string } | undefined {
  const standard = unit.status?.standard
  const update = standard?.update
  if (!standard || !update) return undefined
  if (update.take) {
    const paths = update.paths?.length ? ` of ${update.paths.join(', ')}` : ''
    return {
      title: `Taking ${standard.name} ${update.ref}’s version`,
      text: update.stopped
        ? `Stopped (${update.stopped}); the files stay behind until the Standard’s ref changes again.`
        : update.pullRequestURL
          ? `Its pull request takes ${standard.name} ${update.ref}’s version${paths}; the factory merges it once CI passes.`
          : `The factory is preparing the pull request that takes ${standard.name} ${update.ref}’s version${paths}.`,
    }
  }
  return {
    title: `Standard update to ${update.ref}`,
    text: update.stopped
      ? `Stopped (${update.stopped}); it waits until the Standard’s ref changes again.`
      : update.pullRequestURL
        ? 'The factory merges its pull request once its checks pass.'
        : 'The factory is preparing its pull request.',
  }
}

/**
 * The pull request that brings a Standard into an adopted repository
 * (status.standardAdoption), open or stopped, in a heading and a sentence. It
 * names the Standard the pull request is for: the Unit may name another
 * since, and the operator closes this one once that Standard fits.
 */
export function describeStandardAdoption(unit: Unit): { title: string; text: string } | undefined {
  const adoption = unit.status?.standardAdoption
  if (!adoption) return undefined
  const name = adoption.name || choicesOf(unit).standard || 'its Standard'
  const title = `Bringing in ${name} at ${adoption.ref}`
  switch (adoption.stopped || undefined) {
    case undefined:
      return {
        title,
        text: 'Its pull request writes the Standard’s files that main lacks or holds with other content. A person merges it, or closes it to leave the repository without them; the factory never merges it, and no agent works on the repository until it is merged.',
      }
    case 'UpdateClosed':
      return {
        title,
        text: 'Its pull request was closed without merging, so no agent works on the repository. Files brought to main by hand are found; a new pull request comes when the Standard’s ref or the Unit’s checks change.',
      }
    case 'StandardFilesDiffer':
      return {
        title,
        text: 'Its pull request merged, but main holds a file the Standard protects with other content, so no agent works on the repository. The factory compares again when main moves; a new pull request comes when the Standard’s ref or the Unit’s checks change.',
      }
    default:
      return { title, text: `Stopped (${adoption.stopped}).` }
  }
}

/** The command that re-runs a Crew's failed release runs (design.md, *Crews and releases*, "The release run"). */
export function rerunReleaseCommand(crew: Crew): string {
  const ns = crew.metadata.namespace ?? 'default'
  return `kubectl -n ${ns} annotate crews.factory.thopus.io ${crew.metadata.name} factory.thopus.io/rerun-release=$(date +%s) --overwrite`
}

/** The command that resumes a paused Crew. */
export function resumeCrewCommand(crew: Crew): string {
  const ns = crew.metadata.namespace ?? 'default'
  return `kubectl -n ${ns} patch crews.factory.thopus.io ${crew.metadata.name} --type merge -p '{"spec":{"paused":false}}'`
}

/** The reasons a Crew waits (internal/controller/crew_controller.go) that one of Settings' sections is about; any other is its Unit's. */
const WAITS_IN_SETTINGS: Record<string, NextStep['area']> = {
  AgentNotFound: { area: 'settings', tab: 'agents', label: 'See the agents' },
  ExternalNotAllowed: { area: 'settings', tab: 'agents', label: 'See the agents' },
  GitHostUnavailable: { area: 'settings', tab: 'git', label: 'See the Git host' },
  GitProviderUnavailable: { area: 'settings', tab: 'git', label: 'See the Git host' },
}

/**
 * What a person does next on this Problem that isn't answered in its own
 * prompt field: a setup fault is fixed where Set up says what is missing
 * (#935), and without an idea it is what its Units ask for (#957).
 */
export function problemNextStep(problem: Problem, units: Unit[] = []): NextStep | undefined {
  if (setupFaultOf(problem.status?.conditions)) {
    return {
      text: `Read what its setup lacks. ${SETUP_FIX}`,
      area: { area: 'settings', tab: 'setup', label: 'Open Set up' },
    }
  }
  const own = adoptedPart(problem, units)
  const stage = adoptionStage(problem, own)
  // An app made from a repository says it on its own page (#994). Once it works, its part says what it needs.
  if (stage && !(stage === 'works' && own)) {
    const { now, next } = adoptionWords(problem, stage)
    const text = `${now} ${next}`
    if (!awaitsPerson(stage)) return { text, rest: true }
    return { text, page: { kind: 'Problem', name: problem.metadata.name, tab: 'overview', label: 'See what to do' } }
  }
  return problem.spec.idea ? undefined : handWrittenNextStep(problem, unitsOf(problem, units))
}

/** A Problem without an idea: its Units are written first, then each says what it needs. */
function handWrittenNextStep(problem: Problem, own: Unit[]): NextStep {
  const open = (u: Unit) => ({ kind: 'Unit', name: u.metadata.name, label: `Open Unit ${u.metadata.name}` })
  if (!own.length) {
    return { text: 'Write its Units by hand: it has no idea, so no planner runs.', link: GUIDES.byHand }
  }
  const failed = own.find((u) => u.status?.phase === 'Failed')
  if (failed) {
    return { text: `Its Unit ${failed.metadata.name} failed: its page says why, and what to do.`, page: open(failed) }
  }
  const asks = own.find((u) => unitNextStep(u))
  if (asks) return { text: `Its Unit ${asks.metadata.name} needs you: its page says what to do.`, page: open(asks) }
  if (own.some((u) => u.status?.phase !== 'Ready')) {
    return { text: 'Nothing: wait for its Units to be made.', rest: true }
  }
  return {
    text: 'Nothing waits on you here. To change it, start a Task on a Unit.',
    rest: true,
    page:
      own.length === 1
        ? open(own[0])
        : { kind: 'Problem', name: problem.metadata.name, tab: 'units', label: 'Open its Units' },
  }
}

/**
 * What a person does next on this Crew: re-run its last release's failed runs;
 * fix what keeps its release from publishing; settle a target changed under
 * its Problem; resume it, through its Problem
 * when the Problem is what paused it; or fix what keeps it Waiting. Undefined
 * when nothing waits on a person.
 */
export function crewNextStep(crew: Crew, problems: Problem[]): NextStep | undefined {
  const status = crew.status
  const release = status?.lastRelease
  if (release?.run === 'Failed') {
    return {
      text: `Release ${release.tag}’s CI runs failed. Fix what failed, then re-run them; the Crew watches the new attempts.`,
      action: 'rerun',
      commands: [rerunReleaseCommand(crew)],
      link: release.runURL ? { href: release.runURL, label: 'Open the failed run' } : undefined,
    }
  }
  if (release?.publish?.state === 'Failed') {
    const to = crew.spec.publishReleases?.github
    return {
      text: `Publishing ${release.tag}${to ? ` to ${to.repository}` : ''} failed${release.publish.message ? `: ${release.publish.message}` : ''}. Fix what it names${to ? `, such as the token in Secret ${to.tokenSecretRef.name}` : ''}; the Crew tries again each time it reads the issues.`,
      link: GUIDES.releases,
    }
  }
  const target = problemTarget(crew)
  if (target?.held) {
    const own = crew.spec.publishReleases?.github.repository
    return {
      text: `Its release target differs from Problem ${target.problem}’s: the Crew says ${own ?? 'publish nowhere'}, the Problem ${target.target?.github.repository ?? 'another'}. Nothing is published until they agree: pick one under Releases below, or change the Problem’s spec.releases.`,
      page: { kind: 'Problem', name: target.problem, label: `Open Problem ${target.problem}` },
    }
  }
  if (release?.goModule?.state === 'Invalid') {
    return {
      text: `Go can’t take the module at ${release.tag}${release.goModule.message ? `: ${release.goModule.message}` : ''}. Fix go.mod’s module path; the next release publishes it.`,
      link: GUIDES.releases,
    }
  }
  if (release?.goModule?.state === 'NotFetchable') {
    const { path, version, message } = release.goModule
    return {
      text: `Go can’t fetch ${path ? `${path}@${version ?? release.tag}` : `the module at ${release.tag}`}${message ? `: ${message}` : ''}. Put the version where Go reads its path; the Crew asks the Go proxy again every few minutes.`,
      link: release.publish?.source?.url
        ? { href: release.publish.source.url, label: 'Open where it is published' }
        : GUIDES.releases,
    }
  }
  if (status?.phase === 'Paused') {
    const ns = crew.metadata.namespace ?? ''
    const problem = problems.find(
      (b) =>
        (b.metadata.namespace ?? '') === ns &&
        b.spec.paused &&
        b.status?.created?.some((c) => c.kind === 'Crew' && c.name === crew.metadata.name),
    )
    if (problem) {
      return {
        text: `Its Problem ${problem.metadata.name} is paused, and with it every Crew the Problem made. Resume the Problem to resume them.`,
        page: { kind: 'Problem', name: problem.metadata.name, label: `Open Problem ${problem.metadata.name}` },
      }
    }
    return {
      text: 'Resume it when it should pick up issues again.',
      action: 'resume',
      commands: [resumeCrewCommand(crew)],
    }
  }
  const ready = findCondition(status?.conditions, 'Ready')
  if (status?.phase === 'Waiting' && ready?.status === 'False') {
    const unit = crew.spec.unitRef.name
    return {
      text: `It can’t pick up issues${ready.message ? `: ${ready.message}` : ''}.`,
      ...(ready.reason && WAITS_IN_SETTINGS[ready.reason]
        ? { area: WAITS_IN_SETTINGS[ready.reason] }
        : { page: { kind: 'Unit', name: unit, label: `Open Unit ${unit}` } }),
    }
  }
  return undefined
}

/**
 * What a person does next on this Task: a Blocked one waits on the Standard
 * change it filed; a spec, or a change its Crew's approval rules hold, waits
 * for a person to approve its pull request; a Failed one handed its issue back. Undefined while the
 * loop needs nobody.
 */
export function taskNextStep(task: Task): NextStep | undefined {
  const status = task.status
  const change = status?.standardChange
  // Where its part is, for a step whose issue or pull request status doesn't name.
  const unit = task.spec.unitRef?.name
  const part = unit ? { kind: 'Unit', name: unit, label: `Open Unit ${unit}` } : undefined
  // A person signed in says yes, or what to change, under Decisions (#574).
  const here = {
    area: 'decisions' as const,
    tab: `Task|${task.metadata.namespace ?? ''}|${task.metadata.name}|AwaitingApproval`,
    label: 'See it under Decisions',
  }
  if (status?.phase === 'Blocked' && change) {
    return {
      text: `It waits for the Standard change it filed, #${change.issue}, for ${change.paths.join(', ')}. Review and merge it; the Task goes on when it merges.`,
      link: change.issueURL ? { href: change.issueURL, label: `Open the Standard change #${change.issue}` } : undefined,
      page: change.issueURL ? undefined : part,
    }
  }
  if (task.spec.kind === 'Plan' && task.spec.problemRef && (status?.phase === 'AwaitingApproval' || lateOffer(task))) {
    // A plan that a person's own AI writes (#962): its app's page shows it, and what to do.
    const app = task.spec.problemRef.name
    return {
      text:
        status?.phase === 'AwaitingApproval'
          ? 'Its plan waits for you: read it on the app’s page, then approve it or ask for changes. Nothing is made until then.'
          : 'Nobody has taken the plan it offers: start the AI that plans it, or let another agent plan. The app’s page says how.',
      page: { kind: 'Problem', name: app, label: `Open Problem ${app}` },
    }
  }
  if (status?.phase === 'AwaitingApproval' && task.spec.kind !== 'Spec') {
    // A change its Crew's approval rules hold for a person (#62).
    const pr = status.pullRequest
    const why = status.approval?.reason ? ` (${status.approval.reason})` : ''
    return {
      text: `Its change passed CI and the factory’s review and waits for you${pr ? ` in pull request #${pr}` : ''}, as the Crew’s approval rules ask${why}: approve the pull request on the Git host and the operator merges it; request changes there for another round, or close it to drop the change.`,
      link: status.pullRequestURL
        ? { href: status.pullRequestURL, label: `Open the pull request${pr ? ` #${pr}` : ''}` }
        : undefined,
      area: here,
    }
  }
  if (status?.phase === 'AwaitingApproval') {
    const pr = status.pullRequest
    return {
      text: `Its spec waits for you${pr ? ` in pull request #${pr}` : ''}: read it and approve the pull request on the Git host. The operator then merges it and the issue goes on to be built; close the pull request to decline the spec.`,
      link: status.pullRequestURL
        ? { href: status.pullRequestURL, label: `Open the spec${pr ? ` #${pr}` : ''}` }
        : undefined,
      area: here,
    }
  }
  if (status?.phase === 'Failed' && !task.spec.issue) {
    const app = task.spec.problemRef?.name
    const page = app ? { kind: 'Problem', name: app, label: `Open Problem ${app}` } : part
    return page && { text: 'It has no issue to go back to. Say what to do next where its work comes from.', page }
  }
  const left = agentLeft(task)
  if (left) {
    // Its outside agent is out of the Crew (#985): the message says until when a person can name it again, or
    // who goes on with the work. The issue is not handed back while the Crew takes it again itself.
    const crew = isFinal(status?.phase) ? undefined : task.metadata.labels?.[LABEL_CREW]
    const issue = task.spec.issue && status?.issueURL
    return {
      text: `${left}.`.replace(/\.\.$/, '.'),
      link: !crew && issue ? { href: issue, label: `Open issue #${task.spec.issue}` } : undefined,
      page: crew ? { kind: 'Crew', name: crew, label: `Open Crew ${crew}` } : issue ? undefined : part,
    }
  }
  if (status?.phase === 'Failed' && task.spec.issue) {
    return {
      text: `Its issue #${task.spec.issue} went back to you, labelled status/needs-human with why. Answer it there, then label it status/ready to try again, or close it.`,
      link: status.issueURL ? { href: status.issueURL, label: `Open issue #${task.spec.issue}` } : undefined,
      page: status.issueURL ? undefined : part,
    }
  }
  const turn = isFinal(status?.phase) ? undefined : outsideTurn(task)
  if (turn) {
    // An outside turn (#312): no sandbox; the agent works on its own machine and the issue carries the run.
    const issue = task.spec.issue ? `issue #${task.spec.issue}` : 'its issue'
    const text = {
      WaitingForAgent: `Its turn is offered on ${issue} to an agent outside the cluster, and nothing runs until the agent claims it. Unclaimed for one lease, the Task asks for you.`,
      RunningOutside: `Nothing: an agent outside the cluster claimed its turn on ${issue}, writes the change on its own machine and pushes it to the branch.`,
      DoneNotHead: `The agent outside the cluster said done on ${issue} for a commit that is not the branch’s head; the Task waits for it to push that commit or say done again.`,
    }[turn.reason]
    return {
      text: text ?? turn.words,
      link:
        status?.issueURL && task.spec.issue
          ? { href: status.issueURL, label: `Open issue #${task.spec.issue}` }
          : undefined,
      page: status?.issueURL && task.spec.issue ? undefined : part,
    }
  }
  return undefined
}
