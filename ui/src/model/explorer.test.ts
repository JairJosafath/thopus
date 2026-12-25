import { describe, expect, it, vi } from 'vitest'
import { contextChangePatch } from '../k8s/problems'
import type { Problem, Unit } from '../k8s/types'
import { GIFT_CARDS } from '../demo/explorerFixture'
import {
  askExplorer,
  explorerRequest,
  failsAtRest,
  hasTyped,
  lit,
  nodeOf,
  openGaps,
  pickOf,
  wordOn,
  type ExplorerAnswer,
} from './explorer'

const problem = (context: unknown) => ({ metadata: { name: 'x' }, spec: {}, status: { context } }) as unknown as Problem

const answer = {
  layers: [],
  boxes: [
    { id: 'a', name: 'A', layer: 'goal', kind: 'Goal', gaps: [{ key: 'measure', text: 'No measure' }] },
    { id: 'b', name: 'B', layer: 'action', kind: 'Step', wrong: 'A mistake' },
    { id: 'c', name: 'C', layer: 'unit', kind: '' },
  ],
  links: [
    { id: 'b/serves/a', from: 'b', to: 'a', as: 'serves', word: 'serves', say: 'B serves A' },
    { id: 'b/performed by/c', from: 'b', to: 'c', as: 'performed by', word: 'is performed by', say: '' },
  ],
  pins: [{ id: 'r', name: 'R', kind: 'rule', about: ['b/serves/a'] }],
  words: [],
  pick: {
    id: 'a',
    breaks: [],
    rests: [
      { id: 'b', via: 'b/serves/a', far: 1 },
      { id: 'c', via: 'b/performed by/c', far: 2 },
    ],
  },
} as ExplorerAnswer

const lights = (id: string | undefined, trace: 'links' | 'breaks' | 'rests') => {
  const l = lit(answer, id, trace)
  return l && [[...l.boxes].join(' '), l.links.size]
}

describe('the explorer’s questions (#818)', () => {
  it('is for a context that says what its files are', () => {
    expect(hasTyped(problem(undefined))).toBe(false)
    expect(hasTyped(problem([{ kind: 'Note', name: 'n' }]))).toBe(false)
    expect(hasTyped(problem(GIFT_CARDS.items))).toBe(true)
  })

  it('asks with the context as the page has it, and the parts with what they use', async () => {
    const unit = {
      metadata: { name: 'web' },
      spec: { type: 'web', uses: [{ unit: 'api', bundles: true }] },
    } as unknown as Unit
    const request = explorerRequest(problem(GIFT_CARDS.items), [unit])
    expect(request).toEqual({
      items: GIFT_CARDS.items,
      units: [{ name: 'web', uses: ['api'] }],
      seen: [],
      seenTotal: 0,
    })
    const fetched = vi.fn(async () => Response.json({ layers: [], boxes: null, links: null, pins: null, words: null }))
    const got = await askExplorer(request, undefined, fetched as unknown as typeof fetch)
    expect(got.boxes).toEqual([])
    expect(fetched).toHaveBeenCalledWith('ui/explorer', expect.objectContaining({ body: JSON.stringify(request) }))
    const refused = async () => Response.json({ message: 'no engine' }, { status: 503 })
    await expect(askExplorer(request, undefined, refused as unknown as typeof fetch)).rejects.toThrow('no engine')
  })

  it('names in the address what is picked, as the plain graph does', () => {
    expect(nodeOf(answer, 'a')).toBe('file:a')
    expect(nodeOf(answer, 'c')).toBe('unit:c')
    expect(nodeOf(answer, 'r')).toBe('file:r')
    expect(nodeOf(answer, 'b/serves/a')).toBe('link:b/serves/a')
    for (const id of ['a', 'c', 'b/serves/a']) expect(pickOf(nodeOf(answer, id))).toBe(id)
    expect(nodeOf(answer, undefined)).toBeUndefined()
  })

  it('lights the picked and what goes with it', () => {
    expect(lights('b', 'links')).toEqual(['b a c', 2])
    expect(lights('b/serves/a', 'links')).toEqual(['b a', 1])
    expect(lights('r', 'links')).toEqual(['b a', 1])
    expect(lights('a', 'rests')).toEqual(['a b c', 2])
    expect(lights('a', 'breaks')).toEqual(['a', 0])
    // Not there, such as after a change: nothing is lit, and nothing breaks.
    expect(lights('gone', 'links')).toBeUndefined()
    expect(lights(undefined, 'links')).toBeUndefined()
  })

  it('tells how a link was seen by a shape, and lists first what fails now and what nobody planned (#819)', () => {
    const [serves, performed] = answer.links
    const with_ = (is: 'never seen' | 'seen' | 'fails now') => ({ ...serves, proof: { is } })
    expect([serves, with_('never seen'), with_('seen'), with_('fails now')].map(wordOn)).toEqual([
      'serves',
      '○ serves',
      '● serves',
      '! serves',
    ])
    const post = { seen: 'unplanned', where: 'ci/c', at: '', id: 'c-7', say: 'A post stamp', near: ['c'] }
    const gaps = openGaps({ ...answer, links: [with_('fails now'), performed], unplanned: [post] })
    expect(gaps.slice(0, 2).map((g) => [g.id, g.name, g.text, g.wrong])).toEqual([
      ['b/serves/a', 'B serves A', 'worked before, and fails now', true],
      ['c', 'C', 'Seen, and in no plan: A post stamp', false],
    ])
    expect([...failsAtRest([with_('seen'), with_('fails now')])]).toEqual(['b/serves/a'])
    // More than a few would hide the drawing: then only the list and a pick say so.
    expect(failsAtRest(Array.from({ length: 7 }, (_, i) => ({ ...with_('fails now'), id: `${i}` }))).size).toBe(0)
  })

  it('lists what is missing and what is wrong', () => {
    expect(openGaps(answer).map((g) => [g.id, g.text, g.wrong])).toEqual([
      ['a', 'No measure', false],
      ['b', 'A mistake', true],
    ])
  })

  it('sends a proposal as one appended context change', () => {
    const change = { id: 'ui-1', read: 'a'.repeat(40), text: '- remove: a\n  why: b\n' }
    expect(contextChangePatch(change)).toEqual([{ op: 'add', path: '/spec/contextChanges/-', value: change }])
  })
})
