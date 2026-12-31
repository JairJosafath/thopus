// @vitest-environment happy-dom

// An app's releases on GitHub (#1046): whose issues are requests is sent as the whole list, with a test of the app it
// was worked out from, and is refused when the entry changed since the form opened. The token's own writes are in
// test/releases.e2e.mjs, through the server.

import { act, createElement } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { LiveProblemWriter } from '../../k8s/problems'
import type { SettingsWriter } from '../../k8s/settings'
import type { Problem, ProblemRelease } from '../../k8s/types'
import { SessionContext } from '../../lib/hooks'
import { ReleasesToGitHub } from './ReleasesToGitHub'

declare global {
  var IS_REACT_ACT_ENVIRONMENT: boolean
}
globalThis.IS_REACT_ACT_ENVIRONMENT = true

const cli: ProblemRelease = {
  unit: 'cli',
  github: { repository: 'me/cli', tokenSecretRef: { name: 'by-hand' } },
  requests: { mode: 'Ask', authors: ['ada'], accepted: [3] },
}
const api: ProblemRelease = { unit: 'api', github: { repository: 'me/api', tokenSecretRef: { name: 'by-hand' } } }
const app = (releases: ProblemRelease[], resourceVersion: string): Problem => ({
  apiVersion: 'factory.thopus.io/v1beta1',
  kind: 'Problem',
  metadata: { name: 'tools', namespace: 'webshop', resourceVersion },
  spec: { idea: 'Tools', releases },
})
const CONFLICT = 'Problem webshop/tools changed since this page showed it, so nothing was saved'
const answer = (code: number) =>
  new Response(JSON.stringify(code === 200 ? app([], '9') : { kind: 'Status', code, message: CONFLICT }), {
    status: code,
    headers: { 'content-type': 'application/json' },
  })

let root: Root | undefined
let host: HTMLElement

afterEach(async () => {
  await act(async () => root?.unmount())
  host.remove()
})

const show = (problem: Problem, fetchImpl: typeof fetch) =>
  act(async () =>
    root!.render(
      createElement(
        SessionContext.Provider,
        { value: { actions: true, mode: 'service-account', user: null } },
        createElement(ReleasesToGitHub, {
          problem,
          project: undefined,
          crews: [],
          settings: {} as SettingsWriter,
          writer: new LiveProblemWriter('k8s', fetchImpl),
        }),
      ),
    ),
  )
async function open(problem: Problem, code = 200) {
  const fetchImpl = vi.fn(async () => answer(code))
  host = document.createElement('div')
  document.body.append(host)
  root = createRoot(host)
  await show(problem, fetchImpl)
  return fetchImpl
}
const press = (name: string) =>
  act(async () => [...host.querySelectorAll('button')].find((b) => b.textContent === name)!.click())
async function type(label: string, value: string) {
  const { htmlFor } = [...host.querySelectorAll('label')].find((l) => l.textContent?.startsWith(label))!
  const el = document.getElementById(htmlFor) as HTMLInputElement | HTMLSelectElement
  const select = el.tagName === 'SELECT'
  const proto = select ? HTMLSelectElement.prototype : HTMLInputElement.prototype
  await act(async () => {
    Object.getOwnPropertyDescriptor(proto, 'value')!.set!.call(el, value)
    el.dispatchEvent(new Event(select ? 'change' : 'input', { bubbles: true }))
  })
}
const sent = (fetchImpl: Awaited<ReturnType<typeof open>>) =>
  JSON.parse((fetchImpl.mock.calls[0] as unknown as [string, RequestInit])[1].body as string) as unknown[]

describe('an app’s releases on GitHub (#1046)', () => {
  it('changes whose issues are requests, keeping the answers, the other parts and what the app became meanwhile', async () => {
    const fetchImpl = await open(app([cli], '5'))
    await press('Change its requests for cli')
    await show(app([cli, api], '6'), fetchImpl)
    await type('Each request', 'On')
    await type('Teams that may ask', 'acme/makers')
    await press('Save')
    const requests = { mode: 'On', authors: ['ada'], teams: ['acme/makers'], accepted: [3] }
    expect(sent(fetchImpl)).toEqual([
      { op: 'test', path: '/metadata/resourceVersion', value: '6' },
      { op: 'add', path: '/spec/releases', value: [{ ...cli, requests }, api] },
    ])
    expect(host.querySelector('[role="status"]')?.textContent).toBe('Saved.')
  })

  it('reads none any more, and keeps who may ask', async () => {
    const fetchImpl = await open(app([cli], '5'))
    await press('Change its requests for cli')
    await type('Each request', 'Off')
    await press('Save')
    expect(sent(fetchImpl)[1]).toMatchObject({ value: [{ ...cli, requests: { ...cli.requests, mode: 'Off' } }] })
  })

  it('sends nothing when the entry changed since the form opened, and says so when the server refuses it', async () => {
    const changed = await open(app([cli], '5'))
    await press('Change its requests for cli')
    await show(app([{ ...cli, requests: { ...cli.requests, authors: ['grace'] } }], '6'), changed)
    await press('Save')
    expect(changed).not.toHaveBeenCalled()
    expect(host.querySelector('[role="alert"]')?.textContent).toContain('Somebody changed this entry')
    await act(async () => root?.unmount())
    host.remove()

    await open(app([cli], '5'), 409)
    await press('Change its requests for cli')
    await press('Save')
    expect(host.querySelector('[role="alert"]')?.textContent).toContain(CONFLICT)
  })

  it('shows what somebody set by hand, and offers no token form where nobody signs in', async () => {
    await open(app([api], '5'))
    const text = host.textContent!
    expect(text).toContain('api, to me/api')
    expect(text).toContain('Nobody signs in to this page')
    expect(text).not.toMatch(/by-hand|Replace the token|Stop publishing/)
  })
})
