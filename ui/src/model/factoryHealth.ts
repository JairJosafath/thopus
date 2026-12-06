// The Factory dashboard's words and thresholds (#492, after Figma's 08 Cluster
// and the UX review's R-041): the header's chip from the worst thing the
// health says, a usage's tone, the nodes' usage added up, and the range of a
// series. Pure, so the table test sees every rule.

import type { ComponentHealth, FactoryHealth, NodeHealth } from '../k8s/health'
import type { Tone } from './describe'

/** A node at or over this share of what it can allocate is a warning (R-041). */
export const WARN_SHARE = 0.85
/** A node at or over this share is failing (R-041). */
export const ALERT_SHARE = 0.95

/** A usage's tone: under 85% it is progress (the bar's blue), then waiting, then error; unknown without a figure. */
export function usageTone(share: number | undefined): Tone {
  if (share === undefined) return 'unknown'
  if (share >= ALERT_SHARE) return 'error'
  if (share >= WARN_SHARE) return 'waiting'
  return 'progress'
}

/** Used over allocatable, 1 being full; undefined when either is missing or there is nothing to allocate. */
export function shareOf(used: number | undefined, allocatable: number | undefined): number | undefined {
  return used === undefined || !allocatable ? undefined : used / allocatable
}

/** A share as the dashboard says it, "84%". Not cut at 100: usage can pass what a node allocates. */
export function asPercent(share: number): string {
  return `${Math.round(share * 100)}%`
}

/** "MemoryPressure" as "Memory pressure". */
export function conditionLabel(type: string): string {
  const words = type
    .replace(/([a-z])([A-Z])|([A-Z])([A-Z][a-z])/g, (_, a, b, c, d) => (a ? `${a} ${b}` : `${c} ${d}`))
    .split(' ')
  return words.map((w, i) => (i === 0 || w === w.toUpperCase() ? w : w.toLowerCase())).join(' ')
}

/** "Memory pressure" as "memory pressure"; "PID pressure" keeps its capitals. */
function lowerFirst(label: string): string {
  return /^[A-Z][a-z]/.test(label) ? label[0].toLowerCase() + label.slice(1) : label
}

export interface Headline {
  tone: Tone
  text: string
}

interface Finding {
  tone: 'error' | 'waiting'
  text: string
}

const COMPONENT_FINDING: Partial<Record<ComponentHealth['state'], Finding['tone']>> = {
  down: 'error',
  degraded: 'waiting',
}

/** What is wrong, worst first: nodes not ready, parts down, then pressure, parts degraded and full nodes. */
function findings(health: FactoryHealth): Finding[] {
  const out: Finding[] = []
  for (const node of health.nodes) {
    if (!node.ready) out.push({ tone: 'error', text: `${node.name} not ready` })
  }
  for (const c of health.components) {
    const tone = COMPONENT_FINDING[c.state]
    if (tone) out.push({ tone, text: `${c.name} ${c.state}` })
  }
  for (const node of health.nodes) {
    for (const p of node.pressure) out.push({ tone: 'waiting', text: `${node.name} ${lowerFirst(conditionLabel(p))}` })
    for (const [what, share] of [
      ['CPU', shareOf(node.cpuMilli, node.cpuAllocatableMilli)],
      ['memory', shareOf(node.memoryBytes, node.memoryAllocatableBytes)],
    ] as const) {
      const tone = usageTone(share)
      if (share !== undefined && (tone === 'error' || tone === 'waiting')) {
        out.push({ tone, text: `${node.name} ${what} at ${asPercent(share)}` })
      }
    }
  }
  // Errors first, in the order found; the sort is stable.
  return out.sort((a, b) => (a.tone === b.tone ? 0 : a.tone === 'error' ? -1 : 1))
}

/**
 * The header's chip (R-041): the worst state, not the best. "1 warning ·
 * node-a memory pressure" in the waiting tone, "2 failing · gitea down" in
 * the error tone, else "All parts healthy". A failing one outranks the
 * warnings, and the count is of that tone alone.
 */
export function healthHeadline(health: FactoryHealth | undefined, loaded: boolean): Headline {
  if (!loaded || !health) return { tone: 'unknown', text: 'Checking…' }
  const found = findings(health)
  const errors = found.filter((f) => f.tone === 'error')
  if (errors.length) return { tone: 'error', text: `${errors.length} failing · ${errors[0].text}` }
  if (found.length) {
    return {
      tone: 'waiting',
      text: `${found.length} warning${found.length === 1 ? '' : 's'} · ${found[0].text}`,
    }
  }
  if (health.state === 'down') return { tone: 'error', text: 'Down' }
  if (health.state === 'degraded') return { tone: 'waiting', text: 'Degraded' }
  if (health.state === 'unknown') return { tone: 'unknown', text: 'Not known' }
  return { tone: 'ok', text: 'All parts healthy' }
}

