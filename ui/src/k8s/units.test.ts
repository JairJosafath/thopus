import { describe, expect, it, vi } from 'vitest'
import {
  LiveUnitWriter,
  STALE_APPROVAL,
  STALE_VERSION,
  checkContextsPatch,
  checksPatch,
  deployPatch,
  retryPatch,
  setDeploys,
  standardAnswerPatch,
  taskManifest,
  type UnitWriter,
} from './units'
import { ApiError } from './watch'
import type { Crew } from './types'
import { benchmarkManifest, emptyBenchmarkForm } from '../model/benchmarkForm'

function respond(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), { status, headers: { 'content-type': 'application/json' } })
}

const crew: Crew = {
  metadata: { name: 'orders-api', namespace: 'webshop' },
  spec: { unitRef: { name: 'orders-api' }, implementer: { name: 'claude' }, reviewer: { name: 'codex' } },
}
const at = new Date('2026-10-09T03:00:00Z')

describe('retryPatch and taskManifest', () => {
  it('sets only the retry annotation, to the time', () => {
    expect(retryPatch(at)).toEqual({
      metadata: { annotations: { 'factory.thopus.io/retry': '2026-10-09T03:00:00.000Z' } },
    })
  })

  it('sets only the take or the keep annotation, to the Standard’s ref', () => {
    expect(standardAnswerPatch('take', 'v1.4.0')).toEqual({
      metadata: { annotations: { 'factory.thopus.io/standard-take': 'v1.4.0' } },
    })
    expect(standardAnswerPatch('keep', 'v1.4.0')).toEqual({
      metadata: { annotations: { 'factory.thopus.io/standard-keep': 'v1.4.0' } },
    })
  })

  it('makes an Implement Task for the Unit with its Crew’s Agents, named by the API server', () => {
    expect(taskManifest('webshop', 'orders-api', crew, 'Add pagination')).toEqual({
      apiVersion: 'factory.thopus.io/v1beta1',
      kind: 'Task',
      metadata: { generateName: 'orders-api-', namespace: 'webshop' },
      spec: {
        kind: 'Implement',
        unitRef: { name: 'orders-api' },
        agentRef: { name: 'claude' },
        reviewerRef: { name: 'codex' },
        goal: 'Add pagination',
      },
    })
  })

  it('sends an empty goal as it is, for the CRD to judge', () => {
    expect(taskManifest('webshop', 'orders-api', crew, '').spec.goal).toBe('')
  })
})

