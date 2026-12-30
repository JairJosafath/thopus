// @vitest-environment happy-dom

// Where an app goes (#994): one list written on each of its parts, so a write
// that lands on some and not on others says which, and sends only those again.

import { act, createElement } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, describe, expect, it } from 'vitest'
import type { CrewWriter } from '../../k8s/crews'
import type { UiSession } from '../../k8s/session'
import type { Crew, DeployTarget, Problem, Unit } from '../../k8s/types'
import type { UnitWriter } from '../../k8s/units'
import { ApiError } from '../../k8s/watch'
import { SessionContext } from '../../lib/hooks'
import type { Stop } from '../../model/whereItGoes'
import { WhereItGoes } from './WhereItGoes'

declare global {
  var IS_REACT_ACT_ENVIRONMENT: boolean
}
globalThis.IS_REACT_ACT_ENVIRONMENT = true

const ACTING: UiSession = { actions: true, mode: 'service-account', user: null }
const OFF: UiSession = { actions: false, mode: 'off', user: null }
const problem = { metadata: { name: 'shop', namespace: 'web' }, spec: { idea: 'A shop' } } as unknown as Problem
const env = (name: string, spec: object = {}) =>
  ({ metadata: { name, namespace: 'web' }, spec: { github: { repository: `me/${name}` }, ...spec } }) as DeployTarget
const cluster = (name: string, spec: object = {}) =>
  env(name, { github: undefined, argoCD: { destination: { namespace: name } }, ...spec })
const staging = env('staging')
const live = env('live', { tier: 'production' })
const both: Stop[] = [{ target: 'staging' }, { target: 'live', after: 'staging' }]
const part = (name: string, deploy?: Stop[], status?: object) =>
  ({
    metadata: { name, namespace: 'web', generation: 4 },
    spec: { type: 'service', problemRef: { name: 'shop' }, deploy },
    status,
  }) as unknown as Unit
const crew = (name: string, tagReleases = true) =>
  ({ metadata: { name, namespace: 'web' }, spec: { unitRef: { name }, tagReleases } }) as unknown as Crew

let root: Root | undefined
let host: HTMLElement

afterEach(async () => {
  await act(async () => root?.unmount())
  host?.remove()
})

interface Sent {
  name: string
  generation: number
  stops: Stop[]
}

async function show(
  units: Unit[],
  targets: DeployTarget[],
  { crews = units.map((u) => crew(u.metadata.name)), session = ACTING, refuse = () => undefined } = {} as {
    crews?: Crew[]
    session?: UiSession
    refuse?: (name: string, dryRun: boolean) => Error | undefined
  },
) {
  const sent: Sent[] = []
  const releases: string[] = []
  const answers = { refuse }
  const writer = {
    setDeploy: async (_ns: string, name: string, generation: number, stops: Stop[], dryRun = false) => {
      const error = answers.refuse(name, dryRun)
      if (error) throw error
      if (!dryRun) sent.push({ name, generation, stops })
    },
  } as unknown as UnitWriter
  const crewWriter = {
    setReleases: async (_ns: string, name: string) => void releases.push(name),
  } as unknown as CrewWriter
  host = document.createElement('div')
  document.body.append(host)
  root = createRoot(host)
  await act(async () =>
    root!.render(
      createElement(
        SessionContext.Provider,
        { value: session },
        createElement(WhereItGoes, {
          problem,
          units,
          crews,
          places: { targets, frameworks: [] },
          writer,
          crewWriter,
        }),
      ),
    ),
  )
  return { sent, releases, answers }
}
const said = () => host.textContent ?? ''
const find = (label: string) =>
  [...host.querySelectorAll('button')].find((b) => b.textContent?.startsWith(label)) as HTMLButtonElement | undefined
const press = (label: string) => act(async () => find(label)!.click())
const radio = (label: string) =>
  act(async () => [...host.querySelectorAll('label')].find((l) => l.textContent === label)!.click())
const check = (label: string) =>
  [...host.querySelectorAll('.where-ticks label')]
    .find((l) => l.textContent?.startsWith(label))!
    .querySelector('input')!

