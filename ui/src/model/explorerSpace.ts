// Where the explorer (#818) puts things in space, and where their names go on
// the screen. A plate per layer, one under the other; the scopes are columns
// that run down through all of them, so a part of the app stands at the same
// side on every plate. The flat view is the same space seen by another camera.
// Pure: no three.js and no DOM, so explorerSpace.test.ts holds it at six and
// three hundred boxes. The camera and the solids are explorerScene.ts.

import { cell, orderBoxes } from './explorerLayout'
import { compareText } from './order'

export interface SpaceBox {
  id: string
  layer: string
  scope?: string
}
export interface SpaceLink {
  from: string
  to: string
  as: string
  how?: string
}

/** x runs to the right, y up, z to the front. */
export interface Spot {
  x: number
  y: number
  z: number
  plate: number
  row: number
}

export interface Space {
  width: number
  depth: number
  /** From one plate to the next. */
  gap: number
  /** Each plate's height, the first on top. */
  plates: number[]
  /** The scopes' columns, from the left; one without a name when there are none. */
  scopes: { name: string; from: number; to: number }[]
  boxes: Map<string, Spot>
  /** How big the solids are drawn, 1 where there is room. */
  size: number
}

/** Room for a plate: across, deep, and to the next one. */
const WIDE = { width: 19, depth: 7.4, gap: 2.75 }
const NARROW = { width: 8.4, depth: 6.6, gap: 3.5 }
/** The fewest columns on a plate, so that a few boxes don't stand far apart in one line. */
const FEWEST = { wide: 6, narrow: 4 }
/** Up to this many boxes their places are tried out, so that lines run short and clear of other boxes. */
const TRIED = 45

/** The scope each box stands with: its own, else the one most of its links go to. A Unit never says one. */
function scopesOf(boxes: SpaceBox[], links: SpaceLink[]): Map<string, string> {
  const own = new Map(boxes.map((b) => [b.id, b.scope ?? '']))
  const out = new Map(own)
  for (const b of boxes) {
    if (b.scope) continue
    const votes = new Map<string, number>()
    for (const l of links) {
      if (l.from !== b.id && l.to !== b.id) continue
      const s = own.get(l.from === b.id ? l.to : l.from)
      if (s) votes.set(s, (votes.get(s) ?? 0) + 1)
    }
    const [best] = [...votes].sort((p, q) => q[1] - p[1] || compareText(p[0], q[0]))
    if (best) out.set(b.id, best[0])
  }
  return out
}

/** How many columns each scope gets: enough that no plate is deeper than it has to be. */
function columnsOf(counts: number[][], slots: number): number[] {
  const most = counts.map((c) => Math.max(1, ...c))
  let rows = 1
  while (most.reduce((sum, n) => sum + Math.ceil(n / rows), 0) > slots) rows++
  const cols = most.map((n) => Math.ceil(n / rows))
  // What is left goes where it is fullest.
  for (let left = slots - cols.reduce((a, b) => a + b, 0); left > 0; left--) {
    let to = 0
    cols.forEach((c, i) => {
      if (most[i] / c > most[to] / cols[to]) to = i
    })
    cols[to]++
  }
  return cols
}

/** Seen as the camera at rest sees it: what a line and a name come near of. */
function seen(p: Spot): [number, number] {
  return [p.x * 0.92 - p.z * 0.39, -p.y * 0.94 + (p.x * 0.39 + p.z * 0.92) * 0.35]
}

function crosses(a: [number, number], b: [number, number], c: [number, number]): boolean {
  const [dx, dy] = [b[0] - a[0], b[1] - a[1]]
  const len = dx * dx + dy * dy
  const t = len ? ((c[0] - a[0]) * dx + (c[1] - a[1]) * dy) / len : 0
  if (t <= 0.05 || t >= 0.95) return false
  return Math.abs(a[0] + t * dx - c[0]) < 0.7 && Math.abs(a[1] + t * dy - c[1]) < 0.35
}

/** Swaps boxes of the same plate and scope until lines run short and miss other boxes. The same every time. */
function settle(places: Map<string, Spot>, groups: string[][], links: SpaceLink[]) {
  const swappable = groups.filter((g) => g.length > 1)
  if (!swappable.length) return
  let seed = 11
  const random = () => (seed = (seed * 16807) % 2147483647) / 2147483647
  const lines = links.filter((l) => l.from !== l.to && places.has(l.from) && places.has(l.to))
  const cost = () => {
    const at = new Map([...places].map(([id, p]) => [id, seen(p)]))
    let sum = 0
    for (const l of lines) {
      const [a, b] = [at.get(l.from)!, at.get(l.to)!]
      sum += Math.hypot(a[0] - b[0], (a[1] - b[1]) * 0.3)
      for (const [id, c] of at) if (id !== l.from && id !== l.to && crosses(a, b, c)) sum += 2
    }
    return sum
  }
  let now = cost()
  for (let i = 0, heat = 6; i < 1200; i++, heat *= 0.996) {
    const group = swappable[Math.floor(random() * swappable.length)]
    const a = group[Math.floor(random() * group.length)]
    const b = group[Math.floor(random() * group.length)]
    if (a === b) continue
    const swap = () => {
      const was = places.get(a)!
      places.set(a, places.get(b)!)
      places.set(b, was)
    }
    swap()
    const next = cost()
    if (next < now || random() < Math.exp((now - next) / heat)) now = next
    else swap()
  }
}

