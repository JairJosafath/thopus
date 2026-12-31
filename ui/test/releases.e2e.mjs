// End-to-end check of an app's releases on GitHub (#1046) with the built page and the server's own writes: a part's
// published with a pasted token, the token replaced, stopped on its crew and its app, one that somebody set by hand,
// two people at once, who has one of the two rights only, and a token that is on no page after it was sent. GitHub is
// never called: the fake API takes the place of the cluster, and nothing reads what is stored.
//
// Needs a build and Chromium:  npm run test:e2e
// THOPUS_UI_SHOTS=DIR also saves pictures of each in DIR, at 1440 and 390 px, light and dark.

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
/** Words of the cluster that the panel and its forms never say. */
const CLUSTER = /namespace|kubectl|secret|\bspec\b|\bProblem\b|\boperator\b|\bUnits?\b|by-hand/i
const granted = { type: 'SettingsGranted', status: 'True', message: `User ${OWNER} may change this project's settings` }
const made = () => randomBytes(18).toString('base64url')
const cond = (type, status, reason) => ({ type, status, reason, message: 'x', observedGeneration: 1 })

const WEB = {
  unit: 'web',
  github: { repository: 'acme/web', tokenSecretRef: { name: 'by-hand' } },
  latest: false,
  requests: { mode: 'Ask', authors: ['ada'], accepted: [4] },
}
const WEB_CREW = { github: WEB.github, latest: false }