describe('where an app goes (#994)', () => {
  it('sends every part to staging, then production in one click', async () => {
    const { sent } = await show([part('api'), part('web')], [staging, live])
    expect(said()).toContain('Nowhere yet.')
    expect(said()).toContain('staging gets each version by itself, live waits for your yes')
    await press('Send it to staging, then live')
    expect(sent).toEqual([
      { name: 'api', generation: 4, stops: both },
      { name: 'web', generation: 4, stops: both },
    ])
    expect(host.querySelector('[role=status]')!.textContent).toContain('Saved: staging, then live.')
    expect(document.activeElement).toBe(host.querySelector('[role=status]'))
  })

  it('names a part that is kept on a version, with the way to its page', async () => {
    const kept = part('api', structuredClone(both))
    kept.spec.deploy![1].version = 'v0.3.1'
    await show([kept, part('web', both)], [staging, live])
    expect(said()).toContain('api is kept on v0.3.1 in live: newer versions wait.')
    const way = [...host.querySelectorAll('a')].find((a) => a.textContent?.startsWith('Change that on its page'))
    expect(way?.getAttribute('href')).toContain('name=api')
    expect(said()).not.toContain('web is kept')
  })

  it('asks which when there are two of a kind', async () => {
    const { sent } = await show([part('api')], [staging, env('test'), live])
    expect(find('Send it to')).toBeUndefined()
    await press('Choose where it goes')
    const select = host.querySelector<HTMLSelectElement>('.where-under select')!
    await act(async () => {
      select.value = 'test'
      select.dispatchEvent(new Event('change', { bubbles: true }))
    })
    await press('Save')
    expect(sent[0].stops).toEqual([{ target: 'test' }, { target: 'live', after: 'test' }])
  })

  it('leads to Settings with no environment, or none of a kind', async () => {
    await show([part('api')], [])
    expect(host.querySelector('a[href*="environments"]')!.textContent).toBe('Add an environment')
    await act(async () => root!.unmount())
    await show([part('api')], [staging])
    expect(said()).toContain('there is none for production yet')
    expect(host.querySelector('a[href*="environments"]')).not.toBeNull()
  })

  it('names a new part with one button, and one that can’t go with why', async () => {
    const list = [{ target: 'shop' }]
    const made = part('api', list)
    ;(made.spec as { deploymentRef?: object }).deploymentRef = { name: 'k8s-manifests' }
    const fresh = part('new')
    ;(fresh.spec as { deploymentRef?: object }).deploymentRef = { name: 'k8s-manifests' }
    const { sent } = await show([made, fresh, part('pages')], [cluster('shop')])
    expect(said()).toContain('new goes nowhere yet')
    expect(said()).toContain('pages can’t go to shop: it isn’t made to run in a cluster')
    await press('Send it the same way')
    expect(sent).toEqual([{ name: 'new', generation: 4, stops: list }])
  })

  it('leaves a part that goes its own way alone unless it is ticked', async () => {
    const own = [{ target: 'live' }]
    const { sent } = await show([part('api', both), part('web', both), part('odd', own)], [staging, live])
    expect(said()).toContain('odd goes its own way: live')
    await press('Change where it goes')
    expect(check('odd').checked).toBe(false)
    await radio('Nowhere')
    expect(said()).toContain('No new version of api and web goes to live.')
    await press('Save')
    expect(sent.map((s) => [s.name, s.stops])).toEqual([
      ['api', []],
      ['web', []],
    ])
  })

  it('says what is taken out keeps running, and where to stop it', async () => {
    const running = part('api', both, { deploys: [{ target: 'live', version: 'v0.3.0' }] })
    await show([running], [staging, live])
    await press('Change where it goes')
    await radio('Nowhere')
    expect(said()).toContain('What is there stays: api v0.3.0. To end it, go to where it is: on the releases page of')
  })

  it('writes nothing when the try refuses a part, and names it', async () => {
    const { sent } = await show([part('api'), part('web')], [staging, live], {
      refuse: (name) => (name === 'web' ? new ApiError(422, 'after must name an earlier entry') : undefined),
    })
    await press('Choose where it goes')
    await press('Save')
    expect(sent).toEqual([])
    expect(said()).toContain('Nothing was changed.')
    expect(said()).toContain('web stays as it was: after must name an earlier entry')
  })

  it('sends only the part that failed again', async () => {
    const { sent, answers } = await show([part('api'), part('web')], [staging, live], {
      refuse: (name, dryRun) => (name === 'web' && !dryRun ? new Error('the line went down') : undefined),
    })
    await press('Choose where it goes')
    await press('Save')
    expect(said()).toContain('web stays as it was: the line went down')
    expect(sent.map((s) => s.name)).toEqual(['api'])
    answers.refuse = () => undefined
    await press('Try again')
    expect(sent.map((s) => s.name)).toEqual(['api', 'web'])
    expect(said()).toContain('Saved: staging, then live.')
  })

  it('has a person look again at a part somebody changed meanwhile', async () => {
    const { sent } = await show([part('api')], [staging, live], { refuse: () => new ApiError(409, 'changed') })
    await press('Choose where it goes')
    await press('Save')
    expect(said()).toContain('api was changed by somebody else meanwhile')
    await press('Look again')
    expect(said()).not.toContain('somebody else')
    expect(find('Save')).toBeDefined()
    expect(sent).toEqual([])
  })

  it('refuses two places on one Argo CD', async () => {
    const list = [{ target: 'test' }, { target: 'shop', after: 'test' }]
    const { sent } = await show([part('api', list)], [cluster('test'), cluster('shop', { tier: 'production' })])
    expect(said()).toContain('test and shop share one Argo CD')
    expect(sent).toEqual([])
  })

  it('says releases are off, with the button beside it', async () => {
    const { releases } = await show([part('api', both), part('web', both)], [staging, live], {
      crews: [crew('api'), crew('web', false)],
    })
    expect(said()).toContain('Releases are turned off for web, so it makes no new versions to send.')
    await press('Turn releases on')
    expect(releases).toEqual(['web'])
  })

  it('shows the list and no button to who can’t change it', async () => {
    await show([part('api', both)], [staging, live], { session: OFF })
    expect(said()).toContain('staging, then live')
    expect(host.querySelector('button')).toBeNull()
    expect(said()).toContain('This page can’t change where it goes')
  })
})
