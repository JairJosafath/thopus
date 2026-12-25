// A Problem's open context as a graph (docs/plans/done/ontology.md, "The UI"):
// its context files, whose kinds are open words thopus knows nothing about,
// and the Units they name or link to. Laid out in columns, the Units first,
// then a block per kind, the kind with the most files first, kinds with few
// files sharing a column one under another; each block is ordered to sit near
// what it links to. Pure functions, no React.

import type { Problem, ProblemContextItem } from '../k8s/types'
import { compareText } from './order'

/** A node: a context file, or a Unit of the Problem. */
export interface GraphNode {
  /** `unit:<name>` or `file:<name>`: a file may not take a Unit's name, but the ids never meet anyway. */
  id: string
  name: string
  /** The file's kind; "Unit" for a Unit. */
  kind: string
  unit: boolean
  /** A file as the status has it: what a typed one says it is, and what is missing or wrong. */
  item?: ProblemContextItem
  /** Which of the kind tones it takes, by its kind's column: an index into the six, for a file; unset for a Unit. */
  tone?: number
  x: number
  y: number
}

/** An edge: a file's link to another file or a Unit, or a Unit a file names without a link to it. */
export interface GraphEdge {
  id: string
  from: string
  to: string
  /** The link's `as`, or "about"; empty for a Unit the file names. */
  label: string
  /** What a typed link says besides: what it changes, and when it holds. */
  note?: string
  /** A link the file writes, or a Unit it names in `units`. */
  type: 'link' | 'names'
}

/** A kind's block in a column: its head's place, the kind, and how many files it has (0 where it wraps on). */
export interface GraphColumn {
  kind: string
  x: number
  y: number
  count: number
  unit: boolean
}

export interface ContextGraph {
  nodes: GraphNode[]
  edges: GraphEdge[]
  columns: GraphColumn[]
  width: number
  height: number
  /** The files the status lists, and how many the context holds in all. */
  shown: number
  total: number
  /** How many things nobody has said yet, and how many listed files are wrong. */
  gaps: number
  wrong: number
}

/** The tones a kind takes, in order: each a pair of semantic tokens that reads in both themes. */
export const KIND_TONES = 6

export const NODE_W = 176
export const NODE_H = 44
const ROW_GAP = 14
const COL_GAP = 112
const HEAD_H = 32
const PAD = 16
/** The space between two kinds' blocks in one column. */
const BLOCK_GAP = 12
/** A column holds at most this many nodes: a kind with more wraps into another column. */
const MAX_ROWS = 8

const unitId = (name: string) => `unit:${name}`
const fileId = (name: string) => `file:${name}`

