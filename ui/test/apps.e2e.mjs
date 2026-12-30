// End-to-end check of the idea owner's home (docs/plans/done/ui-v2-roles.md, step 4,
// #570) against a fake Kubernetes API serving the demo fixture: with the Idea
// owner role, describe an idea and see it on My apps, then answer the planner
// on its app page; the app page's first tab holds six controls at most and
// says no kind name outside Advanced mode. Shipped (#573) lists what is live
// and what changed, and asks for a change on the app's page.
//
// Needs a build and Chromium:  npm run test:e2e

import assert from 'node:assert/strict'
import path from 'node:path'
import { after, before, describe, it } from 'node:test'
import { fileURLToPath } from 'node:url'
import { launchChromium } from '../scripts/browser.mjs'
import { createServer, resolveUpstream } from '../server.mjs'
import { listen } from './fakeApi.mjs'
import { fixtureApi } from './fixture.mjs'

const dist = path.join(path.dirname(fileURLToPath(import.meta.url)), '..', 'dist')
const NOW = Date.parse('2026-06-01T12:00:00Z')

/** Kind names, condition fields and commands that never show outside Advanced (D1). */
const KUBERNETES = /\b(Problems?|Units?|Tasks?|Crews?|NeedsInput|kubectl)\b|\b(spec|status)\.[a-z]/

