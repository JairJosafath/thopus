// End-to-end check of the approver's Decisions (#569) against a fake
// Kubernetes API serving the demo fixture with one decision of every kind:
// the queue grouped by app and filtered by kind of decision; each kind opening
// in the pane with its evidence and one primary action named for what it does;
// a production deploy that looks different; no kubectl line until Advanced
// mode; the keys; Needs you's old address; the pane as a page on a phone; and
// the all-clear state when nothing waits.
//
// Needs a build and Chromium:  npm run test:e2e
// THOPUS_UI_SHOTS=DIR also saves pictures of the queue and a pane in DIR.

import assert from 'node:assert/strict'
import path from 'node:path'
import { after, before, describe, it } from 'node:test'
import { fileURLToPath } from 'node:url'
import { launchChromium } from '../scripts/browser.mjs'
import { createServer, resolveUpstream } from '../server.mjs'
import { fakeApi, listen } from './fakeApi.mjs'
import { fixtureApi } from './fixture.mjs'
import { RESOURCES } from '../src/k8s/types.ts'

const dist = path.join(path.dirname(fileURLToPath(import.meta.url)), '..', 'dist')
const NOW = Date.parse('2026-06-01T12:00:00Z')

/** One decision of every kind the demo lacks: a held change, a preference, a reshape and another question. */
function allKinds(data) {
  const held = data.tasks?.find((t) => t.metadata.name === 'orders-api-23')
  if (held) {
    held.status.phase = 'AwaitingApproval'
    held.status.approval = { require: 'Person', rule: 0, reason: 'it touches payments' }
  }
  const shop = data.problems?.find((p) => p.metadata.name === 'webshop')
  if (shop) {
    shop.status.preferenceProposals = [
      { name: 'small-prs', sentence: 'Keep pull requests under 300 lines.', evidence: 'You split two big ones.' },
    ]
    shop.status.needsYou = [
      ...(shop.status.needsYou ?? []),
      {
        kind: 'Reshape',
        name: 'orders-api',
        question: 'Split the payments out of orders-api?',
        why: 'Payments change on their own schedule.',
      },
      { kind: 'Crew', name: 'nobody', question: 'Keep the night crew?', why: 'It has had no work for a week.' },
    ]
  }
}

/** Each kind of decision: its filter's name, its primary action, and its secondary or none. */
const KINDS = [
  ['question', 'Questions', 'Answer', undefined],
  ['planReview', 'Plans', 'Read the plan', undefined],
  ['specReview', 'Specs', 'Approve spec', 'Ask for changes'],
  ['heldChange', 'Held changes', 'Approve change', 'Ask for changes'],
  ['deploy', 'Deploys', 'Release to production', 'Not yet'],
  ['suggestion', 'Suggestions', 'Take', 'Skip'],
  ['failedIssue', 'Failed issues', 'Retry', 'Close'],
  ['preference', 'Preferences', 'Yes', 'Not yet'],
  ['reshape', 'Reshapes', 'Yes', 'Not yet'],
  ['request', 'Requests', 'Accept', 'Decline'],
  ['problemItem', 'Other questions', 'Raise the budget', undefined],
  ['trouble', 'To fix', undefined, undefined],
]

/** No kind name, condition reason or kubectl line in what the UI says outside Advanced (D1). */
const KUBERNETES = /\b(kubectl|Problem|Unit|Task|Crew|DeployTarget|NeedsYou|NeedsInput|WaitingForApproval)\b/

