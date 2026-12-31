// @vitest-environment happy-dom

// Where a Crew publishes is its Problem's when the Problem sets it
// (docs/plans/done/brief-release-target.md): the Crew page says so, its release
// form changes the Problem's spec.releases entry, and a Crew changed under its
// Problem shows both targets and the two ways to settle it, each a patch that
// tests the resourceVersion it was worked out from.

import { act, createElement } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterAll, afterEach, beforeAll, describe, expect, it, vi } from 'vitest'
import { LiveProblemWriter } from '../../k8s/problems'
import { PROBLEM_PUBLISH_RELEASES, LABEL_PROBLEM, LiveCrewWriter, type PublishReleases } from '../../k8s/crews'
import type { UiSession } from '../../k8s/session'
import type { SettingsWriter } from '../../k8s/settings'
import type { Problem, Crew } from '../../k8s/types'
import { SessionContext } from '../../lib/hooks'
import { CrewPage } from './CrewPage'
import { resetPrefsForTest, setPrefsForTest } from '../../lib/prefs'

// These specs read the pages as Advanced mode shows them: kinds, conditions and kubectl
// lines (#572, D1). test/words.e2e.mjs walks every page with it off.
beforeAll(() => setPrefsForTest({ advanced: 'on' }))
afterAll(() => resetPrefsForTest())

declare global {
  var IS_REACT_ACT_ENVIRONMENT: boolean
}
globalThis.IS_REACT_ACT_ENVIRONMENT = true

const OLD: PublishReleases = {
  github: { repository: 'JairJosafath/cel-lens', tokenSecretRef: { name: 'cel-lens-github' } },
}
const NEW: PublishReleases = {
  github: { repository: 'JairJosafath/private-cel-lens', tokenSecretRef: { name: 'cel-lens-github' } },
}
const REQUESTS = { mode: 'Ask' as const, authors: ['ada'] }

/** A Crew publishing to `publish`; with `problem`, made by Problem cel-lens, which last set `problem` on it. */
function crew(publish: PublishReleases | undefined, problem?: PublishReleases): Crew {
  const held = problem && JSON.stringify(problem) !== JSON.stringify(publish)
  return {
    metadata: {
      name: 'cli',
      namespace: 'cel-lens',
      resourceVersion: '5',
      ...(problem
        ? {
            labels: { [LABEL_PROBLEM]: 'cel-lens' },
            annotations: { [PROBLEM_PUBLISH_RELEASES]: JSON.stringify(problem) },
          }
        : {}),
    },
    spec: {
      unitRef: { name: 'cli' },
      implementer: { name: 'i' },
      reviewer: { name: 'r' },
      tagReleases: true,
      ...(publish ? { publishReleases: publish } : {}),
    },
    status: problem
      ? {
          conditions: [
            {
              type: 'ReleaseTarget',
              status: held ? 'False' : 'True',
              reason: held ? 'DiffersFromProblem' : 'SetByProblem',
              message: '',
              lastTransitionTime: '2026-10-12T09:00:00Z',
            },
          ],
        }
      : {},
  }
}

const PROBLEM: Problem = {
  metadata: { name: 'cel-lens', namespace: 'cel-lens', resourceVersion: '41' },
  spec: {
    idea: 'A CEL playground',
    releases: [
      { unit: 'engine', ...NEW },
      { unit: 'cli', ...OLD, requests: REQUESTS },
    ],
  },
}

const ACTING: UiSession = { actions: true, mode: 'oidc', user: { name: 'ada', groups: [] }, settings: true }
/** Answers in which projects the person may change the settings. */
const rights = (projects: string[]) =>
  ({ rights: async () => ({ projects, acts: ['cel-lens'], newProject: false }) }) as unknown as SettingsWriter

let root: Root | undefined
let host: HTMLElement | undefined

afterEach(async () => {
  await act(async () => root?.unmount())
  host?.remove()
})

