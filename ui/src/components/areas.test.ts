// @vitest-environment happy-dom

// The areas' layouts (docs/plans/done/ui-shell.md, step 2): the operator's
// homes (#571: Health's sentence, stuck list and folded charts, Agents &
// models' tabs, Cost & performance), the Loop's stage rail that selects a
// stage, and Needs you's filter chips and folding groups. Each remembers what
// it should, where it should: the tab or stage in the address, a fold in this
// browser.

import { act, createElement, type ReactNode } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { demoFactory, demoHealth } from '../demo/factoryFixture'
import { demoStory } from '../demo/fixture'
import type { UnitWriter } from '../k8s/units'
import type { FactoryHealth, HealthSample } from '../k8s/health'
import type { Connection } from '../k8s/sources'
import { FixedNow, UrlContext, type SetUrl, type UrlState } from '../lib/hooks'
import { resetPrefsForTest, STORED_KEYS } from '../lib/prefs'
import { needs } from '../model/needs'
import { AgentsArea, CostArea, HealthArea } from './Operator'
import { LoopArea } from './Loop'
import { NeedsArea } from './Needs'
import { OverviewArea } from './Overview'
import { projectNeeds } from '../model/overview'

declare global {
  var IS_REACT_ACT_ENVIRONMENT: boolean
}
globalThis.IS_REACT_ACT_ENVIRONMENT = true

const NOW = Date.parse('2026-06-01T12:00:00Z')
const live: Connection = { phase: 'live', loaded: true, troubles: [] }

let root: Root | undefined
let host: HTMLElement | undefined

beforeEach(() => {
  localStorage.clear()
  resetPrefsForTest()
})

afterEach(async () => {
  await act(async () => root?.unmount())
  root = undefined
  host?.remove()
})

/** Renders `node` with the clock stopped and the address `url`, whose setter is returned. */
async function render(node: ReactNode, url: Partial<UrlState> = {}) {
  const setUrl = vi.fn<SetUrl>()
  host = document.createElement('div')
  document.body.append(host)
  root = createRoot(host)
  const state: UrlState = { demo: true, ...url }
  await act(async () =>
    root!.render(
      createElement(
        FixedNow.Provider,
        { value: NOW },
        createElement(UrlContext.Provider, { value: [state, setUrl] }, node),
      ),
    ),
  )
  return { host, setUrl }
}

const byText = <T extends HTMLElement>(selector: string, text: string | RegExp) =>
  [...document.querySelectorAll<T>(selector)].find((e) =>
    typeof text === 'string' ? e.textContent === text : text.test(e.textContent ?? ''),
  )!

const tabNames = () =>
  [...document.querySelectorAll('[role="tab"]')].map((t) =>
    t.getAttribute('aria-selected') === 'true' ? `[${t.textContent}]` : t.textContent,
  )

