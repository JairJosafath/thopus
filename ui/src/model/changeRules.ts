// Which rules hold for a change (#994), as internal/model RulesFor says it: those of its part's crew, else its
// app's, whoever started the work. Work that a person started names who judges it; where that isn't who the crew
// has judge, the change waits for a person too. From that: what another choice does to the changes that wait now.

import { LABEL_CREW, type ApprovalRule, type Crew, type Task, type Unit } from '../k8s/types'
import type { CrewChange } from '../k8s/crews'
import { holdsAll, outcomeOf, type Outcome, type Outlook } from './approvalOutlook'

/** What guards the parts of an app: their crews, and the app's own rules. */
export interface Guard {
  crews: Crew[]
  app: ApprovalRule[]
}

export interface ChangeRules {
  rules: ApprovalRule[]
  /** A person approves what the rules leave to the change's judges. */
  person: boolean
}

const text = (rules: ApprovalRule[]) =>
  JSON.stringify(rules.map((r) => [r.paths ?? [], r.labels ?? [], r.changedLinesOver ?? 0, r.require]))

/** A crew without rules of its own has the app's. */
const rulesOf = (crew: Crew, app: ApprovalRule[]) => (crew.spec.approval?.length ? crew.spec.approval : app)

/** Whether the crew's judges judge a change that a person started. A verifier it doesn't have takes nothing away. */
const judges = ({ spec }: Crew, task: Task) =>
  (task.spec.reviewerRef ?? task.spec.agentRef).name === spec.reviewer.name &&
  (!spec.verifier || task.spec.verifierRef?.name === spec.verifier.name)

export function rulesFor(task: Task, { crews, app }: Guard): ChangeRules {
  const its = crews.filter((c) => c.spec.unitRef.name === task.spec.unitRef?.name)
  if (!its.length) return { rules: app, person: false }
  const started = its.find((c) => c.metadata.name === task.metadata.labels?.[LABEL_CREW])
  if (started) return { rules: rulesOf(started, app), person: false }
  const rules = rulesOf(its[0], app)
  if (its.some((c) => text(rulesOf(c, app)) !== text(rules))) return { rules: [], person: true }
  return { rules, person: !its.some((c) => judges(c, task)) }
}

/** What a change that waits does once `next` holds for it in place of `was`. */
export function outcomeBy(task: Task, was: ChangeRules, next: ChangeRules): Outcome {
  if (was.person === next.person && text(was.rules) === text(next.rules)) return 'waits'
  if (!next.person) return outcomeOf(task, was.rules, next.rules)
  // Only a rule that asks for nobody lets go of it.
  if (!next.rules.some((r) => r.require === 'None')) return 'waits'
  return outcomeOf(task, was.rules, next.rules) === 'waits' ? 'waits' : 'maybe'
}

/** The changes to these parts that wait for a person, and that nobody approved yet. */
export const waitingIn = (parts: string[], tasks: Task[]) =>
  tasks.filter(
    (t) =>
      t.status?.phase === 'AwaitingApproval' &&
      t.spec.kind !== 'Spec' &&
      !t.status.approval?.approvedBy &&
      parts.includes(t.spec.unitRef?.name ?? ''),
  )

/** What waits in `tasks` and may not once one of `nexts` guards it in place of `was`. */
function letGo(tasks: Task[], was: Guard, nexts: Guard[]): Pick<Outlook, 'merges' | 'maybe'> {
  const out = { merges: [] as Task[], maybe: [] as Task[] }
  for (const task of tasks) {
    const all = nexts.map((next) => outcomeBy(task, rulesFor(task, was), rulesFor(task, next)))
    const agreed = all.every((o) => o === all[0]) ? all[0] : 'maybe'
    // Rules from a split count beside these, and whether they hold the change isn't known here.
    const split = was.crews.some((c) => c.spec.unitRef.name === task.spec.unitRef?.name && c.spec.inheritedApproval)
    const outcome = split && agreed === 'merges' ? 'maybe' : agreed
    if (outcome !== 'waits') out[outcome].push(task)
  }
  return out
}

/** What `next` in place of an app's rules `was` does to the changes that wait in its parts. */
export function appOutlook(
  was: ApprovalRule[],
  next: ApprovalRule[],
  units: Unit[],
  crews: Record<'follows' | 'own' | 'unknown', Crew[]>,
  tasks: Task[] | undefined,
): Outlook {
  const { follows, own, unknown } = crews
  const theApps = (crew: Crew): Crew => ({ ...crew, spec: { ...crew.spec, approval: undefined } })
  const after = (rest: Crew[]) => ({ app: next, crews: [...follows.map(theApps), ...own, ...rest] })
  const waiting = waitingIn(
    units.map((u) => u.metadata.name),
    tasks ?? [],
  )
  return {
    // A crew of which it isn't known whose rules it has either follows or doesn't.
    ...letGo(waiting, { app: was, crews: [...follows, ...own, ...unknown] }, [
      after(unknown),
      after(unknown.map(theApps)),
    ]),
    unread: !tasks && !holdsAll(was, next),
  }
}

const replace = (crews: Crew[], by: Crew[]) => [
  ...crews.filter((c) => !by.some((b) => b.metadata.name === c.metadata.name)),
  ...by,
]

/** What `next` in place of a crew's own rules does to the changes that wait in its part; none is the app's. */
export function crewOutlook(crew: Crew, next: ApprovalRule[], guard: Guard, tasks: Task[] | undefined): Outlook {
  const { app } = guard
  const crews = replace(guard.crews, [crew])
  const changed = { ...crew, spec: { ...crew.spec, approval: next } }
  return {
    ...letGo(waitingIn([crew.spec.unitRef.name], tasks ?? []), { app, crews }, [
      { app, crews: replace(crews, [changed]) },
    ]),
    unread: !tasks && !holdsAll(rulesOf(crew, app), rulesOf(changed, app)),
  }
}

/** What another choice of who tries the result does to work that a person started without the one who does now. */
export function verifierOutlook(changed: Crew[], change: CrewChange, guard: Guard, tasks: Task[] | undefined): Outlook {
  if (change.verifier === undefined || !changed.length) return { merges: [], maybe: [], unread: false }
  const { app } = guard
  const crews = replace(guard.crews, changed)
  const verifier = change.verifier ?? undefined
  const parts = changed.map((c) => c.spec.unitRef.name)
  return {
    ...letGo(waitingIn(parts, tasks ?? []), { app, crews }, [
      {
        app,
        crews: replace(
          crews,
          changed.map((c) => ({ ...c, spec: { ...c.spec, verifier } })),
        ),
      },
    ]),
    unread: !tasks && changed.some((c) => c.spec.verifier),
  }
}
