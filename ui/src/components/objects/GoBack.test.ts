// @vitest-environment happy-dom

// Going back at one place (#994): what the form says before the one write, a
// version typed by hand, a place somebody else changed, and who sees no button.

import { act, createElement } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, describe, expect, it } from 'vitest'
import type { UiSession } from '../../k8s/session'
import type { DeployTarget, Unit, UnitDeploy, UnitDeployStatus } from '../../k8s/types'
import { STALE_VERSION, type UnitWriter } from '../../k8s/units'
import { ApiError } from '../../k8s/watch'
import { SessionContext } from '../../lib/hooks'
import { UnitDeploys } from './DeployPages'

declare global {
  var IS_REACT_ACT_ENVIRONMENT: boolean
}
globalThis.IS_REACT_ACT_ENVIRONMENT = true

const ACTING: UiSession = { actions: true, mode: 'service-account', user: null }
const OFF: UiSession = { actions: false, mode: 'off', user: null }
const cluster = (name: string, tier: string) =>
  ({ metadata: { name }, spec: { argoCD: { destination: { namespace: name } }, tier } }) as unknown as DeployTarget
const targets = [cluster('staging', 'development'), cluster('prod', 'production')]
const deploy: UnitDeploy[] = [{ target: 'staging' }, { target: 'prod', after: 'staging', approved: 'v0.4.0' }]
const runs = (target: string, version: string, more: Partial<UnitDeployStatus> = {}) =>
  ({ target, version, wantedVersion: version, phase: 'Deployed', health: 'Healthy', ...more }) as UnitDeployStatus

let root: Root | undefined
let host: HTMLElement
afterEach(async () => {
  await act(async () => root?.unmount())
  host?.remove()
})

async function show(entries: UnitDeploy[], deploys: UnitDeployStatus[], session = ACTING, places = targets) {
  const sent: unknown[][] = []
  const answers: { error?: Error } = {}
  const writer = {
    setVersion: async (...args: unknown[]) => {
      if (answers.error) throw answers.error
      sent.push(args)
    },
  } as unknown as UnitWriter
  host = document.createElement('div')
  document.body.append(host)
  root = createRoot(host)
  const draw = (spec: UnitDeploy[]) => {
    const unit = {
      metadata: { name: 'api', namespace: 'web' },
      spec: { deploy: spec },
      status: { newestRelease: 'v0.4.0', deploys },
    } as unknown as Unit
    return act(async () =>
      root!.render(
        createElement(
          SessionContext.Provider,
          { value: session },
          createElement(UnitDeploys, { unit, targets: places, writer }),
        ),
      ),
    )
  }
  await draw(entries)
  return { sent, answers, draw }
}
const said = () => host.textContent ?? ''
const find = (label: string) =>
  [...host.querySelectorAll('button')].find((b) => b.textContent?.startsWith(label)) as HTMLButtonElement | undefined
const press = (label: string) => act(async () => find(label)!.click())
const submit = () => host.querySelector<HTMLButtonElement>('form [type=submit]')!
const pick = (value: string) =>
  act(async () => {
    const select = host.querySelector('select')!
    select.value = value
    select.dispatchEvent(new Event('change', { bubbles: true }))
  })
const type = (value: string) =>
  act(async () => {
    const input = host.querySelector('input')!
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(input, value)
    input.dispatchEvent(new Event('input', { bubbles: true }))
  })

