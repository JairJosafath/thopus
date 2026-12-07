import { describe, expect, it } from 'vitest'
import type { Problem, Session, Unit } from '../k8s/types'
import { demoStory } from '../demo/fixture'
import { repositoryGroups, sessionsOf } from './units'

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

const session = (name: string, unitName: string, phase?: 'Active' | 'Stale', beat?: string): Session => ({
  metadata: { name, namespace: 'shop' },
  spec: { unitRef: { name: unitName }, actor: 'agent' },
  status: phase ? { phase, lastHeartbeat: beat } : undefined,
})

describe('repositoryGroups', () => {
  it("groups a Problem's Units by the repository they share, the root first, then by folder (#505)", () => {
    const shop = problem('shop', {}, { context: [{ kind: 'Concept', name: 'cart', units: ['orders', 'orders'] }] })
    const groups = repositoryGroups(
      shop,
      [
        unit('worker', 'shop', { place: { repository: 'shop', path: 'worker' } }),
        unit('orders', 'shop', { place: { repository: 'shop', path: 'orders' }, uses: [{ unit: 'web' }] }),
        unit('web', 'shop', { displayName: 'Storefront', uses: [{ unit: 'orders', bundles: true }, { unit: 'tax' }] }),
        unit('other', 'elsewhere'),
      ],
      [session('a', 'web', 'Active'), session('b', 'web', 'Stale')],
    )
    expect(groups.map((g) => [g.repository, g.units.map((u) => `${u.path}:${u.name}`)])).toEqual([
      ['shop', ['orders:orders', 'worker:worker']],
      ['web', [':web']],
    ])
    const web = groups[1].units[0]
    expect(web.title).toBe('Storefront')
    expect(web.uses).toEqual([
      { unit: 'orders', bundles: true, inProblem: true },
      { unit: 'tax', bundles: false, inProblem: false },
    ])
    expect(web.usedBy).toEqual(['orders'])
    expect(web.working).toBe(1)
    expect(groups[0].units[0].inContext).toBe(1)
    expect(groups[0].units[0].usedBy).toEqual(['web'])
  })

  it('has nothing for a Problem without Units', () => {
    expect(repositoryGroups(problem('shop'), [unit('other', 'elsewhere')])).toEqual([])
  })

  it("groups the demo's webshop: its Python units share a repository", () => {
    const data = demoStory(Date.parse('2026-06-01T12:00:00Z'))
    const webshop = data.problems.find((p) => p.metadata.name === 'webshop')!
    const groups = repositoryGroups(webshop, data.units, data.sessions)
    expect(groups[0].repository).toBe('webshop')
    expect(groups[0].units.length).toBeGreaterThan(1)
  })
})

describe('sessionsOf', () => {
  it('gives a Unit its Sessions, Active first, then the latest heartbeat', () => {
    const sessions = [
      session('old', 'api', 'Stale', '2026-06-01T10:00:00Z'),
      session('now', 'api', 'Active', '2026-06-01T09:00:00Z'),
      session('other', 'web', 'Active'),
    ]
    expect(sessionsOf(sessions, 'api').map((s) => s.metadata.name)).toEqual(['now', 'old'])
  })
})
