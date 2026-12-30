// The Unit page's actions in the browser (design.md, UI actions): the
// scaffold retry behind its dialog, a Task from a goal, a Benchmark of the
// namespace's Agents (#559), when CI runs the full check, a write the API
// server refuses, a Benchmark the UI server refuses without a budget, and in OIDC mode with nobody signed in, a page that says to
// sign in. A fake Kubernetes API, server.mjs with actions on in front of it,
// and the built UI in Chromium.
//
// Needs a build and Chromium:  npm run test:e2e
// THOPUS_UI_SHOTS=DIR also saves the dialog, the refusal and the signed-out page in
// DIR.

import assert from 'node:assert/strict'
import path from 'node:path'
import { after, before, describe, it } from 'node:test'
import { fileURLToPath } from 'node:url'
import { launchChromium } from '../scripts/browser.mjs'
import { createServer, resolveUpstream } from '../server.mjs'
import { fakeApi, listen } from './fakeApi.mjs'

const NS = 'webshop'
const dist = path.join(path.dirname(fileURLToPath(import.meta.url)), '..', 'dist')
const REPO = 'http://gitea.example/webshop/orders-api'
const MAIN = '0123456789abcdef0123456789abcdef01234567'

function seed(api) {
  api.add('projects', { metadata: { name: NS }, spec: { displayName: 'Webshop' } })
  api.add('problems', { metadata: { name: 'webshop' }, spec: { displayName: 'Webshop' } })
  api.add('units', {
    metadata: { name: 'orders-api' },
    spec: {
      problemRef: { name: 'webshop' },
      displayName: 'Orders API',
      type: 'service',
      gitProviderRef: { name: 'gitea' },
      frameworkRef: { name: 'python-fastapi' },
      standardRef: { name: 'python-standard' },
      checks: 'EveryChange',
    },
    status: {
      phase: 'Failed',
      repositoryURL: REPO,
      standard: { name: 'python-standard', ref: 'v1.0.0', checks: 'EveryChange' },
      checks: { commit: MAIN, state: 'success' },
      conditions: [
        { type: 'RepositoryCreated', status: 'True', reason: 'Created' },
        {
          type: 'Scaffolded',
          status: 'False',
          reason: 'ForeignCommits',
          message: 'the repository has commits the factory did not make',
        },
      ],
    },
  })
  for (const [name, harness] of [
    ['claude', 'claude-code'],
    ['claude-lean', 'claude-code'],
    ['codex', 'codex'],
  ]) {
    api.add('agents', { metadata: { name }, spec: { harness } })
  }
  api.add('crews', {
    metadata: { name: 'orders-api' },
    spec: { unitRef: { name: 'orders-api' }, implementer: { name: 'claude' }, reviewer: { name: 'codex' } },
  })
}

/** The fake API, and server.mjs in front of it with UI actions in `actions` mode. */
async function start(actions) {
  const api = fakeApi(NS)
  seed(api)
  const ui = createServer({
    distDir: dist,
    upstream: resolveUpstream({ K8S_API: await listen(api.server) }),
    actions,
    log: () => {},
  })
  return { api, ui, base: await listen(ui) }
}

async function stop({ api, ui }) {
  ui.closeAllConnections()
  api.server.closeAllConnections()
  await new Promise((r) => ui.close(r))
  await new Promise((r) => api.server.close(r))
}

/** A picture of the viewport around the actions panel, in THOPUS_UI_SHOTS. */
async function shot(page, name) {
  if (!process.env.THOPUS_UI_SHOTS) return
  await page.getByRole('region', { name: 'Act on it' }).scrollIntoViewIfNeeded()
  await page.waitForTimeout(200)
  await page.screenshot({ path: path.join(process.env.THOPUS_UI_SHOTS, name) })
}

