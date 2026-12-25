// Where the explorer (#818) draws things: a plate per layer, boxes in the cells
// of a grid on it, lines between them. The stack and the flat view are the same
// grid: every box keeps its column and row, and only the tilt differs. A name
// covers no other box by construction: a cell is as wide as its box and a gap,
// and a row as high as its box, a gap and what the tilt moves a neighbour by.
// Pure: no DOM, so explorerLayout.test.ts holds it at six and three hundred boxes.

import { compareText } from './order'

export const BOX_H = 34
const GAP_X = 10
const GAP_Y = 10
/** The narrowest and widest a column gets. */
const CELL_MIN = 134
const CELL_MAX = 210
/** A row with no box to name, a dot each; and the most that a run of them takes. */
const FOLDED_H = 9
const FOLDED_RUN = 45
/** The layer's name over its plate, and the space under a plate. */
const HEAD_H = 24
const PLATE_GAP = 16
const PAD = 12
/** How far the stack leans to the side at most, of the width, and goes down per column. */
const LEAN = 0.12
const SLOPE = 5

export interface Point {
  x: number
  y: number
}

export interface PlacedBox extends Point {
  /** x and y are its middle; w its width. */
  w: number
  plate: number
  col: number
  row: number
  /** Drawn as a dot: its row has nothing to name. */
  dot: boolean
}

export interface Plate {
  id: string
  name: string
  /** Its corners, clockwise from the back left. */
  corners: [Point, Point, Point, Point]
  boxes: number
}

export interface Layout {
  width: number
  height: number
  plates: Plate[]
  boxes: Map<string, PlacedBox>
}

interface LayoutBox {
  id: string
  name: string
  layer: string
  scope?: string
}
interface LayoutLink {
  id: string
  from: string
  to: string
}

/** How many times the order is improved; more changes nothing one sees. */
const SWEEPS = 4

/**
 * The boxes of each layer in the order they stand: by scope, then near what
 * they are linked to on the other layers, so a line is short.
 */
export function orderBoxes(layers: { id: string }[], boxes: LayoutBox[], links: LayoutLink[]): string[][] {
  const byName = (a: LayoutBox, b: LayoutBox) => compareText(a.scope ?? '', b.scope ?? '') || compareText(a.id, b.id)
  const rows = layers.map((l) => boxes.filter((b) => b.layer === l.id).sort(byName))
  const near = new Map<string, string[]>(boxes.map((b) => [b.id, []]))
  for (const l of links) {
    if (l.from === l.to || !near.has(l.from) || !near.has(l.to)) continue
    near.get(l.from)!.push(l.to)
    near.get(l.to)!.push(l.from)
  }
  const at = new Map<string, number>()
  const place = (row: LayoutBox[]) => row.forEach((b, i) => at.set(b.id, (i + 0.5) / row.length))
  rows.forEach(place)
  for (let sweep = 0; sweep < SWEEPS; sweep++) {
    for (const row of sweep % 2 ? [...rows].reverse() : rows) {
      const want = new Map(
        row.map((b) => {
          const to = near.get(b.id)!
          return [b.id, to.length ? to.reduce((sum, id) => sum + at.get(id)!, 0) / to.length : at.get(b.id)!]
        }),
      )
      row.sort(
        (a, b) =>
          compareText(a.scope ?? '', b.scope ?? '') || want.get(a.id)! - want.get(b.id)! || compareText(a.id, b.id),
      )
      place(row)
    }
  }
  return rows.map((row) => row.map((b) => b.id))
}

/** The column and row of the i-th of n boxes: down each column, so near in the order is near on the plate. */
export function cell(i: number, n: number, cols: number): { col: number; row: number } {
  // A row that isn't full is spread over the plate, so one box stands in its middle.
  if (n <= cols) return { col: ((i + 0.5) * cols) / n - 0.5, row: 0 }
  const long = n % cols || cols
  const rows = Math.ceil(n / cols)
  // The first `long` columns are full, the rest one short.
  if (i < long * rows) return { col: Math.floor(i / rows), row: i % rows }
  const rest = i - long * rows
  return { col: long + Math.floor(rest / (rows - 1)), row: rest % (rows - 1) }
}

export interface LayoutOptions {
  layers: { id: string; name: string }[]
  /** orderBoxes' answer. */
  order: string[][]
  width: number
  /** 0 flat, 1 the stack. */
  tilt: number
  /** Which way the stack leans: -1 to 1. */
  turn: number
  /** The boxes to name; the rows without one fold to dots. Unset names all. */
  named?: Set<string>
}

