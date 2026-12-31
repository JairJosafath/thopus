// End-to-end check of Alerts in Settings (#994) with the built page and the server's own writes: Alertmanager, Sentry
// and a tool that posts JSON each connected and disconnected; the word shown once, and nowhere after; a new word; two
// people at once; a write that stops halfway; a server without an address; who may not; a project that is being removed;
// and what somebody set by hand. No tool sends anything: the fake API takes the place of the cluster.
//
// Needs a build and Chromium:  npm run test:e2e
// THOPUS_UI_SHOTS=DIR also saves pictures of each in DIR, at 1440 and 390 px, light and dark, with the word covered.

import { AxeBuilder } from '@axe-core/playwright'
import assert from 'node:assert/strict'
import { randomBytes } from 'node:crypto'
import path from 'node:path'
import { after, afterEach, before, beforeEach, describe, it } from 'node:test'
import { fileURLToPath } from 'node:url'
import { SECRET } from '../account.mjs'
import { launchChromium } from '../scripts/browser.mjs'
import { createServer, resolveUpstream } from '../server.mjs'
import { REMOVING } from '../settings-remove-project.mjs'
import { fakeApi, listen } from './fakeApi.mjs'

const dist = path.join(path.dirname(fileURLToPath(import.meta.url)), '..', 'dist')
const HOME = 'thopus-system'
const OWNER = 'thopus:owner'
const WCAG = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa']
const SHOTS = process.env.THOPUS_UI_SHOTS
const ALERTS = 'https://alerts.example.com'
/** Words of the cluster that the section and its forms never say; "client secret" is Sentry's own name for it. */
const CLUSTER = /namespace|kubectl|(?<!client )secret|alertsource|\bspec\b|\boperator\b|\bUnits?\b|\bpods?\b/
const granted = { type: 'SettingsGranted', status: 'True', message: `User ${OWNER} may change this project's settings` }
const made = () => randomBytes(24).toString('base64url')
const ready = (status = 'True', reason = 'Receiving', message = '') => ({
  type: 'Ready',
  status,
  reason,
  message,
  observedGeneration: 1,
})
const BY_HAND = {
  type: 'generic',
  secretRef: { name: 'pager' },
  unitLabel: 'service',
  routes: [{ unit: 'orders-api', namespace: 'shop' }],
  dailyLimit: 2,
}

