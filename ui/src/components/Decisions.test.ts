// @vitest-environment happy-dom

// The approver's Decisions (#569): every kind of decision opens in the pane
// with its evidence and one primary action named for what it does, at most
// one secondary, and where it is done, with no Kubernetes word outside
// Advanced mode; the queue groups by app, filters by kind of decision, folds
// a group and moves with the keys; a production deploy looks different; the
// Standard's files left out keep their answers.

import { act, createElement, useState, type ReactNode } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { demoFactory } from '../demo/factoryFixture'
import { demoStory } from '../demo/fixture'
import type { StoryData } from '../k8s/sources'
import type { ProblemWriter } from '../k8s/problems'
import type { UiSession } from '../k8s/session'
import type { TaskWriter } from '../k8s/tasks'
import type { UnitWriter } from '../k8s/units'
import { FixedNow, SessionContext, UrlContext, type UrlState } from '../lib/hooks'
import { resetPrefsForTest, STORED_KEYS } from '../lib/prefs'
import { DECISION_KINDS, decisions, type Decision, type DecisionKind } from '../model/decisions'
import { DecisionsArea } from './Decisions'

declare global {
  var IS_REACT_ACT_ENVIRONMENT: boolean
}
globalThis.IS_REACT_ACT_ENVIRONMENT = true

const NOW = Date.parse('2026-06-01T12:00:00Z')

/** The demo with one decision of every kind the demo lacks: a held change, a preference, a reshape, another question. */
function allKinds(): StoryData {
  const d = demoStory(NOW)
  const held = d.tasks.find((t) => t.metadata.name === 'orders-api-23')!
  held.status!.phase = 'AwaitingApproval'
  held.status!.approval = { require: 'Person', rule: 0, reason: 'it touches payments' }
  const shop = d.problems.find((p) => p.metadata.name === 'webshop')!
  shop.status!.preferenceProposals = [
    { name: 'small-prs', sentence: 'Keep pull requests under 300 lines.', evidence: 'You split two big ones.' },
  ]
  shop.status!.needsYou!.push(
    {
      kind: 'Reshape',
      name: 'orders-api',
      question: 'Split the payments out of orders-api?',
      why: 'Payments change on their own schedule.',
    },
    {
      kind: 'Template',
      name: 'godot-web',
      question: 'game needs Framework godot-web, which nothing installed has: may it be installed?',
      why: 'Other agents will follow what it brings.',
    },
    { kind: 'Crew', name: 'nobody', question: 'Keep the night crew?', why: 'It has had no work for a week.' },
  )
  return d
}

const story = allKinds()
const items = decisions(story)
const projects = story.project ? [story.project] : []
const writer = {
  retry: async () => undefined,
  answerStandard: async () => undefined,
  setChecks: async () => undefined,
  setCheckContexts: async () => undefined,
  approveDeploy: async () => undefined,
  setDeploy: async () => undefined,
  setPromises: async () => undefined,
  setVersion: async () => undefined,
  startTask: async () => 'api-x7k2p',
  startBenchmark: async () => 'api-b4n7q',
} as UnitWriter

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

/** Decisions with the address's tab= held in state, as the page holds it; every setUrl also goes to `onUrl`. */
function Harness(props: {
  items: Decision[]
  selectedKey?: string
  onUrl?: (next: Partial<UrlState>, replace?: boolean) => void
  tasks?: StoryData['tasks']
  crews?: StoryData['crews']
  onNewProblem?: () => void
  taskWriter?: TaskWriter
}) {
  const [tab, setTab] = useState(props.selectedKey)
  return createElement(DecisionsArea, {
    items: props.items,
    problems: story.problems,
    projects,
    loaded: true,
    troubles: [],
    selectedKey: tab,
    setUrl: (next, replace) => {
      if (replace === undefined) props.onUrl?.(next)
      else props.onUrl?.(next, replace)
      if ('tab' in next) setTab(next.tab)
    },
    writer,
    problemWriter: {} as ProblemWriter,
    taskWriter: props.taskWriter,
    tasks: props.tasks,
    crews: props.crews,
    onNewProblem: props.onNewProblem,
  })
}