describe('the Unit page’s actions', () => {
  let browser
  before(async () => {
    browser = await launchChromium()
  })
  after(async () => {
    await browser?.close()
  })

  describe('over port-forward, as the UI’s service account', () => {
    let env
    let page
    const panel = () => page.getByRole('region', { name: 'Act on it' })
    // The retry is what to do now, in the box that says so (#935).
    const next = () => page.locator('.object-next')
    const dialog = () => page.getByRole('dialog', { name: 'Retry the scaffold of orders-api?' })

    before(async () => {
      env = await start('service-account')
      page = await browser.newPage({ viewport: { width: 1280, height: 900 }, reducedMotion: 'reduce' })
      await page.goto(`${env.base}/?project=${NS}&ns=${NS}&kind=Unit&name=orders-api`)
      await panel().waitFor({ timeout: 10000 })
    })
    after(async () => {
      await page?.close()
      if (env) await stop(env)
    })

    it('asks to empty the repository first, and cancelling writes nothing', async () => {
      await next().getByRole('button', { name: 'Retry the scaffold…' }).click()
      await dialog().waitFor({ timeout: 5000 })
      await dialog().getByText('Empty the repository first').waitFor({ timeout: 5000 })
      assert.equal(await dialog().getByRole('link', { name: 'Open the repository' }).getAttribute('href'), REPO)
      await shot(page, 'ui-unit-retry-dialog.png')
      await dialog().getByRole('button', { name: 'Cancel' }).click()
      await dialog().waitFor({ state: 'hidden', timeout: 5000 })
      assert.deepEqual(env.api.writes, [])
    })

    it('sets the retry annotation once confirmed', async () => {
      await next().getByRole('button', { name: 'Retry the scaffold…' }).click()
      await dialog().getByRole('button', { name: 'It is empty: retry' }).click()
      await next().getByText('Asked the factory to retry').waitFor({ timeout: 5000 })
      await dialog().waitFor({ state: 'hidden', timeout: 5000 })
      assert.equal(env.api.writes.length, 1)
      const [w] = env.api.writes
      assert.equal(w.method, 'PATCH')
      assert.equal(w.path, `/apis/factory.thopus.io/v1beta1/namespaces/${NS}/units/orders-api`)
      assert.deepEqual(Object.keys(w.body.metadata.annotations), ['factory.thopus.io/retry'])
      assert.ok(!Number.isNaN(Date.parse(w.body.metadata.annotations['factory.thopus.io/retry'])))
    })

    it('sets when CI runs the full check, sending only spec.checks', async () => {
      env.api.writes.length = 0
      // The checks are on the page's Status tab (docs/plans/done/ui-shell.md, step 2).
      await page.getByRole('tab', { name: 'Status' }).click()
      const checks = page.getByRole('region', { name: 'When CI runs the full check' })
      await checks.getByLabel('Run the full check').selectOption('BeforeRelease')
      await checks.getByRole('button', { name: 'Save' }).click()
      await checks.getByRole('status').getByText('Saved').waitFor({ timeout: 5000 })
      assert.equal(env.api.writes.length, 1)
      const [w] = env.api.writes
      assert.equal(w.method, 'PATCH')
      assert.equal(w.path, `/apis/factory.thopus.io/v1beta1/namespaces/${NS}/units/orders-api`)
      assert.deepEqual(w.body, [{ op: 'add', path: '/spec/checks', value: 'BeforeRelease' }])
      await checks.getByText('The repository still runs the full check on every change').waitFor({ timeout: 5000 })
      await page.getByRole('tab', { name: 'Overview' }).click()
    })

    it('starts a Task from a goal with the Crew’s Agents, and links to it', async () => {
      env.api.writes.length = 0
      await panel().getByLabel('Start a task').fill('Add pagination to GET /orders')
      await panel().getByRole('button', { name: 'Start the task' }).click()
      const link = panel().getByRole('status').getByRole('link')
      await link.waitFor({ timeout: 5000 })
      const name = await link.textContent()
      assert.match(name, /^orders-api-/)
      const href = new URL(await link.getAttribute('href'), env.base).searchParams
      assert.deepEqual([href.get('ns'), href.get('kind'), href.get('name')], [NS, 'Task', name])
      assert.equal(env.api.writes.length, 1)
      assert.deepEqual(env.api.writes[0].body.spec, {
        kind: 'Implement',
        unitRef: { name: 'orders-api' },
        agentRef: { name: 'claude' },
        reviewerRef: { name: 'codex' },
        goal: 'Add pagination to GET /orders',
      })
      assert.equal(await panel().getByLabel('Start a task').inputValue(), '')
      await link.click()
      // The new Task's page opens.
      await page.getByRole('region', { name: `Task ${name}`, exact: true }).waitFor({ timeout: 10000 })
    })

    it('shows the API server’s message when it refuses an empty goal', async () => {
      await page.goto(`${env.base}/?project=${NS}&ns=${NS}&kind=Unit&name=orders-api`)
      await panel().waitFor({ timeout: 10000 })
      env.api.writes.length = 0
      await panel().getByRole('button', { name: 'Start the task' }).click()
      const alert = panel().getByRole('alert')
      await alert.getByText('spec.goal in body should be at least 1 chars long').waitFor({ timeout: 5000 })
      // The UI sent it: the CRD refused it, not the page.
      assert.equal(env.api.writes.length, 1)
      assert.equal(env.api.writes[0].body.spec.goal, '')
      await shot(page, 'ui-unit-task-refused.png')
    })
  })

  describe('a Benchmark from the Unit page (#559)', () => {
    let env
    let page
    const form = () => page.locator('form.benchmark-form')
    const variant = (n) => form().getByRole('group', { name: `Variant ${n}` })

    before(async () => {
      env = await start('service-account')
      page = await browser.newPage({ viewport: { width: 1280, height: 900 }, reducedMotion: 'reduce' })
      await page.goto(`${env.base}/?project=${NS}&ns=${NS}&kind=Unit&name=orders-api`)
      await form().waitFor({ timeout: 10000 })
    })
    after(async () => {
      await page?.close()
      if (env) await stop(env)
    })

    it('refuses it without a budget at the UI server, and the page says what it takes', async () => {
      env.api.writes.length = 0
      await variant('variant-1').getByLabel('Implements').selectOption('claude')
      await variant('claude').waitFor({ timeout: 5000 })
      await variant('variant-2').getByLabel('Implements').selectOption('claude-lean')
      await form().getByLabel('Goal 1').fill('Add pagination to GET /orders')
      await form().getByLabel('Budget, US dollars').fill('')
      await form().getByRole('button', { name: 'Start the agent comparison' }).click()
      await form().getByRole('alert').getByText('budgetUSD, which it needs').waitFor({ timeout: 5000 })
      assert.deepEqual(env.api.writes, [])
    })

    it('starts it from main’s head with the Agents picked, and links to it', async () => {
      env.api.writes.length = 0
      await variant('claude-lean').getByLabel('Reviews').selectOption('codex')
      await form().getByRole('button', { name: 'Add a goal' }).click()
      await form().getByLabel('Goal 2').fill('#12')
      await form().getByLabel('Budget, US dollars').fill('20')
      await form().getByRole('button', { name: 'Start the agent comparison' }).click()
      const link = form().getByRole('status').getByRole('link')
      await link.waitFor({ timeout: 5000 })
      const name = await link.textContent()
      assert.match(name, /^orders-api-/)
      const href = new URL(await link.getAttribute('href'), env.base).searchParams
      assert.deepEqual([href.get('ns'), href.get('kind'), href.get('name')], [NS, 'Benchmark', name])
      assert.equal(env.api.writes.length, 1)
      const [w] = env.api.writes
      assert.equal(w.method, 'POST')
      assert.equal(w.path, `/apis/factory.thopus.io/v1beta1/namespaces/${NS}/benchmarks`)
      assert.deepEqual(w.body.spec, {
        unitRef: { name: 'orders-api' },
        base: MAIN,
        goals: [{ goal: 'Add pagination to GET /orders' }, { issue: 12 }],
        variants: [
          { name: 'claude', implementerRef: { name: 'claude' } },
          { name: 'claude-lean', implementerRef: { name: 'claude-lean' }, reviewerRef: { name: 'codex' } },
        ],
        repetitions: 3,
        parallel: 1,
        budgetUSD: 20,
      })
      // The form starts over for the next one.
      assert.equal(await form().getByLabel('Goal 1').inputValue(), '')
      await shot(page, 'ui-unit-benchmark-started.png')
    })
  })

  describe('behind an Ingress, with OIDC and nobody signed in', () => {
    let env
    let page

    before(async () => {
      env = await start('oidc')
      page = await browser.newPage({ viewport: { width: 1280, height: 900 }, reducedMotion: 'reduce' })
    })
    after(async () => {
      await page?.close()
      if (env) await stop(env)
    })

    it('says to sign in instead of offering the buttons', async () => {
      await page.goto(`${env.base}/?project=${NS}&ns=${NS}&kind=Unit&name=orders-api`)
      const panel = page.getByRole('region', { name: 'Act on it' })
      const next = page.locator('.object-next')
      for (const [box, says] of [
        [panel, 'to start a task or an agent comparison on it.'],
        [next, 'to retry its scaffold.'],
      ]) {
        await box.getByText(says).waitFor({ timeout: 10000 })
        const signIn = new URL(await box.getByRole('link', { name: 'Sign in' }).getAttribute('href'), env.base)
        assert.equal(signIn.pathname, '/ui/login')
        assert.match(signIn.searchParams.get('return'), /kind=Unit&name=orders-api/)
        assert.equal(await box.getByRole('button').count(), 0)
      }
      await shot(page, 'ui-unit-signed-out.png')
      assert.deepEqual(env.api.writes, [])
    })
  })
})
