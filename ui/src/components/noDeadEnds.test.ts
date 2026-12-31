// @vitest-environment happy-dom

// Every step the UI shows has a way to take it (#935, docs/plans/done/settings-in-the-ui.md,
// step 4): goes through every decision and every next step of the demo, and of
// the states the demo has not, with Advanced mode off, and finds for each a
// button, a link or "Sign in", and no kubectl. With Advanced on, a kubectl line
// stands under the one sentence that says whose risk it is.

import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { afterEach, describe, expect, it } from 'vitest'
import { demoStory } from '../demo/fixture'
import { projectDaySpent } from '../demo/projectBudget'
import { SETUP_FAULTS, setupFault } from '../demo/setupFault'
import type { CrewWriter } from '../k8s/crews'
import type { ProblemWriter } from '../k8s/problems'
import type { UiSession } from '../k8s/session'
import type { Connection, StoryData } from '../k8s/sources'
import type { StandardWriter } from '../k8s/standards'
import { LIVE_SETTINGS } from '../k8s/settings'
import type { TaskWriter } from '../k8s/tasks'
import type { Crew, Problem, Task, Unit } from '../k8s/types'
import type { UnitWriter } from '../k8s/units'
import { FixedNow, SessionContext } from '../lib/hooks'
import { resetPrefsForTest, setPrefsForTest } from '../lib/prefs'
import { decisions } from '../model/decisions'
import { STANDARD_WAITS_REASONS } from '../model/lifecycle'
import { DecisionsArea } from './Decisions'
import { ObjectPage } from './objects/ObjectPage'

const NOW = Date.parse('2026-06-01T12:00:00Z')
const DIGEST = `sha256:${'0a1b2c3d'.repeat(8)}`

const SESSIONS: Record<string, UiSession> = {
  'signed in': { actions: true, mode: 'account', user: { name: 'thopus:owner', groups: [] } },
  'signed out': { actions: true, mode: 'account', user: null },
  'nobody signs in': { actions: true, mode: 'service-account', user: null },
  'actions off': { actions: false, mode: 'off', user: null },
}

const RISK = 'For people who know Kubernetes, at your own risk.'

const connection = { loaded: true, settled: true, troubles: [] } as unknown as Connection
const none = {}

afterEach(() => resetPrefsForTest())

function markup(element: ReturnType<typeof createElement>, session: UiSession): HTMLElement {
  const host = document.createElement('div')
  host.innerHTML = renderToStaticMarkup(
    createElement(
      FixedNow.Provider,
      { value: NOW },
      createElement(SessionContext.Provider, { value: session }, element),
    ),
  )
  return host
}

function pane(d: StoryData, key: string, session: UiSession): HTMLElement {
  const host = markup(
    createElement(DecisionsArea, {
      items: decisions({ ...d, projects: d.project ? [d.project] : [] }),
      problems: d.problems,
      projects: d.project ? [d.project] : [],
      loaded: true,
      troubles: [],
      selectedKey: key,
      setUrl: () => undefined,
      writer: none as UnitWriter,
      taskWriter: none as TaskWriter,
      problemWriter: none as ProblemWriter,
    }),
    session,
  )
  return host.querySelector<HTMLElement>('.decisions-pane')!
}

function section(of: HTMLElement, title: string): HTMLElement | undefined {
  return [...of.querySelectorAll<HTMLElement>('.decisions-pane-section')].find(
    (s) => s.querySelector('h3')?.textContent === title,
  )
}

function page(d: StoryData, kind: 'Unit' | 'Crew' | 'Task' | 'Problem', name: string, session: UiSession): HTMLElement {
  return markup(
    createElement(ObjectPage, {
      kind,
      name,
      data: d,
      connection,
      writer: none as ProblemWriter,
      unitWriter: none as UnitWriter,
      crewWriter: none as CrewWriter,
      standardWriter: none as StandardWriter,
      taskWriter: none as TaskWriter,
      settingsWriter: LIVE_SETTINGS,
    }),
    session,
  )
}

