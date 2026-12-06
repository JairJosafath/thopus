// @vitest-environment happy-dom

// The Factory dashboard (#492): the last hour's Metric cards draw the health's
// own series, and a chart without data says so in words instead of drawing a
// flat line; the header's chip says the worst state (R-041).

import { act, createElement } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, describe, expect, it } from 'vitest'
import type { FactoryHealth, HealthSample } from '../../k8s/health'
import { HealthDashboard } from './Health'

declare global {
  var IS_REACT_ACT_ENVIRONMENT: boolean
}
globalThis.IS_REACT_ACT_ENVIRONMENT = true

let root: Root | undefined
let host: HTMLElement | undefined

afterEach(async () => {
  await act(async () => root?.unmount())
  root = undefined
  host?.remove()
})

const NOW = Date.parse('2026-12-06T12:00:00Z')
const GiB = 2 ** 30

function sample(minutesAgo: number, cpuMilli: number | undefined, apiMs = 20): HealthSample {
  return {
    at: new Date(NOW - minutesAgo * 60_000).toISOString(),
    apiMs,
    ...(cpuMilli === undefined ? {} : { cpuMilli, cpuAllocatableMilli: 8000 }),
    memoryBytes: 8 * GiB,
    memoryAllocatableBytes: 32 * GiB,
  }
}

function health(history: HealthSample[] | undefined, over: Partial<FactoryHealth> = {}): FactoryHealth {
  return {
    generatedAt: new Date(NOW).toISOString(),
    state: 'ok',
    metrics: true,
    nodes: [
      {
        name: 'node-a',
        ready: true,
        pressure: [],
        cpuAllocatableMilli: 8000,
        memoryAllocatableBytes: 32 * GiB,
        cpuMilli: 2000,
        memoryBytes: 8 * GiB,
      },
    ],
    components: [
      { key: 'op', name: 'Operator', role: 'Runs Tasks', namespace: 'x', optional: false, state: 'ok', pods: [] },
    ],
    agents: { maxSandboxes: 2, sandboxes: [] },
    errors: [],
    history,
    ...over,
  }
}

async function render(h: FactoryHealth | undefined, loaded = true) {
  host = document.createElement('div')
  document.body.append(host)
  root = createRoot(host)
  await act(async () =>
    root!.render(
      createElement(HealthDashboard, {
        health: h,
        loaded,
        now: NOW,
        slotUse: { loaded: true, running: 1, queued: 1, oldestWaitMs: 180_000 },
        slots: null,
      }),
    ),
  )
  return host
}

const card = (el: HTMLElement, label: string) => el.querySelector(`section.metric-card[aria-label="${label}"]`)!

describe('the last hour as Metric cards (#492)', () => {
  it.each<[string, HealthSample[] | undefined]>([
    ['an older server sends no history', undefined],
    ['no sample yet', []],
    ['one sample is not a line', [sample(0, 2000)]],
    ['samples without figures', [sample(1, undefined), sample(0, undefined)]],
  ])('a chart without data shows an empty state, not a flat line: %s', async (_, history) => {
    const el = await render(health(history))
    const cpu = card(el, 'CPU')
    expect(cpu.querySelector('.hour-chart-empty')?.textContent).toMatch(/^No (samples yet|figures in the last hour)/)
    expect(cpu.querySelector('svg')).toBeNull()
    expect(cpu.querySelector('.metric-card-value')?.textContent).toBe('25%')
  })

  it('draws the series it is given, with the warning as a dotted line', async () => {
    const el = await render(health([sample(30, 1000), sample(15, 6000), sample(0, 2000)]))
    const cpu = card(el, 'CPU')
    expect(cpu.querySelector('.hour-chart-empty')).toBeNull()
    const line = cpu.querySelector('path.spark-node')!
    expect(line.getAttribute('d')).toMatch(/^M150\.0,[\d.]+L225\.0,[\d.]+L300\.0,[\d.]+$/)
    expect(cpu.querySelector('.hour-chart-threshold')).not.toBeNull()
    expect(cpu.querySelector('.metric-card-scale')?.textContent).toBe('range 13%–75% · last hour' + 'warn at 85%')
  })

  it('says why there are no figures when metrics-server is missing', async () => {
    const el = await render(health([sample(1, 1), sample(0, 1)], { metrics: false }))
    expect(card(el, 'Memory').querySelector('.hour-chart-empty')?.textContent).toMatch(
      /metrics-server is not installed/,
    )
  })

  it('says the slots held and the queue', async () => {
    const el = await render(health([]))
    const slots = card(el, 'Agent slots')
    expect(slots.querySelector('.metric-card-value')?.textContent).toBe('1 / 2')
    expect(slots.querySelector('.metric-card-delta')?.textContent).toBe('1 queued · 3 min')
  })
})

describe('the header chip says the worst state (R-041, #492)', () => {
  it.each<[string, FactoryHealth | undefined, boolean, string]>([
    ['while reading', undefined, false, 'Checking…'],
    ['all well', health([]), true, 'All parts healthy'],
    [
      'memory pressure, though the server says ok',
      health([], {
        nodes: [
          {
            name: 'node-a',
            ready: true,
            pressure: ['MemoryPressure'],
            cpuAllocatableMilli: 8000,
            memoryAllocatableBytes: 32 * GiB,
          },
        ],
      }),
      true,
      '1 warning · node-a memory pressure',
    ],
  ])('%s', async (_, h, loaded, text) => {
    const el = await render(h, loaded)
    expect(el.querySelector('.dash-head .badge')?.textContent).toBe(text)
  })
})
