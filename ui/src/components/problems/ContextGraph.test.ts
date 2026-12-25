import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import type { Problem, ProblemContextItem } from '../../k8s/types'
import { ContextGraph } from './ContextGraph'

const reserve: ProblemContextItem = {
  kind: 'Step',
  name: 'reserve',
  core: 'action',
  standing: 'assumed',
  scope: 'checkout',
  links: [{ to: 'stock', as: 'changes', effect: 'free > reserved' }],
  gaps: [{ key: 'trigger', text: 'Nothing starts this' }],
}

function render(status: Problem['status'], selected?: string): string {
  const problem: Problem = { metadata: { name: 'webshop', namespace: 'shop' }, spec: { idea: 'A shop.' }, status }
  return renderToStaticMarkup(
    createElement(ContextGraph, { problem, units: [], selected, onSelect: () => {}, unitHref: () => undefined }),
  )
}

describe('the context of an app', () => {
  it('says what a typed file is, what it doesn’t say yet and what is wrong in a file (#807)', () => {
    const status = {
      contextFiles: 2,
      contextGaps: 1,
      context: [reserve, { kind: 'Unreadable', name: 'stock', wrong: 'no front matter' }],
    }
    const page = render(status, 'file:reserve')
    for (const text of [
      '1 thing isn’t said yet',
      '1 file has a mistake',
      'Typed: action, assumed, in checkout.',
      'Not said yet',
      'Nothing starts this',
      'free &gt; reserved',
    ]) {
      expect(page).toContain(text)
    }
    expect(page).not.toContain('What is wrong')
    expect(render(status, 'file:stock')).toContain('no front matter')
  })

  it('says none of it for free notes', () => {
    const page = render({ contextFiles: 1, context: [{ kind: 'Concept', name: 'cart' }] }, 'file:cart')
    for (const text of ['Typed', 'said yet', 'Not said yet', 'mistake', 'What is wrong']) {
      expect(page).not.toContain(text)
    }
  })
})
