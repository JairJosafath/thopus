import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { demoStory } from '../../demo/fixture'
import type { Task } from '../../k8s/types'
import {
  benchmarkRoleTables,
  benchmarkRuns,
  describeBenchmarkRate,
  describeMedian,
  formatFirstTurn,
  formatMinutes,
  variantCost,
  variantMinutes,
} from '../../model/benchmark'
import { formatTokens } from '../../model/problem'
import { BenchmarkPage } from './BenchmarkPage'

const text = (html: string) =>
  html
    .replace(/<[^>]+>/g, ' ')
    .replace(/&#x27;/g, "'")
    .replace(/\s+/g, ' ')

const story = demoStory(Date.parse('2026-10-16T04:00:00Z'))
const bench = story.benchmarks[0]
const approaches = story.benchmarks.find((b) => b.metadata.name === 'implementer-approaches')
if (!approaches) throw new Error('the demo has no approaches Benchmark')

describe('A Benchmark’s page (measure-and-improve, step 7)', () => {
  // The links read the page's address.
  beforeEach(() => vi.stubGlobal('window', { location: { pathname: '/', search: '', hash: '' } }))

  it('says a rate with its interval, and a dash with none finished', () => {
    expect(describeBenchmarkRate({ of: 6, percent: 67, low: 30, high: 90 })).toBe('67% (4 of 6; 30 to 90%)')
    expect(describeBenchmarkRate({})).toBe('–')
    expect(describeBenchmarkRate(undefined)).toBe('–')
  })

  it('lists its runs in the order it made them, and no one else’s', () => {
    const run = (name: string, variant: string, goal: number, repetition: number, of = bench.metadata.name): Task => ({
      metadata: { name, namespace: bench.metadata.namespace },
      spec: {
        unitRef: { name: 'orders-api' },
        agentRef: { name: 'claude-implementer' },
        goal: 'x',
        benchmark: { benchmarkRef: { name: of }, variant, goal, repetition, base: bench.spec.base },
      },
    })
    const runs = benchmarkRuns(bench, [
      run('b-r2', 'implementer', 0, 2),
      run('a-r1', 'reviewer-model', 1, 1),
      run('other', 'implementer', 0, 1, 'another'),
      run('c-r1', 'implementer', 0, 1),
    ])
    expect(runs.map((t) => t.metadata.name)).toEqual(['c-r1', 'a-r1', 'b-r2'])
  })

  it('shows what it found: the comparison, each variant with its intervals, and its Scorers by variant', () => {
    const html = renderToStaticMarkup(createElement(BenchmarkPage, { bench, tasks: story.tasks }))
    expect(text(html)).toContain('No clear difference at 12 finished runs')
    const rows = [...html.matchAll(/<tr><th scope="row">(.*?)<\/tr>/g)].map((m) => text(m[1]).trim())
    expect(rows).toEqual([
      // A status from before intervals (#557): its superseded medians, no interval and no tokens.
      'implementer 6 of 6 67% (4 of 6; 30 to 90%) 1.8 31 min $1.42 –',
      'reviewer-model 6 of 6 83% (5 of 6; 44 to 97%) 1.3 26 min $2.31 –',
    ])
    expect(text(html)).toContain(
      'The change has a test that fails without it. (tests-and-why) 83% (5 of 6; 44 to 97%) 100% (5 of 5; 57 to 100%), 1 unclear',
    )
    expect(text(html)).toContain('2 goals × 2 variants × 3 repetitions, 2 at a time')
  })

  it('prints its budget as it prints its cost, with two decimals (#168)', () => {
    // The cell itself, not what stands around it: static markup joins its text nodes.
    const spent = (b: typeof bench) =>
      renderToStaticMarkup(createElement(BenchmarkPage, { bench: b, tasks: [] })).match(
        /<dt>Spent<\/dt><dd>(.*?)<\/dd>/,
      )?.[1]
    expect(spent(bench)).toBe('$21.48 of $30.00')
    // At its cap the two amounts read the same.
    expect(spent({ ...bench, status: { ...bench.status, costMilliUSD: 30_000 } })).toBe('$30.00 of $30.00')
  })

  // #558: the harness-choice plan's step 10.
  it('says a median with its interval, the whole range below six, and a dash with none', () => {
    expect(describeMedian({ of: 6, median: 29, low: 21, high: 41 }, formatMinutes)).toBe(
      '29 min (21 min to 41 min, of 6)',
    )
    expect(describeMedian({ of: 4, median: 14_300, low: 13_800, high: 15_100 }, formatFirstTurn)).toBe(
      '14,300 (13,800 to 15,100, the whole range of 4)',
    )
    expect(describeMedian({}, formatTokens)).toBe('–')
    expect(describeMedian(undefined, formatTokens)).toBe('–')
    // The superseded medians stand in for a status from before intervals, and the new fields win.
    expect(variantMinutes({ name: 'a', medianMinutes: 31 })).toBe('31 min')
    expect(variantCost({ name: 'a', medianCostMilliUSD: 1_420 })).toBe('$1.42')
    expect(variantMinutes({ name: 'a' })).toBe('–')
    expect(
      variantCost({
        name: 'a',
        medianCostMilliUSD: 1_200,
        costMilliUSD: { of: 6, median: 1_200, low: 980, high: 1_950 },
      }),
    ).toBe('$1.20 ($0.98 to $1.95, of 6)')
  })

  it('tables each role by variant, in the order a Task runs them, with what each ran on', () => {
    const tables = benchmarkRoleTables(approaches.status?.variants ?? [])
    expect(tables.map((t) => t.label)).toEqual(['Implementer', 'Reviewer'])
    expect(tables[0].rows).toEqual([
      {
        variant: 'default',
        ranOn: 'claude-implementer: claude-code · claude-sonnet-5-5',
        runs: 8,
        firstTurn: '31,500 (30,900 to 32,600, of 8)',
        overhead: 'about 28,800',
        tokens: '1.7M (1.4M to 2.3M, of 8)',
      },
      {
        variant: 'lean',
        ranOn: 'implementer-lean: claude-code · claude-sonnet-5-5 · lean',
        runs: 7,
        firstTurn: '14,300 (13,800 to 15,100, of 7)',
        overhead: 'about 8,700',
        tokens: '1.3M (1M to 1.8M, of 7)',
      },
    ])
    // A role no variant ran has no table; one the page doesn't know comes after, by name; no first turn, no overhead.
    const odd = benchmarkRoleTables([{ name: 'a', roles: [{ role: 'plan', runs: 1 }] }])
    expect(odd.map((t) => [t.label, t.rows[0].ranOn, t.rows[0].firstTurn, t.rows[0].overhead])).toEqual([
      ['plan', 'not recorded', '–', '–'],
    ])
  })

  it('shows a default and a lean variant: quality, minutes, cost and tokens, and each role’s first turn', () => {
    const html = renderToStaticMarkup(createElement(BenchmarkPage, { bench: approaches, tasks: story.tasks }))
    const rows = [...html.matchAll(/<tr><th scope="row">(.*?)<\/tr>/g)].map((m) => text(m[1]).trim())
    expect(rows).toEqual([
      'default 6 of 6 83% (5 of 6; 44 to 97%) 1.3 29 min (21 min to 41 min, of 6) $1.51 ($1.28 to $2.43, of 6) 2.3M (1.9M to 3.4M, of 6)',
      'lean 6 of 6 83% (5 of 6; 44 to 97%) 1.2 26 min (19 min to 38 min, of 6) $1.20 ($0.98 to $1.95, of 6) 1.6M (1.3M to 2.5M, of 6)',
      'default claude-implementer: claude-code · claude-sonnet-5-5 8 31,500 (30,900 to 32,600, of 8) about 28,800 1.7M (1.4M to 2.3M, of 8)',
      'lean implementer-lean: claude-code · claude-sonnet-5-5 · lean 7 14,300 (13,800 to 15,100, of 7) about 8,700 1.3M (1M to 1.8M, of 7)',
      'default claude-reviewer: claude-code · claude-opus-5-5 8 29,700 (29,300 to 30,400, of 8) about 28,100 438k (360k to 520k, of 8)',
      'lean reviewer-lean: claude-code · claude-opus-5-5 · lean 7 11,800 (11,500 to 12,300, of 7) about 8,000 305k (250k to 372k, of 7)',
    ])
    expect(text(html)).toContain('Each role’s context')
    expect(text(html)).toContain(
      'The change has a test that fails without it. (tests-and-why) 83% (5 of 6; 44 to 97%) 83% (5 of 6; 44 to 97%)',
    )
    expect(text(html)).toContain("implement's first turn: lean")
  })

  it('has no role table for a status that reports no roles', () => {
    const html = renderToStaticMarkup(createElement(BenchmarkPage, { bench, tasks: [] }))
    expect(text(html)).not.toContain('Each role’s context')
  })
})