describe('Agents & models (#571)', () => {
  const agents = () =>
    createElement(AgentsArea, {
      data: demoFactory(NOW),
      connection: live,
      onSelectTask: () => {},
      pageHref: () => undefined,
      advanced: false,
    })

  it('says how many agents run which models, then its four tabs, the agents first', async () => {
    const { host } = await render(agents())
    expect(host.querySelector('h1')?.textContent).toBe('Agents & models')
    expect(host.querySelector('.op-sentence')?.textContent).toMatch(/^\d+ agents? in \d+ crews? runs? \d+ models?; /)
    expect(tabNames().map((t) => t?.replace(/\d+/, ''))).toEqual(['[Agents]', 'Crews', 'Work in progress', 'Releases'])
    expect(host.querySelector('.op-agents tbody tr')).not.toBeNull()
    // No slots card and no Needs a look strip: Health draws those once.
    expect(host.querySelector('.work-metrics')).toBeNull()
    expect(host.querySelector('[aria-label="Needs a look"]')).toBeNull()
  })

  it('opens the tab the address names and keeps a new one there, without a history entry', async () => {
    const { host, setUrl } = await render(agents(), { area: 'agents', tab: 'crews' })
    expect(tabNames()[1]).toMatch(/^\[Crews/)
    expect(host.querySelector('[role="tabpanel"]')!.textContent).toContain('Crews')
    await act(async () => byText<HTMLButtonElement>('[role="tab"]', /^Work in progress/).click())
    expect(setUrl).toHaveBeenCalledWith({ tab: 'work' }, true)
  })
})

describe('Cost & performance (#571)', () => {
  it('says what merged, the lead time and what the runs used, then the panels', async () => {
    const { host } = await render(
      createElement(CostArea, {
        data: demoFactory(NOW),
        connection: live,
        onSelectTask: () => {},
        pageHref: () => undefined,
        advanced: false,
      }),
    )
    expect(host.querySelector('h1')?.textContent).toBe('Cost & performance')
    expect(host.querySelector('.op-sentence')?.textContent).toMatch(/^\d+ merged, /)
    expect(host.textContent).toContain('Where the time goes')
  })
})

describe('Overview', () => {
  const overview = (setUrl: (next: Partial<UrlState>) => void = () => {}, waiting = true) => {
    const story = demoStory(NOW)
    const factory = demoFactory(NOW)
    return createElement(OverviewArea, {
      title: 'Webshop',
      namespace: story.namespace,
      data: story,
      needs: waiting ? projectNeeds(needs(factory), story.namespace) : [],
      needsLoaded: true,
      allTasks: factory.tasks,
      health: demoHealth(NOW),
      loaded: true,
      troubles: [],
      setUrl,
    })
  }

  it('puts what waits on you first, then the numbers, the loop, the slots and the runs (R-009)', async () => {
    const { host } = await render(overview())
    expect(host.querySelector('h1')!.textContent).toBe('How Webshop is doing')
    const order = ['.overview-waiting', '.work-metrics', '.overview-loop', '.overview-slots', '.overview-runs'].map(
      (s) => host.querySelector(s)!,
    )
    for (let i = 1; i < order.length; i++)
      expect(order[i - 1].compareDocumentPosition(order[i])).toBe(Node.DOCUMENT_POSITION_FOLLOWING)
    expect(host.querySelectorAll('.overview-loop .stage-tile')).toHaveLength(10)
    expect(host.querySelector('.work-metrics')!.textContent).toContain("this project's running")
  })

  it('shows at most four items, each opening its page over Needs you', async () => {
    const setUrl = vi.fn()
    const { host } = await render(overview(setUrl))
    const rows = host.querySelectorAll('.overview-wait')
    expect(rows.length).toBeGreaterThan(0)
    expect(rows.length).toBeLessThanOrEqual(4)
    await act(async () => rows[0].querySelector('a')!.click())
    expect(setUrl).toHaveBeenCalledWith(expect.objectContaining({ area: 'needs' }))
  })

  it('says nothing waits when nothing does', async () => {
    const { host } = await render(overview(undefined, false))
    expect(host.querySelector('.overview-waiting')!.textContent).toContain('Nothing in this project waits on you.')
    expect(host.querySelector('.overview-wait')).toBeNull()
  })

  it('opens the Loop on the stage a tile names', async () => {
    const setUrl = vi.fn()
    const { host } = await render(overview(setUrl))
    const tile = [...host.querySelectorAll<HTMLButtonElement>('.overview-loop button.stage-tile')].find(
      (t) => t.querySelector('.stage-tile-step')!.textContent === 'Implement',
    )!
    await act(async () => tile.click())
    expect(setUrl).toHaveBeenCalledWith(expect.objectContaining({ area: 'loop', tab: 'implement' }))
  })

  it('meters the factory’s slots and lists the project’s runs (R-016, R-017)', async () => {
    const { host } = await render(overview())
    expect(host.querySelector('[role="meter"]')).not.toBeNull()
    expect(host.querySelector('.overview-slots')!.textContent).toMatch(/\d+ of \d+ busy/)
    expect(host.querySelectorAll('.overview-run').length).toBeGreaterThan(0)
  })
})

describe('Loop', () => {
  const loop = (setUrl: (next: Partial<UrlState>) => void = () => {}) =>
    createElement(LoopArea, { data: demoStory(NOW), title: 'Webshop', loaded: true, troubles: [], setUrl })
  const tiles = () => [...document.querySelectorAll<HTMLButtonElement>('.loop-rail button.stage-tile')]
  const tile = (name: string) => tiles().find((t) => t.querySelector('.stage-tile-step')!.textContent === name)!
  const pressed = () =>
    tiles()
      .filter((t) => t.getAttribute('aria-pressed') === 'true')
      .map((t) => t.querySelector('.stage-tile-step')!.textContent)

  it('draws the ten stages as tiles in Plan, Build and Ship, with the way back as a caption', async () => {
    const { host } = await render(loop())
    const phases = [...host.querySelectorAll('.loop-phase')].map((p) => [
      p.getAttribute('aria-label'),
      [...p.querySelectorAll('.stage-tile-step')].map((s) => s.textContent),
    ])
    expect(phases).toEqual([
      ['Plan', ['Idea', 'Triage', 'Spec', 'Spec review']],
      ['Build', ['Implement', 'Code review', 'Verify']],
      ['Ship', ['Product review', 'Ship', 'Monitor']],
    ])
    expect(host.querySelector('.loop-return')!.textContent).toContain('A bug found at Monitor goes back in at Idea')
    expect(host.querySelector('.area-caption')!.textContent).toMatch(/· \d+ in flight · \d+ waits? on you$/)
  })

  it("draws the rail's states: a person's stage dashed with an icon, a failing one Alert, the selected one Selected", async () => {
    await render(loop())
    for (const name of ['Spec review', 'Product review']) {
      const t = tile(name)
      expect(t.classList).toContain('stage-tile-person')
      expect(t.classList).toContain('loop-tile-person')
      expect(t.querySelector('.stage-tile-step svg')).not.toBeNull()
    }
    // The demo's Monitor has a failing deploy.
    expect(tile('Monitor').classList).toContain('stage-tile-alert')
    expect(tile('Monitor').querySelector('.stage-tile-detail')!.textContent).toMatch(/^failing · \d+ healthy$/)
    expect(tile('Implement').classList).toContain('stage-tile-default')
    expect(tile('Implement').querySelector('svg')).toBeNull()
    expect(tiles().filter((t) => t.classList.contains('stage-tile-selected'))).toHaveLength(1)
    expect(tile('Spec review').classList).toContain('stage-tile-selected')
  })

  it('opens on the first review point with items, its tile pressed and its items in the card', async () => {
    const { host } = await render(loop())
    expect(pressed()).toEqual(['Spec review'])
    expect(host.querySelector('#loop-stage')!.getAttribute('aria-label')).toBe('4. Reviewing the spec')
    expect(byText('.loop-chips .chip', /^4\. Spec review/).getAttribute('aria-pressed')).toBe('true')
    // One stage at a time: no list of every stage to scroll through.
    expect(host.querySelectorAll('.loop-stage')).toHaveLength(1)
  })

  it('selects a stage from its tile, in the address without a history entry', async () => {
    const { setUrl } = await render(loop())
    await act(async () => tile('Monitor').click())
    expect(setUrl).toHaveBeenCalledWith({ tab: 'monitor' }, true)
  })

  it('shows the stage the address names, and selects one from its chip', async () => {
    const { host, setUrl } = await render(loop(), { area: 'loop', tab: 'ship' })
    expect(pressed()).toEqual(['Ship'])
    expect(host.querySelector('#loop-stage')!.textContent).toContain('Ship')
    await act(async () => byText<HTMLButtonElement>('.loop-chips .chip', /^1\. Idea/).click())
    expect(setUrl).toHaveBeenCalledWith({ tab: 'idea' }, true)
  })

  it("gives each item at a person's stage a Review button that opens its page over Needs you", async () => {
    const open = vi.fn()
    const { host } = await render(loop(open))
    const items = [...host.querySelectorAll('#loop-stage .loop-item')]
    expect(items.length).toBeGreaterThan(0)
    for (const li of items) expect(li.querySelector('.loop-item-side .badge')!.textContent).toBe('Spec review')
    const review = items[0].querySelector<HTMLAnchorElement>('a.button')!
    expect(review.textContent).toBe('Review')
    await act(async () => review.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, button: 0 })))
    expect(open).toHaveBeenCalledWith(expect.objectContaining({ area: 'needs', kind: 'Task' }))
    // The title still opens the item's page over the Loop.
    const title = items[0].querySelector<HTMLAnchorElement>('.loop-item-title a')!
    await act(async () => title.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, button: 0 })))
    expect(open).toHaveBeenLastCalledWith(expect.not.objectContaining({ area: 'needs' }))
    expect(open).toHaveBeenLastCalledWith(expect.objectContaining({ kind: 'Task' }))
  })

  it("gives an agent's stage no Review button", async () => {
    const { host } = await render(loop(), { area: 'loop', tab: 'implement' })
    expect(host.querySelectorAll('#loop-stage .loop-item').length).toBeGreaterThan(0)
    expect(host.querySelector('#loop-stage .loop-item-side')).toBeNull()
  })
})

