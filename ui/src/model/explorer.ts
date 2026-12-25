// What the explorer (#818) asks of the ontology engine and gets back. The
// engine is Go, beside the UI server (POST ui/explorer, explorer.mjs): it says
// what the boxes and links are, what a picked one breaks and rests on, and what
// a change would do. This file holds the shapes (internal/explorer) and the
// names the page's address gives them; it works nothing out about the context.

import { errorFromResponse } from '../k8s/watch'
import type { Problem, ProblemContextItem, ProblemContextSighting, Unit } from '../k8s/types'

export interface ExplorerGap {
  key: string
  text: string
  /** The one key that closes it when it is filled in; unset when no one key does. */
  fill?: string
}

/** What the proposals do to a box, link or pin. */
export type How = 'added' | 'removed' | 'changed'

export interface ExplorerBox {
  id: string
  name: string
  layer: string
  /** The planner's own word for it. */
  kind: string
  scope?: string
  standing?: string
  gaps?: ExplorerGap[]
  wrong?: string
  how?: How
}

export interface ExplorerLink {
  id: string
  from: string
  to: string
  as: string
  word: string
  /** The link as a sentence. */
  say: string
  when?: string
  standing?: string
  /** What tells it from another between the same two. */
  tell?: Record<string, string>
  how?: How
  /** What was seen of it; unset when no check can see it work. */
  proof?: ExplorerProof
}

/** Whether a link was seen working, when it last was, and since when it fails (#819). */
export interface ExplorerProof {
  is: 'never seen' | 'seen' | 'fails now'
  worked?: ProblemContextSighting
  fails?: ProblemContextSighting
}

/** The mark of each, which tells them apart without a colour. */
export const PROOF_MARK: Record<ExplorerProof['is'], string> = { 'never seen': '○', seen: '●', 'fails now': '!' }

/** What each means, in the words of the page. */
export const PROOF_MEANS: Record<ExplorerProof['is'], string> = {
  'never seen': 'planned, and not seen working yet',
  seen: 'seen working',
  'fails now': 'worked before, and fails now',
}

/** What the drawing writes on a link: how it was seen, and its word. */
export function wordOn(link: ExplorerLink): string {
  return link.proof ? `${PROOF_MARK[link.proof.is]} ${link.word}` : link.word
}

/** The most links that fail now which the drawing names at rest: more would hide what it draws. */
const FAILS_AT_REST = 6

/** The links that worked before and fail now, when they are few enough to name at rest. */
export function failsAtRest(links: ExplorerLink[]): Set<string> {
  const fails = links.filter((l) => l.proof?.is === 'fails now').map((l) => l.id)
  return new Set(fails.length <= FAILS_AT_REST ? fails : [])
}

export interface ExplorerPin {
  id: string
  name: string
  kind: string
  about?: string[]
  standing?: string
  gaps?: ExplorerGap[]
  wrong?: string
  how?: How
}

export interface ExplorerWord {
  from: string
  to: string
  as: string
  needs?: { key: string; oneOf?: string[] }[]
}

export interface ExplorerStep {
  id: string
  via?: string
  far: number
  /** It won't break, and has to be looked at again. */
  again?: boolean
  when?: string[]
}

export interface ExplorerPick {
  id: string
  means?: string[]
  breaks: ExplorerStep[]
  rests: ExplorerStep[]
  breaksBeyond?: number
  restsBeyond?: number
}

export interface ExplorerPlan {
  /** The proposals as spec.contextChanges takes them. */
  text: string
  says: string[]
  broken?: string[]
  reaches?: string[]
  opens?: string[]
  closes?: string[]
}

/** One proposal, as plan/changes.yaml has it. */
export interface ExplorerChange {
  verb: 'set' | 'link' | 'unlink' | 'remove' | 'rename'
  on: string
  to?: string
  as?: string
  key?: string
  value?: string
  more?: Record<string, string>
  why?: string
}

export interface ExplorerAnswer {
  layers: { id: string; name: string }[]
  boxes: ExplorerBox[]
  links: ExplorerLink[]
  pins: ExplorerPin[]
  words: ExplorerWord[]
  /** What was seen and is in no plan. */
  unplanned?: ProblemContextSighting[]
  pick?: ExplorerPick
  plan?: ExplorerPlan
}

export interface ExplorerRequest {
  items: ProblemContextItem[]
  units: { name: string; uses: string[] }[]
  seen: ProblemContextSighting[]
  seenTotal: number
  pick?: string
  changes?: ExplorerChange[]
}

/** Whether a Problem's context has what the explorer draws: a file that says what it is. */
export function hasTyped(problem: Problem): boolean {
  return (problem.status?.context ?? []).some((c) => c.core)
}

/** The question about a Problem and its own Units, before anything is picked. */
export function explorerRequest(problem: Problem, units: Unit[]): ExplorerRequest {
  return {
    items: problem.status?.context ?? [],
    units: units.map((u) => ({ name: u.metadata.name, uses: (u.spec.uses ?? []).map((use) => use.unit) })),
    seen: problem.status?.contextSeen ?? [],
    seenTotal: problem.status?.contextSeenTotal ?? 0,
  }
}