/** The words of each way there is to take the step: an enabled button or a link that goes somewhere. */
function ways(of: Element | null | undefined): string[] {
  return [...(of?.querySelectorAll('button:not([disabled]), a[href]') ?? [])].map((e) => e.textContent?.trim() ?? '')
}

const PAGES = (d: StoryData) => [
  ...d.problems.map((o) => ['Problem', o] as const),
  ...d.units.map((o) => ['Unit', o] as const),
  ...d.crews.map((o) => ['Crew', o] as const),
  ...d.tasks.map((o) => ['Task', o] as const),
]

/** The decisions and pages of `d` that aren't the demo's own; all of them for the demo itself. */
const listed = (d: StoryData) => decisions({ ...d, projects: d.project ? [d.project] : [] })
const DEMO = demoStory(NOW)
const KNOWN = new Set([...listed(DEMO), ...PAGES(DEMO)].map((x) => JSON.stringify(x)))
function whatIsNew(d: StoryData) {
  const items = listed(d)
  const pages = PAGES(d)
  const fresh = {
    items: items.filter((x) => !KNOWN.has(JSON.stringify(x))),
    pages: pages.filter((x) => !KNOWN.has(JSON.stringify(x))),
  }
  if (fresh.items.length || fresh.pages.length) return fresh
  if (JSON.stringify(d) !== JSON.stringify(DEMO)) throw new Error('This state changes no decision and no page')
  return { items, pages }
}

/** What is a dead end in `d`: each decision and each next step no way leads out of, or that says kubectl. */
function deadEnds(d: StoryData, session: UiSession): string[] {
  const wrong: string[] = []
  const { items, pages } = whatIsNew(d)
  for (const item of items) {
    const p = pane(d, item.key, session)
    if (!ways(section(p, 'Decide')).length) wrong.push(`decision "${item.title}": no way`)
    if (/kubectl/.test(p.textContent ?? '')) wrong.push(`decision "${item.title}": says kubectl`)
  }
  for (const [kind, o] of pages) {
    const box = page(d, kind, o.metadata.name, session).querySelector('.object-next')
    if (/kubectl|factory\.thopus\.io/.test(box?.textContent ?? '')) wrong.push(`${kind} ${o.metadata.name}: kubectl`)
    if (box?.classList.contains('object-next-person') && !ways(box).length)
      wrong.push(`${kind} ${o.metadata.name}: no way out of "${box.textContent}"`)
  }
  return wrong
}

const changed = (change: (d: StoryData) => void): StoryData => {
  const d = demoStory(NOW)
  change(d)
  return d
}
const unitOf = (d: StoryData, name = 'orders-api'): Unit => d.units.find((u) => u.metadata.name === name)!
const crewOf = (d: StoryData, name = 'orders-api'): Crew => d.crews.find((c) => c.metadata.name === name)!
const appOf = (d: StoryData, name = 'webshop'): Problem => d.problems.find((p) => p.metadata.name === name)!
const taskOf = (d: StoryData, name: string): Task => d.tasks.find((t) => t.metadata.name === name)!

function failedOn(reason: string) {
  return (d: StoryData) => {
    const u = unitOf(d)
    u.status = {
      ...u.status,
      phase: 'Failed',
      conditions: [{ type: 'ChoicesValid', status: 'False', reason, message: 'Why it failed.' }],
    }
  }
}

function standardWaitsFor(reason: string, bundle = false) {
  return (d: StoryData) => {
    const u = unitOf(d)
    u.spec.adopt = true as unknown as Unit['spec']['adopt']
    u.spec.standardRef = { name: 'go-service' }
    if (bundle) {
      u.spec.bundleRef = { name: 'go-kit' }
      u.status!.bundle = { standard: 'go-service' } as unknown as NonNullable<Unit['status']>['bundle']
    }
    u.status!.phase = 'Ready'
    u.status!.standard = undefined
    u.status!.conditions = [{ type: 'StandardUpdated', status: 'False', reason, message: 'Why it waits.' }]
  }
}

