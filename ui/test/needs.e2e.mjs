// End-to-end check of the shell's Needs you area against a fake Kubernetes
// API: one item of each kind across two projects, each saying why and where it
// is done, and the shell opening on Needs you only while something waits.
//
// Needs a build and Chromium:  npm run test:e2e
// THOPUS_UI_SHOTS=DIR also saves a picture of the list in DIR (docs/screenshots).

import assert from 'node:assert/strict'
import path from 'node:path'
import { after, before, describe, it } from 'node:test'
import { fileURLToPath } from 'node:url'
import { launchChromium } from '../scripts/browser.mjs'
import { createServer, resolveUpstream } from '../server.mjs'
import { fakeApi, listen } from './fakeApi.mjs'
import { RESOURCES } from '../src/k8s/types.ts'

const dist = path.join(path.dirname(fileURLToPath(import.meta.url)), '..', 'dist')
const NOW = Date.parse('2026-06-01T12:00:00Z')
const at = (minutesAgo) => new Date(NOW - minutesAgo * 60_000).toISOString()
const cond = (type, status, reason, message, minutesAgo = 30) => ({
  type,
  status,
  reason,
  message,
  lastTransitionTime: at(minutesAgo),
})
const GIT = 'https://git.example/factory'

const project = (ns, displayName) => ({ metadata: { name: ns, namespace: ns }, spec: { displayName } })
const unit = (ns, name, status) => ({
  metadata: { name, namespace: ns },
  spec: {
    problemRef: { name: 'store' },
    type: 'service',
    gitProviderRef: { name: 'gitea' },
    frameworkRef: { name: 'go' },
  },
  status: { repositoryURL: `${GIT}/${name}`, ...status },
})

/** One object per kind of item, in two projects, and a healthy one of each that gives none. */
function seed(api) {
  const add = (plural, obj) => api.add(plural, obj)
  add(RESOURCES.projects, project('shop', 'The shop'))
  add(RESOURCES.projects, project('zoo', 'The zoo'))

  add(RESOURCES.problems, {
    metadata: { name: 'checkout', namespace: 'shop' },
    spec: { idea: 'A checkout' },
    status: { conditions: [cond('NeedsInput', 'True', 'PlannerNeedsInput', 'Which payment provider should it use?')] },
  })
  add(RESOURCES.problems, {
    metadata: { name: 'loyalty', namespace: 'zoo' },
    spec: { idea: 'Loyalty points' },
    status: { conditions: [cond('NeedsYou', 'True', 'Question', 'Retry tickets#4? It failed twice.', 50)] },
  })
  add(RESOURCES.problems, {
    metadata: { name: 'healthy', namespace: 'shop' },
    spec: { idea: 'Fine' },
    status: { conditions: [cond('Planned', 'True', 'Applied', 'Round 1 applied')] },
  })

  add(
    RESOURCES.units,
    unit('shop', 'storefront', {
      phase: 'Failed',
      conditions: [
        cond('Scaffolded', 'False', 'ForeignCommits', 'The repository has commits the factory did not make'),
      ],
    }),
  )
  add(
    RESOURCES.units,
    unit('shop', 'orders', {
      phase: 'Ready',
      standard: {
        name: 'go-standard',
        ref: 'v1.0.0',
        update: { ref: 'v1.1.0', pullRequest: 3, pullRequestURL: `${GIT}/orders/pulls/3` },
      },
      conditions: [
        cond('Scaffolded', 'True', 'Created', ''),
        cond('StandardUpdated', 'False', 'ChecksFailed', 'CI failed on the Standard update to v1.1.0'),
      ],
    }),
  )
  add(RESOURCES.units, unit('zoo', 'tickets', { phase: 'Ready', conditions: [] }))

  const task = (ns, name, issue, status) => ({
    metadata: { name, namespace: ns, creationTimestamp: at(120) },
    spec: { unitRef: { name: 'orders' }, agentRef: { name: 'claude' }, issue },
    status,
  })
  add(
    RESOURCES.tasks,
    task('shop', 'orders-12', 12, {
      phase: 'Blocked',
      standardChange: { issue: 20, issueURL: `${GIT}/orders/issues/20`, paths: ['.golangci.yml'], count: 1 },
      conditions: [cond('Progressing', 'False', 'WaitingForStandardChange', 'Waits for #20 to change .golangci.yml')],
    }),
  )
  add(
    RESOURCES.tasks,
    task('zoo', 'tickets-4', 4, {
      phase: 'Failed',
      completedAt: at(40),
      issueURL: `${GIT}/tickets/issues/4`,
      pullRequest: 6,
      pullRequestURL: `${GIT}/tickets/pulls/6`,
      conditions: [cond('Succeeded', 'False', 'ReviewRejected', 'The reviewer rejected it 3 times', 40)],
    }),
  )
  add(RESOURCES.tasks, task('shop', 'orders-13', 13, { phase: 'Merged' }))

  const crew = (ns, name, status) => ({
    metadata: { name, namespace: ns },
    spec: { unitRef: { name }, implementer: { name: 'claude' }, reviewer: { name: 'claude' } },
    status,
  })
  add(
    RESOURCES.crews,
    crew('zoo', 'tickets', {
      phase: 'Idle',
      conditions: [
        cond('Ready', 'True', 'Ready', ''),
        cond(
          'Released',
          'False',
          'NoMergedIssue',
          'v0.2.0 is done but none of its issues was merged by a Task; a person tags it',
          20,
        ),
      ],
    }),
  )
  add(
    RESOURCES.crews,
    crew('shop', 'orders', {
      phase: 'Idle',
      lastRelease: {
        tag: 'v1.4.0',
        commit: '0123456789abcdef',
        time: at(90),
        run: 'Failed',
        runURL: `${GIT}/orders/actions/runs/8`,
      },
      conditions: [cond('Ready', 'True', 'Ready', ''), cond('Released', 'True', 'Released', 'Released v1.4.0')],
    }),
  )
}

