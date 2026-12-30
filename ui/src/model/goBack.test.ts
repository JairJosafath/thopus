import { describe, expect, it } from 'vitest'
import type { DeployTarget, Unit, UnitDeploy, UnitDeployStatus } from '../k8s/types'
import { deploysOf, type DeployRow } from './deploys'
import { canGoBack, earlierVersions, firstBack, nextOf, versionPatch, waitingWith, whyNotBack } from './goBack'

const env = (name: string, spec: object) => ({ metadata: { name }, spec }) as unknown as DeployTarget
const cluster = (name: string, spec: object = {}) =>
  env(name, { argoCD: { destination: { namespace: name } }, ...spec })
const prod = cluster('prod', { tier: 'production' })
const rowsOf = (deploy: UnitDeploy[], deploys: Partial<UnitDeployStatus>[]): DeployRow[] =>
  deploysOf({ metadata: { name: 'api' }, spec: { deploy }, status: { deploys } } as unknown as Unit)
const row = (status: Partial<UnitDeployStatus>, entry: Partial<UnitDeploy> = {}): DeployRow =>
  rowsOf([{ target: 'prod', ...entry }], [{ target: 'prod', ...status }])[0]
const before = ['v0.3.1', 'v0.3.0']

describe('what a place can go back to (#994)', () => {
  it('stands where something runs, not on a page of releases', () => {
    const ran = row({ version: 'v0.4.0', phase: 'Deployed', before })
    const aws = env('prod', { cloudFormation: { region: 'eu-west-1' } })
    expect([prod, aws].map((t) => canGoBack(ran, [t]))).toEqual([true, true])
    const pages = [env('prod', { github: { repository: 'a/b' } }), env('prod', { gitlab: { project: 'a/b' } })]
    expect(pages.map((t) => canGoBack(ran, [t]))).toEqual([false, false])
    expect(canGoBack(ran, [])).toBe(false)
    expect(canGoBack(row({ phase: 'Failed', wantedVersion: 'v0.1.0' }), [prod])).toBe(false)
    expect(canGoBack(rowsOf([], [{ target: 'prod', version: 'v1', before }])[0], [prod])).toBe(false)
  })

  it.each<[string, Partial<UnitDeployStatus>, string[], string | undefined]>([
    [
      'a version that arrived',
      { version: 'v0.4.0', wantedVersion: 'v0.4.0', phase: 'Deployed', before },
      before,
      'v0.3.1',
    ],
    [
      'one that failed: what ran until now is first',
      { version: 'v0.4.0', wantedVersion: 'v0.5.0', phase: 'Failed', before },
      ['v0.4.0', ...before],
      'v0.4.0',
    ],
    [
      'one on its way',
      { version: 'v0.4.0', wantedVersion: 'v0.5.0', phase: 'Deploying', before },
      ['v0.4.0', ...before],
      'v0.4.0',
    ],
    [
      'one that waits: the running one stays, so it is no choice',
      { version: 'v0.4.0', wantedVersion: 'v0.5.0', phase: 'Waiting', before },
      before,
      'v0.3.1',
    ],
    [
      'after going back: the newer one is a choice, but not the first',
      { version: 'v0.3.1', wantedVersion: 'v0.3.1', phase: 'Deployed', before: ['v0.4.0', 'v0.3.0'] },
      ['v0.4.0', 'v0.3.0'],
      'v0.3.0',
    ],
    ['nothing known', { version: 'v0.4.0', wantedVersion: 'v0.4.0', phase: 'Deployed' }, [], undefined],
  ])('%s', (_, status, versions, first) => {
    expect(earlierVersions(row(status))).toEqual(versions)
    expect(firstBack(row(status))).toBe(first)
  })

  it('takes an older version typed by hand, and says why not another', () => {
    const now = row({ version: 'v0.4.0', phase: 'Deployed', before }, { version: 'v0.2.0' })
    expect(whyNotBack('v0.1.9', now)).toBeUndefined()
    expect(whyNotBack('v0.3.1', now)).toBeUndefined()
    expect(whyNotBack('v0.5.0', now)).toMatch(/newer than what ran there/)
    expect(whyNotBack('v0.4.0', now)).toMatch(/runs there now/)
    expect(whyNotBack('v0.2.0', now)).toMatch(/kept on v0.2.0 already/)
    for (const v of ['v 1', '-v1', 'v1/2', 'v'.repeat(129)]) expect(whyNotBack(v, now)).toMatch(/as the release/)
  })

  it('names the places after it, but not one that is kept itself', () => {
    const rows = rowsOf(
      [
        { target: 'staging' },
        { target: 'prod', after: 'staging' },
        { target: 'eu', after: 'prod' },
        { target: 'us', after: 'staging', version: 'v1' },
      ],
      [],
    )
    expect(waitingWith('staging', rows)).toEqual(['prod', 'eu'])
    expect(waitingWith('eu', rows)).toEqual([])
  })
})

describe('following new versions again (#994)', () => {
  const kept: UnitDeploy = { target: 'prod', version: 'v0.3.1', approved: 'v0.3.1' }
  const at = { target: 'prod', version: 'v0.3.1', phase: 'Deployed', before: ['v0.4.0'] } as UnitDeployStatus
  const next = (entry: UnitDeploy, target: DeployTarget, staging?: Partial<UnitDeployStatus>, newest = 'v0.4.0') => {
    const rows = rowsOf([{ target: 'staging' }, entry], [{ target: 'staging', ...staging }, at])
    return nextOf(rows[1], rows, target, newest)
  }
  it('asks for a yes in production: going back approved only the older version', () => {
    expect(next(kept, prod)).toEqual({ is: 'yes', version: 'v0.4.0', ranBefore: true })
    expect(next({ ...kept, approved: 'v0.4.0' }, prod).is).toBe('now')
  })
  it('goes at once where nobody is asked', () => {
    expect(next(kept, cluster('prod'), undefined, 'v0.5.0')).toEqual({ is: 'now', version: 'v0.5.0', ranBefore: false })
  })
  it('waits for the place before, until that runs it and is well', () => {
    const after = { ...kept, after: 'staging' }
    const runs = { version: 'v0.4.0', phase: 'Deployed' } as const
    expect(next(after, prod, { version: 'v0.3.1', phase: 'Deployed' }).is).toBe('after')
    expect(next(after, prod, { ...runs, health: 'Degraded' }).is).toBe('after')
    expect(next(after, prod, { ...runs, health: 'Healthy' }).is).toBe('yes')
  })
  it('changes nothing while there is no newer version', () => {
    expect(next(kept, prod, undefined, 'v0.3.1')).toEqual({ is: 'none' })
    expect(next(kept, prod, undefined, '')).toEqual({ is: 'none' })
  })
})

describe('the one write (#994)', () => {
  const entry = { target: 'prod', after: 'staging', approved: 'v0.4.0' }
  it('keeps a version and approves it, after a test of the entry as read', () => {
    expect(versionPatch(1, entry, 'v0.3.1')).toEqual([
      { op: 'test', path: '/spec/deploy/1', value: entry },
      { op: 'add', path: '/spec/deploy/1/version', value: 'v0.3.1' },
      { op: 'add', path: '/spec/deploy/1/approved', value: 'v0.3.1' },
    ])
  })
  it('only takes the version away to follow new ones: it approves none', () => {
    const kept = { ...entry, version: 'v0.3.1' }
    expect(versionPatch(1, kept)).toEqual([
      { op: 'test', path: '/spec/deploy/1', value: kept },
      { op: 'remove', path: '/spec/deploy/1/version' },
    ])
  })
})
