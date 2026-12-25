import { describe, expect, it } from 'vitest'
import type { Problem } from '../k8s/types'
import { contextGraph, edgePath, nodeLinks, NODE_W } from './contextGraph'

const problem = (status?: Problem['status']): Problem => ({
  metadata: { name: 'webshop', namespace: 'shop' },
  spec: { idea: 'A shop.' },
  status,
})

const webshop = problem({
  contextFiles: 4,
  context: [
    {
      kind: 'Concept',
      name: 'cart',
      links: [
        { to: 'stock', as: 'reserves' },
        { to: 'orders-api', as: 'built-by' },
      ],
      units: ['orders-api', 'storefront'],
    },
    { kind: 'Concept', name: 'stock', links: [{ to: 'warehouse', as: 'kept-in' }] },
    { kind: 'Flibbertigibbet', name: 'warehouse' },
    { kind: 'Decision', name: 'reorder', units: ['storefront'] },
  ],
})

describe('contextGraph', () => {
  it('draws a node per file of any kind and per Unit they name, the Units first (#505)', () => {
    const g = contextGraph(webshop, ['orders-api', 'storefront', 'catalog-api'])
    expect(g.columns.filter((c) => c.count).map((c) => [c.kind, c.count])).toEqual([
      ['Unit', 2],
      ['Concept', 2],
      ['Decision', 1],
      ['Flibbertigibbet', 1],
    ])
    // Only the Units the context names: catalog-api has no node.
    expect(g.nodes.filter((n) => n.unit).map((n) => n.name)).toEqual(['orders-api', 'storefront'])
    expect(g.nodes.find((n) => n.name === 'warehouse')!.kind).toBe('Flibbertigibbet')
    // The kinds share one column, one block under another; the Units have their own.
    const x = (kind: string) => g.columns.find((c) => c.kind === kind)!.x
    expect(new Set([x('Concept'), x('Decision'), x('Flibbertigibbet')]).size).toBe(1)
    expect(x('Unit')).toBeLessThan(x('Concept'))
    const ys = g.columns.filter((c) => !c.unit).map((c) => c.y)
    expect(ys).toEqual([...ys].sort((a, b) => a - b))
    expect(g.shown).toBe(4)
    expect(g.total).toBe(4)
    expect(g.width).toBeGreaterThan(0)
    expect(g.height).toBeGreaterThan(0)
  })

  it('makes a link an edge with its word, and a Unit named without a link a dashed one', () => {
    const g = contextGraph(webshop, ['orders-api', 'storefront'])
    expect(g.edges.map((e) => [e.from, e.to, e.label, e.type])).toEqual([
      ['file:cart', 'file:stock', 'reserves', 'link'],
      ['file:cart', 'unit:orders-api', 'built-by', 'link'],
      ['file:cart', 'unit:storefront', '', 'names'],
      ['file:stock', 'file:warehouse', 'kept-in', 'link'],
      ['file:reorder', 'unit:storefront', '', 'names'],
    ])
    const links = nodeLinks(g, 'unit:storefront')
    expect(links.in.map((l) => l.node.name)).toEqual(['cart', 'reorder'])
    expect(links.out).toEqual([])
  })

  it('draws what a typed file says: its links with what they change and when, and what a rule is about (#807)', () => {
    const g = contextGraph(
      problem({
        contextFiles: 3,
        contextGaps: 4,
        context: [
          {
            kind: 'Rule',
            name: 'hold',
            core: 'rule',
            about: ['reserve/changes/stock', 'reserve', 'orders-api'],
            gaps: [{ key: 'example', text: 'Rule without an example' }],
          },
          {
            kind: 'Step',
            name: 'reserve',
            core: 'action',
            links: [{ to: 'stock', as: 'changes', effect: 'free > reserved', when: 'it is in stock' }],
          },
          { kind: 'Unreadable', name: 'stock', wrong: 'no front matter' },
        ],
      }),
      ['orders-api'],
    )
    expect(g.edges.map((e) => [e.from, e.to, e.label, e.note])).toEqual([
      ['file:hold', 'file:reserve', 'about', undefined],
      ['file:hold', 'unit:orders-api', 'about', undefined],
      ['file:reserve', 'file:stock', 'changes', 'free > reserved, when it is in stock'],
    ])
    expect(g.nodes.find((n) => n.name === 'hold')!.item!.gaps).toHaveLength(1)
    expect(g.nodes.find((n) => n.unit)!.item).toBeUndefined()
    expect([g.gaps, g.wrong]).toEqual([4, 1])
  })

  it('says how many files there are past those the status lists, and drops the edges to them', () => {
    const g = contextGraph(
      problem({ contextFiles: 140, context: [{ kind: 'Concept', name: 'cart', links: [{ to: 'later', as: 'x' }] }] }),
      [],
    )
    expect([g.shown, g.total]).toEqual([1, 140])
    // "later" is no file listed and no Unit: kept as a node, so its edge has an end.
    expect(g.edges).toHaveLength(1)
  })

  it('wraps a long column into another of the same kind', () => {
    const context = Array.from({ length: 11 }, (_, i) => ({ kind: 'Concept', name: `c${i}` }))
    const g = contextGraph(problem({ context }), [])
    expect(g.columns.map((c) => [c.kind, c.count])).toEqual([
      ['Concept', 11],
      ['Concept', 0],
    ])
    expect(new Set(g.nodes.map((n) => n.x)).size).toBe(2)
  })

  it('is empty without context', () => {
    const g = contextGraph(problem(), [])
    expect([g.nodes.length, g.edges.length, g.width, g.height]).toEqual([0, 0, 0, 0])
  })

  it('gives each kind its own tone, in the order of its column', () => {
    const g = contextGraph(webshop, ['orders-api', 'storefront'])
    const tone = (kind: string) => g.nodes.find((n) => n.kind === kind)!.tone
    expect([tone('Concept'), tone('Decision'), tone('Flibbertigibbet')]).toEqual([0, 1, 2])
    expect(g.nodes.find((n) => n.unit)!.tone).toBeUndefined()
  })
})

describe('edgePath', () => {
  const node = (x: number, y: number) => ({ id: 'n', name: 'n', kind: 'K', unit: false, x, y })
  it('leaves from the side facing the other node, and bows out between two of one column', () => {
    expect(edgePath(node(0, 0), node(300, 0)).d).toMatch(new RegExp(`^M ${NODE_W} `))
    expect(edgePath(node(300, 0), node(0, 0)).d).toMatch(/^M 300 /)
    const same = edgePath(node(0, 0), node(0, 100))
    expect(same.mid.x).toBeGreaterThan(NODE_W)
  })
})