function waitingTemplate(d: StoryData) {
  const status = appOf(d).status!
  status.draft = { framework: 'godot-web', state: 'Waiting', branch: 'thopus/template-godot-web', digest: DIGEST }
  status.needsYou = [
    ...(status.needsYou ?? []),
    {
      kind: 'Template',
      name: 'godot-web',
      question: 'game needs Framework godot-web, which nothing installed has: may it be installed?',
      recommend: `Read plan/template-review.txt, then say yes: kubectl -n webshop patch problem webshop --type merge`,
      why: 'Other agents will follow what it brings.',
    },
  ]
}

/** The states a person meets that the demo has not. */
const STATES: [string, (d: StoryData) => void][] = [
  ...[
    'ForeignCommits',
    'LayerConflict',
    'NothingToAdopt',
    'IdentityMismatch',
    'GuidesNotAccepted',
    'UnpinnedRef',
    'TemplatePathNotFound',
    'UnsupportedCI',
    'UnsupportedFramework',
    'NotWired',
    'DeploysItself',
    'SomethingElse',
  ].map((r): [string, (d: StoryData) => void] => [`a part that failed on ${r}`, failedOn(r)]),
  ...STANDARD_WAITS_REASONS.map((r): [string, (d: StoryData) => void] => [
    `a standard that waits on ${r}`,
    standardWaitsFor(r),
  ]),
  ['a starter kit whose standard is missing', standardWaitsFor('NotFound', true)],
  ['a starter kit whose standard no longer fits', standardWaitsFor('UnsupportedFramework', true)],
  ...['ChecksFailed', 'UpdateRefused'].flatMap((reason) =>
    [false, true].map((take): [string, (d: StoryData) => void] => [
      `a standard's ${take ? 'take' : 'update'}, ${reason}, with no pull request`,
      (d) => {
        const u = unitOf(d)
        u.status!.standard = { name: 'go-service', ref: 'v1.3.0', update: { ref: 'v1.4.0', take } }
        u.status!.conditions = [{ type: 'StandardUpdated', status: 'False', reason, message: 'Why.' }]
      },
    ]),
  ),
  [
    'files an update left out',
    (d) => {
      const u = unitOf(d)
      u.status!.standard = { name: 'go-service', ref: 'v1.3.0', behind: [{ path: 'Makefile', ref: 'v1.1.0' }] }
      u.status!.conditions = [{ type: 'StandardUpdated', status: 'False', reason: 'FilesBehind', message: 'Makefile' }]
    },
  ],
  [
    'an adopted repository with no check',
    (d) => {
      unitOf(d).status!.conditions = [
        { type: 'Protected', status: 'False', reason: 'NoMatchingCheck', message: 'Main reports none of them.' },
      ]
    },
  ],
  ...[
    ['Adopted', 'WaitingForFile'],
    ['Adopted', 'NameTaken'],
    ['Adopted', 'UnitDeleted'],
    ['Adopted', 'GitHostUnavailable'],
    ['ChecksProposed', 'ChecksProposed'],
    ['ChecksProposed', 'NoChecksToPropose'],
  ].map(([type, reason]): [string, (d: StoryData) => void] => [
    `an app made from a repository, at ${reason} (#994)`,
    (d) => {
      const app = appOf(d, 'stock')
      app.spec = { adopt: { repository: 'invoices' } }
      app.status = {
        phase: 'HandWritten',
        adoption: { identity: 'project: webshop\n', checkContexts: ['ci / test*'] },
        conditions: [
          ...(type === 'ChecksProposed' ? [{ type: 'Adopted', status: 'True' as const, reason: 'Adopted' }] : []),
          { type, status: reason === 'ChecksProposed' ? 'True' : 'False', reason, message: 'Why.' },
        ],
      }
    },
  ]),
  [
    'a release whose run failed',
    (d) => {
      crewOf(d).status!.lastRelease = {
        ...crewOf(d).status!.lastRelease!,
        run: 'Failed',
        runURL: undefined,
      }
    },
  ],
  ...(['Invalid', 'NotFetchable'] as const).map((state): [string, (d: StoryData) => void] => [
    `a Go module that is ${state}`,
    (d) => {
      const release = crewOf(d).status!.lastRelease!
      crewOf(d).status!.lastRelease = {
        ...release,
        run: 'Succeeded' as typeof release.run,
        publish: undefined,
        goModule: { state } as typeof release.goModule,
      }
    },
  ]),
  [
    'a crew that waits for its agent',
    (d) => {
      const c = crewOf(d, 'catalog-api')
      c.status!.phase = 'Waiting'
      c.status!.conditions = [{ type: 'Ready', status: 'False', reason: 'AgentNotFound', message: 'No agent kimi.' }]
    },
  ],
  [
    'a release left to a person, in a repository nobody knows yet',
    (d) => {
      unitOf(d).status!.repositoryURL = undefined
      crewOf(d).status!.conditions = [
        { type: 'Released', status: 'False', reason: 'TagClash', message: 'v1 is there.' },
      ]
    },
  ],
  [
    'a failed task with no issue',
    (d) => {
      const t = taskOf(d, 'orders-api-13')
      t.spec.issue = undefined
      t.status!.issueURL = undefined
    },
  ],
  [
    'a change that waits, with no pull request',
    (d) => {
      const t = taskOf(d, 'orders-api-23')
      t.status!.phase = 'AwaitingApproval'
      t.status!.pullRequestURL = undefined
    },
  ],
  [
    'a task that waits for a change to its standard',
    (d) => {
      const t = taskOf(d, 'orders-api-23')
      t.status!.phase = 'Blocked'
      t.status!.standardChange = { issue: 7, paths: ['Makefile'] } as unknown as NonNullable<
        Task['status']
      >['standardChange']
    },
  ],
  ['a template that waits', waitingTemplate],
  ...(['CouldNotCheck', 'NotEnforced'] as const).map((reason): [string, (d: StoryData) => void] => [
    `a fence, ${reason}`,
    (d) => {
      d.project!.status = {
        ...d.project!.status,
        conditions: [
          {
            type: 'FenceEnforced',
            status: reason === 'CouldNotCheck' ? 'Unknown' : 'False',
            reason,
            message: 'What the check found.',
          },
        ],
      }
    },
  ]),
  ['a project whose daily budget is spent', (d) => projectDaySpent(d, ['orders-api-13'])],
  ...SETUP_FAULTS.map((message, i): [string, (d: StoryData) => void] => [
    `a setup fault, ${i}`,
    (d) => setupFault(d, 'loyalty-points', message),
  ]),
]

