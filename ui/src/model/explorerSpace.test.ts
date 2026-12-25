// Where the explorer's scene puts things and names (#818), at six and at three
// hundred boxes: on their plates, in their scopes' columns, none in another's
// place, the same every time, and no name over another.

import { describe, expect, it } from 'vitest'
import { explorerFixture } from '../demo/explorerFixture'
import type { ExplorerAnswer } from './explorer'
import { markOf, stepsOf } from './explorer'
import { lineTo, meaningOf, nextInSpace, placeTags, spaceOf, type SpaceBox, type SpaceLink } from './explorerSpace'

const LAYERS = ['goal', 'actor', 'action', 'thing', 'unit'].map((id) => ({ id }))

function drawn(n: 6 | 300) {
  const { items, units } = explorerFixture(n)
  const boxes: SpaceBox[] = [
    ...items
      .filter((i) => LAYERS.some((l) => l.id === i.core))
      .map((i) => ({ id: i.name, layer: i.core!, scope: i.scope })),
    ...units.map((u) => ({ id: u.name, layer: 'unit' })),
  ]
  const links: SpaceLink[] = [
    ...items.flatMap((i) => (i.links ?? []).map((l) => ({ from: i.name, to: l.to, as: l.as ?? '' }))),
    ...units.flatMap((u) => u.uses.map((to) => ({ from: u.name, to, as: 'uses' }))),
  ]
  return { boxes, links }
}

describe.each([6, 300] as const)('the space of %i boxes', (n) => {
  const { boxes, links } = drawn(n)
  it.each([false, true])('has each on its plate, in its scope and in a place of its own (narrow: %s)', (narrow) => {
    const space = spaceOf(LAYERS, boxes, links, narrow)
    expect(space.boxes.size).toBe(n)
    const taken = new Set<string>()
    for (const b of boxes) {
      const p = space.boxes.get(b.id)!
      expect(LAYERS[p.plate].id).toBe(b.layer)
      expect(p.y).toBe(space.plates[p.plate])
      expect(Math.abs(p.x)).toBeLessThan(space.width / 2)
      expect(Math.abs(p.z)).toBeLessThan(space.depth / 2)
      if (b.scope) {
        const column = space.scopes.find((s) => s.name === b.scope)!
        expect(p.x).toBeGreaterThan(column.from)
        expect(p.x).toBeLessThan(column.to)
      }
      taken.add([p.plate, p.x.toFixed(2), p.z.toFixed(2)].join())
    }
    expect(taken.size).toBe(n)
  })

  it('is the same every time, and a proposed link moves nothing', () => {
    const space = spaceOf(LAYERS, boxes, links, false)
    const more = [...links, { from: boxes[0].id, to: boxes[n - 1].id, as: 'x', how: 'added' }]
    expect(spaceOf(LAYERS, boxes, more, false).boxes).toEqual(space.boxes)
  })

  it('comes to every box with the arrow keys', () => {
    const space = spaceOf(LAYERS, boxes, links, false)
    const reached = new Set([boxes[0].id])
    for (const id of reached)
      for (const key of ['ArrowLeft', 'ArrowRight', 'ArrowUp', 'ArrowDown']) {
        const next = nextInSpace(space, id, key)
        if (next) reached.add(next)
      }
    expect(reached.size).toBe(n)
  })
})

it('puts a Unit, which says no scope, with what it is linked to', () => {
  const { boxes, links } = drawn(300)
  const space = spaceOf(LAYERS, boxes, links, false)
  const returns = space.scopes.find((s) => s.name === 'returns')!
  const { x } = space.boxes.get('returns-mail')!
  expect(x).toBeGreaterThan(returns.from)
  expect(x).toBeLessThan(returns.to)
})

it('draws an app without a scope, or without anything', () => {
  expect(spaceOf(LAYERS, [{ id: 'a', layer: 'goal' }], [], true).boxes.get('a')?.x).toBeCloseTo(0)
  expect(spaceOf(LAYERS, [], [], false).boxes.size).toBe(0)
})

it('gives what a line means one of five looks, and an unknown word the plain one', () => {
  expect(['serves', 'performed by', 'reads', 'changes', 'uses', 'a new word'].map(meaningOf)).toEqual([
    'aim',
    'act',
    'read',
    'change',
    'tie',
    'tie',
  ])
})