beforeAll(() => {
  // The page's links read the URL they are on.
  window.history.replaceState(null, '', '/')
})

/** Renders the Crew's page acting, with both writers sending to one faked API; resolves to the page and the calls. */
async function render(c: Crew, problems: Problem[] = [PROBLEM], settles = ['cel-lens']) {
  const fetchImpl = vi.fn(
    async () => new Response('{}', { status: 200, headers: { 'content-type': 'application/json' } }),
  )
  host = document.createElement('div')
  document.body.append(host)
  root = createRoot(host)
  const page = createElement(CrewPage, {
    crew: c,
    agents: [],
    tasks: [],
    units: [],
    standards: [],
    problems,
    project: undefined,
    changes: [],
    crews: [],
    settings: rights(settles),
    writer: new LiveCrewWriter('k8s', fetchImpl),
    problemWriter: new LiveProblemWriter('k8s', fetchImpl),
  })
  await act(async () => root!.render(createElement(SessionContext.Provider, { value: ACTING }, page)))
  /** The patches sent, as [the object's kind and name, its ops]. */
  const sent = () =>
    (fetchImpl.mock.calls as unknown as [string, RequestInit][]).map(([url, init]) => [
      url.replace(/^.*\/(crews|problems)\/(.*)$/, '$1/$2'),
      JSON.parse(init.body as string),
    ])
  return { page: host, sent }
}

function button(page: HTMLElement, text: string): HTMLButtonElement {
  const b = [...page.querySelectorAll('button')].find((x) => x.textContent?.startsWith(text))
  if (!b) throw new Error(`no button ${text}`)
  return b
}

function type(page: HTMLElement, label: string, value: string) {
  const id = [...page.querySelectorAll('label')].find((l) => l.textContent?.startsWith(label))!.htmlFor
  const input = page.querySelector<HTMLInputElement>(`[id="${id}"]`)!
  Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(input, value)
  input.dispatchEvent(new Event('input', { bubbles: true }))
}

const releasesText = (page: HTMLElement) =>
  page.querySelector('[aria-labelledby="crew-release"] .panel-text')!.textContent

describe('a Crew with no Problem setting its target', () => {
  it('says where it publishes and saves the target on the Crew', async () => {
    const { page, sent } = await render(crew(OLD), [])
    expect(releasesText(page)).toContain('It publishes them to JairJosafath/cel-lens.')
    expect(page.textContent).not.toContain('set by')
    expect(page.textContent).toContain('Publish releases to GitHub')
    await act(async () => type(page, 'Repository', 'JairJosafath/private-cel-lens'))
    await act(async () => button(page, 'Save release settings').click())
    expect(sent()).toEqual([
      [
        'crews/cli',
        [
          { op: 'test', path: '/metadata/resourceVersion', value: '5' },
          { op: 'add', path: '/spec/publishReleases', value: NEW },
        ],
      ],
    ])
  })
})

describe('a Crew whose Problem sets its target', () => {
  it('says so with a link to the Problem', async () => {
    const { page } = await render(crew(OLD, OLD))
    expect(releasesText(page)).toContain('It publishes them to JairJosafath/cel-lens, set by Problem cel-lens')
    const link = page.querySelector<HTMLAnchorElement>('[aria-labelledby="crew-release"] .panel-text a')!
    expect(link.textContent).toBe('Problem cel-lens')
    expect(link.getAttribute('href')).toContain('cel-lens')
    expect(page.textContent).not.toContain('Publish releases to GitHub')
    expect(page.textContent).toContain('saving changes its releases entry for cli')
  })

  it('saves a new target in the Problem’s entry, keeping its requests, and tag and prepare on the Crew', async () => {
    const { page, sent } = await render(crew(OLD, OLD))
    await act(async () => type(page, 'Repository', 'JairJosafath/private-cel-lens'))
    await act(async () => page.querySelector<HTMLInputElement>('.crew-check input')!.click())
    await act(async () => button(page, 'Save release settings').click())
    expect(sent()).toEqual([
      ['crews/cli', [{ op: 'add', path: '/spec/tagReleases', value: false }]],
      [
        'problems/cel-lens',
        [
          { op: 'test', path: '/metadata/resourceVersion', value: '41' },
          {
            op: 'add',
            path: '/spec/releases',
            value: [
              { unit: 'engine', ...NEW },
              { unit: 'cli', ...NEW, requests: REQUESTS },
            ],
          },
        ],
      ],
    ])
  })

  it('shows no publish fields when the page doesn’t have the Problem', async () => {
    const { page } = await render(crew(OLD, OLD), [])
    expect(page.textContent).toContain('change it in the app’s settings')
    expect(page.textContent).not.toContain('Repository')
  })
})

