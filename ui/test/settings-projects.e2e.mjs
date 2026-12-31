// End-to-end check of Settings' Projects & budgets (#945) with the built page and the server's own
// writes: from a fresh install to the first idea with nothing but the page, each step a write the fake
// API holds to the policies; the wait for a new project, over a reload; a setup that failed, and its
// Try again; a first try cut short; and what who may not write sees. The test does the operator's part.
//
// Needs a build and Chromium:  npm run test:e2e
// THOPUS_UI_SHOTS=DIR also saves pictures of the section in DIR, at 1440 and 390 px, light and dark.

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
const KEYS = 'claude-credentials'
const OWNER = 'thopus:owner'
const WCAG = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa']
const SHOTS = process.env.THOPUS_UI_SHOTS
const made = () => randomBytes(18).toString('base64url')
const granted = { type: 'SettingsGranted', status: 'True', message: `User ${OWNER} may change this project's settings` }

describe('Projects & budgets in Settings (#945)', () => {
  let api
  let ui
  let base
  let browser
  const errors = []

  before(async () => {
    browser = await launchChromium()
  })
  beforeEach(async () => {
    // Nothing is there: no project, no agents, no key, nobody who has signed in.
    api = fakeApi(HOME)
    api.grantSettings(OWNER)
    api.addSecret(HOME, SECRET)
    api.addSecret(HOME, KEYS)
    ui = createServer({
      distDir: dist,
      upstream: resolveUpstream({ K8S_API: await listen(api.server) }),
      log: () => undefined,
      actions: 'account',
      account: { namespace: HOME },
      credentials: { names: [KEYS], namespace: HOME },
      settingsWait: { made: 1000, there: 300, every: 50 },
    })
    base = (await listen(ui)).replace('127.0.0.1', 'localhost')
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

  async function setupCode() {
    await fetch(`${base}/ui/session`)
    return Buffer.from(api.secrets.get(`${HOME}/${SECRET}`).data['setup-code'], 'base64').toString()
  }
  async function claim() {
    const res = await fetch(`${base}/ui/account/claim`, {
      method: 'POST',
      headers: { 'content-type': 'application/json' },
      body: JSON.stringify({ code: await setupCode(), password: made() }),
    })
    const { token } = await res.json()
    assert.ok(token)
    return token
  }
  async function open(address, { session, ...options } = {}) {
    const context = await browser.newContext({
      viewport: { width: 1440, height: 1000 },
      reducedMotion: 'reduce',
      ...options,
    })
    await context.addInitScript((token) => {
      globalThis.localStorage.setItem('thopus.role', 'owner')
      if (token) globalThis.sessionStorage.setItem('thopus.session', token)
    }, session)
    const page = await context.newPage()
    page.setDefaultTimeout(10000)
    page.on('pageerror', (err) => errors.push(err.message))
    await page.goto(`${base}${address}`)
    return page
  }
  const SECTION = '/?area=settings&tab=projects'
  const button = (page, name) => page.getByRole('button', { name })
  const row = (page, name) => page.getByRole('row', { name })
  const says = (page, words) => page.getByRole('alert').filter({ hasText: words }).waitFor()

  /** What the operator reports of a project's setup. */
  function report(name, status, reason, message = '') {
    const project = api.get('projects', name, name)
    const conditions = [granted, { type: 'Started', status, reason, message }]
    api.modify('projects', { ...project, status: { ...project.status, conditions } })
  }
  /** What the setup leaves: the project's agents, on the shared key, and its Git host. */
  function bring(name) {
    const spec = { harness: 'claude-code', credentialsSecretRef: { name: KEYS } }
    for (const role of ['planner', 'implementer', 'reviewer'])
      api.add('agents', { metadata: { name: role, namespace: name, uid: `${name}-${role}` }, spec })
    api.add('gitproviders', {
      metadata: { name: 'git', namespace: name, uid: `${name}-git` },
      spec: {
        provider: 'gitea',
        url: 'http://gitea-http.gitea.svc.cluster.local:3000',
        owner: name,
        credentialsSecretRef: { name: 'gitea' },
      },
      status: { operatorLogin: 'thopus', conditions: [{ type: 'AgentAccess', status: 'True', reason: 'Available' }] },
    })
  }
  async function fill(page, name, budget) {
    await page.getByLabel('Its name', { exact: true }).fill(name)
    if (budget) await page.getByLabel('At most a day, US dollars').fill(budget)
    await button(page, 'Make the project').click()
  }

  it('goes from a fresh install to the first idea, all of it in the page', async () => {
    const page = await open(`/#setup=${await setupCode()}`)
    const password = made()
    await page.getByLabel('Choose a password').fill(password)
    await page.getByLabel('The same password again').fill(password)
    await button(page, 'Set the password and sign in').click()
    await page.getByRole('heading', { name: '4 steps to your first real app' }).waitFor()

    // The project.
    await page.getByRole('link', { name: /^New project/ }).click()
    await page.getByLabel('Its name', { exact: true }).fill('shop')
    await page.getByLabel('The name to show').fill('The shop')
    await button(page, 'Make the project').click()
    await page.getByRole('status').filter({ hasText: 'shop is made' }).waitFor()
    await row(page, /The shop.*Being set up/).waitFor()
    await page.waitForURL(/project=shop/)
    assert.ok(!page.url().includes('new=1'))
    // The wait is what the cluster says, so a reload shows the same.
    report('shop', 'False', 'Starting', 'x')
    await page.reload()
    await row(page, /The shop.*Being set up.*goes on when you leave this page/).waitFor()
    await page.getByRole('link', { name: /^Set up/ }).click()
    await page.getByText('The shop is being set up.').waitFor()
    bring('shop')
    report('shop', 'True', 'Started')
    await page.getByRole('heading', { name: '3 steps to your first real app' }).waitFor()

    // The model key.
    await page.getByRole('link', { name: /^Add a key.*Give thopus an AI/ }).click()
    await button(page, 'Add the Claude subscription key').click()
    await page.getByLabel('New key').fill(made())
    await button(page, 'Set key').click()
    await page.getByText('The Claude subscription key is set.').waitFor()
    await page.getByRole('link', { name: /^Set up/ }).click()
    await page.getByRole('heading', { name: '2 steps to your first real app' }).waitFor()

    // The daily budget.
    await page.getByRole('link', { name: /^Set one/ }).click()
    await button(page, 'Set a daily budget of The shop').click()
    await page.getByLabel('At most a day, US dollars').fill('20')
    await button(page, 'Save').click()
    await row(page, /The shop.*\$20\.00/).waitFor()
    await page.getByRole('link', { name: /^Set up/ }).click()
    await page.getByRole('heading', { name: '1 step to your first real app' }).waitFor()

    // The idea.
    await button(page, 'New idea').click()
    await page.getByLabel('What is it for, and who uses it?').fill('Neighbours lend each other tools.')
    await button(page, 'Create app').click()
    await page.waitForFunction(() => !globalThis.location.href.includes('area=settings'))
    for (let i = 0; i < 100 && !api.writes.some((w) => w.path.endsWith('/problems')); i++)
      await new Promise((r) => setTimeout(r, 50))

    const factoryApi = '/apis/factory.thopus.io/v1beta1/namespaces/shop'
    assert.deepEqual(
      api.writes.map((w) => `${w.method} ${w.path} ${w.as}`),
      [
        `POST /api/v1/namespaces ${OWNER}`,
        `POST ${factoryApi}/projects ${OWNER}`,
        `PATCH ${factoryApi}/projects/shop ${OWNER}`,
        `POST ${factoryApi}/problems ${OWNER}`,
      ],
    )
    assert.deepEqual(api.get('projects', 'shop', 'shop').spec, {
      displayName: 'The shop',
      starter: 'Default',
      dailyBudgetUSD: 20,
    })
  })

  /** A second Git host beside the one the setup leaves; `refused`, the host doesn't take its token. */
  function second(name, project, refused) {
    api.add('gitproviders', {
      metadata: { name, namespace: project, uid: `${project}-${name}` },
      spec: { provider: 'github', owner: 'acme', credentialsSecretRef: { name: 'github' } },
      status: {
        operatorLogin: 'acme-bot',
        conditions: refused ? [{ type: 'CredentialsValid', status: 'False', reason: 'CredentialRefused' }] : [],
      },
    })
  }

  it('makes an app on the second Git host (#982)', async () => {
    api.add('projects', { metadata: { name: 'shop', namespace: 'shop', uid: 'p' }, spec: {} })
    bring('shop')
    const page = await open('/?area=problems&ns=shop', { session: await claim() })
    const idea = async (words) => {
      await page.getByLabel('What is it for, and who uses it?').fill(words)
      await button(page, 'Create app').click()
      await page.getByRole('status').filter({ hasText: 'Created' }).waitFor()
    }
    const wentTo = () => api.writes.filter((w) => w.path.endsWith('/problems')).map((w) => w.body.spec.gitProviderRef)
    await button(page, 'New idea').first().click()
    // One host: no question, and it is not named gitea.
    await idea('Neighbours lend each other tools.')
    assert.equal(await page.getByLabel('Git host').count(), 0)
    assert.deepEqual(wentTo(), [{ name: 'git' }])

    second('work', 'shop')
    const choice = page.getByLabel('Git host')
    await choice.waitFor()
    assert.equal(await choice.inputValue(), 'git')
    await page.getByText('Built-in Git host (git) is chosen first.').waitFor()
    await choice.selectOption({ label: 'GitHub (work)' })
    await idea('A calendar for who has what.')
    assert.deepEqual(wentTo().at(-1), { name: 'work' })
    // The next idea starts from the first choice again.
    assert.equal(await choice.inputValue(), 'git')
  })

  it('shows why a setup failed, and tries again', async () => {
    const page = await open(SECTION, { session: await claim() })
    await button(page, 'New project').click()
    await fill(page, 'shop')
    await row(page, /Being set up/).waitFor()
    report('shop', 'False', 'StartFailed', "the project couldn't be set up: the Git host didn't answer. Wait")
    await row(page, /shop.*Couldn’t be set up.*The Git host didn’t answer/).waitFor()
    // The operator's own words are Advanced's.
    assert.equal(await page.getByText('StartFailed').count(), 0)
    await page.reload()
    await button(page, /^Try again/).click()
    for (let i = 0; i < 100 && api.writes.length < 3; i++) await new Promise((r) => setTimeout(r, 50))
    assert.ok(api.get('projects', 'shop', 'shop').metadata.annotations['factory.thopus.io/retry'])
    report('shop', 'False', 'Starting')
    await row(page, /shop.*Being set up/).waitFor()
    assert.equal(await button(page, /^Try again/).count(), 0)
    // A name that is taken there can be made free.
    report('shop', 'False', 'StartFailed', 'the Git host already has an organization "shop" that')
    await row(page, /shop.*rename or delete it, then try again/).waitFor()
    assert.equal(await button(page, /^Try again/).count(), 1)
    // One that the Git host refuses is no better the second time.
    report('shop', 'False', 'StartFailed', 'the Git host doesn\'t take the name "shop"')
    await row(page, /shop.*reserved there/).waitFor()
    assert.equal(await button(page, /^Try again/).count(), 0)
  })

  it('says what is there after a first try cut short, and the same name goes on', async () => {
    const page = await open(`${SECTION}&new=1`, { session: await claim() })
    api.holdNamespaces()
    await fill(page, 'shop', '12.5')
    await says(page, 'whole US dollars')
    assert.equal(api.writes.length, 0)
    await page.getByLabel('At most a day, US dollars').fill('12')
    await button(page, 'Make the project').click()
    await page.getByRole('status').filter({ hasText: 'opens it for you' }).waitFor()
    await says(page, 'still empty')
    api.letIn('shop')
    await button(page, 'Make the project').click()
    await row(page, /shop.*Being set up.*\$12\.00/).waitFor()

    // The same name again is the person's own project, a name of the cluster's is refused, and so is another's.
    for (const [name, words] of [
      ['shop', 'There is a project shop already'],
      ['kube-shop', 'The cluster keeps the name'],
      ['theirs', 'Something else on this cluster has the name'],
    ]) {
      if (name === 'theirs') api.addSpace(name)
      await button(page, 'New project').click()
      await fill(page, name)
      await says(page, words)
      await button(page, 'Cancel').click()
    }
  })

  it('opens the form from the project switcher, and takes No limit for an answer', async () => {
    api.addSpace('shop', { labels: { 'factory.thopus.io/made-in': 'ui' }, open: true })
    api.add('projects', { metadata: { name: 'shop', namespace: 'shop', uid: 'p' }, spec: { displayName: 'Shop' } })
    bring('shop')
    const page = await open('/?area=settings&tab=setup', { session: await claim() })
    await page.getByRole('heading', { name: '3 steps to your first real app' }).waitFor()
    await button(page, 'No limit').click()
    await page.getByText('You said no limit for Shop.').waitFor()
    await page.reload()
    await page.getByRole('heading', { name: '2 steps to your first real app' }).waitFor()
    assert.equal(api.writes.length, 0)
    await button(page, /Switch project/).click()
    await page.getByRole('menuitem', { name: 'New project' }).click()
    await page.getByRole('heading', { name: 'New project' }).waitFor()
    // The form is in the address, and has the focus.
    assert.match(page.url(), /new=1/)
    assert.match(await page.evaluate(() => globalThis.document.activeElement.labels?.[0]?.textContent), /Its name/)
    await button(page, 'Cancel').click()
    assert.equal(await page.evaluate(() => globalThis.document.activeElement.textContent), 'New project')
  })

  it('sets an app’s own budget', async () => {
    api.add('projects', { metadata: { name: 'shop', namespace: 'shop', uid: 'p' }, spec: {} })
    api.add('problems', { metadata: { name: 'tools', namespace: 'shop', uid: 'a' }, spec: { idea: 'x' } })
    const page = await open(SECTION, { session: await claim() })
    await button(page, 'Set a daily budget of tools').click()
    await page.getByLabel('At most a day, US dollars').fill('5')
    await button(page, 'Save').click()
    await row(page, /^tools.*\$5\.00/).waitFor()
    assert.equal(api.get('problems', 'tools', 'shop').spec.dailyBudgetUSD, 5)
    await button(page, 'Change the daily budget of tools').click()
    await page.getByLabel('At most a day, US dollars').fill('')
    await button(page, 'Save').click()
    await row(page, /^tools.*No limit/).waitFor()
    assert.equal(api.get('problems', 'tools', 'shop').spec.dailyBudgetUSD, undefined)
  })

  it('shows everything and no button to who may not write: who may, or Sign in', async () => {
    api.add('projects', {
      metadata: { name: 'shop', namespace: 'shop', uid: 'p' },
      spec: {},
      status: { conditions: [{ ...granted, message: "User ada may change this project's settings" }] },
    })
    api.grantSettings(OWNER, false)
    const page = await open(`${SECTION}&new=1`, { session: await claim() })
    await page.getByText('Only ada may.').waitFor()
    const forms = page.locator('.settings-body').getByRole('button')
    assert.equal(await forms.count(), 0)
    assert.equal(await page.locator('.settings-body form').count(), 0)
    const out = await open(`${SECTION}&new=1`)
    await out.locator('.settings-body').getByRole('link', { name: 'Sign in' }).waitFor()
    assert.equal(await out.locator('.settings-body').getByRole('button').count(), 0)
  })

  it('has no WCAG 2.1 AA violation, wide and on a phone, light and dark', async () => {
    const day = { day: '2026-12-30', resetsAt: '2026-12-31T00:00:00Z' }
    const add = (name, displayName, spec, started, dailySpend) =>
      api.add('projects', {
        metadata: { name, namespace: name, uid: name },
        spec: { displayName, ...spec },
        status: {
          conditions: [granted, ...(started ? [{ type: 'Started', message: '', ...started }] : [])],
          dailySpend,
        },
      })
    const starter = { starter: 'Default' }
    add('webshop', 'Webshop', { dailyBudgetUSD: 20 }, undefined, { ...day, costMilliUSD: 20400 })
    add('shop', 'The shop', starter, { status: 'False', reason: 'Starting' })
    add('club', 'Club site', starter, {
      status: 'False',
      reason: 'StartFailed',
      message: "the project couldn't be set up: the Git host didn't answer.",
    })
    bring('webshop')
    api.add('agents', {
      metadata: { name: 'stand-in', namespace: 'webshop', uid: 's' },
      spec: { harness: 'stand-in' },
    })
    api.add('problems', {
      metadata: { name: 'tools', namespace: 'webshop', uid: 'a' },
      spec: { idea: 'x', dailyBudgetUSD: 5, agents: { planner: { name: 'stand-in' } } },
      status: { dailySpend: { ...day, costMilliUSD: 1200 } },
    })
    const session = await claim()
    const found = []
    const look = async ([width, height], colorScheme, setup) => {
      const page = await open(setup ? '/?area=settings&tab=setup' : SECTION, {
        session,
        viewport: { width, height },
        colorScheme,
        deviceScaleFactor: SHOTS ? 2 : 1,
      })
      const check = async (name) => {
        const { violations } = await new AxeBuilder({ page }).withTags(WCAG).analyze()
        for (const v of violations) found.push(`${name} ${width} ${colorScheme}: ${v.id} ${v.nodes[0].target}`)
        const wide = await page.evaluate(() => globalThis.document.documentElement.scrollWidth)
        if (wide > width) found.push(`${name} ${width} ${colorScheme}: scrolls sideways, ${wide}px`)
        if (!SHOTS) return
        await page.evaluate(() => globalThis.scrollTo(0, 0))
        await page.screenshot({
          path: path.join(SHOTS, `settings-projects-${name}-${width}-${colorScheme}.png`),
          fullPage: true,
        })
      }
      if (setup) {
        await button(page, 'No limit').waitFor()
        await check('setup')
        return page.context().close()
      }
      await button(page, /^Try again/).waitFor()
      await check('list')
      await button(page, 'New project').click()
      await page.locator('.settings-body form').waitFor()
      await check('new')
      await button(page, 'Cancel').click()
      await button(page, 'Change the daily budget of Webshop').click()
      await page.locator('.settings-body form').waitFor()
      await check('budget')
      await page.context().close()
    }
    const sizes = [
      [1440, 1000],
      [390, 844],
    ]
    for (const size of sizes) await Promise.all(['light', 'dark'].map((theme) => look(size, theme)))
    // Set up while the budget is still to be set: its row has two buttons.
    api.modify('projects', { ...api.get('projects', 'webshop', 'webshop'), spec: { displayName: 'Webshop' } })
    for (const size of sizes) await Promise.all(['light', 'dark'].map((theme) => look(size, theme, true)))
    assert.deepEqual(found, [])
  })

  it('asks for the Git host with no WCAG 2.1 AA violation, wide and on a phone, light and dark (#982)', async () => {
    api.add('projects', { metadata: { name: 'shop', namespace: 'shop', uid: 'p' }, spec: { displayName: 'The shop' } })
    bring('shop')
    second('work', 'shop')
    second('old', 'shop', true)
    const session = await claim()
    const found = []
    for (const [width, height] of [
      [1440, 1000],
      [390, 844],
    ])
      for (const colorScheme of ['light', 'dark']) {
        const page = await open('/?area=problems&ns=shop', {
          session,
          viewport: { width, height },
          colorScheme,
          deviceScaleFactor: SHOTS ? 2 : 1,
        })
        await button(page, 'New idea').first().click()
        await page.getByLabel('What is it for, and who uses it?').fill('Neighbours lend each other tools.')
        for (const host of ['work', 'old']) {
          await page.getByLabel('Git host').selectOption(host)
          const note = page.getByText('GitHub (old): thopus can’t sign in there. The host refused the token')
          assert.equal(await note.count(), host === 'old' ? 1 : 0)
          const { violations } = await new AxeBuilder({ page }).withTags(WCAG).analyze()
          for (const v of violations) found.push(`${host} ${width} ${colorScheme}: ${v.id} ${v.nodes[0].target}`)
          const wide = await page.evaluate(() => globalThis.document.documentElement.scrollWidth)
          if (wide > width) found.push(`${host} ${width} ${colorScheme}: scrolls sideways, ${wide}px`)
          if (!SHOTS) continue
          await page.getByLabel('Git host').scrollIntoViewIfNeeded()
          await page.screenshot({ path: path.join(SHOTS, `git-host-${host}-${width}-${colorScheme}.png`) })
        }
        await page.context().close()
      }
    assert.deepEqual(found, [])
  })
})