/** The UI in front of a fake API, and the API, on free ports. */
async function serve(fill) {
  const api = fakeApi('shop')
  fill(api)
  const ui = createServer({
    distDir: dist,
    upstream: resolveUpstream({ K8S_API: await listen(api.server) }),
    log: () => {},
  })
  const base = await listen(ui)
  const close = async () => {
    ui.closeAllConnections()
    api.server.closeAllConnections()
    await new Promise((r) => ui.close(r))
    await new Promise((r) => api.server.close(r))
  }
  return { base, close }
}

describe('Needs you', () => {
  let flagged
  let quiet
  let browser
  let page
  const errors = []

  before(async () => {
    flagged = await serve(seed)
    quiet = await serve((api) => api.add(RESOURCES.projects, project('shop', 'The shop')))
    browser = await launchChromium()
    const context = await browser.newContext({ viewport: { width: 1440, height: 1100 }, reducedMotion: 'reduce' })
    await context.grantPermissions(['clipboard-read', 'clipboard-write'])
    page = await context.newPage()
    await page.clock.setFixedTime(NOW)
    page.on('pageerror', (err) => errors.push(err.message))
  })

  after(async () => {
    await browser?.close()
    await flagged?.close()
    await quiet?.close()
  })

  const item = (kind, name) => page.locator(`[role="option"][data-need="${kind} ${name}"]`)
  /** Selects an item in the queue and returns the review pane, which shows it. */
  const select = async (kind, name) => {
    await item(kind, name).click()
    const pane = page.getByRole('region', { name: `Review ${kind} ${name}`, exact: true })
    await pane.waitFor({ timeout: 5000 })
    return pane
  }

  it('opens on Needs you and lists one item of each kind, by project', async () => {
    await page.goto(`${flagged.base}/`)
    await page.locator('.need').first().waitFor({ timeout: 10000 })
    assert.equal(new URL(page.url()).searchParams.get('area'), 'needs')
    // Each project's title, namespace and count of items, on the button that folds its group.
    const projects = await page.locator('.needs-project-title').allTextContents()
    assert.deepEqual(projects, ['The shopshop5', 'The zoozoo3'])

    const want = [
      ['Problem', 'checkout', 'PlannerNeedsInput', 'Which payment provider should it use?'],
      ['Problem', 'loyalty', 'Question', 'Retry tickets#4? It failed twice.'],
      ['Unit', 'storefront', 'ForeignCommits', 'The repository has commits the factory did not make'],
      ['Unit', 'orders', 'ChecksFailed', 'CI failed on the Standard update to v1.1.0'],
      ['Task', 'orders-12', 'WaitingForStandardChange', 'Waits for #20 to change .golangci.yml'],
      ['Task', 'tickets-4', 'ReviewRejected', 'The reviewer rejected it 3 times'],
      [
        'Crew',
        'tickets',
        'NoMergedIssue',
        'v0.2.0 is done but none of its issues was merged by a Task; a person tags it',
      ],
      ['Crew', 'orders', 'ReleaseRunFailed', 'status.lastRelease.run is Failed for v1.4.0'],
    ]
    assert.equal(await page.locator('.need').count(), want.length)
    for (const [kind, name, reason, message] of want) {
      // The row says the reason; the pane says it with the message, and where it is done.
      assert.equal(await item(kind, name).locator('.need-reason').textContent(), reason, `${kind} ${name}'s reason`)
      assert.equal(await item(kind, name).getByRole('link').count(), 0, `${kind} ${name}'s row has no links`)
      const pane = await select(kind, name)
      assert.equal(await pane.locator('.need-why .need-reason').textContent(), reason)
      assert.match(
        await pane.locator('.need-why').first().textContent(),
        new RegExp(message.replace(/[.*+?^${}()|[\]\\#]/g, '\\$&')),
      )
      assert.ok((await pane.getByRole('link').count()) > 0, `${kind} ${name} links somewhere`)
    }
    for (const name of ['healthy', 'tickets', 'orders-13']) {
      assert.equal(await page.locator(`[role="option"][data-need$=" ${name}"]`).count(), name === 'tickets' ? 1 : 0)
    }
    if (process.env.THOPUS_UI_SHOTS) {
      await page.waitForTimeout(300)
      await page.screenshot({ path: path.join(process.env.THOPUS_UI_SHOTS, 'ui-needs-you.png'), fullPage: true })
    }
  })

  it('links out to where an item is done', async () => {
    const href = async (kind, name, label) =>
      (await select(kind, name)).getByRole('link', { name: label }).getAttribute('href')
    assert.equal(await href('Unit', 'orders', /update pull request/), `${GIT}/orders/pulls/3`)
    assert.equal(await href('Task', 'orders-12', /Standard change/), `${GIT}/orders/issues/20`)
    assert.equal(await href('Task', 'tickets-4', /pull request/), `${GIT}/tickets/pulls/6`)
    assert.equal(await href('Crew', 'tickets', /milestones/), `${GIT}/tickets/milestones`)
    assert.equal(await href('Crew', 'orders', /failed run/), `${GIT}/orders/actions/runs/8`)
  })

  it('shows a copyable kubectl line where no page can do it', async () => {
    const li = await select('Unit', 'storefront')
    const line = 'kubectl -n shop annotate unit storefront factory.thopus.io/retry=$(date +%s) --overwrite'
    assert.equal(await li.locator('.need-command code').textContent(), line)
    await li.getByRole('button', { name: 'Copy' }).click()
    await li.getByRole('button', { name: 'Copied' }).waitFor({ timeout: 5000 })
    assert.equal(await page.evaluate(() => globalThis.navigator.clipboard.readText()), line)
    assert.equal(
      await (await select('Crew', 'orders')).locator('.need-command code').textContent(),
      'kubectl -n shop annotate crew orders factory.thopus.io/rerun-release=$(date +%s) --overwrite',
    )
  })

  it('opens the place in the UI where an item is seen', async () => {
    await (await select('Task', 'tickets-4')).getByRole('link', { name: 'Open the Task' }).click()
    const task = page.getByRole('region', { name: 'Task tickets-4', exact: true })
    await task.waitFor({ timeout: 10000 })
    const params = new URL(page.url()).searchParams
    assert.deepEqual([params.get('ns'), params.get('kind'), params.get('name')], ['zoo', 'Task', 'tickets-4'])
    assert.equal(await task.locator('[aria-current="step"]').textContent(), 'Failed')
    await page.goBack()
    await (await select('Crew', 'orders')).getByRole('link', { name: 'Open the Crew' }).click()
    const crew = page.getByRole('region', { name: 'Crew orders', exact: true })
    await crew.waitFor({ timeout: 10000 })
    // The page gives the same next step: re-run the failed release run.
    assert.match(
      await crew.locator('.command-line code').textContent(),
      /^kubectl -n shop annotate crews\.factory\.thopus\.io orders factory\.thopus\.io\/rerun-release=/,
    )
    await page.goBack()
    await (await select('Problem', 'checkout')).getByRole('link', { name: 'Open the Problem' }).click()
    await page.getByRole('heading', { name: 'checkout' }).first().waitFor({ timeout: 10000 })
    const problem = new URL(page.url()).searchParams
    assert.deepEqual([problem.get('ns'), problem.get('kind'), problem.get('name')], ['shop', 'Problem', 'checkout'])
  })

  it('moves the selection with the keys, says it to a screen reader, and opens the page on Enter', async () => {
    await page.goto(`${flagged.base}/`)
    await page.locator('.need').first().waitFor({ timeout: 10000 })
    // Waits until the row named is the one selected: a key's move is drawn after the key.
    const isSelected = (need) =>
      page.locator(`[role="option"][aria-selected="true"][data-need="${need}"]`).waitFor({ timeout: 5000 })
    const said = () => page.locator('.needs [role="status"][aria-live="polite"]').textContent()
    // Every list read: the items come in as their lists do.
    await page.waitForFunction(() => globalThis.document.querySelectorAll('[role="option"]').length === 8)
    const order = await page.getByRole('option').evaluateAll((os) => os.map((o) => o.getAttribute('data-need')))
    await isSelected(order[0])
    assert.match(await said(), new RegExp(`^Selected ${order[0]}: `))
    await page.locator(`[role="option"][data-need="${order[0]}"]`).focus()
    await page.keyboard.press('ArrowDown')
    await isSelected(order[1])
    await page.keyboard.press('j')
    await isSelected(order[2])
    await page.keyboard.press('k')
    await isSelected(order[1])
    // Focus follows, so the next key moves on from here.
    assert.equal(await page.evaluate(() => globalThis.document.activeElement?.getAttribute('data-need')), order[1])
    assert.match(await said(), new RegExp(`^Selected ${order[1]}: `))
    await page.getByRole('region', { name: `Review ${order[1]}`, exact: true }).waitFor({ timeout: 5000 })
    await page.keyboard.press('Enter')
    await page.getByRole('region', { name: order[1], exact: true }).waitFor({ timeout: 10000 })
    const params = new URL(page.url()).searchParams
    assert.equal(`${params.get('kind')} ${params.get('name')}`, order[1])
  })

  it('opens the object page from a row on a phone, where the pane has no room', async () => {
    const phone = await browser.newContext({ viewport: { width: 390, height: 844 }, reducedMotion: 'reduce' })
    const small = await phone.newPage()
    await small.clock.setFixedTime(NOW)
    small.on('pageerror', (err) => errors.push(err.message))
    try {
      await small.goto(`${flagged.base}/?area=needs`)
      await small.locator('.need').first().waitFor({ timeout: 10000 })
      assert.equal(await small.locator('.needs-pane').isVisible(), false)
      await small.locator('[role="option"][data-need="Task tickets-4"]').click()
      await small.getByRole('region', { name: 'Task tickets-4', exact: true }).waitFor({ timeout: 10000 })
      const params = new URL(small.url()).searchParams
      assert.deepEqual([params.get('ns'), params.get('kind'), params.get('name')], ['zoo', 'Task', 'tickets-4'])
    } finally {
      await phone.close()
    }
  })

  it("opens on the project's Overview when nothing waits on a person, and Needs you says all clear (#495)", async () => {
    await page.goto(`${quiet.base}/`)
    await page.getByRole('heading', { name: 'How The shop is doing' }).waitFor({ timeout: 10000 })
    assert.equal(new URL(page.url()).searchParams.get('area'), 'overview')
    await page.getByText('Nothing in this project waits on you.').waitFor({ timeout: 10000 })
    await page.goto(`${quiet.base}/?area=needs`)
    await page.getByRole('heading', { name: 'Nothing waits on you' }).waitFor({ timeout: 10000 })
    assert.equal(
      await page
        .locator('.needs-clear-text')
        .textContent()
        .then((t) => t.startsWith('Nothing runs right now.')),
      true,
    )
    assert.equal(await page.getByRole('option').count(), 0)
    if (process.env.THOPUS_UI_SHOTS) {
      await page.screenshot({ path: path.join(process.env.THOPUS_UI_SHOTS, 'ui-needs-you-all-clear.png') })
      await page.emulateMedia({ colorScheme: 'dark' })
      await page.screenshot({ path: path.join(process.env.THOPUS_UI_SHOTS, 'ui-needs-you-all-clear-dark.png') })
      await page.emulateMedia({ colorScheme: 'light' })
    }
    await page.getByRole('link', { name: 'Open Work' }).click()
    // Work's address opens the work in progress in Agents & models (#571).
    await page.waitForURL(/area=agents&tab=work/, { timeout: 10000 })
    // New problem opens the form in the project's Problems area.
    await page.goto(`${quiet.base}/?area=needs`)
    await page.getByRole('button', { name: 'New problem' }).click()
    await page.getByRole('dialog', { name: 'Describe an app' }).waitFor({ timeout: 10000 })
    assert.equal(new URL(page.url()).searchParams.get('area'), 'problems')
  })

  it('raises no page error', () => {
    assert.deepEqual(errors, [])
  })
})
