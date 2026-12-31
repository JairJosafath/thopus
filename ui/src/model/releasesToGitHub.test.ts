import { describe, expect, it } from 'vitest'
import type { Condition, Crew, Problem, ProblemRelease } from '../k8s/types'
import { releaseChoices, releaseState, releaseToken, tokenOf, unpublishedParts } from './releasesToGitHub'

const entry: ProblemRelease = { unit: 'cli', github: { repository: 'me/cli', tokenSecretRef: { name: 'gh' } } }
const condition = (type: string, status: Condition['status'], reason: string): Condition => ({
  type,
  status,
  reason,
  message: '',
  lastTransitionTime: '2026-12-01T10:00:00Z',
})
const crew = (repository: string | undefined, ...conditions: Condition[]) =>
  ({
    metadata: { name: 'cli' },
    spec: repository ? { publishReleases: { github: { repository, tokenSecretRef: { name: 'gh' } } } } : {},
    status: { conditions },
  }) as unknown as Crew

describe('releases on GitHub (#1046)', () => {
  it.each([
    ['no crew yet', undefined, 'Waits for its part', undefined],
    ['nothing released', crew('me/cli'), 'No release yet', 'shows whether the token works'],
    [
      'a place the crew has not taken yet',
      crew('me/old', condition('Published', 'True', 'Published')),
      'No release yet',
      undefined,
    ],
    ['published', crew('me/cli', condition('Published', 'True', 'Published')), 'Working', undefined],
    ['on its way', crew('me/cli', condition('Published', 'False', 'Waiting')), 'On its way', undefined],
    [
      'a refused token',
      crew('me/cli', condition('Published', 'False', 'Unauthorized')),
      'Not working',
      'replace the token',
    ],
    [
      'a token for another address',
      crew('me/cli', condition('Published', 'False', 'SecretUnreadable')),
      'Not working',
      'Replace the token',
    ],
    [
      'a reason it doesn’t know',
      crew('me/cli', condition('Published', 'False', 'New')),
      'Not working',
      'own page says why',
    ],
    [
      'a crew sent elsewhere',
      crew('me/x', condition('ReleaseTarget', 'False', 'Differs')),
      'On hold',
      'until the two agree',
    ],
  ])('says %s', (_, its, label, detail) => {
    const state = releaseState(entry, its)
    expect(state.label).toBe(label)
    expect(state.works).toBe(label === 'Working')
    if (detail) expect(state.detail).toContain(detail)
  })

  it('asks of a token what is chosen, and no more', () => {
    const says = (requests: boolean, teams: boolean) => releaseToken({ requests, teams }).needs[0]
    expect(says(false, false)).not.toMatch(/Issues|Members/)
    expect(says(true, false)).toMatch(/Issues: read and write\. The repository/)
    expect(says(true, true)).toContain('Members: read')
    expect(tokenOf({ ...entry, requests: { mode: 'Off', teams: ['a/b'] } }).needs[0]).toBe(says(false, false))
    expect(tokenOf({ ...entry, requests: { mode: 'On', teams: ['a/b'] } }).needs[0]).toBe(says(true, true))
  })

  it('says what is set, a sentence each', () => {
    expect(releaseChoices(entry)).toEqual(['It takes no requests from the issues there.'])
    expect(
      releaseChoices({
        ...entry,
        tagPrefix: 'cli-',
        latest: false,
        source: { path: '.' },
        requests: { mode: 'Ask', authors: ['ada'], teams: ['me/makers'] },
      }),
    ).toEqual([
      'Its versions are named cli-v1.2.3 there.',
      'Its releases never become the repository’s Latest.',
      'Its source goes to the whole repository, as v1.2.3.',
      'It asks you about each issue there by ada, the team me/makers.',
    ])
    expect(releaseChoices({ ...entry, source: { path: 'engine' } })[0]).toBe(
      'Its source goes to the folder engine, as engine/v1.2.3.',
    )
  })

  it('offers the parts whose releases go nowhere, once each', () => {
    const problem = {
      spec: { releases: [entry] },
      status: {
        created: ['cli', 'web'].map((name) => ({ kind: 'Unit', name })),
        apps: [{ unit: 'web' }, { unit: 'api' }],
      },
    } as unknown as Problem
    expect(unpublishedParts(problem)).toEqual(['web', 'api'])
  })
})
