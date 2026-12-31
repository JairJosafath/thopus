import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { afterAll, describe, expect, it, vi } from 'vitest'
import { demoStory } from '../../demo/fixture'
import { REMOVAL_WAIT, removalWait, SETUP_FAULTS, setupFault } from '../../demo/setupFault'
import type { ProblemWriter } from '../../k8s/problems'
import type { UiSession } from '../../k8s/session'
import type { Problem } from '../../k8s/types'
import { FixedNow, SessionContext, UrlContext } from '../../lib/hooks'
import { ProblemPage } from './ProblemPage'
import { resetPrefsForTest, setPrefsForTest } from '../../lib/prefs'

// These specs read the pages as Advanced mode shows them: kinds, conditions and kubectl
// lines (#572, D1). test/words.e2e.mjs walks every page with it off.
// Set before the describes below render, as some do while they are collected.
setPrefsForTest({ advanced: 'on' })
afterAll(() => resetPrefsForTest())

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
const NOW = Date.parse('2026-10-07T12:00:00Z')
const webshop = demoStory(NOW).problems.find((b) => b.metadata.name === 'webshop')!

const ACTING: UiSession = { actions: true, mode: 'service-account', user: null }
const OFF: UiSession = { actions: false, mode: 'off', user: null }
const SIGNED_OUT: UiSession = { actions: true, mode: 'oidc', user: null, login: '/ui/login', logout: '/ui/logout' }

// The page's links read the address; the sign-in link comes back to it.
vi.stubGlobal('window', { location: { pathname: '/', search: '?kind=Problem&name=webshop' } })

function render(session: UiSession | undefined, problem: Problem = webshop): string {
  return renderToStaticMarkup(
    createElement(
      SessionContext.Provider,
      { value: session },
      createElement(FixedNow.Provider, { value: NOW }, createElement(ProblemPage, { problem, agents: [], writer })),
    ),
  )
}

/** The buttons of the page by their accessible name. */
function buttons(html: string): string[] {
  return [...html.matchAll(/<button[^>]*aria-label="([^"]+)"/g)].map((m) => m[1])
}

describe('the Problem page with actions on', () => {
  const html = render(ACTING)

  it('answers the Needs you issue with retry, close or wait, the recommended one marked', () => {
    expect(buttons(html)).toEqual(
      expect.arrayContaining(['Retry storefront #3', 'Close storefront #3', 'Wait storefront #3, as it would']),
    )
  })

  it('takes or skips each reviewer suggestion', () => {
    expect(buttons(html)).toEqual(
      expect.arrayContaining([
        'Take orders-api #17',
        'Skip orders-api #17',
        'Take storefront #4',
        'Skip storefront #4',
      ]),
    )
  })

  it('offers each autopilot mode, the Problem’s own pressed, parallel and releases', () => {
    expect(html).toContain('aria-label="Settings of problem webshop"')
    expect(html).toMatch(/aria-pressed="true"[^>]*>Ask</)
    expect(html).not.toMatch(/aria-pressed="false"[^>]*disabled=""[^>]*>Off</)
    expect(html).toContain('Set parallel')
    expect(html).toContain('Set budget') // #755
    expect(html).toContain('Remove budget')
    expect(html).toContain('Publish its releases')
    expect(html).not.toContain('ui.actions.enabled')
  })

  it('says an item is answered while its prompt waits for the next round', () => {
    const answered = render(ACTING, {
      ...webshop,
      spec: {
        ...webshop.spec,
        prompts: [
          ...webshop.spec.prompts!,
          'Skip suggestion #4 in storefront: Escape the product names on the list page.',
        ],
      },
    })
    expect(answered).toContain('Answered: Skip, for the next round')
    expect(buttons(answered)).not.toContain('Take storefront #4')
    expect(buttons(answered)).toContain('Take orders-api #17')
  })
})

