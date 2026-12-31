// End-to-end check of what a part promises (#994) with the built page and the server's own writes: the form on the
// part's page is there only for a stack that reads it, one save sends only what changed and only fields the CRD has,
// a value written by hand stays, and somebody else's change is not undone.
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
const WCAG = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa']
const SHOTS = process.env.THOPUS_UI_SHOTS
const PART = `project=${NS}&ns=${NS}&kind=Unit&name=orders-api`
const RENDERED = {
  backups: { retentionDays: 35, copyToRegion: '' },
  recovery: { rpo: '90m', rto: '4h' },
  alerts: { email: '' },
}

describe('What a part promises (#994)', () => {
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
    // Orders API is on a stack that reads it, with one promise that somebody wrote by hand.
    api = (
      await fixtureApi(Date.now(), (data) => {
        const unit = data.units.find((u) => u.metadata.name === 'orders-api')
        unit.spec.operations = { recovery: { rpo: '90m' } }
        unit.status.operations = structuredClone(RENDERED)
        delete unit.status.operationsUpdate
        unit.status.conditions = [
          ...(unit.status.conditions ?? []).filter((c) => c.type !== 'OperationsApplied'),
          { type: 'OperationsApplied', status: 'True', reason: 'UpToDate', message: '' },
        ]
      })
    ).api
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
      body: JSON.stringify({ code, password: randomBytes(18).toString('base64url') }),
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

  async function open(query, options = {}) {
    const context = await browser.newContext({
      viewport: { width: 1440, height: 1000 },
      reducedMotion: 'reduce',
      ...options,
    })
    await context.addInitScript((token) => {
      globalThis.localStorage.setItem('thopus.role', 'owner')
      globalThis.sessionStorage.setItem('thopus.session', token)
    }, session)
    const page = await context.newPage()
    page.setDefaultTimeout(10000)
    page.on('pageerror', (err) => errors.push(err.message))
    await page.goto(`${base}/?${query}`)
    return page
  }
  const panel = (page) => page.locator('section[aria-labelledby=unit-operations]')
  const button = (page, name) => panel(page).getByRole('button', { name })
  const operations = () => api.get('units', 'orders-api').spec.operations
  const change = (fn) => {
    const unit = structuredClone(api.get('units', 'orders-api'))
    fn(unit)
    api.modify('units', unit)
  }

  it('saves only what changed, keeps what was written by hand, and says when it counts', async () => {
    const page = await open(PART)
    await button(page, 'Change what it promises').click()
    const lost = page.getByLabel('How much data may be lost')
    assert.equal(await lost.inputValue(), '90m')
    await page.getByLabel('Who is told').fill('ops@example.com')
    await page.getByLabel('How long daily backups are kept').selectOption({ label: '90 days' })
    await panel(page).getByText('It doesn’t count at once.').waitFor()
    api.writes.length = 0
    await button(page, 'Save').click()
    await panel(page).getByRole('status').filter({ hasText: 'Saved.' }).waitFor()
    assert.deepEqual(operations(), {
      recovery: { rpo: '90m' },
      alerts: { email: 'ops@example.com' },
      backups: { retentionDays: 90 },
    })
    assert.equal(api.writes.length, 1)
    await panel(page).getByText('Asked for, and not in the code yet: ops@example.com').waitFor()
  })

  it('isn’t there for a stack that doesn’t read it', async () => {
    change((unit) => {
      delete unit.spec.operations
      delete unit.status.operations
    })
    const page = await open(PART)
    await page.getByRole('heading', { name: 'orders-api' }).waitFor()
    await page
      .getByRole('button', { name: 'Choose where it goes' })
      .or(page.getByRole('button', { name: 'Send it somewhere else' }))
      .waitFor()
    assert.equal(await panel(page).count(), 0)
  })

  it('doesn’t undo what somebody else saved meanwhile', async () => {
    const page = await open(PART)
    await button(page, 'Change what it promises').click()
    change((unit) => (unit.spec.operations.recovery = { rpo: '5m', rto: '2h' }))
    await page.getByLabel('How much data may be lost').selectOption({ label: '1 day' })
    await button(page, 'Save').click()
    await panel(page).getByText('nothing was saved').first().waitFor()
    assert.deepEqual(operations().recovery, { rpo: '5m', rto: '2h' })
    await button(page, 'Look again').click()
    assert.equal(await page.getByLabel('How much data may be lost').inputValue(), '5m')
    // Another promise than the one they changed is saved beside theirs.
    await page.getByLabel('Who is told').fill('ops@example.com')
    change((unit) => (unit.spec.operations.recovery.rto = '8h'))
    await button(page, 'Save').click()
    await panel(page).getByRole('status').waitFor()
    assert.deepEqual(operations(), { recovery: { rpo: '5m', rto: '8h' }, alerts: { email: 'ops@example.com' } })
  })

  it('takes no change of a part being removed', async () => {
    change((unit) => (unit.metadata.deletionTimestamp = new Date().toISOString()))
    const page = await open(PART)
    await panel(page).getByText('This part is being removed').waitFor()
    assert.equal(await button(page, 'Change what it promises').count(), 0)
  })

  for (const theme of ['light', 'dark'])
    for (const [width, height] of [
      [1440, 1000],
      [390, 844],
    ])
      it(`fits and passes axe at ${width} px, ${theme}`, async () => {
        const page = await open(PART, {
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
          if (SHOTS) {
            await panel(page).evaluate((el) => {
              el.style.scrollMarginTop = '110px' // below the page's tabs
              el.scrollIntoView({ block: 'start' })
            })
            await page.screenshot({ path: path.join(SHOTS, `promises-${name}-${width}-${theme}.png`) })
          }
        }
        await button(page, 'Change what it promises').waitFor()
        await look('now')
        await button(page, 'Change what it promises').click()
        await page.getByLabel('Copy them').fill('Frankfurt')
        await look('form')
        await page.getByLabel('Copy them').fill('')
        await page.getByLabel('Who is told').fill('ops@example.com')
        await button(page, 'Save').click()
        await panel(page).getByRole('status').waitFor()
        await look('saved')
        change((unit) => {
          unit.status.conditions.find((c) => c.type === 'OperationsApplied').status = 'False'
          unit.status.conditions.find((c) => c.type === 'OperationsApplied').reason = 'ChecksFailed'
          unit.status.operationsUpdate = {
            operations: { ...RENDERED, alerts: { email: 'ops@example.com' } },
            pullRequest: 41,
            pullRequestURL: 'https://gitea.example.com/webshop/webshop/pulls/41',
          }
        })
        await panel(page).getByText('The checks of the change failed').waitFor()
        await look('failed')
      })
})
