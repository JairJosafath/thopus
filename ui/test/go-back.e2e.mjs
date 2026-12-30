// End-to-end check of going back to a version (#994) with the built page and the server's own writes: a bad
// version in production, back to the one before in one write, the app that says so, and new versions followed
// again, where production asks for a yes; and a page that somebody else's change made old.
//
// Needs a build and Chromium:  npm run test:e2e
// THOPUS_UI_SHOTS=DIR also saves pictures in DIR, at 1440 and 390 px, light and dark.

import { AxeBuilder } from '@axe-core/playwright'
import assert from 'node:assert/strict'
import path from 'node:path'
import { after, afterEach, before, beforeEach, describe, it } from 'node:test'
import { fileURLToPath } from 'node:url'
import { launchChromium } from '../scripts/browser.mjs'
import { createServer, resolveUpstream } from '../server.mjs'
import { listen } from './fakeApi.mjs'
import { fixtureApi } from './fixture.mjs'

const dist = path.join(path.dirname(fileURLToPath(import.meta.url)), '..', 'dist')
const NS = 'webshop'
const WCAG = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa']
const SHOTS = process.env.THOPUS_UI_SHOTS
const PART = `project=${NS}&ns=${NS}&kind=Unit&name=orders-api`
const APP = `project=${NS}&ns=${NS}&kind=Problem&name=webshop`
const bad = 'v0.4.0'
const good = 'v0.3.1'

