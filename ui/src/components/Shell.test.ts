// @vitest-environment happy-dom

// The shell (docs/plans/done/ui-shell.md, step 1): the sidebar's areas with the
// Decisions count, folded to icons and remembered per browser; the demo chip;
// Search or jump from ⌘K / Ctrl+K or /; the area's primary action; an object's
// page in the drawer over the area; and About with what the footer said.

import { act, createElement } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { emptyFactory, type Connection } from '../k8s/sources'
import type { Chat } from '../k8s/types'
import type { UrlState } from '../lib/hooks'
import { PREF_KEYS, resetPrefsForTest } from '../lib/prefs'
import { redirectArea } from '../model/areas'
import { paletteActions, paletteItems } from '../model/search'
import { Preferences } from './account/Preferences'
import { Shell, type ShellProps } from './Shell'

declare global {
  var IS_REACT_ACT_ENVIRONMENT: boolean
}
globalThis.IS_REACT_ACT_ENVIRONMENT = true

let root: Root | undefined
let host: HTMLElement | undefined

beforeEach(() => {
  localStorage.clear()
  resetPrefsForTest()
})

afterEach(async () => {
  await act(async () => root?.unmount())
  root = undefined
  host?.remove()
})

const live: Connection = { phase: 'live', loaded: true, troubles: [] }
const chat: Chat = {
  metadata: { name: 'webshop', namespace: 'webshop' },
  spec: { credentialsSecretRef: { name: 'matrix-bot' } },
  status: {
    homeserver: 'http://thopus-matrix.thopus-system.svc:8008',
    rooms: [{ purpose: 'general', id: '!g:thopus.internal', alias: '#thopus-webshop-general:thopus.internal' }],
    conditions: [{ type: 'Ready', status: 'True', reason: 'Ready', message: 'The Space and its 6 rooms are there' }],
  },
}
const project = { metadata: { name: 'webshop', namespace: 'webshop' }, spec: { displayName: 'Webshop' } }

function props(url: Partial<UrlState>, more: Partial<ShellProps> = {}): ShellProps {
  const area = redirectArea(url.area ?? 'decisions').area ?? 'decisions'
  return {
    url: { demo: false, ...url },
    area,
    setUrl: vi.fn(),
    connection: live,
    namespace: 'webshop',
    versions: { ui: '1.4.0', operator: '1.4.0', chart: '1.4.0', api: 'factory.thopus.io/v1beta1' },
    projects: [{ namespace: 'webshop', title: 'Webshop' }],
    needsCount: 3,
    banners: null,
    areas: {
      decisions: createElement('h1', null, 'Decisions'),
      problems: createElement('h1', null, 'Problems'),
      health: createElement('h1', null, 'Health'),
      agents: createElement('h1', null, 'Agents & models'),
      cost: createElement('h1', null, 'Cost & performance'),
      settings: createElement('h1', null, 'Settings'),
      signin: createElement('h1', null, 'Sign in'),
      account: createElement(Preferences, { id: 'account-preferences' }),
    },
    paletteItems: paletteItems({
      projects: [project] as never,
      factory: { ...emptyFactory(), tasks: [{ metadata: { name: 'orders-api-21', namespace: 'webshop' } }] } as never,
      area,
    }),
    ...more,
  }
}

async function render(p: ShellProps) {
  host = document.createElement('div')
  document.body.append(host)
  root = createRoot(host)
  await act(async () => root!.render(createElement(Shell, p)))
  return host
}

async function rerender(p: ShellProps) {
  await act(async () => root!.render(createElement(Shell, p)))
}

const button = (name: string) =>
  [...document.querySelectorAll<HTMLButtonElement>('button')].find(
    (b) => b.getAttribute('aria-label') === name || b.textContent?.trim() === name,
  )

async function key(k: string, init: KeyboardEventInit = {}, target: Element = document.activeElement ?? document.body) {
  await act(async () => {
    target.dispatchEvent(new KeyboardEvent('keydown', { key: k, bubbles: true, cancelable: true, ...init }))
  })
}