async function render(node: ReactNode, session?: UiSession) {
  host = document.createElement('div')
  document.body.append(host)
  root = createRoot(host)
  const url: UrlState = { demo: true, area: 'decisions' }
  await act(async () =>
    root!.render(
      createElement(
        FixedNow.Provider,
        { value: NOW },
        createElement(
          UrlContext.Provider,
          { value: [url, () => {}] },
          createElement(SessionContext.Provider, { value: session }, node),
        ),
      ),
    ),
  )
  return host
}

const pane = () => document.querySelector<HTMLElement>('.decisions-pane')!
const rows = () => [...document.querySelectorAll<HTMLElement>('[role="option"]')]
const selectedKey = () => document.querySelector('[role="option"][aria-selected="true"]')?.getAttribute('data-key')
const byText = <T extends HTMLElement>(selector: string, text: RegExp) =>
  [...document.querySelectorAll<T>(selector)].find((e) => text.test(e.textContent ?? ''))!

/** What a person reads outside Advanced must not hold a Kubernetes word (D1). */
/** The text of `el` the UI writes itself: without the evidence's values, which quote status. */
function ownWords(el: HTMLElement): string {
  const copy = el.cloneNode(true) as HTMLElement
  copy.querySelectorAll('.decisions-fields dd, .decisions-evidence-list li').forEach((n) => n.remove())
  return copy.textContent ?? ''
}

const KUBERNETES =
  /\b(kubectl|Problem|Unit|Task|Crew|DeployTarget|spec\.|status\.|NeedsYou|NeedsInput|WaitingForApproval)\b/

