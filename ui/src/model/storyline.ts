// A project's story in one line (docs/plans/done/ui-lifecycle.md, step 9): from its
// Problems to the plan, the model, the repositories, the Tasks and the releases,
// each step counted from `status` and pointing at where its objects are.

import type { StoryData } from '../k8s/sources'
import { plural, type Tone } from './describe'
import { crewReleases } from './releases'

/** Where a step's objects are: an area of the shell, or one object's page. */
export type StoryTarget = { area: 'problems' | 'work' | 'story' } | { kind: string; name: string }

export interface StoryStep {
  key: 'problems' | 'plan' | 'model' | 'repos' | 'tasks' | 'releases'
  label: string
  /** The step's headline, such as "3 units". */
  value: string
  /** One line under it, or undefined when there is nothing more to say. */
  detail?: string
  /** unknown: nothing there yet. */
  tone: Tone
  to: StoryTarget
}

/** The steps of a project's story, in order. */
export function storyline(data: StoryData): StoryStep[] {
  return [problemsStep(data), planStep(data), modelStep(data), reposStep(data), tasksStep(data), releasesStep(data)]
}

/** One Problem's page, or the Problems area when there are none or several. */
function problemsTarget(data: StoryData): StoryTarget {
  return data.problems.length === 1 ? { kind: 'Problem', name: data.problems[0].metadata.name } : { area: 'problems' }
}

function problemsStep(data: StoryData): StoryStep {
  const { problems } = data
  const counts = new Map<string, number>()
  for (const b of problems) {
    const phase = b.status?.phase ?? (b.spec.idea ? 'Pending' : 'HandWritten')
    counts.set(phase, (counts.get(phase) ?? 0) + 1)
  }
  return {
    key: 'problems',
    label: 'Problems',
    value: problems.length ? plural(problems.length, 'Problem') : 'No Problem yet',
    detail: problems.length
      ? [...counts.entries()].map(([phase, n]) => `${n} ${phase}`).join(', ')
      : 'An app idea starts a Problem',
    tone: problems.some((b) => b.status?.phase === 'Failed')
      ? 'error'
      : problems.some((b) => b.status?.phase === 'NeedsInput')
        ? 'waiting'
        : problems.length
          ? 'ok'
          : 'unknown',
    to: problemsTarget(data),
  }
}

function planStep(data: StoryData): StoryStep {
  const rounds = data.problems.reduce(
    (n, b) => n + (b.status?.history ?? []).filter((h) => h.outcome === 'Applied' || h.outcome === 'Tended').length,
    0,
  )
  const issues = data.problems.reduce((n, b) => n + (b.status?.issues?.length ?? 0), 0)
  const asking = data.problems.filter((b) => b.status?.phase === 'NeedsInput').length
  return {
    key: 'plan',
    label: 'Plan',
    value: rounds ? `${plural(rounds, 'round')} applied` : 'Not planned yet',
    detail: asking
      ? `${plural(asking, 'Problem waits', 'Problems wait')} for your answer`
      : issues
        ? `${plural(issues, 'issue')} filed`
        : undefined,
    tone: asking ? 'waiting' : rounds ? 'ok' : 'unknown',
    to: problemsTarget(data),
  }
}

function modelStep(data: StoryData): StoryStep {
  const { units } = data
  const uses = units.reduce((n, u) => n + (u.spec.uses?.length ?? 0), 0)
  const connectors = new Set(units.flatMap((u) => u.spec.connectorRefs ?? [])).size
  return {
    key: 'model',
    label: 'Model',
    value: units.length ? plural(units.length, 'unit') : 'No unit yet',
    detail: units.length ? `${plural(uses, 'use')} between them, ${plural(connectors, 'connector')}` : undefined,
    tone: units.length ? 'ok' : 'unknown',
    to: { area: 'story' },
  }
}

function reposStep(data: StoryData): StoryStep {
  const { units } = data
  const withRepo = units.filter((c) => c.status?.repositoryURL).length
  const failed = units.filter((c) => c.status?.phase === 'Failed').length
  const scaffolding = units.filter((c) => c.status?.phase === 'Scaffolding').length
  const detail = [failed ? `${failed} Failed` : '', scaffolding ? `${scaffolding} Scaffolding` : '']
    .filter(Boolean)
    .join(', ')
  return {
    key: 'repos',
    label: 'Repositories',
    value: units.length ? `${withRepo} of ${plural(units.length, 'unit')}` : 'No unit yet',
    detail: detail || (units.length ? `${units.length - withRepo} without one yet` : undefined),
    tone: failed ? 'error' : scaffolding ? 'progress' : withRepo ? 'ok' : 'unknown',
    to: units.length === 1 ? { kind: 'Unit', name: units[0].metadata.name } : { area: 'story' },
  }
}

function tasksStep(data: StoryData): StoryStep {
  const by = (phases: string[]) => data.tasks.filter((t) => phases.includes(t.status?.phase ?? 'Pending')).length
  const active = by(['Pending', 'Implementing', 'Checking', 'Reviewing'])
  const blocked = by(['Blocked'])
  const merged = by(['Merged'])
  const failed = by(['Failed'])
  const detail = [
    merged ? `${merged} merged` : '',
    blocked ? `${blocked} blocked` : '',
    failed ? `${failed} failed` : '',
  ]
    .filter(Boolean)
    .join(', ')
  return {
    key: 'tasks',
    label: 'Tasks',
    value: data.tasks.length ? `${active} active` : 'No Task yet',
    detail: detail || undefined,
    tone: failed || blocked ? 'waiting' : active ? 'progress' : merged ? 'ok' : 'unknown',
    to: { area: 'work' },
  }
}

function releasesStep(data: StoryData): StoryStep {
  const released = crewReleases(data.crews)
  const newest = released[0]
  const failed = released.some((r) => r.release.run === 'Failed' || r.release.publish?.state === 'Failed')
  return {
    key: 'releases',
    label: 'Releases',
    value: newest ? newest.release.tag : 'No release yet',
    detail: data.crews.length ? `${released.length} of ${plural(data.crews.length, 'Crew')} released` : undefined,
    tone: failed ? 'error' : newest ? 'ok' : 'unknown',
    to: newest && released.length === 1 ? { kind: 'Crew', name: newest.crew } : { area: 'work' },
  }
}