describe('the sidebar', () => {
  it('lists the areas in their groups, the current one marked, with the Decisions count in its name', async () => {
    const html = await render(props({ area: 'agents' }))
    const nav = html.querySelector('nav[aria-label="Areas"]')!
    const links = [...nav.querySelectorAll('a')].map((a) => a.textContent)
    expect(links).toEqual([
      'Decisions, 3 waiting',
      'Apps',
      'Health',
      'Agents & models',
      'Cost & performance',
      'About',
      'Settings',
    ])
    expect([...nav.querySelectorAll('.nav-group-label')].map((g) => g.textContent)).toEqual(['Build', 'Operate'])
    expect(nav.querySelector('[aria-current="page"]')!.textContent).toBe('Agents & models')
    const settings = [...nav.querySelectorAll('a')].at(-1)!
    expect(settings.getAttribute('href')).toContain('area=settings')
    expect(html.querySelector('.sidebar-foot')!.textContent).toContain('UI 1.4.0 · operator 1.4.0')
    // Figma's foot: a dot and the short line; the whole line stays for screen readers.
    expect(html.querySelector('.sidebar-foot .versions-short')!.textContent).toBe('1.4.0 · in sync')
    expect(html.querySelector('.sidebar-foot .versions-line')!.classList.contains('tone-ok')).toBe(true)
  })

  it('opens Search or jump from the sidebar, under the project switcher (Figma 9:296)', async () => {
    const html = await render(props({ area: 'agents' }))
    const search = html.querySelector<HTMLButtonElement>('.sidebar .sidebar-search')!
    expect(search.getAttribute('aria-label')).toMatch(/^Search or jump (⌘K|Ctrl K)$/)
    expect(search.compareDocumentPosition(html.querySelector('nav[aria-label="Areas"]')!)).toBe(
      Node.DOCUMENT_POSITION_FOLLOWING,
    )
    await act(async () => search.click())
    expect(document.querySelector('input[role="combobox"]')).not.toBeNull()
  })

  it('folds to its icons and remembers it in this browser', async () => {
    const html = await render(props({ area: 'agents' }))
    expect(html.querySelector('.shell')!.classList.contains('sidebar-collapsed')).toBe(false)
    await act(async () => button('Collapse the sidebar')!.click())
    expect(html.querySelector('.shell')!.classList.contains('sidebar-collapsed')).toBe(true)
    expect(localStorage.getItem(PREF_KEYS.sidebar)).toBe('collapsed')
    // The names stay, for screen readers and the tooltips.
    expect(html.querySelector('nav[aria-label="Areas"] a[title="Agents & models"]')!.textContent).toBe(
      'Agents & models',
    )

    // Another visit in the same browser opens it folded.
    await act(async () => root!.unmount())
    resetPrefsForTest()
    const again = await render(props({ area: 'agents' }))
    expect(again.querySelector('.shell')!.classList.contains('sidebar-collapsed')).toBe(true)
    await act(async () => button('Expand the sidebar')!.click())
    expect(localStorage.getItem(PREF_KEYS.sidebar)).toBe('expanded')
  })

  it('goes to an area on a plain click, closing any object', async () => {
    const p = props({ area: 'agents', ns: 'webshop', kind: 'Task', name: 'orders-api-21' })
    const html = await render(p)
    const apps = [...html.querySelectorAll<HTMLAnchorElement>('nav[aria-label="Areas"] a')].find(
      (a) => a.textContent === 'Apps',
    )!
    await act(async () => apps.click())
    expect(p.setUrl).toHaveBeenCalledWith({
      area: 'problems',
      ns: undefined,
      kind: undefined,
      name: undefined,
      full: undefined,
      tab: undefined,
    })
  })

  it('marks Settings while it is on screen, and leads to the account from the top bar (#933)', async () => {
    const html = await render(props({ area: 'settings' }))
    expect(html.querySelector('nav[aria-label="Areas"] [aria-current="page"]')!.textContent).toBe('Settings')
    expect(html.querySelector('.topbar-crumbs')!.textContent).toBe('Settings')
    const account = html.querySelector('.topbar .account-button')!
    expect(account.getAttribute('href')).toContain('area=account')
    expect(account.getAttribute('aria-current')).toBeNull()
    await rerender(props({ area: 'account' }))
    expect(html.querySelector('.topbar .account-button')!.getAttribute('aria-current')).toBe('page')
    expect(html.querySelector('nav[aria-label="Areas"] [aria-current]')).toBeNull()
  })
})

