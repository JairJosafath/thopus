// @vitest-environment happy-dom

// What waits for a person, on an app (#994): the form decides who guards the app, so a rule nobody touched is
// sent as it was read, a save that merges a waiting change says so first, and who may not change it sees why.

import { act, createElement } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, describe, expect, it } from 'vitest'
import type { CrewWriter } from '../../k8s/crews'
import type { ProblemWriter } from '../../k8s/problems'
import type { UiSession } from '../../k8s/session'
import type { SettingsWriter } from '../../k8s/settings'
import type { ApprovalRule, Crew, Problem, Project, Task, Unit } from '../../k8s/types'
import { ApiError } from '../../k8s/watch'
import { SessionContext } from '../../lib/hooks'
import { rulesKey } from '../../model/approvalOutlook'
import { WhatWaits } from './WhatWaits'

declare global {
  var IS_REACT_ACT_ENVIRONMENT: boolean
}
globalThis.IS_REACT_ACT_ENVIRONMENT = true

const IN: UiSession = { actions: true, mode: 'oidc', settings: true, user: { name: 'oidc:ada', groups: [] } }
const risk: ApprovalRule = { labels: ['risk/high'], require: 'Person' }
const big: ApprovalRule = { changedLinesOver: 400, require: 'Person' }
const docs: ApprovalRule = { paths: ['*.md'], require: 'None' }
const deps: ApprovalRule = { paths: ['*pyproject.toml', '*uv.lock'], require: 'Person' }
const byHand: ApprovalRule = { paths: ['*a & b/<x>*', 'sql, all/'], labels: ['R&D'], require: 'Person' }

const app = (approval?: ApprovalRule[]) =>
  ({
    metadata: { name: 'shop', namespace: 'web' },
    spec: { idea: 'A shop', crewDefaults: approval && { approval } },
  }) as unknown as Problem
const project = {
  metadata: { name: 'web', namespace: 'web' },
  status: {
    conditions: [
      { type: 'SettingsGranted', status: 'True', message: "Group admins may change this project's settings" },
    ],
  },
} as unknown as Project
const part = (name: string) =>
  ({
    metadata: { name, namespace: 'web' },
    spec: { problemRef: { name: 'shop' }, frameworkRef: { name: 'python-fastapi' } },
  }) as unknown as Unit
/** A crew the app made, with the app's rules or its own. */
const crew = (name: string, approval: ApprovalRule[] | undefined, own = false) =>
  ({
    metadata: {
      name,
      namespace: 'web',
      labels: { 'factory.thopus.io/problem': 'shop' },
      annotations:
        approval && !own
          ? { 'factory.thopus.io/problem-crew-defaults': JSON.stringify({ approval: rulesKey(approval) }) }
          : {},
    },
    spec: { unitRef: { name }, implementer: { name: 'claude' }, reviewer: { name: 'claude' }, approval },
  }) as unknown as Crew
/** A change that waits by the rule at `rule`, from 1. */
const held = (issue: number, rules: ApprovalRule[], rule: number, reason: string) =>
  ({
    metadata: { name: `api-${issue}`, namespace: 'web', labels: { 'factory.thopus.io/crew': 'api' } },
    spec: { kind: 'Implement', issue, unitRef: { name: 'api' }, agentRef: { name: 'claude' } },
    status: {
      phase: 'AwaitingApproval',
      issueTitle: `Change ${issue}`,
      approval: { require: 'Person', rule, reason, rules: rulesKey(rules) },
    },
  }) as unknown as Task

let root: Root | undefined
let host: HTMLElement
afterEach(async () => {
  await act(async () => root?.unmount())
  host?.remove()
})

interface Shown {
  crews?: Crew[]
  /** null: they can't be read. */
  tasks?: Task[] | null
  session?: UiSession
  rights?: string[]
  refuse?: Error
}
async function show(approval: ApprovalRule[] | undefined, shown: Shown = {}) {
  const { crews = [crew('api', approval)], tasks = [], session = IN, rights = ['web'] } = shown
  const sent: { was: string; rules: string }[] = []
  const answers = { refuse: shown.refuse }
  const writer = {
    setApproval: async (_ns: string, _name: string, was: ApprovalRule[], rules: ApprovalRule[]) => {
      if (answers.refuse) throw answers.refuse
      sent.push({ was: JSON.stringify(was), rules: JSON.stringify(rules) })
    },
  } as unknown as ProblemWriter
  const settings = {
    rights: async () => ({ projects: rights, acts: rights, newProject: false }),
  } as unknown as SettingsWriter
  host = document.createElement('div')
  document.body.append(host)
  root = createRoot(host)
  const render = (problem: Problem) =>
    act(async () =>
      root!.render(
        createElement(
          SessionContext.Provider,
          { value: session },
          createElement(WhatWaits, {
            problem,
            project,
            units: crews.map((c) => part(c.metadata.name)),
            crews,
            tasks: tasks ?? undefined,
            agents: [],
            writer,
            crewWriter: {} as CrewWriter,
            settings,
          }),
        ),
      ),
    )
  await render(app(approval))
  return { sent, answers, render }
}
const said = () => host.textContent ?? ''
const find = (label: string) =>
  [...host.querySelectorAll('button')].find((b) => (b.getAttribute('aria-label') ?? b.textContent)?.startsWith(label))
