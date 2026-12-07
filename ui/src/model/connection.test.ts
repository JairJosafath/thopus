import { describe, expect, it } from 'vitest'
import { connectionLook, OFFLINE_AFTER_MS } from './connection'

const NOW = new Date(2026, 5, 1, 14, 30).getTime()
const LOST = new Date(2026, 5, 1, 14, 2).getTime()

describe('connectionLook (#496, R-044)', () => {
  it.each([
    ['demo', undefined, NOW, 'demo', 'Demo data'],
    ['live', undefined, NOW, 'live', 'Live'],
    ['connecting', undefined, NOW, 'connecting', 'Connecting…'],
    // A short loss: still trying.
    ['reconnecting', NOW - 5_000, NOW, 'reconnecting', 'Reconnecting…'],
    ['reconnecting', undefined, NOW, 'reconnecting', 'Reconnecting…'],
    // Gone a minute or more: offline, since when.
    ['reconnecting', NOW - OFFLINE_AFTER_MS, NOW, 'offline', `Offline since 14:29`],
    ['reconnecting', LOST, NOW, 'offline', 'Offline since 14:02'],
  ] as const)('%s, lost at %s: %s says "%s"', (phase, lostAt, now, tone, label) => {
    const look = connectionLook(phase, lostAt, now)
    expect(look.tone).toBe(tone)
    expect(look.label).toBe(label)
  })

  it('says why an offline page may be stale', () => {
    expect(connectionLook('reconnecting', LOST, NOW).title).toMatch(/14:02.*out of date/)
  })
})
