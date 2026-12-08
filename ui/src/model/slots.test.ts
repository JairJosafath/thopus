import { describe, expect, it } from 'vitest'
import { slotsCaption } from './slots'

describe('slotsCaption (#123)', () => {
  it('says the cap', () =>
    expect(slotsCaption({ maxSandboxes: 4, sandboxes: [] })).toBe(
      'The operator runs at most 4 agent sandboxes at a time; others wait their turn, longest waiter first.',
    ))
  it('says the slots come from the nodes', () =>
    expect(slotsCaption({ maxSandboxes: 6, perNode: 2, slotNodes: 3, sandboxes: [] })).toContain(
      'at most 6 agent sandboxes at a time (2 on each of the 3 nodes they may run on)',
    ))
  it('says one node', () =>
    expect(slotsCaption({ maxSandboxes: 1, perNode: 1, slotNodes: 1, sandboxes: [] })).toContain(
      'at most 1 agent sandbox at a time (1 on each of the 1 node they may run on)',
    ))
  it('says when nothing limits them', () =>
    expect(slotsCaption({ maxSandboxes: 0, unlimited: true, sandboxes: [] })).toContain('no limit'))
  it.each([
    [
      { maxSandboxes: 1, perNode: 1, slotNodes: 1, sandboxes: [] },
      'At most 1 agent works at a time; others wait their turn, longest waiter first.',
    ],
    [
      { maxSandboxes: 3, sandboxes: [] },
      'At most 3 agents work at a time; others wait their turn, longest waiter first.',
    ],
    [
      { maxSandboxes: 0, unlimited: true, sandboxes: [] },
      'No limit is set: every agent starts as soon as the factory has room for it.',
    ],
  ])('says it in words, without sandboxes or nodes, outside Advanced mode (#571): %o', (agents, text) =>
    expect(slotsCaption(agents, false)).toBe(text),
  )
})