describe('the Problem page with actions off', () => {
  const html = render(OFF)

  it('still answers in a prompt, a write the UI always makes', () => {
    expect(buttons(html)).toContain('Retry storefront #3')
  })

  it('shows the settings and says where to change them', () => {
    expect(html).toContain('ui.actions.enabled')
    expect(html).not.toContain('Set parallel')
    expect(html).not.toContain('Set budget')
    expect(html).toContain('<strong>$20</strong>; today $13.73 of $20.00')
    expect(html).not.toContain('Publish its releases')
    expect(html).toMatch(/aria-pressed="false"[^>]*disabled=""[^>]*>Off</)
  })
})

describe('the Problem page in OIDC mode, signed out', () => {
  const html = render(SIGNED_OUT)

  it('says to sign in instead of offering an answer or a setting', () => {
    expect(buttons(html).filter((b) => /^(Retry|Close|Wait|Take|Skip) /.test(b))).toEqual([])
    expect(html).toContain('to answer here.')
    expect(html).toContain('to change these settings.')
    expect(html).toContain('href="/ui/login?return=')
    expect(html).not.toContain('Set parallel')
  })
})

// #489: the page after Figma's frame 10, the Problem page.
describe('the Problem page’s layout', () => {
  const story = demoStory(NOW).problems
  const of = (name: string) =>
    render(
      ACTING,
      story.find((b) => b.metadata.name === name)!,
    )

  it('says a setup fault with no question and no prompt field (#919)', () => {
    const data = demoStory(NOW)
    setupFault(data, 'loyalty-points', SETUP_FAULTS[0])
    const html = render(
      ACTING,
      data.problems.find((b) => b.metadata.name === 'loyalty-points')!,
    )
    expect(html).toContain('aria-label="Its setup needs a fix"')
    expect(html).toContain('Needs a setup fix')
    expect(html).toContain('Whoever runs thopus')
    expect(html).not.toMatch(/planner asks|Answer the planner|Needs your input/)
    expect(html).not.toContain('Answer problem loyalty-points')
    expect(html).not.toContain('add one to steer')
    expect(html).not.toContain('aria-label="Steer it"')
  })

  it('says a wait that ends by itself in a note, not under Needs you (#922)', () => {
    const data = demoStory(NOW)
    removalWait(data, 'loyalty-points')
    const html = render(
      ACTING,
      data.problems.find((b) => b.metadata.name === 'loyalty-points')!,
    )
    expect(html).toContain(REMOVAL_WAIT)
    expect(html).toContain('Nothing to do.')
    expect(html).not.toMatch(/Needs a setup fix|Whoever runs thopus|planner asks|Needs your input|problem-needs-you/)
  })

  it('asks the planner’s question in a callout, answered with a Primary Answer that waits for text', () => {
    const html = of('loyalty-points')
    expect(html).toContain('aria-label="The planner asks"')
    expect(html).toContain('Which payment provider pays out redeemed points')
    expect(html).toMatch(/<label class="visually-hidden" for="[^"]+">Answer problem loyalty-points<\/label>/)
    expect(html).toMatch(
      /<button type="submit" class="button button-primary button-small"[^>]*disabled=""[^>]*>.*Answer<\/button>/,
    )
    expect(html).toContain('Starts round 2')
    // Nothing else waits, so no second prompt field to steer it.
    expect(html).not.toContain('aria-label="Steer it"')
  })

  it('steers with a Secondary Add while nothing is asked', () => {
    const html = of('webshop')
    expect(html).toContain('aria-label="Steer it"')
    expect(html).toMatch(/<button type="submit" class="button button-secondary button-small"[^>]*>.*Add<\/button>/)
  })

  it('names the Activity tab Rounds and lists the rounds as timeline events, newest first', () => {
    const html = of('webshop')
    expect(html).toMatch(/role="tab"[^>]*>Rounds</)
    const rounds = [...html.matchAll(/class="event-title">Round (\d+)/g)].map((m) => m[1])
    expect(rounds).toEqual(['3', '2', '1'])
    expect(html).toContain('class="event event-agent"')
  })

  it('says its round, cost and autopilot under its name, and offers one Pause menu while it runs', () => {
    const html = of('webshop')
    expect(html).toContain('<p class="object-meta">round 3 · $0.50 · autopilot asks</p>')
    expect(html).toMatch(/aria-haspopup="menu"[^>]*aria-label="Pause problem webshop"/)
    expect(html).not.toContain('problem-banner')
  })

  it('shows a paused Problem’s banner with Resume, and no Pause menu', () => {
    const html = of('gift-cards')
    expect(html).toMatch(/class="problem-banner problem-paused" role="status"/)
    expect(html).toContain('aria-label="Resume problem gift-cards"')
    expect(html).not.toContain('aria-haspopup="menu"')
    expect(html).toContain('· paused</p>')
    // It starts no round while paused, so its prompt waits for the resume.
    expect(html).toContain('Round 2 takes it once you resume the problem')
  })

  it('lists what it made with each Unit’s phase, its prompts with the next round marked, its repository and cost', () => {
    const html = of('webshop')
    expect(html).toContain('aria-label="What it made"')
    expect(html).toMatch(/class="problem-made-kind">Unit<\/span><a class="problem-made-name mono"/)
    expect(html).toContain('next round')
    expect(html).toContain('aria-label="Repository &amp; cost"')
  })
})

