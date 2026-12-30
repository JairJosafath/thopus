// End-to-end check of where an app goes (#994) with the built page and the server's own writes: from an
// environment added in Settings to an app whose parts go to staging and then production in one click, as the
// person signed in; a part that can't go there, named; a list of one's own on a part; and what a part taken
// out leaves running.
//
// Needs a build and Chromium:  npm run test:e2e
// THOPUS_UI_SHOTS=DIR also saves pictures in DIR, at 1440 and 390 px, light and dark.

import { AxeBuilder } from '@axe-core/playwright'
import assert from 'node:assert/strict'
import { randomBytes } from 'node:crypto'
import path from 'node:path'
import { after, afterEach, before, beforeEach, describe, it } from 'node:test'
import { fileURLToPath } from 'node:url'
import { SECRET } from '../account.mjs'
import { launchChromium } from '../scripts/browser.mjs'
import { createServer, resolveUpstream } from '../server.mjs'
import { listen } from './fakeApi.mjs'
import { fixtureApi } from './fixture.mjs'

const dist = path.join(path.dirname(fileURLToPath(import.meta.url)), '..', 'dist')
const NS = 'webshop'
const HOME = 'thopus-system'
const OWNER = 'thopus:owner'
const WCAG = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa']
const SHOTS = process.env.THOPUS_UI_SHOTS
const made = () => randomBytes(18).toString('base64url')
const both = [{ target: 'staging' }, { target: 'prod', after: 'staging' }]
const APP = `project=${NS}&ns=${NS}&kind=Problem&name=webshop&otab=settings`