describe('placing names', () => {
  const tag = (id: string, rank: number, ...spots: [number, number][]) => ({ id, w: 40, h: 20, rank, spots })
  const size = { w: 200, h: 100 }

  it('puts the important first and none over another', () => {
    const tags = [tag('b', 2, [50, 50], [50, 80]), tag('a', 1, [50, 50]), tag('c', 3, [60, 55])]
    expect(placeTags(tags, size, [])).toEqual([1, 0, -1])
  })

  it('leaves out what would be cut off or lie over another solid, but not over its own', () => {
    const at = { x: 50, y: 50, r: 6 }
    expect(placeTags([tag('a', 1, [10, 50])], size, [])).toEqual([-1])
    expect(placeTags([tag('a', 1, [50, 50])], size, [{ id: 'other', ...at }])).toEqual([-1])
    expect(placeTags([tag('a', 1, [50, 50])], size, [{ id: 'a', ...at }])).toEqual([0])
    expect(placeTags([{ ...tag('a', 1, [50, 50]), must: true }], size, [{ id: 'other', ...at }])).toEqual([0])
  })

  it('rather keeps clear of where a cable arrives, but doesn’t go far for it', () => {
    const tip = { id: 'tip', x: 50, y: 50, r: 5, soft: true }
    expect(placeTags([tag('a', 1, [50, 50], [50, 80])], size, [tip])).toEqual([1])
    expect(placeTags([tag('a', 1, [50, 50])], size, [tip])).toEqual([0])
    const far = Array.from({ length: 6 }, (): [number, number] => [50, 50])
    expect(placeTags([tag('a', 1, ...far, [150, 80])], size, [tip])).toEqual([0])
  })

  it('puts no name where it would read as that of another thing', () => {
    const solids = [
      { id: 'a', x: 30, y: 50, r: 6 },
      { id: 'b', x: 110, y: 50, r: 6 },
    ]
    expect(placeTags([tag('a', 1, [80, 50], [60, 50])], size, solids)).toEqual([1])
    // Straight above it a line says whose it is.
    expect(lineTo(solids[0], [40, 10], 40, 20)).toBe(24)
    expect(lineTo(solids[0], [60, 50], 40, 20)).toBeUndefined()
  })

  it('lets one that found no spot go first, where all then have one', () => {
    expect(placeTags([tag('a', 1, [50, 50], [50, 80]), tag('b', 1, [50, 50])], size, [])).toEqual([1, 0])
    expect(placeTags([tag('a', 1, [50, 50], [50, 80]), tag('b', 2, [50, 50])], size, [])).toEqual([0, -1])
  })

  it('keeps a name where it was while it can', () => {
    expect(placeTags([{ ...tag('a', 1, [50, 50], [50, 80]), held: 1 }], size, [])).toEqual([1])
    const far = Array.from({ length: 6 }, (): [number, number] => [50, 50])
    expect(placeTags([{ ...tag('a', 1, ...far, [150, 80]), held: 6 }], size, [])).toEqual([0])
    expect(placeTags([tag('b', 1, [50, 50]), { ...tag('a', 2, [50, 50]), held: 0 }], size, [])).toEqual([0, -1])
  })
})

it('marks a box for its own gaps, for an open question on it, and first for a mistake', () => {
  const box = { id: 'a', name: 'A', layer: 'goal', kind: 'Goal' }
  const gaps = [{ key: 'answer', text: 'Who?' }]
  const pin = { id: 'q', name: 'Q', kind: 'Question', about: ['a'] }
  expect(markOf(box, [pin])).toBeUndefined()
  expect(markOf(box, [{ ...pin, gaps }])).toBe('gap')
  expect(markOf({ ...box, gaps }, [])).toBe('gap')
  expect(markOf({ ...box, gaps, wrong: 'No such link' }, [])).toBe('wrong')
})

it('says how far from the pick what breaks is, for each box and the link to it', () => {
  const answer = {
    pick: {
      id: 'a',
      rests: [],
      breaks: [
        { id: 'b', via: 'l', far: 1 },
        { id: 'c', via: 'm', far: 2 },
      ],
    },
  } as unknown as ExplorerAnswer
  expect([...stepsOf(answer, 'a', 'breaks')!]).toEqual([
    ['a', 0],
    ['b', 1],
    ['l', 1],
    ['c', 2],
    ['m', 2],
  ])
  expect(stepsOf(answer, 'a', 'links')).toBeUndefined()
  expect(stepsOf(answer, 'other', 'breaks')).toBeUndefined()
})