describe('Going back (#994)', () => {
  let api
  let ui
  let base
  let browser
  const errors = []

  before(async () => {
    browser = await launchChromium()
  })
  beforeEach(async () => {
    // orders-api runs the bad version in both places, each in a cluster.
    api = (
      await fixtureApi(Date.now(), (data) => {
        const staging = data.deployTargets.find((t) => t.metadata.name === 'staging')
        const cluster = (name, tier) => ({
          ...structuredClone(staging),
          metadata: { ...staging.metadata, name, uid: `${name}-uid` },
          spec: { argoCD: { namespace: `argocd-${name}`, destination: { namespace: `shop-${name}` } }, tier },
        })
        data.deployTargets = [cluster('staging', 'development'), cluster('prod', 'production')]
        const unit = data.units.find((u) => u.metadata.name === 'orders-api')
        unit.spec.deploy = [{ target: 'staging' }, { target: 'prod', after: 'staging', approved: bad }]
        unit.status.newestRelease = bad
        const since = new Date(Date.now() - 600000).toISOString()
        const runs = (target, health) => ({
          target,
          version: bad,
          wantedVersion: bad,
          before: [good, 'v0.3.0', 'v0.2.0'],
          phase: 'Deployed',
          health,
          reason: 'Deployed',
          message: `${target} runs ${bad}`,
          since,
        })
        unit.status.deploys = [runs('staging', 'Healthy'), runs('prod', 'Degraded')]
      })
    ).api
    ui = createServer({
      distDir: dist,
      upstream: resolveUpstream({ K8S_API: await listen(api.server) }),
      log: () => {},
      actions: 'service-account',
    })
    base = await listen(ui)
  })
  const close = async (server) => {
    server?.closeAllConnections()
    await new Promise((r) => (server ? server.close(r) : r()))
  }
  afterEach(async () => {
    for (const context of browser.contexts()) await context.close()
    await close(ui)
    await close(api.server)
    assert.deepEqual(errors.splice(0), [])
  })
  after(async () => browser?.close())

  async function open(query, options = {}) {
    const context = await browser.newContext({
      viewport: { width: 1440, height: 1000 },
      reducedMotion: 'reduce',
      ...options,
    })
    await context.addInitScript(() => globalThis.localStorage.setItem('thopus.role', 'owner'))
    const page = await context.newPage()
    page.setDefaultTimeout(10000)
    page.on('pageerror', (err) => errors.push(err.message))
    await page.goto(`${base}/?${query}`)
    return page
  }
  const place = (page, name) =>
    page.locator('li.deploy').filter({ has: page.locator('.deploy-head', { hasText: name }) })
  const button = (within, name) => within.getByRole('button', { name })
  const entries = () => api.get('units', 'orders-api').spec.deploy
  /** What the operator reports once prod runs `version`. */
  function arrived(version, before) {
    const unit = structuredClone(api.get('units', 'orders-api'))
    const prod = unit.status.deploys[1]
    Object.assign(prod, { version, wantedVersion: version, before, health: 'Healthy', message: `prod runs ${version}` })
    api.modify('units', unit)
  }

  it('goes back in production with one write, says so on the app, and follows new versions again', async () => {
    const page = await open(PART)
    const prod = place(page, 'prod')
    await button(prod, `Go back to ${good}`).click()
    await prod.getByText('The data is not put back.').waitFor()
    assert.equal(api.writes.length, 0)
    await button(prod, `Go back to ${good}`).click()
    await prod
      .getByRole('status')
      .filter({ hasText: `Saved: prod goes to ${good}.` })
      .waitFor()
    assert.equal(api.writes.length, 1)
    assert.deepEqual(entries(), [
      { target: 'staging' },
      { target: 'prod', after: 'staging', approved: good, version: good },
    ])
    arrived(good, [bad, 'v0.3.0', 'v0.2.0'])
    await prod.getByText(`Kept on ${good}.`).waitFor()

    await page.goto(`${base}/?${APP}`)
    await page.getByText(`On prod it is kept on ${good}: newer versions wait.`).waitFor()
    await page.goto(`${base}/?${APP}&otab=settings`)
    await page.getByText(`is kept on ${good} in prod: newer versions wait.`).waitFor()
    await page.getByRole('link', { name: 'Change that on its page' }).click()

    await button(prod, 'Follow new versions again').click()
    await prod.getByText(`${bad}, the newest version, then waits for your yes.`).waitFor()
    await button(prod, 'Follow new versions').click()
    await prod.getByRole('status').filter({ hasText: 'prod follows new versions again' }).waitFor()
    // The approval stays with the older version, so the newest is asked about.
    assert.deepEqual(entries()[1], { target: 'prod', after: 'staging', approved: good })
  })

  it('saves nothing over what somebody else changed, and looks again', async () => {
    const page = await open(PART)
    const prod = place(page, 'prod')
    await button(prod, `Go back to ${good}`).click()
    const unit = structuredClone(api.get('units', 'orders-api'))
    unit.spec.deploy[1].approved = 'v0.5.0'
    api.modify('units', unit)
    await prod.getByText('v0.5.0').waitFor()
    await button(prod, `Go back to ${good}`).click()
    await prod.getByText('Somebody changed where this goes meanwhile').waitFor()
    assert.equal(entries()[1].approved, 'v0.5.0')
    await button(prod, 'Look again').click()
    await button(prod, `Go back to ${good}`).click()
    await prod.getByRole('status').waitFor()
    assert.equal(entries()[1].version, good)
  })

  for (const theme of ['light', 'dark'])
    for (const [width, height] of [
      [1440, 1000],
      [390, 844],
    ])
      it(`fits and passes axe at ${width} px, ${theme}`, async () => {
        const page = await open(PART, {
          viewport: { width, height },
          colorScheme: theme,
          deviceScaleFactor: SHOTS ? 2 : 1,
        })
        const prod = place(page, 'prod')
        const look = async (name, what = prod) => {
          const wide = await page.evaluate(() => globalThis.document.documentElement.scrollWidth)
          assert.ok(wide <= width, `${name} is ${wide} px wide`)
          const { violations } = await new AxeBuilder({ page }).withTags(WCAG).analyze()
          assert.deepEqual(
            violations.map((v) => `${v.id}: ${v.nodes[0].html}`),
            [],
            name,
          )
          if (SHOTS) await what.screenshot({ path: path.join(SHOTS, `back-${name}-${width}-${theme}.png`) })
        }
        await button(prod, `Go back to ${good}`).click()
        await look('form')
        await prod.getByLabel('Version').selectOption('another one…')
        await prod.getByLabel('Which one').fill('v0.9.0')
        await prod.getByText('is newer than what ran there').waitFor()
        await look('typed')
        await prod.getByLabel('Which one').fill('v0.1.0')
        await button(prod, 'Go back to v0.1.0').click()
        await prod.getByRole('status').waitFor()
        arrived('v0.1.0', [bad, good])
        await prod.getByText('Kept on v0.1.0.').waitFor()
        await look('kept')
        await button(prod, 'Follow new versions again').click()
        await look('follow')
        await page.goto(`${base}/?${APP}&otab=settings`)
        await page.getByText('Orders API is kept on v0.1.0').waitFor()
        await look('app', page.locator('section.where-it-goes'))
      })
})
