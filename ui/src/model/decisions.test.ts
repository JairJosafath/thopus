import { describe, expect, it } from 'vitest'
import { demoFactory } from '../demo/factoryFixture'
import { demoStory } from '../demo/fixture'
import { PROJECT_DAY_SPENT, projectDaySpent } from '../demo/projectBudget'
import { SETUP_FAULTS, setupFault } from '../demo/setupFault'
import type { StoryData } from '../k8s/sources'
import type { Condition, Problem, Project, Task } from '../k8s/types'
import { appDecisions, decisionCounts, decisions, projectDecisions, waitingLine, type Decision } from './decisions'
import { actionsOf } from './decisionView'
import { needs } from './needs'

const NOW = Date.parse('2026-12-08T12:00:00Z')
const NS = 'webshop'

/** The demo project, changed by `change` on a fresh copy. */
function demo(change?: (d: StoryData) => void): StoryData {
  const d = demoStory(NOW)
  change?.(d)
  return d
}

const problem = (d: StoryData, name: string): Problem => d.problems.find((p) => p.metadata.name === name)!
const task = (d: StoryData, name: string): Task => d.tasks.find((t) => t.metadata.name === name)!

/** The decisions of one subject, by its kind and name. */
const about = (d: StoryData, kind: string, name: string): Decision[] =>
  decisions(d).filter((x) => x.subject.kind === kind && x.subject.name === name)

