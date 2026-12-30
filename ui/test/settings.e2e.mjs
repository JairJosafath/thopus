// End-to-end check of the forms in Settings (#940) with the built page and the server's own writes:
// one Git host, one environment and one chat connected against the fake API; a token that is
// nowhere on the page, in its storage or its address once sent; what a refusal half way says;
// and the sections for who may not write. Every token is made at run time.
//
// Needs a build and Chromium:  npm run test:e2e
// THOPUS_UI_SHOTS=DIR also saves pictures of each section and form in DIR, at 1440 and
// 390 px, light and dark; the tokens' fields are empty in them.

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

describe('Git hosts, environments and chat in Settings (#940)', () => {
  let api
  let ui
  let base
  let browser
  let session
  let sent
  const errors = []
  const logs = []

  before(async () => {
    browser = await launchChromium()
  })
  beforeEach(async () => {
    api = (await fixtureApi(Date.now())).api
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
    assert.ok(session)
    sent = []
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
    for (const token of sent) assert.ok(!logs.join('\n').includes(token), 'a token is in the log')
  })
  after(async () => browser?.close())

  async function open(tab, { signedIn = true, ...options } = {}) {
    const context = await browser.newContext({
      viewport: { width: 1440, height: 1000 },
      reducedMotion: 'reduce',
      ...options,
    })
    await context.addInitScript((token) => {
      globalThis.localStorage.setItem('thopus.role', 'operator')
      if (token) globalThis.sessionStorage.setItem('thopus.session', token)
    }, signedIn && session)
    const page = await context.newPage()
    page.setDefaultTimeout(10000)
    page.on('pageerror', (err) => errors.push(err.message))
    page.on('request', (r) => sent.length && assert.ok(!sent.some((t) => r.url().includes(t)), 'a token is in a URL'))
    await page.goto(`${base}/?area=settings&tab=${tab}`)
    return page
  }
  const button = (page, name) => page.getByRole('button', { name })
  const token = () => {
    sent.push(made())
    return sent.at(-1)
  }
  /** Neither the page, its fields nor its storage holds a token that was sent. */
  async function forgotten(page) {
    const kept = await page.evaluate(() =>
      JSON.stringify([
        { ...globalThis.localStorage },
        { ...globalThis.sessionStorage },
        globalThis.location.href,
        globalThis.document.documentElement.outerHTML,
        [...globalThis.document.querySelectorAll('input, textarea')].map((i) => i.value),
      ]),
    )
    assert.ok(sent.length)
    for (const t of sent) assert.ok(!kept.includes(t), 'the page keeps a token')
  }
  const stored = (name) => api.secrets.get(`${NS}/${name}`)
  const text = (secret, key) => Buffer.from(secret.data?.[key] ?? '', 'base64').toString() || secret.stringData?.[key]

  it('connects a Git host, whose token is stored once and forgotten by the page', async () => {
    const page = await open('git')
    await button(page, 'Connect a Git host').click()
    await page.getByLabel('Which one').selectOption('gitlab')
    // The first field has the focus, and the link follows the address typed.
    await page.getByLabel('Address').fill('https://git.example.com')
    const link = page.getByRole('link', { name: 'Make the token on GitLab' })
    assert.match(
      await link.getAttribute('href'),
      /^https:\/\/git\.example\.com\/-\/user_settings\/personal_access_tokens/,
    )
    await page.getByLabel('Group').fill('shop')
    await page.getByLabel('Its name here').fill('lab')
    await page.getByLabel('The account’s user name').fill('thopus-bot')
    const field = page.getByLabel('Token', { exact: true })
    assert.equal(await field.getAttribute('type'), 'password')
    await field.fill(token())
    await button(page, 'Connect').last().click()
    await page.getByRole('status').filter({ hasText: 'Connected.' }).waitFor()
    await page.getByRole('row', { name: /lab.*Has not answered yet/ }).waitFor()
    await forgotten(page)
    const host = api.get('gitproviders', 'lab')
    assert.equal(host.spec.url, 'https://git.example.com')
    assert.equal(text(stored(host.spec.credentialsSecretRef.name), 'token'), sent[0])
    assert.ok(api.writes.every((w) => w.as === OWNER))
  })

  it('adds an environment, changes who approves, and asks for the token again for a new address', async () => {
    // A place Argo CD deploys to is whoever runs the cluster's: it shows, with no button.
    api.add('deploytargets', {
      apiVersion: 'factory.thopus.io/v1beta1',
      kind: 'DeployTarget',
      metadata: { name: 'cluster', namespace: NS, uid: 'e2e-argo', generation: 1 },
      spec: { argoCD: { destination: { namespace: 'shop' } }, tier: 'production' },
    })
    const page = await open('environments')
    const argo = page.getByRole('row', { name: /^cluster/ })
    await argo.getByText('Whoever runs the cluster sets this one').waitFor()
    await button(page, 'Change prod').waitFor()
    assert.equal(await argo.getByRole('button').count(), 0)
    await button(page, 'Add an environment').click()
    await page.getByLabel('Repository').fill('shop/releases')
    await page.getByLabel('Its name here').fill('shop')
    await page.getByLabel('Token', { exact: true }).fill(token())
    await button(page, 'Add').last().click()
    await page.getByRole('status').filter({ hasText: 'Added.' }).waitFor()
    await page.getByRole('row', { name: /^shop.*Not checked yet/ }).waitFor()
    const first = api.get('deploytargets', 'shop').spec.credentialsSecretRef.name

    await button(page, 'Change shop').click()
    await page.getByLabel('Approval').selectOption('Required')
    await page.getByLabel('Settings of the place').fill('AlertEmail=alerts@example.com')
    await button(page, 'Save').click()
    await page.getByRole('status').filter({ hasText: 'shop is changed.' }).waitFor()
    const changed = api.get('deploytargets', 'shop').spec
    assert.deepEqual([changed.approval, changed.parameters], ['Required', { AlertEmail: 'alerts@example.com' }])
    assert.equal(changed.credentialsSecretRef.name, first)

    await button(page, 'Change the place of shop').click()
    await page.getByText('A new address needs its token again').waitFor()
    await page.getByLabel('Repository').fill('shop/elsewhere')
    assert.ok(await button(page, 'Change the place').last().isDisabled(), 'no new address without its token')
    await page.getByLabel('Token', { exact: true }).fill(token())
    await button(page, 'Change the place').last().click()
    await page.getByRole('status').filter({ hasText: 'thopus checks it now' }).waitFor()
    const moved = api.get('deploytargets', 'shop').spec
    assert.equal(moved.github.repository, 'shop/elsewhere')
    assert.notEqual(moved.credentialsSecretRef.name, first)
    await forgotten(page)
  })

  it('connects a chat and adds the person, who can leave again', async () => {
    // The demo's project has a chat, and a project has one.
    api.remove('chats', 'webshop')
    const page = await open('chat')
    await button(page, 'Connect a chat').click()
    await page.getByLabel('Start of the channels’ names').fill('shop')
    await page.getByLabel('Bot token').fill(token())
    await page.getByLabel('App token').fill(token())
    await page.getByLabel('Your member ID').fill('U012AB3CD')
    await button(page, 'Connect').last().click()
    await page.getByRole('status').filter({ hasText: 'Connected.' }).waitFor()
    const chat = () => api.get('chats', 'chat')
    assert.equal(chat().spec.slack.people[0].user, OWNER)
    await forgotten(page)

    await button(page, 'Change my entry').click()
    await page.getByLabel('Your member ID').fill('')
    await button(page, 'Save').click()
    await page.getByRole('status').filter({ hasText: 'Saved.' }).waitFor()
    assert.deepEqual(chat().spec.slack?.people ?? [], [])
    await button(page, 'Add me').waitFor()
  })

  it('says what a refusal at each step left, and a second try works', async () => {
    const page = await open('git')
    await button(page, 'Connect a Git host').click()
    await page.getByLabel('Organization').fill('shop')
    await page.getByLabel('Its name here').fill('hub')
    await page.getByLabel('The account’s user name').fill('ada')
    const go = async () => {
      await page.getByLabel('Token', { exact: true }).fill(token())
      await button(page, 'Connect').last().click()
    }
    const says = (words) => page.getByRole('alert').filter({ hasText: words }).waitFor()
    for (const [plural, words] of [
      ['projects', 'before the token was stored'],
      ['secrets', 'Nothing uses it'],
      ['gitproviders', 'removes the unused token after a day'],
    ]) {
      // The dry run passes; the real write is refused.
      api.refuseWrite((w) => w.path.includes(`/${plural}`) && !w.dryRun, 'no')
      await go()
      await says(words)
      assert.equal(api.get('gitproviders', 'hub'), undefined)
      assert.equal(await page.getByLabel('Token', { exact: true }).inputValue(), '')
      assert.equal(await page.getByLabel('Its name here').inputValue(), 'hub')
      await forgotten(page)
    }
    await go()
    await page.getByRole('status').filter({ hasText: 'Connected.' }).waitFor()
    assert.ok(api.get('gitproviders', 'hub'))
  })

  it('works by the keyboard alone', async () => {
    const page = await open('git')
    await button(page, 'Connect a Git host').focus()
    await page.keyboard.press('Enter')
    // A form that is cancelled gives the focus back to its button, one that is done to what it did.
    await button(page, 'Cancel').focus()
    await page.keyboard.press('Enter')
    const focused = () => page.evaluate(() => globalThis.document.activeElement.textContent)
    assert.equal(await focused(), 'Connect a Git host')
    await page.keyboard.press('Enter')
    const label = () => page.evaluate(() => globalThis.document.activeElement.labels?.[0]?.textContent ?? '')
    assert.match(await label(), /Which one/)
    await page.keyboard.press('Tab')
    assert.match(await label(), /Address/)
    await page.keyboard.press('Tab')
    await page.keyboard.type('shop')
    await page.keyboard.press('Tab')
    await page.keyboard.press('ControlOrMeta+A')
    await page.keyboard.type('hub')
    await page.keyboard.press('Tab') // the link to GitHub's page
    await page.keyboard.press('Tab')
    await page.keyboard.type('ada')
    await page.keyboard.press('Tab')
    await page.keyboard.type(token())
    await page.keyboard.press('Enter')
    await page.getByRole('status').filter({ hasText: 'Connected.' }).waitFor()
    assert.match(await focused(), /^Connected\./)
    assert.equal(api.get('gitproviders', 'hub').spec.owner, 'shop')
  })

  it('shows everything and no button to who may not write: Sign in, or who may', async () => {
    api.grantSettings(OWNER, false)
    const forms = /^(Connect|Add|Replace|Change)/
    for (const tab of ['git', 'environments', 'chat']) {
      const page = await open(tab)
      await page.getByText('You may look at these and not change them').first().waitFor()
      assert.equal(await page.locator('.settings-body').getByRole('button', { name: forms }).count(), 0)
      const out = await open(tab, { signedIn: false })
      await out.locator('.settings-body').getByRole('link', { name: 'Sign in' }).waitFor()
      assert.equal(await out.locator('.settings-body').getByRole('button', { name: forms }).count(), 0)
    }
  })

  it('has no WCAG 2.1 AA violation in any form, wide and on a phone, light and dark', async () => {
    const forms = {
      git: [
        ['connect', 'Connect a Git host'],
        ['token', 'Replace the token of'],
        ['address', 'Change the address of lab'],
      ],
      environments: [
        ['connect', 'Add an environment'],
        ['change', /^Change (?!the place)/],
        ['token', 'Replace the token of'],
        ['address', 'Change the place of'],
      ],
      chat: [
        ['me', /entry|Add me/],
        ['digest', 'How often news comes'],
        ['token', 'Replace the token of'],
      ],
    }
    const found = []
    // A host of one's own beside the built-in one, whose forms never show; the demo has the rest.
    api.add('gitproviders', {
      apiVersion: 'factory.thopus.io/v1beta1',
      kind: 'GitProvider',
      metadata: { name: 'github', namespace: NS, uid: 'e2e-github', generation: 1 },
      spec: {
        provider: 'github',
        owner: 'shop',
        credentialsSecretRef: { name: 'github' },
        packages: { npm: { scope: '@shop' } },
      },
      status: {
        operatorLogin: 'ada',
        conditions: [{ type: 'AgentAccess', status: 'False', reason: 'NeedsGitHubApp', message: 'no App' }],
      },
    })
    api.add('gitproviders', {
      apiVersion: 'factory.thopus.io/v1beta1',
      kind: 'GitProvider',
      metadata: { name: 'lab', namespace: NS, uid: 'e2e-lab', generation: 1 },
      spec: {
        provider: 'gitlab',
        url: 'https://git.example.com',
        owner: 'shop',
        credentialsSecretRef: { name: 'lab' },
      },
      status: {
        operatorLogin: 'thopus-bot',
        conditions: [{ type: 'AgentAccess', status: 'True', reason: 'Available', message: 'ok' }],
      },
    })
    const look = async ([width, height], theme, forms) => {
      const options = { viewport: { width, height }, colorScheme: theme, deviceScaleFactor: SHOTS ? 2 : 1 }
      for (const [tab, list] of Object.entries(forms)) {
        const page = await open(tab, options)
        const check = async (name) => {
          const { violations } = await new AxeBuilder({ page }).withTags(WCAG).analyze()
          for (const v of violations) found.push(`${tab} ${name} ${width} ${theme}: ${v.id} ${v.nodes[0].target}`)
          const wide = await page.evaluate(() => globalThis.document.documentElement.scrollWidth)
          if (wide > width) found.push(`${tab} ${name} ${width} ${theme}: scrolls sideways, ${wide}px`)
          // From the top, or the bars that stay in view stand in the middle of the picture.
          if (SHOTS) await page.evaluate(() => globalThis.scrollTo(0, 0))
          if (SHOTS)
            await page.screenshot({
              path: path.join(SHOTS, `settings-${tab}-${name}-${width}-${theme}.png`),
              fullPage: true,
            })
        }
        await button(page, list[0][1]).first().waitFor()
        if (list.length > 1) await check('list')
        for (const [name, press] of list) {
          await button(page, press).first().click()
          await page.locator('.settings-body form').waitFor()
          await check(name)
          await button(page, 'Cancel').click()
        }
        await page.context().close()
      }
    }
    const sizes = [
      [1440, 1000],
      [390, 844],
    ]
    for (const size of sizes) await Promise.all(['light', 'dark'].map((theme) => look(size, theme, forms)))
    // A chat is connected where the project has none.
    api.remove('chats', 'webshop')
    for (const size of sizes)
      await Promise.all(['light', 'dark'].map((theme) => look(size, theme, { chat: [['connect', 'Connect a chat']] })))
    assert.deepEqual(found, [])
  })
})
