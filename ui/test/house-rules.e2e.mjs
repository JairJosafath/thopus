// End-to-end check of a project's house rules (#994) with the built page and the server's own writes: the four of them
// set and taken away, only what was changed sent, what somebody wrote by hand kept, two people at once, a project that
// is being removed, who may not; the app's page, which says whose list holds; and a template that somebody said no to,
// which gets a yes after all.
//
// Needs a build and Chromium:  npm run test:e2e
// THOPUS_UI_SHOTS=DIR also saves pictures of each in DIR, at 1440 and 390 px, light and dark.

import { AxeBuilder } from '@axe-core/playwright'
import assert from 'node:assert/strict'
import { createHash, randomBytes } from 'node:crypto'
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
/** Words of the cluster that no page says outside Advanced. */
const CLUSTER =
  /namespace|kubectl|templateDrafts|templateAnswer|monorepo|multirepo|\bspec\b|\bProblem\b|\bUnits?\b|\bFramework\b/
const HAND = 'Money is counted in cents,\nnever in floats.'
/** As the operator leaves the question after a no (askAfterNo, internal/controller/problem_draft.go). */
const ASKED =
  'No template makes a game. You said no to the template godot-web that was drafted for it: ' +
  "say yes after all on the app's page, or say here what to build it with instead."
const DIGEST = `sha256:${createHash('sha256').update('godot-web').digest('hex')}`
const granted = { type: 'SettingsGranted', status: 'True', message: `User ${OWNER} may change this project's settings` }

