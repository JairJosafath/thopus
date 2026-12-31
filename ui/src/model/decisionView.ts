// How the approver's Decisions shows a decision (docs/plans/done/ui-v2-roles.md,
// step 3, #569): the queue grouped by app and filtered by the kind of
// decision, and for the one selected its one primary action, named for what
// it does, at most one secondary, and where it is done. Presentation only:
// the decisions come from decisions.ts, the one list every view counts.
//
// With the UI's actions off (the default) nothing is decided here: the
// primary says in words where it is done and links there (decision 10), the
// Git host's pull request or the app's page, where a prompt answers it. With
// actions on and a person signed in, a spec or a held change is decided in
// place (step 8, #574): only a sign-in names the person design.md's Spec asks
// for, never the UI's own ServiceAccount.

import { signInState, type UiSession } from '../k8s/session'
import type { Crew, Problem, Project, Task } from '../k8s/types'
import { DECISION_KINDS, ofCluster, ofProject, type Decision, type DecisionKind } from './decisions'
import { runningTasks } from './factory'
import type { Place } from './needs'
import { DECISION_WORDS, KIND_WORDS } from './words'

/** The primary action's and the secondary's names, by kind of decision. */
const ACTIONS: Record<
  Exclude<DecisionKind, 'deploy' | 'trouble' | 'planReview'>,
  { primary: string; secondary?: string }
> = {
  question: { primary: 'Answer' },
  specReview: { primary: 'Approve spec', secondary: 'Ask for changes' },
  heldChange: { primary: 'Approve change', secondary: 'Ask for changes' },
  suggestion: { primary: 'Take', secondary: 'Skip' },
  failedIssue: { primary: 'Retry', secondary: 'Close' },
  preference: { primary: 'Yes', secondary: 'Not yet' },
  reshape: { primary: 'Yes', secondary: 'Not yet' },
  template: { primary: 'Read it' },
  request: { primary: 'Accept', secondary: 'Decline' },
  problemItem: { primary: 'Answer' },
}

/** Where an action takes the person: a page of the UI, or a page outside it (the Git host, a tracker). */
export type ActionTarget = { place: Place } | { url: string }

export interface DecisionActions {
  /** The one primary action, named for what it does. */
  primary: string
  /** At most one secondary: ask for changes, not yet, skip, close or decline. */
  secondary?: string
  /** Where both are done today. */
  target: ActionTarget
  /** Where it is done, in words: the person reads it beside the action. */
  where: string
}

/** The one primary action of a decision, its secondary, and where they are done. */
export function actionsOf(d: Decision): DecisionActions {
  const names =
    d.kind === 'deploy'
      ? { primary: d.risk === 'production' ? 'Release to production' : 'Approve deploy', secondary: 'Not yet' }
      : d.kind === 'trouble' || d.kind === 'planReview' || ofProject(d)
        ? { primary: d.verb }
        : d.kind === 'problemItem' && d.done.inUI
          ? { primary: d.done.inUI.label }
          : ACTIONS[d.kind]
  return { ...names, target: targetOf(d), where: d.done.elsewhere }
}

/**
 * Where a decision is done today: the place it names (`done.at`), its page in the UI where the UI does it (a
 * prompt on the app's page, a button there with actions on), else the first
 * place outside that its evidence links to (the spec's pull request, the
 * update's), else its page.
 */
function targetOf(d: Decision): ActionTarget {
  if (d.done.at) return { place: d.done.at }
  if (d.done.inUI) return { place: d.place.to }
  const link = d.evidence.links[0]
  return link ? { url: link.url } : { place: d.place.to }
}

/**
 * Whether the pane decides `d` itself (#574): `decide` for a spec or a held
 * change that names the commit it waits at, with a person signed in;
 * `signIn` where people sign in and nobody is; else `link`, to where it is done
 * today. Actions as the UI's ServiceAccount never decide one: a
 * person approves, not the factory (design.md, Spec).
 */
export function inPlaceOf(d: Decision, session: UiSession | undefined): 'decide' | 'signIn' | 'link' {
  if ((d.kind !== 'specReview' && d.kind !== 'heldChange') || !d.awaitsAt) return 'link'
  if (!session?.actions) return 'link'
  return ({ in: 'decide', out: 'signIn', none: 'link' } as const)[signInState(session)]
}