async function serve(api) {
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

describe('Decisions (#569)', () => {
  let flagged
  let quiet
  let browser
  let context
  let page
  const errors = []

  before(async () => {
    flagged = await serve((await fixtureApi(NOW, allKinds)).api)
    const empty = fakeApi('shop')
    empty.add(RESOURCES.projects, { metadata: { name: 'shop', namespace: 'shop' }, spec: { displayName: 'The shop' } })
    quiet = await serve(empty)
    browser = await launchChromium()
    context = await browser.newContext({ viewport: { width: 1440, height: 1000 }, reducedMotion: 'reduce' })
    await context.grantPermissions(['clipboard-read', 'clipboard-write'])
    await context.addInitScript(() => globalThis.localStorage.setItem('thopus.role', 'approver'))
    page = await context.newPage()
    await page.clock.setFixedTime(NOW)
    page.on('pageerror', (err) => errors.push(err.message))
  })

  after(async () => {
    await browser?.close()
    await flagged?.close()
    await quiet?.close()
  })

  const rows = () => page.locator('[role="option"]')
  const pane = () => page.locator('.decisions-pane')
  const chip = (name) => page.locator('.chips .chip').filter({ hasText: new RegExp(`^${name}\\d+$`) })
  /** The UI's own words in the pane, without the evidence's values, which quote the factory's sentences. */
  const ownWords = () =>
    pane().evaluate((el) => {
      const copy = el.cloneNode(true)
      copy.querySelectorAll('.decisions-fields dd, .decisions-evidence-list li').forEach((n) => n.remove())
      return copy.textContent
    })

  it('is the approver’s home: every decision, grouped by app, with a filter per kind of decision', async () => {
    await page.goto(`${flagged.base}/`)
    await rows().first().waitFor({ timeout: 10000 })
    assert.equal(new URL(page.url()).searchParams.get('area'), 'decisions')
    await page.getByRole('heading', { name: 'Decisions', exact: true }).waitFor()
    // Every list read: the decisions come in as their lists do.
    await page.waitForFunction(
      (n) => globalThis.document.querySelectorAll('.chips .chip').length === n,
      KINDS.length + 1,
      {
        timeout: 10000,
      },
    )
    const chips = await page.locator('.chips .chip').allTextContents()
    assert.deepEqual(
      chips.map((c) => c.replace(/\d+$/, '')),
      ['All', ...KINDS.map(([, label]) => label)],
    )
    const groups = await page.locator('.decisions-app-title').allTextContents()
    assert.ok(groups.length > 1, `grouped by app: ${groups}`)
    assert.doesNotMatch(await page.locator('.decisions-queue').textContent(), KUBERNETES)
    if (process.env.THOPUS_UI_SHOTS) {
      await page.waitForTimeout(300)
      await page.screenshot({ path: path.join(process.env.THOPUS_UI_SHOTS, 'ui-decisions.png'), fullPage: true })
    }
  })

  it('opens every kind with its evidence and one primary action, named for what it does', async () => {
    for (const [kind, label, primary, secondary] of KINDS) {
      await chip(label).click()
      const first = rows().first()
      assert.equal(await first.getAttribute('data-kind'), kind, `${label} shows only ${kind}`)
      await first.click()
      await page.locator(`.decisions-pane[data-key="${await first.getAttribute('data-key')}"]`).waitFor()
      // Its evidence: what the resources hold, or where its page holds the rest.
      const evidence = pane()
        .locator('.decisions-pane-section')
        .filter({ hasText: /^Evidence/ })
      assert.ok((await evidence.textContent()).length > 'Evidence'.length, `${kind} has evidence`)
      // One primary action, at most one secondary.
      const primaries = pane().locator('.decisions-actions a.button-primary, .decisions-actions a.button-danger')
      assert.equal(await primaries.count(), 1, `${kind} has one primary action`)
      if (primary) assert.equal(await primaries.textContent(), primary)
      const secondaries = pane().locator('.decisions-actions a.button-secondary')
      assert.deepEqual(await secondaries.allTextContents(), secondary ? [secondary] : [])
      assert.match(await pane().locator('.decisions-where').textContent(), /^Where it is done: /)
      assert.doesNotMatch(await ownWords(), KUBERNETES, `${kind}'s pane says no Kubernetes word`)
      await chip(label).click()
    }
  })

  it('links a spec’s primary action to its pull request, on the Git host', async () => {
    await chip('Specs').click()
    await rows().first().click()
    const approve = pane().getByRole('link', { name: 'Approve spec' })
    const pr = pane().locator('.decisions-pane-links a').first()
    assert.equal(await approve.getAttribute('href'), await pr.getAttribute('href'))
    assert.equal(await approve.getAttribute('target'), '_blank')
    await chip('Specs').click()
  })

  it('makes a production deploy look different and says who it affects', async () => {
    await chip('Deploys').click()
    await rows().first().click()
    assert.match(await pane().getAttribute('class'), /decisions-pane-production/)
    assert.match(await pane().getByRole('note').textContent(), /^Production\. Everyone who uses .+ at prod/)
    assert.equal(await rows().first().locator('.decision-chip').textContent(), 'Production')
    if (process.env.THOPUS_UI_SHOTS) {
      await page.waitForTimeout(300)
      await page.screenshot({ path: path.join(process.env.THOPUS_UI_SHOTS, 'ui-decisions-production.png') })
    }
    await chip('Deploys').click()
  })

  it('moves with j/k, keeps the selection in the address, and opens the page on Enter', async () => {
    await page.goto(`${flagged.base}/?area=decisions`)
    await rows().first().waitFor({ timeout: 10000 })
    await page.waitForFunction(
      (n) => globalThis.document.querySelectorAll('.chips .chip').length === n,
      KINDS.length + 1,
    )
    const order = await rows().evaluateAll((os) => os.map((o) => o.getAttribute('data-key')))
    const isSelected = (key) =>
      page.locator(`[role="option"][aria-selected="true"][data-key="${key}"]`).waitFor({ timeout: 5000 })
    await isSelected(order[0])
    await rows().first().focus()
    await page.keyboard.press('j')
    await isSelected(order[1])
    await page.keyboard.press('j')
    await isSelected(order[2])
    await page.keyboard.press('k')
    await isSelected(order[1])
    assert.equal(new URL(page.url()).searchParams.get('tab'), order[1])
    // A reload keeps the decision selected.
    await page.reload()
    await isSelected(order[1])
    await page.locator(`[role="option"][data-key="${order[1]}"]`).focus()
    await page.keyboard.press('Enter')
    await page.waitForURL(/[?&]kind=/, { timeout: 10000 })
    const [kind, ns, name] = order[1].split('|')
    const params = new URL(page.url()).searchParams
    assert.deepEqual([params.get('kind'), params.get('ns'), params.get('name')], [kind, ns, name])
  })

  it('shows the reason and the kubectl line to copy only in Advanced mode', async () => {
    await page.goto(`${flagged.base}/?area=decisions`)
    await rows().first().waitFor({ timeout: 10000 })
    await chip('To fix').click()
    const retry = rows().filter({ hasText: 'failed to scaffold' })
    await retry.click()
    assert.equal(await pane().locator('.decision-command').count(), 0)
    assert.equal(await pane().getByRole('link', { name: 'Retry' }).count(), 1)
    await page.evaluate(() => globalThis.localStorage.setItem('thopus.advanced', 'on'))
    await page.reload()
    await chip('To fix').click()
    await rows().filter({ hasText: 'failed to scaffold' }).click()
    const line = await pane().locator('.decision-command code').textContent()
    assert.match(line, /^kubectl -n \S+ annotate unit storefront factory\.thopus\.io\/retry=/)
    await pane().getByRole('button', { name: 'Copy' }).click()
    await pane().getByRole('button', { name: 'Copied' }).waitFor({ timeout: 5000 })
    assert.equal(await page.evaluate(() => globalThis.navigator.clipboard.readText()), line)
    await page.evaluate(() => globalThis.localStorage.setItem('thopus.advanced', 'off'))
  })

  it("opens Decisions from Needs you's old address", async () => {
    await page.goto(`${flagged.base}/?area=needs`)
    await rows().first().waitFor({ timeout: 10000 })
    assert.equal(new URL(page.url()).searchParams.get('area'), 'decisions')
  })

  it('opens the pane as a page of its own on a phone, and Back returns to the queue', async () => {
    const phone = await browser.newContext({ viewport: { width: 390, height: 844 }, reducedMotion: 'reduce' })
    await phone.addInitScript(() => globalThis.localStorage.setItem('thopus.role', 'approver'))
    const small = await phone.newPage()
    await small.clock.setFixedTime(NOW)
    small.on('pageerror', (err) => errors.push(err.message))
    try {
      await small.goto(`${flagged.base}/?area=decisions`)
      await small.locator('[role="option"]').first().waitFor({ timeout: 10000 })
      assert.equal(await small.locator('.decisions-pane').count(), 0)
      const first = small.locator('[role="option"]').first()
      const key = await first.getAttribute('data-key')
      await first.click()
      await small.locator(`.decisions-pane[data-key="${key}"]`).waitFor({ timeout: 5000 })
      assert.equal(await small.locator('[role="option"]').count(), 0)
      assert.equal(
        await small.locator('.decisions-actions a.button-primary, .decisions-actions a.button-danger').count(),
        1,
      )
      if (process.env.THOPUS_UI_SHOTS) {
        await small.screenshot({ path: path.join(process.env.THOPUS_UI_SHOTS, 'ui-decisions-phone-pane.png') })
      }
      await small.goBack()
      await small.locator('[role="option"]').first().waitFor({ timeout: 5000 })
      await small.locator('[role="option"]').first().click()
      await small.getByRole('link', { name: 'All decisions' }).click()
      await small.locator('[role="option"]').first().waitFor({ timeout: 5000 })
    } finally {
      await phone.close()
    }
  })

  it('says all clear when nothing waits on a person', async () => {
    await page.goto(`${quiet.base}/?area=decisions`)
    await page.getByRole('heading', { name: 'Nothing waits on you' }).waitFor({ timeout: 10000 })
    assert.match(await page.locator('.decisions-clear-text').textContent(), /^Nothing runs right now\./)
    assert.doesNotMatch(await page.locator('.decisions-clear').textContent(), KUBERNETES)
    assert.equal(await rows().count(), 0)
    await page.getByRole('link', { name: 'See the work in progress' }).click()
    await page.waitForURL(/area=agents&tab=work/, { timeout: 10000 })
  })

  it("opens on the project's apps without a role when nothing waits on a person, as an old Overview link does (#495, #576)", async () => {
    const plain = await browser.newContext({ viewport: { width: 1440, height: 1000 }, reducedMotion: 'reduce' })
    const p = await plain.newPage()
    p.on('pageerror', (err) => errors.push(err.message))
    try {
      for (const link of ['/', '/?area=overview']) {
        await p.goto(`${quiet.base}${link}`)
        await p.getByRole('heading', { name: 'Apps', exact: true }).waitFor({ timeout: 10000 })
        await p.waitForURL(/area=problems/, { timeout: 10000 })
      }
    } finally {
      await plain.close()
    }
  })

  it('raises no page error', () => {
    assert.deepEqual(errors, [])
  })
})
