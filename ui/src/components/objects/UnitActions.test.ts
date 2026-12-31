import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { beforeAll, describe, expect, it, vi } from 'vitest'
import type { UnitWriter } from '../../k8s/units'
import type { UiSession } from '../../k8s/session'
import type { Agent, Unit, Crew } from '../../k8s/types'
import { SessionContext } from '../../lib/hooks'
import { answerable, UnitActions, UnitNextAction } from './UnitActions'

const unit = (phase: 'Ready' | 'Failed'): Unit => ({
  metadata: { name: 'orders-api', namespace: 'webshop' },
  spec: {
    problemRef: { name: 'webshop-core' },
    type: 'service',
    gitProviderRef: { name: 'gitea' },
    frameworkRef: { name: 'python-fastapi' },
  },
  status: {
    phase,
    repositoryURL: 'https://gitea.example/webshop/orders-api',
    checks: { commit: '0123456789abcdef0123456789abcdef01234567', state: 'success' },
  },
})
const agent = (name: string, harness?: Agent['spec']['harness'], namespace = 'webshop'): Agent => ({
  metadata: { name, namespace },
  spec: { harness, model: harness === 'claude-code' ? 'claude-sonnet-5-5' : undefined },
})
const agents = [agent('codex', 'codex'), agent('claude', 'claude-code'), agent('elsewhere', undefined, 'other')]
const behind = (update?: NonNullable<NonNullable<Unit['status']>['standard']>['update']): Unit => {
  const c = unit('Ready')
  c.status!.standard = {
    name: 'go-standard',
    ref: 'v1.3.0',
    behind: [
      { path: 'Makefile', ref: 'v1.1.0', change: '--- Makefile (v1.1.0)\n+++ Makefile (v1.3.0)\n-lint:\n+lint: fmt\n' },
      { path: '.golangci.yml', ref: 'v1.2.0' },
    ],
    update,
  }
  return c
}
const crew: Crew = {
  metadata: { name: 'orders-api', namespace: 'webshop' },
  spec: { unitRef: { name: 'orders-api' }, implementer: { name: 'claude' }, reviewer: { name: 'codex' } },
}
const writer: UnitWriter = {
  retry: async () => undefined,
  answerStandard: async () => undefined,
  setChecks: async () => undefined,
  setCheckContexts: async () => undefined,
  approveDeploy: async () => undefined,
  setDeploy: async () => undefined,
  setPromises: async () => undefined,
  setVersion: async () => undefined,
  startTask: async () => 'orders-api-x7k2p',
  startBenchmark: async () => 'orders-api-b4n7q',
}
const serviceAccount: UiSession = { actions: true, mode: 'service-account', user: null }
const signedOut: UiSession = { actions: true, mode: 'oidc', user: null, login: '/ui/login', logout: '/ui/logout' }

function render(
  session: UiSession | undefined,
  c: Unit,
  withCrew: Crew | null = crew,
  withAgents: Agent[] = agents,
): string {
  return renderToStaticMarkup(
    createElement(
      SessionContext.Provider,
      { value: session },
      createElement(UnitActions, { unit: c, crew: withCrew ?? undefined, agents: withAgents, writer }),
    ),
  )
}

// The page's links read the URL they are on.
beforeAll(() => vi.stubGlobal('window', { location: { pathname: '/', search: '', hash: '' } }))

/** What the page's "What you do now" does (#935). */
const next = (session: UiSession | undefined, c: Unit, action: 'retry' | 'leftOut'): string =>
  renderToStaticMarkup(
    createElement(
      SessionContext.Provider,
      { value: session },
      createElement(UnitNextAction, { unit: c, action, writer }),
    ),
  )