const press = (label: string) => act(async () => find(label)!.click())
const box = (label: string) =>
  [...host.querySelectorAll('label')].find((l) => l.textContent === label)!.querySelector('input')!
const tick = (label: string) => act(async () => box(label).click())
async function type(label: string, value: string) {
  const at =
    host.querySelector<HTMLInputElement>(`[aria-label="${label}"]`) ??
    host.querySelector<HTMLInputElement>(
      `#${CSS.escape([...host.querySelectorAll('label')].find((l) => l.textContent === label)!.htmlFor)}`,
    )!
  const proto = at.tagName === 'TEXTAREA' ? HTMLTextAreaElement.prototype : HTMLInputElement.prototype
  await act(async () => {
    Object.getOwnPropertyDescriptor(proto, 'value')!.set!.call(at, value)
    at.dispatchEvent(new Event('input', { bubbles: true }))
  })
}

describe('what waits for a person (#994)', () => {
  it('gives the four rules of the guide from four clicks', async () => {
    const { sent } = await show(undefined)
    expect(said()).toContain('No change waits for you.')
    await press('Change what waits')
    expect(find('Save')!.disabled).toBe(true)
    for (const label of ['New or updated dependencies', 'What is called risky', 'Big changes', 'Documentation'])
      await tick(label)
    await press('Save')
    expect(sent).toEqual([{ was: '[]', rules: JSON.stringify([deps, risk, big, docs]) }])
    expect(host.querySelector('[role=status]')!.textContent).toBe('Saved. This counts from now on.')
    expect(document.activeElement).toBe(host.querySelector('[role=status]'))
  })

  it('sends rules written by hand back to the byte, in their order', async () => {
    const was = [byHand, docs, { ...big, changedLinesOver: 90 }, { paths: ['x/'], require: 'Reviewer' as const }]
    const { sent } = await show(was)
    await press('Change what waits')
    await tick('What is called risky')
    await tick('Documentation')
    await tick('Documentation')
    await press('Save')
    expect(sent[0].was).toBe(JSON.stringify(was))
    expect(sent[0].rules).toBe(JSON.stringify([byHand, risk, ...was.slice(1)]))
  })

  it('counts the changes that would merge, and merges them only on a second click', async () => {
    const rules = [risk, big, docs]
    const tasks = [
      held(4, rules, 2, 'approval rule 2 (more than 400 changed lines) asks for a person'),
      held(5, rules, 2, 'approval rule 2 (more than 400 changed lines) asks for a person'),
    ]
    const { sent } = await show(rules, { tasks })
    await press('Change what waits')
    await tick('Big changes')
    expect(said()).toContain('2 changes that wait for you now will be merged:')
    expect(host.querySelector('.rules-lets a')!.textContent).toBe('#4 Change 4')
    await press('Save')
    expect(sent).toEqual([])
    // Another list is another question.
    await tick('Documentation')
    expect(find('Save')!.textContent).toBe('Save')
    await press('Save')
    await press('Save, and merge 2 changes')
    expect(sent).toHaveLength(1)
    expect(said()).toContain('2 changes that waited for you will be merged.')
  })

  it('takes the second press of a double click for none', async () => {
    const rules = [big]
    const { sent } = await show(rules, { tasks: [held(4, rules, 1, 'approval rule 1')] })
    await press('Change what waits')
    await tick('Big changes')
    await press('Save')
    await act(async () =>
      find('Save')!.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, detail: 2 })),
    )
    expect(sent).toEqual([])
  })

  it('says which changes it can’t tell of, and asks as well', async () => {
    const rules = [{ require: 'Person' as const }, deps]
    const { sent } = await show(rules, {
      tasks: [held(4, rules, 1, 'approval rule 1 (every change) asks for a person')],
    })
    await press('Change what waits')
    await tick('Everything')
    expect(said()).toContain('1 change that waits for you now may be merged.')
    await press('Save')
    expect(sent).toEqual([])
    await press('Save anyway')
    expect(sent).toHaveLength(1)
  })

  it('says so when the changes that wait can’t be read, unless none can go', async () => {
    const { sent } = await show([big], { tasks: null })
    await press('Change what waits')
    await tick('What is called risky')
    expect(said()).not.toContain('can’t be read')
    await tick('Big changes')
    expect(said()).toContain('Which changes wait for you now can’t be read.')
    await press('Save')
    expect(sent).toEqual([])
  })

  it('names the parts whose crew has rules of its own, and doesn’t count their changes', async () => {
    const tasks = [held(4, [big], 1, 'approval rule 1')]
    const { sent } = await show([big], { crews: [crew('api', [big], true), crew('web', [big])], tasks })
    expect(said()).toContain('Not in api: its crew has rules of its own')
    await press('Change what waits')
    await tick('Big changes')
    await press('Save')
    expect(sent).toHaveLength(1)
  })

  it('writes, changes and takes out a rule of one’s own, before what asks for less', async () => {
    const { sent } = await show([docs, byHand])
    await press('Change what waits')
    await press('Add a rule')
    expect(document.activeElement?.tagName).toBe('TEXTAREA')
    expect(find('Save')!.disabled).toBe(true)
    await type('Files', '/db')
    await press('Add this rule')
    expect(said()).toContain('A path starts at the top of the repository')
    await type('Files', 'db/\n*.sql')
    expect(said()).toContain('So: db/ or *.sql waits for you.')
    await press('Add this rule')
    await press('Take out the rule: *a & b')
    await press('Change the rule: db/')
    await type('More lines than', '20')
    await press('Keep this change')
    await press('Save')
    expect(sent[0].rules).toBe(
      JSON.stringify([{ paths: ['db/', '*.sql'], changedLinesOver: 20, require: 'Person' }, docs]),
    )
  })

  it('says that an earlier rule hides one, and puts it first', async () => {
    const { sent } = await show([docs, { paths: ['docs/legal.md'], require: 'Person' }])
    await press('Change what waits')
    expect(said()).toContain('This makes no difference: “*.md: needs nobody: green checks are enough” comes before it')
    // It would move the rule that is being written.
    await press('Change the rule: docs/legal.md')
    expect(find('Put this first')?.disabled ?? true).toBe(true)
    await press('Leave it')
    await press('Put this first')
    expect(said()).not.toContain('makes no difference')
    await press('Save')
    expect(JSON.parse(sent[0].rules)).toEqual([{ paths: ['docs/legal.md'], require: 'Person' }, docs])
  })

  it('takes another number of lines, and no nonsense', async () => {
    const { sent } = await show([big])
    await press('Change what waits')
    await type('Lines a change may have', 'many')
    expect(find('Save')!.disabled).toBe(true)
    await type('Lines a change may have', '250')
    await press('Save')
    expect(sent[0].rules).toBe('[{"changedLinesOver":250,"require":"Person"}]')
  })

  it('never saves over what somebody else changed', async () => {
    const refuse = new ApiError(409, 'What waits for you in shop changed since this page showed it')
    const { sent, render, answers } = await show([big], { refuse })
    await press('Change what waits')
    await tick('What is called risky')
    await press('Save')
    expect(said()).toContain('changed since this page showed it')
    expect(find('Save')).toBeUndefined()
    answers.refuse = undefined
    // The page heard of the change: the form starts from it.
    await render(app([docs]))
    await press('Look again')
    expect(box('Documentation').checked).toBe(true)
    expect(box('Big changes').checked).toBe(false)
    // And one that comes while the form is open.
    await tick('What is called risky')
    await render(app([docs, byHand]))
    expect(said()).toContain('Somebody changed this while you had it open.')
    expect(find('Save')).toBeUndefined()
    expect(sent).toEqual([])
  })

  it.each<[string, UiSession | undefined, string[], string]>([
    ['who may only act', IN, [], 'Only the group admins may. You may still approve a change.'],
    ['nobody signed in', { ...IN, user: null, login: '/ui/login' }, [], 'to change what waits for you.'],
    [
      'a page nobody signs in to',
      { actions: true, mode: 'service-account', user: null },
      [],
      'Nobody signs in to this page',
    ],
    ['a page with actions off', { actions: false, mode: 'off', user: null }, [], 'Nobody signs in to this page'],
  ])('shows the rules read only, with why: %s', async (_, session, rights, why) => {
    await show([risk, docs], { session, rights })
    expect(said()).toContain('A change with the label risk/high: waits for you')
    expect(said()).toContain('*.md: needs nobody: green checks are enough')
    expect(said()).toContain(why)
    expect(find('Change what waits')).toBeUndefined()
  })
})