describe('Needs you', () => {
  const writer = {} as UnitWriter
  const story = demoStory(NOW)
  const items = needs({ ...story, projects: story.project ? [story.project] : [] })
  const area = () =>
    createElement(NeedsArea, {
      items,
      projects: story.project ? [story.project] : [],
      loaded: true,
      troubles: [],
      setUrl: () => {},
      writer,
    })
  const shown = () => [...document.querySelectorAll('.need')].map((n) => n.getAttribute('data-need'))

  it('has a chip per kind with its count, after All', async () => {
    await render(area())
    const chips = [...document.querySelectorAll('.chips .chip')].map(
      (c) => `${c.textContent}${c.getAttribute('aria-pressed') === 'true' ? '*' : ''}`,
    )
    expect(chips[0]).toBe(`All${items.length}*`)
    expect(chips.slice(1).map((c) => c.replace(/\d+$/, ''))).toEqual(
      [...new Set(items.map((i) => i.kind))].sort((a, b) => order(a) - order(b)),
    )
  })

  it('shows only the items of the chip pressed, and all again from All', async () => {
    await render(area())
    await act(async () => byText<HTMLButtonElement>('.chips .chip', /^Unit/).click())
    expect(shown().every((s) => s?.startsWith('Unit '))).toBe(true)
    expect(shown().length).toBe(items.filter((i) => i.kind === 'Unit').length)
    expect(byText('.chips .chip', /^Unit/).getAttribute('aria-pressed')).toBe('true')
    await act(async () => byText<HTMLButtonElement>('.chips .chip', /^All/).click())
    expect(shown()).toHaveLength(items.length)
  })

  it('folds a project’s group and remembers it in this browser', async () => {
    await render(area())
    const fold = document.querySelector<HTMLButtonElement>('.needs-project .fold-button')!
    expect(fold.getAttribute('aria-expanded')).toBe('true')
    await act(async () => fold.click())
    expect(fold.getAttribute('aria-expanded')).toBe('false')
    expect(document.querySelector<HTMLElement>('.needs-list')!.hidden).toBe(true)
    expect(JSON.parse(localStorage.getItem(STORED_KEYS.needsFolded)!)).toEqual(['webshop'])
    // Back on the page, it is still folded.
    await act(async () => root!.unmount())
    await render(area())
    expect(document.querySelector('.needs-project .fold-button')!.getAttribute('aria-expanded')).toBe('false')
  })

  it('opens folded groups when storage refuses, and keeps the fold for the visit', async () => {
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
      throw new Error('denied')
    })
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new Error('denied')
    })
    try {
      await render(area())
      const fold = document.querySelector<HTMLButtonElement>('.needs-project .fold-button')!
      expect(fold.getAttribute('aria-expanded')).toBe('true')
      await act(async () => fold.click())
      expect(fold.getAttribute('aria-expanded')).toBe('false')
    } finally {
      vi.restoreAllMocks()
    }
  })
  // #487: the queue selects an item and the review pane beside it shows it.
  const options = () => [...document.querySelectorAll<HTMLElement>('[role="option"]')]
  const selectedName = () => document.querySelector('[role="option"][aria-selected="true"]')?.getAttribute('data-need')
  const pane = () => document.querySelector<HTMLElement>('.needs-pane')!

  it('selects the first item, shows it in a labelled pane and says so to a screen reader', async () => {
    await render(area())
    expect(selectedName()).toBe(`${items[0].kind} ${items[0].name}`)
    expect(pane().getAttribute('aria-label')).toBe(`Review ${items[0].kind} ${items[0].name}`)
    expect(pane().textContent).toContain(items[0].reason)
    expect(document.querySelector('[role="status"][aria-live="polite"]')!.textContent).toBe(
      `Selected ${items[0].kind} ${items[0].name}: ${items[0].title}`,
    )
    // One tab stop in the queue: the selected row.
    expect(options().filter((o) => o.tabIndex === 0)).toHaveLength(1)
  })

  it('selects a row on click, and shows its reason and command in the pane, not the row', async () => {
    await render(area())
    const withCommand = items.findIndex((i) => i.command)
    expect(withCommand).toBeGreaterThan(-1)
    await act(async () => options()[withCommand].click())
    expect(selectedName()).toBe(`${items[withCommand].kind} ${items[withCommand].name}`)
    expect(pane().querySelector('.need-command code')!.textContent).toBe(items[withCommand].command)
    expect(document.querySelector('.need .need-command, .need button')).toBeNull()
  })

  it('moves with the arrows and j/k, and opens the item’s page on Enter', async () => {
    const setUrl = vi.fn()
    await render(createElement(NeedsArea, { ...area().props, setUrl }))
    const key = (k: string) =>
      act(async () => {
        document.activeElement!.dispatchEvent(new KeyboardEvent('keydown', { key: k, bubbles: true }))
      })
    options()[0].focus()
    await key('ArrowDown')
    expect(selectedName()).toBe(`${items[1].kind} ${items[1].name}`)
    await key('j')
    expect(selectedName()).toBe(`${items[2].kind} ${items[2].name}`)
    await key('k')
    await key('ArrowUp')
    await key('ArrowUp')
    expect(selectedName()).toBe(`${items[0].kind} ${items[0].name}`)
    await key('End')
    expect(selectedName()).toBe(`${items.at(-1)!.kind} ${items.at(-1)!.name}`)
    options().at(-1)!.focus()
    await key('Enter')
    const last = items.at(-1)!
    expect(setUrl).toHaveBeenCalledWith(expect.objectContaining('page' in last.place.to ? last.place.to.page : {}))
  })

  it('says all clear when nothing waits: how much runs, Open Work and New problem', async () => {
    const onNewProblem = vi.fn()
    const setUrl = vi.fn()
    const factory = demoFactory(NOW)
    await render(
      createElement(NeedsArea, {
        ...area().props,
        items: [],
        setUrl,
        tasks: factory.tasks,
        crews: factory.crews,
        onNewProblem,
      }),
    )
    const clear = document.querySelector<HTMLElement>('.needs-clear')!
    expect(clear.querySelector('h2')!.textContent).toBe('Nothing waits on you')
    expect(clear.textContent).toMatch(/running|Nothing runs right now/)
    expect(document.querySelector('.needs-pane')).toBeNull()
    await act(async () => byText<HTMLAnchorElement>('.needs-clear a', /Open Work/).click())
    expect(setUrl).toHaveBeenCalledWith(expect.objectContaining({ area: 'work' }))
    await act(async () => byText<HTMLButtonElement>('.needs-clear button', /New problem/).click())
    expect(onNewProblem).toHaveBeenCalled()
  })
})