describe('Preferences (#933)', () => {
  it('says each choice, and Change opens it: kept in this browser', async () => {
    const html = await render(props({ area: 'account' }))
    expect([...html.querySelectorAll('.setting-row-label')].map((l) => l.textContent)).toEqual([
      'Role',
      'Appearance',
      'Density',
      'Sidebar',
      'Advanced mode',
    ])
    expect(html.querySelector('main input')).toBeNull()
    await act(async () => button('Change Density')!.click())
    await act(async () => html.querySelector<HTMLInputElement>('input[name="density"][value="compact"]')!.click())
    expect(document.documentElement.getAttribute('data-density')).toBe('compact')
    expect(localStorage.getItem(PREF_KEYS.density)).toBe('compact')
  })
})

describe('the roles (#567)', () => {
  const navLinks = (html: HTMLElement) =>
    [...html.querySelectorAll('nav[aria-label="Areas"] a')].map((a) => a.querySelector('.nav-label')!.textContent)
  const crumb = (html: HTMLElement) => html.querySelector('.topbar-crumbs [aria-current="page"]')!.textContent

  it("lists each role's own places, marks the one on screen and names it in the breadcrumb", async () => {
    localStorage.setItem(PREF_KEYS.role, 'approver')
    const html = await render(props({ area: 'decisions' }))
    expect(navLinks(html)).toEqual(['Decisions', 'About', 'Settings'])
    expect(html.querySelector('nav[aria-label="Areas"] [aria-current="page"]')!.textContent).toBe(
      'Decisions, 3 waiting',
    )
    expect(crumb(html)).toBe('Decisions')
    await act(async () => root!.unmount())

    resetPrefsForTest()
    localStorage.setItem(PREF_KEYS.role, 'operator')
    const operator = await render(props({ area: 'cost' }))
    expect(navLinks(operator)).toEqual(['Health', 'Agents & models', 'Cost & performance', 'About', 'Settings'])
    expect(operator.querySelector('nav[aria-label="Areas"] [aria-current="page"]')!.textContent).toBe(
      'Cost & performance',
    )
    expect(crumb(operator)).toBe('Cost & performance')
    const agents = [...operator.querySelectorAll('nav[aria-label="Areas"] a')].find(
      (a) => a.textContent === 'Agents & models',
    )!
    expect(agents.getAttribute('href')).toContain('area=agents')
    expect(agents.getAttribute('href')).not.toContain('tab=')
    await act(async () => root!.unmount())

    resetPrefsForTest()
    localStorage.setItem(PREF_KEYS.role, 'owner')
    const owner = await render(props({ area: 'problems' }))
    expect(navLinks(owner)).toEqual(['My apps', 'Shipped', 'About', 'Settings'])
    expect(crumb(owner)).toBe('My apps')
  })

  it('switches role from the top of the sidebar, keeps it in this browser and lands on its home', async () => {
    localStorage.setItem(PREF_KEYS.role, 'approver')
    const p = props({ area: 'decisions' })
    const html = await render(p)
    const switcher = html.querySelector<HTMLButtonElement>('.sidebar .role-button')!
    // At the top: before Search or jump and the navigation.
    expect(switcher.compareDocumentPosition(html.querySelector('.sidebar-search')!)).toBe(
      Node.DOCUMENT_POSITION_FOLLOWING,
    )
    expect(switcher.textContent).toContain('Approver')
    await act(async () => switcher.click())
    const operator = [...document.querySelectorAll<HTMLElement>('[role="menuitemradio"]')].find((i) =>
      i.textContent?.startsWith('Operator'),
    )!
    await act(async () => operator.click())
    expect(localStorage.getItem(PREF_KEYS.role)).toBe('operator')
    expect(document.documentElement.getAttribute('data-role')).toBe('operator')
    expect(p.setUrl).toHaveBeenCalledWith(expect.objectContaining({ area: 'health', tab: undefined }))
    expect(navLinks(html)).toEqual(['Health', 'Agents & models', 'Cost & performance', 'About', 'Settings'])
  })

  it("asks the first visit which role, once; until then the sidebar lists today's areas", async () => {
    const p = props({ area: 'decisions' })
    const html = await render(p)
    const question = () => html.querySelector('.role-question')
    expect(question()).not.toBeNull()
    expect(navLinks(html)).toEqual([
      'Decisions',
      'Apps',
      'Health',
      'Agents & models',
      'Cost & performance',
      'About',
      'Settings',
    ])
    expect([...question()!.querySelectorAll('.role-choice-name')].map((n) => n.textContent)).toEqual([
      'Idea owner',
      'Approver',
      'Operator',
    ])
    await act(async () => button('Not now')!.click())
    expect(question()).toBeNull()
    expect(localStorage.getItem(PREF_KEYS.role)).toBe('later')

    // Put off, it is not asked again.
    await act(async () => root!.unmount())
    resetPrefsForTest()
    const again = await render(props({ area: 'decisions' }))
    expect(again.querySelector('.role-question')).toBeNull()
  })

  it('takes the role picked in the question to its home', async () => {
    const p = props({ area: 'decisions' })
    const html = await render(p)
    const owner = [...html.querySelectorAll<HTMLButtonElement>('.role-choice')].find((b) =>
      b.textContent?.startsWith('Idea owner'),
    )!
    await act(async () => owner.click())
    expect(localStorage.getItem(PREF_KEYS.role)).toBe('owner')
    expect(p.setUrl).toHaveBeenCalledWith(expect.objectContaining({ area: 'problems' }))
    expect(html.querySelector('.role-question')).toBeNull()
  })

  it('hides Advanced ▸ Kubernetes while Advanced mode is off, and shows it once it is on', async () => {
    localStorage.setItem(PREF_KEYS.role, 'operator')
    const html = await render(props({ area: 'health' }))
    expect(navLinks(html)).not.toContain('Kubernetes')
    expect([...html.querySelectorAll('.nav-group-label')].map((g) => g.textContent)).not.toContain('Advanced')

    await rerender(props({ area: 'account' }))
    await act(async () => button('Turn on Advanced mode')!.click())
    expect(localStorage.getItem(PREF_KEYS.advanced)).toBe('on')
    expect(document.documentElement.getAttribute('data-advanced')).toBe('on')
    expect(navLinks(html)).toEqual([
      'Health',
      'Agents & models',
      'Cost & performance',
      'Kubernetes',
      'About',
      'Settings',
    ])
    expect([...html.querySelectorAll('.nav-group-label')].map((g) => g.textContent)).toEqual(['Advanced'])
  })

  it('says Kubernetes is part of Advanced mode when its address is opened with it off', async () => {
    localStorage.setItem(PREF_KEYS.role, 'operator')
    const html = await render(
      props(
        { area: 'kubernetes' },
        { areas: { ...props({}).areas, kubernetes: createElement('h1', null, 'Objects') } },
      ),
    )
    expect(html.querySelector('main')!.textContent).toContain('It is part of Advanced mode')
    expect(html.querySelector('main h1')!.textContent).toBe('Kubernetes')
    await act(async () => button('Turn on Advanced mode')!.click())
    expect(html.querySelector('main h1')!.textContent).toBe('Objects')
  })
})