describe('every decision and next step has a way to take it, outside Advanced (#935)', () => {
  for (const [who, session] of Object.entries(SESSIONS)) {
    it(`in the demo, ${who}`, () => {
      const d = demoStory(NOW)
      expect(decisions({ ...d, projects: [d.project!] }).length).toBeGreaterThan(8)
      expect(deadEnds(d, session)).toEqual([])
    })

    it.each(STATES)(`with %s, ${who}`, (_, change) => {
      expect(deadEnds(changed(change), session)).toEqual([])
    })
  }
})

describe('what the way is (#935)', () => {
  const box = (d: StoryData, kind: 'Unit' | 'Crew' | 'Problem', name: string, who: string) =>
    ways(page(d, kind, name, SESSIONS[who]).querySelector('.object-next'))
  const behind = STATES.find(([name]) => name === 'files an update left out')![1]
  const rerun = STATES.find(([name]) => name === 'a release whose run failed')![1]

  it.each([
    ['a failed part', 'Unit', 'storefront', () => undefined, 'Retry the scaffold…'],
    ['files left out', 'Unit', 'orders-api', behind, 'Take the quality standard’s version'],
    ['a failed release run', 'Crew', 'orders-api', rerun, 'Re-run v0.2.0’s failed runs'],
    ['a paused crew', 'Crew', 'storefront', () => undefined, 'Resume crew'],
  ] as const)('is the action itself for %s, or Sign in in its place', (_, kind, name, change, label) => {
    const d = changed(change)
    expect(box(d, kind, name, 'signed in')).toContain(label)
    expect(box(d, kind, name, 'nobody signs in')).toContain(label)
    expect(box(d, kind, name, 'signed out')).toContain('Sign in')
    expect(box(d, kind, name, 'signed out')).not.toContain(label)
    expect(box(d, kind, name, 'actions off')).toContain('See who may change things')
  })

  it('puts Sign in in the place of the primary action of what the UI decides, signed out', () => {
    const d = changed(waitingTemplate)
    for (const item of decisions(d)) {
      const here = item.done.inUI || item.awaitsAt || item.templateAnswer
      const first = ways(section(pane(d, item.key, SESSIONS['signed out']), 'Decide'))[0]
      expect(first === 'Sign in', item.title).toBe(Boolean(here))
    }
  })

  it('answers a template with Yes or No, only for a person signed in, beside a link to read it', () => {
    const d = changed(waitingTemplate)
    const key = decisions(d).find((i) => i.kind === 'template')!.key
    const decide = (who: string) => section(pane(d, key, SESSIONS[who]), 'Decide')
    expect(ways(decide('signed in'))).toEqual(['Yes, install it', 'No'])
    for (const who of ['signed out', 'nobody signs in', 'actions off'])
      expect(ways(decide(who)).join()).not.toMatch(/Yes|No\b/)
    const links = [...section(pane(d, key, SESSIONS['signed in']), 'Evidence')!.querySelectorAll('a')]
    expect(links.map((a) => a.getAttribute('href'))).toEqual([
      'https://gitea.example/webshop/problem-webshop/compare/main...thopus/template-godot-web'.replace(
        'https://gitea.example/webshop/problem-webshop',
        appOf(d).status!.repositoryURL!,
      ),
    ])
  })

  it('leads from a setup fault to Settings, Set up', () => {
    const d = changed((s) => setupFault(s, 'loyalty-points', SETUP_FAULTS[0]))
    const key = decisions(d).find((i) => i.setup)!.key
    const hrefs = (of: Element | null | undefined) =>
      [...(of?.querySelectorAll('a') ?? [])].map((a) => a.getAttribute('href') ?? '')
    const setUp = expect.arrayContaining([expect.stringMatching(/area=settings&tab=setup/)])
    expect(hrefs(section(pane(d, key, SESSIONS['signed in']), 'Decide'))).toEqual(setUp)
    expect(hrefs(page(d, 'Problem', 'loyalty-points', SESSIONS['signed in']).querySelector('.object-next'))).toEqual(
      setUp,
    )
  })

  it('says what is next on a hand-written app with Ready parts, not to write them (#957)', () => {
    const box = page(demoStory(NOW), 'Problem', 'stock', SESSIONS['signed in']).querySelector('.object-next')!
    expect(box.textContent).toContain('Nothing waits on you here.')
    expect(box.textContent).not.toContain('by hand')
    expect(box.classList.contains('object-next-person')).toBe(false)
    expect(box.querySelector('a')?.getAttribute('href')).toMatch(/kind=Unit&name=inventory-api/)
  })
})

describe('a kubectl line in Advanced (#935)', () => {
  /** The lines `d` shows signed out, each with whose risk it says it is. */
  function lines(d: StoryData): (string | undefined)[] {
    setPrefsForTest({ advanced: 'on' })
    const session = SESSIONS['signed out']
    const { items, pages } = whatIsNew(d)
    return [
      ...items.map((i) => pane(d, i.key, session)),
      ...pages.map(([kind, o]) => page(d, kind, o.metadata.name, session)),
    ]
      .flatMap((host) => [...host.querySelectorAll('code')])
      .filter((code) => /^kubectl /.test(code.textContent ?? ''))
      .map((code) => code.closest('.own-risk')?.querySelector('.own-risk-note')?.textContent)
  }

  it('stands under the sentence that says whose risk it is, on every decision and page of the demo', () => {
    const said = lines(demoStory(NOW))
    expect(said.length).toBeGreaterThan(5)
    expect(new Set(said)).toEqual(new Set([RISK]))
  })

  it.each(STATES)('stands under it with %s', (_, change) => {
    expect(lines(changed(change)).filter((said) => said !== RISK)).toEqual([])
  })
})
