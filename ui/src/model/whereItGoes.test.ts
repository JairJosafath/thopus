import { describe, expect, it } from 'vitest'
import type { CatalogEntry, Crew, DeployTarget, Unit } from '../k8s/types'
import {
  addStop,
  appRoute,
  asks,
  changeStop,
  clashOf,
  inWords,
  isStagingThenProduction,
  listed,
  partRoute,
  reach,
  setAfter,
  stagingThenProduction,
  takenOut,
  takeOut,
  tiers,
  whereToStop,
  whoLetsIn,
  whyNot,
  withoutReleases,
  type Stop,
} from './whereItGoes'

const env = (name: string, spec: object): DeployTarget => ({ metadata: { name }, spec }) as unknown as DeployTarget
const AT = { destination: { namespace: 'shop' } }
const staging = env('staging', { github: { repository: 'a/staging' } })
const prod = env('prod', { gitlab: { project: 'a/prod' }, tier: 'production' })
const cluster = env('cluster', { argoCD: AT })
const aws = env('aws', { cloudFormation: { region: 'eu-west-1' }, tier: 'production' })
const targets = [staging, prod, cluster, aws]
const frameworks = [{ metadata: { name: 'sst' }, spec: { deploysItself: true } }] as unknown as CatalogEntry[]
const places = { targets, frameworks }

function part(name: string, deploy?: object[], choices: object = {}, deploys?: object[]): Unit {
  return { metadata: { name }, spec: { type: 'service', deploy, ...choices }, status: { deploys } } as unknown as Unit
}
const lambda = { frameworkRef: { name: 'sst' }, deploymentRef: { name: 'gitea-release' } }
const both = stagingThenProduction('staging', 'prod')

describe('where a part can go', () => {
  it('leaves out what an environment needs and the part lacks, with a reason', () => {
    expect(whyNot(cluster, part('a'), frameworks)).toBe('it isn’t made to run in a cluster')
    expect(whyNot(cluster, part('a', [], { deploymentRef: { name: 'k8s-manifests' } }), frameworks)).toBeUndefined()
    expect(whyNot(aws, part('a'), frameworks)).toBe('it isn’t made for AWS')
    expect(whyNot(aws, part('a', [], { ...lambda, deploymentRef: undefined }), frameworks)).toMatch(/releases don’t/)
    expect(whyNot(aws, part('a', [], lambda), frameworks)).toBeUndefined()
    expect(whyNot(staging, part('a'), frameworks)).toBeUndefined()
  })

  it('keeps a part from what comes after a place it can’t go to: nothing skips staging', () => {
    expect(reach(stagingThenProduction('cluster', 'prod'), part('a'), places)).toEqual({
      stops: [],
      left: [
        { target: 'cluster', why: 'it isn’t made to run in a cluster' },
        { target: 'prod', why: 'it comes after cluster' },
      ],
    })
  })
})

describe('the app’s list', () => {
  it('is what its parts agree on, with the ones that differ, go nowhere or can’t go named', () => {
    const { stops, parts } = appRoute(
      [part('a', both), part('b', both), part('c', [{ target: 'prod' }]), part('d')],
      places,
    )
    expect(stops).toEqual(both)
    expect(parts.map((p) => p.standing)).toEqual(['same', 'same', 'differs', 'nowhere'])
    expect(partRoute(part('e'), [{ target: 'aws' }], places).standing).toBe('cannot')
  })

  it('counts a part that goes as far as it can as the same', () => {
    const list = [{ target: 'staging' }, { target: 'aws', after: 'staging' }]
    const { stops, parts } = appRoute([part('a', [{ target: 'staging' }]), part('b', list, lambda)], places)
    expect(stops).toEqual(list)
    expect(parts[0]).toMatchObject({ standing: 'same', left: [{ target: 'aws' }] })
  })

  it('is empty while nothing goes anywhere, and compares places, not versions', () => {
    expect(appRoute([part('a')], places).stops).toEqual([])
    const pinned = both.map((s) => ({ ...s, approved: 'v1', version: 'v1' }))
    expect(appRoute([part('a', pinned), part('b', both)], places).parts.map((p) => p.standing)).toEqual([
      'same',
      'same',
    ])
  })
})

