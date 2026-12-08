import { describe, expect, it } from 'vitest'
import type { NodeHealth } from '../k8s/health'
import { conditionLabel, drawable, hourPath, HOUR_MS, nodesUsage, rangeText, usageTone } from './factoryHealth'

const GiB = 2 ** 30

function node(name: string, over: Partial<NodeHealth> = {}): NodeHealth {
  return {
    name,
    ready: true,
    pressure: [],
    cpuAllocatableMilli: 8000,
    memoryAllocatableBytes: 32 * GiB,
    cpuMilli: 2000,
    memoryBytes: 8 * GiB,
    ...over,
  }
}

describe('usageTone: the R-041 thresholds (#492)', () => {
  it.each([
    [undefined, 'unknown'],
    [0, 'progress'],
    [0.84, 'progress'],
    [0.85, 'waiting'],
    [0.94, 'waiting'],
    [0.95, 'error'],
    [1.2, 'error'],
  ] as const)('%s is %s', (share, tone) => expect(usageTone(share)).toBe(tone))
})

describe('conditionLabel', () => {
  it.each([
    ['MemoryPressure', 'Memory pressure'],
    ['PIDPressure', 'PID pressure'],
    ['NetworkUnavailable', 'Network unavailable'],
  ])('%s is %s', (type, label) => expect(conditionLabel(type)).toBe(label))
})

describe('nodesUsage', () => {
  it('adds up the nodes with figures, and names the fullest of several', () => {
    const u = nodesUsage([
      node('a', { cpuMilli: 2000 }),
      node('b', { cpuMilli: 6000, memoryBytes: undefined }),
      node('c', { cpuMilli: undefined, memoryBytes: undefined }),
    ])
    expect(u.cpuMilli).toBe(8000)
    expect(u.cpuAllocatableMilli).toBe(16000)
    expect(u.memoryBytes).toBe(8 * GiB)
    expect(u.memoryAllocatableBytes).toBe(32 * GiB)
    expect(u.cpuFullest).toEqual({ node: 'b', share: 0.75 })
    expect(u.memoryFullest).toEqual({ node: 'a', share: 0.25 })
  })
  it('names no fullest on one node: it is the sum', () => expect(nodesUsage([node('a')]).cpuFullest).toBeUndefined())
  it('says nothing without figures', () =>
    expect(nodesUsage([node('a', { cpuMilli: undefined })]).cpuMilli).toBeUndefined())
})

describe('rangeText', () => {
  it('says the lowest and highest there is', () =>
    expect(rangeText([0.38, undefined, 0.84, 0.5], (v) => `${Math.round(v * 100)}%`)).toBe('range 38%–84% · last hour'))
  it('says nothing without values', () => expect(rangeText([undefined], String)).toBeUndefined())
})

describe('hourPath and drawable: a chart without data is not a flat line (#492)', () => {
  const now = 10 * HOUR_MS
  const at = (minutesAgo: number) => now - minutesAgo * 60_000
  it.each<[string, { t: number; v: number | undefined }[], string, boolean]>([
    ['no points', [], '', false],
    ['one point is not a line', [{ t: at(0), v: 0.5 }], 'M100.0,25.0', false],
    [
      'only gaps',
      [
        { t: at(1), v: undefined },
        { t: at(0), v: undefined },
      ],
      '',
      false,
    ],
    [
      'an hour, oldest left, newest right',
      [
        { t: at(60), v: 0 },
        { t: at(0), v: 1 },
      ],
      'M0.0,48.0L100.0,2.0',
      true,
    ],
    [
      'a gap breaks the line',
      [
        { t: at(60), v: 0.5 },
        { t: at(30), v: undefined },
        { t: at(0), v: 0.5 },
      ],
      'M0.0,25.0M100.0,25.0',
      true,
    ],
    [
      'a value over max is drawn at max',
      [
        { t: at(30), v: 3 },
        { t: at(0), v: 3 },
      ],
      'M50.0,2.0L100.0,2.0',
      true,
    ],
  ])('%s', (_, values, d, draw) => {
    expect(hourPath(values, now, 100, 50, 1)).toBe(d)
    expect(drawable(values)).toBe(draw)
  })
})