describe('decisions: one per thing a person settles, from the demo (#568)', () => {
  const cases: {
    name: string
    data: () => StoryData
    subject: [string, string]
    want: Partial<Decision> & { kind: Decision['kind'] }
    links?: string[]
    fields?: string[]
  }[] = [
    {
      name: 'the planner’s question',
      data: () => demo(),
      subject: ['Problem', 'loyalty-points'],
      want: { kind: 'question', app: 'loyalty-points', verb: 'Answer', risk: 'routine' },
      links: ['Its repository'],
      fields: ['The question'],
    },
    {
      name: 'a setup fault, which is no question (#919)',
      data: () => demo((d) => setupFault(d, 'loyalty-points', SETUP_FAULTS[0])),
      subject: ['Problem', 'loyalty-points'],
      want: { kind: 'trouble', app: 'loyalty-points', verb: 'Fix', setup: true, phrase: 'needs its setup fixed' },
      links: [],
      fields: ['What stops it'],
    },
    {
      // The phase is what waits, whatever the NeedsYou condition says yet.
      name: 'a spec review',
      data: () => demo(),
      subject: ['Task', 'orders-api-21-spec'],
      want: {
        kind: 'specReview',
        app: 'webshop',
        verb: 'Review',
        title: 'Review the spec for “Let a customer cancel an unshipped order”',
      },
      links: ['The spec’s pull request #9', 'Its issue #21'],
      fields: ['Summary'],
    },
    {
      name: 'a change held by approval rules',
      data: () =>
        demo((d) => {
          task(d, 'orders-api-23').status!.phase = 'AwaitingApproval'
          task(d, 'orders-api-23').status!.approval = { require: 'Person', rule: 0, reason: 'it touches payments' }
        }),
      subject: ['Task', 'orders-api-23'],
      want: { kind: 'heldChange', app: 'webshop', verb: 'Approve' },
      // #569: the rule that holds it.
      fields: ['Why it is held'],
    },
    {
      name: 'a production deploy',
      data: () => demo(),
      subject: ['Unit', 'orders-api'],
      want: { kind: 'deploy', risk: 'production', verb: 'Approve', title: 'Approve v0.2.0 of Orders API for prod' },
      // #569: what changes, its release, and who a production deploy affects.
      links: ['At prod', 'Release v0.2.0'],
      fields: ['Version', 'Where', 'Runs there now', 'What changes', 'Risk', 'Who it affects'],
    },
    {
      name: 'a deploy to a development target, routine',
      data: () =>
        demo((d) => {
          d.deployTargets.find((t) => t.metadata.name === 'prod')!.spec.tier = 'development'
        }),
      subject: ['Unit', 'orders-api'],
      want: { kind: 'deploy', risk: 'routine' },
    },
    {
      name: 'a reviewer’s suggestion',
      data: () => demo(),
      subject: ['Problem', 'webshop'],
      want: {
        kind: 'suggestion',
        verb: 'Decide',
        title: 'Take or skip a suggestion for Orders API: Reject orders with a negative quantity',
      },
      links: ['Suggestion #17'],
      fields: ['Part', 'Suggestion'],
    },
    {
      name: 'a failed issue the autopilot asks about',
      data: () => demo(),
      subject: ['Problem', 'webshop'],
      want: { kind: 'failedIssue', title: 'Decide on a failed issue in Storefront (#3)' },
      fields: ['The question', 'It recommends', 'Why'],
    },
    {
      name: 'a failed issue with autopilot off',
      data: () =>
        demo((d) => {
          const p = problem(d, 'webshop')
          p.spec.autopilot = 'Off'
          p.status!.needsYou = []
          p.status!.failed = [
            { unit: 'storefront', number: 3, title: 'Add a reorder button', kind: 'failed', url: 'http://x/3' },
          ]
        }),
      subject: ['Problem', 'webshop'],
      want: { kind: 'failedIssue', title: 'Decide on a failed issue in Storefront: Add a reorder button' },
      links: ['Issue #3'],
    },
    {
      name: 'a learned preference',
      data: () =>
        demo((d) => {
          problem(d, 'webshop').status!.preferenceProposals = [
            { name: 'small-prs', sentence: 'Keep pull requests under 300 lines.', evidence: 'You split two big ones.' },
          ]
        }),
      subject: ['Problem', 'webshop'],
      want: { kind: 'preference', title: 'Keep a learned preference? Keep pull requests under 300 lines.' },
      fields: ['Preference', 'Learned from'],
    },
    {
      name: 'a reshape',
      data: () =>
        demo((d) => {
          problem(d, 'webshop').status!.needsYou!.push({
            kind: 'Reshape',
            name: 'orders-api',
            question: 'Split the payments out of orders-api?',
            why: 'Payments change on their own schedule.',
          })
        }),
      subject: ['Problem', 'webshop'],
      want: { kind: 'reshape', title: 'Reshape Orders API?' },
      // #569: a reshape's evidence is its plan.
      fields: ['The plan', 'Why'],
    },
    {
      name: 'a template an agent drafted (#814)',
      data: () =>
        demo((d) => {
          const status = problem(d, 'webshop').status!
          status.needsYou!.push({
            kind: 'Template',
            name: 'godot-web',
            question: 'May it be installed?',
            why: 'Other agents will follow what it brings.',
          })
          status.draft = { framework: 'godot-web', state: 'Waiting', branch: 'plan/2-template', guides: ['AGENTS.md'] }
        }),
      subject: ['Problem', 'webshop'],
      want: { kind: 'template', title: 'Read a drafted template: godot-web' },
      fields: ['What it is', 'Why it waits'],
    },
    {
      name: 'a template from the shared list (#816)',
      data: () =>
        demo((d) => {
          const status = problem(d, 'webshop').status!
          status.needsYou!.push({
            kind: 'Template',
            name: 'godot-web',
            question: 'May it be installed?',
            why: 'Other agents will follow what it brings.',
          })
          status.draft = {
            framework: 'godot-web',
            state: 'Waiting',
            branch: 'plan/2-template',
            guides: ['AGENTS.md'],
            listed: {
              template: 'browser-game@v1',
              list: 'https://git.example/list.yaml',
              repository: 'https://git.example/games',
            },
          }
        }),
      subject: ['Problem', 'webshop'],
      want: { kind: 'template', title: 'Read a shared template: godot-web' },
      fields: ['What it is', 'Written in', 'Why it waits'],
    },
    {
      name: 'a request from a tracker',
      data: () => demo(),
      subject: ['Problem', 'product-feedback'],
      want: { kind: 'request', title: 'Accept or decline a request: Add a dark mode to the storefront' },
      links: ['Request ENG-412'],
      fields: ['Request', 'From'],
    },
    {
      name: 'a spent daily budget (#755)',
      data: () => demo(),
      subject: ['Problem', 'product-feedback'],
      want: {
        kind: 'problemItem',
        title: 'Raise today’s budget of product-feedback, or wait for tomorrow',
        phrase: 'spent today’s budget',
      },
      fields: ['Spent today', 'Work that waits', 'Goes on by itself'],
    },
    {
      name: 'a question the plan went ahead on an assumption for (#809)',
      data: () =>
        demo((d) => {
          problem(d, 'webshop').status!.needsYou!.push({
            kind: 'Question',
            name: 'who-pays',
            question: 'Who pays for the return?',
            recommend: 'We go on with: The customer.',
          })
        }),
      subject: ['Problem', 'webshop'],
      want: { kind: 'problemItem', title: 'Who pays for the return?' },
    },
    {
      name: 'another item the autopilot leaves to the person',
      data: () =>
        demo((d) => {
          problem(d, 'webshop').status!.needsYou!.push({ kind: 'Task', name: 'orders-api-14', question: 'Stop it?' })
        }),
      subject: ['Problem', 'webshop'],
      want: { kind: 'problemItem', title: 'Stop it?' },
    },
    {
      name: 'a part that failed to scaffold',
      data: () => demo(),
      subject: ['Unit', 'storefront'],
      want: { kind: 'trouble', verb: 'Retry', title: 'Storefront failed to scaffold' },
    },
    {
      name: 'a Go module nobody can fetch',
      data: () => demo(),
      subject: ['Crew', 'orders-api'],
      want: { kind: 'trouble', app: 'webshop', title: 'Orders API’s Go module can’t be fetched' },
    },
  ]

  it.each(cases)('$name', ({ data, subject, want, links = [], fields = [] }) => {
    const found = about(data(), ...subject).filter((d) => d.kind === want.kind)
    expect(found.length).toBeGreaterThan(0)
    const d = found.find((x) => !want.title || x.title === want.title) ?? found[0]
    expect(d).toMatchObject({ namespace: NS === d.namespace ? NS : d.namespace, ...want })
    expect(d.evidence.links.map((l) => l.label)).toEqual(expect.arrayContaining(links))
    expect(d.evidence.fields.map((f) => f.label)).toEqual(expect.arrayContaining(fields))
    expect(d.done.elsewhere).toBeTruthy()
  })

  it("lists a spec's acceptance criteria and what the review left open for a person (#569)", () => {
    const data = demo((d) => {
      const s = task(d, 'orders-api-21-spec').status!
      s.spec = { path: 'specs/cancel.md', criteria: ['A shipped order can’t be cancelled'] }
      s.review = { ...s.review, open: [{ criterion: 'Refunds are paid back', why: 'no test reaches the bank' }] }
    })
    const d = about(data, 'Task', 'orders-api-21-spec').find((x) => x.kind === 'specReview')!
    expect(d.evidence.lists).toEqual([
      { label: 'Acceptance criteria', items: ['A shipped order can’t be cancelled'] },
      { label: 'Left open for you', items: ['Refunds are paid back (no test reaches the bank)'] },
    ])
  })

  it('names every kind the approver decides, and the demo has most of them', () => {
    expect(decisionCounts(decisions(demo())).map((c) => c.kind)).toEqual([
      'question',
      'planReview',
      'specReview',
      'deploy',
      'suggestion',
      'failedIssue',
      'request',
      'problemItem',
      'trouble',
    ])
  })

  it('says no Kubernetes outside Advanced: no kind, condition reason, field or kubectl in what a person reads', () => {
    const all = cases.flatMap((c) => decisions(c.data()))
    const words =
      /\b(Problem|Unit|Task|Crew|DeployTarget|kubectl|spec\.|status\.|NeedsYou|NeedsInput|WaitingForApproval)\b/
    for (const d of all) {
      const read = [
        d.title,
        d.verb,
        d.done.elsewhere,
        d.done.inUI?.label ?? '',
        ...d.evidence.fields.map((f) => f.label),
      ]
      for (const text of read) expect(text, `${d.key}: ${text}`).not.toMatch(words)
    }
    // The command and the condition stay, under advanced.
    expect(all.some((d) => d.advanced.command?.startsWith('kubectl'))).toBe(true)
  })

  it('counts a Problem’s question about a Task with a decision of its own once, with the question as evidence', () => {
    const d = demo((s) => {
      task(s, 'orders-api-23').status = { phase: 'Blocked', conditions: [] }
      problem(s, 'webshop').status!.needsYou!.push({ kind: 'Task', name: 'orders-api-23', question: 'Unblock it?' })
    })
    const items = decisions(d).filter((x) => x.subject.name === 'orders-api-23' || x.title === 'Unblock it?')
    expect(items).toHaveLength(1)
    expect(items[0]).toMatchObject({ kind: 'trouble', subject: { kind: 'Task', name: 'orders-api-23' } })
    expect(items[0].evidence.fields).toContainEqual({ label: 'The question', value: 'Unblock it?' })
  })

  it('keeps a Problem’s NeedsYou with nothing listed as one decision', () => {
    const d = demo((s) => {
      const p = problem(s, 'webshop')
      p.status!.needsYou = []
      p.status!.suggestions = []
      p.status!.conditions = [
        {
          type: 'NeedsYou',
          status: 'True',
          reason: 'Waiting',
          message: 'Retry storefront#3?',
          lastTransitionTime: '2026-12-08T11:00:00Z',
        },
      ]
    })
    expect(about(d, 'Problem', 'webshop')).toMatchObject([
      { kind: 'question', verb: 'Decide', phrase: 'has something only you can decide' },
    ])
  })

  it('says the one count in words', () => {
    expect([0, 1, 3].map(waitingLine)).toEqual(['nothing waits on you', '1 waits on you', '3 wait on you'])
  })
})