describe('Decisions: every kind opens with its evidence and one primary action (#569)', () => {
  const want: Record<DecisionKind, { primary: string; secondary?: string; target: 'git' | 'ui' }> = {
    question: { primary: 'Answer', target: 'ui' },
    // Only its app's page shows all of a plan (#962).
    planReview: { primary: 'Read the plan', target: 'ui' },
    specReview: { primary: 'Approve spec', secondary: 'Ask for changes', target: 'git' },
    heldChange: { primary: 'Approve change', secondary: 'Ask for changes', target: 'git' },
    deploy: { primary: 'Release to production', secondary: 'Not yet', target: 'ui' },
    suggestion: { primary: 'Take', secondary: 'Skip', target: 'ui' },
    failedIssue: { primary: 'Retry', secondary: 'Close', target: 'ui' },
    preference: { primary: 'Yes', secondary: 'Not yet', target: 'ui' },
    reshape: { primary: 'Yes', secondary: 'Not yet', target: 'ui' },
    template: { primary: 'Read it', target: 'git' },
    request: { primary: 'Accept', secondary: 'Decline', target: 'ui' },
    problemItem: { primary: 'Raise the budget', target: 'ui' },
    // Done outside the UI: its guide says how (#935).
    trouble: { primary: 'Fix', target: 'git' },
  }

  it('has a decision of every kind to show', () => {
    expect(new Set(items.map((d) => d.kind))).toEqual(new Set(DECISION_KINDS))
  })

  it.each(DECISION_KINDS.map((kind) => ({ kind, ...want[kind] })))(
    '$kind: $primary',
    async ({ kind, primary, secondary, target }) => {
      // The first of the kind whose verb the table names (trouble has several: Fix, Retry, Re-run…).
      const d = items.find((x) => x.kind === kind && (kind !== 'trouble' || x.verb === primary))!
      await render(createElement(Harness, { items, selectedKey: d.key }))
      const p = pane()
      expect(p.getAttribute('data-key')).toBe(d.key)
      expect(p.getAttribute('aria-label')).toBe(`Decide: ${d.title}`)
      // Its evidence: a section with what the resources hold, or a pointer to its page.
      const evidence = [...p.querySelectorAll('.decisions-pane-section')].find((s) =>
        s.querySelector('h3')?.textContent?.includes('Evidence'),
      )!
      expect(evidence.textContent!.length).toBeGreaterThan('Evidence'.length)
      for (const f of d.evidence.fields.filter((x) => x.label !== 'Risk' && x.label !== 'Who it affects'))
        expect(evidence.textContent).toContain(f.value)
      // One primary action, named for what it does, and at most one secondary.
      const actions = [...p.querySelectorAll<HTMLAnchorElement>('.decisions-actions a')]
      const primaries = actions.filter((a) => /button-(primary|danger)/.test(a.className))
      expect(primaries.map((a) => a.textContent)).toEqual([primary])
      expect(actions.filter((a) => !primaries.includes(a)).map((a) => a.textContent)).toEqual(
        secondary ? [secondary] : [],
      )
      // It links where it is done: outside the UI at its first link, or its page in the UI.
      const href = primaries[0].getAttribute('href')!
      if (target === 'git') {
        expect(href).toBe(d.evidence.links[0].url)
        expect(primaries[0].getAttribute('target')).toBe('_blank')
      } else expect(href).toMatch(/^\/\?/)
      expect(p.querySelector('.decisions-where')!.textContent).toContain(d.done.elsewhere)
      // Advanced off: no kind, reason, field or kubectl line in what the UI says (D1); the
      // evidence's values are the factory's own sentences, quoted as they are.
      expect(ownWords(p)).not.toMatch(KUBERNETES)
      expect(p.querySelector('.decision-command')).toBeNull()
    },
  )

  it('shows the queue without a Kubernetes word with Advanced off', async () => {
    await render(createElement(Harness, { items }))
    const queue = document.querySelector<HTMLElement>('.decisions-queue')!
    expect(queue.textContent).not.toMatch(KUBERNETES)
    expect(document.querySelector('.decisions-head')!.textContent).not.toMatch(KUBERNETES)
  })

  it('shows the reason, the resource and the command in Advanced mode', async () => {
    localStorage.setItem('thopus.advanced', 'on')
    resetPrefsForTest()
    const d = items.find((x) => x.advanced.command)!
    await render(createElement(Harness, { items, selectedKey: d.key }))
    expect(pane().textContent).toContain(d.advanced.reason)
    expect(pane().textContent).toContain(`${d.subject.kind} ${d.subject.name}`)
    expect(pane().querySelector('.decision-command code')!.textContent).toBe(d.advanced.command)
    expect(rows().find((r) => r.getAttribute('data-key') === d.key)!.textContent).toContain(d.advanced.reason)
  })

  it('makes a production deploy look different and says who it affects', async () => {
    const d = items.find((x) => x.kind === 'deploy')!
    expect(d.risk).toBe('production')
    await render(createElement(Harness, { items, selectedKey: d.key }))
    expect(pane().classList.contains('decisions-pane-production')).toBe(true)
    expect(pane().querySelector('[role="note"]')!.textContent).toMatch(/^Production\. Everyone who uses .+ at prod/)
    expect(pane().querySelector('.decisions-actions .button-danger')!.textContent).toBe('Release to production')
    const row = rows().find((r) => r.getAttribute('data-key') === d.key)!
    expect(row.classList.contains('decision-production')).toBe(true)
    expect(row.querySelector('.decision-chip')!.textContent).toBe('Production')
  })
})