describe('the house rules of a project (#994)', () => {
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

  const add = (plural, namespace, name, spec = {}, status = {}) =>
    api.add(plural, {
      metadata: { name, namespace, uid: `${namespace}-${name}`, creationTimestamp: '2026-07-01T10:00:00Z' },
      spec,
      status,
    })

  /** A project with rules, one of them written by hand, and one with none; an app that follows, and one with its own list. */
  function seed() {
    const rules = { preferences: ['TypeScript for anything with a UI', HAND, 'Keep dependencies few'], license: 'MIT' }
    add(
      'projects',
      'shop',
      'shop',
      { displayName: 'The shop', dailyBudgetUSD: 20, ...rules },
      { conditions: [granted] },
    )
    add('projects', 'club', 'club', { displayName: 'Club site' }, { conditions: [granted] })
    const planned = { phase: 'Planned', round: 2 }
    add(
      'problems',
      'shop',
      'tools',
      { displayName: 'Tool library', idea: 'Neighbours lend each other tools.' },
      planned,
    )
    add(
      'problems',
      'shop',
      'game',
      {
        displayName: 'Garden game',
        idea: 'A small game about gardens.',
        preferences: ['Godot for the game', 'No accounts'],
        templateAnswer: { digest: DIGEST, answer: 'No' },
      },
      {
        phase: 'NeedsInput',
        round: 2,
        conditions: [{ type: 'NeedsInput', status: 'True', reason: 'PlannerNeedsInput', message: ASKED }],
        repositoryURL: 'https://git.example.com/shop/game',
        draft: { framework: 'godot-web', state: 'Declined', branch: 'thopus/template-godot-web', digest: DIGEST },
      },
    )
  }

  async function open(address, { signedIn = true, advanced, role = 'owner', ...options } = {}) {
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
    await page.goto(`${base}${address}`)
    return page
  }
  const SECTION = '/?area=settings&tab=projects'
  const app = (name, tab) => `/?project=shop&area=problems&kind=Problem&ns=shop&name=${name}&full=1&otab=${tab}`
  const button = (page, name) => page.getByRole('button', { name })
  const rules = (page, project = 'The shop') => page.getByRole('group', { name: `House rules of ${project}` })
  const field = {
    sentences: (page) => page.getByLabel('How code is written here'),
    licence: (page) => page.getByLabel('Licence, for new repositories'),
    code: (page) => page.getByLabel('Where code goes, for new repositories'),
    drafts: (page) => page.getByLabel('Draft a missing template'),
  }
  const change = (page, project = 'The shop') => button(page, `Change the house rules of ${project}`).click()
  const saved = (page) => page.getByRole('status').filter({ hasText: 'are saved' }).waitFor()
  const spec = (name = 'shop') => api.get('projects', name, name).spec

  it('sets all four, and keeps what somebody wrote by hand', async () => {
    const page = await open(SECTION)
    await rules(page).getByText('MIT, for new repositories').waitFor()
    await rules(page).getByText('Garden game has a list of its own, which replaces this one.').waitFor()
    await change(page)
    await page.getByText('These were written by hand, over several lines. They stay as they are:').waitFor()
    assert.equal(await field.sentences(page).inputValue(), 'TypeScript for anything with a UI\nKeep dependencies few')
    await field.sentences(page).fill('TypeScript for anything with a UI\n\nTest first')
    await field.licence(page).selectOption({ label: 'Apache 2.0' })
    await field.code(page).selectOption({ label: 'One for each part' })
    await field.drafts(page).uncheck()
    await button(page, 'Save').click()
    await saved(page)
    assert.deepEqual(spec(), {
      displayName: 'The shop',
      dailyBudgetUSD: 20,
      preferences: ['TypeScript for anything with a UI', HAND, 'Test first'],
      license: 'Apache-2.0',
      layout: 'multirepo',
      templateDrafts: 'Off',
    })
    assert.deepEqual(
      api.writes.map((w) => [w.method, w.as, Object.keys(w.body.spec)]),
      [['PATCH', OWNER, ['preferences', 'license', 'layout', 'templateDrafts']]],
    )
    await rules(page).getByText('thopus drafts none, and asks you what to do').waitFor()

    // Taken away again, one by one: only that one is sent.
    await change(page)
    await field.licence(page).selectOption({ label: 'No licence' })
    await button(page, 'Save').click()
    await saved(page)
    assert.deepEqual(api.writes.at(-1).body.spec, { license: null })
    assert.equal(spec().license, undefined)
    assert.doesNotMatch(await page.locator('body').innerText(), CLUSTER)
  })

  it('writes nothing where nothing was changed, and says what a list may be', async () => {
    const page = await open(SECTION)
    await change(page, 'Club site')
    assert.equal(await field.code(page).inputValue(), 'monorepo')
    assert.ok(await field.drafts(page).isChecked())
    await button(page, 'Save').click()
    await saved(page)
    await change(page, 'Club site')
    await field.sentences(page).fill(Array(21).fill('One more').join('\n'))
    await button(page, 'Save').click()
    await page.getByRole('alert').filter({ hasText: 'At most 20 lines, and these are 21.' }).waitFor()
    // What was typed is still there.
    assert.equal((await field.sentences(page).inputValue()).split('\n').length, 21)
    assert.equal(api.writes.length, 0)
  })

  it('lets two people who save at once undo nothing unseen', async () => {
    const [one, two] = await Promise.all([open(SECTION), open(SECTION)])
    await change(one)
    await change(two)
    await field.licence(one).selectOption({ label: 'GPL 3' })
    await button(one, 'Save').click()
    await saved(one)
    // Another rule: both stay.
    await field.code(two).selectOption({ label: 'One for each part' })
    await button(two, 'Save').click()
    await saved(two)
    assert.deepEqual([spec().license, spec().layout], ['GPL-3.0-only', 'multirepo'])
    // The same one: the second hears of it.
    await change(one)
    await change(two)
    await field.licence(one).selectOption({ label: 'ISC' })
    await button(one, 'Save').click()
    await saved(one)
    // Its page has read the change (#1052): the form still holds to what it was opened with.
    await rules(two).getByText('ISC').waitFor()
    await field.licence(two).selectOption({ label: 'MIT' })
    await button(two, 'Save').click()
    await two.getByRole('alert').filter({ hasText: 'Somebody changed the licence while this was open' }).waitFor()
    assert.equal(spec().license, 'ISC')
    await button(two, 'Cancel').click()
    await change(two)
    assert.equal(await field.licence(two).inputValue(), 'ISC')
  })

  it('takes no change to a project that is being removed', async () => {
    const page = await open(SECTION)
    await change(page)
    await field.licence(page).waitFor()
    const now = api.get('projects', 'shop', 'shop')
    const annotations = { 'factory.thopus.io/removing': '2026-12-30T10:00:00Z' }
    api.modify('projects', { ...now, metadata: { ...now.metadata, annotations } })
    // The form goes, and so does its button.
    await field.licence(page).waitFor({ state: 'detached' })
    assert.equal(await button(page, 'Change the house rules of The shop').count(), 0)
    assert.equal(await button(page, 'Change the house rules of Club site').count(), 1)
  })

  it('shows them to who may not change them, with who may, or Sign in', async () => {
    api.grantSettings(OWNER, false)
    const page = await open(SECTION)
    await page.getByText('Only thopus:owner may.').first().waitFor()
    await rules(page).getByText('MIT, for new repositories').waitFor()
    assert.equal(await button(page, /house rules/).count(), 0)
    const out = await open(SECTION, { signedIn: false })
    await rules(out).getByText('MIT, for new repositories').waitFor()
    await out.locator('.settings-body').getByRole('link', { name: 'Sign in' }).waitFor()
    assert.equal(await button(out, /house rules/).count(), 0)
  })

  it('says on the app’s page whose list holds', async () => {
    const page = await open(app('tools', 'settings'))
    const follows = page.getByRole('region', { name: 'How code is written in Tool library' })
    await follows.getByText('Keep dependencies few').waitFor()
    await follows.getByText('This is what the house rules of The shop say.').waitFor()
    await follows.getByRole('link', { name: 'the house rules of The shop' }).click()
    await rules(page).waitFor()

    const other = await open(app('game', 'settings'))
    const own = other.getByRole('region', { name: 'How code is written in Garden game' })
    await own.getByText('This app has a list of its own. It replaces the one in the house rules of The shop.').waitFor()
    await own.getByText('Godot for the game').waitFor()
    assert.equal(await own.getByText('Keep dependencies few').count(), 0)
  })

  it('takes a yes after all to a template that somebody said no to, signed in alone', async () => {
    const out = await open(app('game', 'overview'), { signedIn: false })
    const said = (page) => page.getByRole('region', { name: 'A template somebody said no to' })
    await said(out).getByRole('link', { name: 'Sign in' }).waitFor()
    assert.equal(await button(out, 'Say yes after all').count(), 0)

    const page = await open(app('game', 'overview'))
    await said(page).getByText('So it isn’t installed.').waitFor()
    assert.match(
      await said(page).getByRole('link', { name: 'Read its files' }).getAttribute('href'),
      /\/compare\/main\.\.\.thopus\/template-godot-web$/,
    )
    assert.equal(await said(page).getByRole('button', { name: 'No', exact: true }).count(), 0)
    assert.doesNotMatch(await said(page).innerText(), CLUSTER)
    await button(page, 'Say yes after all').click()
    await said(page).getByText('Somebody said yes to godot-web after all.').waitFor()
    assert.deepEqual(api.get('problems', 'game', 'shop').spec.templateAnswer, { digest: DIGEST, answer: 'Yes' })
    assert.deepEqual(
      api.writes.map((w) => [w.method, w.as]),
      [['PATCH', OWNER]],
    )
    assert.equal(await button(page, 'Say yes after all').count(), 0)

    // Not installed at once: it says so without the operator's words, and once it is, the panel goes.
    const draft = (change) => {
      const now = api.get('problems', 'game', 'shop')
      api.modify('problems', { ...now, status: { ...now.status, draft: { ...now.status.draft, ...change } } })
    }
    draft({ why: "The template you said yes to isn't installed yet: another Framework godot-web" })
    await said(page).getByText('That didn’t work so far. thopus tries again by itself.').waitFor()
    assert.doesNotMatch(await said(page).innerText(), CLUSTER)
    draft({ state: 'Accepted' })
    await said(page).waitFor({ state: 'detached' })
    // An app without such a template has no panel.
    const tools = await open(app('tools', 'overview'))
    await tools.getByRole('heading', { name: 'The story so far' }).waitFor()
    assert.equal(await said(tools).count(), 0)
  })

  it('has the same yes on the full page of the app', async () => {
    const page = await open(app('game', 'overview'), { advanced: true, role: 'operator' })
    await button(page, 'Say yes after all').click()
    await page.getByText('Somebody said yes to godot-web after all.').waitFor()
  })

  it('has no WCAG 2.1 AA violation, wide and on a phone, light and dark', async () => {
    const found = []
    const look = async ([width, height], colorScheme) => {
      const options = { viewport: { width, height }, colorScheme, deviceScaleFactor: SHOTS ? 2 : 1 }
      const check = async (page, name) => {
        const at = `${name} ${width} ${colorScheme}`
        const { violations } = await new AxeBuilder({ page }).withTags(WCAG).analyze()
        for (const v of violations) found.push(`${at}: ${v.id} ${v.nodes[0].target}`)
        const wide = await page.evaluate(() => globalThis.document.documentElement.scrollWidth)
        if (wide > width) found.push(`${at}: scrolls sideways, ${wide}px`)
        if (!SHOTS) return
        await page.evaluate(() => globalThis.scrollTo(0, 0))
        await page.screenshot({
          path: path.join(SHOTS, `house-rules-${name}-${width}-${colorScheme}.png`),
          fullPage: true,
        })
      }
      const page = await open(SECTION, options)
      await rules(page).waitFor()
      await check(page, 'list')
      await change(page)
      await field.licence(page).waitFor()
      await check(page, 'form')
      const own = await open(app('game', 'settings'), options)
      await own.getByRole('region', { name: 'How code is written in Garden game' }).waitFor()
      await check(own, 'app')
      const no = await open(app('game', 'overview'), options)
      await button(no, 'Say yes after all').waitFor()
      await check(no, 'yes')
    }
    const sizes = [
      [1440, 1000],
      [390, 844],
    ]
    for (const size of sizes) await Promise.all(['light', 'dark'].map((theme) => look(size, theme)))
    assert.deepEqual(found, [])
  })
})