export function spaceOf(layers: { id: string }[], boxes: SpaceBox[], links: SpaceLink[], narrow: boolean): Space {
  const { width, depth, gap } = narrow ? NARROW : WIDE
  // A link that is only proposed moves nothing: one sees what it adds.
  const read = links.filter((l) => l.how !== 'added')
  const scoped = scopesOf(boxes, read)
  const names = [...new Set(scoped.values())].sort(compareText)
  if (!names.length) names.push('')
  const order = orderBoxes(
    layers,
    boxes.map((b) => ({ ...b, name: b.id, scope: scoped.get(b.id) })),
    read.map((l) => ({ ...l, id: `${l.from}/${l.as}/${l.to}` })),
  )
  const groups = order.map((ids) => names.map((s) => ids.filter((id) => scoped.get(id) === s)))
  const fullest = Math.max(1, ...order.map((o) => o.length))
  const slots = Math.max(
    narrow ? FEWEST.narrow : FEWEST.wide,
    names.length,
    Math.ceil(Math.sqrt((fullest * width) / depth)),
  )
  const cols = columnsOf(
    names.map((_, s) => groups.map((g) => g[s].length)),
    slots,
  )
  const starts = cols.map((_, i) => cols.slice(0, i).reduce((a, b) => a + b, 0))
  const x = (slot: number) => (slot / slots - 0.5) * width
  const plates = layers.map((_, i) => ((layers.length - 1) / 2 - i) * gap)

  const places = new Map<string, Spot>()
  let deepest = 1
  groups.forEach((byScope, plate) =>
    byScope.forEach((ids, s) => {
      const cells = ids.map((_, i) => cell(i, ids.length, cols[s]))
      const rows = Math.max(1, ...cells.map((c) => c.row + 1))
      deepest = Math.max(deepest, rows)
      cells.forEach(({ col, row }, i) => {
        // A little out of line, so that a box doesn't hide the one behind it.
        const aside = rows > 1 ? (row % 2 ? 0.13 : -0.07) : 0
        const forward = rows === 1 && ids.length > 1 ? (i % 2 ? 0.13 : -0.13) * depth : 0
        places.set(ids[i], {
          x: x(starts[s] + col + 0.5 + aside),
          y: plates[plate],
          z: ((row + 0.5) / rows - 0.5) * depth * 0.86 + forward,
          plate,
          row,
        })
      })
    }),
  )
  if (boxes.length <= TRIED) settle(places, groups.flat(), read)
  const room = Math.min(width / slots, (depth * 0.86) / deepest)
  return {
    width,
    depth,
    gap,
    plates,
    scopes: names.map((name, i) => ({ name, from: x(starts[i]), to: x(starts[i] + cols[i]) })),
    boxes: places,
    size: Math.max(0.45, Math.min(1, room / 1.15)),
  }
}

/** The box the arrow keys go to: left and right along a plate, up and down to the nearest of the next row. */
export function nextInSpace(space: Space, from: string, key: string, plate?: number): string | undefined {
  const at = space.boxes.get(from)
  if (!at) return undefined
  const all = [...space.boxes].filter(([, p]) => plate === undefined || p.plate === plate)
  if (key === 'ArrowLeft' || key === 'ArrowRight') {
    const row = all.filter(([, p]) => p.plate === at.plate).sort(([, p], [, q]) => p.row - q.row || p.x - q.x)
    return row[row.findIndex(([id]) => id === from) + (key === 'ArrowRight' ? 1 : -1)]?.[0]
  }
  if (key !== 'ArrowUp' && key !== 'ArrowDown') return undefined
  const line = (p: Spot) => p.plate * 1000 + p.row
  const way = key === 'ArrowDown' ? 1 : -1
  const beyond = all.filter(([, p]) => (line(p) - line(at)) * way > 0)
  const next = way * Math.min(...beyond.map(([, p]) => line(p) * way))
  return beyond
    .filter(([, p]) => line(p) === next)
    .sort(([, p], [, q]) => Math.abs(p.x - at.x) - Math.abs(q.x - at.x))[0]?.[0]
}

/* What a line means, by its colour. Its word says it too. */

export type Meaning = 'aim' | 'act' | 'read' | 'change' | 'tie'

const MEANINGS: Record<string, Meaning> = {
  influences: 'aim',
  wants: 'aim',
  serves: 'aim',
  does: 'act',
  'agrees to': 'act',
  'acts for': 'act',
  tells: 'act',
  'leads to': 'act',
  'performed by': 'act',
  reads: 'read',
  'must not see': 'read',
  changes: 'change',
}