describe('Decisions: the queue (#569)', () => {
  it('groups by app, in the order decisions come', async () => {
    await render(createElement(Harness, { items }))
    const titles = [...document.querySelectorAll('.decisions-app-title')].map((t) => t.textContent)
    expect(titles.length).toBeGreaterThan(1)
    const apps = [...new Set(items.map((d) => d.app ?? ''))]
    expect(titles).toHaveLength(apps.length)
    expect(titles[0]).toMatch(/^Webshop/)
  })

  it('filters by kind of decision, not by kind of resource, and shows all again from All', async () => {
    await render(createElement(Harness, { items }))
    const chips = [...document.querySelectorAll('.chips .chip')].map((c) => c.textContent!.replace(/\d+$/, ''))
    expect(chips).toEqual([
      'All',
      'Questions',
      'Plans',
      'Specs',
      'Held changes',
      'Deploys',
      'Suggestions',
      'Failed issues',
      'Preferences',
      'Reshapes',
      'Templates',
      'Requests',
      'Other questions',
      'To fix',
    ])
    await act(async () => byText<HTMLButtonElement>('.chips .chip', /^Suggestions/).click())
    expect(rows().map((r) => r.getAttribute('data-kind'))).toEqual(
      items.filter((d) => d.kind === 'suggestion').map(() => 'suggestion'),
    )
    await act(async () => byText<HTMLButtonElement>('.chips .chip', /^All/).click())
    expect(rows()).toHaveLength(items.length)
  })

  it('folds an app’s group and remembers it in this browser', async () => {
    await render(createElement(Harness, { items }))
    const fold = document.querySelector<HTMLButtonElement>('.decisions-app .fold-button')!
    await act(async () => fold.click())
    expect(fold.getAttribute('aria-expanded')).toBe('false')
    expect(document.querySelector<HTMLElement>('.decisions-list')!.hidden).toBe(true)
    expect(JSON.parse(localStorage.getItem(STORED_KEYS.needsFolded)!)).toEqual([`webshop|${items[0].app}`])
  })

  it('selects the first, moves with the arrows and j/k into the address, and opens the page on Enter', async () => {
    const onUrl = vi.fn()
    await render(createElement(Harness, { items, onUrl }))
    const order = rows().map((r) => r.getAttribute('data-key'))
    expect(selectedKey()).toBe(order[0])
    expect(document.querySelector('[role="status"][aria-live="polite"]')!.textContent).toMatch(/^Selected: /)
    expect(rows().filter((r) => r.tabIndex === 0)).toHaveLength(1)
    const key = (k: string) =>
      act(async () => {
        document.activeElement!.dispatchEvent(new KeyboardEvent('keydown', { key: k, bubbles: true }))
      })
    rows()[0].focus()
    await key('j')
    expect(selectedKey()).toBe(order[1])
    // A move replaces the address's entry: Back leaves Decisions, not each move.
    expect(onUrl).toHaveBeenLastCalledWith({ tab: order[1] }, true)
    await key('ArrowDown')
    await key('k')
    expect(selectedKey()).toBe(order[1])
    await key('Enter')
    const d = items.find((x) => x.key === order[1])!
    expect(onUrl).toHaveBeenLastCalledWith(expect.objectContaining('page' in d.place.to ? d.place.to.page : {}))
  })

  it('selects a row on click and keeps its buttons out of the row', async () => {
    await render(createElement(Harness, { items }))
    await act(async () => rows()[3].click())
    expect(selectedKey()).toBe(rows()[3].getAttribute('data-key'))
    expect(document.querySelector('.decision a, .decision button')).toBeNull()
  })

  it('says all clear when nothing waits: how much runs, the work in progress and a new app', async () => {
    const onUrl = vi.fn()
    const onNewProblem = vi.fn()
    const factory = demoFactory(NOW)
    await render(createElement(Harness, { items: [], onUrl, onNewProblem, tasks: factory.tasks, crews: factory.crews }))
    const clear = document.querySelector<HTMLElement>('.decisions-clear')!
    expect(clear.querySelector('h2')!.textContent).toBe('Nothing waits on you')
    expect(clear.textContent).not.toMatch(KUBERNETES)
    expect(document.querySelector('.decisions-pane')).toBeNull()
    await act(async () => byText<HTMLAnchorElement>('.decisions-clear a', /work in progress/).click())
    expect(onUrl).toHaveBeenCalledWith(expect.objectContaining({ area: 'agents', tab: 'work' }))
    await act(async () => byText<HTMLButtonElement>('.decisions-clear button', /New app/).click())
    expect(onNewProblem).toHaveBeenCalled()
  })
})

describe('Decisions: on a phone the pane is its own page (#569)', () => {
  beforeEach(() => {
    vi.stubGlobal('matchMedia', (query: string) => ({
      matches: query === '(max-width: 1023px)',
      addEventListener: () => {},
      removeEventListener: () => {},
    }))
  })
  afterEach(() => vi.unstubAllGlobals())

  it('shows the queue without a pane, and a row opens the pane alone, with a way back', async () => {
    const onUrl = vi.fn()
    await render(createElement(Harness, { items, onUrl }))
    expect(document.querySelector('.decisions-pane')).toBeNull()
    const key = rows()[2].getAttribute('data-key')
    await act(async () => rows()[2].click())
    // A new history entry, so Back returns to the queue.
    expect(onUrl).toHaveBeenLastCalledWith({ tab: key }, false)
    expect(rows()).toHaveLength(0)
    expect(pane().getAttribute('data-key')).toBe(key)
    expect(document.querySelector('.decisions-back')!.textContent).toContain('All decisions')
  })
})

