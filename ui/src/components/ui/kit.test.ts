// @vitest-environment happy-dom

// The design kit (docs/plans/done/ui-overhaul.md, #485): one table per primitive of
// the Figma Components page, each row a variant or a state, and what it draws.

import { act, createElement, type ReactNode } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { PlusIcon } from '../icons'
import {
  ActorAvatar,
  ActorChip,
  Badge,
  Button,
  ButtonLink,
  Count,
  Kbd,
  MetricCard,
  Sparkline,
  StageTile,
  TabLabel,
  type BadgeTone,
  type ButtonSize,
  type ButtonVariant,
} from './kit'
import { badgeTone, buttonClass, sparklinePoints } from './kitClasses'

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

async function render(node: ReactNode) {
  host = document.createElement('div')
  document.body.append(host)
  root = createRoot(host)
  await act(async () => root!.render(node))
  return host
}

describe('Button', () => {
  const looks: [ButtonVariant | undefined, ButtonSize | undefined, string][] = [
    [undefined, undefined, 'button button-primary'],
    ['primary', 'm', 'button button-primary'],
    ['primary', 's', 'button button-primary button-small'],
    ['secondary', 'm', 'button button-secondary'],
    ['secondary', 's', 'button button-secondary button-small'],
    ['ghost', 'm', 'button button-ghost'],
    ['ghost', 's', 'button button-ghost button-small'],
    ['danger', 'm', 'button button-danger'],
    ['danger', 's', 'button button-danger button-small'],
  ]

  it.each(looks)('draws %s, size %s, as "%s"', async (variant, size, classes) => {
    const el = await render(createElement(Button, { variant, size }, 'Save'))
    const b = el.querySelector('button')!
    expect(b.className).toBe(classes)
    expect(b.type).toBe('button')
    expect(b.textContent).toBe('Save')
    expect(buttonClass({ variant, size })).toBe(classes)
  })

  const states: [
    string,
    { disabled?: boolean; loading?: boolean },
    { disabled: boolean; busy: string | null; spinner: boolean; icon: boolean },
  ][] = [
    ['default', {}, { disabled: false, busy: null, spinner: false, icon: true }],
    ['disabled', { disabled: true }, { disabled: true, busy: null, spinner: false, icon: true }],
    ['loading', { loading: true }, { disabled: true, busy: 'true', spinner: true, icon: false }],
  ]

  it.each(states)('%s: disabled, busy and the spinner in the icon’s place', async (_, props, want) => {
    const onClick = vi.fn()
    const el = await render(
      createElement(Button, { ...props, icon: createElement(PlusIcon, { className: 'the-icon' }), onClick }, 'Add'),
    )
    const b = el.querySelector('button')!
    expect(b.disabled).toBe(want.disabled)
    expect(b.getAttribute('aria-busy')).toBe(want.busy)
    expect(Boolean(b.querySelector('.button-spinner'))).toBe(want.spinner)
    expect(Boolean(b.querySelector('.the-icon'))).toBe(want.icon)
    await act(async () => b.click())
    expect(onClick).toHaveBeenCalledTimes(want.disabled ? 0 : 1)
  })

  it('keeps a submit type and extra classes', async () => {
    const el = await render(createElement(Button, { type: 'submit', variant: 'secondary', className: 'x' }, 'Go'))
    const b = el.querySelector('button')!
    expect(b.type).toBe('submit')
    expect(b.className).toBe('button button-secondary x')
  })

  it('draws a link as a button', async () => {
    const el = await render(createElement(ButtonLink, { href: '?', variant: 'ghost', size: 's' }, 'Leave'))
    const a = el.querySelector('a')!
    expect(a.className).toBe('button button-ghost button-small')
    expect(a.getAttribute('href')).toBe('?')
  })
})

