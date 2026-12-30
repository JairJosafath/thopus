// @vitest-environment happy-dom

import { act, createElement } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { demoStory } from '../../demo/fixture'
import type { ProblemWriter } from '../../k8s/problems'
import type { UiSession } from '../../k8s/session'
import { SessionContext } from '../../lib/hooks'
import { decisions } from '../../model/decisions'
import { AppPage } from '../objects/AppPage'
import { AnswerTemplate, TemplateWay } from './AnswerTemplate'

const NOW = Date.parse('2026-06-01T12:00:00Z')
const DIGEST = `sha256:${'0a1b2c3d'.repeat(8)}`
const answerTemplate = vi.fn<ProblemWriter['answerTemplate']>(async () => undefined)
const writer = { answerTemplate } as unknown as ProblemWriter
const signedIn: UiSession = { actions: true, mode: 'account', user: { name: 'thopus:owner', groups: [] } }
const signedOut: UiSession = { ...signedIn, user: null }
const asTheUI: UiSession = { actions: true, mode: 'service-account', user: null }

let root: Root
beforeEach(() => {
  vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true)
  answerTemplate.mockReset()
  answerTemplate.mockImplementation(async () => undefined)
  document.body.innerHTML = '<div id="root"></div>'
  root = createRoot(document.getElementById('root')!)
})
afterEach(async () => {
  await act(async () => root.unmount())
  vi.unstubAllGlobals()
})

const render = (element: ReturnType<typeof createElement>, session?: UiSession) =>
  act(async () => root.render(createElement(SessionContext.Provider, { value: session }, element)))
const button = (name: string) => [...document.querySelectorAll('button')].find((b) => b.textContent === name)
const click = (name: string) => act(async () => button(name)!.click())
const text = () => document.body.textContent

describe('a person’s answer to a template (#935)', () => {
  const buttons = createElement(AnswerTemplate, { namespace: 'webshop', name: 'game', digest: DIGEST, writer })

  it.each([
    ['Yes, install it', 'Yes', 'You said yes. thopus installs it'],
    ['No', 'No', 'You said no. thopus does not install it.'],
  ])('%s is one write, to the files shown, and says so', async (name, answer, says) => {
    await render(buttons)
    await click(name)
    expect(answerTemplate.mock.calls).toEqual([['webshop', 'game', DIGEST, answer]])
    expect(text()).toContain(says)
    expect(button(name)).toBeUndefined()
  })

  it('keeps the buttons and shows why, when the files changed since', async () => {
    answerTemplate.mockRejectedValue(new Error('no longer waits for an answer, so nothing was saved'))
    await render(buttons)
    await click('Yes, install it')
    expect(text()).toContain('no longer waits for an answer, so nothing was saved')
    expect(button('Yes, install it')).toBeDefined()
  })

  it.each([
    ['signed out', signedOut, 'Sign into say yes or no to it.'],
    ['where nobody signs in', asTheUI, 'Only a person signed in says yes or no to it. See who may change things'],
  ])('has no button %s', async (_, session, says) => {
    await render(createElement(TemplateWay, { namespace: 'a', name: 'b', digest: DIGEST, writer }), session)
    expect(document.querySelector('button')).toBeNull()
    expect(text()?.replace(/\s+/g, ' ').replace('Sign in to', 'Sign into')).toContain(says)
  })

  it('stands on the app’s page, with a link to its files and no command', async () => {
    const data = demoStory(NOW)
    const problem = data.problems.find((p) => p.metadata.name === 'webshop')!
    problem.status!.draft = { framework: 'godot-web', state: 'Waiting', branch: 'thopus/t', digest: DIGEST }
    problem.status!.needsYou = [
      {
        kind: 'Template',
        name: 'godot-web',
        question: 'It needs godot-web: may it be installed?',
        recommend: 'Read it, then: kubectl -n webshop patch problem webshop',
      },
    ]
    // The page pins the oldest decision: this one alone.
    const only = decisions({ ...data, projects: [] }).filter((d) => d.kind === 'template')
    await render(createElement(AppPage, { problem, data, decisions: only, writer }), signedIn)
    expect(text()).toContain('may it be installed?')
    expect(text()).not.toContain('kubectl')
    const read = [...document.querySelectorAll('a')].map((a) => a.getAttribute('href'))
    expect(read).toContain(`${problem.status!.repositoryURL}/compare/main...thopus/t`)
    await click('Yes, install it')
    expect(answerTemplate.mock.calls).toEqual([['webshop', 'webshop', DIGEST, 'Yes']])
  })
})