function order(kind: string) {
  return ['Problem', 'Unit', 'Task', 'Crew'].indexOf(kind)
}

describe('Health (#571)', () => {
  const healthArea = (advanced: boolean, health: FactoryHealth = demoHealth(NOW)) =>
    createElement(HealthArea, {
      data: demoFactory(NOW),
      connection: live,
      health,
      healthLoaded: true,
      healthTroubles: [],
      onSelectTask: () => {},
      pageHref: () => undefined,
      advanced,
    })

  it('says a sentence first, then each stuck thing with its fix, the healthy line, the slots and the folded charts', async () => {
    const { host } = await render(healthArea(false))
    expect(host.querySelector('h1')?.textContent).toBe('Health')
    expect(host.querySelector('.op-sentence')?.textContent).toMatch(/^\d+ things? (is|are) stuck\. /)
    const items = [...host.querySelectorAll('.op-stuck-item')]
    expect(items.length).toBeGreaterThan(0)
    for (const item of items) expect(item.querySelector('.op-stuck-fix')?.textContent).toMatch(/^Fix: /)
    expect(host.querySelector('.op-healthy')?.textContent).toMatch(/Everything else is healthy/)
    // The slots drawn once, with one number.
    expect(host.querySelectorAll('.slots-panel').length).toBe(1)
    expect(host.querySelector('.slots-number')?.textContent).toMatch(/^\d+ of \d+ in use$/)
    expect(host.querySelector('section.metric-card[aria-label="Agent slots"]')).toBeNull()
    // The charts are folded under it.
    const fold = host.querySelector<HTMLDetailsElement>('details.op-fold')!
    expect(fold.open).toBe(false)
    expect(fold.querySelector('.dash-metrics')).not.toBeNull()
  })

  it('names no node, pod or namespace with Advanced off, and shows them with it on (D1)', async () => {
    const off = (await render(healthArea(false))).host
    expect(off.querySelector('#dash-nodes')).toBeNull()
    expect(off.querySelector('.op-stuck-detail')).toBeNull()
    expect(off.textContent).not.toMatch(/demo-node|gitea-runner|thopus-system|kube-system|OOMKilled/)
    await act(async () => root?.unmount())
    host?.remove()
    const on = (await render(healthArea(true))).host
    expect(on.querySelector('#dash-nodes')?.textContent).toBe('Nodes')
    expect(on.querySelectorAll('.dash-parts .component').length).toBe(demoHealth(NOW).components.length)
    expect(on.querySelector('.op-stuck-detail')?.textContent).toBeTruthy()
  })

  it('lists nothing stuck when the factory is healthy (P9)', async () => {
    const h = demoHealth(NOW)
    const healthy: FactoryHealth = {
      ...h,
      state: 'ok',
      components: h.components.map((c) => ({
        ...c,
        state: c.state === 'absent' ? 'absent' : 'ok',
        pods: c.pods.map((p) => ({ ...p, restartedRecently: false })),
      })),
    }
    const { host } = await render(
      createElement(HealthArea, {
        data: { ...demoFactory(NOW), tasks: [], crews: [], units: [] },
        connection: live,
        health: healthy,
        healthLoaded: true,
        healthTroubles: [],
        onSelectTask: () => {},
        pageHref: () => undefined,
        advanced: false,
      }),
    )
    expect(host.querySelector('.op-sentence')?.textContent).toBe(
      'Nothing is stuck. No agent is working, 1 slot is free.',
    )
    expect(host.querySelector('.op-stuck')).toBeNull()
    expect(host.querySelector('.op-healthy')?.textContent).toMatch(/^ ?Everything is healthy: /)
  })

  const GiB = 2 ** 30
  // The charts' figures name the nodes, so these read them in Advanced mode.
  const renderHealth = (health: FactoryHealth) => render(healthArea(true, health))
  /**
   * The last hour's Metric cards that draw a chart, by label, each with its
   * words (value, delta, range, legend and summary) as text and its lines'
   * paths by class. A card whose chart is the empty state is left out.
   */
  const chartsOf = (host: HTMLElement) =>
    Object.fromEntries(
      [...host.querySelectorAll('.dash-metrics .metric-card')]
        .flatMap((card) =>
          card.querySelector('.hour-chart') ? [[card.querySelector('.metric-card-label')!.textContent, card]] : [],
        )
        .map(([label, chart]) => [
          label as string,
          {
            text: (chart as Element).textContent,
            lines: Object.fromEntries(
              [...(chart as Element).querySelectorAll('path.hour-chart-line')].map((path) => [
                path.getAttribute('class')!.replace('hour-chart-line ', ''),
                path.getAttribute('d'),
              ]),
            ),
          },
        ]),
    )
  const worker = (name: string, cpuAllocatableMilli: number, memoryAllocatableBytes: number) => ({
    name,
    ready: true,
    pressure: [],
    cpuAllocatableMilli,
    memoryAllocatableBytes,
  })
  const sampleAt = (minutesAgo: number, figures: Partial<HealthSample>): HealthSample => ({
    at: new Date(NOW - minutesAgo * 60_000).toISOString(),
    apiMs: 5,
    ...figures,
  })

  it("says what the latest sample's nodes could allocate together, and lists each node of now (#122)", async () => {
    const health = demoHealth(NOW)
    const first = health.nodes[0]
    health.nodes = [
      { ...first, name: 'worker-a', cpuAllocatableMilli: 4000, memoryAllocatableBytes: 8 * GiB },
      { ...first, name: 'worker-b', cpuAllocatableMilli: 12000, memoryAllocatableBytes: 24 * GiB },
    ]
    // What the server sampled of those two: each sample carries what they could allocate together.
    health.history = health.history!.map((s) => ({
      ...s,
      cpuAllocatableMilli: 16000,
      memoryAllocatableBytes: 32 * GiB,
    }))
    const { host } = await renderHealth(health)
    const charts = chartsOf(host)
    expect(charts.CPU.text).toContain('of 16.0 cores')
    expect(charts.CPU.text).toContain('nodes')
    expect(charts.Memory.text).toContain('of 32.0 GiB')
    expect(host.querySelector('#dash-nodes')!.textContent).toBe('Nodes')
    expect(host.querySelectorAll('.dash-nodes tbody tr').length).toBe(2)
  })

  // A point is the share it was when it was sampled: 7 of one node's 8 cores is
  // 88% (y 7.0 of the chart's 44), and stays there when a second node of 8
  // joins, where the nodes of now would draw it at 44% (y 24.5). A node that
  // left does the reverse: 8 of 16 cores is half (y 22.0), not the one
  // remaining node's ceiling (y 2.0).
  it.each([
    [
      'a node that joined',
      [worker('worker-a', 8000, 16 * GiB), worker('worker-b', 8000, 16 * GiB)],
      [
        sampleAt(30, {
          cpuMilli: 7000,
          cpuAllocatableMilli: 8000,
          memoryBytes: 14 * GiB,
          memoryAllocatableBytes: 16 * GiB,
        }),
        sampleAt(15, {
          cpuMilli: 7000,
          cpuAllocatableMilli: 8000,
          memoryBytes: 14 * GiB,
          memoryAllocatableBytes: 16 * GiB,
        }),
        sampleAt(0, {
          cpuMilli: 8000,
          cpuAllocatableMilli: 16000,
          memoryBytes: 16 * GiB,
          memoryAllocatableBytes: 32 * GiB,
        }),
      ],
      'M150.0,7.0L225.0,7.0L300.0,22.0',
      'now 8.0 cores of 16.0 cores',
    ],
    [
      'a node that left',
      [worker('worker-a', 8000, 16 * GiB)],
      [
        sampleAt(30, {
          cpuMilli: 8000,
          cpuAllocatableMilli: 16000,
          memoryBytes: 16 * GiB,
          memoryAllocatableBytes: 32 * GiB,
        }),
        sampleAt(15, {
          cpuMilli: 8000,
          cpuAllocatableMilli: 16000,
          memoryBytes: 16 * GiB,
          memoryAllocatableBytes: 32 * GiB,
        }),
        sampleAt(0, {
          cpuMilli: 7000,
          cpuAllocatableMilli: 8000,
          memoryBytes: 14 * GiB,
          memoryAllocatableBytes: 16 * GiB,
        }),
      ],
      'M150.0,22.0L225.0,22.0L300.0,7.0',
      'now 7.0 cores of 8.0 cores',
    ],
  ])(
    'leaves the earlier points of the last hour where they were after %s (#141)',
    async (_, nodes, history, line, now) => {
      const { host } = await renderHealth({ ...demoHealth(NOW), nodes, history })
      const charts = chartsOf(host)
      expect(charts.CPU.lines['spark-node']).toBe(line)
      expect(charts.Memory.lines['spark-node']).toBe(line)
      expect(charts.CPU.text).toContain(now)
    },
  )

  // CI's and the agents' CPU are drawn against the same sample's allocatable as the nodes'.
  it("draws CI's and the agents' CPU against what the nodes could allocate when sampled (#141)", async () => {
    const history = [
      sampleAt(30, { cpuMilli: 7000, cpuAllocatableMilli: 8000, ciCpuMilli: 4000, agentCpuMilli: 2000 }),
      sampleAt(0, { cpuMilli: 8000, cpuAllocatableMilli: 16000, ciCpuMilli: 4000 }),
    ]
    const { host } = await renderHealth({ ...demoHealth(NOW), history })
    const { lines } = chartsOf(host).CPU
    expect(lines['spark-ci']).toBe('M150.0,22.0L300.0,32.0')
    expect(lines['spark-agents']).toBe('M150.0,32.0L300.0,42.0')
  })

  it('shows a full node among idle ones as full, and names it (#141)', async () => {
    // Three nodes of 20 cores and 40 GiB together: worker-b used 95% of its own
    // 4 cores, worker-c 88% of its own memory, and the sums are a quarter and
    // less than half.
    const quiet = {
      cpuMilli: 1200,
      cpuAllocatableMilli: 20000,
      cpuFullest: { node: 'worker-a', share: 0.05 },
      memoryBytes: 6 * GiB,
      memoryAllocatableBytes: 40 * GiB,
      memoryFullest: { node: 'worker-a', share: 0.25 },
    }
    const history = [
      sampleAt(30, quiet),
      sampleAt(20, {
        cpuMilli: 4600,
        cpuAllocatableMilli: 20000,
        cpuFullest: { node: 'worker-b', share: 0.95 },
        memoryBytes: 17 * GiB,
        memoryAllocatableBytes: 40 * GiB,
        memoryFullest: { node: 'worker-c', share: 0.875 },
      }),
      sampleAt(0, quiet),
    ]
    const { host } = await renderHealth({ ...demoHealth(NOW), history })
    const charts = chartsOf(host)
    // The nodes together never pass a quarter (y 32.8); the fullest node's line reaches 95% (y 4.0).
    expect(charts.CPU.lines['spark-node']).toBe('M150.0,39.6L200.0,32.8L300.0,39.6')
    expect(charts.CPU.lines['spark-fullest']).toBe('M150.0,40.0L200.0,4.0L300.0,40.0')
    expect(charts.CPU.text).toContain('now 1.2 cores of 20.0 cores · peak worker-b 95%')
    expect(charts.CPU.text).toContain('fullest node')
    expect(charts.Memory.lines['spark-fullest']).toBe('M150.0,32.0L200.0,7.0L300.0,32.0')
    expect(charts.Memory.text).toContain('now 6.0 GiB of 40.0 GiB · peak worker-c 88%')
    expect(charts.Memory.text).toContain('fullest node')
  })

  // One rule for a tie, within a sample (the server's) and across the hour:
  // the first by name. Neither the earliest of the equal peaks (worker-b's
  // here) nor the latest (worker-b's again) decides.
  it('names the first by name of the nodes that peaked equally within the hour (#141)', async () => {
    const at = (node: string, share: number) => ({
      cpuMilli: 2000,
      cpuAllocatableMilli: 20000,
      cpuFullest: { node, share },
      memoryBytes: 6 * GiB,
      memoryAllocatableBytes: 40 * GiB,
      memoryFullest: { node, share },
    })
    const history = [
      sampleAt(30, at('worker-b', 0.9)),
      sampleAt(20, at('worker-a', 0.9)),
      sampleAt(10, at('worker-c', 0.5)),
      sampleAt(0, at('worker-b', 0.9)),
    ]
    const { host } = await renderHealth({ ...demoHealth(NOW), history })
    const charts = chartsOf(host)
    expect(charts.CPU.text).toContain('now 2.0 cores of 20.0 cores · peak worker-a 90%')
    expect(charts.Memory.text).toContain('now 6.0 GiB of 40.0 GiB · peak worker-a 90%')
  })

  it('draws one line on one node, where the fullest node is the nodes together (#141)', async () => {
    const { host } = await renderHealth(demoHealth(NOW))
    const charts = chartsOf(host)
    expect(Object.keys(charts.CPU.lines)).toEqual(['spark-node', 'spark-ci', 'spark-agents'])
    expect(Object.keys(charts.Memory.lines)).toEqual(['spark-node'])
    expect(charts.CPU.text).not.toContain('fullest')
    expect(charts.CPU.text).not.toContain('peak')
    expect(charts.Memory.text).not.toContain('fullest')
    expect(charts.Memory.text).not.toContain('peak')
  })

  it('draws one line on one node whose share the server rounded to the next percent (#141)', async () => {
    // 2499m of 20 cores is 12.495%, 12 to the summary, and its share rounded to
    // four decimals is 0.125, 13 to the summary: the same line, not a second one.
    const one = { cpuMilli: 2499, cpuAllocatableMilli: 20000, cpuFullest: { node: 'worker-a', share: 0.125 } }
    const { host } = await renderHealth({ ...demoHealth(NOW), history: [sampleAt(30, one), sampleAt(0, one)] })
    const { CPU } = chartsOf(host)
    expect(Object.keys(CPU.lines)).toEqual(['spark-node', 'spark-agents'])
    expect(CPU.text).not.toContain('fullest')
    expect(CPU.text).not.toContain('peak')
  })

  // Nothing to divide by: a chart of shares draws its empty state, not a line,
  // when no sample of the hour carries what its nodes could allocate, so no
  // NaN reaches the page (#122), and no point is drawn against the nodes of
  // now instead (#141, #492).
  it.each([
    [
      'no node had figures',
      (health: FactoryHealth) => {
        health.nodes = []
        health.history = health.history!.map(({ at, apiMs }) => ({ at, apiMs }))
      },
    ],
    [
      'the samples carry nothing the nodes could allocate (an older server sampled)',
      (health: FactoryHealth) => {
        health.history = health.history!.map(({ at, apiMs, cpuMilli, memoryBytes, ciCpuMilli, agentCpuMilli }) => ({
          at,
          apiMs,
          cpuMilli,
          memoryBytes,
          ciCpuMilli,
          agentCpuMilli,
        }))
      },
    ],
  ])(
    'says there is no last hour of CPU and memory when %s, and renders no NaN (#122, #141, #492)',
    async (_, change) => {
      const health = demoHealth(NOW)
      change(health)
      const { host } = await renderHealth(health)
      expect(Object.keys(chartsOf(host))).toEqual(['API server'])
      for (const label of ['CPU', 'Memory']) {
        const card = host.querySelector(`.dash-metrics .metric-card[aria-label="${label}"]`)!
        expect(card.querySelector('.hour-chart-empty')).not.toBeNull()
        expect(card.querySelector('path')).toBeNull()
      }
      expect(host.innerHTML).not.toContain('NaN')
    },
  )

  it('breaks the line at a sample that carries no allocatable, and draws the rest (#141)', async () => {
    const full = { cpuMilli: 4000, cpuAllocatableMilli: 8000, memoryBytes: 8 * GiB, memoryAllocatableBytes: 16 * GiB }
    const history = [
      sampleAt(45, full),
      sampleAt(30, full),
      sampleAt(20, { cpuMilli: 4000, memoryBytes: 8 * GiB }),
      sampleAt(10, full),
      sampleAt(0, full),
    ]
    const { host } = await renderHealth({ ...demoHealth(NOW), history })
    expect(chartsOf(host).CPU.lines['spark-node']).toBe('M75.0,22.0L150.0,22.0M250.0,22.0L300.0,22.0')
    expect(host.innerHTML).not.toContain('NaN')
  })
})
