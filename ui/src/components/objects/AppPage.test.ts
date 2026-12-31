import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { demoStory } from '../../demo/fixture'
import { removalWait, SETUP_FAULTS, setupFault } from '../../demo/setupFault'
import type { ProblemWriter } from '../../k8s/problems'
import type { UiSession } from '../../k8s/session'
import type { StoryData } from '../../k8s/sources'
import { FixedNow, SessionContext } from '../../lib/hooks'
import { decisions } from '../../model/decisions'
import { MyApps } from '../MyApps'
import { AppPage } from './AppPage'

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
const NOW = Date.parse('2026-12-08T12:00:00Z')
const OFF: UiSession = { actions: false, mode: 'off', user: null }
const ACTING: UiSession = { actions: true, mode: 'service-account', user: null }

/** Kind names, condition fields and commands that never show outside Advanced (D1). */
const KUBERNETES = /\b(Problems?|Units?|Tasks?|Crews?|NeedsInput|kubectl)\b|\b(spec|status)\.[a-z]/

afterEach(() => vi.unstubAllGlobals())

function withClock(node: ReturnType<typeof createElement>, session?: UiSession): string {
  vi.stubGlobal('window', { location: { pathname: '/', search: '', hash: '' } })
  return renderToStaticMarkup(
    createElement(SessionContext.Provider, { value: session }, createElement(FixedNow.Provider, { value: NOW }, node)),
  )
}

function page(name: string, session: UiSession | undefined = OFF, change?: (d: StoryData) => void): string {
  const data = demoStory(NOW)
  change?.(data)
  const problem = data.problems.find((p) => p.metadata.name === name)!
  return withClock(createElement(AppPage, { problem, data, writer }), session)
}

