// End-to-end check of removing an app and a whole project (#994) with the built page and the server's own writes,
// which the fake API holds to the policies: the name typed, what is said before the button, the order for a project
// and its progress over a reload, a Git host that doesn't answer, what was made meanwhile, and what who may not
// remove sees. The test does the operator's part.
//
// Needs a build and Chromium:  npm run test:e2e
// THOPUS_UI_SHOTS=DIR also saves pictures of each step in DIR, at 1440 and 390 px, light and dark.

import { AxeBuilder } from '@axe-core/playwright'
import assert from 'node:assert/strict'
import { randomBytes } from 'node:crypto'
import path from 'node:path'
import { after, afterEach, before, beforeEach, describe, it } from 'node:test'
import { fileURLToPath } from 'node:url'
import { SECRET } from '../account.mjs'
import { launchChromium } from '../scripts/browser.mjs'
import { createServer, resolveUpstream } from '../server.mjs'
import { fakeApi, listen } from './fakeApi.mjs'

const dist = path.join(path.dirname(fileURLToPath(import.meta.url)), '..', 'dist')
const HOME = 'thopus-system'
const OWNER = 'thopus:owner'
const WCAG = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa']
const SHOTS = process.env.THOPUS_UI_SHOTS
const F = (name) => `factory.thopus.io/${name}`
/** Words of the cluster that no page says outside Advanced. */
const CLUSTER = /namespace|kubectl|finalizer|deletionTimestamp|custom resource|\bProblem\b|\bUnits?\b|GitProvider/