export const MEANS: Record<Meaning, string> = {
  aim: 'why it matters',
  act: 'who does what',
  read: 'reads',
  change: 'changes',
  tie: 'belongs together',
}

export const meaningOf = (as: string): Meaning => MEANINGS[as] ?? 'tie'

/* Names on the screen, placed like those on a map: the most important first, none over another. */

export interface Tag {
  /** Whose name it is; its own solid may be under it. */
  id: string
  w: number
  h: number
  /** Where its middle may be, best first. */
  spots: [number, number][]
  /** Lower goes first. */
  rank: number
  /** Shown even where it covers a solid: what is picked or has the focus. */
  must?: boolean
  /** Where it was: it stays there while it can, so names don't jump as the camera moves. */
  held?: number
}

export interface Solid {
  id: string
  x: number
  y: number
  r: number
  /** A name may lie over it, but rather goes to another spot near by. */
  soft?: boolean
}

/** How many spots further a name goes to keep clear of something soft. */
const SOFT = 5

/** How far a name is above or below its thing, when that is so far that it needs a line to it. */
export function lineTo(own: Solid, [x, y]: [number, number], w: number, h: number): number | undefined {
  const gap = Math.abs(own.y - y) - own.r - h / 2
  return gap > 14 && Math.abs(own.x - x) < w / 2 ? gap : undefined
}

/** From the edge of a name to that of a solid. */
const gapTo = (s: Solid, [x, y]: [number, number], w: number, h: number) =>
  Math.hypot(Math.max(0, Math.abs(s.x - x) - w / 2), Math.max(0, Math.abs(s.y - y) - h / 2)) - s.r

/** The ranks that a second try tells apart. */
const RANKS = 6

/** Up to so many names, those that got no spot are tried again before the others. */
const FEW_TAGS = 120

/** The spot each tag gets, by its place in tags; -1 is none. */
export function placeTags(tags: Tag[], size: { w: number; h: number }, solids: Solid[]): number[] {
  const hard = solids.filter((s) => !s.soft)
  const own = new Map(hard.map((s) => [s.id, s]))
  // What of a spot's cost doesn't depend on the other names.
  const costs = tags.map(({ id, w, h, spots }) =>
    spots.map((spot, n) => {
      const [x, y] = spot
      if (x - w / 2 < 2 || x + w / 2 > size.w - 2 || y - h / 2 < 2 || y + h / 2 > size.h - 2) return Infinity
      const under = solids.filter(
        (s) => s.id !== id && Math.abs(s.x - x) < w / 2 + s.r && Math.abs(s.y - y) < h / 2 + s.r,
      )
      if (under.some((s) => !s.soft)) return Infinity
      // Nearer to another thing, it would read as the name of that one.
      const mine = own.get(id)
      if (mine && lineTo(mine, spot, w, h) === undefined) {
        const far = gapTo(mine, spot, w, h)
        if (hard.some((s) => s !== mine && gapTo(s, spot, w, h) < far)) return Infinity
      }
      return n + (under.length ? SOFT : 0)
    }),
  )
  const attempt = (order: number[]) => {
    const out = tags.map(() => -1)
    const put: { x: number; y: number; w: number; h: number }[] = []
    for (const i of order) {
      const { w, h, spots, must, held } = tags[i]
      const free = ([x, y]: [number, number]) =>
        put.every((p) => Math.abs(p.x - x) >= (p.w + w) / 2 + 3 || Math.abs(p.y - y) >= (p.h + h) / 2 + 2)
      const now = costs[i].map((c, n) => (c < Infinity && free(spots[n]) ? c : Infinity))
      const least = Math.min(...now)
      let at = least < Infinity ? now.indexOf(least) : -1
      if (at >= 0 && held !== undefined && now[held] < least + SOFT) at = held
      if (at < 0 && must)
        at = spots.findIndex(
          ([x, y]) =>
            x - w / 2 >= 2 && x + w / 2 <= size.w - 2 && y - h / 2 >= 2 && y + h / 2 <= size.h - 2 && free([x, y]),
        )
      if (at < 0) continue
      out[i] = at
      put.push({ x: spots[at][0], y: spots[at][1], w, h })
    }
    return out
  }
  // Any missing name of a lower rank is worse than all those of a higher one.
  const missed = (out: number[]) =>
    out.reduce(
      (sum, at, i) => (at < 0 ? sum + (tags.length + 1) ** (RANKS - Math.min(RANKS, Math.max(0, tags[i].rank))) : sum),
      0,
    )
  const first = new Set<number>()
  const sorted = () =>
    tags
      .map((_, i) => i)
      .sort((a, b) => tags[a].rank - tags[b].rank || Number(first.has(b)) - Number(first.has(a)) || a - b)
  let last = attempt(sorted())
  let best = last
  for (let again = 0; again < 12 && missed(last) && tags.length <= FEW_TAGS; again++) {
    last.forEach((at, i) => at < 0 && first.add(i))
    last = attempt(sorted())
    if (missed(last) < missed(best)) best = last
  }
  return best
}