export interface NodesUsage {
  /** Every node with figures, added up, and what those nodes can allocate together. */
  cpuMilli?: number
  cpuAllocatableMilli?: number
  memoryBytes?: number
  memoryAllocatableBytes?: number
  /** The node using most of its own CPU and memory now; undefined on one node, where it is the sum. */
  cpuFullest?: { node: string; share: number }
  memoryFullest?: { node: string; share: number }
}

function fullestNow(
  nodes: NodeHealth[],
  used: (n: NodeHealth) => number | undefined,
  allocatable: (n: NodeHealth) => number,
): { node: string; share: number } | undefined {
  let best: { node: string; share: number } | undefined
  for (const n of nodes) {
    const share = shareOf(used(n), allocatable(n))
    if (share === undefined) continue
    if (!best || share > best.share || (share === best.share && n.name < best.node)) best = { node: n.name, share }
  }
  return best
}

/** The nodes' usage now, as the samples add it up (health.mjs): only nodes with figures count. */
export function nodesUsage(nodes: NodeHealth[]): NodesUsage {
  const sum = (pick: (n: NodeHealth) => number | undefined, alloc: (n: NodeHealth) => number) => {
    const counted = nodes.filter((n) => pick(n) !== undefined && alloc(n) > 0)
    if (!counted.length) return [undefined, undefined] as const
    return [counted.reduce((a, n) => a + (pick(n) ?? 0), 0), counted.reduce((a, n) => a + alloc(n), 0)] as const
  }
  const [cpuMilli, cpuAllocatableMilli] = sum(
    (n) => n.cpuMilli,
    (n) => n.cpuAllocatableMilli,
  )
  const [memoryBytes, memoryAllocatableBytes] = sum(
    (n) => n.memoryBytes,
    (n) => n.memoryAllocatableBytes,
  )
  const many = nodes.length > 1
  return {
    cpuMilli,
    cpuAllocatableMilli,
    memoryBytes,
    memoryAllocatableBytes,
    cpuFullest: many
      ? fullestNow(
          nodes,
          (n) => n.cpuMilli,
          (n) => n.cpuAllocatableMilli,
        )
      : undefined,
    memoryFullest: many
      ? fullestNow(
          nodes,
          (n) => n.memoryBytes,
          (n) => n.memoryAllocatableBytes,
        )
      : undefined,
  }
}

/** The lowest and highest of the values that are there; undefined when none is. */
export function rangeOf(values: (number | undefined)[]): { min: number; max: number } | undefined {
  const there = values.filter((v): v is number => v !== undefined && Number.isFinite(v))
  if (!there.length) return undefined
  return { min: Math.min(...there), max: Math.max(...there) }
}

/** "range 12–58% · last hour", or undefined without values. */
export function rangeText(values: (number | undefined)[], say: (v: number) => string): string | undefined {
  const r = rangeOf(values)
  if (!r) return undefined
  return `range ${say(r.min)}–${say(r.max)} · last hour`
}

/** The last hour, as the charts draw it. */
export const HOUR_MS = 60 * 60_000

/**
 * The path of a series over the last hour on a width × height box: time
 * left to right ending at now, 0 at the bottom and max at the top (a value
 * over max is drawn at max). A point without a value breaks the line, so a
 * gap says nothing was measured; "" when no point has a value.
 */
export function hourPath(
  values: { t: number; v: number | undefined }[],
  now: number,
  width: number,
  height: number,
  max: number,
): string {
  const x = (t: number) => ((t - (now - HOUR_MS)) / HOUR_MS) * width
  const y = (v: number) => height - 2 - (Math.min(Math.max(v, 0), max) / max) * (height - 4)
  let d = ''
  let open = false
  for (const { t, v } of values) {
    if (v === undefined || !Number.isFinite(v)) {
      open = false
      continue
    }
    d += `${open ? 'L' : 'M'}${x(t).toFixed(1)},${y(v).toFixed(1)}`
    open = true
  }
  return d
}

/** A series worth drawing: at least two points with a value. One point or none is the empty state, not a line. */
export function drawable(values: { v: number | undefined }[]): boolean {
  return values.filter((p) => p.v !== undefined && Number.isFinite(p.v)).length >= 2
}