/**
 * Whether what the UI does about `d` waits for a sign-in: people sign in here
 * and nobody is. The primary is then "Sign in" (#935). A decision done only
 * outside the UI, such as a pull request to merge, asks for none.
 */
export function needsPerson(d: Decision, session: UiSession | undefined): boolean {
  return (
    signInState(session) === 'out' && Boolean(d.done.inUI || d.templateAnswer || inPlaceOf(d, session) === 'signIn')
  )
}

/** The word for where the decision is seen in the UI, never a kind name: "Open the app". */
export function placeLabel(d: Decision): string {
  if (!('page' in d.place.to)) return 'Open where it is seen'
  switch (d.subject.kind) {
    case 'Problem':
      return `Open the ${KIND_WORDS.Problem.one}`
    case 'Unit':
      return `Open the ${KIND_WORDS.Unit.one}`
    case 'Crew':
      return `Open the ${KIND_WORDS.Crew.one}`
    case 'Project':
      return 'Open the project'
    default:
      return 'Open the work'
  }
}

/** A kind of decision's word: one for a row's chip, many for a filter. */
export function kindLabel(kind: DecisionKind, many = false): string {
  const noun = DECISION_WORDS[kind]
  return many ? noun.many : noun.one
}

/** A decision's tone: a production deploy and trouble look different from routine (principle P10). */
export function toneOf(d: Decision): 'error' | 'waiting' {
  return d.risk === 'production' || d.kind === 'trouble' ? 'error' : 'waiting'
}

/** The filters: each kind of decision that has any, with its count, in DECISION_KINDS order. */
export function kindFilters(items: Decision[]): { kind: DecisionKind; label: string; count: number }[] {
  return DECISION_KINDS.map((kind) => ({
    kind,
    label: kindLabel(kind, true),
    count: items.filter((d) => d.kind === kind).length,
  })).filter((f) => f.count > 0)
}

/** The group of what is wrong with the cluster itself, which is no app's and no project's (#778). */
const YOUR_CLUSTER = 'Your cluster'

export interface AppGroup {
  /** Tells groups apart: the project's namespace and the app's name. */
  key: string
  namespace: string
  app?: string
  /** The app's name as a person reads it, "Every app" of a project, "Not in an app", or "Your cluster". */
  title: string
  /** The project's name as a person reads it. */
  project: string
  items: Decision[]
}

/** The decisions grouped by app, in the order decisions() gives them: a group where its first one falls. */
export function byApp(items: Decision[], problems: Problem[], projects: Project[]): AppGroup[] {
  const groups = new Map<string, AppGroup>()
  for (const d of items) {
    const cluster = ofCluster(d)
    const whole = ofProject(d)
    // No app's name has a capital, so the project's own group clashes with none.
    const key = cluster ? 'cluster' : `${d.namespace}|${whole ? 'Project' : (d.app ?? '')}`
    let group = groups.get(key)
    if (!group) {
      const problem = d.app
        ? problems.find((p) => (p.metadata.namespace ?? '') === d.namespace && p.metadata.name === d.app)
        : undefined
      const project = projects.find((p) => p.metadata.namespace === d.namespace)
      group = {
        key,
        namespace: d.namespace,
        app: d.app,
        title: cluster
          ? YOUR_CLUSTER
          : whole
            ? `Every ${KIND_WORDS.Problem.one}`
            : d.app
              ? problem?.spec.displayName || d.app
              : `Not in an ${KIND_WORDS.Problem.one}`,
        project: cluster ? YOUR_CLUSTER : project?.spec?.displayName || d.namespace,
        items: [],
      }
      groups.set(key, group)
    }
    group.items.push(d)
  }
  return [...groups.values()]
}

/** How much runs, in the product's words: work that holds an agent, and crews at work on issues. */
export function runningSentence(tasks: Task[], crews: Crew[]): string {
  const t = runningTasks(tasks).length
  const c = crews.filter((x) => x.status?.phase === 'Working').length
  if (!t && !c) return 'Nothing runs right now.'
  const work = `${t} ${t === 1 ? 'piece of work runs' : 'pieces of work run'}`
  const crewWord = c === 1 ? KIND_WORDS.Crew.one : KIND_WORDS.Crew.many
  return `${work} and ${c} ${crewWord} ${c === 1 ? 'works' : 'work'} on issues.`
}
