// The tokens in theme.css agree with the Figma file's Foundations (#485,
// docs/plans/done/ui-overhaul.md): each semantic colour resolves, in Light and in
// Dark, to the value the Figma "Color" collection gives it, and spacing and
// radius have Figma's steps. FIGMA below is copied from the file's variables.

import { describe, expect, it } from 'vitest'
import themeCss from './theme.css?raw'

const FIGMA: Record<string, [light: string, dark: string]> = {
  'bg-canvas': ['#f6f7f9', '#0e1013'],
  'bg-surface': ['#ffffff', '#15181d'],
  'bg-raised': ['#ffffff', '#1c2027'],
  'bg-sunken': ['#edeff3', '#08090b'],
  'bg-hover': ['#edeff3', '#1c2027'],
  'bg-selected': ['#dde1e7', '#262b33'],
  'border-subtle': ['#edeff3', '#1c2027'],
  'border-default': ['#dde1e7', '#262b33'],
  'border-strong': ['#c4cad3', '#3a414c'],
  'border-input': ['#737d8c', '#737d8c'],
  'border-focus': ['#1d4ed8', '#6ea8ff'],
  'text-primary': ['#15181d', '#f6f7f9'],
  'text-secondary': ['#555e6c', '#c4cad3'],
  'text-muted': ['#5f6876', '#8a94a2'],
  'text-inverse': ['#ffffff', '#0e1013'],
  'action-primary-bg': ['#15181d', '#f6f7f9'],
  'action-primary-fg': ['#ffffff', '#0e1013'],
  'accent-fg': ['#1d4ed8', '#6ea8ff'],
  'accent-bg': ['#eaf2ff', '#142238'],
  'status-ok-fg': ['#166534', '#4ade80'],
  'status-ok-bg': ['#e7f8ee', '#10261a'],
  'status-progress-fg': ['#1d4ed8', '#6ea8ff'],
  'status-progress-bg': ['#eaf2ff', '#142238'],
  'status-waiting-fg': ['#a15c07', '#fbbf24'],
  'status-waiting-bg': ['#fef5dc', '#2a2010'],
  'status-error-fg': ['#b91c1c', '#f87171'],
  'status-error-bg': ['#fdecec', '#2c1517'],
  'status-neutral-fg': ['#555e6c', '#9aa3b0'],
  'status-neutral-bg': ['#edeff3', '#1c2027'],
  'actor-agent-fg': ['#6d28d9', '#c4b5fd'],
  'actor-agent-bg': ['#f1ecff', '#211a38'],
  'actor-human-fg': ['#0f766e', '#5eead4'],
  'actor-human-bg': ['#ddf8f3', '#0f2624'],
}

const SPACE = [0, 2, 4, 6, 8, 12, 16, 20, 24, 32, 40, 48, 64]
const RADIUS: Record<string, number> = { none: 0, xs: 4, sm: 6, md: 8, lg: 12, xl: 16, full: 999 }

/** The declarations of the first block that opens with `opener`. */
function block(opener: string): Map<string, string> {
  const at = themeCss.indexOf(opener)
  expect(at, opener).toBeGreaterThan(-1)
  const body = themeCss.slice(at + opener.length, themeCss.indexOf('\n}', at))
  const out = new Map<string, string>()
  for (const m of body.replace(/\/\*[\s\S]*?\*\//g, '').matchAll(/(--[a-z0-9-]+):\s*([^;]+);/g))
    out.set(m[1], m[2].trim())
  return out
}

const light = block(':root {')
const dark = new Map([...light, ...block(":root[data-theme='dark'] {")])

function resolve(tokens: Map<string, string>, name: string, depth = 0): string {
  const v = tokens.get(`--${name}`)
  expect(v, `--${name}`).toBeDefined()
  const ref = v!.match(/^var\(--([a-z0-9-]+)\)$/)
  if (ref && depth < 5) return resolve(tokens, ref[1], depth + 1)
  return v!.toLowerCase()
}

describe('the Foundations colours', () => {
  it.each(Object.entries(FIGMA))('%s is Figma’s in Light and Dark', (name, [l, d]) => {
    expect(resolve(light, name)).toBe(l)
    expect(resolve(dark, name)).toBe(d)
  })

  it('the system Dark block holds the same tokens as the chosen one', () => {
    const system = block(":root:not([data-theme='light']) {")
    expect(system).toEqual(block(":root[data-theme='dark'] {"))
  })

  it('no component reads a primitive: every semantic token is defined in Light and Dark', () => {
    const darkOwn = block(":root[data-theme='dark'] {")
    for (const name of Object.keys(FIGMA)) {
      expect(light.has(`--${name}`), name).toBe(true)
      // border-focus follows accent-fg, so it needs no Dark value of its own.
      if (name !== 'border-focus') expect(darkOwn.has(`--${name}`), name).toBe(true)
    }
  })
})

describe('spacing and radius', () => {
  it.each(SPACE)('--space-%i is %ipx', (n) => {
    expect(light.get(`--space-${n}`)).toBe(n ? `${n}px` : '0')
  })

  it.each(Object.entries(RADIUS))('--radius-%s is %ipx', (name, px) => {
    expect(light.get(`--radius-${name}`)).toBe(px ? `${px}px` : '0')
  })
})

describe('the type scale', () => {
  const STYLES: [string, string, string | undefined][] = [
    ['display', '600 32px/40px var(--font)', '-0.02em'],
    ['title-l', '600 22px/30px var(--font)', '-0.015em'],
    ['title-m', '600 17px/24px var(--font)', '-0.01em'],
    ['title-s', '600 14px/20px var(--font)', '-0.005em'],
    ['body-m', '400 14px/20px var(--font)', undefined],
    ['body-m-strong', '500 14px/20px var(--font)', undefined],
    ['body-s', '400 13px/18px var(--font)', undefined],
    ['body-s-strong', '500 13px/18px var(--font)', undefined],
    ['caption', '500 12px/16px var(--font)', undefined],
    ['overline', '600 11px/14px var(--font)', '0.06em'],
    ['metric', '600 28px/32px var(--font)', '-0.02em'],
    ['mono-m', '400 13px/20px var(--mono)', undefined],
    ['mono-s', '400 12px/16px var(--mono)', undefined],
    ['mono-s-strong', '500 12px/16px var(--mono)', undefined],
  ]

  it.each(STYLES)('%s is "%s", tracking %s', (name, font, tracking) => {
    expect(light.get(`--type-${name}`)).toBe(font)
    expect(light.get(`--type-${name}-tracking`)).toBe(tracking)
  })
})
