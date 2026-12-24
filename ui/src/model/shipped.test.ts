// What is live and what changed, for the idea owner (#573): a table from the
// demo fixture, then the cases it has none of.

import { describe, expect, it } from 'vitest'
import { demoStory } from '../demo/fixture'
import type { StoryData } from '../k8s/sources'
import { CHANGES_SHOWN, compareVersions, liveLine, liveReleases, shippedApps } from './shipped'

const NOW = Date.parse('2026-12-08T12:00:00Z')

function story(change?: (d: StoryData) => void): StoryData {
  const data = demoStory(NOW)
  change?.(data)
  return data
}

const problem = (d: StoryData, name: string) => d.problems.find((p) => p.metadata.name === name)!
const unit = (d: StoryData, name: string) => d.units.find((u) => u.metadata.name === name)!

describe('Shipped from the demo (#573)', () => {
  const d = story()
  const releases = liveReleases(problem(d, 'webshop'), d)

  it.each([
    // part, version, cut kept, places: [target, production, state, tone, open, next?, bug?], changes from, first change
    [
      'Orders API',
      'v0.2.0',
      true,
      [['staging', false, 'Reports trouble', 'error', 'See the release', undefined, 19]],
      'requests',
      'Let me order again what I bought last time',
    ],
    [
      'Orders API',
      'v0.1.0',
      false,
      [
        [
          'prod',
          true,
          'Healthy',
          'ok',
          'See the release',
          'v0.2.0 waits for a person’s approval to ship here',
          undefined,
        ],
      ],
      'none',
      undefined,
    ],
  ] as const)('%s %s', (part, version, cut, places, from, first) => {
    const r = releases.find((x) => x.version === version)!
    expect(r.partTitle).toBe(part)
    expect(Boolean(r.time)).toBe(cut)
    expect(r.places.map((p) => [p.target, p.production, p.state, p.tone, p.open, p.next, p.bug?.number])).toEqual(
      places,
    )
    expect(r.changes.from).toBe(from)
    expect(r.changes.items[0]?.title).toBe(first)
  })

  it('lists the live versions newest first: the one whose cut is kept before the older one', () => {
    expect(releases.map((r) => r.version)).toEqual(['v0.2.0', 'v0.1.0'])
  })

  it('links a version with no changes kept to its release page', () => {
    const old = releases.find((r) => r.version === 'v0.1.0')!
    expect(old.releaseUrl).toBe('https://github.com/webshop-co/orders-api/releases/tag/v0.1.0')
    expect(releases[0].releaseUrl).toContain('/webshop/orders-api/releases/tag/v0.2.0')
  })

  it('names who asked for a request filed in the release', () => {
    expect(releases[0].changes.items[0]).toMatchObject({ by: 'kim-shop', url: expect.stringContaining('/issues/7') })
  })

  it('puts the apps with something live first; the rest are not live yet', () => {
    const apps = shippedApps(d.problems, d)
    expect(apps[0].title).toBe('Webshop')
    expect(apps.filter((a) => a.releases.length).map((a) => a.title)).toEqual(['Webshop'])
    expect(apps.slice(1).every((a) => a.releases.length === 0)).toBe(true)
  })

  it('says a live version in one sentence for the app page, production and trouble named', () => {
    expect(releases.map(liveLine)).toEqual([
      'Orders API v0.2.0 runs on staging, where it reports trouble.',
      'Orders API v0.1.0 runs on prod (production).',
    ])
  })

  it('never says a kind name, a condition reason or a field', () => {
    const words = JSON.stringify(
      releases.map((r) => [r.partTitle, r.places.map((p) => [p.state, p.next, p.open]), liveLine(r)]),
    )
    expect(words).not.toMatch(/\b(Problems?|Units?|Tasks?|Crews?|DeployTargets?|WaitingForApproval|Degraded)\b/)
    expect(words).not.toMatch(/\b(spec|status)\.[a-z]/)
  })
})