describe('the top bar', () => {
  it('says demo data in a chip, whose popover explains it and leaves demo mode', async () => {
    const html = await render(props({ area: 'decisions', demo: true }, { connection: { ...live, phase: 'demo' } }))
    const chip = button('Demo data')!
    expect(chip.getAttribute('title')).toMatch(/not a cluster/)
    expect(html.querySelector('.banner-demo')).toBeNull()
    await act(async () => chip.click())
    expect(chip.getAttribute('aria-expanded')).toBe('true')
    const popover = document.getElementById(chip.getAttribute('aria-controls')!)!
    expect(popover.textContent).toContain('You are looking at built-in example data, not a cluster.')
    expect(popover.querySelector('a')!.textContent).toBe('Leave demo')
    expect(popover.querySelector('a')!.getAttribute('href')).toBe('?')
  })

  it('shows the area’s primary action, and the freshness of the page', async () => {
    const html = await render(
      props({ area: 'problems' }, { primaryAction: createElement('button', { type: 'button' }, 'New problem') }),
    )
    expect(html.querySelector('.topbar')!.textContent).toContain('New problem')
    expect(html.querySelector('.freshness')!.textContent).toContain('Live')
    // The namespace is Advanced's (#572, D1).
    expect(html.querySelector('.freshness')!.textContent).not.toContain('Namespace')
    expect(html.querySelector('.topbar-crumbs')!.textContent).toBe('WebshopApps')
  })

  it('scopes the breadcrumb: All projects for an area across projects, nothing for About (R-013)', async () => {
    const html = await render(props({ area: 'decisions' }))
    expect(html.querySelector('.topbar-crumbs')!.textContent).toBe('All projectsDecisions')
    await rerender(props({ area: 'about' }))
    expect(html.querySelector('.topbar-crumbs')!.textContent).toBe('About')
  })

  it('draws the area’s action as given, and puts it away on an object’s full page', async () => {
    const action = createElement('button', { type: 'button', className: 'topbar-action' }, 'New problem')
    const html = await render(props({ area: 'problems' }, { primaryAction: action }))
    expect(html.querySelector('.topbar .topbar-action')).not.toBeNull()
    await rerender(
      props(
        { area: 'problems', ns: 'webshop', kind: 'Problem', name: 'webshop', full: true },
        { primaryAction: action },
      ),
    )
    expect(html.querySelector('.topbar .topbar-action')).toBeNull()
  })
})

