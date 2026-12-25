import { describe, expect, it } from 'vitest'
import { explorerFixture } from '../demo/explorerFixture'
import {
  arrowOf,
  between,
  BOX_H,
  layoutOf,
  lineOf,
  linesAt,
  nextBox,
  orderBoxes,
  wordsOn,
  type Layout,
} from './explorerLayout'

const LAYERS = ['goal', 'actor', 'action', 'thing', 'unit'].map((id) => ({ id, name: id }))

/** The boxes and links of a fixture, as near as the drawing needs them. */
function drawn(n: 6 | 300) {
  const { items, units } = explorerFixture(n)
  const boxes = [
    ...items.filter((i) => LAYERS.some((l) => l.id === i.core)).map((i) => ({ ...i, id: i.name, layer: i.core! })),
    ...units.map((u) => ({ id: u.name, name: u.name, layer: 'unit', scope: undefined })),
  ]
  const links = items.flatMap((i) => (i.links ?? []).map((l) => ({ id: `${i.name}/${l.to}`, from: i.name, to: l.to })))
  return { boxes, links, order: orderBoxes(LAYERS, boxes, links) }
}

/** The pairs of named boxes that touch. */
function touching(layout: Layout): string[] {
  const all = [...layout.boxes].filter(([, b]) => !b.dot)
  return all.flatMap(([id, a], i) =>
    all
      .slice(i + 1)
      .filter(([, b]) => Math.abs(a.x - b.x) < (a.w + b.w) / 2 && Math.abs(a.y - b.y) < BOX_H)
      .map(([other]) => `${id} and ${other}`),
  )
}

describe('the explorer’s layout (#818)', () => {
  for (const n of [6, 300] as const)
    for (const width of [320, 343, 700, 1100, 1500])
      it(`lets no name of ${n} boxes cover another at ${width} px, flat, stacked or turned`, () => {
        const { boxes, order } = drawn(n)
        expect(boxes.length).toBe(n)
        for (const tilt of [0, 0.5, 1])
          for (const turn of [-1, -0.4, 0, 0.6, 1]) {
            const layout = layoutOf({ layers: LAYERS, order, width, tilt, turn })
            expect(layout.boxes.size).toBe(n)
            expect(touching(layout)).toEqual([])
            for (const b of layout.boxes.values()) {
              expect(b.x - b.w / 2).toBeGreaterThanOrEqual(0)
              expect(b.x + b.w / 2).toBeLessThanOrEqual(width)
              expect(b.w).toBeGreaterThan(120)
            }
          }
      })

  it('keeps every box in its cell between the stack and the flat view', () => {
    const { order } = drawn(300)
    const at = (tilt: number, turn: number) =>
      [...layoutOf({ layers: LAYERS, order, width: 1100, tilt, turn }).boxes].map(
        ([id, b]) => `${id} ${b.plate} ${b.col} ${b.row}`,
      )
    expect(at(1, 0.6)).toEqual(at(0, 0))
    expect(at(1, -1)).toEqual(at(0, 0))
  })

  it('folds the rows with nothing to name, and still covers nothing', () => {
    const { order } = drawn(300)
    const named = new Set([order[0][0], order[2][11], order[3][5], order[4][2]])
    const options = { layers: LAYERS, order, width: 1100, tilt: 1, turn: 0.6 }
    const whole = layoutOf(options)
    const folded = layoutOf({ ...options, named })
    expect(folded.height).toBeLessThan(whole.height / 2)
    expect([...folded.boxes].filter(([, b]) => !b.dot).map(([id]) => id)).toHaveLength(named.size)
    expect(touching(folded)).toEqual([])
    for (const [id, b] of folded.boxes) expect(b.col).toBe(whole.boxes.get(id)!.col)
    // Halfway there is halfway there.
    const id = order[4][2]
    expect(between(whole, folded, 0.5).boxes.get(id)!.y).toBeCloseTo(
      (whole.boxes.get(id)!.y + folded.boxes.get(id)!.y) / 2,
    )
    expect(between(whole, folded, 1)).toBe(folded)
  })

  it('hides the part of a line that a plate is over, and only in the stack', () => {
    const boxes = LAYERS.map((l) => ({ id: l.id, name: l.id, layer: l.id }))
    const order = orderBoxes(LAYERS, boxes, [])
    const link = { id: 'l', from: 'goal', to: 'thing' }
    const stack = layoutOf({ layers: LAYERS, order, width: 700, tilt: 1, turn: 0.6 })
    const line = lineOf(stack, link)!
    // Under the plate it starts on, in front of the next, through it and behind; twice; then out to its end.
    expect(line.runs.map((r) => r.behind)).toEqual([true, false, true, false, true, false])
    expect(line.holes).toHaveLength(2)
    const back = lineOf(stack, { id: 'l', from: 'thing', to: 'goal' })!
    expect(back.runs.map((r) => r.behind)).toEqual([false, true, false, true, false, true])
    expect(lineOf(stack, link, false)!.runs.map((r) => r.behind)).toEqual([false])
    expect(arrowOf(line.points)).toMatch(/^M.* z$/)
  })

  it('draws a line between any two boxes, also a box and itself, and none to a box that isn’t there', () => {
    const { order, links } = drawn(300)
    const layout = layoutOf({ layers: LAYERS, order, width: 343, tilt: 1, turn: 0.6 })
    expect(links.length).toBeGreaterThan(300)
    for (const l of links) expect(lineOf(layout, l), l.id).toBeDefined()
    const one = order[0][0]
    expect(lineOf(layout, { id: 'self', from: one, to: one })).toBeDefined()
    expect(lineOf(layout, { id: 'gone', from: one, to: 'gone' })).toBeUndefined()
  })

  it('finds the lines under a finger, nearest first', () => {
    const line = (id: string, y: number) => ({
      id,
      points: [
        { x: 0, y },
        { x: 100, y },
      ],
      runs: [],
      holes: [],
    })
    const lines = [line('a', 0), line('b', 30), line('c', 10)]
    expect(linesAt(lines, { x: 50, y: 8 }, 22)).toEqual(['c', 'a', 'b'])
    expect(linesAt(lines, { x: 50, y: 60 }, 22)).toEqual([])
  })

  it('writes a line’s word only where it covers nothing', () => {
    const { order, links } = drawn(300)
    const layout = layoutOf({ layers: LAYERS, order, width: 1100, tilt: 1, turn: 0.6 })
    const words = wordsOn(
      layout,
      links.slice(0, 80).map((l) => ({ line: lineOf(layout, l)!, text: 'is performed by' })),
    )
    expect(words.length).toBeGreaterThan(0)
    for (const w of words)
      for (const b of layout.boxes.values())
        expect(Math.abs(w.x - b.x) >= (w.w + b.w) / 2 || Math.abs(w.y - b.y) >= BOX_H / 2).toBe(true)
  })

  it('goes from box to box with the arrow keys, and reaches every one', () => {
    for (const n of [6, 300] as const) {
      const { order } = drawn(n)
      const layout = layoutOf({ layers: LAYERS, order, width: 1100, tilt: 1, turn: 0.6 })
      const seen = new Set([order[0][0]])
      const todo = [...seen]
      for (let id = todo.pop(); id; id = todo.pop())
        for (const key of ['ArrowLeft', 'ArrowRight', 'ArrowUp', 'ArrowDown']) {
          const next = nextBox(layout, id, key)
          if (next && !seen.has(next)) todo.push(next)
          if (next) seen.add(next)
        }
      expect(seen.size).toBe(n)
    }
  })
})