describe('one count everywhere (#568, audit finding 1)', () => {
  it("gives Decisions, the sidebar's count and the app cards the same count of the demo", () => {
    const story = demoStory(NOW)
    const factory = demoFactory(NOW)
    const project = decisions(story)
    // Decisions, and the sidebar's count beside it, read the factory across projects.
    const needItems = needs(factory)
    expect(needItems.filter((n) => n.namespace === NS)).toHaveLength(project.length)
    expect(projectDecisions(decisions(factory), NS)).toHaveLength(project.length)
    // The Problem cards: each app's decisions, and together with what belongs to none, all of them.
    const cards = story.problems.map((p) => appDecisions(project, NS, p.metadata.name).length)
    const none = project.filter((d) => !d.app).length
    expect(cards.reduce((a, b) => a + b, 0) + none).toBe(project.length)
    // Today's demo: 13, where Needs you said 5, the Loop 2 and the cards 1 and 2 before #568 (the audit's numbers).
    expect(project).toHaveLength(13)
    expect(Object.fromEntries(story.problems.map((p, i) => [p.metadata.name, cards[i]]))).toMatchObject({
      webshop: 8,
      'loyalty-points': 1,
      'product-feedback': 3,
    })
  })
})

describe('the cluster’s fence: one item for the install, whatever the number of projects (#778)', () => {
  const project = (ns: string, status: string, reason: string): Project => ({
    metadata: { name: ns, namespace: ns },
    status: { conditions: [{ type: 'FenceEnforced', status, reason, message: `why ${ns}` } as Condition] },
  })
  const fence = (projects: Project[]) => decisions({ ...demo(), projects }).filter((d) => d.subject.kind === 'Project')

  it.each<[string, Project[], string | undefined]>([
    ['enforced', [project('shop', 'True', 'Enforced')], undefined],
    ['being checked for the first time', [project('shop', 'Unknown', 'Checking')], undefined],
    ['the check is off', [project('shop', 'Unknown', 'CheckOff')], undefined],
    ['an operator from before the check', [{ metadata: { name: 'shop', namespace: 'shop' } }], undefined],
    [
      'open',
      [project('zoo', 'False', 'NotEnforced'), project('shop', 'False', 'NotEnforced')],
      'Your cluster ignores the network rules that fence agents',
    ],
    [
      'a check that couldn’t run, told apart from an open fence',
      [project('zoo', 'Unknown', 'CouldNotCheck'), project('shop', 'Unknown', 'CouldNotCheck')],
      'thopus can’t tell whether your cluster fences agents',
    ],
  ])('%s', (_name, projects, title) => {
    expect(fence(projects).map((d) => d.title)).toEqual(title ? [title] : [])
  })

  it('comes first, says why and links to what to do', () => {
    const items = decisions({ ...demo(), projects: [project('zoo', 'False', 'NotEnforced')] })
    expect(items[0]).toMatchObject({
      kind: 'trouble',
      verb: 'Fix',
      evidence: { fields: [{ label: 'Why', value: 'why zoo' }] },
      advanced: { reason: 'NotEnforced', message: 'why zoo' },
      place: { to: { page: { ns: 'zoo', kind: 'Project', name: 'zoo' } } },
    })
    expect(items[0].evidence.links[0].url).toMatch(/requirements\.md#check-the-network-plugin$/)
    expect(appDecisions(items, 'webshop', 'webshop')).not.toContain(items[0])
  })
})

describe('a project’s daily budget: one item for the project, however many apps wait (#943)', () => {
  const spent = (tasks: string[], change?: (d: StoryData) => void) => {
    const d = demo((d) => {
      projectDaySpent(d, tasks)
      change?.(d)
    })
    return decisions({ ...d, projects: [d.project!] }).filter((x) => x.subject.kind === 'Project')
  }

  it('names the project, what was spent, what waits and the hour it goes on', () => {
    const items = spent(['orders-api-13', 'orders-api-23'])
    expect(items).toHaveLength(1)
    expect(items[0]).toMatchObject({
      kind: 'problemItem',
      title: 'Raise today’s budget of project Webshop, or wait for tomorrow',
      since: '2026-12-24T09:30:00Z',
      evidence: {
        fields: [
          { label: 'Spent today', value: '$51.30 of $50.00' },
          { label: 'Work that waits', value: '2' },
          { label: 'Goes on by itself', value: '2026-12-25 00:00 UTC' },
        ],
      },
      advanced: { reason: 'OverProjectDailyBudget', message: PROJECT_DAY_SPENT },
    })
    expect(items[0].app).toBeUndefined()
    expect(items[0].evidence.links[0].url).toMatch(/cost\.md#limit-the-day-of-a-whole-project$/)
    // It is raised in Settings (#945).
    expect(actionsOf(items[0])).toMatchObject({
      primary: 'Raise the budget',
      target: { place: { area: 'settings', tab: 'projects' } },
    })
  })

  it('asks nothing while no work waits, or once the budget is raised', () => {
    expect(spent([])).toEqual([])
    const raised = spent(['orders-api-13'], (d) => {
      d.project!.status!.conditions = [{ type: 'WithinDailyBudget', status: 'True', reason: 'WithinBudget' }]
    })
    expect(raised).toEqual([])
  })
})

it('leads work that waits for a model server’s price to where the price is given (#994)', () => {
  const waiting: Task = {
    metadata: { name: 'cart-1', namespace: 'shop' },
    spec: { goal: 'Add a cart' },
    status: {
      phase: 'Implementing',
      conditions: [
        {
          type: 'Progressing',
          status: 'True',
          reason: 'ModelNotPriced',
          message: "The model server llm has no price that thopus can read, so a budget can't count what a run costs",
        },
      ],
    },
  } as Task
  const [d, ...others] = decisions({ ...demoStory(NOW), problems: [], units: [], crews: [], tasks: [waiting] })
  expect(others).toEqual([])
  expect(d.title).toBe('Say what the model server llm costs')
  expect(d.done.at).toEqual({ area: 'settings', tab: 'servers' })
})