describe('Decisions: the Standard’s files left out', () => {
  const take = 'kubectl -n shop annotate unit api factory.thopus.io/standard-take=v3'
  const keep = 'kubectl -n shop annotate unit api factory.thopus.io/standard-keep=v3'
  const filesBehind: Decision = {
    key: 'Unit|shop|api|StandardFilesBehind',
    kind: 'trouble',
    namespace: 'shop',
    subject: { kind: 'Unit', name: 'api' },
    title: 'api has Standard files left out of an update',
    phrase: 'has Standard files left out of an update',
    risk: 'routine',
    evidence: { links: [], fields: [] },
    verb: 'Decide',
    done: {
      inUI: { label: 'Take or keep the files', needsActions: true },
      elsewhere: 'On its page once actions are on',
    },
    place: { label: 'Open the Unit', to: { page: { ns: 'shop', kind: 'Unit', name: 'api' } } },
    advanced: { reason: 'FilesBehind', message: 'go-standard is at v3, but its updates left out Makefile' },
    standardAnswer: {
      ref: 'v3',
      take,
      keep,
      files: [
        {
          path: 'Makefile',
          ref: 'v1',
          change: '--- Makefile (v1)\n+++ Makefile (v3)\n@@ -1 +1 @@\n-lint:\n+lint: fmt\n',
        },
        { path: 'check.yaml', ref: 'v2' },
      ],
    },
  }
  const serviceAccount: UiSession = { actions: true, mode: 'service-account', user: null }
  const signedOut: UiSession = { actions: true, mode: 'oidc', user: null, login: '/ui/login', logout: '/ui/logout' }
  const off = { actions: false, mode: 'off', user: null } as UiSession

  it('offers the take and keep buttons with actions on', async () => {
    await render(createElement(Harness, { items: [filesBehind] }), serviceAccount)
    expect(pane().textContent).toContain('Take the quality standard’s version')
    expect(pane().textContent).toContain('Keep ours')
    expect(pane().textContent).not.toContain(take)
  })

  it('shows the files without actions, and their commands only in Advanced mode', async () => {
    await render(createElement(Harness, { items: [filesBehind] }), off)
    expect(pane().textContent).toContain('check.yaml')
    expect(pane().textContent).not.toContain('Keep ours')
    expect(pane().textContent).not.toContain(take)
    await act(async () => root!.unmount())
    localStorage.setItem('thopus.advanced', 'on')
    resetPrefsForTest()
    await render(createElement(Harness, { items: [filesBehind] }), off)
    expect(pane().textContent).toContain(take)
    expect(pane().textContent).toContain(keep)
  })

  it('says to sign in, in OIDC mode with nobody signed in', async () => {
    await render(createElement(Harness, { items: [filesBehind] }), signedOut)
    expect(pane().textContent).toContain('Sign in to decide it here, in your own name.')
    expect(pane().querySelector('a[href^="/ui/login?return="]')).not.toBeNull()
    expect(pane().textContent).not.toContain('Keep ours')
  })
})

