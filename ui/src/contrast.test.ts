// WCAG 2.2 AA in both themes (#496, the UX review's Contrast audit, R-001,
// R-002 and R-046): each text colour the app sets on a background reaches
// 4.5:1 on it, and each boundary a person must see (a field's border, the
// focus ring, a diagram's edge) 3:1, resolved from theme.css in Light and in
// Dark. A pair the CSS never draws is not here; one it draws is.

import { describe, expect, it } from 'vitest'
import themeCss from './theme.css?raw'

/** The custom properties of the first block that opens with `opener`. */
function block(opener: string): Map<string, string> {
  const at = themeCss.indexOf(opener)
  expect(at, opener).toBeGreaterThan(-1)
  const body = themeCss.slice(at + opener.length, themeCss.indexOf('\n}', at))
  const out = new Map<string, string>()
  for (const m of body.replace(/\/\*[\s\S]*?\*\//g, '').matchAll(/(--[a-z0-9-]+):\s*([^;]+);/g))
    out.set(m[1], m[2].trim())
  return out
}

const THEMES = {
  Light: block(':root {'),
  Dark: new Map([...block(':root {'), ...block(":root[data-theme='dark'] {")]),
}

type RGBA = [number, number, number, number]

function rgba(tokens: Map<string, string>, name: string, depth = 0): RGBA {
  const v = tokens.get(`--${name}`)
  expect(v, `--${name}`).toBeDefined()
  const ref = v!.match(/^var\(--([a-z0-9-]+)\)$/)
  if (ref && depth < 5) return rgba(tokens, ref[1], depth + 1)
  const hex = v!.match(/^#([0-9a-f]{6})$/i)
  if (hex) {
    const n = parseInt(hex[1], 16)
    return [(n >> 16) & 255, (n >> 8) & 255, n & 255, 1]
  }
  const fn = v!.match(/^rgba\((\d+),\s*(\d+),\s*(\d+),\s*([\d.]+)\)$/)
  expect(fn, `--${name}: ${v}`).not.toBeNull()
  return [Number(fn![1]), Number(fn![2]), Number(fn![3]), Number(fn![4])]
}

/** `top` laid over the opaque `under`. */
function over([r, g, b, a]: RGBA, [R, G, B]: RGBA): RGBA {
  return [r * a + R * (1 - a), g * a + G * (1 - a), b * a + B * (1 - a), 1]
}

function luminance([r, g, b]: RGBA): number {
  const lin = (c: number) => {
    const s = c / 255
    return s <= 0.03928 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4
  }
  return 0.2126 * lin(r) + 0.7152 * lin(g) + 0.0722 * lin(b)
}

function ratio(a: RGBA, b: RGBA): number {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x)
  return (hi + 0.05) / (lo + 0.05)
}

/** fg on bg, where bg may be see-through: it sits on bg-canvas, as the page does. */
function pair(tokens: Map<string, string>, fg: string, bg: string): number {
  const ground = over(rgba(tokens, bg), rgba(tokens, 'bg-canvas'))
  return ratio(over(rgba(tokens, fg), ground), ground)
}

const SURFACES = ['bg-canvas', 'bg-surface', 'bg-raised', 'bg-sunken', 'bg-hover']
const TONES = ['ok', 'progress', 'waiting', 'error', 'neutral']

/** [foreground, background]: text, 4.5:1. */
const TEXT: [string, string][] = [
  ...['text-primary', 'text-secondary', 'text-muted'].flatMap((t) => SURFACES.map((s): [string, string] => [t, s])),
  // A selected row keeps its text primary or secondary (#487, decision 8).
  ['text-primary', 'bg-selected'],
  ['text-secondary', 'bg-selected'],
  ['action-primary-fg', 'action-primary-bg'],
  ['text-inverse', 'action-primary-bg'],
  ...['bg-canvas', 'bg-surface', 'bg-raised', 'bg-sunken', 'accent-bg'].map((s): [string, string] => ['accent-fg', s]),
  ...TONES.flatMap((t): [string, string][] => [
    [`status-${t}-fg`, `status-${t}-bg`],
    [`status-${t}-fg`, 'bg-surface'],
    [`status-${t}-fg`, 'bg-canvas'],
  ]),
  ...['agent', 'human'].flatMap((a): [string, string][] => [
    [`actor-${a}-fg`, `actor-${a}-bg`],
    [`actor-${a}-fg`, 'bg-surface'],
  ]),
  ['demo', 'demo-bg'],
  ...['c4-person', 'c4-system', 'c4-unit', 'c4-external'].flatMap((c): [string, string][] => [
    ['on-c4', c],
    ['on-c4-2', c],
    ['on-c4-3', c],
  ]),
]

/** [foreground, background]: boundaries and graphics, 3:1 (WCAG 1.4.11). */
const UI: [string, string][] = [
  ...['bg-canvas', 'bg-surface', 'bg-raised'].map((s): [string, string] => ['border-input', s]),
  ...['bg-canvas', 'bg-surface', 'bg-raised'].map((s): [string, string] => ['border-focus', s]),
  // The selected row's bar (R-012).
  ['accent-fg', 'bg-selected'],
  ['edge', 'canvas'],
]

describe.each(Object.entries(THEMES))('contrast in %s', (_, tokens) => {
  it.each(TEXT)('text %s on %s reaches 4.5:1', (fg, bg) => {
    expect(pair(tokens, fg, bg)).toBeGreaterThanOrEqual(4.5)
  })

  it.each(UI)('%s on %s reaches 3:1', (fg, bg) => {
    expect(pair(tokens, fg, bg)).toBeGreaterThanOrEqual(3)
  })
})

describe('the ratio', () => {
  it('is 21:1 for black on white and 1:1 for a colour on itself', () => {
    expect(ratio([0, 0, 0, 1], [255, 255, 255, 1])).toBeCloseTo(21, 5)
    expect(ratio([115, 125, 140, 1], [115, 125, 140, 1])).toBe(1)
  })

  it('matches the audit: text/muted on bg/surface is 5.79:1 in Dark (R-001)', () => {
    expect(pair(THEMES.Dark, 'text-muted', 'bg-surface')).toBeCloseTo(5.79, 1)
  })
})