describe('what changed, when no request names the release (#573)', () => {
  it('lists the issues merged before the cut, newest first, and counts the rest', () => {
    // Cut v0.2.0 after every merged Task of orders-api, and drop the request.
    const d = story((d) => {
      problem(d, 'webshop').status!.requests = []
      d.crews.find((c) => c.metadata.name === 'orders-api')!.status!.lastRelease!.time = new Date(NOW).toISOString()
    })
    const r = liveReleases(problem(d, 'webshop'), d).find((x) => x.version === 'v0.2.0')!
    expect(r.changes.from).toBe('issues')
    expect(r.changes.items.map((c) => c.title)).toEqual([
      'Refund an order through the payment provider',
      'Reorder a past order in one call',
      'List a customer’s past orders',
    ])
    expect(r.changes.items.length).toBeLessThanOrEqual(CHANGES_SHOWN)
    expect(r.changes.more).toBe(0)
  })

  it('keeps none merged after the cut: they ship in a later release', () => {
    // The demo's v0.2.0 was cut before orders-api's Tasks merged.
    const d = story((d) => {
      problem(d, 'webshop').status!.requests = []
    })
    const r = liveReleases(problem(d, 'webshop'), d).find((x) => x.version === 'v0.2.0')!
    expect(r.changes).toEqual({ from: 'none', items: [], more: 0 })
  })

  it('takes a request filed in the release only for the part its issues name', () => {
    const d = story((d) => {
      problem(d, 'webshop').status!.requests![0].issues = ['storefront#3']
    })
    const r = liveReleases(problem(d, 'webshop'), d).find((x) => x.version === 'v0.2.0')!
    expect(r.changes.from).toBe('none')
  })
})

describe('where a version runs (#573)', () => {
  it('shows nothing of a part none of whose deploys runs a version', () => {
    const d = story((d) => {
      for (const s of unit(d, 'orders-api').status!.deploys!) s.version = undefined
    })
    expect(liveReleases(problem(d, 'webshop'), d)).toEqual([])
    // It still ships somewhere: the app page says nothing is live yet.
    expect(shippedApps([problem(d, 'webshop')], d)[0].ships).toBe(true)
  })

  it('groups the places that run the same version', () => {
    const d = story((d) => {
      const prod = unit(d, 'orders-api').status!.deploys![1]
      Object.assign(prod, { version: 'v0.2.0', phase: 'Deployed', reason: 'Deployed', health: 'Healthy' })
    })
    const releases = liveReleases(problem(d, 'webshop'), d)
    expect(releases).toHaveLength(1)
    expect(releases[0].places.map((p) => p.target)).toEqual(['staging', 'prod'])
    expect(liveLine(releases[0])).toBe(
      'Orders API v0.2.0 runs on staging, where it reports trouble and prod (production).',
    )
  })

  it.each([
    ['Deploying', undefined, 'v0.3.0 is on its way', 'progress'],
    ['Failed', undefined, 'v0.3.0 failed to ship here', 'error'],
    ['Waiting', 'WaitingForApproval', 'v0.3.0 waits for a person’s approval to ship here', 'waiting'],
    ['Waiting', 'WaitingForPrevious', 'v0.3.0 comes next', 'waiting'],
  ] as const)('says what comes next where a newer version is %s (%s)', (phase, reason, next, tone) => {
    const d = story((d) => {
      Object.assign(unit(d, 'orders-api').status!.deploys![0], { phase, reason, wantedVersion: 'v0.3.0' })
    })
    const staging = liveReleases(problem(d, 'webshop'), d)[0].places[0]
    expect([staging.next, staging.nextTone]).toEqual([next, tone])
  })

  it('opens the app where the target is a deploy tool, and the release where it is a Git host', () => {
    const d = story((d) => {
      d.deployTargets[0].spec = { argoCD: { destination: { namespace: 'orders' } } } as never
    })
    const [staging] = liveReleases(problem(d, 'webshop'), d)[0].places
    expect(staging.open).toBe('Open the app')
  })

  it('keeps no bug filed for an earlier version', () => {
    const d = story((d) => {
      unit(d, 'orders-api').status!.deploys![0].issue!.version = 'v0.1.9'
    })
    expect(liveReleases(problem(d, 'webshop'), d)[0].places[0].bug).toBeUndefined()
  })
})

describe('compareVersions (#573)', () => {
  it.each([
    ['v0.10.0', 'v0.9.0', 1],
    ['v1.0.0', 'v1.0.0', 0],
    ['v0.2', 'v0.2.1', -1],
  ])('%s against %s', (a, b, sign) => {
    expect(Math.sign(compareVersions(a, b))).toBe(sign)
  })
})