describe('Where an app goes (#994)', () => {
  let api
  let ui
  let base
  let browser
  let session
  const errors = []

  before(async () => {
    browser = await launchChromium()
  })
  beforeEach(async () => {
    // Nothing of the app ships yet, and only staging is there: it runs in a cluster, so not every part can go.
    api = (
      await fixtureApi(Date.now(), (data) => {
        for (const u of data.units) {
          delete u.spec.deploy
          if (u.status) delete u.status.deploys
        }
        data.deployTargets = data.deployTargets.filter((t) => t.metadata.name === 'staging')
      })
    ).api
    api.grantSettings(OWNER)
    api.addSecret(HOME, SECRET)
    ui = createServer({
      distDir: dist,
      upstream: resolveUpstream({ K8S_API: await listen(api.server) }),
      log: () => {},
      actions: 'account',
      account: { namespace: HOME },
    })
    base = (await listen(ui)).replace('127.0.0.1', 'localhost')
    await fetch(`${base}/ui/session`)
    const code = Buffer.from(api.secrets.get(`${HOME}/${SECRET}`).data['setup-code'], 'base64').toString()
    const res = await fetch(`${base}/ui/account/claim`, {
      method: 'POST',
      headers: { 'content-type': 'application/json' },
      body: JSON.stringify({ code, password: made() }),
    })
    session = (await res.json()).token
    assert.ok(session)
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

  async function open(query, { role = 'operator', ...options } = {}) {
    const context = await browser.newContext({
      viewport: { width: 1440, height: 1000 },
      reducedMotion: 'reduce',
      ...options,
    })
    await context.addInitScript(
      ([token, as]) => {
        globalThis.localStorage.setItem('thopus.role', as)
        globalThis.sessionStorage.setItem('thopus.session', token)
      },
      [session, role],
    )
    const page = await context.newPage()
    page.setDefaultTimeout(10000)
    page.on('pageerror', (err) => errors.push(err.message))
    await page.goto(`${base}/?${query}`)
    return page
  }
  const button = (page, name) => page.getByRole('button', { name })
  const section = (page) => page.locator('section.where-it-goes')
  const deploys = () =>
    Object.fromEntries(
      ['orders-api', 'storefront', 'payments-worker', 'catalog-api'].map((n) => [n, api.get('units', n).spec.deploy]),
    )
  /** The project's environments as a test wants them. */
  function environments({ cluster = false } = {}) {
    const staging = structuredClone(api.get('deploytargets', 'staging'))
    const prod = structuredClone(staging)
    prod.metadata = { ...prod.metadata, name: 'prod', uid: 'prod-uid' }
    prod.spec = { ...prod.spec, github: { repository: 'webshop-co/shop' }, tier: 'production' }
    if (cluster) {
      delete staging.spec.github
      staging.spec.argoCD = { destination: { namespace: 'shop-staging' } }
      api.modify('deploytargets', staging)
    }
    api.add('deploytargets', prod)
  }

  it('leads from an environment added in Settings to the app, whose parts go there in one click', async () => {
    const page = await open('area=settings&tab=environments')
    await button(page, 'Add an environment').click()
    await page.getByLabel('Repository').fill('webshop-co/shop')
    await page.getByLabel('Its name here').fill('prod')
    await page.getByLabel('What it is for').selectOption('production')
    await page.getByLabel('Token', { exact: true }).fill(made())
    await button(page, 'Add').last().click()
    await page.getByRole('status').filter({ hasText: 'until you choose it for an app' }).waitFor()
    const idle = page.locator('.settings-idle')
    await idle.filter({ hasText: 'Nothing goes to staging and prod yet.' }).waitFor()
    await idle.getByRole('link', { name: 'Webshop' }).click()

    api.writes.length = 0
    await button(page, 'Send it to staging, then prod').click()
    await section(page).getByRole('status').filter({ hasText: 'Saved: staging, then prod.' }).waitFor()
    assert.deepEqual(Object.values(deploys()), [both, both, both, both])
    const units = api.writes.filter((w) => w.path.includes('/units/'))
    assert.deepEqual(
      units.map((w) => Boolean(w.dryRun)),
      [true, true, true, true, false, false, false, false],
    )
    assert.ok(units.every((w) => w.as === OWNER))
    await button(page, 'Change where it goes').waitFor()
  })

  it('names the parts that can’t go there, sends the others, and turns releases on', async () => {
    environments({ cluster: true })
    const page = await open(APP)
    const where = section(page)
    await where.getByText('can’t go to staging: it isn’t made to run in a cluster').first().waitFor()
    await button(page, 'Send it to staging, then prod').click()
    await where.getByRole('status').filter({ hasText: 'Saved' }).waitFor()
    // Neither reaches production past a staging it can't go to.
    assert.deepEqual(deploys(), {
      'orders-api': both,
      storefront: undefined,
      'payments-worker': both,
      'catalog-api': undefined,
    })
    assert.ok(!(await button(page, 'Send it the same way').count()))
  })

  it('sends one part somewhere else, keeps what a person approved, and the app names it', async () => {
    environments()
    for (const name of ['orders-api', 'storefront', 'payments-worker', 'catalog-api']) {
      const unit = structuredClone(api.get('units', name))
      unit.spec.deploy = [{ target: 'staging' }, { target: 'prod', after: 'staging', approved: 'v0.1.0' }]
      unit.status = { ...unit.status, deploys: [{ target: 'staging', version: 'v0.2.0', phase: 'Deployed' }] }
      api.modify('units', unit)
    }
    const page = await open(`project=${NS}&ns=${NS}&kind=Unit&name=orders-api`)
    await button(page, 'Send it somewhere else').click()
    await page.getByLabel('Choose the places').check()
    await button(page, 'Take out staging').click()
    await page.getByText('What is there stays: Orders API v0.2.0.').waitFor()
    await button(page, 'Save').click()
    await page.getByRole('status').filter({ hasText: 'Saved: prod.' }).waitFor()
    assert.deepEqual(deploys()['orders-api'], [{ target: 'prod', approved: 'v0.1.0' }])
    await page.goto(`${base}/?${APP}`)
    await section(page).getByText('goes its own way: prod').waitFor()
    await button(page, /^Send it the same way.*Orders API$/).click()
    await section(page).getByRole('status').waitFor()
    assert.deepEqual(deploys()['orders-api'], [both[0], { ...both[1], approved: 'v0.1.0' }])
  })

  for (const theme of ['light', 'dark'])
    for (const [width, height] of [
      [1440, 1000],
      [390, 844],
    ])
      it(`fits and passes axe at ${width} px, ${theme}`, async () => {
        environments({ cluster: true })
        const page = await open(APP, {
          role: 'owner',
          viewport: { width, height: SHOTS ? 1300 : height },
          colorScheme: theme,
          deviceScaleFactor: SHOTS ? 2 : 1,
        })
        const look = async (name) => {
          const wide = await page.evaluate(() => globalThis.document.documentElement.scrollWidth)
          assert.ok(wide <= width, `${name} is ${wide} px wide`)
          const { violations } = await new AxeBuilder({ page }).withTags(WCAG).analyze()
          assert.deepEqual(
            violations.map((v) => `${v.id}: ${v.nodes[0].html}`),
            [],
            name,
          )
          if (SHOTS) await page.screenshot({ path: path.join(SHOTS, `goes-${name}-${width}-${theme}.png`) })
        }
        await button(page, 'Send it to staging, then prod').waitFor()
        await look('nowhere')
        await page.goto(`${base}/?area=settings&tab=environments`)
        await page.locator('.settings-idle').waitFor()
        await look('settings')
        await page.goto(`${base}/?${APP}`)
        await button(page, 'Choose where it goes').click()
        await look('form')
        await page.getByLabel('Choose the places').check()
        await button(page, 'Add a place').click()
        await button(page, 'Add a place').click()
        await look('choose')
        await button(page, 'Save').click()
        await section(page).getByRole('status').waitFor()
        await look('saved')
        await page.goto(`${base}/?project=${NS}&ns=${NS}&kind=Unit&name=storefront`)
        await button(page, 'Choose where it goes').scrollIntoViewIfNeeded()
        await look('part')
      })
})