describe('Search or jump', () => {
  it('opens on Ctrl+K, finds an object by name and goes to it on Enter', async () => {
    const p = props({ area: 'agents' })
    await render(p)
    await key('k', { ctrlKey: true }, document.body)
    const input = document.querySelector<HTMLInputElement>('input[role="combobox"]')!
    expect(document.activeElement).toBe(input)
    const setter = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!
    await act(async () => {
      setter.call(input, 'api 21')
      input.dispatchEvent(new Event('input', { bubbles: true }))
    })
    const options = [...document.querySelectorAll('[role="option"]')]
    expect(options[0].textContent).toContain('orders-api-21')
    expect(options[0].getAttribute('aria-selected')).toBe('true')
    await key('Enter', {}, input)
    expect(p.setUrl).toHaveBeenCalledWith({ ns: 'webshop', kind: 'Task', name: 'orders-api-21', full: undefined })
    expect(document.querySelector('input[role="combobox"]')).toBeNull()
  })

  it('moves with the arrow keys and closes on Esc', async () => {
    const p = props({ area: 'agents' })
    await render(p)
    await key('k', { metaKey: true }, document.body)
    const input = document.querySelector<HTMLInputElement>('input[role="combobox"]')!
    const selected = () => document.querySelector('[role="option"][aria-selected="true"]')!.textContent
    expect(selected()).toContain('Decisions')
    await key('ArrowDown', {}, input)
    expect(selected()).toContain('Apps')
    await key('ArrowUp', {}, input)
    await key('ArrowUp', {}, input)
    expect(selected()).toContain('orders-api-21')
    expect(input.getAttribute('aria-activedescendant')).toBe(
      document.querySelector('[role="option"][aria-selected="true"]')!.id,
    )
    await key('Escape', {}, input)
    expect(document.querySelector('input[role="combobox"]')).toBeNull()
    expect(p.setUrl).not.toHaveBeenCalled()
  })

  const type = async (text: string) => {
    const input = document.querySelector<HTMLInputElement>('input[role="combobox"]')!
    const setter = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!
    await act(async () => {
      setter.call(input, text)
      input.dispatchEvent(new Event('input', { bubbles: true }))
    })
    return input
  }
  const groupLabels = () => [...document.querySelectorAll('.palette-group-label')].map((g) => g.textContent)
  const optionTexts = () => [...document.querySelectorAll('[role="option"]')].map((o) => o.textContent)
  const twoProjects = (area: 'problems' | 'agents', more: Partial<ShellProps> = {}) =>
    props(
      { area },
      {
        paletteItems: [
          ...paletteItems({
            projects: [project] as never,
            factory: {
              ...emptyFactory(),
              tasks: [
                { metadata: { name: 'orders-api-21', namespace: 'webshop' }, status: { phase: 'Implementing' } },
                { metadata: { name: 'lens-api-3', namespace: 'lens' } },
              ],
            } as never,
            area,
          }),
          ...paletteActions({ newProblem: { namespace: 'webshop' }, needs: [], acts: false }),
        ],
        ...more,
      },
    )

  it('shows what it finds in groups, the query marked and an object’s status (#494)', async () => {
    await render(twoProjects('agents'))
    await key('k', { ctrlKey: true }, document.body)
    expect(groupLabels()).toEqual(['Areas', 'Projects', 'Apps, parts and work', 'Actions'])
    await type('api')
    expect(groupLabels()).toEqual(['Apps, parts and work'])
    const row = document.querySelector('[role="option"]')!
    expect(row.querySelector('.palette-label')!.textContent).toBe('lens-api-3')
    expect([...document.querySelectorAll('.palette-mark')].map((m) => m.textContent)).toContain('api')
    const orders = [...document.querySelectorAll('[role="option"]')].find((o) => o.textContent?.includes('orders'))!
    expect(orders.querySelector('.palette-meta')!.textContent).toBe('Task · webshop')
    expect(orders.querySelector('.badge')).not.toBeNull()
    // The listbox holds its options in labelled groups.
    const group = document.querySelector('[role="listbox"] [role="group"]')!
    expect(document.getElementById(group.getAttribute('aria-labelledby')!)!.textContent).toBe('Apps, parts and work')
  })

  it('searches the open project in its areas, and Tab widens it to all projects and back (#494)', async () => {
    await render(twoProjects('problems'))
    await key('k', { ctrlKey: true }, document.body)
    expect(document.querySelector('.palette-scope')!.textContent).toBe('Webshop')
    const input = await type('lens')
    expect(optionTexts()).toEqual([])
    const empty = document.querySelector('.palette-empty')!
    expect(empty.textContent).toContain('No matches for “lens” in Webshop')
    expect(empty.querySelector('button')!.textContent).toContain('Search all projects')
    await key('Tab', {}, input)
    expect(document.querySelector('.palette-scope')!.textContent).toBe('All projects')
    expect(optionTexts()[0]).toContain('lens-api-3')
    expect(document.activeElement).toBe(input)
    await key('Tab', {}, input)
    expect(document.querySelector('.palette-scope')!.textContent).toBe('Webshop')
  })

  it('has no scope across projects, and says so when nothing matches (#494)', async () => {
    await render(twoProjects('agents'))
    await key('k', { ctrlKey: true }, document.body)
    expect(document.querySelector('.palette-scope')).toBeNull()
    await type('zzzz')
    expect(document.querySelector('.palette-empty')!.textContent).toBe('No matches for “zzzz” in all projects')
  })

  it('shows skeleton rows while the objects load, the areas at once (#494)', async () => {
    await render(twoProjects('agents', { paletteLoading: true }))
    await key('k', { ctrlKey: true }, document.body)
    await type('zzzz')
    expect(document.querySelectorAll('.palette-skeleton-row')).toHaveLength(3)
    expect(document.querySelector('.palette-loading')!.textContent).toContain('Searching objects')
    expect(document.querySelector('.palette-empty')).toBeNull()
  })

  it('puts the role’s places and its groups first, in its words, and kinds only in Advanced (#575)', async () => {
    localStorage.setItem(PREF_KEYS.role, 'approver')
    const items = (advanced: boolean) =>
      props(
        { area: 'agents' },
        {
          paletteItems: [
            ...paletteItems({
              projects: [project] as never,
              factory: {
                ...emptyFactory(),
                tasks: [{ metadata: { name: 'orders-api-21', namespace: 'webshop' } }],
              } as never,
              area: 'agents',
              advanced,
              role: 'approver',
            }),
            ...paletteActions({ newProblem: { namespace: 'webshop' }, needs: [], acts: false, role: 'approver' }),
          ],
        },
      )
    await render(items(false))
    await key('k', { ctrlKey: true }, document.body)
    expect(groupLabels()).toEqual(['Places', 'Actions', 'Apps, parts and work', 'Projects'])
    expect(optionTexts()[0]).toContain('Decisions')
    const input = document.querySelector<HTMLInputElement>('input[role="combobox"]')!
    expect(input.placeholder).toBe('Search places, actions, apps, parts and work, projects…')
    await key('Escape', {}, input)
    await act(async () => root!.unmount())

    resetPrefsForTest()
    localStorage.setItem(PREF_KEYS.role, 'approver')
    localStorage.setItem(PREF_KEYS.advanced, 'on')
    await render(items(true))
    await key('k', { ctrlKey: true }, document.body)
    expect(groupLabels()).toEqual(['Places', 'Actions', 'Objects', 'Projects'])
    await type('orders')
    const row = document.querySelector('[role="option"]')!
    expect(row.querySelector('.palette-meta')!.textContent).toBe('Task · webshop')
  })

  it('opens an action’s form without going anywhere, and gives the focus back on closing (#494)', async () => {
    const onPaletteCommand = vi.fn()
    const p = twoProjects('problems', { onPaletteCommand })
    await render(p)
    const opener = document.querySelector<HTMLButtonElement>('button')!
    opener.focus()
    await key('k', { ctrlKey: true }, opener)
    const input = await type('new prob')
    expect(optionTexts()[0]).toContain('New app')
    await key('Enter', {}, input)
    expect(onPaletteCommand).toHaveBeenCalledWith('new-problem')
    expect(p.setUrl).not.toHaveBeenCalled()
    expect(document.querySelector('input[role="combobox"]')).toBeNull()
    expect(document.activeElement).toBe(opener)
  })

  it('opens on / outside a field, and not while typing in one', async () => {
    const html = await render(props({ area: 'agents' }))
    const field = document.createElement('input')
    html.append(field)
    await key('/', {}, field)
    expect(document.querySelector('input[role="combobox"]')).toBeNull()
    await key('/', {}, document.body)
    expect(document.querySelector('input[role="combobox"]')).not.toBeNull()
  })
})