describe('Badge', () => {
  const tones: [Parameters<typeof badgeTone>[0], BadgeTone][] = [
    ['ok', 'ok'],
    ['progress', 'progress'],
    ['waiting', 'waiting'],
    ['error', 'error'],
    ['neutral', 'neutral'],
    ['unknown', 'neutral'],
    ['agent', 'agent'],
    ['human', 'human'],
  ]

  it.each(tones)('draws tone %s as badge-%s with its glyph', async (tone, want) => {
    expect(badgeTone(tone)).toBe(want)
    const el = await render(createElement(Badge, { tone, title: 'why', children: 'Ready' }))
    const b = el.querySelector('.badge')!
    expect(b.tagName).toBe('SPAN')
    expect(b.className).toBe(`badge badge-${want}`)
    expect(b.getAttribute('title')).toBe('why')
    expect(b.querySelector('svg.badge-glyph')?.getAttribute('aria-hidden')).toBe('true')
    expect(b.textContent).toBe('Ready')
  })

  it('each tone has its own glyph', async () => {
    const glyphs = new Set<string>()
    for (const t of ['ok', 'progress', 'waiting', 'error', 'neutral', 'agent', 'human'] as const) {
      const el = await render(createElement(Badge, { tone: t, children: t }))
      glyphs.add(el.querySelector('svg')!.innerHTML)
      await act(async () => root?.unmount())
    }
    expect(glyphs.size).toBe(7)
  })

  it('links, and drops the glyph when asked', async () => {
    const el = await render(
      createElement(Badge, { tone: 'ok', href: '/x', glyph: false, role: 'status', children: 'Healthy' }),
    )
    const a = el.querySelector('a')!
    expect(a.className).toBe('badge badge-ok badge-link')
    expect(a.getAttribute('role')).toBe('status')
    expect(a.querySelector('svg')).toBeNull()
  })
})

describe('Tab count and Kbd', () => {
  const counts: [number | undefined, string | null][] = [
    [undefined, null],
    [0, null],
    [3, '3'],
    [120, '120'],
  ]

  it.each(counts)('a count of %s shows %s', async (n, shown) => {
    const el = await render(createElement(TabLabel, { label: 'Board', count: n }))
    expect(el.querySelector('.count.tab-count')?.textContent ?? null).toBe(shown)
    expect(el.textContent).toBe(`Board${shown ?? ''}`)
  })

  it('Count says what it counts to a screen reader', async () => {
    const el = await render(createElement(Count, { n: 4, label: '4 waiting' }))
    expect(el.querySelector('.count')!.getAttribute('aria-label')).toBe('4 waiting')
  })

  it.each([
    ['⌘K', false],
    ['Esc', true],
  ] as const)('Kbd %s, hidden from a screen reader: %s', async (k, hidden) => {
    const el = await render(createElement(Kbd, { hidden, children: k }))
    const kbd = el.querySelector('kbd.kbd')!
    expect(kbd.textContent).toBe(k)
    expect(kbd.getAttribute('aria-hidden')).toBe(hidden ? 'true' : null)
  })
})

describe('Actor chip', () => {
  it.each([
    ['agent', 'Agent'],
    ['human', 'Human'],
  ] as const)('%s: its avatar, glyph and name', async (actor, title) => {
    const el = await render(createElement(ActorChip, { actor, name: 'implementer' }))
    const chip = el.querySelector('.actor-chip')!
    expect(chip.className).toBe(`actor-chip actor-chip-${actor}`)
    expect(chip.querySelector(`.actor-avatar.actor-avatar-${actor} svg title`)?.textContent).toBe(title)
    expect(chip.querySelector('.actor-chip-name')?.textContent).toBe('implementer')
  })

  it.each([
    [20, null, 12],
    [30, '30px', 18],
  ])('an avatar of %spx', async (size, width, glyph) => {
    const el = await render(createElement(ActorAvatar, { actor: 'agent', size }))
    const a = el.querySelector<HTMLElement>('.actor-avatar')!
    expect(a.style.width || null).toBe(width)
    expect(a.querySelector('svg')!.getAttribute('width')).toBe(String(glyph))
  })
})