describe('LiveUnitWriter', () => {
  it('retries with a merge patch on the Unit', async () => {
    const fetchImpl = vi.fn(async () => respond(200, {}))
    await new LiveUnitWriter('k8s', fetchImpl, () => at).retry('webshop', 'orders-api')
    expect(fetchImpl).toHaveBeenCalledWith('k8s/apis/factory.thopus.io/v1beta1/namespaces/webshop/units/orders-api', {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/merge-patch+json', Accept: 'application/json' },
      body: JSON.stringify(retryPatch(at)),
    })
  })

  it('answers the Standard’s files left out with a merge patch on the Unit', async () => {
    const fetchImpl = vi.fn(async () => respond(200, {}))
    await new LiveUnitWriter('k8s', fetchImpl).answerStandard('webshop', 'orders-api', 'keep', 'v1.4.0')
    expect(fetchImpl).toHaveBeenCalledWith('k8s/apis/factory.thopus.io/v1beta1/namespaces/webshop/units/orders-api', {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/merge-patch+json', Accept: 'application/json' },
      body: JSON.stringify(standardAnswerPatch('keep', 'v1.4.0')),
    })
  })

  it('sets the checks with a JSON patch of spec.checks alone', async () => {
    const fetchImpl = vi.fn(async () => respond(200, {}))
    await new LiveUnitWriter('k8s', fetchImpl).setChecks('webshop', 'orders-api', 'BeforeRelease')
    expect(fetchImpl).toHaveBeenCalledWith('k8s/apis/factory.thopus.io/v1beta1/namespaces/webshop/units/orders-api', {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json-patch+json', Accept: 'application/json' },
      body: JSON.stringify([{ op: 'add', path: '/spec/checks', value: 'BeforeRelease' }]),
    })
    expect(checksPatch('EveryChange')).toEqual([{ op: 'add', path: '/spec/checks', value: 'EveryChange' }])
  })

  it('chooses the checks that guard main after a test of those the page read, null for none (#994)', async () => {
    const fetchImpl = vi.fn(async () => respond(200, {}))
    await new LiveUnitWriter('k8s', fetchImpl).setCheckContexts('webshop', 'invoices', undefined, ['ci / test*'])
    expect(fetchImpl).toHaveBeenCalledWith('k8s/apis/factory.thopus.io/v1beta1/namespaces/webshop/units/invoices', {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json-patch+json', Accept: 'application/json' },
      body: JSON.stringify([
        { op: 'test', path: '/spec/checkContexts', value: null },
        { op: 'add', path: '/spec/checkContexts', value: ['ci / test*'] },
      ]),
    })
    expect(checkContextsPatch(['old'], ['new'])[0]).toEqual({ op: 'test', path: '/spec/checkContexts', value: ['old'] })
  })

  it('approves a deploy with a JSON patch of one entry’s approved, after tests of the entry as read (#1163)', async () => {
    const fetchImpl = vi.fn(async () => respond(200, {}))
    await new LiveUnitWriter('k8s', fetchImpl).approveDeploy(
      'webshop',
      'orders-api',
      1,
      { target: 'prod', approved: 'v1.2.0' },
      'v1.3.0',
    )
    expect(fetchImpl).toHaveBeenCalledWith('k8s/apis/factory.thopus.io/v1beta1/namespaces/webshop/units/orders-api', {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json-patch+json', Accept: 'application/json' },
      body: JSON.stringify([
        { op: 'test', path: '/spec/deploy/1/target', value: 'prod' },
        { op: 'test', path: '/spec/deploy/1/approved', value: 'v1.2.0' },
        { op: 'add', path: '/spec/deploy/1/approved', value: 'v1.3.0' },
      ]),
    })
  })

  it('says the page is out of date when a first approval landed since it read the entry (#1461)', async () => {
    // The API server's answer to a JSON patch whose test fails.
    const refused = {
      kind: 'Status',
      code: 422,
      reason: 'Invalid',
      message: 'the server rejected our request due to an error in our request',
    }
    const fetchImpl = vi.fn(async () => respond(422, refused))
    const writer = new LiveUnitWriter('k8s', fetchImpl)
    await expect(writer.approveDeploy('webshop', 'orders-api', 1, { target: 'prod' }, 'v1.3.0')).rejects.toThrow(
      STALE_APPROVAL,
    )
    expect(fetchImpl).toHaveBeenCalledWith(
      'k8s/apis/factory.thopus.io/v1beta1/namespaces/webshop/units/orders-api',
      expect.objectContaining({
        body: JSON.stringify([
          { op: 'test', path: '/spec/deploy/1/target', value: 'prod' },
          { op: 'test', path: '/spec/deploy/1', value: { target: 'prod' } },
          { op: 'add', path: '/spec/deploy/1/approved', value: 'v1.3.0' },
        ]),
      }),
    )
    // The same for a page that showed an approval.
    await expect(
      writer.approveDeploy('webshop', 'orders-api', 1, { target: 'prod', approved: 'v1.2.0' }, 'v1.3.0'),
    ).rejects.toThrow(STALE_APPROVAL)
  })

  it('keeps a place on a version, and says somebody changed it meanwhile (#994)', async () => {
    const entry = { target: 'prod', after: 'staging', approved: 'v0.4.0' }
    const fetchImpl = vi.fn(async () => respond(200, {}))
    await new LiveUnitWriter('k8s', fetchImpl).setVersion('webshop', 'orders-api', 1, entry, 'v0.3.1')
    expect(fetchImpl).toHaveBeenCalledWith('k8s/apis/factory.thopus.io/v1beta1/namespaces/webshop/units/orders-api', {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json-patch+json', Accept: 'application/json' },
      body: JSON.stringify([
        { op: 'test', path: '/spec/deploy/1', value: entry },
        { op: 'add', path: '/spec/deploy/1/version', value: 'v0.3.1' },
        { op: 'add', path: '/spec/deploy/1/approved', value: 'v0.3.1' },
      ]),
    })
    const message = 'the server rejected our request due to an error in our request'
    const stale = vi.fn(async () => respond(422, { kind: 'Status', code: 422, reason: 'Invalid', message }))
    await expect(new LiveUnitWriter('k8s', stale).setVersion('webshop', 'orders-api', 1, entry)).rejects.toThrow(
      STALE_VERSION,
    )
  })

  it('passes on the API server’s refusal of the approval itself', async () => {
    const message = 'Unit.factory.thopus.io "orders-api" is invalid: spec.deploy[1].approved: Invalid value'
    const fetchImpl = vi.fn(async () => respond(422, { kind: 'Status', code: 422, message }))
    await expect(
      new LiveUnitWriter('k8s', fetchImpl).approveDeploy('webshop', 'orders-api', 1, { target: 'prod' }, '!'),
    ).rejects.toThrow(message)
  })

  it('creates the Task and resolves to the name the API server gave it', async () => {
    const fetchImpl = vi.fn(async () => respond(201, { metadata: { name: 'orders-api-x7k2p' } }))
    const name = await new LiveUnitWriter('k8s', fetchImpl).startTask('webshop', 'orders-api', crew, 'Add paging')
    expect(name).toBe('orders-api-x7k2p')
    expect(fetchImpl).toHaveBeenCalledWith('k8s/apis/factory.thopus.io/v1beta1/namespaces/webshop/tasks', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
      body: JSON.stringify(taskManifest('webshop', 'orders-api', crew, 'Add paging')),
    })
  })

  it('creates the Benchmark the form made and resolves to its name (#559)', async () => {
    const fetchImpl = vi.fn(async () => respond(201, { metadata: { name: 'orders-api-b4n7q' } }))
    const bench = benchmarkManifest('webshop', 'orders-api', 'a'.repeat(40), {
      ...emptyBenchmarkForm(),
      variants: [
        { implementer: 'claude', reviewer: '', verifier: '' },
        { implementer: 'claude-lean', reviewer: 'reviewer-lean', verifier: '' },
      ],
      goals: ['Add paging'],
      budgetUSD: '20',
    })
    expect(await new LiveUnitWriter('k8s', fetchImpl).startBenchmark(bench)).toBe('orders-api-b4n7q')
    expect(fetchImpl).toHaveBeenCalledWith('k8s/apis/factory.thopus.io/v1beta1/namespaces/webshop/benchmarks', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
      body: JSON.stringify(bench),
    })
  })

  it('rejects with the API server’s message when it refuses', async () => {
    const message =
      'Task.factory.thopus.io "" is invalid: spec.goal: Invalid value: "": spec.goal in body should be at least 1 chars long'
    const fetchImpl = vi.fn(async () => respond(422, { kind: 'Status', code: 422, message }))
    await expect(new LiveUnitWriter('k8s', fetchImpl).startTask('webshop', 'orders-api', crew, '')).rejects.toThrow(
      message,
    )
    await expect(new LiveUnitWriter('k8s', fetchImpl).retry('webshop', 'orders-api')).rejects.toThrow(message)
    await expect(
      new LiveUnitWriter('k8s', fetchImpl).answerStandard('webshop', 'orders-api', 'take', 'v1'),
    ).rejects.toThrow(message)
    await expect(
      new LiveUnitWriter('k8s', fetchImpl).setChecks('webshop', 'orders-api', 'BeforeRelease'),
    ).rejects.toThrow(message)
  })
})

