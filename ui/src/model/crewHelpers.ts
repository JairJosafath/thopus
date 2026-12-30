// Who helps a crew, who takes which label, and what an attempt may cost (#994), as the forms and the pages read
// them. An agent that isn't there, or that works outside where it can't, is in no list: a crew that names one
// starts no work. The operator and the CRD judge what is saved; nothing here does.

import type { CrewChange } from '../k8s/crews'
import { LABEL_PROBLEM } from '../k8s/crews'
import type { Agent, ApprovalRule, Crew, CrewRoute, Problem, Task } from '../k8s/types'
import { outcomeOf, waitingOf, holdsAll, followsApp, type Outlook } from './approvalOutlook'
import { agentRole } from './factory'
import { compareText } from './order'
import { outsideOf } from './outside'

/** The jobs a crew gives an agent. */
export type Job = 'implementer' | 'reviewer' | 'triager' | 'specWriter' | 'verifier'

/** The agents of a project that can have a job, by title. One outside can't judge, nor do what it isn't let. */
export function agentsFor(agents: Agent[], namespace: string, job: Job): Agent[] {
  return agents
    .filter((a) => (a.metadata.namespace ?? namespace) === namespace)
    .filter((a) => {
      const outside = outsideOf(a)
      return !outside || (job !== 'reviewer' && job !== 'verifier' && outside.roles.includes(job))
    })
    .sort((a, b) => compareText(agentText(a), agentText(b)))
}

/** An agent in a list: its title, and the model where it names one. */
export function agentText(agent: Agent): string {
  const { title, model } = agentRole([agent], agent.metadata.namespace, agent.metadata.name)
  return model ? `${title} · ${model}` : title
}

/** The value that all the crews have, or undefined where they differ. */
export function common<T>(crews: Crew[], of: (crew: Crew) => T): { value: T } | undefined {
  if (!crews.length) return undefined
  const [first, ...rest] = crews.map(of)
  const text = JSON.stringify(first) ?? ''
  return rest.every((v) => (JSON.stringify(v) ?? '') === text) ? { value: first } : undefined
}

/** What the form of who helps holds: an agent's name, or one of these two. */
export const NOBODY = '-'
export const AS_IS = '='

export interface HelpersText {
  triager: string
  specWriter: string
  specApproval: string
  verifier: string
}

const APPROVES = 'Person'
const nameOf = (crew: Crew, job: 'triager' | 'specWriter' | 'verifier') => crew.spec[job]?.name ?? NOBODY

/** The form as it opens on these crews: AS_IS where they differ. */
export function helpersOf(crews: Crew[]): HelpersText {
  const of = (crew: (c: Crew) => string, among = crews) => common(among, crew)?.value ?? AS_IS
  const writers = crews.filter((c) => c.spec.specWriter)
  return {
    triager: of((c) => nameOf(c, 'triager')),
    specWriter: of((c) => nameOf(c, 'specWriter')),
    specApproval: writers.length ? of((c) => c.spec.specApproval ?? APPROVES, writers) : APPROVES,
    verifier: of((c) => nameOf(c, 'verifier')),
  }
}

/** The change that a form asks for, from how it opened: only what the person chose anew. */
export function helpersChange(was: HelpersText, now: HelpersText): CrewChange {
  const change: CrewChange = {}
  for (const job of ['triager', 'specWriter', 'verifier'] as const)
    if (now[job] !== was[job] && now[job] !== AS_IS) change[job] = now[job] === NOBODY ? null : { name: now[job] }
  // That you approve a plan is what holds when a crew says nothing.
  if (now.specApproval !== was.specApproval && now.specApproval !== AS_IS && now.specWriter !== NOBODY)
    change.specApproval = now.specApproval === 'Reviewer' ? 'Reviewer' : null
  return change
}

/** The plans that wait for a person now and go ahead when the reviewer's word is enough. */
export function plansLetGo(crews: Crew[], change: CrewChange, tasks: Task[]): Task[] {
  if (change.specApproval !== 'Reviewer') return []
  const names = crews.filter((c) => c.spec.specApproval !== 'Reviewer').map((c) => c.metadata.name)
  return tasks.filter(
    (t) =>
      t.spec.kind === 'Spec' &&
      t.status?.phase === 'AwaitingApproval' &&
      names.includes(t.metadata.labels?.['factory.thopus.io/crew'] ?? ''),
  )
}

