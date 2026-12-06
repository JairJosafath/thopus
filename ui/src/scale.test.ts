// Gaps and corner radii stay on the Foundations' scale (the UX review's
// R-018, #496): every gap and border-radius in the app's CSS is a --space-* or
// --radius-* token, or a pixel value that is one of their steps, so a screen
// can't drift to a 10px gap or a 3px corner the Figma file doesn't have.

import { describe, expect, it } from 'vitest'

const sheets = import.meta.glob(['./**/*.css', '!./theme.css'], { query: '?raw', import: 'default', eager: true })

const SPACE = new Set([0, 2, 4, 6, 8, 12, 16, 20, 24, 32, 40, 48, 64])
const RADIUS = new Set([0, 4, 6, 8, 12, 16, 999])

/** Each gap or radius declaration whose value leaves the scale, as "file:line value". */
function offScale(file: string, css: string): string[] {
  const out: string[] = []
  css.split('\n').forEach((line, i) => {
    const m = line.match(/^\s*(gap|row-gap|column-gap|border-radius)\s*:\s*([^;]+);/)
    if (!m) return
    const steps = m[1] === 'border-radius' ? RADIUS : SPACE
    for (const part of m[2].trim().split(/\s+/)) {
      if (/^var\(--(space|radius)-[a-z0-9]+\)$/.test(part) || part === '0' || part === 'inherit' || part === '50%')
        continue
      const px = part.match(/^(\d+)px$/)
      if (px && steps.has(Number(px[1]))) continue
      out.push(`${file}:${i + 1} ${m[1]}: ${m[2].trim()}`)
    }
  })
  return out
}

describe('gaps and radii', () => {
  it('reads the app’s stylesheets', () => {
    expect(Object.keys(sheets).length).toBeGreaterThan(10)
  })

  it.each(Object.entries(sheets))('%s keeps every gap and radius on the scale', (file, css) => {
    expect(offScale(file, css as string)).toEqual([])
  })

  it('catches a 10px gap and a 3px corner (#496)', () => {
    expect(offScale('x.css', '.a {\n  gap: 10px;\n  border-radius: 3px;\n  gap: var(--space-12);\n}')).toEqual([
      'x.css:2 gap: 10px',
      'x.css:3 border-radius: 3px',
    ])
  })
})