export function layoutOf({ layers, order, width, tilt, turn, named }: LayoutOptions): Layout {
  const most = Math.max(1, ...order.map((o) => o.length))
  const lean = width * LEAN
  const room = width - 2 * PAD - lean
  const cols = Math.max(1, Math.min(8, most, Math.floor(room / CELL_MIN)))
  const cw = Math.min(CELL_MAX, room / cols)
  const slope = SLOPE * tilt * turn
  const rowH = BOX_H + GAP_Y + Math.abs(slope)
  const across = cols * cw
  // The deepest plate leans by `lean` at most, and every plate by the same angle.
  const deepest = Math.max(1, ...order.map((o) => Math.ceil(o.length / cols))) * rowH
  const shear = tilt * turn * Math.min(0.5, lean / deepest)
  const left = (width - across - deepest * Math.abs(shear)) / 2 + (shear < 0 ? deepest * -shear : 0)

  const boxes = new Map<string, PlacedBox>()
  const plates: Plate[] = []
  let top = 0
  layers.forEach((layer, plate) => {
    const ids = order[plate] ?? []
    const cells = ids.map((_, i) => cell(i, ids.length, cols))
    const rows = Math.max(1, ...cells.map((c) => c.row + 1))
    const open = Array.from({ length: rows }, () => !named)
    if (named) ids.forEach((id, i) => named.has(id) && (open[cells[i].row] = true))
    // Where each row's middle is, from the plate's back edge.
    const middles: number[] = []
    let depth = GAP_Y / 2
    open.forEach((o, i) => {
      let h = rowH
      if (!o) {
        const from = open.lastIndexOf(true, i) + 1
        const to = open.indexOf(true, i)
        h = Math.min(FOLDED_H, FOLDED_RUN / ((to < 0 ? rows : to) - from))
      }
      middles.push(depth + h / 2)
      depth += h
    })
    depth += GAP_Y / 2
    // The plate's back left corner; the side that the slope lifts still clears what is above.
    const y0 = top + HEAD_H + Math.max(0, -slope * cols)
    const at = (u: number, d: number): Point => ({ x: left + u * cw + d * shear, y: y0 + d + u * slope })
    ids.forEach((id, i) => {
      const { col, row } = cells[i]
      const p = at(col + 0.5, middles[row])
      boxes.set(id, { ...p, w: cw - GAP_X, plate, col, row, dot: named !== undefined && !named.has(id) })
    })
    plates.push({
      id: layer.id,
      name: layer.name,
      corners: [at(0, 0), at(cols, 0), at(cols, depth), at(0, depth)],
      boxes: ids.length,
    })
    top = y0 + depth + Math.max(0, slope * cols) + PLATE_GAP
  })
  return { width, height: top, plates, boxes }
}

const mix = (a: number, b: number, t: number) => a + (b - a) * t
const mixPoint = (a: Point, b: Point, t: number): Point => ({ x: mix(a.x, b.x, t), y: mix(a.y, b.y, t) })

/** The way from one layout to another at t, 0 to 1. What is new stands where it will. */
export function between(a: Layout, b: Layout, t: number): Layout {
  if (t >= 1) return b
  return {
    width: b.width,
    height: mix(a.height, b.height, t),
    plates: b.plates.map((p) => {
      const was = a.plates.find((q) => q.id === p.id)
      if (!was) return p
      return { ...p, corners: p.corners.map((c, i) => mixPoint(was.corners[i], c, t)) as Plate['corners'] }
    }),
    boxes: new Map(
      [...b.boxes].map(([id, box]) => {
        const was = a.boxes.get(id)
        return [id, was ? { ...box, ...mixPoint(was, box, t), w: mix(was.w, box.w, t) } : box]
      }),
    ),
  }
}

/* Lines */

const SAMPLES = 72

export interface Line {
  id: string
  /** The line's points, from the edge of the one box to the edge of the other. */
  points: Point[]
  /** Its parts in order: behind says that a plate is over it. */
  runs: { behind: boolean; d: string }[]
  /** Where it goes through a plate. */
  holes: Point[]
}

interface Meets {
  from: number
  to: number
  nth: number
}

function inside(box: PlacedBox, p: Point, gap: number): boolean {
  if (box.dot) return Math.hypot(p.x - box.x, p.y - box.y) < 3 + gap
  return Math.abs(p.x - box.x) < box.w / 2 + gap && Math.abs(p.y - box.y) < BOX_H / 2 + gap
}

/** How deep a point of the screen is on a plate, 0 its back edge and 1 its front; undefined beside it. */
function depthOn(plate: Plate, p: Point): number | undefined {
  const [a, b, , d] = plate.corners
  const across = { x: b.x - a.x, y: b.y - a.y }
  const down = { x: d.x - a.x, y: d.y - a.y }
  const det = across.x * down.y - across.y * down.x
  if (!det) return undefined
  const q = { x: p.x - a.x, y: p.y - a.y }
  const u = (q.x * down.y - q.y * down.x) / det
  const v = (across.x * q.y - across.y * q.x) / det
  return u >= 0 && u <= 1 && v >= 0 && v <= 1 ? v : undefined
}

