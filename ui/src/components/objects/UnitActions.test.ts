import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import type { UnitWriter } from '../../k8s/units'
import type { UiSession } from '../../k8s/session'
import type { Agent, Unit, Crew } from '../../k8s/types'
import { SessionContext } from '../../lib/hooks'
import { UnitActions } from './UnitActions'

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
  approveDeploy: async () => undefined,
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

describe('UnitActions', () => {
  it('shows nothing with actions off, or before the session is known', () => {
    expect(render({ actions: false, mode: 'off', user: null }, unit('Failed'))).toBe('')
    expect(render(undefined, unit('Failed'))).toBe('')
  })

  it('offers the retry only on a Failed Unit, with a dialog linking the repository', () => {
    const failed = render(serviceAccount, unit('Failed'))
    expect(failed).toContain('Retry the scaffold…')
    expect(failed).toContain('<dialog')
    expect(failed).toContain('Empty the repository first')
    expect(failed).toContain('href="https://gitea.example/webshop/orders-api"')
    expect(render(serviceAccount, unit('Ready'))).not.toContain('Retry the scaffold')
  })

  it('offers a goal box naming the Crew’s implementer and reviewer, never refusing an empty goal itself', () => {
    const html = render(serviceAccount, unit('Ready'))
    expect(html).toContain('Start the Task')
    expect(html).toMatch(/claude<\/span> implements it and <span class="mono">codex<\/span> reviews it/)
    expect(html).not.toMatch(/<button type="submit"[^>]*disabled/)
  })

  it('says a Task needs a Crew when the Unit has none', () => {
    const html = render(serviceAccount, unit('Ready'), null)
    expect(html).toContain('sees no Crew for orders-api')
    expect(html).not.toContain('Start the Task')
  })

  it('offers to take or keep the Standard’s files left out, naming each with its ref', () => {
    const html = render(serviceAccount, behind())
    expect(html).toContain('Quality standard files left out')
    expect(html).toMatch(/Makefile<\/span> <span class="muted">at v1\.1\.0/)
    expect(html).toMatch(/\.golangci\.yml<\/span> <span class="muted">at v1\.2\.0/)
    expect(html).toContain('Take the quality standard’s version')
    expect(html).toContain('Keep ours')
    expect(html).toContain('lists the lines it drops')
    expect(render(serviceAccount, unit('Ready'))).not.toContain('Quality standard files left out')
  })

  it('shows each file’s change collapsed beside the take and keep buttons', () => {
    const html = render(serviceAccount, behind())
    expect(html).toContain('<details class="left-out-change"><summary>What the Standard changed')
    expect(html).toContain('+lint: fmt')
    expect(html.match(/<details/g)).toHaveLength(1)
    expect(html.indexOf('+lint: fmt')).toBeLessThan(html.indexOf('Keep ours'))
  })

  it('offers no answer while a take runs or stopped, and one after another update stopped', () => {
    const take = { ref: 'v1.3.0', take: true, pullRequest: 9 }
    expect(render(serviceAccount, behind(take))).not.toContain('Keep ours')
    expect(render(serviceAccount, behind({ ...take, stopped: 'UpdateRefused' }))).not.toContain('Keep ours')
    expect(render(serviceAccount, behind({ ref: 'v1.4.0' }))).not.toContain('Keep ours')
    expect(render(serviceAccount, behind({ ref: 'v1.4.0', stopped: 'UpdateRefused' }))).toContain('Keep ours')
  })

  it('says to sign in, in place of the buttons, in OIDC mode with nobody signed in', () => {
    const html = render(signedOut, unit('Failed'))
    expect(html).toContain('Sign in to retry its scaffold or start a task or an agent comparison on it.')
    expect(html).toContain('href="/ui/login?return=')
    expect(html).not.toContain('<button')
    const signedIn = render({ ...signedOut, user: { name: 'oidc:ada@example.com', groups: [] } }, unit('Failed'))
    expect(signedIn).toContain('Retry the scaffold…')
    expect(render(signedOut, behind())).toContain(
      'Sign in to take or keep its quality standard’s files left out or start a task or an agent comparison on it.',
    )
  })

  describe('Start a Benchmark (#559)', () => {
    it('offers two variants picked from the namespace’s Agents, from main’s head as read', () => {
      const html = render(serviceAccount, unit('Ready'))
      expect(html).toContain('Start a Benchmark')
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
      expect(html).toContain('Start the Benchmark')
      // It judges nothing itself: the submit button is never disabled for what was typed.
      expect(html).not.toMatch(/<button type="submit"[^>]*disabled/)
    })

    it('makes and changes no Agent: it only picks them', () => {
      const html = render(serviceAccount, unit('Ready'))
      expect(html).not.toMatch(/name="(image|harness|model)"/)
      expect(html).toContain('make or change an Agent with kubectl')
    })

    it('says why it can’t start without main’s commit or any Agent', () => {
      const noChecks = unit('Ready')
      delete noChecks.status!.checks
      expect(render(serviceAccount, noChecks)).toContain('has read no commit for orders-api’s main')
      expect(render(serviceAccount, noChecks)).not.toContain('Start the Benchmark')
      const branch = unit('Ready')
      branch.status!.checks = { commit: 'main' }
      expect(render(serviceAccount, branch)).not.toContain('Start the Benchmark')
      const none = render(serviceAccount, unit('Ready'), crew, [agent('elsewhere', undefined, 'other')])
      expect(none).toContain('sees none there')
      expect(none).not.toContain('Start the Benchmark')
    })
  })
})
