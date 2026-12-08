// The agent slots' caption: how many agents work at once, and why that many
// (#123). In words outside Advanced mode (#571); with it, the sandboxes and
// the nodes they may run on.

import type { AgentSlots } from '../k8s/health'

export function slotsCaption(agents?: AgentSlots, advanced = true): string {
  if (!advanced) {
    if (!agents) return 'At most … agents work at a time.'
    if (agents.unlimited) return 'No limit is set: every agent starts as soon as the factory has room for it.'
    const n = agents.maxSandboxes
    return `At most ${n === 1 ? '1 agent works' : `${n} agents work`} at a time; others wait their turn, longest waiter first.`
  }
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
