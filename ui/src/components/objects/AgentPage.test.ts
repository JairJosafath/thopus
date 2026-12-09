// An Agent's page (docs/plans/done/harness-choice.md, step 10, #558).

import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { demoStory } from '../../demo/fixture'
import type { Agent } from '../../k8s/types'
import { agentTasks, describeApproach } from '../../model/agents'
import { hasPage } from '../../model/lifecycle'
import { ContextPanel } from '../factory/ContextPanel'
import { AgentPage } from './AgentPage'

const text = (html: string) =>
  html
    .replace(/<[^>]+>/g, ' ')
    .replace(/&#x27;/g, "'")
    .replace(/\s+/g, ' ')

const story = demoStory(Date.parse('2026-10-16T04:00:00Z'))
const agent = (name: string) => story.agents.find((a) => a.metadata.name === name) as Agent

describe('An Agent’s page (harness-choice, step 10)', () => {
  // The links read the page's address.
  beforeEach(() => vi.stubGlobal('window', { location: { pathname: '/', search: '', hash: '' } }))

  it('is a page of its own', () => {
    expect(hasPage('Agent')).toBe(true)
  })

  it('says its harness and approach, and what the approach means', () => {
    const html = renderToStaticMarkup(
      createElement(AgentPage, { agent: agent('implementer-lean'), tasks: story.tasks }),
    )
    const words = text(html)
    expect(words).toContain('Harness claude-code')
    expect(words).toContain(
      'Approach lean: each role offered only the tools it needs, the repository’s project settings alone, and no MCP server',
    )
    expect(words).toContain('Model claude-sonnet-5-5')
    expect(words).toContain('None of its runs has reported its first turn yet.')
  })

  it('says an Agent that names neither runs claude-code the default way', () => {
    const claude = agent('claude')
    expect(claude.spec.harness).toBeUndefined()
    expect(describeApproach(claude)).toMatch(/^default: what the harness does on its own/)
    const words = text(renderToStaticMarkup(createElement(AgentPage, { agent: claude, tasks: [] })))
    expect(words).toContain('Harness claude-code · the default')
    expect(words).toContain('Model the harness’s default')
  })

  it('lists the Tasks it runs and its runs’ first turns, about their overhead', () => {
    const implementer = agent('claude-implementer')
    const ran = agentTasks(implementer, story.tasks)
    expect(ran.length).toBeGreaterThan(2)
    // Newest first.
    const created = ran.map((t) => t.metadata.creationTimestamp ?? '')
    expect(created).toEqual([...created].sort().reverse())
    const words = text(renderToStaticMarkup(createElement(AgentPage, { agent: implementer, tasks: story.tasks })))
    expect(words).toContain('implement claude-code default 3 31,600 about 29,000')
  })
})

describe('Context per role in the Work area (harness-choice, step 10)', () => {
  it('tables each role, harness and approach, the overhead said as about', () => {
    const words = text(
      renderToStaticMarkup(createElement(ContextPanel, { tasks: story.tasks, loaded: true, troubles: [] })),
    )
    expect(words).toContain('implement claude-code 2.1.333 default 3 31,600 about 29,000')
    expect(words).toContain('review claude-code 2.1.333 default 3 29,900 about 28,250')
  })

  it('says why it is empty', () => {
    const words = text(renderToStaticMarkup(createElement(ContextPanel, { tasks: [], loaded: true, troubles: [] })))
    expect(words).toContain('No agent run has reported its first turn yet.')
  })
})
