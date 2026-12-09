// An Agent's page's model (docs/plans/done/harness-choice.md, step 10): its
// approach in words, and the Tasks it runs.

import type { Agent, Task } from '../k8s/types'
import { compareText } from './order'

/** What each approach does, in a line (Agent.spec.approach). */
export const APPROACHES: Record<string, string> = {
  default: 'what the harness does on its own: every tool, and every setting source and MCP server it finds',
  lean: 'each role offered only the tools it needs, the repository’s project settings alone, and no MCP server',
}

/** Its approach and what it means; the API server defaults an unset one to default. */
export function describeApproach(agent: Agent): string {
  const approach = agent.spec.approach || 'default'
  const meaning = APPROACHES[approach]
  return meaning ? `${approach}: ${meaning}` : approach
}

/** The Tasks an Agent implements, reviews or verifies, newest first. */
export function agentTasks(agent: Agent, tasks: Task[]): Task[] {
  const ns = agent.metadata.namespace ?? ''
  const name = agent.metadata.name
  return tasks
    .filter(
      (t) =>
        (t.metadata.namespace ?? '') === ns &&
        [t.spec.agentRef, t.spec.reviewerRef, t.spec.verifierRef].some((r) => r?.name === name),
    )
    .sort(
      (a, b) =>
        compareText(b.metadata.creationTimestamp ?? '', a.metadata.creationTimestamp ?? '') ||
        compareText(a.metadata.name, b.metadata.name),
    )
}