/** The graph of a Problem's context, laid out; empty when the status lists none. */
export function contextGraph(problem: Problem, units: string[] = []): ContextGraph {
  const items: ProblemContextItem[] = problem.status?.context ?? []
  const files = new Set(items.map((i) => i.name))
  const knownUnits = new Set(units)
  // A name that is neither a file nor a Unit of the Problem: the operator refuses
  // such a link, but a Unit deleted since the round may leave one. Kept as a Unit node.
  const isUnit = (name: string) => knownUnits.has(name) || !files.has(name)

  const edges: GraphEdge[] = []
  const unitNames = new Set<string>()
  for (const item of items) {
    const linked = new Set<string>()
    for (const [i, l] of (item.links ?? []).entries()) {
      const unit = isUnit(l.to)
      if (unit) unitNames.add(l.to)
      linked.add(l.to)
      edges.push({
        id: `${item.name}#${i}`,
        from: fileId(item.name),
        to: unit ? unitId(l.to) : fileId(l.to),
        label: l.as ?? '',
        note: [l.effect, l.when && `when ${l.when}`].filter(Boolean).join(', ') || undefined,
        type: 'link',
      })
    }
    // What is about a link is drawn to the file the link starts from.
    for (const name of new Set((item.about ?? []).map((a) => a.split('/')[0]))) {
      const unit = isUnit(name)
      if (unit) unitNames.add(name)
      linked.add(name)
      edges.push({
        id: `${item.name}~${name}`,
        from: fileId(item.name),
        to: unit ? unitId(name) : fileId(name),
        label: 'about',
        type: 'link',
      })
    }
    for (const u of item.units ?? []) {
      unitNames.add(u)
      if (linked.has(u)) continue
      linked.add(u)
      edges.push({ id: `${item.name}@${u}`, from: fileId(item.name), to: unitId(u), label: '', type: 'names' })
    }
  }

  // Columns: the Units, then each kind by how many files it has, then by name.
  const byKind = new Map<string, string[]>()
  for (const item of items) byKind.set(item.kind, [...(byKind.get(item.kind) ?? []), item.name])
  const kinds = [...byKind.entries()].sort((a, b) => b[1].length - a[1].length || compareText(a[0], b[0]))
  const groups: { kind: string; unit: boolean; ids: string[] }[] = []
  if (unitNames.size) groups.push({ kind: 'Unit', unit: true, ids: [...unitNames].sort(compareText).map(unitId) })
  for (const [kind, names] of kinds) groups.push({ kind, unit: false, ids: names.sort(compareText).map(fileId) })

  // Each column after the first sits its nodes near the nodes they share an
  // edge with in the columns before it (their mean row), then by name.
  const neighbours = new Map<string, string[]>()
  for (const e of edges) {
    neighbours.set(e.from, [...(neighbours.get(e.from) ?? []), e.to])
    neighbours.set(e.to, [...(neighbours.get(e.to) ?? []), e.from])
  }
  // A kind's block, its head and its nodes, goes under the block before it while
  // the column holds no more nodes than fit, else it starts the next column: as
  // many as the Units' column, or a third of the files, at least 4 and at most
  // MAX_ROWS. The Units always have a column of their own.
  const fit = Math.min(MAX_ROWS, Math.max(4, unitNames.size, Math.ceil(items.length / 3)))
  const row = new Map<string, number>()
  const columns: GraphColumn[] = []
  const nodes: GraphNode[] = []
  const byId = new Map(items.map((i) => [fileId(i.name), i]))
  // Each kind takes the next tone, in the columns' order: neighbours never share one, up to six kinds.
  const tones = new Map(kinds.map(([kind], i) => [kind, i % KIND_TONES]))
  let col = -1
  let used = MAX_ROWS
  let unitsColumn = false
  let y = 0
  let bottom = 0
  const nextColumn = () => {
    col++
    used = 0
    y = PAD
  }
  for (const g of groups) {
    const mean = (id: string) => {
      const placed = (neighbours.get(id) ?? []).filter((n) => row.has(n)).map((n) => row.get(n)!)
      return placed.length ? placed.reduce((a, b) => a + b, 0) / placed.length : Number.POSITIVE_INFINITY
    }
    const ordered = g.unit ? g.ids : [...g.ids].sort((a, b) => mean(a) - mean(b) || compareText(a, b))
    for (let start = 0; start < ordered.length; start += MAX_ROWS) {
      const chunk = ordered.slice(start, start + MAX_ROWS)
      if (g.unit || unitsColumn || used + chunk.length > fit) nextColumn()
      else y += BLOCK_GAP
      unitsColumn = g.unit
      const x = PAD + col * (NODE_W + COL_GAP)
      columns.push({ kind: g.kind, x, y, count: start === 0 ? ordered.length : 0, unit: g.unit })
      y += HEAD_H
      chunk.forEach((id) => {
        // Rows count across the whole height, so a node sits near what it links to in the columns before.
        row.set(id, y / (NODE_H + ROW_GAP))
        const name = id.slice(id.indexOf(':') + 1)
        const item = byId.get(id)
        const kind = g.unit ? 'Unit' : (item?.kind ?? g.kind)
        nodes.push({ id, name, kind, unit: g.unit, item, tone: g.unit ? undefined : tones.get(kind), x, y })
        y += NODE_H + ROW_GAP
      })
      used += chunk.length
      bottom = Math.max(bottom, y - ROW_GAP)
    }
  }
  const cols = col + 1
  const ids = new Set(nodes.map((n) => n.id))
  return {
    nodes,
    // A link to a file the status doesn't list has no node to end at.
    edges: edges.filter((e) => ids.has(e.from) && ids.has(e.to)),
    columns,
    width: cols ? PAD * 2 + cols * NODE_W + (cols - 1) * COL_GAP : 0,
    height: cols ? bottom + PAD : 0,
    shown: items.length,
    total: Math.max(problem.status?.contextFiles ?? 0, items.length),
    gaps: problem.status?.contextGaps ?? 0,
    wrong: items.filter((i) => i.wrong).length,
  }
}

/**
 * An edge's path between two nodes: from the side of one facing the other,
 * as a curve; between two nodes of one column, a bow out to its right.
 */
export function edgePath(from: GraphNode, to: GraphNode): { d: string; mid: { x: number; y: number } } {
  const fy = from.y + NODE_H / 2
  const ty = to.y + NODE_H / 2
  if (from.x === to.x) {
    const x = from.x + NODE_W
    const bow = 40 + Math.abs(ty - fy) / 4
    return {
      d: `M ${x} ${fy} C ${x + bow} ${fy}, ${x + bow} ${ty}, ${x} ${ty}`,
      mid: { x: x + bow * 0.75, y: (fy + ty) / 2 },
    }
  }
  const forward = to.x > from.x
  const fx = forward ? from.x + NODE_W : from.x
  const tx = forward ? to.x : to.x + NODE_W
  const bend = Math.max(32, Math.abs(tx - fx) / 2)
  const c1 = forward ? fx + bend : fx - bend
  const c2 = forward ? tx - bend : tx + bend
  return { d: `M ${fx} ${fy} C ${c1} ${fy}, ${c2} ${ty}, ${tx} ${ty}`, mid: { x: (fx + tx) / 2, y: (fy + ty) / 2 } }
}

/** What a node links to and what links to it, for the panel beside the graph. */
export function nodeLinks(
  graph: ContextGraph,
  id: string,
): { out: { node: GraphNode; edge: GraphEdge }[]; in: { node: GraphNode; edge: GraphEdge }[] } {
  const byId = new Map(graph.nodes.map((n) => [n.id, n]))
  return {
    out: graph.edges.filter((e) => e.from === id).map((edge) => ({ edge, node: byId.get(edge.to)! })),
    in: graph.edges.filter((e) => e.to === id).map((edge) => ({ edge, node: byId.get(edge.from)! })),
  }
}
