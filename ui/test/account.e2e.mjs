// End-to-end check of the built-in account (#934) with the built page: the
// installer's link sets the first password, its code leaves the address at once,
// a write goes out as thopus:owner, a wrong password slows the next, a new one
// ends the other sessions, and a claim that someone else made first is said.
// Every code and password is made at run time.
//
// Needs a build and Chromium:  npm run test:e2e
// THOPUS_UI_SHOTS=DIR also saves pictures of the sign-in page in DIR, at 1440 and
// 390 px, light and dark; its fields are masked, so none shows a code or a password.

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
const NS = 'thopus-system'
const SPEC = 'orders-api-21-spec'
const WCAG = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa']
const SHOTS = process.env.THOPUS_UI_SHOTS
const made = () => randomBytes(18).toString('base64url')

describe('Signing in with the built-in account (#934)', () => {
  let api
  let apiUrl
  let ui
  let base
  let browser
  let password
  const errors = []
  const logs = []

  before(async () => {
    api = (await fixtureApi(Date.now())).api
    apiUrl = await listen(api.server)
    browser = await launchChromium()
  })
  beforeEach(async () => {
    api.addSecret(NS, SECRET)
    password = made()
    ui = createServer({
      distDir: dist,
      upstream: resolveUpstream({ K8S_API: apiUrl }),
      log: (line) => logs.push(line),
      actions: 'account',
      account: { namespace: NS },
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
    assert.deepEqual(errors.splice(0), [])
  })
  after(async () => {
    await browser?.close()
    await close(api?.server)
  })

  const secret = (key) => Buffer.from(api.secrets.get(`${NS}/${SECRET}`)?.data[key] ?? '', 'base64').toString()
  /** The code the installer would print: the server fills the empty Secret when it is first asked. */
  async function setupCode() {
    await fetch(`${base}/ui/session`)
    return secret('setup-code')
  }
  async function open(query = '/', options = {}) {
    const context = await browser.newContext({
      viewport: { width: 1440, height: 1000 },
      reducedMotion: 'reduce',
      ...options,
    })
    await context.addInitScript(() => globalThis.localStorage.setItem('thopus.role', 'approver'))
    const page = await context.newPage()
    page.on('pageerror', (err) => errors.push(err.message))
    await page.goto(`${base}${query}`)
    return page
  }
  const title = (page, name) => page.getByRole('heading', { level: 1, name }).waitFor({ timeout: 10000 })
  const owner = (page) => page.locator('.account-name', { hasText: 'Owner' }).waitFor()
  const token = (page) => page.evaluate(() => globalThis.sessionStorage.getItem('thopus.session'))
  const post = (route, body) =>
    fetch(`${base}/ui/account/${route}`, {
      method: 'POST',
      headers: { 'content-type': 'application/json' },
      body: JSON.stringify(body),
    })
  async function claimed() {
    assert.equal((await post('claim', { code: await setupCode(), password })).status, 200)
  }
  async function signIn(page, word = password) {
    await page.getByLabel('Password').fill(word)
    await page.getByRole('button', { name: 'Sign in' }).click()
  }

  it('sets the password with the installer’s link, whose code leaves the address at once, and writes as the owner', async () => {
    const code = await setupCode()
    const page = await open(`/#setup=${code}`)
    await title(page, 'Make this thopus yours')
    assert.equal(page.url(), `${base}/?area=signin`)
    assert.equal(await page.getByLabel('Setup code').inputValue(), code)
    assert.equal(await page.getByLabel('Setup code').getAttribute('type'), 'password')

    await page.getByLabel('Choose a password').fill(password)
    await page.getByLabel('The same password again').fill(`${password}x`)
    await page.getByRole('button', { name: 'Set the password and sign in' }).click()
    await page.getByRole('alert').filter({ hasText: 'The two passwords are not the same.' }).waitFor()
    assert.equal(secret('password-hash'), '')

    await page.getByLabel('The same password again').fill(password)
    await page.getByRole('button', { name: 'Set the password and sign in' }).click()
    await owner(page)
    await page.waitForURL(/area=settings&tab=setup/)
    assert.equal(secret('setup-code'), '')
    assert.deepEqual(await page.context().cookies(), [])
    const kept = await page.evaluate(() =>
      JSON.stringify([{ ...globalThis.localStorage }, globalThis.document.body.innerHTML]),
    )
    for (const [what, value] of [
      ['code', code],
      ['password', password],
      ['token', await token(page)],
    ])
      assert.ok(value && !kept.includes(value), `the page shows or keeps the ${what}`)

    await page.goto(`${base}/?area=decisions`)
    await page.locator('.chips .chip', { hasText: /^Specs\d+$/ }).click()
    await page.locator('[role="option"]').first().click()
    await page.locator('.decisions-pane').getByRole('button', { name: 'Approve spec' }).click()
    await page.getByRole('status').filter({ hasText: 'You approved this spec as thopus:owner.' }).waitFor()
    assert.equal(api.writes.at(-1).as, 'thopus:owner')
    const annotations = api.get('tasks', SPEC).metadata.annotations
    assert.equal(annotations['factory.thopus.io/approve-spec-by'], 'thopus:owner')
  })

  it('takes the link in a tab that is open already', async () => {
    const page = await open('/?area=problems')
    await page.locator('.account-signin').waitFor()
    const code = await setupCode()
    await page.goto(`${base}/?area=problems#setup=${code}`)
    await title(page, 'Make this thopus yours')
    assert.ok(!page.url().includes('setup='))
    assert.equal(await page.getByLabel('Setup code').inputValue(), code)
  })

  it('says that a code is wrong, and that someone else was first', async () => {
    const page = await open(`/#setup=${made()}`)
    const send = async () => {
      await page.getByLabel('Choose a password').fill(password)
      await page.getByLabel('The same password again').fill(password)
      await page.getByRole('button', { name: 'Set the password and sign in' }).click()
    }
    await title(page, 'Make this thopus yours')
    await send()
    await page.getByRole('alert').filter({ hasText: 'That is not the setup code.' }).waitFor()
    await claimed()
    await send()
    await title(page, 'Sign in')
    await page.getByRole('alert').filter({ hasText: 'Someone else set the password first.' }).waitFor()
    assert.equal(await token(page), null)
  })

  it('signs in later, slowed after wrong passwords, and goes back to the page it came from', async () => {
    await claimed()
    const page = await open('/?area=agents&tab=work')
    await page.locator('.account-signin').click()
    await title(page, 'Sign in')
    assert.equal(await page.locator('.account-signin').count(), 0)
    for (let i = 1; i <= 5; i++) {
      await signIn(page, made())
      await page.getByRole('alert').filter({ hasText: 'That is not the password' }).waitFor()
      assert.equal(await page.getByLabel('Password').inputValue(), '')
    }
    // Shut for a second: the right one is refused too, and the page counts it down.
    await signIn(page)
    await page.getByRole('alert').filter({ hasText: 'Too many tries.' }).waitFor()
    await page.getByRole('button', { name: 'Sign in', exact: true }).waitFor()
    await signIn(page)
    await owner(page)
    await page.waitForURL(/area=agents&tab=work/)
    // A reload keeps the session; a new tab of its own has none.
    await page.reload()
    await owner(page)
    const other = await page.context().newPage()
    await other.goto(`${base}/`)
    await other.locator('.account-signin').waitFor()
  })

  it('changes the password, which ends the other sessions, and signs out everywhere', async () => {
    await claimed()
    const [one, two] = [await open('/?area=signin'), await open('/?area=signin')]
    for (const page of [one, two]) {
      await signIn(page)
      await owner(page)
    }
    await one.goto(`${base}/?area=account`)
    const next = made()
    await one.getByRole('button', { name: 'Change password' }).click()
    const form = one.locator('.setting-row-form')
    await form.getByLabel('The password you have now').fill(made())
    await form.getByLabel('Choose a password').fill(next)
    await form.getByLabel('The same password again').fill(next)
    await form.getByRole('button', { name: 'Change password' }).click()
    await form.getByRole('alert').filter({ hasText: 'That is not the password you have now' }).waitFor()
    await form.getByLabel('The password you have now').fill(password)
    await form.getByRole('button', { name: 'Change password' }).click()
    await one.getByRole('status').filter({ hasText: 'Changed. Every other sign-in has ended.' }).waitFor()
    await one.reload()
    await owner(one)
    await two.reload()
    await two.locator('.account-signin').first().waitFor()
    assert.equal(await token(two), null)

    await one.getByRole('button', { name: 'Sign out everywhere' }).click()
    await one.locator('.account-signin').first().waitFor()
    assert.equal(await token(one), null)
  })

  it('signs out of this tab', async () => {
    await claimed()
    const page = await open('/?area=signin')
    await signIn(page)
    await owner(page)
    const old = await token(page)
    await page.goto(`${base}/?area=account`)
    await page.getByRole('button', { name: 'Sign out', exact: true }).click()
    await page.locator('.account-signin').first().waitFor()
    assert.equal(await token(page), null)
    const session = await fetch(`${base}/ui/session`, { headers: { 'x-thopus-session': old } })
    assert.equal((await session.json()).user, null)
  })

  it('has no WCAG 2.1 AA violation on the sign-in page and the account, wide and on a phone, light and dark', async () => {
    const found = []
    for (const [width, height] of [
      [1440, 1000],
      [390, 844],
    ])
      for (const theme of ['light', 'dark']) {
        api.addSecret(NS, SECRET)
        const look = async (page, name) => {
          const { violations } = await new AxeBuilder({ page }).withTags(WCAG).analyze()
          for (const v of violations) found.push(`${name} ${width} ${theme}: ${v.id} ${v.nodes[0].target}`)
          const wide = await page.evaluate(() => globalThis.document.documentElement.scrollWidth)
          if (wide > width) found.push(`${name} ${width} ${theme}: scrolls sideways, ${wide}px`)
          if (SHOTS) await page.screenshot({ path: path.join(SHOTS, `signin-${name}-${width}-${theme}.png`) })
        }
        const options = { viewport: { width, height }, colorScheme: theme, deviceScaleFactor: SHOTS ? 2 : 1 }
        const page = await open(`/#setup=${await setupCode()}`, options)
        await title(page, 'Make this thopus yours')
        await page.getByLabel('Choose a password').fill(password)
        await page.getByLabel('The same password again').fill(password)
        await look(page, 'claim')
        await page.getByLabel('Setup code').fill(made())
        await page.getByRole('button', { name: 'Set the password and sign in' }).click()
        await page.getByRole('alert').waitFor()
        await look(page, 'wrong-code')
        await claimed()
        await page.goto(`${base}/?area=signin`)
        await title(page, 'Sign in')
        await look(page, 'later')
        for (let wrong = 0; wrong < 8; wrong++) {
          const res = await post('signin', { password: made() })
          if (res.status === 429) {
            await new Promise((r) => setTimeout(r, Number(res.headers.get('retry-after')) * 1000))
            wrong--
          }
        }
        await signIn(page, made())
        await page.getByRole('button', { name: /^Try again in \d+ s$/ }).waitFor()
        await look(page, 'slowed')
        await page.getByRole('button', { name: 'Sign in', exact: true }).waitFor({ timeout: 15000 })
        await signIn(page)
        await owner(page)
        await page.goto(`${base}/?area=account`)
        await page.getByRole('button', { name: 'Change password' }).click()
        await look(page, 'account')
        await page.context().close()
      }
    assert.deepEqual(found, [])
  })

  it('logged no code, password, hash or key', () => {
    assert.ok(logs.length > 0)
    for (const line of logs) assert.doesNotMatch(line, /[\w-]{24,}/)
  })
})