describe('Metric card and sparkline', () => {
  it.each([
    [[1, 2, 3], 100, 20, '0,18 50,10 100,2'],
    [[3, 2, 1], 100, 20, '0,2 50,10 100,18'],
    [[5, 5], 100, 20, '0,10 100,10'],
    [[7], 100, 20, '50,10'],
    [[], 100, 20, ''],
  ])('sparklinePoints(%j) on %sx%s is "%s"', (values, w, h, want) => {
    expect(sparklinePoints(values, w, h)).toBe(want)
  })

  it('the sparkline is an image with a label, the series over a baseline', async () => {
    const el = await render(createElement(Sparkline, { values: [1, 3, 2], label: 'Autonomy over time' }))
    const svg = el.querySelector('svg.sparkline')!
    expect(svg.getAttribute('role')).toBe('img')
    expect(svg.getAttribute('aria-label')).toBe('Autonomy over time')
    expect(svg.querySelector('.sparkline-base')).not.toBeNull()
    expect(svg.querySelector('.sparkline-series')?.getAttribute('points')).toBe(sparklinePoints([1, 3, 2], 240, 32))
  })

  const cards: [
    string,
    Parameters<typeof MetricCard>[0],
    { delta: string | null; spark: boolean; scale: boolean; detail: boolean },
  ][] = [
    ['just a value', { label: 'Autonomy', value: '87%' }, { delta: null, spark: false, scale: false, detail: false }],
    [
      'everything',
      {
        label: 'Autonomy',
        value: '87%',
        delta: { text: '▲ 6 pts better', tone: 'ok' },
        series: [79, 82, 88, 87],
        range: 'min 79% · max 88%',
        compare: 'vs prior 30 days',
        detail: 'of merged PRs had no human code push',
      },
      { delta: 'metric-card-delta metric-card-delta-ok', spark: true, scale: true, detail: true },
    ],
    [
      'a falling delta, one point',
      { label: 'Cost', value: '$4', delta: { text: '▼ worse', tone: 'error' }, series: [4] },
      { delta: 'metric-card-delta metric-card-delta-error', spark: false, scale: false, detail: false },
    ],
    [
      "a warning, and a chart of its own in the sparkline's place (#492)",
      {
        label: 'Memory',
        value: '88%',
        delta: { text: '▲ fullest 88% · node-a', tone: 'waiting' },
        series: [1, 2, 3],
        chart: createElement('div', { className: 'own-chart' }),
      },
      { delta: 'metric-card-delta metric-card-delta-waiting', spark: false, scale: false, detail: false },
    ],
  ]

  it.each(cards)('%s', async (_, props, want) => {
    const el = await render(createElement(MetricCard, props))
    const card = el.querySelector('section.metric-card')!
    expect(card.getAttribute('aria-label')).toBe(props.label)
    expect(card.querySelector('.metric-card-label')?.textContent).toBe(props.label)
    expect(card.querySelector('.metric-card-value')?.textContent).toBe(props.value)
    expect(card.querySelector('.metric-card-delta')?.className ?? null).toBe(want.delta)
    expect(Boolean(card.querySelector('.sparkline'))).toBe(want.spark)
    expect(Boolean(card.querySelector('.metric-card-scale'))).toBe(want.scale)
    expect(Boolean(card.querySelector('.metric-card-detail'))).toBe(want.detail)
    expect(Boolean(card.querySelector('.own-chart'))).toBe(Boolean(props.chart))
  })
})

describe('Stage tile', () => {
  const tiles: [string, Parameters<typeof StageTile>[0], string][] = [
    ['default', { step: '4 · Spec review', count: 1 }, 'stage-tile stage-tile-default'],
    ['person', { step: '4 · Spec review', count: 1, tone: 'person' }, 'stage-tile stage-tile-person'],
    ['alert', { step: '4 · Spec review', count: 1, tone: 'alert' }, 'stage-tile stage-tile-alert'],
    [
      'selected',
      { step: '4 · Spec review', count: 1, selected: true },
      'stage-tile stage-tile-default stage-tile-selected',
    ],
  ]

  it.each(tiles)('%s, as a plain tile', async (_, props, classes) => {
    const el = await render(createElement(StageTile, { ...props, detail: '12 min median' }))
    const t = el.querySelector('.stage-tile')!
    expect(t.tagName).toBe('DIV')
    expect(t.className).toBe(classes)
    expect(t.getAttribute('aria-current')).toBe(props.selected ? 'true' : null)
    expect(t.querySelector('.stage-tile-step')?.textContent).toBe('4 · Spec review')
    expect(t.querySelector('.stage-tile-count')?.textContent).toBe('1')
    expect(t.querySelector('.stage-tile-detail')?.textContent).toBe('12 min median')
  })

  it.each([false, true])('with onSelect it is a button, pressed when selected (%s)', async (selected) => {
    const onSelect = vi.fn()
    const el = await render(createElement(StageTile, { step: '1 · Idea', count: 0, selected, onSelect }))
    const b = el.querySelector('button.stage-tile')!
    expect(b.getAttribute('aria-pressed')).toBe(String(selected))
    expect(b.querySelector('.stage-tile-detail')).toBeNull()
    await act(async () => (b as HTMLButtonElement).click())
    expect(onSelect).toHaveBeenCalledOnce()
  })

  it('draws an icon before the step, and none without one', async () => {
    const el = await render(
      createElement(StageTile, { step: 'Spec review', count: 1, icon: createElement('svg', { className: 'glyph' }) }),
    )
    const step = el.querySelector('.stage-tile-step')!
    expect(step.firstElementChild?.getAttribute('class')).toBe('glyph')
    expect(step.textContent).toBe('Spec review')
  })
})