const path = (points: Point[]) => points.map((p, i) => `${i ? 'L' : 'M'}${p.x.toFixed(1)},${p.y.toFixed(1)}`).join(' ')

/**
 * The line of a link. Between plates it goes through each: a plate hides what
 * is under it, so the part of the line that has gone through is drawn as
 * behind it. `at` is where it meets its boxes, and `nth` sets apart the links
 * between the same two on one plate.
 */
export function lineOf(
  layout: Layout,
  link: LayoutLink,
  deep = true,
  { from: out, to: into, nth }: Meets = { from: 0, to: 0, nth: 0 },
): Line | undefined {
  const a = layout.boxes.get(link.from)
  const b = layout.boxes.get(link.to)
  if (!a || !b) return undefined
  let curve: (t: number) => Point
  if (a === b) {
    // To itself: a loop out of its right end.
    curve = (t) => ({
      x: a.x + a.w / 2 - 12 + Math.sin(t * Math.PI) * 16,
      y: a.y + BOX_H / 2 - Math.cos(t * Math.PI) * 9 + 6,
    })
  } else if (a.plate === b.plate) {
    // On one plate: an arc that comes out from under the boxes, below a row or beside a column.
    const beside = Math.abs(b.x - a.x) < a.w / 2
    const apart = Math.abs(b.row - a.row)
    const right = Math.max(a.x, b.x) + a.w / 2 + 24 < layout.width ? 1 : -1
    const c = {
      x: (a.x + b.x) / 2 + (beside ? right * (apart > 1 ? a.w + 16 : 12) + nth * 14 : 0),
      y: (a.y + b.y) / 2 + (beside ? 0 : BOX_H + GAP_Y + nth * 14),
    }
    curve = (t) => mixPoint(mixPoint(a, c, t), mixPoint(c, b, t), t)
  } else {
    // Upright where it meets a plate, as something that hangs from it.
    const pull = (b.y - a.y) * 0.4
    const from = { x: a.x + out * a.w, y: a.y }
    const to = { x: b.x + into * b.w, y: b.y }
    const c1 = { x: from.x, y: from.y + pull }
    const c2 = { x: to.x, y: to.y - pull }
    curve = (t) => {
      const [p, q, r] = [mixPoint(from, c1, t), mixPoint(c1, c2, t), mixPoint(c2, to, t)]
      return mixPoint(mixPoint(p, q, t), mixPoint(q, r, t), t)
    }
  }
  const all = Array.from({ length: SAMPLES + 1 }, (_, i) => curve(i / SAMPLES))
  let first = 0
  let last = SAMPLES
  if (a !== b) {
    while (first < last && inside(a, all[first], 1)) first++
    while (last > first && inside(b, all[last], 3)) last--
  }
  const points = all.slice(first, last + 1)
  if (points.length < 2) return undefined

  const [upper, lower] = a.plate <= b.plate ? [a.plate, b.plate] : [b.plate, a.plate]
  const behind = (p: Point): boolean => {
    if (!deep || upper === lower) return false
    for (let k = upper; k < lower; k++) {
      const depth = depthOn(layout.plates[k], p)
      // It leaves its own plate downwards at once, and goes through another halfway.
      if (depth !== undefined) return k === upper || depth > 0.5
    }
    return false
  }
  const runs: Line['runs'] = []
  const holes: Point[] = []
  let part: Point[] = [points[0]]
  let now = behind(points[1])
  for (let i = 1; i < points.length; i++) {
    const next = behind(points[i])
    if (next !== now) {
      runs.push({ behind: now, d: path(part) })
      const plate = layout.plates.find((pl, k) => k > upper && k < lower && depthOn(pl, points[i]) !== undefined)
      const depth = plate && depthOn(plate, points[i])
      if (depth !== undefined && Math.abs(depth - 0.5) < 0.3) holes.push(points[i - 1])
      part = [points[i - 1]]
      now = next
    }
    part.push(points[i])
  }
  runs.push({ behind: now, d: path(part) })
  return { id: link.id, points, runs, holes }
}

/** Where the lines of one box meet it, in parts of its width from its middle: apart, so each can be told and picked. */
const SPREAD = [0, 0.14, -0.14, 0.28, -0.28, 0.07, -0.07, 0.21, -0.21]