describe('an object', () => {
  const task = { area: 'agents' as const, ns: 'webshop', kind: 'Task', name: 'orders-api-21' }
  const page = createElement('h1', null, 'Task orders-api-21')

  it('opens in the drawer over the area, which stays on screen and current', async () => {
    const html = await render(props(task, { objectPage: page }))
    const drawer = document.querySelector('.drawer')!
    expect(drawer.getAttribute('aria-label')).toBe('Task orders-api-21')
    expect(drawer.textContent).toContain('Task orders-api-21')
    expect(html.querySelector('main')!.textContent).toBe('Agents & models')
    expect(html.querySelector('nav[aria-label="Areas"] [aria-current="page"]')!.textContent).toBe('Agents & models')
    expect(drawer.querySelector<HTMLAnchorElement>('a.drawer-full')!.getAttribute('href')).toContain('full=1')
  })

  it('closes on Esc, leaving the area and its tab', async () => {
    const p = props(task, { objectPage: page })
    await render(p)
    await key('Escape')
    expect(p.setUrl).toHaveBeenCalledWith({ ns: undefined, kind: undefined, name: undefined, full: undefined })
  })

  it('shows full width with full=1, the area its breadcrumb', async () => {
    const html = await render(props({ ...task, full: true }, { objectPage: page }))
    expect(document.querySelector('.drawer')).toBeNull()
    expect(html.querySelector('main')!.textContent).toBe('Task orders-api-21')
    const crumbs = html.querySelector('.topbar-crumbs')!
    expect(crumbs.querySelector('a')!.textContent).toBe('Agents & models')
    expect(crumbs.querySelector('[aria-current="page"]')!.textContent).toBe('Task orders-api-21')
    await rerender(props({ area: 'agents' }))
    expect(html.querySelector('main')!.textContent).toBe('Agents & models')
  })
})

