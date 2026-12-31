// Kubernetes only in Advanced (docs/plans/done/ui-v2-roles.md, D1; step 6, #572):
// walks every area and every object page of the demo, each tab of each, its
// folds opened, in each role with Advanced mode off, and fails on a word only
// Advanced may show: a kind name without a product word, a condition's type or
// reason, a phase as status writes it, a spec. or status. field, a namespace,
// a pod, a node, a Secret, the API group or a kubectl line. With Advanced on
// they are back.
//
// Needs a build and Chromium:  npm run test:e2e

import assert from 'node:assert/strict'
import path from 'node:path'
import { after, before, describe, it } from 'node:test'
import { fileURLToPath } from 'node:url'
import { launchChromium } from '../scripts/browser.mjs'
import { createServer, resolveUpstream } from '../server.mjs'
import { listen } from './fakeApi.mjs'
import { fixtureApi, loadFixture } from './fixture.mjs'

const dist = path.join(path.dirname(fileURLToPath(import.meta.url)), '..', 'dist')
const NOW = Date.parse('2026-06-01T12:00:00Z')

/**
 * The kinds with no word of their own in words.ts, whose names only Advanced
 * shows (a crew, an agent, a task, a session and a project are the product's
 * own words). ExternalSystem stands for a context file's kind as the planner
 * wrote it, which reads "External system".
 */
const KINDS = [
  'Problem',
  'Unit',
  'Standard',
  'Compute',
  'Deployment',
  'Bundle',
  'Domain',
  'GitProvider',
  'DeployTarget',
  'TestEnvironment',
  'Framework',
  'Connector',
  'Benchmark',
  'ExternalSystem',
]

/** The keys whose values are a condition's type or reason, or a phase or state as status writes it. */
const REASON_KEYS = new Set(['reason', 'type', 'phase', 'stopped', 'state', 'outcome'])

/** Every such value of the fixture written as one CamelCase word, such as AwaitingApproval or NextRound. */
function reasonsOf(...data) {
  const found = new Set()
  const walk = (value, key) => {
    if (Array.isArray(value)) value.forEach((v) => walk(v, key))
    else if (value && typeof value === 'object') for (const [k, v] of Object.entries(value)) walk(v, k)
    else if (typeof value === 'string' && REASON_KEYS.has(key) && /^[A-Z][a-z0-9]+[A-Z][A-Za-z0-9]*$/.test(value))
      found.add(value)
  }
  for (const d of data) walk(d)
  return [...found]
}

/** The words only Advanced shows, as patterns, from the kinds above and the fixture's reasons. */
function advancedWords(reasons) {
  return [
    /\bkubectl\b/g,
    /\b(?:spec|status|metadata)\.[a-zA-Z]+/g,
    /\bnamespaces?\b/gi,
    /\bpods?\b/gi,
    /\bnodes?\b/g,
    /\bSecrets?\b/g,
    /\bConditions\b/g,
    /factory\.thopus\.io|v1beta1/g,
    new RegExp(`\\b(?:${KINDS.join('|')})s?\\b`, 'g'),
    new RegExp(`\\b(?:${reasons.join('|')})\\b`, 'g'),
  ]
}

/** What `text` says that only Advanced may, each with a little of the text around it. */
function found(text, patterns) {
  const hits = []
  for (const re of patterns)
    for (const m of text.matchAll(re))
      hits.push(`"${m[0]}" in …${text.slice(Math.max(0, m.index - 40), m.index + 50).replace(/\s+/g, ' ')}…`)
  return hits
}

