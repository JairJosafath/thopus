import { describe, expect, it } from 'vitest'
import type { Crew, CrewRelease, Unit, UnitDeploy, UnitDeployStatus } from '../k8s/types'
import { deployCell, publishFailure, releaseTargets, type CrewReleaseRow } from './releases'

const crew = (state: NonNullable<CrewRelease['publish']>['state'], reason: string): Crew => ({
  metadata: { name: 'cel-lens', namespace: 'cel-lens' },
  spec: { unitRef: { name: 'cel-lens' }, implementer: { name: 'i' }, reviewer: { name: 'r' } },
  status: {
    lastRelease: { tag: 'v0.2.0', commit: 'a04e6f1', time: '2026-06-01T09:00:00Z', publish: { state } },
    conditions: [
      { type: 'Published', status: 'False', reason, message: '', lastTransitionTime: '2026-06-01T09:00:00Z' },
    ],
  },
})

describe('publishFailure', () => {
  it.each([
    ['Unauthorized', 'GitHub refused the token for the target repository'],
    ['RepositoryRenamed', 'the target repository was renamed'],
    ['RepositoryReplaced', 'the target repository is another one than the Crew published to before'],
  ])('says %s in words', (reason, words) => {
    expect(publishFailure(crew('Failed', reason))).toBe(words)
  })

  it('says nothing of a publish that did not fail', () => {
    expect(publishFailure(crew('Pending', 'Waiting'))).toBeUndefined()
  })
})

// Work's Releases grid (#490): a column per target, a cell per Unit and target.
const unit = (name: string, deploy: UnitDeploy[], deploys: UnitDeployStatus[] = []): Unit =>
  ({ metadata: { name, namespace: 'shop' }, spec: { deploy }, status: { deploys } }) as unknown as Unit
const row = (name: string): CrewReleaseRow => ({
  key: `shop/${name}`,
  namespace: 'shop',
  crew: name,
  unit: name,
  release: { tag: 'v0.2.0', commit: 'a04e6f1', time: '2026-06-01T09:00:00Z' },
})
const status = (s: Partial<UnitDeployStatus>): UnitDeployStatus => ({ target: 'staging', phase: 'Deployed', ...s })

describe('releaseTargets', () => {
  it('takes each target the Units ship to, in their spec.deploy order, first seen first', () => {
    const units = [
      unit('orders', [{ target: 'staging' }, { target: 'prod', after: 'staging' }]),
      unit('web', [{ target: 'dev' }, { target: 'prod' }]),
    ]
    expect(releaseTargets([row('orders'), row('web'), row('gone')], units)).toEqual(['staging', 'prod', 'dev'])
  })
})

describe('deployCell', () => {
  const orders = (deploys: UnitDeployStatus[]) =>
    unit('orders', [{ target: 'staging' }, { target: 'prod', after: 'staging' }], deploys)
  it.each([
    // [what, statuses, target, tone, label, detail]
    ['a target the Unit does not ship to', [], 'dev', undefined, 'Not a target', undefined],
    ['nothing there yet', [], 'staging', undefined, 'Not yet', undefined],
    ['nothing there yet, after another target', [], 'prod', undefined, 'Waits for staging', undefined],
    [
      'healthy',
      [status({ version: 'v0.2.0', wantedVersion: 'v0.2.0', health: 'Healthy' })],
      'staging',
      'ok',
      'Healthy',
      'runs v0.2.0',
    ],
    ['degraded', [status({ version: 'v0.2.0', health: 'Degraded' })], 'staging', 'error', 'Degraded', 'runs v0.2.0'],
    ['deployed, health unknown', [status({ version: 'v0.2.0' })], 'staging', 'unknown', 'Deployed', 'runs v0.2.0'],
    [
      'deploying the next',
      [status({ phase: 'Deploying', version: 'v0.1.0', wantedVersion: 'v0.2.0' })],
      'staging',
      'progress',
      'Deploying',
      'runs v0.1.0 · v0.2.0 next',
    ],
    ['failed', [status({ phase: 'Failed' })], 'staging', 'error', 'Failed', 'runs nothing yet'],
    [
      'waiting for a person',
      [
        status({
          target: 'prod',
          phase: 'Waiting',
          reason: 'WaitingForApproval',
          version: 'v0.1.0',
          wantedVersion: 'v0.2.0',
        }),
      ],
      'prod',
      'waiting',
      'Waits for approval',
      'runs v0.1.0 · v0.2.0 next',
    ],
    [
      'waiting for the target before',
      [status({ target: 'prod', phase: 'Waiting', reason: 'WaitingForPrevious' })],
      'prod',
      'waiting',
      'Waits for staging',
      'runs nothing yet',
    ],
  ] as const)('%s', (_what, statuses, target, tone, label, detail) => {
    const cell = deployCell(row('orders'), [orders([...statuses])], target)
    expect([cell.tone, cell.label, cell.detail]).toEqual([tone, label, detail])
  })

  it('names the version a person approves, and the bug the monitor filed', () => {
    const cell = deployCell(
      row('orders'),
      [
        orders([
          status({
            target: 'prod',
            phase: 'Waiting',
            reason: 'WaitingForApproval',
            wantedVersion: 'v0.2.0',
            issue: { number: 19, version: 'v0.2.0', state: 'Degraded', url: 'https://git/i/19' },
          }),
        ]),
      ],
      'prod',
    )
    expect(cell.awaiting).toBe('v0.2.0')
    expect(cell.issue).toEqual({ number: 19, url: 'https://git/i/19' })
  })
})