describe('About', () => {
  it('says what the footer said: what the page reads and the three things it changes', async () => {
    const html = await render(props({ area: 'about' }))
    const about = html.querySelector('.about')!
    expect(about.textContent).toContain('This page reads the factory as it runs')
    // In the product's words (#572, D1).
    expect(about.textContent).toContain(
      'It can change only three things: create an app from an idea, add a prompt to an app, and pause or resume an app.',
    )
    expect(html.querySelector('footer.footer')).toBeNull()
  })

  it('links the docs first, then the design, the release notes and the repository', async () => {
    const html = await render(props({ area: 'about' }))
    const links = [...html.querySelectorAll<HTMLAnchorElement>('.about-links a')]
    expect(links.map((a) => a.textContent!.trim())).toEqual([
      'Documentation',
      'The design: what the factory does, and why',
      'Release notes',
      'The repository',
    ])
    expect(links[0].href).toBe('https://jairjosafath.github.io/thopus/')
  })

  it("shows the project's Chat, read only, when it has one, and nothing of it when not", async () => {
    let html = await render(props({ area: 'about' }))
    expect(html.querySelector('.chat-panel')).toBeNull()
    await act(async () => root!.unmount())
    html = await render(props({ area: 'about' }, { chat }))
    const panel = html.querySelector('.about .chat-panel')!
    expect(panel.textContent).toContain('http://thopus-matrix.thopus-system.svc:8008')
    expect(
      panel.querySelector('a[href="https://matrix.to/#/%23thopus-webshop-general%3Athopus.internal"]'),
    ).not.toBeNull()
    expect(panel.querySelectorAll('button, input')).toHaveLength(0)
  })
})
