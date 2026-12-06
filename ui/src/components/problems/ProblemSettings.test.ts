// @vitest-environment happy-dom

// A Problem's releases are sent as the whole list, so each change names the
// Problem it was worked out from: one changed meanwhile (another person, or
// kubectl) refuses it, and the page says so rather than overwrite the change.

import { act, createElement } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { LiveProblemWriter } from '../../k8s/problems'
import type { UiSession } from '../../k8s/session'
import type { Problem } from '../../k8s/types'
import { SessionContext } from '../../lib/hooks'
import { ProblemSettings } from './ProblemSettings'

declare global {
  var IS_REACT_ACT_ENVIRONMENT: boolean
}
globalThis.IS_REACT_ACT_ENVIRONMENT = true

const ACTING: UiSession = { actions: true, mode: 'service-account', user: null }
const cli = { unit: 'cli', github: { repository: 'me/cli', tokenSecretRef: { name: 'gh' } } }
const problem: Problem = {
  apiVersion: 'factory.thopus.io/v1beta1',
  kind: 'Problem',
  metadata: { name: 'tools', namespace: 'webshop', resourceVersion: '5' },
  spec: { idea: 'Tools', releases: [cli] },
}

/** The UI server's answer to a releases write worked out from a Problem that has changed since. */
const CONFLICT =
  'Problem webshop/tools changed since this page showed it, so nothing was saved: check its settings as they are now and make the change again'
function answer(code: number): Response {
  const body =
    code === 409
      ? { kind: 'Status', status: 'Failure', code, reason: 'Conflict', message: CONFLICT }
      : { ...problem, spec: { ...problem.spec, releases: [] } }
  return new Response(JSON.stringify(body), { status: code, headers: { 'content-type': 'application/json' } })
}

let root: Root | undefined
let host: HTMLElement | undefined

afterEach(async () => {
  await act(async () => root?.unmount())
  host?.remove()
})

/** Renders the settings, clicks Remove on the cli release, and resolves to the page and the patch it sent. */
async function removeCli(code: number) {
  const fetchImpl = vi.fn(async () => answer(code))
  host = document.createElement('div')
  document.body.append(host)
  root = createRoot(host)
  await act(async () =>
    root!.render(
      createElement(
        SessionContext.Provider,
        { value: ACTING },
        createElement(ProblemSettings, { problem, writer: new LiveProblemWriter('k8s', fetchImpl) }),
      ),
    ),
  )
  const remove = host.querySelector<HTMLButtonElement>('button[aria-label="Stop publishing cli"]')!
  await act(async () => remove.click())
  expect(fetchImpl).toHaveBeenCalledTimes(1)
  const [, init] = fetchImpl.mock.calls[0] as unknown as [string, RequestInit]
  return { page: host, ops: JSON.parse(init.body as string) as unknown[] }
}

describe("a Problem's releases", () => {
  it('are sent with a test of the resourceVersion the page shows', async () => {
    const { page, ops } = await removeCli(200)
    expect(ops).toEqual([
      { op: 'test', path: '/metadata/resourceVersion', value: '5' },
      { op: 'add', path: '/spec/releases', value: [] },
    ])
    expect(page.querySelector('[role="alert"]')).toBeNull()
  })

  it('refused because the Problem changed meanwhile, say so on the page', async () => {
    const { page } = await removeCli(409)
    expect(page.querySelector('[role="alert"]')?.textContent).toBe(CONFLICT)
    // Nothing changed here: the list still shows what the Problem had.
    expect(page.querySelector('button[aria-label="Stop publishing cli"]')).not.toBeNull()
  })
})

/** Types `value` into the add form's input labelled `label`, as a person does. */
function type(page: HTMLElement, label: string, value: string) {
  const form = page.querySelector('form[aria-label="Publish an app\'s releases"]')!
  const id = [...form.querySelectorAll('label')].find((l) => l.textContent?.startsWith(label))!.htmlFor
  const input = form.querySelector<HTMLInputElement>(`[id="${id}"]`)!
  Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(input, value)
  input.dispatchEvent(new Event('input', { bubbles: true }))
}

/** Renders a Problem that made the Unit engine, adds its release with `fields` typed in, and resolves to the page and the releases sent. */
async function addEngine(fields: [string, string][]) {
  const fetchImpl = vi.fn(async () => answer(200))
  const made: Problem = { ...problem, status: { created: [{ kind: 'Unit', name: 'engine' }] } }
  host = document.createElement('div')
  document.body.append(host)
  root = createRoot(host)
  await act(async () =>
    root!.render(
      createElement(
        SessionContext.Provider,
        { value: ACTING },
        createElement(ProblemSettings, { problem: made, writer: new LiveProblemWriter('k8s', fetchImpl) }),
      ),
    ),
  )
  for (const [label, value] of fields) await act(async () => type(host!, label, value))
  const page = host
  const hint = () => page.querySelector('form[aria-label="Publish an app\'s releases"]')!.textContent ?? ''
  const shown = hint()
  const add = [...host.querySelectorAll('button')].find((b) => b.textContent === 'Publish its releases')!
  await act(async () => add.click())
  expect(fetchImpl).toHaveBeenCalledTimes(1)
  const [, init] = fetchImpl.mock.calls[0] as unknown as [string, RequestInit]
  const ops = JSON.parse(init.body as string) as { path: string; value: unknown }[]
  return { shown, releases: ops.find((o) => o.path === '/spec/releases')!.value as unknown[] }
}

describe("a Problem's release form", () => {
  const github = { repository: 'me/tools', tokenSecretRef: { name: 'gh' } }
  const base: [string, string][] = [
    ['GitHub repository', 'me/tools'],
    ['Token Secret', 'gh'],
  ]

  it('sends no source when the folder is empty', async () => {
    const { releases } = await addEngine(base)
    expect(releases).toEqual([cli, { unit: 'engine', github }])
  })

  it('sends the source folder, showing the tag it defaults to', async () => {
    const { shown, releases } = await addEngine([...base, ['Source folder', 'engine']])
    expect(shown).toContain('The source is tagged engine/vX.Y.Z.')
    expect(releases).toEqual([cli, { unit: 'engine', github, source: { path: 'engine' } }])
  })

  it('sends a source tag prefix typed in, and tags with it', async () => {
    const { shown, releases } = await addEngine([...base, ['Source folder', 'engine'], ['Source tag prefix', 'core/']])
    expect(shown).toContain('The source is tagged core/vX.Y.Z.')
    expect(releases).toEqual([cli, { unit: 'engine', github, source: { path: 'engine', tagPrefix: 'core/' } }])
  })

  it('lists an entry’s source folder and the tag it makes', () => {
    const withSource: Problem = { ...problem, spec: { ...problem.spec, releases: [{ ...cli, source: { path: '.' } }] } }
    host = document.createElement('div')
    document.body.append(host)
    root = createRoot(host)
    act(() =>
      root!.render(
        createElement(
          SessionContext.Provider,
          { value: ACTING },
          createElement(ProblemSettings, { problem: withSource, writer: new LiveProblemWriter('k8s', vi.fn()) }),
        ),
      ),
    )
    expect(host.textContent).toContain('source in ., tags v…')
  })
})
