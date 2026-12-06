// @vitest-environment happy-dom

// Pause runs and Resume on a Problem's page and a Crew's page (#1995): each
// button patches spec.pauseRuns, pausing with spec.paused as the CRD needs, and
// shows its state from spec.pauseRuns. A Resume of a Problem or Crew whose runs
// are paused unsets pauseRuns too, so the API takes it.

import { act, createElement } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { LiveProblemWriter } from '../k8s/problems'
import { LiveCrewWriter } from '../k8s/crews'
import type { Problem, Crew } from '../k8s/types'
import { ProblemPage } from './objects/ProblemPage'
import { CrewPauseButton, CrewPauseRunsButton } from './objects/CrewActions'

declare global {
  var IS_REACT_ACT_ENVIRONMENT: boolean
}
globalThis.IS_REACT_ACT_ENVIRONMENT = true

let root: Root | undefined
let host: HTMLElement | undefined

afterEach(async () => {
  await act(async () => root?.unmount())
  host?.remove()
})

function ok(): Response {
  return new Response('{}', { status: 200, headers: { 'content-type': 'application/json' } })
}

/** Renders `node`, clicks the button named `label`, and resolves to the JSON patch it sent. */
async function click(node: ReturnType<typeof createElement>, label: string, fetchImpl: ReturnType<typeof vi.fn>) {
  host = document.createElement('div')
  document.body.append(host)
  root = createRoot(host)
  await act(async () => root!.render(node))
  const find = () =>
    [...host!.querySelectorAll<HTMLButtonElement>('button')].find(
      (b) => b.textContent === label || b.querySelector('.menu-item-label')?.textContent === label,
    )
  // A running Problem's pause buttons are in its Pause menu (#489, the UX review's R-006): open it first.
  const menu = host.querySelector<HTMLButtonElement>('button[aria-haspopup="menu"]')
  if (!find() && menu) await act(async () => menu.click())
  const button = find()
  expect(button, `a button "${label}"`).toBeDefined()
  await act(async () => button!.click())
  expect(fetchImpl).toHaveBeenCalledTimes(1)
  const [url, init] = fetchImpl.mock.calls[0] as unknown as [string, RequestInit]
  return { url, ops: JSON.parse(init.body as string) as unknown }
}

const problem = (spec: Partial<Problem['spec']> = {}): Problem => ({
  metadata: { name: 'lens', namespace: 'webshop' },
  spec: { idea: 'A CEL lens', ...spec },
})

// The buttons were on the Problem's card; the card now opens the page that has them (docs/plans/done/ui-shell.md).
function problemCard(b: Problem, fetchImpl: ReturnType<typeof vi.fn>) {
  return createElement(ProblemPage, {
    problem: b,
    agents: [],
    writer: new LiveProblemWriter('k8s', fetchImpl as unknown as typeof fetch),
  })
}

describe("a Problem card's Pause runs and Resume", () => {
  it('Pause runs patches pauseRuns with paused', async () => {
    const fetchImpl = vi.fn(async () => ok())
    const { url, ops } = await click(problemCard(problem(), fetchImpl), 'Pause runs', fetchImpl)
    expect(url).toBe('k8s/apis/factory.thopus.io/v1beta1/namespaces/webshop/problems/lens')
    expect(ops).toEqual([
      { op: 'add', path: '/spec/paused', value: true },
      { op: 'add', path: '/spec/pauseRuns', value: true },
    ])
  })

  it('Resume runs, shown while spec.pauseRuns is set, unsets only pauseRuns', async () => {
    const fetchImpl = vi.fn(async () => ok())
    const { ops } = await click(
      problemCard(problem({ paused: true, pauseRuns: true }), fetchImpl),
      'Resume runs',
      fetchImpl,
    )
    expect(ops).toEqual([{ op: 'add', path: '/spec/pauseRuns', value: false }])
  })

  it('Resume of a Problem whose runs are paused unsets pauseRuns too', async () => {
    const fetchImpl = vi.fn(async () => ok())
    const { ops } = await click(problemCard(problem({ paused: true, pauseRuns: true }), fetchImpl), 'Resume', fetchImpl)
    expect(ops).toEqual([
      { op: 'add', path: '/spec/paused', value: false },
      { op: 'add', path: '/spec/pauseRuns', value: false },
    ])
  })

  it('Resume of a Problem only drained patches paused alone, as before', async () => {
    const fetchImpl = vi.fn(async () => ok())
    const { ops } = await click(problemCard(problem({ paused: true }), fetchImpl), 'Resume', fetchImpl)
    expect(ops).toEqual([{ op: 'add', path: '/spec/paused', value: false }])
  })
})

const crew = (spec: Partial<Crew['spec']> = {}): Crew => ({
  metadata: { name: 'orders-api', namespace: 'webshop' },
  spec: { unitRef: { name: 'orders-api' }, implementer: { name: 'i' }, reviewer: { name: 'r' }, ...spec },
})

function crewButtons(c: Crew, fetchImpl: ReturnType<typeof vi.fn>) {
  const writer = new LiveCrewWriter('k8s', fetchImpl as unknown as typeof fetch)
  return createElement('div', null, [
    createElement(CrewPauseRunsButton, { key: 'runs', crew: c, writer }),
    createElement(CrewPauseButton, { key: 'crew', crew: c, writer }),
  ])
}

describe("a Crew's Pause runs and Resume", () => {
  it('Pause runs patches pauseRuns with paused', async () => {
    const fetchImpl = vi.fn(async () => ok())
    const { url, ops } = await click(crewButtons(crew(), fetchImpl), 'Pause runs', fetchImpl)
    expect(url).toBe('k8s/apis/factory.thopus.io/v1beta1/namespaces/webshop/crews/orders-api')
    expect(ops).toEqual([
      { op: 'add', path: '/spec/paused', value: true },
      { op: 'add', path: '/spec/pauseRuns', value: true },
    ])
  })

  it('Resume runs, shown while spec.pauseRuns is set, unsets only pauseRuns', async () => {
    const fetchImpl = vi.fn(async () => ok())
    const { ops } = await click(
      crewButtons(crew({ paused: true, pauseRuns: true }), fetchImpl),
      'Resume runs',
      fetchImpl,
    )
    expect(ops).toEqual([{ op: 'add', path: '/spec/pauseRuns', value: false }])
  })

  it('Resume crew of a Crew whose runs are paused unsets pauseRuns too', async () => {
    const fetchImpl = vi.fn(async () => ok())
    const { ops } = await click(
      crewButtons(crew({ paused: true, pauseRuns: true }), fetchImpl),
      'Resume crew',
      fetchImpl,
    )
    expect(ops).toEqual([
      { op: 'add', path: '/spec/paused', value: false },
      { op: 'add', path: '/spec/pauseRuns', value: false },
    ])
  })
})
