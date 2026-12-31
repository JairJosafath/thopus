// End-to-end check of the shell against a fake Kubernetes API serving the
// demo fixture: each area opens by its sidebar link and Back returns through
// them, every area is reachable by keyboard, an object opens in the drawer over
// the area, and the links from before the areas open the area they showed.
//
// Needs a build and Chromium:  npm run test:e2e
// THOPUS_UI_SHOTS=DIR also saves a picture of each area in DIR.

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

/** Each area's link text, its `area=`, and a heading only that area shows. */
const AREAS = [
  ['Decisions', 'decisions', 'Decisions'],
  ['Apps', 'problems', 'Apps'],
  ['Health', 'health', 'Agent slots'],
  ['Agents & models', 'agents', 'Agents and their models'],
  ['Cost & performance', 'cost', 'Where the time goes'],
  ['About', 'about', 'About this factory'],
  ['Settings', 'settings', 'Settings'],
]

describe('the shell', () => {
  let api
  let ui
  let browser
  let page
  let base
  let namespace
  let session
  const errors = []
  const requests = []

  before(async () => {
    const fixture = await fixtureApi(NOW)
    api = fixture.api
    const story = fixture.story
    namespace = story.namespace
    session = story.sessions[0].metadata.name
    ui = createServer({
      distDir: dist,
      upstream: resolveUpstream({ K8S_API: await listen(api.server) }),
      log: () => {},
    })
    base = await listen(ui)
    browser = await launchChromium()
    page = await browser.newPage({ viewport: { width: 1440, height: 900 }, reducedMotion: 'reduce' })
    // The shell's walk opens the pages of every kind, their conditions and kubectl lines:
    // Advanced mode (#572, D1). test/words.e2e.mjs walks them with it off.
    await page.addInitScript(() => globalThis.localStorage.setItem('thopus.advanced', 'on'))
    // The fixture's clock, so its times read as they do in demo mode.
    await page.clock.setFixedTime(NOW)
    page.on('pageerror', (err) => errors.push(err.message))
    page.on('request', (req) => requests.push(req.url()))
  })

  after(async () => {
    await browser?.close()
    ui?.closeAllConnections()
    api?.server.closeAllConnections()
    await new Promise((r) => ui.close(r))
    await new Promise((r) => api.server.close(r))
  })

  const nav = () => page.getByRole('navigation', { name: 'Areas' })
  const current = () => nav().locator('[aria-current="page"]')
  // The name of the area marked current, without the Decisions count.
  const currentLabel = () => current().locator('.nav-label').textContent()
  // An area's sidebar link; Decisions' name carries its count ("Decisions, 4 waiting").
  const areaLink = (label) => nav().getByRole('link', { name: new RegExp(`^${label}( ?, \\d+ waiting)?$`) })
  const areaOf = () => new URL(page.url()).searchParams.get('area')
  const heading = (text) => page.getByRole('heading', { name: text, exact: true }).first()

  it('opens on Decisions while something waits on a person, with the freshness line', async () => {
    await page.goto(`${base}/`)
    await page.locator('.decision').first().waitFor({ timeout: 10000 })
    assert.equal(await currentLabel(), 'Decisions')
    assert.match(await current().textContent(), /^Decisions, \d+ waiting$/)
    assert.equal(areaOf(), 'decisions')
    const fresh = page.locator('.freshness')
    await fresh.getByText('Live').waitFor({ timeout: 5000 })
    await fresh.getByText(/^Updated /).waitFor({ timeout: 5000 })
    await fresh.getByText('All namespaces').waitFor({ timeout: 5000 })
    await page.goto(`${base}/?area=problems`)
    await page.locator('.freshness').getByText(`Namespace ${namespace}`).waitFor({ timeout: 5000 })
  })

  it('opens each area by its link, and goes back with Back', async () => {
    for (const [label, area, title] of AREAS) {
      await areaLink(label).click()
      await heading(title).waitFor({ timeout: 10000 })
      assert.equal(areaOf(), area)
      assert.equal(await currentLabel(), label)
      assert.match(await page.title(), new RegExp(`^${label} · thopus$`))
      if (process.env.THOPUS_UI_SHOTS) {
        await page.waitForTimeout(300)
        await page.screenshot({ path: path.join(process.env.THOPUS_UI_SHOTS, `ui-shell-${area}.png`) })
      }
    }
    for (const [label, area, title] of AREAS.slice(0, -1).reverse()) {
      await page.goBack()
      await heading(title).waitFor({ timeout: 10000 })
      assert.equal(areaOf(), area)
      assert.equal(await currentLabel(), label)
    }
  })

  it('says every namespace in Agents & models, and none in About', async () => {
    await page.goto(`${base}/?area=agents&tab=work`)
    await page.locator('.freshness').getByText('All namespaces').waitFor({ timeout: 5000 })
    await page.goto(`${base}/?area=about`)
    await heading('About this factory').waitFor({ timeout: 5000 })
    assert.equal(
      await page
        .locator('.freshness')
        .getByText(/Namespace|All namespaces/)
        .count(),
      0,
    )
  })

  it('reaches every area by keyboard', async () => {
    await page.goto(`${base}/`)
    await page.locator('.decision').first().waitFor({ timeout: 10000 })
    for (const [label, area, title] of AREAS) {
      // Tab forward from wherever the focus is until the area's link has it.
      let focused = ''
      for (let i = 0; i < 30 && focused !== label; i++) {
        await page.keyboard.press('Tab')
        focused = await page.evaluate(() => {
          const el = globalThis.document.activeElement
          return el?.closest('nav[aria-label="Areas"]') ? el.querySelector('.nav-label')?.textContent : ''
        })
      }
      assert.equal(focused, label, `Tab reaches ${label}`)
      await page.keyboard.press('Enter')
      await heading(title).waitFor({ timeout: 10000 })
      assert.equal(areaOf(), area)
    }
  })

  it('shows the versions and where to read about them in About', async () => {
    await page.goto(`${base}/?area=about`)
    const about = page.locator('.about')
    await about.getByText('factory.thopus.io/v1beta1').waitFor({ timeout: 5000 })
    const href = (name) => about.getByRole('link', { name }).getAttribute('href')
    // The test build is unreleased, so main's docs and every release.
    assert.equal(await href('Release notes'), 'https://github.com/JairJosafath/thopus/releases')
    assert.equal(await href('Documentation'), 'https://jairjosafath.github.io/thopus/')
    assert.match(await href(/The design/), /\/blob\/main\/docs\/design\.md$/)
    assert.equal(await href('The repository'), 'https://github.com/JairJosafath/thopus')
  })

  it('opens an object in the drawer over the area, full width on request, and Esc leaves the area', async () => {
    await page.goto(`${base}/?area=agents&tab=work&ns=${namespace}&kind=Unit&name=orders-api`)
    const drawer = page.getByRole('dialog', { name: 'Unit orders-api' })
    await drawer.getByRole('heading', { name: 'orders-api' }).waitFor({ timeout: 10000 })
    // The area stays behind it, and current.
    assert.equal(await currentLabel(), 'Agents & models')
    await heading('Work in progress').waitFor({ timeout: 10000 })
    await page.keyboard.press('Escape')
    await drawer.waitFor({ state: 'detached', timeout: 5000 })
    let params = new URL(page.url()).searchParams
    assert.deepEqual([params.get('kind'), params.get('name'), params.get('ns')], [null, null, null])
    assert.equal(areaOf(), 'agents')

    // Back opens it again, and Open full page shows it full width.
    await page.goBack()
    await drawer.getByRole('link', { name: 'Open full page' }).click()
    await drawer.waitFor({ state: 'detached', timeout: 5000 })
    await page.getByRole('main').getByRole('heading', { name: 'orders-api' }).waitFor({ timeout: 10000 })
    params = new URL(page.url()).searchParams
    assert.deepEqual([params.get('kind'), params.get('full')], ['Unit', '1'])
    await areaLink('Agents & models').click()
    await heading('Agents and their models').waitFor({ timeout: 10000 })
    params = new URL(page.url()).searchParams
    assert.deepEqual([params.get('kind'), params.get('full')], [null, null])
  })

  it('opens a Problem page from its card, and a Unit page from what the Problem made', async () => {
    await page.goto(`${base}/?area=problems`)
    // A Problem's card is a link to its page (docs/plans/done/ui-shell.md, step 2).
    await page.getByRole('link', { name: /^App webshop / }).click()
    const header = page.getByRole('region', { name: 'Problem webshop', exact: true })
    await header.waitFor({ timeout: 10000 })
    let params = new URL(page.url()).searchParams
    assert.deepEqual([params.get('ns'), params.get('kind'), params.get('name')], [namespace, 'Problem', 'webshop'])
    assert.match(await page.title(), /^Problem webshop · thopus$/)
    // The lifecycle with Planned current, the rounds, and its writes: pause and prompt.
    assert.equal(await header.locator('[aria-current="step"]').textContent(), 'Planned')
    await header.getByRole('button', { name: /^(Pause|Resume) problem webshop$/ }).waitFor({ timeout: 5000 })
    await page.getByRole('heading', { name: 'Rounds' }).first().waitFor({ timeout: 5000 })
    // Its sections are tabs: the timeline is its Rounds (#489, the UX review's R-027;
    // otab= stays activity), what it made is related to it.
    await header.getByRole('tab', { name: 'Rounds' }).click()
    await header.getByText(/^Round 1 applied$/).waitFor({ timeout: 5000 })
    assert.equal(new URL(page.url()).searchParams.get('otab'), 'activity')
    await header.getByRole('tab', { name: /^Related/ }).click()
    if (process.env.THOPUS_UI_SHOTS) {
      await page.waitForTimeout(300)
      await page.screenshot({ path: path.join(process.env.THOPUS_UI_SHOTS, 'ui-object-problem.png'), fullPage: true })
    }

    // It made a Unit and a Crew both named storefront; Overview's side column lists them too, hidden here.
    await header
      .getByRole('tabpanel')
      .locator('a[href*="kind=Unit"]', { hasText: /^storefront$/ })
      .click()
    const unit = page.getByRole('region', { name: 'Unit storefront', exact: true })
    await unit.waitFor({ timeout: 10000 })
    params = new URL(page.url()).searchParams
    assert.deepEqual([params.get('kind'), params.get('name')], ['Unit', 'storefront'])
    // Failed, with the condition's reason and the exact retry line; another object opens on its first tab.
    assert.equal(await unit.locator('[aria-current="step"]').textContent(), 'Failed')
    assert.equal(params.get('otab'), null)
    await unit.getByRole('tab', { name: 'Status' }).click()
    await unit.getByText('Choices valid: no · UnsupportedType').waitFor({ timeout: 5000 })
    assert.equal(
      await unit.locator('.command-line code').textContent(),
      `kubectl -n ${namespace} annotate units.factory.thopus.io storefront factory.thopus.io/retry=$(date +%s) --overwrite`,
    )
    // Its breadcrumb names the Problem it belongs to (spec.problemRef), which made it.
    await unit.getByRole('link', { name: 'Problem webshop', exact: true }).waitFor({ timeout: 5000 })
    if (process.env.THOPUS_UI_SHOTS) {
      await page.waitForTimeout(300)
      await page.screenshot({ path: path.join(process.env.THOPUS_UI_SHOTS, 'ui-object-unit.png'), fullPage: true })
    }

    // Back returns through both pages to the Problems.
    await page.goBack()
    await header.waitFor({ timeout: 10000 })
    await page.goBack()
    await heading('Apps').waitFor({ timeout: 10000 })
  })

  it('opens a Ready Unit page with its Connectors and templates', async () => {
    await page.goto(`${base}/?ns=${namespace}&kind=Unit&name=orders-api`)
    const unit = page.getByRole('region', { name: 'Unit orders-api', exact: true })
    await unit.waitFor({ timeout: 10000 })
    assert.equal(await unit.locator('[aria-current="step"]').textContent(), 'Ready')
    await page.getByRole('heading', { name: 'What it is made from' }).waitFor({ timeout: 5000 })
    await unit.getByRole('tab', { name: /^Related/ }).click()
    await unit
      .getByText(/in its scaffold/)
      .first()
      .waitFor({ timeout: 5000 })
    // What a person does now names no command: the region holds the tabs too, whose deploys may.
    assert.equal(await unit.locator('.object-next .command-line').count(), 0)
  })

  it('opens a Crew page from Agents & models, and a Task page from the Crew', async () => {
    await page.goto(`${base}/?area=agents&tab=crews`)
    await page.getByRole('link', { name: 'Orders API crew', exact: true }).click()
    const crew = page.getByRole('region', { name: 'Crew orders-api', exact: true })
    await crew.waitFor({ timeout: 10000 })
    // The page opens in the drawer over Agents & models, which shows some of the same.
    const drawer = page.getByRole('dialog')
    let params = new URL(page.url()).searchParams
    assert.deepEqual([params.get('ns'), params.get('kind'), params.get('name')], [namespace, 'Crew', 'orders-api'])
    assert.match(await page.title(), /^Crew orders-api · thopus$/)
    // Working, its Tasks, the places in use and its last release.
    assert.equal(await crew.locator('[aria-current="step"]').textContent(), 'Working')
    await drawer.getByText('5 of 5 busy').waitFor({ timeout: 5000 })
    await crew.getByRole('tab', { name: 'Activity' }).click()
    await heading('Last release: v0.2.0').waitFor({ timeout: 5000 })
    await drawer.locator('dd', { hasText: /^succeeded Open the run/ }).waitFor({ timeout: 5000 })
    if (process.env.THOPUS_UI_SHOTS) {
      await page.waitForTimeout(300)
      await page.screenshot({ path: path.join(process.env.THOPUS_UI_SHOTS, 'ui-object-crew.png'), fullPage: true })
    }

    await crew.getByRole('tab', { name: /^Related/ }).click()
    await crew.getByRole('link', { name: 'orders-api-13', exact: true }).click()
    const task = page.getByRole('region', { name: 'Task orders-api-13', exact: true })
    await task.waitFor({ timeout: 10000 })
    params = new URL(page.url()).searchParams
    assert.deepEqual([params.get('kind'), params.get('name')], ['Task', 'orders-api-13'])
    // Failed, with its issue to answer, the history, its agent runs and the handoffs.
    assert.equal(await task.locator('[aria-current="step"]').textContent(), 'Failed')
    await task.getByRole('link', { name: 'Open issue #13' }).waitFor({ timeout: 5000 })
    await drawer.getByText('3 of 3', { exact: true }).waitFor({ timeout: 5000 })
    await drawer.getByText('2 times an agent run handed off to a fresh one at the token limit of 130k').waitFor({
      timeout: 5000,
    })
    // The Task recorded its runs, so the page names the one that handed off.
    await drawer.getByText('Run 3 (round 2, implement) handed off 2 times, at 131k and 138k tokens.').waitFor({
      timeout: 5000,
    })
    // Its history and its agent runs are its activity.
    await task.getByRole('tab', { name: /^Activity/ }).click()
    await task.getByText('Failed, round 3 · Failed').waitFor({ timeout: 5000 })
    // Three implement runs and the one review of round 1.
    await task.getByText('run 4', { exact: true }).waitFor({ timeout: 5000 })
    assert.equal(await task.getByText('run 5', { exact: true }).count(), 0)
    await task.getByText(/round 2, implement by claude-implementer · ended .* · handed off 2 times/).waitFor({
      timeout: 5000,
    })
    assert.equal(await drawer.locator('.command-line code').count(), 0)
    await task.getByRole('link', { name: 'Crew orders-api' }).waitFor({ timeout: 5000 })
    if (process.env.THOPUS_UI_SHOTS) {
      await page.waitForTimeout(300)
      await page.screenshot({ path: path.join(process.env.THOPUS_UI_SHOTS, 'ui-object-task.png'), fullPage: true })
    }

    await page.goBack()
    await crew.waitFor({ timeout: 10000 })
  })

  it('names the board’s off-screen stages at its edge, and scrolls to them by the cue or the keyboard (#490)', async () => {
    await page.goto(`${base}/?area=agents&tab=work`)
    const board = page.getByRole('region', { name: 'Tasks by stage' })
    await board.locator('a.task-card').first().waitFor({ timeout: 10000 })
    // At 1440px the nine stages don't fit: the cue names the hidden ones with their counts.
    const after = page.getByRole('button', { name: /^More stages on the right: / })
    assert.match(await after.textContent(), /Done \d+/)
    assert.equal(await page.getByRole('button', { name: /^More stages on the left: / }).count(), 0)
    const scrolled = () => board.evaluate((el) => el.scrollLeft)
    /** Waits until the board's scroll position passes `test`. */
    const scrolledTo = async (test) => {
      for (let i = 0; i < 50 && !test(await scrolled()); i++) await page.waitForTimeout(100)
      assert.ok(test(await scrolled()), `the board scrolled to ${await scrolled()}`)
    }
    assert.equal(await scrolled(), 0)
    // The keyboard scrolls the board once it has the focus.
    await board.focus()
    // The arrows move it sideways; enough of them scroll the first stage out of view.
    for (let i = 0; i < 30; i++) await page.keyboard.press('ArrowRight')
    await scrolledTo((x) => x > 0)
    await page.getByRole('button', { name: /^More stages on the left: / }).waitFor({ timeout: 5000 })
    for (let i = 0; i < 40; i++) await page.keyboard.press('ArrowLeft')
    await scrolledTo((x) => x === 0)
    // The cue scrolls to the nearest hidden stage.
    await after.click()
    await scrolledTo((x) => x > 0)
  })

  it('opens a Task page from a board card in the work in progress, and lists the releases (#571)', async () => {
    await page.goto(`${base}/?area=agents&tab=work`)
    // The releases are Agents & models' Releases tab, beside the work in progress (#571).
    await page.getByRole('tab', { name: 'Releases' }).click()
    const releases = page.getByRole('region', { name: 'Releases', exact: true })
    await releases.getByText('v0.2.0', { exact: true }).waitFor({ timeout: 10000 })
    assert.equal(
      await releases.getByRole('link', { name: 'Crew orders-api', exact: true }).getAttribute('href'),
      // The Crew opens over the Releases tab.
      `/?area=agents&tab=releases&ns=${namespace}&kind=Crew&name=orders-api`,
    )
    if (process.env.THOPUS_UI_SHOTS) {
      await page.waitForTimeout(300)
      await page.screenshot({ path: path.join(process.env.THOPUS_UI_SHOTS, 'ui-shell-work-board.png'), fullPage: true })
    }
    await page.getByRole('tab', { name: /^Work in progress/ }).click()
    await page.locator('.board a.task-card', { hasText: 'orders-api-14' }).click()
    const task = page.getByRole('region', { name: 'Task orders-api-14', exact: true })
    await task.waitFor({ timeout: 10000 })
    const params = new URL(page.url()).searchParams
    assert.deepEqual([params.get('ns'), params.get('kind'), params.get('name')], [namespace, 'Task', 'orders-api-14'])
    // The region shows "Loading the Task…" before the Task arrives: textContent
    // waits for the one current step (strict, so two would fail) where count would not.
    assert.equal(await task.locator('[aria-current="step"]').textContent({ timeout: 10000 }), 'Implementing')
    await page.goBack()
    await heading('Work in progress').waitFor({ timeout: 10000 })
  })

  it('gives the board’s title its whole width on a phone, with the counts below it', async () => {
    const phone = await browser.newPage({ viewport: { width: 390, height: 844 }, reducedMotion: 'reduce' })
    try {
      await phone.goto(`${base}/?area=agents&tab=work`)
      const board = phone.locator('section.panel', { has: phone.locator('#work-board') })
      const counts = await board.locator('.board-summary').boundingBox()
      const caption = await board.locator('.panel-caption').boundingBox()
      assert.ok(counts.y >= caption.y + caption.height, `counts at ${counts.y}, beside the caption`)
      assert.ok(caption.width > 250, `the caption is ${caption.width} px wide`)
    } finally {
      await phone.close()
    }
  })

  it('sends the retired Overview and Loop to the home that does their job, and lists neither (#576)', async () => {
    // Without a role: Overview's link lands where the shell opens, Decisions while something waits.
    await page.goto(`${base}/?area=overview`)
    await page.locator('.decision').first().waitFor({ timeout: 10000 })
    await page.waitForURL(/area=decisions/, { timeout: 10000 })
    // A Loop stage's link opens the project's apps, each app's page the story of that cycle.
    await page.goto(`${base}/?area=loop&tab=implement`)
    await heading('Apps').waitFor({ timeout: 10000 })
    assert.equal(areaOf(), 'problems')
    assert.equal(new URL(page.url()).searchParams.get('tab'), null)
    const links = await nav().getByRole('link').allTextContents()
    assert.ok(!links.some((l) => /^(Overview|Loop)\b/.test(l)), `no Overview or Loop in ${links.join(', ')}`)
    // With a role, Overview's link is that role's home.
    for (const [role, area, title] of [
      ['owner', 'problems', 'My apps'],
      ['approver', 'decisions', 'Decisions'],
      ['operator', 'health', 'Agent slots'],
    ]) {
      const context = await browser.newContext({ viewport: { width: 1440, height: 900 }, reducedMotion: 'reduce' })
      await context.addInitScript((r) => globalThis.localStorage.setItem('thopus.role', r), role)
      const p = await context.newPage()
      p.on('pageerror', (err) => errors.push(err.message))
      try {
        await p.clock.setFixedTime(NOW)
        await p.goto(`${base}/?area=overview`)
        await p.getByRole('heading', { name: title, exact: true }).first().waitFor({ timeout: 10000 })
        // The page asks who is signed in before it picks the area (#933).
        await p.waitForURL((url) => url.searchParams.get('area') === area, { timeout: 10000 })
      } finally {
        await context.close()
      }
    }
  })

  it("opens a Problem's page from Problems: its units by repository, and its context as a graph (#505)", async () => {
    await page.goto(`${base}/?area=problems`)
    await page.locator('a.problem-card-link', { hasText: 'webshop' }).first().click()
    const problem = page.getByRole('region', { name: 'Problem webshop', exact: true })
    await problem.waitFor({ timeout: 10000 })

    // Units: grouped by the repository they share, each with its folder.
    await problem.getByRole('tab', { name: /^Units/ }).click()
    const shared = problem.getByRole('region', { name: /Repository\s*webshop/ })
    await shared.waitFor({ timeout: 10000 })
    await shared.locator('[data-unit="orders-api"]').getByText('orders-api/', { exact: true }).waitFor()
    await shared.locator('[data-unit="payments-worker"]').waitFor()
    assert.equal(new URL(page.url()).searchParams.get('otab'), 'units')

    // Context: a node per file of any kind; selecting one lists its links, and a Unit's opens its page.
    await problem.getByRole('tab', { name: /^Context/ }).click()
    const graph = problem.getByRole('group', { name: 'What thopus knows about webshop, as a graph' })
    await graph.waitFor({ timeout: 10000 })
    await graph.getByRole('button', { name: 'Regulation gdpr', exact: true }).waitFor()
    await graph.getByRole('button', { name: 'Concept cart', exact: true }).click()
    const details = problem.getByRole('complementary', { name: 'Concept cart' })
    await details.getByText('reserves').waitFor({ timeout: 5000 })
    assert.equal(new URL(page.url()).searchParams.get('node'), 'file:cart')
    await details.getByRole('button', { name: 'orders-api', exact: true }).click()
    const unitDetails = problem.getByRole('complementary', { name: 'Part orders-api' })
    await unitDetails.getByRole('link', { name: 'Open its page' }).click()
    const unit = page.getByRole('region', { name: 'Unit orders-api', exact: true })
    await unit.waitFor({ timeout: 10000 })

    // The Unit's page links back to its node in the graph.
    await unit.getByRole('link', { name: 'See it in webshop’s context' }).click()
    await graph.getByRole('button', { name: 'Part orders-api', pressed: true }).waitFor({ timeout: 10000 })
    if (process.env.THOPUS_UI_SHOTS) {
      await page.waitForTimeout(300)
      await page.screenshot({ path: path.join(process.env.THOPUS_UI_SHOTS, 'ui-problem-context.png') })
    }
  })

  it('gives a paused Crew the patch that resumes it', async () => {
    await page.goto(`${base}/?ns=${namespace}&kind=Crew&name=storefront`)
    const crew = page.getByRole('region', { name: 'Crew storefront', exact: true })
    await crew.waitFor({ timeout: 10000 })
    assert.equal(await crew.locator('[aria-current="step"]').textContent(), 'Paused')
    assert.equal(
      await crew.locator('.command-line code').textContent(),
      `kubectl -n ${namespace} patch crews.factory.thopus.io storefront --type merge -p '{"spec":{"paused":false}}'`,
    )
  })

  it('opens a read-only page of each remaining kind', async () => {
    // Each with the tab its section is on: the first, unless it says.
    const PAGES = [
      ['Project', namespace, 'Its catalog and Git hosts', 'related'],
      ['Session', session, 'Who and when'],
      ['Standard', 'python-standard', 'Its template'],
      ['Compute', 'small', 'Its template'],
      ['Deployment', 'k8s-manifests', 'Its template'],
      ['GitProvider', 'gitea', 'Where repositories go'],
    ]
    for (const [kind, name, section, tab] of PAGES) {
      await page.goto(`${base}/?ns=${namespace}&kind=${kind}&name=${name}${tab ? `&otab=${tab}` : ''}`)
      await page.getByRole('region', { name: `${kind} ${name}`, exact: true }).waitFor({ timeout: 10000 })
      await page.getByRole('heading', { name: section }).first().waitFor({ timeout: 5000 })
      assert.match(await page.title(), new RegExp(`^${kind} ${name} · thopus$`))
      if (process.env.THOPUS_UI_SHOTS) {
        await page.waitForTimeout(300)
        await page.screenshot({
          path: path.join(process.env.THOPUS_UI_SHOTS, `ui-object-${kind.toLowerCase()}.png`),
          fullPage: true,
        })
      }
    }
  })

  it('walks from a Unit to its Standard, and up to the Project', async () => {
    await page.goto(`${base}/?ns=${namespace}&kind=Unit&name=orders-api`)
    await page.getByRole('link', { name: 'python-standard', exact: true }).click()
    const standard = page.getByRole('region', { name: 'Standard python-standard', exact: true })
    await standard.waitFor({ timeout: 10000 })
    await standard.getByRole('tab', { name: /^Related/ }).click()
    await standard.getByRole('link', { name: 'orders-api', exact: true }).waitFor({ timeout: 5000 })
    await standard.getByRole('link', { name: `Project ${namespace}` }).click()
    const project = page.getByRole('region', { name: `Project ${namespace}`, exact: true })
    await project.waitFor({ timeout: 10000 })
    await project.getByRole('tab', { name: /^Related/ }).click()
    // Its Problems are its children; a Domain of the same name is in its catalog.
    await project.locator('a[href*="kind=Problem&name=webshop"]', { hasText: /^webshop$/ }).waitFor({ timeout: 5000 })
  })

  it('shows a GitProvider’s Secret by name, and never reads a Secret', async () => {
    await page.goto(`${base}/?ns=${namespace}&kind=GitProvider&name=gitea`)
    const header = page.getByRole('region', { name: 'GitProvider gitea', exact: true })
    await header.waitFor({ timeout: 10000 })
    await page.getByText('the UI never reads Secrets').waitFor({ timeout: 5000 })
    assert.match(await page.getByRole('dialog').textContent(), /Secret gitea-credentials/)
    assert.deepEqual(
      requests.filter((u) => /secrets/i.test(u)),
      [],
      'no request for a Secret',
    )
  })

  it('says a refused read of an optional kind in its panel', async () => {
    api.refuse('standards')
    await page.goto(`${base}/?ns=${namespace}&kind=Standard&name=python-standard`)
    await page.getByText(/^Could not read standards\. The UI is not allowed/).waitFor({ timeout: 10000 })
    await page.goto(`${base}/?ns=${namespace}&kind=Project&name=${namespace}&otab=related`)
    const catalog = page.getByRole('region', { name: 'Its catalog and Git hosts' })
    await catalog.getByText(/^Could not read standards \(403\)/).waitFor({ timeout: 10000 })
    await catalog.getByRole('link', { name: 'small', exact: true }).waitFor({ timeout: 5000 })
    if (process.env.THOPUS_UI_SHOTS) {
      await page.waitForTimeout(300)
      await catalog.screenshot({ path: path.join(process.env.THOPUS_UI_SHOTS, 'ui-object-refused-read.png') })
    }
  })

  it('opens each area by its default link, and the links from before the areas', async () => {
    const LINKS = [
      ...AREAS.map(([label, area, title]) => [`?area=${area}`, area, label, title]),
      // The Story's views and the Story itself open Problems, whose pages replaced them (#505).
      ['?view=context', 'problems', 'Apps', 'Apps'],
      ['?view=containers', 'problems', 'Apps', 'Apps'],
      ['?system=webshop-core', 'problems', 'Apps', 'Apps'],
      ['?area=story', 'problems', 'Apps', 'Apps'],
      ['?view=factory', 'agents', 'Agents & models', 'Work in progress'],
      // The Factory and Work areas' addresses open the operator's homes that replaced them (#571).
      ['?area=factory', 'health', 'Health', 'Agent slots'],
      ['?area=work', 'agents', 'Agents & models', 'Work in progress'],
      ['?area=work&tab=time', 'cost', 'Cost & performance', 'Where the time goes'],
    ]
    for (const [query, area, label, title] of LINKS) {
      await page.goto(`${base}/${query}`)
      await page
        .getByRole('heading', { name: title, exact: typeof title === 'string' })
        .first()
        .waitFor({ timeout: 10000 })
      assert.equal(areaOf(), area, `${query} opens ${area}`)
      assert.equal(await currentLabel(), label, `${query} marks ${label}`)
    }
    // A Task selected in the factory view opens its page.
    await page.goto(`${base}/?view=factory&task=${namespace}/orders-api-14`)
    await page.getByRole('region', { name: 'Task orders-api-14', exact: true }).waitFor({ timeout: 10000 })
    const params = new URL(page.url()).searchParams
    assert.deepEqual(
      [params.get('area'), params.get('ns'), params.get('kind'), params.get('name'), params.get('task')],
      ['agents', namespace, 'Task', 'orders-api-14', null],
    )
    // In the drawer over Agents & models, which stays current.
    assert.equal(await currentLabel(), 'Agents & models')
  })

  it('searches the open project with ⌘K, widens with Tab, keeps the focus inside and gives it back (#494)', async () => {
    await page.goto(`${base}/?area=problems`)
    await heading('Apps').waitFor({ timeout: 10000 })
    const opener = page.getByRole('button', { name: /^Search or jump / }).first()
    await opener.focus()
    await page.keyboard.press('Control+k')
    const dialog = page.getByRole('dialog', { name: 'Search or jump' })
    await dialog.waitFor({ timeout: 5000 })
    const input = dialog.getByRole('combobox')
    assert.equal(await input.evaluate((el) => el === globalThis.document.activeElement), true)
    const groups = () => dialog.locator('.palette-group-label').allTextContents()
    assert.deepEqual((await groups()).slice(0, 2), ['Areas', 'Projects'])
    assert.ok((await groups()).includes('Actions'), 'New problem is among the Actions in a project')
    // Scoped to the project: its scope chip names it, and Tab widens it to all.
    const scope = dialog.locator('.palette-scope')
    const title = await scope.textContent()
    assert.notEqual(title, 'All projects')
    await page.keyboard.press('Tab')
    assert.equal(await scope.textContent(), 'All projects')
    assert.equal(await input.evaluate((el) => el === globalThis.document.activeElement), true)
    // Shift+Tab cycles within the palette and never leaves it.
    for (let i = 0; i < 4; i++) {
      await page.keyboard.press('Shift+Tab')
      assert.equal(await dialog.evaluate((el) => el.contains(globalThis.document.activeElement)), true)
    }
    await input.focus()
    await input.fill('zzzz-nothing')
    await dialog.getByText('No matches for “zzzz-nothing” in all projects').waitFor({ timeout: 5000 })
    await page.keyboard.press('Escape')
    await dialog.waitFor({ state: 'detached', timeout: 5000 })
    assert.equal(await opener.evaluate((el) => el === globalThis.document.activeElement), true)
    // Enter opens what it found: an area, here.
    await page.keyboard.press('Control+k')
    await page.keyboard.type('agents & models')
    await page.keyboard.press('Enter')
    await heading('Agents and their models').waitFor({ timeout: 10000 })
    assert.equal(areaOf(), 'agents')
  })

  it('opens the sidebar on a phone from the menu, goes to an area and closes it, and searches from the top bar', async () => {
    const phone = await browser.newPage({ viewport: { width: 390, height: 844 }, reducedMotion: 'reduce' })
    await phone.clock.setFixedTime(NOW)
    phone.on('pageerror', (err) => errors.push(err.message))
    try {
      await phone.goto(`${base}/?area=agents&tab=work`)
      await phone.getByRole('heading', { name: 'Work in progress', exact: true }).first().waitFor({ timeout: 10000 })
      const areas = phone.getByRole('navigation', { name: 'Areas' })
      // The sidebar hides behind the menu, and its Search or jump with it: the top bar has one.
      assert.equal(await areas.isVisible(), false)
      const search = phone.getByRole('button', { name: /^Search or jump / })
      assert.equal(await search.count(), 1)
      await search.click()
      await phone.getByRole('combobox').waitFor({ timeout: 5000 })
      await phone.keyboard.press('Escape')

      const menu = phone.getByRole('button', { name: 'Open navigation' })
      await menu.click()
      const sheet = phone.getByRole('dialog', { name: 'Navigation' })
      await sheet.waitFor({ timeout: 5000 })
      assert.equal(await menu.getAttribute('aria-expanded'), 'true')
      await sheet.getByRole('link', { name: 'Apps', exact: true }).click()
      await phone.getByRole('heading', { name: 'Apps', exact: true }).first().waitFor({ timeout: 10000 })
      await sheet.waitFor({ state: 'detached', timeout: 5000 })
      assert.equal(new URL(phone.url()).searchParams.get('area'), 'problems')

      // Esc closes it too, and gives the focus back to the menu button.
      await menu.click()
      await sheet.waitFor({ timeout: 5000 })
      await phone.keyboard.press('Escape')
      await sheet.waitFor({ state: 'detached', timeout: 5000 })
      assert.equal(await menu.evaluate((el) => el === globalThis.document.activeElement), true)
    } finally {
      await phone.close()
    }
  })

  it('picks each role and lands on its home, kept across a reload (#567)', async () => {
    const context = await browser.newContext({ viewport: { width: 1440, height: 900 }, reducedMotion: 'reduce' })
    const roles = await context.newPage()
    await roles.clock.setFixedTime(NOW)
    roles.on('pageerror', (err) => errors.push(err.message))
    const marked = () =>
      roles.getByRole('navigation', { name: 'Areas' }).locator('[aria-current="page"] .nav-label').textContent()
    const homeOf = () => new URL(roles.url()).searchParams
    try {
      // The first visit asks which role, once.
      await roles.goto(`${base}/`)
      const question = roles.getByRole('region', { name: 'What do you come to thopus for?' })
      await question.waitFor({ timeout: 10000 })
      await question.getByRole('button', { name: /^Idea owner/ }).click()
      await roles.getByRole('heading', { name: 'My apps', exact: true }).first().waitFor({ timeout: 10000 })
      assert.equal(homeOf().get('area'), 'problems')
      assert.equal(await marked(), 'My apps')
      assert.equal(await question.count(), 0)
      assert.match(await roles.title(), /^My apps · thopus$/)

      // A reload keeps the role, and opens on its home without asking again.
      await roles.goto(`${base}/`)
      await roles.getByRole('heading', { name: 'My apps', exact: true }).first().waitFor({ timeout: 10000 })
      // The home shows at once; the address names it once the server has said who is signed in (#933).
      await roles.waitForURL(/[?&]area=problems/, { timeout: 10000 })
      assert.equal(await question.count(), 0)

      // The switcher at the top of the sidebar picks the others.
      const homes = [
        ['Approver', 'decisions', null, 'Decisions', 'Decisions'],
        ['Operator', 'health', null, 'Agent slots', 'Health'],
      ]
      for (const [role, area, tab, title, place] of homes) {
        await roles.getByRole('button', { name: /^Role / }).click()
        await roles.getByRole('menuitemradio', { name: new RegExp(`^${role}`) }).click()
        await roles.getByRole('heading', { name: title, exact: true }).first().waitFor({ timeout: 10000 })
        assert.equal(homeOf().get('area'), area)
        assert.equal(homeOf().get('tab'), tab)
        assert.equal(await marked(), place)
      }

      // The operator's other places are areas of their own (#571).
      const nav = roles.getByRole('navigation', { name: 'Areas' })
      await nav.getByRole('link', { name: 'Cost & performance' }).click()
      await roles.waitForURL(/area=cost/, { timeout: 10000 })
      await roles.getByRole('heading', { name: 'Where the time goes', exact: true }).waitFor({ timeout: 10000 })
      assert.equal(await marked(), 'Cost & performance')
      assert.equal(await nav.getByRole('link', { name: 'Kubernetes' }).count(), 0)

      // Advanced mode, in Account settings, adds Advanced ▸ Kubernetes.
      await roles.getByRole('link', { name: /Account settings$/ }).click()
      await roles.getByRole('button', { name: 'Turn on Advanced mode' }).click()
      await nav.getByRole('link', { name: 'Kubernetes' }).click()
      await roles.getByRole('heading', { name: /^Kubernetes objects of / }).waitFor({ timeout: 10000 })
      assert.equal(homeOf().get('area'), 'kubernetes')
      assert.equal(await roles.evaluate(() => globalThis.document.documentElement.dataset.advanced), 'on')
    } finally {
      await context.close()
    }
  })

  for (const width of [1440, 390])
    it(`opens Settings and Account settings from every area at ${width} px (#933)`, async () => {
      const context = await browser.newContext({ viewport: { width, height: 844 }, reducedMotion: 'reduce' })
      const tab = await context.newPage()
      await tab.clock.setFixedTime(NOW)
      tab.on('pageerror', (err) => errors.push(err.message))
      const title = (name) => tab.getByRole('heading', { name, exact: true, level: 1 })
      const at = () => new URL(tab.url()).searchParams.get('area')
      try {
        for (const area of [...AREAS.map((a) => a[1]), 'account']) {
          await tab.goto(`${base}/?area=${area}`)
          await tab.getByRole('link', { name: /Account settings$/ }).click()
          await title('Account settings').waitFor({ timeout: 10000 })
          assert.equal(at(), 'account', `from ${area}`)
          await tab.goto(`${base}/?area=${area}`)
          if (width < 768) await tab.getByRole('button', { name: 'Open navigation' }).click()
          await tab
            .getByRole('navigation', { name: 'Areas' })
            .getByRole('link', { name: 'Settings', exact: true })
            .click()
          await title('Settings').waitFor({ timeout: 10000 })
          assert.equal(at(), 'settings', `from ${area}`)
          // Nothing is wider than the window, so only the list of sections scrolls sideways.
          const wide = await tab.evaluate(() => globalThis.document.documentElement.scrollWidth - globalThis.innerWidth)
          assert.ok(wide <= 0, `${wide}px wider than the window`)
        }
      } finally {
        await context.close()
      }
    })

  it('lands a signed-in person on Set up while something is missing, takes the key, and says less is left (#933)', async () => {
    const context = await browser.newContext({ viewport: { width: 1440, height: 900 }, reducedMotion: 'reduce' })
    const tab = await context.newPage()
    await tab.clock.setFixedTime(NOW)
    // The fixture's person has an AI of their own that plans (#962): without it something is missing.
    const own = api.get('agents', 'my-ai')
    api.remove('agents', 'my-ai')
    // A key made here, so none stands in a file.
    const typed = globalThis.crypto.randomUUID()
    const secret = { name: 'claude-credentials', exists: true, keys: [] }
    const sent = []
    await tab.route('**/ui/session', (route) =>
      route.fulfill({
        json: {
          actions: true,
          mode: 'oidc',
          user: { name: 'oidc:ada@example.com', groups: [] },
          login: '/ui/login',
          logout: '/ui/logout',
          credentials: [secret.name],
        },
      }),
    )
    await tab.route('**/ui/credentials**', async (route) => {
      if (route.request().method() === 'GET')
        return route.fulfill({ json: { namespace: 'thopus-system', secrets: [secret] } })
      sent.push(route.request().postData())
      secret.keys = [
        { key: 'CLAUDE_CODE_OAUTH_TOKEN', setAt: new Date(NOW).toISOString(), setBy: 'oidc:ada@example.com' },
      ]
      return route.fulfill({ json: secret })
    })
    try {
      await tab.goto(`${base}/`)
      await tab.getByRole('heading', { name: '1 step to your first real app' }).waitFor({ timeout: 10000 })
      assert.equal(new URL(tab.url()).searchParams.get('area'), 'settings')
      // A home says the same in a line, and leads back.
      await tab.goto(`${base}/?area=problems`)
      const line = tab.getByRole('region', { name: 'Set up' })
      await line.getByText('1 step to your first real app.').waitFor({ timeout: 10000 })
      await line.getByRole('link', { name: 'See what is missing' }).click()
      await tab.getByRole('link', { name: /^Add a key.*Give thopus an AI/ }).click()
      await tab.getByRole('button', { name: 'Add the Claude subscription key' }).click()
      await tab.getByLabel('New key').fill(typed)
      await tab.getByRole('button', { name: 'Set key' }).click()
      await tab.getByText('The Claude subscription key is set.').waitFor({ timeout: 10000 })
      assert.equal(sent.length, 1)
      assert.ok(sent[0].includes(typed), 'the key was sent')
      await tab
        .getByRole('row', { name: /Claude subscription/ })
        .getByText('you', { exact: true })
        .waitFor()
      await tab.getByRole('link', { name: 'Set up', exact: true }).click()
      await tab.getByRole('heading', { name: 'Ready for real apps' }).waitFor({ timeout: 10000 })
      await tab.goto(`${base}/`)
      await tab.locator('.decision').first().waitFor({ timeout: 10000 })
      assert.equal(await line.count(), 0)
    } finally {
      api.add('agents', own)
      await context.close()
    }
  })

  it('leads the old address of the model keys to Settings (#933)', async () => {
    await page.goto(`${base}/?area=agents&tab=keys`)
    await page.getByRole('heading', { name: 'Model keys', exact: true }).waitFor({ timeout: 10000 })
    assert.equal(areaOf(), 'settings')
  })

  it('raises no page error', () => {
    assert.deepEqual(errors, [])
  })
})