describe('the list’s edits', () => {
  const three: Stop[] = [{ target: 'a' }, { target: 'b', after: 'a' }, { target: 'c', after: 'b' }]

  it('adds after the last, and keeps every after naming an earlier place', () => {
    expect(addStop([], 'a')).toEqual([{ target: 'a' }])
    expect(addStop([{ target: 'a' }], 'b')).toEqual(three.slice(0, 2))
    expect(changeStop(three, 0, 'x')).toEqual([{ target: 'x' }, { target: 'b', after: 'x' }, three[2]])
    expect(takeOut(three, 1)).toEqual([{ target: 'a' }, { target: 'c', after: 'a' }])
    expect(takeOut(three, 0)).toEqual([{ target: 'b' }, { target: 'c', after: 'b' }])
    expect(setAfter(three, 2, '')).toEqual([three[0], three[1], { target: 'c' }])
    expect(setAfter(three, 2, 'a')[2]).toEqual({ target: 'c', after: 'a' })
  })
})

describe('the words', () => {
  it('says the order and who lets a version in', () => {
    expect(inWords(both)).toBe('staging, then prod')
    expect(inWords([{ target: 'a' }, { target: 'b' }])).toBe('a, b at the same time')
    expect(inWords([{ target: 'a' }, { target: 'b' }, { target: 'c', after: 'a' }])).toBe(
      'a, b at the same time, c after a',
    )
    expect(whoLetsIn(both, targets)).toBe('staging gets each version by itself, prod waits for your yes')
    expect(asks(env('x', { tier: 'production', approval: 'None' }))).toBe(false)
    expect(asks(env('x', { approval: 'Required' }))).toBe(true)
    expect(listed(['a', 'b', 'c'])).toBe('a, b and c')
  })

  it('knows staging, then production', () => {
    expect(tiers(targets).last.map((t) => t.metadata.name)).toEqual(['prod', 'aws'])
    expect(isStagingThenProduction(both, targets)).toBe(true)
    expect(isStagingThenProduction([{ target: 'staging' }, { target: 'prod' }], targets)).toBe(false)
    expect(isStagingThenProduction(stagingThenProduction('prod', 'staging'), targets)).toBe(false)
  })

  it('says what is taken out, what runs there and where to stop it', () => {
    const a = part('a', both, {}, [{ target: 'prod', version: 'v1' }])
    expect(takenOut([{ unit: a, stops: [{ target: 'staging' }] }])).toEqual([
      { target: 'prod', parts: [{ title: 'a', version: 'v1' }] },
    ])
    expect(takenOut([{ unit: a, stops: both }])).toEqual([])
    expect(whereToStop(cluster)).toBe('in Argo CD')
    expect(whereToStop(aws)).toMatch(/AWS console/)
    expect(whereToStop(staging)).toMatch(/releases page of/)
    expect(whereToStop(undefined)).toBe('where it runs')
  })
})

it('finds two places on one Argo CD, and none on two', () => {
  const list = [{ target: 'cluster' }, { target: 'live', after: 'cluster' }]
  expect(clashOf(list, [cluster, env('live', { argoCD: { ...AT, namespace: 'argocd' } })])).toEqual(['cluster', 'live'])
  expect(clashOf(list, [cluster, env('live', { argoCD: AT, credentialsSecretRef: { name: 'other' } })])).toBeUndefined()
  expect(clashOf(both, targets)).toBeUndefined()
})

it('finds the parts whose crew makes no releases', () => {
  const crew = (name: string, tagReleases?: boolean) =>
    ({ metadata: { name }, spec: { unitRef: { name }, tagReleases } }) as unknown as Crew
  const off = withoutReleases([part('a'), part('b'), part('c')], [crew('a', true), crew('b')])
  expect(off.map((o) => o.unit.metadata.name)).toEqual(['b'])
})