describe('Alerts in Settings (#994)', () => {
  let api
  let ui
  let base
  let browser
  let session
  let upstream
  const extra = []
  const logs = []
  const errors = []
  /** What the page asked and was told, but for the one request each word goes out in. */
  let traffic = []

  const serve = (alertsURL) =>
    createServer({
      distDir: dist,
      upstream,
      log: (line) => logs.push(line),
      actions: 'account',
      account: { namespace: HOME },
      alertsURL,
    })
  before(async () => {
    browser = await launchChromium()
  })
  beforeEach(async () => {
    logs.length = 0
    traffic = []
    api = fakeApi(HOME)
    api.grantSettings(OWNER)
    api.addSecret(HOME, SECRET)
    upstream = resolveUpstream({ K8S_API: await listen(api.server) })
    ui = serve(ALERTS)
    base = (await listen(ui)).replace('127.0.0.1', 'localhost')
    await fetch(`${base}/ui/session`)
    const code = Buffer.from(api.secrets.get(`${HOME}/${SECRET}`).data['setup-code'], 'base64').toString()
    const res = await fetch(`${base}/ui/account/claim`, {
      method: 'POST',
      headers: { 'content-type': 'application/json' },
      body: JSON.stringify({ code, password: made() }),
    })
    session = (await res.json()).token
    project('shop', 'The shop')
    add('units', 'orders-api', { type: 'api' })
    add('crews', 'orders-api', { unitRef: { name: 'orders-api' }, implementer: { name: 'a' }, reviewer: { name: 'b' } })
  })
  const close = async (server) => {
    server?.closeAllConnections()
    await new Promise((r) => (server ? server.close(r) : r()))
  }
  afterEach(async () => {
    for (const context of browser.contexts()) await context.close()
    for (const server of [ui, ...extra.splice(0), api.server]) await close(server)
    assert.deepEqual(errors.splice(0), [])
  })
  after(async () => browser?.close())

  const add = (plural, name, spec, status, metadata = {}, ns = 'shop') =>
    api.add(plural, {
      metadata: {
        name,
        namespace: ns,
        uid: `uid-${ns}-${name}`,
        creationTimestamp: '2026-07-01T10:00:00Z',
        ...metadata,
      },
      spec,
      status,
    })
  const project = (name, displayName, metadata) =>
    add('projects', name, { displayName }, { conditions: [granted] }, metadata, name)
  const source = (name) => api.get('alertsources', name, 'shop')
  const stored = (name) => {
    const { data } = api.secrets.get(`shop/${source(name).spec.secretRef.name}`)
    return Object.fromEntries(Object.entries(data).map(([k, v]) => [k, Buffer.from(v, 'base64').toString()]))
  }

  async function open({ signedIn = true, advanced, at = base, ...options } = {}) {
    const context = await browser.newContext({
      viewport: { width: 1440, height: 1000 },
      reducedMotion: 'reduce',
      ...options,
    })
    await context.addInitScript(
      ([token, on]) => {
        if (on) globalThis.localStorage.setItem('thopus.advanced', 'on')
        if (token) globalThis.sessionStorage.setItem('thopus.session', token)
      },
      [signedIn && session, advanced],
    )
    const page = await context.newPage()
    page.setDefaultTimeout(10000)
    page.on('pageerror', (err) => errors.push(err.message))
    page.on('console', (message) => traffic.push(message.text()))
    page.on('request', (r) => traffic.push(r.url()))
    page.on('response', async (r) => {
      if (r.url().includes('/ui/')) traffic.push(await r.text().catch(() => ''))
    })
    await page.goto(`${at}/?project=shop&area=settings&tab=alerts`)
    await page.getByRole('heading', { name: 'Alerts', exact: true }).waitFor()
    return page
  }
  const button = (page, name) => page.getByRole('button', { name })
  const field = (page, name) => page.getByLabel(name, { exact: true })
  const said = (page, text) => page.getByRole('status').filter({ hasText: text }).waitFor()
  const alert = (page, text) => page.getByRole('alert').filter({ hasText: text }).waitFor()
  const line = (page, label) =>
    page
      .locator('.settings-copied')
      .filter({ has: page.getByText(label, { exact: true }) })
      .locator('code')
  /** The word is on no page, in no field, in no storage, in no address, and in nothing the server said, wrote or logged. */
  async function nowhere(page, value) {
    const kept = await page.evaluate(() =>
      JSON.stringify([
        { ...globalThis.localStorage },
        { ...globalThis.sessionStorage },
        globalThis.document.cookie,
        globalThis.history.state,
        [...globalThis.document.querySelectorAll('input, textarea')].map((f) => f.value),
      ]),
    )
    const objects = JSON.stringify(api.writes.filter((w) => !w.path.endsWith('/secrets')))
    for (const text of [await page.content(), page.url(), kept, objects, ...traffic, ...logs])
      for (const form of [value, Buffer.from(value).toString('base64'), encodeURIComponent(value)])
        assert.ok(!text.includes(form), 'the word is somewhere')
  }
  async function connect(page, tool, { name, secret } = {}) {
    await button(page, 'Connect a tool').click()
    await field(page, 'Which one').selectOption({ label: tool })
    if (name) await field(page, 'Its name here (optional)').fill(name)
    if (secret) await field(page, 'The integration’s client secret').fill(secret)
    await button(page, /^Connect$/).click()
  }
  async function disconnect(page, name) {
    await button(page, `Disconnect ${name} from The shop`).click()
    await page.getByText('This can’t be undone.').waitFor()
    await button(page, /^Disconnect$/).click()
    await said(page, `${name} is disconnected`)
    assert.equal(source(name), undefined)
  }

  for (const [tool, name] of [
    ['Alertmanager', 'alertmanager'],
    ['Anything else that posts JSON', 'alerts'],
  ])
    it(`connects ${tool}, shows its word once, and disconnects it`, async () => {
      const page = await open()
      await page.getByText('No tool sends its alerts here.').waitFor()
      await connect(page, tool)
      const word = await line(page, 'The word').innerText()
      assert.match(word, /^[A-Za-z0-9_-]{43}$/)
      assert.deepEqual(stored(name), { token: word })
      assert.equal(await line(page, 'The address').innerText(), `${ALERTS}/alerts/shop/${name}`)
      await page.getByText('This is the only time it is shown').waitFor()
      await said(page, 'Nothing has come in yet.')
      assert.match(await page.locator('.settings-commands').innerText(), /alerts\.example\.com/)
      assert.ok(!(await page.locator('.settings-commands').innerText()).includes(word))
      // The card that shows it has the focus, for who can't see it appear.
      assert.ok(await page.evaluate(() => globalThis.document.activeElement?.classList.contains('settings-set-up')))

      // Something came in: the page says so by itself.
      const now = structuredClone(source(name))
      const status = { conditions: [ready()], deliveries: 1, lastDeliveryTime: new Date().toISOString() }
      api.modify('alertsources', { ...now, status })
      await page.getByText('Something came in once').waitFor()

      await button(page, 'I have copied the word').click()
      await nowhere(page, word)
      await button(page, `How to set it up of ${name} in The shop`).click()
      await page.getByRole('heading', { name: /^How to set up/ }).waitFor()
      assert.equal(await line(page, 'The word').count(), 0)
      await nowhere(page, word)
      await page.reload()
      await button(page, `Disconnect ${name} from The shop`).waitFor()
      await nowhere(page, word)
      await disconnect(page, name)
      assert.ok(api.writes.every((w) => w.as === OWNER))
    })

  it('connects Sentry with the client secret Sentry made, which nobody reads back', async () => {
    const page = await open()
    await button(page, 'Connect a tool').click()
    await field(page, 'Which one').selectOption({ label: 'Sentry' })
    // Sentry needs the address first.
    assert.equal(await line(page, 'The address').innerText(), `${ALERTS}/alerts/shop/sentry`)
    await field(page, 'Its name here (optional)').fill('web-errors')
    assert.equal(await line(page, 'The address').innerText(), `${ALERTS}/alerts/shop/web-errors`)
    assert.ok(await button(page, /^Connect$/).isDisabled())
    const secret = made()
    await field(page, 'The integration’s client secret').fill(secret)
    await button(page, /^Connect$/).click()
    await said(page, 'web-errors is connected. Nothing has come in yet')
    assert.deepEqual(stored('web-errors'), { secret })
    await nowhere(page, secret)

    await button(page, 'Replace the client secret of web-errors in The shop').click()
    const next = made()
    await field(page, 'The integration’s client secret').fill(next)
    await button(page, /^Replace the client secret$/).click()
    await said(page, 'The client secret is replaced.')
    assert.deepEqual(stored('web-errors'), { secret: next })
    await nowhere(page, next)
    await disconnect(page, 'web-errors')
  })

  it('forgets the word with another form, another section, another page and a sign-out', async () => {
    const page = await open()
    const leaves = [
      () => button(page, 'Connect a tool').click(),
      () => page.getByRole('link', { name: 'Chat', exact: true }).click(),
      () => page.evaluate(() => globalThis.dispatchEvent(new globalThis.PageTransitionEvent('pagehide'))),
      async () => {
        await page.getByRole('link', { name: /Owner/ }).first().click()
        await button(page, /^Sign out$/).click()
        await page.locator('.account-signin').first().waitFor()
      },
    ]
    for (const [i, leave] of leaves.entries()) {
      if (i) await page.goto(`${base}/?project=shop&area=settings&tab=alerts`)
      await connect(page, 'Alertmanager', { name: `one-${i}` })
      const word = await line(page, 'The word').innerText()
      await leave()
      await line(page, 'The word').waitFor({ state: 'detached' })
      await nowhere(page, word)
      // Back to where it was shown, once there is a page before this one.
      if (!i) continue
      await page.goBack()
      await nowhere(page, word)
    }
  })

  it('says what an alert sets going and who pays before a tool is connected', async () => {
    const page = await open()
    await button(page, 'Connect a tool').click()
    await page.getByText('The issue waits until a person accepts it.').waitFor()
    await page.getByText('it runs on this project’s model keys').waitFor()
    add('crews', 'web', {
      unitRef: { name: 'web' },
      implementer: { name: 'a' },
      reviewer: { name: 'b' },
      triager: { name: 'c' },
    })
    await page.getByText('An agent sorts new issues for web, so there agents can start on a fix').waitFor()
  })

  it('makes a new word, and keeps what somebody set by hand', async () => {
    add('alertsources', 'pager', BY_HAND, { conditions: [ready('False', 'SecretMissing')] })
    const page = await open()
    await page.getByText('Its word is gone').waitFor()
    await page.getByText('Somebody set more for it by hand').waitFor()
    await page.getByText('1 rule that says which part gets which alerts').waitFor()
    await button(page, 'Make a new word of pager in The shop').click()
    await page.getByText('has to send the new one instead').waitFor()
    await button(page, /^Make a new word$/).click()
    const word = await line(page, 'The word').innerText()
    assert.deepEqual(source('pager').spec, { ...BY_HAND, secretRef: source('pager').spec.secretRef })
    assert.deepEqual(stored('pager'), { token: word })
    await button(page, 'I have copied the word').click()
    await nowhere(page, word)
  })

  it('undoes nobody’s word unseen: the second of two people is told', async () => {
    add('alertsources', 'pager', BY_HAND, { conditions: [ready()] })
    const [one, two] = [await open(), await open()]
    for (const page of [one, two]) await button(page, 'Make a new word of pager in The shop').click()
    await button(one, /^Make a new word$/).click()
    const word = await line(one, 'The word').innerText()
    // Its page has read the change, which moves the button (#1052): the form still holds to what it was opened with.
    await two.getByText('Being checked').waitFor()
    await button(two, /^Make a new word$/).click()
    await alert(two, 'Somebody changed it while this was open')
    assert.equal(await line(two, 'The word').count(), 0)
    assert.deepEqual(stored('pager'), { token: word })

    // The same with a name: the second one is told that it is taken.
    for (const page of [one, two]) {
      await page.reload()
      await button(page, 'Connect a tool').click()
    }
    await button(one, /^Connect$/).click()
    const first = await line(one, 'The word').innerText()
    await field(two, 'Its name here (optional)').fill('alertmanager')
    await button(two, /^Connect$/).click()
    await alert(two, 'There is one with that name already')
    assert.deepEqual(stored('alertmanager'), { token: first })
  })

  it('says what a write that stopped halfway left, and mends it from the page', async () => {
    const page = await open()
    let n = 0
    api.refuseWrite(({ path: at, dryRun }) => at.endsWith('/alertsources') && !dryRun && !n++, 'not now')
    await connect(page, 'Alertmanager')
    await alert(page, 'It stopped after the word was stored and before anything used it')
    assert.equal(await line(page, 'The word').count(), 0)
    await button(page, /^Connect$/).click()
    const mended = await line(page, 'The word').innerText()
    assert.deepEqual(stored('alertmanager'), { token: mended })

    // The server never answered, and it is there: with a word nobody has seen.
    await page.route('**/ui/settings/shop/alerts', async (route) => {
      await route.fetch()
      await route.abort()
    })
    await connect(page, 'Alertmanager', { name: 'second' })
    await alert(page, 'it may be connected, with a word that nobody has seen')
    await button(page, 'Cancel').click()
    await button(page, 'Make a new word of second in The shop').click()
    await button(page, /^Make a new word$/).click()
    const word = await line(page, 'The word').innerText()
    assert.deepEqual(stored('second'), { token: word })
  })

  it('has no form where the server has no address, but still disconnects', async () => {
    add('alertsources', 'pager', BY_HAND, { conditions: [ready('False', 'ReceiverOff')] })
    const bare = serve(undefined)
    extra.push(bare)
    const page = await open({ at: (await listen(bare)).replace('127.0.0.1', 'localhost') })
    await page.getByText('thopus has no address that alerts can be sent to').waitFor()
    for (const name of ['Connect a tool', /^Make a new word/, /^How to set it up/])
      assert.equal(await button(page, name).count(), 0)
    await disconnect(page, 'pager')
  })

  it('offers nothing new in a project that is being removed, nor to who may not', async () => {
    add('alertsources', 'pager', BY_HAND, { conditions: [ready()] })
    project('shop', 'The shop', { annotations: { [REMOVING]: new Date().toISOString() } })
    let page = await open()
    await page.getByText('The shop is being removed, so nothing new is connected there.').waitFor()
    await button(page, 'Disconnect pager from The shop').waitFor()
    assert.equal(await button(page, 'Connect a tool').count(), 0)
    assert.equal(await button(page, /^Make a new word/).count(), 0)

    project('shop', 'The shop')
    api.grantSettings(OWNER, false)
    page = await open()
    await page.getByText(/You may look at these and not change them/).waitFor()
    assert.equal(await button(page, /^(Connect a tool|Disconnect|Make a new word)/).count(), 0)
    page = await open({ signedIn: false })
    await page.getByText('to connect or disconnect a tool that sends alerts.').waitFor()
    assert.equal(await button(page, /^(Connect a tool|Disconnect|Make a new word)/).count(), 0)
  })

  it('reads well in each state: no word of the cluster, no barrier, and nothing wider than a phone', async () => {
    const ago = (min) => new Date(Date.now() - min * 60_000).toISOString()
    const many = {
      conditions: [ready()],
      deliveries: 14,
      lastDeliveryTime: ago(12),
      unmatched: { count: 2, lastTime: ago(300), message: 'alert "DiskFull" names no Unit' },
    }
    /** Connects one of its own: two pages at once would take the same name. */
    let n = 0
    const fresh = (tool) => (page) => connect(page, tool, { name: `tool-${++n}` })
    const bare = serve(undefined)
    extra.push(bare)
    const states = {
      empty: [() => {}],
      list: [
        () => {
          add('alertsources', 'alertmanager', { type: 'alertmanager', secretRef: { name: 'x' } }, many)
          add('alertsources', 'pager', BY_HAND, { conditions: [ready('False', 'SecretMissing')] })
          add('alertsources', 'web-errors', { type: 'sentry', secretRef: { name: 'x' } }, { conditions: [ready()] })
        },
      ],
      connect: [undefined, (page) => button(page, 'Connect a tool').click()],
      sentry: [
        undefined,
        async (page) => {
          await button(page, 'Connect a tool').click()
          await field(page, 'Which one').selectOption({ label: 'Sentry' })
        },
      ],
      word: [undefined, fresh('Alertmanager')],
      json: [undefined, fresh('Anything else that posts JSON')],
      'new-word': [undefined, (page) => button(page, 'Make a new word of pager in The shop').click()],
      'set-up-sentry': [undefined, (page) => button(page, 'How to set it up of web-errors in The shop').click()],
      disconnect: [undefined, (page) => button(page, 'Disconnect pager from The shop').click()],
      taken: [
        undefined,
        async (page) => {
          await connect(page, 'Alertmanager', { name: 'pager' })
          await page.getByRole('alert').waitFor()
        },
      ],
      'signed-out': [undefined, undefined, { signedIn: false }],
      'no-address': [undefined, undefined, { at: (await listen(bare)).replace('127.0.0.1', 'localhost') }],
      removing: [() => project('shop', 'The shop', { annotations: { [REMOVING]: ago(1) } })],
    }
    const look = async (state, act, width, colorScheme, options) => {
      const at = `${state} ${width} ${colorScheme}`
      const scale = SHOTS ? 2 : 1
      const page = await open({ viewport: { width, height: 1000 }, colorScheme, deviceScaleFactor: scale, ...options })
      // The list is there, or what stands in its place.
      await page
        .locator('.settings-body')
        .getByText(state === 'empty' ? 'No tool sends' : 'web-errors')
        .first()
        .waitFor()
      await act?.(page)
      const word = line(page, 'The word')
      if (state === 'word' || state === 'json') await word.waitFor()
      const text = await page.locator('.settings-body').innerText()
      assert.doesNotMatch(text.replaceAll('"unit"', '').replace('credentials_file', ''), CLUSTER, state)
      // The page hides what sticks out of a card, so each thing is asked where it ends.
      const out = await page
        .locator('.settings-card')
        .evaluateAll((cards) =>
          cards.flatMap((card) =>
            [...card.querySelectorAll('p, button, input, select, code, pre, li, dd')]
              .filter((e) => e.getBoundingClientRect().right > card.getBoundingClientRect().right)
              .map((e) => e.textContent),
          ),
        )
      assert.deepEqual(out, [], `${at}: out of its card`)
      const { violations } = await new AxeBuilder({ page }).include('.settings-body').withTags(WCAG).analyze()
      assert.deepEqual(
        violations.map((v) => `${at}: ${v.id} ${v.nodes[0].target}`),
        [],
      )
      if (SHOTS) {
        // No picture shows a word, not even one that a test made.
        if (await word.count()) await word.evaluate((e) => (e.textContent = '(covered in this picture)'))
        // The header sticks to where the page is scrolled to: out of the picture at the top.
        await page.evaluate(() => globalThis.scrollTo(0, 0))
        await page.screenshot({ path: path.join(SHOTS, `alerts-${state}-${width}-${colorScheme}.png`), fullPage: true })
      }
      await page.context().close()
    }
    for (const [state, [prepare, act, options]] of Object.entries(states)) {
      prepare?.()
      for (const width of [1440, 390]) {
        await Promise.all(['light', 'dark'].map((theme) => look(state, act, width, theme, options)))
        for (; n; n--) api.remove('alertsources', `tool-${n}`, 'shop')
      }
    }
  })
})