describe('going back (#994)', () => {
  const now = [runs('staging', 'v0.4.0'), runs('prod', 'v0.4.0', { before: ['v0.3.1', 'v0.3.0'] })]

  it('says what it means, then sends the entry as read with the version', async () => {
    const { sent } = await show(deploy, now)
    await press('Go back to v0.3.1')
    expect(said()).toContain('The data is not put back.')
    expect(said()).toContain('It sets off at once, whatever staging runs. This is your yes for it.')
    expect(sent).toEqual([])
    await press('Go back to v0.3.1')
    expect(sent).toEqual([['web', 'api', 1, deploy[1], 'v0.3.1']])
    expect(host.querySelector('[role=status]')!.textContent).toBe('Saved: prod goes to v0.3.1. Newer versions wait.')
    expect(document.activeElement).toBe(host.querySelector('[role=status]'))
  })

  it('says which places wait with it, and that one on its way ends first', async () => {
    await show(deploy, [runs('staging', 'v0.4.0', { phase: 'Deploying', wantedVersion: 'v0.5.0' })])
    await press('Go back to v0.4.0')
    expect(said()).toContain('also in prod, which comes after it')
    expect(said()).toContain('v0.5.0 is on its way there now, and has to end first.')
    expect(said()).not.toContain('your yes')
  })

  it('takes a version typed by hand, but none newer than what ran there', async () => {
    const { sent } = await show(deploy, now)
    await press('Go back to v0.3.1')
    await pick('')
    expect(submit().disabled).toBe(true)
    await type('v0.9.0')
    expect(said()).toContain('v0.9.0 is newer than what ran there.')
    expect(submit().disabled).toBe(true)
    await type('v0.2.7')
    await press('Go back to v0.2.7')
    expect(sent[0][4]).toBe('v0.2.7')
  })

  it('asks for the version where what ran before isn’t known', async () => {
    await show(deploy, [runs('prod', 'v0.4.0')])
    await press('Go back to an earlier version')
    expect(host.querySelector('select')).toBeNull()
    expect(said()).toContain('What ran there before isn’t known yet. Write it as the release is named, such as v0.4.0.')
  })

  it('keeps the entry it showed, and looks again once somebody changed it', async () => {
    const { answers, sent, draw } = await show(deploy, now)
    await press('Go back to v0.3.1')
    const changed = [deploy[0], { ...deploy[1], approved: 'v0.5.0' }]
    await draw(changed)
    answers.error = new ApiError(422, STALE_VERSION)
    await press('Go back to v0.3.1')
    expect(said()).toContain(STALE_VERSION)
    answers.error = undefined
    await press('Look again')
    expect(said()).not.toContain(STALE_VERSION)
    await press('Go back to v0.3.1')
    expect(sent).toEqual([['web', 'api', 1, changed[1], 'v0.3.1']])
  })

  it('shows what is kept, and follows new versions again after a second click', async () => {
    const kept = [deploy[0], { ...deploy[1], version: 'v0.3.1', approved: 'v0.3.1' }]
    const { sent } = await show(kept, [runs('staging', 'v0.4.0'), runs('prod', 'v0.3.1', { before: ['v0.4.0'] })])
    expect(said()).toContain('Kept on v0.3.1. Newer versions wait until you follow new versions again.')
    await press('Follow new versions again')
    expect(said()).toContain('v0.4.0, the newest version, then waits for your yes. It ran there before')
    expect(sent).toEqual([])
    await press('Follow new versions')
    expect(sent).toEqual([['web', 'api', 1, kept[1], undefined]])
  })

  it('says when there is no such release', async () => {
    const kept = [{ target: 'prod', version: 'v0.0.9', approved: 'v0.0.9' }]
    await show(kept, [runs('prod', 'v0.4.0', { wantedVersion: 'v0.0.9', phase: 'Failed', reason: 'ReleaseNotFound' })])
    expect(said()).toContain('There is no release named v0.0.9, so what is in prod stays.')
  })

  it('offers nothing on a page of releases, nor to who may not act, who sees why', async () => {
    const page = { metadata: { name: 'prod' }, spec: { github: { repository: 'a/b' } } } as unknown as DeployTarget
    await show(deploy, now, ACTING, [page])
    expect(find('Go back')).toBeUndefined()
    await act(async () => root?.unmount())
    host.remove()
    await show([{ ...deploy[1], version: 'v0.3.1' }], [now[1]], OFF)
    expect(said()).toContain('Kept on v0.3.1.')
    expect(host.querySelectorAll('button')).toHaveLength(0)
    expect(said()).toContain('go back to an earlier version')
  })
})