describe('a Crew changed under its Problem', () => {
  it('shows both targets and the two answers instead of the publish fields', async () => {
    const { page } = await render(crew(NEW, OLD))
    expect(releasesText(page)).toContain(
      'It publishes nothing for now: the Crew was changed to publish to JairJosafath/private-cel-lens, but Problem cel-lens says JairJosafath/cel-lens.',
    )
    expect(page.textContent).not.toContain('Repository')
    expect(button(page, 'Use the crew’s target').textContent).toContain('JairJosafath/private-cel-lens')
    expect(button(page, 'Put the app’s back').textContent).toContain('JairJosafath/cel-lens')
  })

  it('uses the Crew’s target by writing the Problem’s entry', async () => {
    const { page, sent } = await render(crew(NEW, OLD))
    await act(async () => button(page, 'Use the crew’s target').click())
    expect(sent()).toEqual([
      [
        'problems/cel-lens',
        [
          { op: 'test', path: '/metadata/resourceVersion', value: '41' },
          {
            op: 'add',
            path: '/spec/releases',
            value: [
              { unit: 'engine', ...NEW },
              { unit: 'cli', ...NEW, requests: REQUESTS },
            ],
          },
        ],
      ],
    ])
  })

  it('puts the Problem’s back by writing the Crew', async () => {
    const { page, sent } = await render(crew(NEW, OLD))
    await act(async () => button(page, 'Put the app’s back').click())
    expect(sent()).toEqual([
      [
        'crews/cli',
        [
          { op: 'test', path: '/metadata/resourceVersion', value: '5' },
          { op: 'add', path: '/spec/publishReleases', value: OLD },
        ],
      ],
    ])
  })

  it('removes the Problem’s entry when the Crew was changed to publish nowhere', async () => {
    const { page, sent } = await render(crew(undefined, OLD))
    expect(releasesText(page)).toContain('the Crew was changed to publish nowhere')
    await act(async () => button(page, 'Publish nowhere').click())
    expect(sent()).toEqual([
      [
        'problems/cel-lens',
        [
          { op: 'test', path: '/metadata/resourceVersion', value: '41' },
          { op: 'add', path: '/spec/releases', value: [{ unit: 'engine', ...NEW }] },
        ],
      ],
    ])
  })

  it('offers who may only act what sends no token anywhere new', async () => {
    const moves = await render(crew(NEW, OLD), [PROBLEM], [])
    const offered = (page: HTMLElement) =>
      [...page.querySelectorAll('.crew-held button')].map((b) => b.textContent?.split(':')[0])
    expect(offered(moves.page)).toEqual([])
    expect(moves.page.textContent).toContain('Where releases go, and with which token, is a setting.')
    await act(async () => root!.unmount())
    host!.remove()
    const stops = await render(crew(undefined, OLD), [PROBLEM], [])
    expect(offered(stops.page)).toEqual(['Publish nowhere'])
    await act(async () => root!.unmount())
    host!.remove()
    const prefix = await render(crew({ ...OLD, tagPrefix: 'cli-' }, OLD), [PROBLEM], [])
    expect(offered(prefix.page)).toEqual(['Use the crew’s target', 'Put the app’s back'])
  })
})