describe('An app’s releases on GitHub (#1046)', () => {
  let api
  let ui
  let base
  let browser
  let session
  const logs = []
  const errors = []

  before(async () => {
    browser = await launchChromium()
  })
  beforeEach(async () => {
    logs.length = 0
    api = fakeApi(HOME)
    api.grantSettings(OWNER)
    api.addSecret(HOME, SECRET)
    ui = createServer({
      distDir: dist,
      upstream: resolveUpstream({ K8S_API: await listen(api.server) }),
      log: (line) => logs.push(line),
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
    add('projects', 'shop', { displayName: 'The shop' }, { conditions: [granted] })
    add('problems', 'club', { displayName: 'Club site', idea: 'A site for a club.', releases: [WEB] }, planned)
    crew('web', WEB_CREW, [cond('Published', 'False', 'Unauthorized')])
    crew('api')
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

  const planned = {
    phase: 'Planned',
    round: 2,
    created: [WEB.unit, 'api', 'cli'].map((name) => ({ kind: 'Unit', name })),
    conditions: [],
  }
  const add = (plural, name, spec, status, labels) =>
    api.add(plural, {
      metadata: { name, namespace: 'shop', uid: `uid-${name}`, creationTimestamp: '2026-07-01T10:00:00Z', labels },
      spec,
      status,
    })
  const crew = (name, publishReleases, conditions = []) =>
    add(
      'crews',
      name,
      { unitRef: { name }, ...(publishReleases ? { publishReleases } : {}) },
      { conditions },
      { 'factory.thopus.io/problem': 'club' },
    )

  async function open(name = 'club', { signedIn = true, advanced, role = 'owner', tab = 'settings', ...options } = {}) {
    const context = await browser.newContext({
      viewport: { width: 1440, height: 1000 },
      reducedMotion: 'reduce',
      ...options,
    })
    await context.addInitScript(
      ([token, who, on]) => {
        globalThis.localStorage.setItem('thopus.role', who)
        if (on) globalThis.localStorage.setItem('thopus.advanced', 'on')
        if (token) globalThis.sessionStorage.setItem('thopus.session', token)
      },
      [signedIn && session, role, advanced],
    )
    const page = await context.newPage()
    page.setDefaultTimeout(10000)
    page.on('pageerror', (err) => errors.push(err.message))
    await page.goto(`${base}/?project=shop&area=problems&kind=Problem&ns=shop&name=${name}&full=1&otab=${tab}`)
    return page
  }
  const panel = (page, title = 'Club site') => page.getByRole('region', { name: `Releases of ${title} on GitHub` })
  const entry = (page, name) => panel(page).getByRole('group', { name })
  const button = (page, name) => page.getByRole('button', { name })
  const field = (page, name) => page.getByLabel(name, { exact: true })
  const said = (page, text) => page.getByRole('status').filter({ hasText: text }).waitFor()
  const alert = (page, text) => page.getByRole('alert').filter({ hasText: text }).waitFor()
  const releases = () => api.get('problems', 'club', 'shop').spec.releases
  const target = (name) => api.get('crews', name, 'shop').spec.publishReleases
  /** Nothing the server said, stored in the app or logged, and nothing on the page or in the browser, holds it. */
  async function nowhere(page, value) {
    const kept = await page.evaluate(() =>
      JSON.stringify([
        globalThis.location.href,
        { ...globalThis.localStorage },
        { ...globalThis.sessionStorage },
        [...globalThis.document.querySelectorAll('input, textarea')].map((f) => f.value),
      ]),
    )
    const writes = api.writes.filter((w) => !w.path.endsWith('/secrets'))
    for (const text of [await page.content(), kept, JSON.stringify([writes, releases()]), ...logs])
      for (const form of [value, Buffer.from(value).toString('base64')]) assert.ok(!text.includes(form))
  }

  it('publishes a part’s releases with a pasted token, replaces it, and stops', async () => {
    const page = await open()
    await button(page, 'Publish another part’s releases').click()
    assert.deepEqual(await field(page, 'Part').locator('option').allInnerTexts(), ['api', 'cli'])
    await field(page, 'Repository on GitHub').fill('acme/api')
    await page.getByText('with Contents: read and write.').waitFor()
    await page.getByLabel('Put its source there too').check()
    await field(page, 'Folder for its source').fill('engine')
    await page.getByLabel('Take requests from the issues there').check()
    await page.getByText('and Issues: read and write.').waitFor()
    await field(page, 'People who may ask').fill('ada, grace')
    assert.equal(await field(page, 'Token').getAttribute('type'), 'password')
    const token = made()
    await field(page, 'Token').fill(token)
    api.writes.length = 0
    await button(page, 'Publish its releases').click()
    await said(page, 'Saved. The next release goes there by itself')
    assert.ok(api.writes.length && api.writes.every((w) => w.as === OWNER))
    const { github, ...rest } = releases()[1]
    assert.deepEqual(rest, {
      unit: 'api',
      source: { path: 'engine' },
      requests: { mode: 'Ask', authors: ['ada', 'grace'] },
    })
    assert.equal(github.repository, 'acme/api')
    const { name } = github.tokenSecretRef
    assert.match(name, /^ui-[a-f0-9]{20}\.https\.443\.github\.com$/)
    assert.equal(Buffer.from(api.secrets.get(`shop/${name}`).data.token, 'base64').toString(), token)
    assert.deepEqual(releases()[0], WEB)
    const one = entry(page, 'api, to acme/api')
    await one.getByText('No release yet').waitFor()
    await one.getByText('Its source goes to the folder engine, as engine/v1.2.3.').waitFor()
    await nowhere(page, token)

    await button(page, 'Replace the token of api').click()
    const next = made()
    await field(page, 'Token').fill(next)
    await button(page, 'Replace the token', { exact: true }).last().click()
    await said(page, 'The token is replaced.')
    assert.notEqual(releases()[1].github.tokenSecretRef.name, name)
    await nowhere(page, next)

    // The operator gave its crew the target meanwhile: to stop takes both.
    const given = { github: releases()[1].github, source: { path: 'engine' } }
    api.modify('crews', {
      ...api.get('crews', 'api', 'shop'),
      spec: { unitRef: { name: 'api' }, publishReleases: given },
    })
    await button(page, 'Stop publishing api').click()
    await page.getByText('No new release of api goes to acme/api.').waitFor()
    assert.equal(releases().length, 2)
    await button(page, 'Stop publishing', { exact: true }).last().click()
    await said(page, 'The releases of api go to GitHub no more.')
    assert.deepEqual([releases(), target('api'), target('web')], [[WEB], undefined, WEB_CREW])
    assert.doesNotMatch(await panel(page).innerText(), CLUSTER)
  })

  it('shows what somebody set by hand, and takes its token here', async () => {
    const page = await open()
    const one = entry(page, 'web, to acme/web')
    await one.getByText('GitHub refused the token').waitFor()
    await one.getByText('Its releases never become the repository’s Latest.').waitFor()
    assert.doesNotMatch(await panel(page).innerText(), CLUSTER)
    await button(page, 'Replace the token of web').click()
    await field(page, 'Token').fill(made())
    await button(page, 'Replace the token', { exact: true }).last().click()
    await said(page, 'The token is replaced.')
    const [now] = releases()
    assert.match(now.github.tokenSecretRef.name, /^ui-/)
    assert.deepEqual({ ...now, github: WEB.github }, WEB)

    const full = await open('club', { advanced: true, role: 'operator', tab: 'configuration' })
    await panel(full).getByText(now.github.tokenSecretRef.name).waitFor()
  })

  it('stores a token typed for one repository for no other, and keeps what isn’t secret', async () => {
    const [one, two] = await Promise.all([open(), open()])
    await button(one, 'Replace the token of web').click()
    const app = structuredClone(api.get('problems', 'club', 'shop'))
    app.spec.releases[0].github.repository = 'acme/other'
    app.metadata.generation = 2
    api.modify('problems', app)
    // Its page has read the change (#1052): the form still holds to what it was opened with.
    await entry(one, 'web, to acme/other').waitFor()
    const token = made()
    const before = api.secrets.size
    await field(one, 'Token').fill(token)
    await button(one, 'Replace the token', { exact: true }).last().click()
    await alert(one, 'Somebody sent the releases of web elsewhere while this was open')
    assert.equal(api.secrets.size, before)
    await nowhere(one, token)

    await button(two, 'Publish another part’s releases').click()
    await field(two, 'Repository on GitHub').fill('https://github.com/acme/api')
    await field(two, 'Token').fill(token)
    await button(two, 'Publish its releases').click()
    await alert(two, 'The repository is its owner and name on GitHub, owner/name')
    assert.equal(await field(two, 'Repository on GitHub').inputValue(), 'https://github.com/acme/api')
    assert.equal(await field(two, 'Token').inputValue(), '')
    assert.equal(api.secrets.size, before)
  })

  it('says which right is missing and who has it, or to sign in', async () => {
    const none = async (page, count) => {
      await entry(page, 'web, to acme/web').waitFor()
      assert.equal(
        await panel(page)
          .getByRole('button', { name: /token|Stop|Publish/ })
          .count(),
        0,
      )
      assert.equal(await panel(page).getByRole('button').count(), count)
    }
    api.grantSettings(OWNER, false)
    const looks = await open()
    await panel(looks).getByText('Only thopus:owner may.').waitFor()
    // Whose issues are requests is no setting of the project: who acts on its apps changes it.
    await none(looks, 1)
    api.keepApps(OWNER)
    api.grantSettings(OWNER)
    const settles = await open()
    await panel(settles).getByText('but not act on its apps, and this takes both.').waitFor()
    await none(settles, 1)
    const out = await open('club', { signedIn: false })
    await panel(out).getByRole('link', { name: 'Sign in' }).waitFor()
    await none(out, 0)
  })

  it('is on no app without a plan', async () => {
    add('problems', 'hand', { displayName: 'By hand' }, {})
    const page = await open('hand')
    await page.getByText('It is written by hand, so it has no planner to set.').waitFor()
    assert.equal(await panel(page, 'By hand').count(), 0)
  })

  it('has no WCAG 2.1 AA violation, wide and on a phone, light and dark', async () => {
    const found = []
    const look = async ([width, height], colorScheme) => {
      const page = await open('club', { viewport: { width, height }, colorScheme, deviceScaleFactor: SHOTS ? 2 : 1 })
      const check = async (name) => {
        const at = `${name} ${width} ${colorScheme}`
        const { violations } = await new AxeBuilder({ page }).withTags(WCAG).analyze()
        for (const v of violations) found.push(`${at}: ${v.id} ${v.nodes[0].target}`)
        const wide = await page.evaluate(() => globalThis.document.documentElement.scrollWidth)
        if (wide > width) found.push(`${at}: scrolls sideways, ${wide}px`)
        if (!SHOTS) return
        // The header sticks to where the page is scrolled to: out of the picture at the top.
        await page.evaluate(() => globalThis.scrollTo(0, 0))
        const top = await panel(page).evaluate((el) => el.getBoundingClientRect().top + globalThis.scrollY)
        const all = await page.evaluate(() => globalThis.document.documentElement.scrollHeight)
        await page.screenshot({
          path: path.join(SHOTS, `releases-${name}-${width}-${colorScheme}.png`),
          fullPage: true,
          clip: { x: 0, y: Math.max(0, top - 24), width, height: Math.min(all - top, width > 600 ? 1200 : 1900) },
        })
      }
      await button(page, 'Publish another part’s releases').waitFor()
      await check('list')
      await button(page, 'Publish another part’s releases').click()
      await check('publish')
      for (const more of ['Put a word before each version', 'Put its source there too', 'Take requests from'])
        await page.getByLabel(more).check()
      await check('publish-all')
      await button(page, 'Cancel').click()
      await button(page, 'Change its requests for web').click()
      await check('requests')
      await button(page, 'Cancel').click()
      await button(page, 'Replace the token of web').click()
      await check('token')
      await button(page, 'Cancel').click()
      await button(page, 'Stop publishing web').click()
      await check('stop')
    }
    const sizes = [
      [1440, 1000],
      [390, 844],
    ]
    for (const size of sizes) await Promise.all(['light', 'dark'].map((theme) => look(size, theme)))
    assert.deepEqual(found, [])
  })
})