describe('where several Units ship (#994)', () => {
  const stops = [{ target: 'staging' }, { target: 'prod', after: 'staging' }]
  const changes = ['orders-api', 'storefront'].map((name) => ({ name, generation: 3, stops }))
  /** A writer that refuses what `refuse` picks, and the writes it got. */
  function fake(refuse: (name: string, dryRun: boolean) => Error | undefined) {
    const got: string[] = []
    const writer = {
      setDeploy: async (_ns: string, name: string, _g: number, _s: unknown, dryRun = false) => {
        got.push(`${dryRun ? 'try' : 'write'} ${name}`)
        const error = refuse(name, dryRun)
        if (error) throw error
      },
    } as unknown as UnitWriter
    return { writer, got }
  }

  it('tests the generation, then puts the whole list', () => {
    expect(deployPatch(3, stops)).toEqual([
      { op: 'test', path: '/metadata/generation', value: 3 },
      { op: 'add', path: '/spec/deploy', value: stops },
    ])
  })

  it('sends a dry run only when asked for one', async () => {
    const fetchImpl = vi.fn(async () => respond(200, {}))
    const writer = new LiveUnitWriter('/k8s', fetchImpl as unknown as typeof fetch)
    await writer.setDeploy('webshop', 'orders-api', 3, stops, true)
    await writer.setDeploy('webshop', 'orders-api', 3, stops)
    const urls = (fetchImpl.mock.calls as unknown as [string][]).map(([url]) => url)
    expect(urls[0]).toMatch(/\/units\/orders-api\?dryRun=All$/)
    expect(urls[1]).toMatch(/\/units\/orders-api$/)
  })

  it('sends what the part promises as it is given, as a JSON patch', async () => {
    const fetchImpl = vi.fn(async () => respond(200, {}))
    const patch = [{ op: 'remove' as const, path: '/spec/operations/alerts/email' }]
    await new LiveUnitWriter('/k8s', fetchImpl as unknown as typeof fetch).setPromises('webshop', 'orders-api', patch)
    const [url, init] = fetchImpl.mock.calls[0] as unknown as [string, RequestInit]
    expect(url).toMatch(/\/namespaces\/webshop\/units\/orders-api$/)
    expect(init.headers).toMatchObject({ 'Content-Type': 'application/json-patch+json' })
    expect(JSON.parse(init.body as string)).toEqual(patch)
  })

  it('tries every one before it writes any', async () => {
    const { writer, got } = fake(() => undefined)
    expect(await setDeploys(writer, 'webshop', changes)).toEqual({ failed: [], tried: false })
    expect(got).toEqual(['try orders-api', 'try storefront', 'write orders-api', 'write storefront'])
  })

  it('writes none when one would be refused', async () => {
    const error = new Error('no such target')
    const { writer, got } = fake((name) => (name === 'storefront' ? error : undefined))
    expect(await setDeploys(writer, 'webshop', changes)).toEqual({
      failed: [{ name: 'storefront', error, stale: false }],
      tried: true,
    })
    expect(got.filter((g) => g.startsWith('write'))).toEqual([])
  })

  it('names the one that fails in the write, and says when somebody changed it', async () => {
    const error = new ApiError(409, 'changed')
    const { writer } = fake((name, dryRun) => (name === 'storefront' && !dryRun ? error : undefined))
    expect(await setDeploys(writer, 'webshop', changes)).toEqual({
      failed: [{ name: 'storefront', error, stale: true }],
      tried: false,
    })
  })
})