/** The CRD's caps on the table of labels. */
export const MAX_LABELS = 20
const LABEL_LENGTH = 100

/** One line of the table as it is typed: '' leaves a job to the crew's own agent. */
export interface LabelRow {
  label: string
  implementer: string
  reviewer: string
  verifier: string
}

export const EMPTY_ROW: LabelRow = { label: '', implementer: '', reviewer: '', verifier: '' }

export const rowsOf = (routes: CrewRoute[] = []): LabelRow[] =>
  routes.map((r) => ({
    label: r.label,
    implementer: r.implementer?.name ?? '',
    reviewer: r.reviewer?.name ?? '',
    verifier: r.verifier?.name ?? '',
  }))

const routeOf = (row: LabelRow): CrewRoute => ({
  label: row.label.trim(),
  ...(row.implementer && { implementer: { name: row.implementer } }),
  ...(row.reviewer && { reviewer: { name: row.reviewer } }),
  ...(row.verifier && { verifier: { name: row.verifier } }),
})

/** The table as a crew holds it, null for an empty one. */
export const routesOf = (rows: LabelRow[]): CrewRoute[] | null => (rows.length ? rows.map(routeOf) : null)

/** What is wrong with a line, or undefined. */
export function rowFault(rows: LabelRow[], at: number): string | undefined {
  const { label, implementer, reviewer, verifier } = rows[at]
  const name = label.trim()
  if (!name) return 'Say which label.'
  if (name.length > LABEL_LENGTH) return `A label has at most ${LABEL_LENGTH} characters.`
  if (rows.findIndex((r) => r.label.trim() === name) < at) return 'This label is in the table already.'
  if (!implementer && !reviewer && !verifier) return 'Choose an agent for it.'
  return undefined
}

/** The tables that others in `crews` have now and that saving one for all would replace. */
export const otherTables = (crews: Crew[], rows: LabelRow[]): Crew[] =>
  crews.filter((c) => c.spec.routes?.length && JSON.stringify(rowsOf(c.spec.routes)) !== JSON.stringify(rows))

/** The app that made a crew, whose rules and limit the crew has where it has none of its own. */
export function appOf(crew: Crew, problems: Problem[]): Problem | undefined {
  const name = crew.metadata.labels?.[LABEL_PROBLEM]
  return name ? problems.find((p) => p.metadata.name === name) : undefined
}

/**
 * The rules to save on a crew for `next`: with none it would follow its app's, so no rules under an app that has
 * some is the one rule that says so.
 */
export const crewRules = (next: ApprovalRule[], app: ApprovalRule[]): ApprovalRule[] =>
  next.length || !app.length ? next : [{ require: 'Reviewer' }]

/** What `next` in place of a crew's rules does to its changes that wait. `tasks` is unset where they can't be read. */
export function crewOutlook(crew: Crew, next: ApprovalRule[], tasks: Task[] | undefined): Outlook {
  const was = crew.spec.approval ?? []
  const out: Outlook = { merges: [], maybe: [], unread: !tasks && !holdsAll(was, next) }
  for (const task of waitingOf(crew, tasks ?? [])) {
    const outcome = outcomeOf(task, was, next)
    if (outcome !== 'waits') out[outcome].push(task)
  }
  return out
}

/** Whether a crew that an app made has rules of its own; false for one that no app made, whose rules are just its. */
export const hasOwnRules = (crew: Crew): boolean => followsApp(crew) !== 'follows'

const RECORD = 'factory.thopus.io/problem-crew-defaults'

/** Whether a crew's limit is its own: it has one, and not the one its app gave it (NextCrewDefaults). */
export function hasOwnBudget(crew: Crew): boolean {
  const usd = crew.spec.taskBudgetUSD
  if (!usd) return false
  try {
    const record = JSON.parse(crew.metadata.annotations?.[RECORD] ?? '{}') as { taskBudgetUSD?: unknown } | null
    return record?.taskBudgetUSD !== usd
  } catch {
    return true
  }
}