describe('Decisions: a spec or a held change decided in place with OIDC (#574)', () => {
  const spec = items.find((d) => d.kind === 'specReview')!
  const pr = spec.evidence.links[0].url
  const off = { actions: false, mode: 'off', user: null } as UiSession
  const serviceAccount: UiSession = { actions: true, mode: 'service-account', user: null }
  const signedOut: UiSession = { actions: true, mode: 'oidc', user: null, login: '/ui/login', logout: '/ui/logout' }
  const signedIn: UiSession = {
    actions: true,
    mode: 'oidc',
    user: { name: 'oidc:ada@example.com', groups: [] },
    login: '/ui/login',
    logout: '/ui/logout',
  }
  const say = vi.fn<TaskWriter['say']>(async () => undefined)
  const taskWriter: TaskWriter = { say }
  const button = (name: string) =>
    [...pane().querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent === name)
  const link = (name: string) =>
    [...pane().querySelectorAll<HTMLAnchorElement>('a')].find((a) => a.textContent === name)
  const open = (session: UiSession) =>
    render(createElement(Harness, { items, selectedKey: spec.key, taskWriter }), session)

  beforeEach(() => say.mockClear())

  it('has a spec that names the commit it waits at', () => {
    expect(spec.awaitsAt).toMatch(/^[0-9a-f]{40}$/)
  })

  it.each([
    ['actions off', off],
    ['actions as the ServiceAccount', serviceAccount],
  ])('links to the Git host with %s, as before', async (_, session) => {
    await open(session)
    expect(link('Approve spec')?.getAttribute('href')).toBe(pr)
    expect(link('Ask for changes')?.getAttribute('href')).toBe(pr)
    expect(button('Approve spec')).toBeUndefined()
    expect(pane().textContent).not.toContain('Sign in to decide it here')
  })

  it('links to the Git host and asks to sign in, with OIDC and nobody signed in', async () => {
    await open(signedOut)
    // Sign in is what to press; the pull request is there to read (#935).
    expect(pane().querySelector('.decisions-actions a')!.textContent).toBe('Sign in')
    expect(link('Read it')?.getAttribute('href')).toBe(pr)
    expect(button('Approve spec')).toBeUndefined()
    expect(pane().textContent).toContain('Sign in to decide it here, in your own name.')
    expect(pane().querySelector('a[href^="/ui/login?return="]')).not.toBeNull()
  })

  it('approves in place as the person signed in, and says so', async () => {
    await open(signedIn)
    expect(link('Approve spec')).toBeUndefined()
    expect(pane().textContent).toContain('Where it is done: here, as oidc:ada@example.com; or approve the pull request')
    expect(pane().querySelectorAll('.button-primary').length).toBe(1)
    await act(async () => button('Approve spec')!.click())
    expect(say).toHaveBeenCalledWith(spec.namespace, spec.subject.name, spec.awaitsAt, { approve: true })
    const done = pane().querySelector('[role="status"]')!
    expect(done.textContent).toBe(
      'You approved this spec as oidc:ada@example.com. The factory merges it once it reads your approval.',
    )
    expect(button('Approve spec')).toBeUndefined()
    expect(ownWords(pane())).not.toMatch(KUBERNETES)
  })

  it('asks for changes in the person’s words, in place of the buttons, and cancels back', async () => {
    await open(signedIn)
    await act(async () => button('Ask for changes')!.click())
    expect(pane().querySelector('form[aria-label="Ask for changes to this spec"]')).not.toBeNull()
    expect(button('Approve spec')).toBeUndefined()
    expect(button('Send the changes')!.disabled).toBe(true)
    await act(async () => button('Cancel')!.click())
    expect(button('Approve spec')).toBeDefined()

    await act(async () => button('Ask for changes')!.click())
    const box = pane().querySelector<HTMLTextAreaElement>('textarea')!
    await act(async () => {
      const set = Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, 'value')!.set!
      set.call(box, 'Name the tokens.')
      box.dispatchEvent(new Event('input', { bubbles: true }))
    })
    await act(async () => button('Send the changes')!.click())
    expect(say).toHaveBeenCalledWith(spec.namespace, spec.subject.name, spec.awaitsAt, {
      changes: 'Name the tokens.',
    })
    expect(pane().querySelector('[role="status"]')!.textContent).toBe(
      'You asked for changes as oidc:ada@example.com. The next round starts from your words.',
    )
  })

  it('shows the refusal, and keeps the buttons to try again', async () => {
    say.mockRejectedValueOnce(new Error('Task webshop/orders-api-21 no longer waits for a person at commit 9c1f0d7'))
    await open(signedIn)
    await act(async () => button('Approve spec')!.click())
    expect(pane().querySelector('[role="alert"]')!.textContent).toContain('no longer waits for a person')
    expect(button('Approve spec')!.disabled).toBe(false)
  })

  it('decides a held change in place too', async () => {
    const held = { ...items.find((d) => d.kind === 'heldChange')!, awaitsAt: spec.awaitsAt }
    await render(createElement(Harness, { items: [held], taskWriter }), signedIn)
    await act(async () => button('Approve change')!.click())
    expect(say).toHaveBeenCalledWith(held.namespace, held.subject.name, held.awaitsAt, { approve: true })
    expect(pane().querySelector('[role="status"]')!.textContent).toContain('You approved this change as')
  })
})