describe('the idea owner’s home: My apps and the app page (#570)', () => {
  let api
  let ui
  let browser
  let context
  let page
  let base
  let namespace
  const errors = []

  before(async () => {
    const fixture = await fixtureApi(NOW)
    api = fixture.api
    namespace = fixture.story.namespace
    ui = createServer({
      distDir: dist,
      upstream: resolveUpstream({ K8S_API: await listen(api.server) }),
      log: () => {},
    })
    base = await listen(ui)
    browser = await launchChromium()
    context = await browser.newContext({ viewport: { width: 1440, height: 900 }, reducedMotion: 'reduce' })
    await context.addInitScript(() => globalThis.localStorage.setItem('thopus.role', 'owner'))
    page = await context.newPage()
    await page.clock.setFixedTime(NOW)
    page.on('pageerror', (err) => errors.push(err.message))
  })

  after(async () => {
    await browser?.close()
    ui?.closeAllConnections()
    api?.server.closeAllConnections()
    await new Promise((r) => ui.close(r))
    await new Promise((r) => api.server.close(r))
  })

  /** Resolves to the next write the fake API gets after `count` writes. */
  async function nextWrite(count) {
    for (let i = 0; i < 100 && api.writes.length <= count; i++) await new Promise((r) => setTimeout(r, 50))
    assert.ok(api.writes.length > count, 'the fake API got no write')
    return api.writes[count]
  }

  const myApps = () => page.getByRole('region', { name: 'My apps', exact: true })
  const card = (name) => myApps().getByRole('link', { name: new RegExp(`^App ${name} `) })

  it('lands on My apps: a card per app with its status sentence, and New idea its one primary action', async () => {
    await page.goto(`${base}/`)
    await myApps().waitFor({ timeout: 10000 })
    // The page shows at once; the address names it once the server has said who is signed in (#933).
    await page.waitForURL(/[?&]area=problems/, { timeout: 10000 })
    await card('loyalty-points').getByText('The planner has a question for you.').waitFor({ timeout: 10000 })
    assert.match(await card('loyalty-points').textContent(), /Next\s*Answer it: your answer starts round 2\./)
    assert.match(await card('loyalty-points').textContent(), /\$0\.10 so far/)
    // One primary action on the screen: New idea, in the area's head; the top bar has none.
    assert.equal(await page.locator('.button-primary:visible').count(), 1)
    assert.equal(await page.getByRole('button', { name: 'New idea' }).count(), 1)
    assert.equal(await page.getByRole('button', { name: 'New problem' }).count(), 0)
    assert.doesNotMatch(await myApps().innerText(), KUBERNETES)
  })

  it('describes an idea and sees it on My apps', async () => {
    await page.getByRole('button', { name: 'New idea' }).click()
    const dialog = page.getByRole('dialog', { name: 'Describe an app' })
    await dialog.waitFor({ timeout: 5000 })
    await dialog
      .getByLabel('What is it for, and who uses it?')
      .fill('Neighbours lend each other tools, with a calendar of who has what.')
    await dialog.getByLabel('Name').fill('tool-library')
    const count = api.writes.length
    await dialog.getByRole('button', { name: /^Create/ }).click()
    const write = await nextWrite(count)
    assert.equal(write.method, 'POST')
    assert.equal(write.path, `/apis/factory.thopus.io/v1beta1/namespaces/${namespace}/problems`)
    await page.keyboard.press('Escape')
    // The fake API has no operator: the new app waits for its first look.
    await card('tool-library').waitFor({ timeout: 10000 })
    assert.match(await card('tool-library').textContent(), /Nothing spent yet/)
  })

  it('opens an app’s page and answers the planner in the one prompt field', async () => {
    await card('loyalty-points').click()
    const app = page.getByRole('region', { name: 'App loyalty-points', exact: true })
    await app.waitFor({ timeout: 10000 })
    const asks = app.getByRole('region', { name: 'Waits on you' })
    await asks.getByText('The planner asks').waitFor({ timeout: 5000 })
    await asks.getByText('Which payment provider pays out redeemed points').waitFor()
    const field = asks.getByLabel('Answer the planner about loyalty-points')
    await field.fill('The existing provider pays them out.')
    const count = api.writes.length
    await asks.getByRole('button', { name: 'Answer', exact: true }).click()
    const write = await nextWrite(count)
    assert.equal(write.method, 'PATCH')
    assert.equal(write.path, `/apis/factory.thopus.io/v1beta1/namespaces/${namespace}/problems/loyalty-points`)
    // Its first prompt: the list is added whole, behind a test of the version it was read at.
    assert.deepEqual(write.body.at(-1), {
      op: 'add',
      path: '/spec/prompts',
      value: ['The existing provider pays them out.'],
    })
    await page.waitForFunction(() => globalThis.document.querySelector('.app-pinned textarea')?.value === '')
    assert.deepEqual(errors, [])
  })

  for (const name of ['loyalty-points', 'webshop', 'product-feedback', 'gift-cards', 'stock']) {
    it(`holds six controls at most on ${name}’s first tab, and no kind name`, async () => {
      await page.goto(`${base}/?ns=${namespace}&kind=Problem&name=${name}&full=1`)
      const app = page.locator('section.object-main')
      await app.locator('.app-head').waitFor({ timeout: 10000 })
      await app.getByRole('tab', { name: /^Story/ }).waitFor()
      // The head and the Story tab's panel: what a person can click or type in there.
      const controls = app.locator(
        '.app-head :is(a[href], button, textarea, input, select):visible, [role="tabpanel"]:visible :is(a[href], button, textarea, input, select):visible',
      )
      const n = await controls.count()
      assert.ok(n <= 6, `${name}: ${n} controls on the first tab`)
      const text = [
        await app.locator('.app-head').innerText(),
        await app.locator('[role="tabpanel"]:visible').innerText(),
      ]
      assert.doesNotMatch(text.join('\n'), KUBERNETES)
      assert.match(await page.title(), new RegExp(`^App ${name} · thopus$`))
    })
  }

  it('opens Shipped: what is live, where it runs and what changed, then asks for a change (#573)', async () => {
    await page.goto(`${base}/`)
    await myApps().waitFor({ timeout: 10000 })
    await page.getByRole('navigation', { name: 'Areas' }).getByRole('link', { name: 'Shipped' }).click()
    const shipped = page.getByRole('region', { name: 'Shipped', exact: true })
    await shipped.waitFor({ timeout: 10000 })
    assert.equal(new URL(page.url()).searchParams.get('tab'), 'shipped')
    assert.match(await page.title(), /^Shipped · thopus$/)
    const webshop = shipped.getByRole('region', { name: 'Webshop: what is live' })
    await webshop.getByText('Let me order again what I bought last time').waitFor({ timeout: 10000 })
    const words = await webshop.innerText()
    // Newest first: the version staging runs, then the one prod still runs.
    assert.match(words, /Orders API v0\.2\.0[\s\S]*Orders API v0\.1\.0/)
    assert.match(words, /Reports trouble/)
    assert.match(words, /v0\.2\.0 waits for a person’s approval to ship here/)
    assert.equal(
      await webshop.getByRole('link', { name: 'See the release on staging' }).getAttribute('href'),
      'https://github.com/webshop-co/orders-staging/releases/tag/v0.2.0',
    )
    // Nothing is done here: no primary action, and no kind name.
    assert.equal(await page.locator('.button-primary:visible').count(), 0)
    assert.doesNotMatch(await shipped.innerText(), KUBERNETES)
    // Ask for a change opens the app's page, with its prompt field.
    await webshop.getByRole('link', { name: 'Ask for a change to Webshop' }).click()
    const app = page.getByRole('region', { name: 'App Webshop', exact: true })
    await app.getByLabel('Ask for a change to Webshop').waitFor({ timeout: 10000 })
    // The app page tells what is live in sentences.
    await app.getByRole('region', { name: 'Live now' }).getByText('Orders API v0.2.0 runs on staging').waitFor()
    assert.deepEqual(errors, [])
  })

  it('shows the Problem’s full page with Advanced mode on', async () => {
    await page.evaluate(() => globalThis.localStorage.setItem('thopus.advanced', 'on'))
    await page.goto(`${base}/?ns=${namespace}&kind=Problem&name=webshop&full=1`)
    await page.getByRole('region', { name: 'Problem webshop', exact: true }).waitFor({ timeout: 10000 })
    await page.evaluate(() => globalThis.localStorage.removeItem('thopus.advanced'))
  })
})