/** Changes the demo's story to the states with words of their own that it has not (#935). */
function notInTheDemo(data) {
  const task = data.tasks?.find((t) => t.metadata.name === 'orders-api-13')
  if (task) {
    task.status.tokens = { ...task.status.tokens, sessionHandoffs: 2 }
    delete task.status.runs
  }
  for (const project of [data.project, ...(data.projects ?? [])].filter((p) => p?.metadata.name === 'webshop'))
    project.status = {
      ...project.status,
      conditions: [
        { type: 'FenceEnforced', status: 'Unknown', reason: 'CouldNotCheck', message: 'The check did not run.' },
      ],
    }
  // The comparison form starts from main's commit as the checks read it.
  const part = data.units?.find((u) => u.metadata.name === 'orders-api')
  if (part) part.status.checks = { commit: '0a1b2c3d'.repeat(5), state: 'success' }
  const app = data.problems?.find((p) => p.metadata.name === 'webshop')
  if (!app) return
  app.status.draft = {
    framework: 'godot-web',
    state: 'Waiting',
    branch: 'thopus/template-godot-web',
    digest: `sha256:${'0a1b2c3d'.repeat(8)}`,
  }
  app.status.needsYou = [
    {
      kind: 'Template',
      name: 'godot-web',
      question: 'It needs godot-web, which nothing here has: may it be installed?',
      recommend: 'Read plan/template-review.txt, then: kubectl -n webshop patch problem webshop --type merge',
    },
  ]
}

const AREAS = ['decisions', 'problems', 'shipped', 'health', 'agents', 'cost', 'about', 'kubernetes', 'account']