describe('removing an app and a project (#994)', () => {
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
    api = fakeApi(HOME)
    api.grantSettings(OWNER)
    api.addSecret(HOME, SECRET)
    ui = createServer({
      distDir: dist,
      upstream: resolveUpstream({ K8S_API: await listen(api.server) }),
      log: () => undefined,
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
    seed()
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

  const add = (plural, namespace, name, spec = {}, more = {}, status = {}) =>
    api.add(plural, {
      metadata: { name, namespace, uid: `${namespace}-${name}`, creationTimestamp: '2026-07-01T10:00:00Z', ...more },
      spec,
      status,
    })
  const granted = {
    type: 'SettingsGranted',
    status: 'True',
    message: `User ${OWNER} may change this project's settings`,
  }
  const started = { type: 'Started', status: 'True', reason: 'Started', message: '' }

  /** A project made in the UI, with an app of two parts, and one of the install. */
  function seed() {
    api.addSpace('shop', { labels: { [F('made-in')]: 'ui' }, open: true })
    add(
      'projects',
      'shop',
      'shop',
      { displayName: 'The shop', starter: 'Default' },
      {},
      { conditions: [granted, started] },
    )
    add('projects', 'webshop', 'webshop', { displayName: 'Webshop' }, {}, { conditions: [granted] })
    add('gitproviders', 'shop', 'gitea', {
      provider: 'gitea',
      url: 'http://gitea-http.gitea.svc.cluster.local:3000',
      owner: 'shop',
    })
    const planned = { phase: 'Planned', round: 2 }
    add(
      'problems',
      'shop',
      'tools',
      { displayName: 'Tool library', idea: 'Neighbours lend each other tools.' },
      {},
      planned,
    )
    const its = { ownerReferences: [{ uid: 'shop-tools' }], finalizers: [F('unit-agents')] }
    const part = { problemRef: { name: 'tools' } }
    add('units', 'shop', 'tools-api', { ...part, displayName: 'Lending API' }, its, { phase: 'Ready' })
    add('units', 'shop', 'tools-web', { ...part, displayName: 'Website' }, its, { phase: 'Ready' })
    add('tasks', 'shop', 'late-tools', { unitRef: { name: 'tools-api' }, issue: 4 }, {}, { phase: 'Working' })
  }

  async function open(address, { signedIn = true, advanced, ...options } = {}) {
    const context = await browser.newContext({
      viewport: { width: 1440, height: 1000 },
      reducedMotion: 'reduce',
      ...options,
    })
    await context.addInitScript(
      ([token, on]) => {
        globalThis.localStorage.setItem('thopus.role', 'owner')
        if (on) globalThis.localStorage.setItem('thopus.advanced', 'on')
        if (token) globalThis.sessionStorage.setItem('thopus.session', token)
      },
      [signedIn && session, advanced],
    )
    const page = await context.newPage()
    page.setDefaultTimeout(10000)
    page.on('pageerror', (err) => errors.push(err.message))
    await page.goto(`${base}${address}`)
    return page
  }
  const APP = '/?project=shop&area=problems&kind=Problem&ns=shop&name=tools&full=1&otab=settings'
  const SECTION = '/?area=settings&tab=projects&project=shop'
  const button = (page, name) => page.getByRole('button', { name })
  const row = (page, name) => page.getByRole('row', { name })
  const send = (page) =>
    page
      .locator('.settings-body form')
      .getByRole('button', { name: /^Remove/ })
      .click()
  const text = (page, words) => page.getByText(words).first().waitFor()
  const until = async (what) => {
    for (let i = 0; i < 200 && !what(); i++) await new Promise((r) => setTimeout(r, 50))
    assert.ok(what())
  }
  const deleted = () => api.writes.filter((w) => w.method === 'DELETE' && !w.body.dryRun).map((w) => w.path)

  /** Checks a step for WCAG and the cluster's words, in both themes and on a phone, and pictures it. */
  async function look(page, name) {
    assert.doesNotMatch(await page.locator('main').innerText(), CLUSTER, name)
    for (const [width, height] of [
      [1440, 1000],
      [390, 844],
    ]) {
      await page.setViewportSize({ width, height })
      for (const theme of ['light', 'dark']) {
        await page.emulateMedia({ colorScheme: theme, reducedMotion: 'reduce' })
        const { violations } = await new AxeBuilder({ page }).withTags(WCAG).analyze()
        assert.deepEqual(
          violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target).join(' ')}`),
          [],
          `${name}, ${theme}, ${width}`,
        )
        const wide = await page.evaluate(() => globalThis.document.documentElement.scrollWidth - globalThis.innerWidth)
        assert.ok(wide <= 0, `${name} scrolls sideways at ${width}`)
        if (!SHOTS) continue
        await page.evaluate(() => globalThis.scrollTo(0, 0))
        await page.screenshot({ path: path.join(SHOTS, `${name}-${width}-${theme}.png`), fullPage: true })
      }
    }
    await page.setViewportSize({ width: 1440, height: 1000 })
    await page.emulateMedia({ colorScheme: 'light', reducedMotion: 'reduce' })
  }
  const shots = SHOTS ? { deviceScaleFactor: 2 } : {}

  it('removes an app by its name, and says what is left while its parts go', async () => {
    const page = await open(APP, shots)
    await button(page, 'Remove Tool library').click()
    await text(page, 'This can’t be undone.')
    await text(page, /1 issue is being worked on now/)
    await text(page, /Every repository, with its issues/)
    const send = button(page, 'Remove Tool library')
    assert.ok(await send.isDisabled())
    const name = page.getByLabel('Type tools to remove it')
    await name.fill('tools')
    await look(page, 'app-form')
    await name.fill('Tool library')
    await send.click()
    await page.getByRole('alert').filter({ hasText: 'That isn’t its name' }).waitFor()
    assert.equal(api.writes.length, 0)
    await name.fill('tools')
    await send.click()

    await text(page, 'Being removed.')
    await text(page, /The parts Lending API and Website are going: thopus ends the access/)
    assert.equal(await button(page, /^Pause/).count(), 0)
    await look(page, 'app-going')
    assert.deepEqual(deleted(), ['/apis/factory.thopus.io/v1beta1/namespaces/shop/problems/tools'])
    // Its card says the same.
    const apps = await open('/?project=shop&area=problems')
    await text(apps, 'Being removed.')

    api.release('units', 'tools-api', 'shop')
    await text(page, /The part Website is going/)
    api.release('units', 'tools-web', 'shop')
    await text(page, /no app named/)
  })

  it('removes a project in order, over a reload, with a Git host that doesn’t answer', async () => {
    add('testenvironments', 'shop', 'macs', {}, { finalizers: [F('test-environment-leases')] })
    let page = await open(SECTION, shots)
    // The one of the install stays.
    await text(page, /whoever installed thopus removes it/)
    assert.equal(await button(page, 'Remove Webshop').count(), 0)
    await button(page, 'Remove The shop').click()
    await text(page, /Its app, with all parts: Tool library/)
    await page.getByLabel('Type shop to remove it').fill('shop')
    await look(page, 'project-form')
    await send(page)

    await row(page, /The shop.*Being removed/).waitFor()
    await text(
      page,
      /The parts Lending API and Website are going.*If the Git host doesn’t answer, thopus goes on without it at \d\d:\d\d/,
    )
    await text(page, /The test machines macs are going/)
    await look(page, 'project-going')

    // Closed in between: opened again it goes on, and removes nothing twice.
    const before = deleted()
    await page.context().close()
    page = await open(SECTION, shots)
    await text(page, 'The shop is being removed')
    await text(page, /Lending API and Website are going/)
    assert.deepEqual(deleted(), before)
    assert.ok(api.spaces.has('shop'))
    // No new app starts there.
    const apps = await open('/?project=shop&area=problems')
    await text(apps, 'The shop is being removed.')
    assert.equal(await button(apps, 'New idea').count(), 0)

    for (const part of ['tools-api', 'tools-web']) api.release('units', part, 'shop')
    await page
      .getByText(/Lending API and Website/)
      .first()
      .waitFor({ state: 'detached' })
    assert.ok(api.spaces.has('shop'))
    api.release('testenvironments', 'macs', 'shop')
    await page.getByRole('status').filter({ hasText: 'The shop is removed. Its repositories stay' }).waitFor()
    assert.equal(deleted().at(-1), '/api/v1/namespaces/shop')
    assert.equal(await row(page, /^The shop/).count(), 0)
    assert.ok(!page.url().includes('project=shop'))
    await look(page, 'project-gone')
  })

  it('leaves an app made meanwhile, and lets the person keep the project', async () => {
    api.modify('projects', {
      ...api.get('projects', 'shop', 'shop'),
      metadata: {
        ...api.get('projects', 'shop', 'shop').metadata,
        annotations: { [F('removing')]: '2026-07-02T10:00:00Z' },
      },
    })
    add('problems', 'shop', 'late', { displayName: 'Late idea' }, { creationTimestamp: '2026-07-02T11:00:00Z' })
    const page = await open(SECTION, shots)
    await text(page, /The app Late idea was made after the removal began, so it stays/)
    await button(page, 'Remove these too').waitFor()
    await look(page, 'project-late')
    await button(page, 'Stop and keep the project').click()
    await text(page, 'The shop stays. What was removed so far is gone.')
    await button(page, 'Remove The shop').waitFor()
    assert.ok(api.get('problems', 'late', 'shop') && api.spaces.has('shop'))
  })

  it('removes no project with an app that came while the form was open (#1052)', async () => {
    const page = await open(SECTION)
    await button(page, 'Remove The shop').click()
    await text(page, /Its app, with all parts: Tool library\./)
    add('problems', 'shop', 'late', { displayName: 'Late idea' })
    // The page has read it, and the form still says what the person read.
    await row(page, /^late/).waitFor()
    await text(page, /Its app, with all parts: Tool library\./)
    await page.getByLabel('Type shop to remove it').fill('shop')
    await send(page)
    await page.getByRole('alert').filter({ hasText: 'Somebody made the app Late idea here meanwhile' }).waitFor()
    assert.equal(api.get('projects', 'shop', 'shop').metadata.annotations, undefined)
    assert.deepEqual(deleted(), [])

    // Opened again it names both, and a yes to that takes both.
    await button(page, 'Cancel').click()
    await button(page, 'Remove The shop').click()
    await text(page, /Its 2 apps, with all parts: .*Late idea/)
    await page.getByLabel('Type shop to remove it').fill('shop')
    await send(page)
    await until(() => deleted().length === 2)
  })

  it('says after a refusal what is there, and tries again', async () => {
    const page = await open(SECTION)
    await button(page, 'Remove The shop').click()
    await page.getByLabel('Type shop to remove it').fill('shop')
    api.refuseWrite((w) => w.method === 'DELETE' && w.path === '/api/v1/namespaces/shop', 'no')
    await send(page)
    await page.getByRole('alert').filter({ hasText: 'You may not remove this here, so nothing was removed' }).waitFor()
    assert.ok(api.get('problems', 'tools', 'shop'))
    await send(page)
    await text(page, 'The shop is being removed')
    await until(() => deleted().length === 1)
  })

  it('shows who may not remove why, and how far it is', async () => {
    api.grantSettings(OWNER, false)
    let page = await open(APP, shots)
    await text(page, /This can’t be undone\. You may look at these and not change them\. Only thopus:owner may/)
    assert.equal(await button(page, 'Remove Tool library').count(), 0)
    await look(page, 'app-refused')
    page = await open(SECTION)
    await row(page, /^The shop/).waitFor()
    assert.equal(await button(page, 'Remove The shop').count(), 0)
    api.modify('projects', {
      ...api.get('projects', 'shop', 'shop'),
      metadata: {
        ...api.get('projects', 'shop', 'shop').metadata,
        annotations: { [F('removing')]: '2026-07-02T10:00:00Z' },
      },
    })
    await text(page, /goes on while somebody who may remove it has this page open/)
    await text(page, /The app Tool library is still there/)
    assert.equal(await button(page, 'Stop and keep the project').count(), 0)
    assert.equal(api.writes.length, 0)

    page = await open(APP, { signedIn: false })
    await page.getByText('to remove this app.').waitFor()
  })
})