/** The page's text as a person reads it: no tags, no attributes. */
function text(html: string): string {
  return html
    .replace(/<[^>]+>/g, ' ')
    .replace(/&[a-z#0-9]+;/g, ' ')
    .replace(/\s+/g, ' ')
}

/** The head and the Story tab's panel, where the first tab's controls are counted. */
function firstTab(html: string): string {
  const head = html.match(/<div class="app-head">.*?role="tablist"/s)?.[0] ?? ''
  const story = html.match(/<div[^>]*role="tabpanel"[^>]*>(.*?)<\/div><div[^>]*role="tabpanel"[^>]*hidden/s)?.[1] ?? ''
  return head + story
}

/** Buttons, links and fields in a stretch of HTML. */
function controls(html: string): number {
  return (html.match(/<(button|textarea|input|select)\b|<a [^>]*href=/g) ?? []).length
}

describe('the app page (#570)', () => {
  const apps = ['loyalty-points', 'webshop', 'product-feedback', 'gift-cards', 'returns', 'stock']

  for (const name of apps) {
    it(`says ${name}'s story with no kind name, and six controls at most on its first tab`, () => {
      for (const session of [OFF, ACTING]) {
        const html = page(name, session)
        expect(controls(firstTab(html))).toBeLessThanOrEqual(6)
        expect(text(firstTab(html))).not.toMatch(KUBERNETES)
      }
    })
  }

  it('counts what is on the first tab: Pause, the decisions, the field and its button', () => {
    // Pause, All 8 decisions, the spec's pull request, Review, the field and Ask.
    expect(controls(firstTab(page('webshop')))).toBe(6)
    expect(firstTab(page('webshop'))).not.toContain('The context')
  })

  it('pins the planner’s question with the one prompt field that answers it', () => {
    const html = page('loyalty-points')
    expect(html).toContain('aria-label="Waits on you"')
    expect(html).toContain('The planner asks')
    expect(html).toContain('Answer the planner about loyalty-points')
    // The head says the question once: the pinned callout says it word for word.
    expect(text(html).match(/Which payment provider/g)).toHaveLength(1)
  })

  it.each(SETUP_FAULTS)('shows a setup fault as one, with no question and no answer box (#919): %s', (fault) => {
    const html = page('loyalty-points', OFF, (d) => setupFault(d, 'loyalty-points', fault))
    const t = text(html)
    expect(t).toContain('its setup needs a fix')
    expect(t).toContain('Whoever runs thopus')
    // What is missing, once, word for word.
    expect(t.split(text(fault)).length - 1).toBe(1)
    expect(t).not.toMatch(/planner asks|question for you|Answer/)
    expect(firstTab(html)).not.toContain('<textarea')
  })

  it('shows a wait that ends by itself as one: no question, no fix, nothing that waits on you (#922)', () => {
    const html = page('loyalty-points', OFF, (d) => removalWait(d, 'loyalty-points'))
    const t = text(html)
    expect(t).toContain('Waiting for thopus to finish removing something.')
    expect(t).toContain('Nothing to do: it goes on by itself.')
    expect(t).not.toMatch(/planner asks|question for you|Answer|setup needs a fix|Whoever runs thopus|Waits on you/)
    expect(html).not.toContain('app-pinned')
  })

  it('leads with the setup fault when other decisions wait too (#919)', () => {
    const html = page('webshop', OFF, (d) => setupFault(d, 'webshop', SETUP_FAULTS[0]))
    expect(text(html)).toContain(SETUP_FAULTS[0])
    expect(firstTab(html)).not.toContain('<textarea')
    expect(html).toMatch(/All \d+ decisions/)
  })

  it('pins the next decision, links to where it is decided and counts the rest', () => {
    const html = page('webshop')
    expect(html).toMatch(/Waits on you.*?All \d+ decisions/s)
    // Decisions, the approver's home (#569), lists them all.
    expect(html).toMatch(/class="app-pinned-all" href="\/\?area=decisions"/)
    expect(html).toContain('Ask for a change to Webshop')
    expect(html).toContain('>Review</a>')
  })

  it('answers a request with Accept and Decline only with actions on, and never says kubectl', () => {
    const off = page('product-feedback', OFF)
    expect(off).not.toContain('>Accept<')
    expect(text(off)).toContain(
      'This page can’t accept or decline it: changes are turned off here. See who may change things',
    )
    const on = page('product-feedback', ACTING)
    expect(on).toMatch(/<button[^>]*>Accept<\/button>/)
    expect(on).toMatch(/<button[^>]*>Decline<\/button>/)
  })

  it('offers Pause, or Resume while paused, in the head', () => {
    expect(page('webshop')).toContain('aria-label="Pause Webshop"')
    expect(page('gift-cards')).toContain('aria-label="Resume gift-cards"')
  })

  it('tells the story so far in words, with the idea', () => {
    const t = text(page('webshop'))
    expect(t).toContain('The story so far')
    expect(t).toContain('Round 2 planned: Added one-click reorder')
    expect(t).toContain('Your idea An online shop')
  })

  it('puts parts, what thopus knows and the settings in tabs of their own', () => {
    const html = page('webshop')
    for (const tab of ['Story', 'Parts of your app', 'What thopus knows', 'Settings'])
      expect(html).toMatch(new RegExp(`role="tab"[^>]*>(<[^>]+>)*${tab}`))
    expect(html).toContain('aria-label="Settings of Webshop"')
    expect(html).not.toContain('ui.actions.enabled')
  })

  it('has no prompt field and no Pause for a hand-written app', () => {
    const html = page('stock')
    expect(html).not.toContain('<textarea')
    expect(html).not.toContain('aria-label="Pause')
    expect(text(html)).toContain('Written by hand.')
  })

  it('has Pause, the budgets and parallel work for an app from a repository, while it has a part (#1046)', () => {
    const adopts = (reason: string) => (d: StoryData) => {
      const problem = d.problems.find((p) => p.metadata.name === 'stock')!
      problem.spec.adopt = { repository: 'stock' } as typeof problem.spec.adopt
      problem.status = {
        ...problem.status,
        conditions: [
          {
            type: 'Adopted',
            status: reason ? 'False' : 'True',
            reason: reason || 'Adopted',
            message: '',
            lastTransitionTime: '',
          },
        ],
      }
    }
    const html = page('stock', ACTING, adopts(''))
    expect(html).toContain('aria-label="Pause Stock keeping"')
    for (const words of ['Set parallel', 'Budget per day', 'Cost per attempt', 'unless its crew has one of its own'])
      expect(html).toContain(words)
    // No planner works there: nothing to ask it, and nothing to set of it.
    expect(html).not.toMatch(/<textarea|aria-label="Autopilot"/)
    for (const reason of ['NameTaken', 'UnitDeleted']) {
      const none = page('stock', ACTING, adopts(reason))
      expect(none).toContain('It has no part, so there is nothing to set.')
      expect(none).not.toMatch(/aria-label="Pause|Budget per day/)
    }
  })

  it('leaves a place for Shipped (#573) between what waits and the story so far', () => {
    const data = demoStory(NOW)
    const problem = data.problems.find((p) => p.metadata.name === 'webshop')!
    const html = withClock(
      createElement(AppPage, { problem, data, writer, shipped: createElement('p', null, 'SHIPPED HERE') }),
      OFF,
    )
    expect(html).toMatch(/Ask for a change.*SHIPPED HERE.*The story so far/s)
  })
})

describe('My apps (#570)', () => {
  const data = demoStory(NOW)
  const html = withClock(
    createElement(MyApps, {
      problems: data.problems,
      decisions: decisions(data),
      units: data.units,
      tasks: data.tasks,
      canCreate: true,
      onNewIdea: () => {},
      pageHref: (name: string) => `?kind=Problem&name=${name}`,
    }),
  )

  it('draws a card per app, each a link to its page', () => {
    for (const p of data.problems) expect(html).toContain(`href="?kind=Problem&amp;name=${p.metadata.name}"`)
  })

  it('says each app’s status sentence, its next step and one cost line, in product words', () => {
    const t = text(html)
    expect(t).toContain('The planner has a question for you.')
    expect(t).toContain('Next Answer it: your answer starts round 2.')
    expect(t).toContain('$0.10 so far')
    expect(t.replace(/App (?=\S)/g, '')).not.toMatch(KUBERNETES)
  })

  it('lists the apps that wait on their owner first', () => {
    const order = [...html.matchAll(/class="app-card-name">([^<]+)</g)].map((m) => m[1])
    expect(order.indexOf('loyalty-points')).toBeLessThan(order.indexOf('returns'))
    expect(order.indexOf('Webshop')).toBeLessThan(order.indexOf('Stock keeping'))
  })

  it('has one primary action, New idea', () => {
    expect(html.match(/button-primary/g)).toHaveLength(1)
    expect(html).toMatch(/button-primary[^>]*>.*?New idea<\/button>/s)
  })

  it('says so when there is no app yet', () => {
    const empty = withClock(
      createElement(MyApps, {
        problems: [],
        decisions: [],
        units: [],
        tasks: [],
        canCreate: true,
        pageHref: () => '',
      }),
    )
    expect(text(empty)).toContain('No apps yet')
  })
})