describe('Kubernetes only in Advanced mode (#572)', () => {
  let api
  let ui
  let browser
  let base
  let objects
  let areas
  let patterns
  const errors = []

  /** The UI's address without demo mode, its actions on, on a factory with what the demo has not (#935). */
  let live
  const servers = []

  before(async () => {
    const other = await fixtureApi(NOW, notInTheDemo)
    const acting = createServer({
      distDir: dist,
      upstream: resolveUpstream({ K8S_API: await listen(other.api.server) }),
      log: () => {},
      actions: 'service-account',
    })
    live = await listen(acting)
    servers.push(acting, other.api.server)
    const fixture = await fixtureApi(NOW)
    api = fixture.api
    const { demoFactory, SETTINGS_SECTIONS } = await loadFixture()
    // Settings shows one section at a time (#933), each a link and no tab.
    areas = [...AREAS, ...SETTINGS_SECTIONS.map((s) => `settings&tab=${s.key}`)]
    const story = fixture.story
    const factory = demoFactory(NOW)
    patterns = advancedWords(reasonsOf(story, factory))
    // Every object of the demo with a kind and a name, once each.
    const seen = new Set()
    objects = []
    for (const data of [story, factory])
      for (const value of Object.values(data ?? {}))
        for (const o of Array.isArray(value) ? value : [value]) {
          if (!o?.kind || !o?.metadata?.name) continue
          const ns = o.metadata.namespace ?? story.namespace
          const key = `${o.kind}/${ns}/${o.metadata.name}`
          if (seen.has(key)) continue
          seen.add(key)
          objects.push(`ns=${ns}&kind=${o.kind}&name=${o.metadata.name}&full=1`)
        }
    ui = createServer({
      distDir: dist,
      upstream: resolveUpstream({ K8S_API: await listen(api.server) }),
      log: () => {},
    })
    base = await listen(ui)
    browser = await launchChromium()
  })

  after(async () => {
    await browser?.close()
    ui?.closeAllConnections()
    api?.server.closeAllConnections()
    for (const server of servers) {
      server.closeAllConnections()
      await new Promise((r) => server.close(r))
    }
    await new Promise((r) => ui.close(r))
    await new Promise((r) => api.server.close(r))
  })

  /** A page in demo mode with this browser's role and Advanced mode set before the first paint. */
  async function pageWith(role, advanced) {
    const context = await browser.newContext({ viewport: { width: 1440, height: 900 }, reducedMotion: 'reduce' })
    await context.addInitScript(
      ([r, a]) => {
        globalThis.localStorage.setItem('thopus.role', r)
        globalThis.localStorage.setItem('thopus.advanced', a)
      },
      [role, advanced ? 'on' : 'off'],
    )
    const page = await context.newPage()
    await page.clock.setFixedTime(NOW)
    page.on('pageerror', (err) => errors.push(err.message))
    return page
  }

  /** The text of the page at `query`, then of each of its tabs, with every fold open. */
  async function texts(page, query) {
    await page.goto(`${base}/?demo=1&${query}`)
    await page.locator('.status', { hasText: 'Demo data' }).waitFor({ timeout: 10000 })
    return textsHere(page)
  }

  /** The text of the page as it stands, then of each of its tabs, with every fold open. */
  async function textsHere(page) {
    await page.waitForTimeout(150)
    const read = async () => {
      await page.evaluate(() => globalThis.document.querySelectorAll('details').forEach((d) => (d.open = true)))
      return page.locator('body').innerText()
    }
    const all = [await read()]
    const tabs = page.locator('main [role="tab"]')
    for (let i = 0; i < (await tabs.count()); i++) {
      await tabs.nth(i).click()
      await page.waitForTimeout(100)
      all.push(await read())
    }
    return all.join('\n')
  }

  /** Walks `queries` in a role, Advanced off, and fails naming each page and what it said. */
  async function walk(role, queries) {
    const page = await pageWith(role, false)
    const failures = []
    for (const query of queries) {
      const hits = [...new Set(found(await texts(page, query), patterns))]
      if (hits.length) failures.push(`${role}, ?${query}:\n    ${hits.join('\n    ')}`)
    }
    await page.context().close()
    assert.deepEqual(failures, [], `Advanced mode is off, yet:\n  ${failures.join('\n  ')}`)
  }

  it('says no Kubernetes word on any area or object page, its tabs and folds open, with no role chosen', async () => {
    await walk('unset', [...areas.map((a) => `area=${a}`), ...objects])
  })

  for (const role of ['owner', 'approver', 'operator'])
    it(`says none in the ${role}'s role either, its homes and an app's and a part's pages`, async () => {
      await walk(role, [
        ...areas.map((a) => `area=${a}`),
        ...objects.filter((q) => /kind=(Problem|Unit|Crew|Task)&/.test(q)).slice(0, 8),
      ])
    })

  // Each with a sentence only that state shows, so a walk past it can't pass unseen.
  for (const [what, query, says] of [
    [
      'the agent comparison form',
      'project=webshop&ns=webshop&kind=Unit&name=orders-api',
      'See the agents, change one or add one',
    ],
    ['a crew one may change', 'project=webshop&ns=webshop&kind=Crew&name=orders-api', 'Pause crew'],
    [
      'a task whose handoffs no run names',
      'project=webshop&ns=webshop&kind=Task&name=orders-api-13',
      'thopus kept no record of which',
    ],
    [
      'a fence nobody could check',
      'area=decisions&tab=Project|webshop|webshop|FenceEnforced',
      'by whoever runs it; the guide',
    ],
    [
      'a template that waits',
      'area=decisions&tab=Problem|webshop|webshop|Template|godot-web',
      'Only a person signed in',
    ],
    [
      'a template that waits, on its app',
      'project=webshop&ns=webshop&kind=Problem&name=webshop',
      'Only a person signed in',
    ],
  ])
    it(`says none about ${what}, which the demo has not (#935)`, async () => {
      const page = await pageWith('unset', false)
      await page.goto(`${live}/?${query}`)
      await page.getByText(says).first().waitFor({ timeout: 10000 })
      const hits = [...new Set(found(await textsHere(page), patterns))]
      await page.context().close()
      assert.deepEqual(hits, [])
    })

  it('says none in any form of Settings (#940)', async () => {
    const page = await pageWith('unset', false)
    const failures = []
    for (const [tab, forms] of [
      ['git', ['Connect a Git host']],
      ['environments', ['Add an environment', 'Change prod', 'Replace the token of prod', 'Change the place of prod']],
      ['chat', ['Change my entry', 'How often news comes', 'Replace the token of']],
      ['alerts', ['Connect a tool', 'How to set it up', 'Make a new word', 'Disconnect']],
      ['agents', ['Add an agent', 'Change claude-reviewer']],
    ])
      for (const form of forms) {
        await page.goto(`${base}/?demo=1&area=settings&tab=${tab}`)
        await page.getByRole('button', { name: form }).first().click()
        const kinds = page.locator('.settings-body form select').first()
        const options = form.startsWith('Connect') || form.startsWith('Add') ? await kinds.locator('option').count() : 1
        for (let i = 0; i < options; i++) {
          if (options > 1) await kinds.selectOption({ index: i })
          const hits = found(await page.locator('.settings-body').innerText(), patterns)
          if (hits.length) failures.push(`${tab}, ${form}, ${i}: ${hits.join('; ')}`)
        }
      }
    // One's own outside agent, whose forms come after it is registered (#942).
    await page.goto(`${base}/?demo=1&area=account&tab=agents`)
    const look = async (what) => {
      const hits = found(await page.locator('.settings-body').innerText(), patterns)
      if (hits.length) failures.push(`account, ${what}: ${hits.join('; ')}`)
    }
    const press = (name) => page.getByRole('button', { name }).last().click()
    await press('Register an agent of yours')
    await look('register')
    await page.getByLabel('Its name here').fill('my-laptop')
    await page.getByLabel('Its account on the Git host').fill('jane-agent')
    await press('Register')
    await press('Give it work')
    await look('work')
    await page.getByLabel('Issues with the label').fill('jane')
    await press('Give it the work')
    for (const form of ['Set up its folder', 'Change', 'Stop its work']) {
      await press(form)
      await page.locator('.settings-body form').waitFor()
      await look(form)
      await page.getByRole('button', { name: 'Cancel' }).click()
    }
    await page.context().close()
    assert.deepEqual(failures, [])
  })

  it('opens a kind only Advanced shows as a page that says so, and offers to turn it on', async () => {
    const page = await pageWith('operator', false)
    await page.goto(`${base}/?demo=1&${objects.find((q) => q.includes('kind=Standard&'))}`)
    await page.getByRole('button', { name: 'Turn on Advanced mode' }).click()
    // The Standard's own page, its kind and namespace in the eyebrow.
    await page.locator('.object-kind', { hasText: /^Standard · / }).waitFor({ timeout: 5000 })
    await page.context().close()
  })

  it('shows the kinds, conditions and kubectl lines again with Advanced on', async () => {
    const page = await pageWith('operator', true)
    const unit = await texts(
      page,
      objects.find((q) => q.includes('kind=Unit&name=orders-api&')),
    )
    for (const word of ['Unit orders-api', 'Conditions', 'kubectl', 'spec.deploy', 'WaitingForApproval', 'Standard'])
      assert.ok(unit.includes(word), `With Advanced on, the Unit's page says ${word}`)
    // A long command scrolls in its own line and never widens the page (#935).
    await page.goto(`${base}/?demo=1&${objects.find((q) => q.includes('kind=Unit&name=storefront&'))}`)
    const line = page.locator('.object-next .own-risk .command-line').first()
    await line.waitFor({ timeout: 10000 })
    const [right, edge] = await line.evaluate((e) => [
      e.getBoundingClientRect().right,
      e.closest('.object-main').getBoundingClientRect().right,
    ])
    assert.ok(right <= edge, `the command ends at ${right}, past the page's ${edge}`)
    const crew = await texts(
      page,
      objects.find((q) => q.includes('kind=Crew&name=orders-api&')),
    )
    assert.ok(crew.includes('Secret'), "With Advanced on, the Crew's page names its token's Secret")
    await page.context().close()
  })

  it('throws no error on the way', () => {
    assert.deepEqual(errors, [])
  })
})
