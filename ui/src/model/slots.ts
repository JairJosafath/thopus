// The agent slots' caption: how many agents work at once, and why that many (#123).

import type { AgentSlots } from '../k8s/health'

export function slotsCaption(agents?: AgentSlots): string {
  if (!agents) return 'The operator runs at most … agent sandboxes at a time.'
  if (agents.unlimited)
    return 'The operator sets no limit on agent sandboxes: every Task gets one, where the cluster has room.'
  const n = agents.maxSandboxes
  const most = `The operator runs at most ${n} agent sandbox${n === 1 ? '' : 'es'} at a time`
  const why =
    agents.perNode !== undefined && agents.slotNodes !== undefined
      ? ` (${agents.perNode} on each of the ${agents.slotNodes} node${agents.slotNodes === 1 ? '' : 's'} they may run on)`
      : ''
  return `${most}${why}; others wait their turn, longest waiter first.`
}
