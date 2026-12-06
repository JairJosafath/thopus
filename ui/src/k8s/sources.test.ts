import { describe, expect, it } from 'vitest'
import {
  combineConnection,
  lostSince,
  mergeConnections,
  troublesOf,
  readOf,
  unreadOf,
  type Connection,
} from './sources'
import { ApiError, type WatchState } from './watch'

const state = (loaded: boolean, error?: Error): WatchState<unknown> => ({ items: [], phase: 'live', loaded, error })
const live: WatchState<unknown> = { items: [], phase: 'live', loaded: true }
const refused: WatchState<unknown> = {
  items: [],
  phase: 'connecting',
  loaded: false,
  error: new ApiError(403, 'standards.factory.thopus.io is forbidden'),
}

describe('combineConnection', () => {
  it('is loaded with the required lists, and settled only once the optional ones loaded or failed', () => {
    const waiting = combineConnection([
      { what: 'tasks', state: state(true) },
      { what: 'problems', state: state(false), optional: true },
    ])
    expect([waiting.loaded, waiting.settled]).toEqual([true, false])
    const failed = combineConnection([
      { what: 'tasks', state: state(true) },
      { what: 'problems', state: state(false, new Error('forbidden')), optional: true },
    ])
    expect([failed.loaded, failed.settled, failed.troubles]).toEqual([true, true, []])
  })

  it('keeps a refused optional read for its panel, and raises no banner for it', () => {
    const c = combineConnection([
      { what: 'units', state: live },
      { what: 'standards', state: refused, optional: true, resource: 'standards' },
    ])
    expect(c.phase).toBe('live')
    expect(c.troubles).toEqual([])
    expect(unreadOf(c, 'standards')).toEqual({
      what: 'standards',
      message: 'standards.factory.thopus.io is forbidden',
      code: 403,
      resource: 'standards',
    })
    expect(unreadOf(c, 'computes')).toBeUndefined()
  })

  it('raises a refused required read as a trouble', () => {
    const c = combineConnection([{ what: 'units', state: refused, resource: 'units' }])
    expect(c.troubles.map((p) => p.code)).toEqual([403])
    expect(c.unread).toEqual([])
  })
})

describe('combineConnection warnings', () => {
  it('collects what the API server warned on each list, each once (#1618)', () => {
    const deprecated = 'factory.thopus.io/v1alpha1 is deprecated since v0.30.0; use factory.thopus.io/v1beta1.'
    const warned: WatchState<unknown> = { ...live, warning: deprecated }
    const c = combineConnection([
      { what: 'units', state: warned, resource: 'units' },
      { what: 'people', state: warned, resource: 'people' },
      { what: 'tasks', state: live, resource: 'tasks' },
    ])
    expect(c.warnings).toEqual([deprecated])
    expect(c.troubles).toEqual([])
    expect(c.phase).toBe('live')
    expect(combineConnection([{ what: 'tasks', state: live }]).warnings).toEqual([])
  })
})

describe('mergeConnections', () => {
  it('keeps both sources’ warnings, each once (#1618)', () => {
    const w = (text: string) => combineConnection([{ what: 'x', state: { ...live, warning: text } }])
    expect(mergeConnections(w('a'), w('a')).warnings).toEqual(['a'])
    expect(mergeConnections(w('a'), w('b')).warnings).toEqual(['a', 'b'])
  })

  it('keeps both sources’ unread kinds', () => {
    const a = combineConnection([{ what: 'standards', state: refused, optional: true, resource: 'standards' }])
    const b = combineConnection([{ what: 'computes', state: refused, optional: true, resource: 'computes' }])
    expect(
      mergeConnections(a, b)
        .unread?.map((p) => p.resource)
        .sort(),
    ).toEqual(['computes', 'standards'])
  })
})

describe('troublesOf', () => {
  it('finds the failed reads, required or optional, of the kinds a panel shows', () => {
    const c = combineConnection([
      { what: 'units', state: refused, resource: 'units' },
      { what: 'standards', state: refused, optional: true, resource: 'standards' },
      { what: 'tasks', state: live, resource: 'tasks' },
    ])
    expect(troublesOf(c, 'units', 'standards').map((p) => p.what)).toEqual(['units', 'standards'])
    expect(troublesOf(c, 'tasks')).toEqual([])
  })
})

describe('readOf', () => {
  it('is true for kinds whose lists loaded or failed, while another still loads', () => {
    const c = combineConnection([
      { what: 'units', state: live, resource: 'units' },
      { what: 'sessions', state: refused, resource: 'sessions' },
      { what: 'tasks', state: state(false), resource: 'tasks' },
    ])
    expect(c.loaded).toBe(false)
    expect(readOf(c, 'units', 'sessions')).toBe(true)
    expect(readOf(c, 'units', 'tasks')).toBe(false)
  })

  it('falls back to loaded where the source says nothing of its lists', () => {
    expect(readOf({ phase: 'demo', loaded: true, troubles: [] }, 'tasks')).toBe(true)
    expect(readOf({ phase: 'connecting', loaded: false, troubles: [] }, 'tasks')).toBe(false)
  })
})

describe('when the connection was lost (#496, R-044)', () => {
  const conn = (phase: Connection['phase'], lostAt?: number): Connection => ({
    phase,
    loaded: true,
    troubles: [],
    lostAt,
  })

  it('starts the loss at the first reconnecting snapshot and keeps it while it lasts', () => {
    expect(lostSince('reconnecting', conn('live'), 100)).toBe(100)
    expect(lostSince('reconnecting', conn('reconnecting', 100), 500)).toBe(100)
  })

  it('forgets it once the page is live again, or before it ever loaded', () => {
    expect(lostSince('live', conn('reconnecting', 100), 500)).toBeUndefined()
    expect(lostSince('connecting', conn('connecting'), 500)).toBeUndefined()
  })

  it('takes the earlier loss of two sources', () => {
    expect(mergeConnections(conn('reconnecting', 300), conn('reconnecting', 100)).lostAt).toBe(100)
    expect(mergeConnections(conn('live'), conn('reconnecting', 300)).lostAt).toBe(300)
    expect(mergeConnections(conn('live'), conn('live')).lostAt).toBeUndefined()
  })
})