describe('UnitActions', () => {
  it('shows nothing with actions off, or before the session is known', () => {
    expect(render({ actions: false, mode: 'off', user: null }, unit('Failed'))).toBe('')
    expect(render(undefined, unit('Failed'))).toBe('')
  })

  it('offers the retry with a dialog linking the repository', () => {
    const failed = next(serviceAccount, unit('Failed'), 'retry')
    expect(failed).toContain('Retry the scaffold…')
    expect(failed).toContain('<dialog')
    expect(failed).toContain('Empty the repository first')
    expect(failed).toContain('href="https://gitea.example/webshop/orders-api"')
  })

  it('offers a goal box naming the Crew’s implementer and reviewer, never refusing an empty goal itself', () => {
    const html = render(serviceAccount, unit('Ready'))
    expect(html).toContain('Start the task')
    expect(html).toMatch(/claude<\/span> implements it and <span class="mono">codex<\/span> reviews it/)
    expect(html).not.toMatch(/<button type="submit"[^>]*disabled/)
  })

  it('says a Task needs a Crew when the Unit has none', () => {
    const html = render(serviceAccount, unit('Ready'), null)
    expect(html).toContain('sees no crew for orders-api')
    expect(html).not.toContain('Start the task')
  })

  it('offers to take or keep the Standard’s files left out', () => {
    const html = next(serviceAccount, behind(), 'leftOut')
    expect(html).toContain('Take the quality standard’s version')
    expect(html).toContain('Keep ours')
  })

  it('takes no answer while a take runs or stopped, and one after another update stopped', () => {
    const take = { ref: 'v1.3.0', take: true, pullRequest: 9 }
    expect(answerable(behind())).toBe(true)
    expect(answerable(unit('Ready'))).toBe(false)
    expect(answerable(behind(take))).toBe(false)
    expect(answerable(behind({ ...take, stopped: 'UpdateRefused' }))).toBe(false)
    expect(answerable(behind({ ref: 'v1.4.0' }))).toBe(false)
    expect(answerable(behind({ ref: 'v1.4.0', stopped: 'UpdateRefused' }))).toBe(true)
  })

  it('says to sign in, in place of the buttons, in OIDC mode with nobody signed in', () => {
    for (const html of [
      render(signedOut, unit('Ready')),
      next(signedOut, unit('Failed'), 'retry'),
      next(signedOut, behind(), 'leftOut'),
    ]) {
      expect(html).toContain('href="/ui/login?return=')
      expect(html).not.toContain('<button')
    }
    expect(render(signedOut, unit('Ready'))).toContain('to start a task or an agent comparison on it.')
    expect(next(signedOut, unit('Failed'), 'retry')).toContain('to retry its scaffold.')
    expect(next(signedOut, behind(), 'leftOut')).toContain('to take or keep those files.')
    const ada = { ...signedOut, user: { name: 'oidc:ada@example.com', groups: [] } }
    expect(next(ada, unit('Failed'), 'retry')).toContain('Retry the scaffold…')
  })

  it('says who may, with actions off (#935)', () => {
    const html = next({ actions: false, mode: 'off', user: null }, unit('Failed'), 'retry')
    expect(html).toContain('This page can’t retry its scaffold: changes are turned off here.')
    expect(html).toMatch(/href="[^"]*area=settings&amp;tab=access"/)
  })

  describe('Start a Benchmark (#559)', () => {
    it('offers two variants picked from the namespace’s Agents, from main’s head as read', () => {
      const html = render(serviceAccount, unit('Ready'))
      expect(html).toContain('Start an agent comparison')
      expect(html).toContain('from main at <span class="mono">0123456789ab</span>')
      expect(html.match(/<fieldset/g)).toHaveLength(2)
      expect(html).toContain('Variant <span class="mono">variant-1</span>')
      expect(html).toContain('Variant <span class="mono">variant-2</span>')
      // Its own namespace's Agents only, by name, with their harness and model.
      expect(html).toContain('<option value="claude">claude (claude-code, claude-sonnet-5-5)</option>')
      expect(html).toContain('<option value="codex">codex (codex)</option>')
      expect(html).not.toContain('elsewhere')
      expect(html.indexOf('value="claude"')).toBeLessThan(html.indexOf('value="codex"'))
      expect(html).toContain('The implementer')
      expect(html).toContain('Nobody')
      expect(html).toContain('Add a variant')
      expect(html).not.toContain('Remove this variant')
      expect(html).toContain('Budget, US dollars')
      expect(html).toContain('Start the agent comparison')
      // It judges nothing itself: the submit button is never disabled for what was typed.
      expect(html).not.toMatch(/<button type="submit"[^>]*disabled/)
    })

    it('makes and changes no Agent: it only picks them', () => {
      const html = render(serviceAccount, unit('Ready'))
      expect(html).not.toMatch(/name="(image|harness|model)"/)
      expect(html).toMatch(/href="[^"]*area=settings&amp;tab=agents">See the agents, change one or add one/)
    })

    it('says why it can’t start without main’s commit or any Agent', () => {
      const noChecks = unit('Ready')
      delete noChecks.status!.checks
      expect(render(serviceAccount, noChecks)).toContain('has read no commit for orders-api’s main')
      expect(render(serviceAccount, noChecks)).not.toContain('Start the agent comparison')
      const branch = unit('Ready')
      branch.status!.checks = { commit: 'main' }
      expect(render(serviceAccount, branch)).not.toContain('Start the agent comparison')
      const none = render(serviceAccount, unit('Ready'), crew, [agent('elsewhere', undefined, 'other')])
      expect(none).toContain('this page sees none')
      expect(none).not.toContain('Start the agent comparison')
    })
  })
})
