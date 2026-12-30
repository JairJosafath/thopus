// @vitest-environment happy-dom

// The Problem forms check none of the CRD's rules: they send what the person
// typed, and a write the API server refuses shows the server's own message.

import { act, createElement, type ReactElement } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { LiveProblemWriter } from '../../k8s/problems'
import type { GitProvider } from '../../k8s/types'
import { NewProblem } from './NewProblem'
import { PromptForm } from './PromptForm'

declare global {
  var IS_REACT_ACT_ENVIRONMENT: boolean
}
globalThis.IS_REACT_ACT_ENVIRONMENT = true

// Six times Vitest's 5 s default, for this file only: its cases take
// milliseconds alone, and one took 7.7 s beside two make checks, which
// aborts make check before the Go tests run (#1294). A hung case still fails.
vi.setConfig({ testTimeout: 30_000 })

/** The API server's answer to a write a CRD rule refuses. */
function refused(message: string): Response {
  return new Response(JSON.stringify({ kind: 'Status', status: 'Failure', code: 422, reason: 'Invalid', message }), {
    status: 422,
    headers: { 'content-type': 'application/json' },
  })
}

let root: Root | undefined
let host: HTMLElement | undefined

async function render(element: ReactElement): Promise<HTMLElement> {
  host = document.createElement('div')
  document.body.append(host)
  root = createRoot(host)
  await act(async () => root!.render(element))
  return host
}

afterEach(async () => {
  await act(async () => root?.unmount())
  host?.remove()
})

/** Types value into a React-controlled field, as a person would. */
async function type(field: HTMLInputElement | HTMLTextAreaElement, value: string) {
  const proto = Object.getPrototypeOf(field) as object
  await act(async () => {
    Object.getOwnPropertyDescriptor(proto, 'value')!.set!.call(field, value)
    field.dispatchEvent(new Event('input', { bubbles: true }))
  })
}

async function submit(form: HTMLFormElement) {
  await act(async () => {
    form.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
  })
}

describe('a refused Problem create', () => {
  const message =
    'Problem.factory.thopus.io "plant-care" is invalid: spec.parallel: Invalid value: 9: spec.parallel in body should be less than or equal to 5'

  it('sends what was typed and shows the API server’s message', async () => {
    const fetchImpl = vi.fn(async () => refused(message))
    const page = await render(
      createElement(NewProblem, { namespace: 'webshop', taken: [], writer: new LiveProblemWriter('k8s', fetchImpl) }),
    )
    await type(page.querySelector('textarea')!, 'Plant care reminders')
    await type(page.querySelector<HTMLInputElement>('input[id$="-parallel"]')!, '9')
    const button = page.querySelector<HTMLButtonElement>('button[type="submit"]')!
    expect(button.disabled).toBe(false)
    await submit(page.querySelector('form')!)

    expect(fetchImpl).toHaveBeenCalledTimes(1)
    const [, init] = fetchImpl.mock.calls[0] as unknown as [string, RequestInit]
    expect(JSON.parse(init.body as string).spec).toEqual({ idea: 'Plant care reminders', parallel: 9 })
    expect(page.querySelector('[role="alert"]')?.textContent).toBe(message)
    expect(page.querySelector('[role="status"]')).toBeNull()
  })

  it.each([
    ['', undefined],
    [' 3 ', 3],
    ['abc', 'abc'],
    ['2.5', '2.5'],
  ])('sends parallel %j as %j, for the server to judge', async (typed, sent) => {
    const fetchImpl = vi.fn(async () => new Response('{}', { status: 201 }))
    const page = await render(
      createElement(NewProblem, { namespace: 'webshop', taken: [], writer: new LiveProblemWriter('k8s', fetchImpl) }),
    )
    await type(page.querySelector('textarea')!, 'Plant care reminders')
    await type(page.querySelector<HTMLInputElement>('input[id$="-parallel"]')!, typed)
    await submit(page.querySelector('form')!)
    const [, init] = fetchImpl.mock.calls[0] as unknown as [string, RequestInit]
    expect(JSON.parse(init.body as string).spec.parallel).toBe(sent)
  })

  it('takes any name and leaves its rule to the server', async () => {
    const fetchImpl = vi.fn(async () =>
      refused(
        'Problem.factory.thopus.io "Plant Care" is invalid: metadata.name: Invalid value: "Plant Care": a lowercase RFC 1123 subdomain must consist of lower case alphanumeric characters',
      ),
    )
    const page = await render(
      createElement(NewProblem, { namespace: 'webshop', taken: [], writer: new LiveProblemWriter('k8s', fetchImpl) }),
    )
    await type(page.querySelector('textarea')!, 'Plant care reminders')
    await type(page.querySelector<HTMLInputElement>('input[id$="-name"]')!, 'Plant Care')
    expect(page.querySelector<HTMLButtonElement>('button[type="submit"]')!.disabled).toBe(false)
    await submit(page.querySelector('form')!)
    expect(page.querySelector('[role="alert"]')?.textContent).toMatch(
      /^Problem.factory.thopus.io "Plant Care" is invalid: metadata.name/,
    )
  })
})

