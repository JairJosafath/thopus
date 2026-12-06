import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { demoStory } from '../demo/fixture'
import { problemGroups } from '../model/units'
import { ProblemList } from './ProblemList'

const NOW = Date.parse('2026-06-01T12:00:00Z')

function render() {
  const groups = problemGroups(demoStory(NOW))
  return renderToStaticMarkup(
    createElement(ProblemList, { groups, pageHref: (kind: string, name: string) => `/${kind}/${name}` }),
  )
}

/** The list's text, without its markup. */
const text = (html: string) => html.replace(/<[^>]+>/g, ' ').replace(/\s+/g, ' ')

describe('the Problems and their Units (#499)', () => {
  it('lists each Problem, linked to its page, with its Units, each linked to its page', () => {
    const html = render()
    expect(html).toContain('href="/Problem/webshop"')
    expect(html).toContain('href="/Problem/stock"')
    expect(html).toContain('href="/Unit/orders-api"')
    expect(html).toContain('href="/Unit/inventory-api"')
    const t = text(html)
    // Each Unit: its display name, name, type and phase.
    expect(t).toMatch(/Orders API orders-api service Ready/)
    expect(t).toMatch(/Catalog API catalog-api service Pending/)
    expect(t).toMatch(/Storefront storefront static site Failed/)
    expect(t).toMatch(/Order Worker order-worker worker Scaffolding/)
  })

  it('shows what a Unit uses and its Connectors as plain text, and one added after the scaffold', () => {
    const t = text(render())
    expect(t).toContain('Uses orders-api, catalog-api')
    expect(t).toContain('Uses orders-api (bundled)')
    expect(t).toMatch(/Connectors postgres, redis Added after scaffolding, not applied/)
    expect(t).toMatch(/Connectors postgres Applied at scaffold/)
  })

  it('says a hand-written Problem is one, and when a Problem has no Units yet', () => {
    const t = text(render())
    expect(t).toMatch(/Stock keeping stock Hand-written/)
    expect(t).toContain('No units yet: its planner makes them.')
  })
})