// The Problem page replaces the Story (docs/plans/done/ontology.md, "The UI"; #505).
describe('the Problem page’s units and context (#505)', () => {
  const data = demoStory(NOW)
  function page(url: Partial<import('../../lib/hooks').UrlState> = {}): string {
    return renderToStaticMarkup(
      createElement(
        UrlContext.Provider,
        { value: [{ demo: true, ...url }, () => undefined] },
        createElement(
          FixedNow.Provider,
          { value: NOW },
          createElement(ProblemPage, {
            problem: webshop,
            agents: [],
            units: data.units,
            sessions: data.sessions,
            writer,
          }),
        ),
      ),
    )
  }

  it('has a Units tab and a Context tab, each with its count', () => {
    const html = page()
    expect(html).toMatch(/role="tab"[^>]*>.*?Units.*?<\/button>/)
    expect(html).toMatch(/role="tab"[^>]*>.*?Context.*?9.*?<\/button>/)
  })

  it('groups its units by repository, each with its folder and what it uses', () => {
    const html = page({ otab: 'units' })
    expect(html).toContain('aria-labelledby="repo-webshop"')
    expect(html).toMatch(/data-unit="orders-api".*?orders-api\/.*?Uses.*?inventory-api.*?another app’s/s)
    expect(html).toMatch(/data-unit="payments-worker".*?ships inside its releases/s)
    expect(html).toContain('Open in Git')
  })

  it('draws its context as a graph: a node per file of any kind and per unit it names', () => {
    const html = page({ otab: 'context' })
    expect(html).toContain('aria-label="What thopus knows about webshop, as a graph"')
    for (const node of [
      'Actor customer',
      'Concept cart',
      'Regulation gdpr',
      'Part orders-api',
      'Lesson cart-api-first',
    ])
      expect(html).toContain(`title="${node}"`)
    // A kind the planner wrote as one word reads as words (#572).
    expect(html).toMatch(/data-node="file:warehouse"[^>]*>.*?External system.*?warehouse/s)
    expect(html).toContain('What thopus knows, as a list')
    // Nothing selected: no panel beside it.
    expect(html).not.toContain('Clear the selection')
  })

  it('lists the selected node’s links beside the graph, a unit’s with its page', () => {
    const unit = page({ otab: 'context', node: 'unit:storefront' })
    expect(unit).toMatch(/aria-pressed="true"[^>]*title="Part storefront"/)
    expect(unit).toContain('Named by')
    expect(unit).toContain('Open its page')
    const file = page({ otab: 'context', node: 'file:cart' })
    expect(file).toContain('context/cart.md')
    expect(file).toMatch(/Links to.*?reserves.*?stock/s)
    expect(file).toMatch(/Linked from.*?refills.*?past-order/s)
  })

  it('says a hand-written Problem has no context', () => {
    const html = renderToStaticMarkup(
      createElement(ProblemPage, {
        problem: { ...webshop, spec: { layout: 'monorepo' }, status: {} },
        agents: [],
        units: [],
        writer,
      }),
    )
    expect(html).toContain('A hand-written app has no planner, so thopus knows nothing of it.')
    expect(html).toContain('No parts yet: they are written by hand.')
  })
})
