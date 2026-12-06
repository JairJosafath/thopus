import { describe, expect, it } from 'vitest'
import { emptyStory } from '../k8s/sources'
import type { Problem, Session, Unit } from '../k8s/types'
import { demoStory } from '../demo/fixture'
import { problemGroups, sessionsOf, unitCards } from './units'

const problem = (name: string, spec: Partial<Problem['spec']> = {}, status?: Problem['status']): Problem => ({
  metadata: { name, namespace: 'shop' },
  spec,
  status,
})

const unit = (name: string, problemName: string, spec: Partial<Unit['spec']> = {}, status?: Unit['status']): Unit => ({
  metadata: { name, namespace: 'shop' },
  spec: { problemRef: { name: problemName }, type: 'service', gitProviderRef: { name: 'gitea' }, ...spec },
  status,
})

describe('problemGroups', () => {
  it('lists each Problem by title with its Units by title, then the Units whose Problem is missing (#499)', () => {
    const groups = problemGroups({
      problems: [
        problem('shop', { idea: 'A shop', displayName: 'Shop' }, { phase: 'Planned' }),
        problem('stock', { displayName: 'Stock', description: 'Counts stock' }),
      ],
      units: [
        unit('web', 'shop', { displayName: 'Web', uses: [{ unit: 'api', bundles: true }, { unit: 'auth' }] }),
        unit('api', 'shop', { displayName: 'API', connectorRefs: ['postgres'] }, { phase: 'Ready' }),
        unit('counter', 'stock'),
        unit('stray', 'gone'),
      ],
    })
    expect(groups.map((g) => [g.name, g.title, g.handWritten, g.phase?.label, g.units.map((u) => u.name)])).toEqual([
      ['shop', 'Shop', false, 'Planned', ['api', 'web']],
      ['stock', 'Stock', true, 'Hand-written', ['counter']],
      [undefined, 'Units without their Problem', false, undefined, ['stray']],
    ])
    const [api, web] = groups[0].units
    expect(api).toMatchObject({
      title: 'API',
      typeLabel: 'service',
      phase: 'Ready',
      connectors: ['postgres'],
      uses: [],
    })
    expect(web.uses).toEqual(['api (bundled)', 'auth'])
    expect(groups[1].description).toBe('Counts stock')
  })

  it('reads a Connector added after the scaffold from the Applied condition', () => {
    const orders = problemGroups(demoStory(Date.parse('2026-06-01T12:00:00Z')))
      .flatMap((g) => g.units)
      .find((u) => u.name === 'orders-api')!
    expect(orders.connectors).toEqual(['postgres', 'redis'])
    expect(orders.applied?.reason).toBe('AddedAfterScaffold')
  })

  it('has no group for an empty namespace', () => {
    expect(problemGroups(emptyStory('shop'))).toEqual([])
  })
})

describe('unitCards and sessionsOf', () => {
  const session = (name: string, unitName: string, phase?: 'Active' | 'Stale', beat?: string): Session => ({
    metadata: { name, namespace: 'shop' },
    spec: { unitRef: { name: unitName }, actor: 'agent' },
    status: phase ? { phase, lastHeartbeat: beat } : undefined,
  })

  it('gives each Unit its Sessions, Active first, then the latest heartbeat', () => {
    const sessions = [
      session('old', 'api', 'Stale', '2026-06-01T10:00:00Z'),
      session('now', 'api', 'Active', '2026-06-01T09:00:00Z'),
      session('other', 'web', 'Active'),
    ]
    expect(sessionsOf(sessions, 'api').map((s) => s.metadata.name)).toEqual(['now', 'old'])
    const cards = unitCards({ units: [unit('web', 'shop'), unit('api', 'shop')], sessions })
    expect(cards.map((c) => [c.name, c.sessions.length])).toEqual([
      ['api', 2],
      ['web', 1],
    ])
  })
})