describe('the Git host of a new app (#982)', () => {
  const git = (name: string, works = true): GitProvider => ({
    metadata: { name, namespace: 'webshop' },
    spec: { provider: 'github', owner: 'acme', credentialsSecretRef: { name: 'c' } },
    status: works ? { operatorLogin: 'bot' } : {},
  })
  const form = async (props: { hosts?: GitProvider[]; hostsLoading?: boolean }) => {
    const fetchImpl = vi.fn(async () => new Response('{}', { status: 201 }))
    const writer = new LiveProblemWriter('k8s', fetchImpl)
    const page = await render(createElement(NewProblem, { namespace: 'webshop', taken: [], writer, ...props }))
    await type(page.querySelector('textarea')!, 'Plant care reminders')
    const sent = async () => {
      await submit(page.querySelector('form')!)
      const [, init] = fetchImpl.mock.calls[0] as unknown as [string, RequestInit]
      return JSON.parse(init.body as string).spec.gitProviderRef
    }
    return { page, fetchImpl, sent }
  }

  it('asks nothing with one, and uses it whatever its name', async () => {
    const { page, sent } = await form({ hosts: [git('forge')] })
    expect(page.textContent).not.toContain('Git host')
    expect(await sent()).toEqual({ name: 'forge' })
  })

  it('says so when the only one doesn’t work', async () => {
    const { page, sent } = await form({ hosts: [git('forge', false)] })
    expect(page.querySelector('.git-host-note')?.textContent).toContain('GitHub (forge): Has not answered yet.')
    expect(await sent()).toEqual({ name: 'forge' })
  })

  it('asks with several, says which is first, and sends the one picked', async () => {
    const { page, sent } = await form({ hosts: [git('forge'), git('gitea')] })
    const select = [...page.querySelectorAll('select')].find((s) => s.labels?.[0]?.textContent === 'Git host')!
    expect(select.value).toBe('gitea')
    expect(page.textContent).toContain('GitHub (gitea) is chosen first.')
    await act(async () => {
      select.value = 'forge'
      select.dispatchEvent(new Event('change', { bubbles: true }))
    })
    expect(await sent()).toEqual({ name: 'forge' })
  })

  it('makes no app before it knows the hosts', async () => {
    const { page, fetchImpl } = await form({ hosts: [], hostsLoading: true })
    expect(page.querySelector<HTMLButtonElement>('button[type="submit"]')!.disabled).toBe(true)
    await submit(page.querySelector('form')!)
    expect(fetchImpl).not.toHaveBeenCalled()
  })

  it('names none when they can’t be read, and says where the app goes', async () => {
    const { page, sent } = await form({})
    expect(page.textContent).toContain('can’t be read now. The app goes to the one named gitea.')
    expect(await sent()).toBeUndefined()
  })
})

describe('a refused prompt', () => {
  it('shows the API server’s message and keeps the prompt', async () => {
    const message =
      'Problem.factory.thopus.io "returns" is invalid: spec.prompts: Invalid value: a Problem lists at most 50 prompts: in the write that appends, drop the oldest prompts rounds have planned (status.promptsPlanned counts them) and raise promptsRetired by as many'
    const fetchImpl = vi.fn(async () => refused(message))
    const page = await render(
      createElement(PromptForm, {
        namespace: 'webshop',
        name: 'returns',
        writer: new LiveProblemWriter('k8s', fetchImpl),
        needsInput: false,
      }),
    )
    const input = page.querySelector('textarea')!
    await type(input, 'Only unopened items')
    await submit(page.querySelector('form')!)
    expect(fetchImpl).toHaveBeenCalledTimes(1)
    expect(page.querySelector('[role="alert"]')?.textContent).toBe(message)
    expect(input.value).toBe('Only unopened items')
  })
})
