// The Loop's stage rail (#488, after Figma's 09 Loop): the ten stages of
// loop.ts grouped in three phases, and what each Stage tile shows besides its
// count. Pure, so the rail's states are table-tested without React.

import type { LoopStage, StageKey } from './loop'

/** The Loop's three phases, as Figma groups the ten stages. */
export const PHASES: { name: string; stages: StageKey[] }[] = [
  { name: 'Plan', stages: ['idea', 'triage', 'spec', 'specReview'] },
  { name: 'Build', stages: ['implement', 'codeReview', 'verify'] },
  { name: 'Ship', stages: ['productReview', 'ship', 'monitor'] },
]

/** The stages whose items are Tasks, which Work's board shows too. */
export const TASK_STAGES: StageKey[] = ['triage', 'spec', 'specReview', 'implement', 'codeReview', 'verify']

/** A tile's state: a failure in the stage wins, then a person's wait. */
export function stageTone(stage: LoopStage): 'default' | 'person' | 'alert' {
  if (stage.items.some((i) => i.trouble)) return 'alert'
  return stage.person ? 'person' : 'default'
}

/** A tile's line under its count: what the count alone does not say. */
export function stageDetail(stage: LoopStage): string | undefined {
  if (stage.key === 'monitor') {
    const healthy = `${stage.healthy ?? 0} healthy`
    return stage.count ? `failing · ${healthy}` : healthy
  }
  if (stage.person && stage.count > 0) return 'waits on you'
  return undefined
}

/** How many items wait on a person: the two review points' counts. */
export function waitingOnPerson(stages: LoopStage[]): number {
  return stages.filter((s) => s.person).reduce((sum, s) => sum + s.count, 0)
}
