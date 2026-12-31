// The idea owner's Shipped and the app page's Live now (#573), rendered from the demo.

import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { demoStory } from '../demo/fixture'
import type { ProblemWriter } from '../k8s/problems'
import type { StoryData } from '../k8s/sources'
import { FixedNow } from '../lib/hooks'
import { AppPage } from './objects/AppPage'
import { LiveNow, Shipped } from './Shipped'

const NOW = Date.parse('2026-12-08T12:00:00Z')
const KUBERNETES =
  /\b(Problems?|Units?|Tasks?|Crews?|DeployTargets?|NeedsInput|WaitingForApproval|kubectl)\b|\b(spec|status)\.[a-z]/

const writer: ProblemWriter = {
  create: async () => {},
  adopt: async () => undefined,
  addPrompt: async () => {},
  setPaused: async () => {},
  setPauseRuns: async () => {},
  setSettings: async () => {},
  answerSourceRequest: async () => {},
  answerTemplate: async () => undefined,
  setApproval: async () => undefined,
  setPlanner: async () => undefined,
  setTaskBudget: async () => undefined,
  setCadence: async () => undefined,
  addContextChange: async () => {},
}

afterEach(() => vi.unstubAllGlobals())

function render(node: ReturnType<typeof createElement>): string {
  vi.stubGlobal('window', { location: { pathname: '/', search: '', hash: '' } })
  return renderToStaticMarkup(createElement(FixedNow.Provider, { value: NOW }, node))
}

function text(html: string): string {
  return html
    .replace(/<[^>]+>/g, ' ')
    .replace(/&[a-z#0-9]+;/g, ' ')
    .replace(/\s+/g, ' ')
}

function shipped(change?: (d: StoryData) => void): string {
  const d = demoStory(NOW)
  change?.(d)
  return render(
    createElement(Shipped, {
      problems: d.problems,
      units: d.units,
      crews: d.crews,
      tasks: d.tasks,
      deployTargets: d.deployTargets,
      pageHref: (name: string) => `/?ns=webshop&kind=Problem&name=${name}`,
    }),
  )
}

describe('a version somebody keeps in place (#994)', () => {
  it('is said on Shipped and on the app, so nobody forgets that newer ones wait', () => {
    const d = demoStory(NOW)
    const unit = d.units.find((u) => u.metadata.name === 'orders-api')!
    unit.spec.deploy = [{ target: 'staging', version: 'v0.2.0' }, { target: 'prod' }]
    expect(text(shipped((s) => void (s.units = d.units)))).toContain('Kept on v0.2.0: newer versions wait')
    const problem = d.problems.find((p) => p.metadata.name === unit.spec.problemRef.name)!
    expect(text(render(createElement(LiveNow, { ...d, problem })))).toContain(
      'On staging it is kept on v0.2.0: newer versions wait.',
    )
  })
})

describe('Shipped (#573)', () => {
  const html = shipped()
  const t = text(html)

  it('lists what of each app is live, newest first, in words', () => {
    expect(t).toContain('Shipped')
    expect(t).toMatch(/Orders API v0\.2\.0 .*Orders API v0\.1\.0/)
    expect(t).toMatch(/staging Reports trouble since 40 min ago/)
    expect(t).toContain('prod Production Healthy')
    expect(t).toContain('v0.2.0 waits for a person’s approval to ship here')
  })

  it('opens where each version answers, and the bug filed for its trouble', () => {
    expect(html).toContain('href="https://github.com/webshop-co/orders-staging/releases/tag/v0.2.0"')
    expect(t).toContain('See the release on staging')
    expect(html).toMatch(/A bug was filed: <a href="[^"]*\/orders-api\/issues\/19"[^>]*>#19<\/a>/)
  })

  it('says what changed: the request filed in it, in its asker’s words', () => {
    expect(t).toMatch(/Asked for Let me order again what I bought last time · kim-shop/)
    // v0.1.0 keeps no changes here: its release page has them.
    expect(t).toContain('Which changes it holds isn’t kept here; its release page lists it')
    expect(html).toContain('href="https://github.com/webshop-co/orders-api/releases/tag/v0.1.0"')
  })

  it('asks for a change on the app’s page, its prompt field', () => {
    expect(html).toMatch(
      /<a class="shipped-ask" href="\/\?ns=webshop&amp;kind=Problem&amp;name=webshop">Ask for a change/,
    )
  })

  it('has no primary action, and names the apps not live yet', () => {
    expect(html).not.toContain('btn-primary')
    expect(t).toMatch(/Not live yet: .*loyalty-points/)
  })

  it('says no kind name, condition reason or field', () => {
    expect(t).not.toMatch(KUBERNETES)
  })

  it('says so when nothing is live', () => {
    const none = text(
      shipped((d) => {
        for (const u of d.units) for (const s of u.status?.deploys ?? []) s.version = undefined
      }),
    )
    expect(none).toContain('Nothing is live yet')
    expect(none).not.toContain('Not live yet:')
  })
})

describe('Live now on the app page (#573)', () => {
  const d = demoStory(NOW)
  const webshop = d.problems.find((p) => p.metadata.name === 'webshop')!
  const live = (problem = webshop) =>
    createElement(LiveNow, {
      problem,
      units: d.units,
      crews: d.crews,
      tasks: d.tasks,
      deployTargets: d.deployTargets,
    })

  it('tells what is live in sentences, between what waits and the story so far, with no control', () => {
    const html = render(createElement(AppPage, { problem: webshop, data: d, writer, shipped: live() }))
    const section = html.match(/<section[^>]*aria-label="Live now".*?<\/section>/s)![0]
    expect(text(section)).toContain('Orders API v0.2.0 runs on staging, where it reports trouble.')
    expect(text(section)).toContain('Orders API v0.1.0 runs on prod (production). On prod, v0.2.0 waits')
    expect(section).not.toMatch(/<(a|button|input|textarea|select)\b/)
    expect(html).toMatch(/Ask for a change.*Live now.*The story so far/s)
    expect(text(section)).not.toMatch(KUBERNETES)
  })

  it('says an app with parts goes nowhere yet, with the way to choose; one without parts shows nothing (#994)', () => {
    const nowhere = { ...d, units: d.units.map((u) => ({ ...u, spec: { ...u.spec, deploy: undefined }, status: {} })) }
    const html = render(createElement(LiveNow, { ...nowhere, problem: webshop }))
    expect(text(html)).toContain('Nothing: it goes nowhere yet. Choose where it goes')
    expect(html).toMatch(/href="[^"]*otab=settings/)
    const other = d.problems.find((p) => p.metadata.name === 'loyalty-points')!
    expect(render(live(other))).toBe('')
  })
})