/** The engine's answer; rejects with the server's message when there is none. */
export async function askExplorer(
  request: ExplorerRequest,
  signal?: AbortSignal,
  fetchImpl: typeof fetch = fetch.bind(globalThis),
): Promise<ExplorerAnswer> {
  const res = await fetchImpl('ui/explorer', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
    body: JSON.stringify(request),
    signal,
  })
  if (!res.ok) throw await errorFromResponse(res)
  const answer = (await res.json()) as ExplorerAnswer
  // Go writes an empty list it never filled as null.
  return {
    ...answer,
    boxes: answer.boxes ?? [],
    links: answer.links ?? [],
    pins: answer.pins ?? [],
    words: answer.words ?? [],
    pick: answer.pick && {
      ...answer.pick,
      breaks: answer.pick.breaks ?? [],
      rests: answer.pick.rests ?? [],
    },
  }
}

// The address says node=unit:<name>, file:<name> or link:<from/word/to>, as the
// plain graph's does (contextGraph.ts), so a link to one opens in either.

/** The engine's id of the node the address names. */
export function pickOf(node: string | undefined): string | undefined {
  return node?.replace(/^(unit|file|link):/, '')
}

/** The address's name of something picked. */
export function nodeOf(answer: ExplorerAnswer, id: string | undefined): string | undefined {
  if (id === undefined) return undefined
  if (answer.links.some((l) => l.id === id)) return `link:${id}`
  return answer.boxes.some((b) => b.id === id && b.layer === 'unit') ? `unit:${id}` : `file:${id}`
}

/** What to light and keep named: the picked, what it is linked to or what the trace reached, and the links between. */
export interface Lit {
  boxes: Set<string>
  links: Set<string>
}

export type Trace = 'links' | 'breaks' | 'rests'

/** What a pick lights; undefined when nothing the drawing has is picked. */
export function lit(answer: ExplorerAnswer, id: string | undefined, trace: Trace): Lit | undefined {
  if (id === undefined) return undefined
  const boxes = new Set<string>()
  const links = new Set<string>()
  const byId = new Map(answer.links.map((l) => [l.id, l]))
  const addLink = (l: ExplorerLink) => {
    links.add(l.id)
    boxes.add(l.from)
    boxes.add(l.to)
  }
  const link = byId.get(id)
  const pin = answer.pins.find((p) => p.id === id)
  if (link) addLink(link)
  else if (pin) {
    for (const about of pin.about ?? []) {
      const on = byId.get(about)
      if (on) addLink(on)
      else boxes.add(about)
    }
  } else if (answer.boxes.some((b) => b.id === id)) boxes.add(id)
  else return undefined
  if (trace === 'links') {
    if (!link && !pin) for (const l of answer.links) if (l.from === id || l.to === id) addLink(l)
  } else if (answer.pick?.id === id) {
    for (const step of answer.pick[trace]) {
      const via = step.via ? byId.get(step.via) : undefined
      if (via) addLink(via)
      if (answer.boxes.some((b) => b.id === step.id)) boxes.add(step.id)
    }
  }
  return { boxes, links }
}

/**
 * What to look at: links that worked and fail now, what was built and nobody
 * planned, then the boxes and pins with a gap or a mistake, in the order drawn.
 */
export function openGaps(answer: ExplorerAnswer): { id: string; name: string; text: string; wrong: boolean }[] {
  const names = new Map(answer.boxes.map((b) => [b.id, b.name]))
  return [
    ...answer.links
      .filter((l) => l.proof?.is === 'fails now')
      .map((l) => ({ id: l.id, name: l.say, text: PROOF_MEANS['fails now'], wrong: true })),
    ...(answer.unplanned ?? []).map((s) => {
      const id = s.near?.[0] ?? ''
      return { id, name: names.get(id) ?? id, text: `Seen, and in no plan: ${s.say ?? s.id}`, wrong: false }
    }),
    ...[...answer.boxes, ...answer.pins].flatMap((b) => [
      ...(b.wrong ? [{ id: b.id, name: b.name, text: b.wrong, wrong: true }] : []),
      ...(b.gaps ?? []).map((g) => ({ id: b.id, name: b.name, text: g.text, wrong: false })),
    ]),
  ]
}

/** What a box is marked with: a mistake, or something that nobody has said yet, about it or in a question on it. */
export function markOf(box: ExplorerBox, pins: ExplorerPin[]): 'gap' | 'wrong' | undefined {
  if (box.wrong) return 'wrong'
  if (box.gaps?.length || pins.some((p) => p.gaps?.length && p.about?.includes(box.id))) return 'gap'
  return undefined
}

/** What a box's looks say, in words. */
export function boxTitle(b: ExplorerBox, layer: string, asked = false): string {
  return [
    b.name,
    layer,
    b.standing === 'assumed' ? 'assumed' : b.standing === 'checked' ? 'checked' : '',
    b.gaps?.length ? `${b.gaps.length} not said yet` : asked ? 'something about it is open' : '',
    b.wrong ? 'has a mistake' : '',
    b.how ? `${b.how} by your changes` : '',
  ]
    .filter(Boolean)
    .join(', ')
}

/** How many steps from the pick each box and link of the trace is; undefined when nothing is followed. */
export function stepsOf(
  answer: ExplorerAnswer,
  pick: string | undefined,
  trace: Trace,
): Map<string, number> | undefined {
  if (trace === 'links' || !pick || answer.pick?.id !== pick) return undefined
  const steps = new Map([[pick, 0]])
  for (const s of answer.pick[trace]) {
    if (!steps.has(s.id)) steps.set(s.id, s.far)
    if (s.via && !steps.has(s.via)) steps.set(s.via, s.far)
  }
  return steps
}