/** The lines of all the links, those of the lowest plates first, as they are painted. */
export function linesOf(layout: Layout, links: LayoutLink[], deep = true): Line[] {
  const met = new Map<string, number>()
  const count = (key: string) => {
    const n = met.get(key) ?? 0
    met.set(key, n + 1)
    return n
  }
  const lowest = new Map<string, number>()
  return links
    .flatMap((l) => {
      const a = layout.boxes.get(l.from)
      const b = layout.boxes.get(l.to)
      if (!a || !b) return []
      lowest.set(l.id, Math.max(a.plate, b.plate))
      const meet = (id: string) => SPREAD[count(id) % SPREAD.length]
      const meets =
        a.plate === b.plate
          ? { from: 0, to: 0, nth: count([l.from, l.to].sort().join('\n')) }
          : { from: meet(l.from), to: meet(l.to), nth: 0 }
      return lineOf(layout, l, deep, meets) ?? []
    })
    .sort((p, q) => lowest.get(q.id)! - lowest.get(p.id)!)
}

/** The arrow at a line's end. */
export function arrowOf(points: Point[], size = 7): string {
  const tip = points[points.length - 1]
  const from = points[Math.max(0, points.length - 5)]
  const angle = Math.atan2(tip.y - from.y, tip.x - from.x)
  const corner = (turn: number) =>
    `${(tip.x - size * Math.cos(angle + turn)).toFixed(1)},${(tip.y - size * Math.sin(angle + turn)).toFixed(1)}`
  return `M${tip.x.toFixed(1)},${tip.y.toFixed(1)} L${corner(0.45)} L${corner(-0.45)} z`
}

function toSegment(p: Point, a: Point, b: Point): number {
  const dx = b.x - a.x
  const dy = b.y - a.y
  const len = dx * dx + dy * dy
  const t = len ? Math.max(0, Math.min(1, ((p.x - a.x) * dx + (p.y - a.y) * dy) / len)) : 0
  return Math.hypot(p.x - a.x - t * dx, p.y - a.y - t * dy)
}

/** The lines within reach of a point, nearest first: what a finger there may mean. */
export function linesAt(lines: Line[], p: Point, reach: number): string[] {
  return lines
    .map((l) => {
      let far = Infinity
      for (let i = 1; i < l.points.length; i++) far = Math.min(far, toSegment(p, l.points[i - 1], l.points[i]))
      return { id: l.id, far }
    })
    .filter((l) => l.far <= reach)
    .sort((a, b) => a.far - b.far)
    .map((l) => l.id)
}

export interface WordAt extends Point {
  id: string
  text: string
  w: number
}

/** The width of a line's word, near enough to keep it clear of others. */
const wordWidth = (text: string) => text.length * 6.4 + 10
const WORD_H = 16

/** Where the words of these lines go: on their line, clear of every named box and of each other, else nowhere. */
export function wordsOn(layout: Layout, lines: { line: Line; text: string }[]): WordAt[] {
  const taken = [...layout.boxes.values()].map((b) =>
    b.dot ? { x: b.x, y: b.y, w: 6, h: 6 } : { x: b.x, y: b.y, w: b.w, h: BOX_H },
  )
  // A plate's name is as much in the way.
  for (const p of layout.plates) {
    const w = p.name.length * 8 + 8
    taken.push({ x: p.corners[0].x + w / 2, y: p.corners[0].y - 12, w, h: 20 })
  }
  const out: WordAt[] = []
  for (const { line, text } of lines) {
    const w = wordWidth(text)
    for (const t of [0.5, 0.4, 0.6, 0.3, 0.7, 0.2, 0.8]) {
      const p = line.points[Math.round(t * (line.points.length - 1))]
      const free =
        p.x - w / 2 > 0 &&
        p.x + w / 2 < layout.width &&
        taken.every((r) => Math.abs(r.x - p.x) >= (r.w + w) / 2 || Math.abs(r.y - p.y) >= (r.h + WORD_H) / 2)
      if (!free) continue
      taken.push({ x: p.x, y: p.y, w, h: WORD_H })
      out.push({ id: line.id, text, w, x: p.x, y: p.y })
      break
    }
  }
  return out
}

/** The named box next to this one in a direction, for the arrow keys; undefined at the edge. */
export function nextBox(layout: Layout, from: string, key: string): string | undefined {
  const at = layout.boxes.get(from)
  const way = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1] }[key]
  if (!at || !way) return undefined
  let best: { id: string; far: number } | undefined
  for (const [id, b] of layout.boxes) {
    if (id === from || b.dot) continue
    const dx = b.x - at.x
    const dy = b.y - at.y
    const along = dx * way[0] + dy * way[1]
    const beside = Math.abs(dx * way[1]) + Math.abs(dy * way[0])
    // Left and right stay in the row.
    if (along < 8 || (way[0] && beside > BOX_H)) continue
    const far = along + beside * (way[0] ? 3 : 0.6)
    if (!best || far < best.far) best = { id, far }
  }
  return best?.id
}
