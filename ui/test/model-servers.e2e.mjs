// End-to-end check of Settings, Model servers (#994, step 15) with the built page and the server's own
// writes against the fake API: one server without a key and one with, an agent that chooses it, a changed
// address that asks for the key again, a removal that names who uses it, and what the page says before a
// save. Every key is made at run time, and none is on the page, in its storage or in the log once sent.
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
import { keyFile } from '../model-servers.mjs'
import { launchChromium } from '../scripts/browser.mjs'
import { createServer, resolveUpstream } from '../server.mjs'
import { listen } from './fakeApi.mjs'
import { fixtureApi } from './fixture.mjs'

const dist = path.join(path.dirname(fileURLToPath(import.meta.url)), '..', 'dist')
const HOME = 'thopus-system'
const KEYS = 'claude-credentials'
const LIST = 'thopus-models'
const OWNER = 'thopus:owner'
const WCAG = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa']
const SHOTS = process.env.THOPUS_UI_SHOTS
const LOCAL = 'http://ollama.models.svc:11434/v1'
const URL_1 = 'https://llm.example.com/v1'
const URL_2 = 'https://llm-2.example.com/v1'
const made = () => randomBytes(18).toString('base64url')

describe('Model servers in Settings (#994)', () => {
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
    api.addSecret(HOME, KEYS)
    api.addConfigMap(HOME, LIST)
    // As the chart starts the model proxy.
    api.pods.push({
      metadata: { name: 'c4-model-proxy-1' },
      spec: {
        containers: [{ args: [`--named-upstream=openai=${URL_1},auth=bearer`, '--allow-private=*.models.svc'] }],
        volumes: [{ name: 'credentials', secret: { secretName: KEYS } }],
      },
    })
    ui = createServer({
      distDir: dist,
      upstream: resolveUpstream({ K8S_API: await listen(api.server) }),
      log: (line) => logs.push(line),
      actions: 'account',
      account: { namespace: HOME },
      credentials: { names: [KEYS], namespace: HOME },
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
    for (const key of sent) assert.ok(!logs.join('\n').includes(key), 'a key is in the log')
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
    await page.goto(`${base}/?area=settings&tab=${tab}`)
    return page
  }
  const button = (page, name, options) => page.getByRole('button', { name, ...options })
  const label = (page, name) => page.getByLabel(name, { exact: true })
  const row = (page, name) => page.getByRole('row', { name })
  const said = (page, hasText) => page.getByRole('status').filter({ hasText }).waitFor()
  const key = () => {
    sent.push(made())
    return sent.at(-1)
  }
  async function forgotten(page) {
    const kept = await page.evaluate(() =>
      JSON.stringify([
        { ...globalThis.localStorage },
        { ...globalThis.sessionStorage },
        globalThis.location.href,
        globalThis.document.documentElement.outerHTML,
        [...globalThis.document.querySelectorAll('input')].map((i) => i.value),
      ]),
    )
    assert.ok(sent.length)
    for (const k of sent) assert.ok(!kept.includes(k), 'the page keeps a key')
  }
  const entry = (name) => JSON.parse(api.configMaps.get(`${HOME}/${LIST}`).data?.[name] ?? 'null')
  const secret = () => api.secrets.get(`${HOME}/${KEYS}`)
  const held = () => Object.keys(secret().data ?? {})
  const stored = (file) => Buffer.from(secret().data[file], 'base64').toString()
  /** Puts a server and its key there, as an earlier save did. */
  const put = (name, { url = URL_1, auth = 'bearer', price = null } = {}) => {
    const data = { ...api.configMaps.get(`${HOME}/${LIST}`).data, [name]: JSON.stringify({ url, auth, price }) }
    api.addConfigMap(HOME, LIST, data)
    if (auth === 'none') return
    const file = keyFile(name, url)
    secret().data = { ...secret().data, [file]: Buffer.from(key()).toString('base64') }
    const fields = Object.fromEntries(held().map((k) => [`f:${k}`, {}]))
    secret().metadata.managedFields = [{ time: new Date().toISOString(), fieldsV1: { 'f:data': fields } }]
  }

  it('adds a server without a key and one with, and an agent chooses it', async () => {
    const page = await open('servers')
    await page.getByText('None yet.').waitFor()
    await button(page, 'Add a model server').click()
    await label(page, 'Its name here').fill('local')
    await label(page, 'Address').fill(LOCAL)
    // What it costs is asked, and never guessed.
    assert.ok(await button(page, 'Add').last().isDisabled())
    await label(page, 'What it costs').selectOption('free')
    await button(page, 'Add').last().click()
    await said(page, 'local is added.')
    await row(page, /^local.*Needs none.*Free.*No agent/).waitFor()
    assert.deepEqual(entry('local'), { url: LOCAL, auth: 'none', price: { input: 0, output: 0 } })
    assert.deepEqual(held(), [])

    await button(page, 'Add a model server').click()
    await label(page, 'Its name here').fill('llm')
    await label(page, 'Address').fill(URL_1)
    await label(page, 'Does it ask for a key?').selectOption('bearer')
    assert.equal(await label(page, 'Key').getAttribute('type'), 'password')
    await label(page, 'Key').fill(key())
    await label(page, 'What it costs').selectOption('known')
    await label(page, 'Dollars a million tokens in').fill('1.25')
    await label(page, 'Dollars a million tokens out').fill('10')
    await button(page, 'Add').last().click()
    await said(page, 'llm is added.')
    await row(page, /^llm.*Set .*by you.*\$1\.25 in, \$10 out.*No agent/).waitFor()
    await forgotten(page)
    assert.deepEqual(entry('llm'), { url: URL_1, auth: 'bearer', price: { input: 1.25, output: 10 } })
    assert.deepEqual(held(), [keyFile('llm', URL_1)])
    assert.equal(stored(keyFile('llm', URL_1)), sent[0])
    assert.ok(api.writes.every((w) => w.as === OWNER))

    // Model keys doesn't show it a second time.
    await page.getByRole('link', { name: 'Model keys' }).click()
    await row(page, /OpenAI/).waitFor()
    assert.equal(await page.getByText('server.llm').count(), 0)

    await page.getByRole('link', { name: 'Agents', exact: true }).click()
    await button(page, 'Change claude-implementer').click()
    const service = page.getByLabel(/^Model service/)
    await service.locator('option', { hasText: 'llm' }).waitFor({ state: 'attached' })
    assert.deepEqual(await service.locator('option').allTextContents(), [
      'The tool’s own',
      'llm',
      'local',
      'openai, set by the installer',
    ])
    await service.selectOption('llm')
    await button(page, 'Save').click()
    await said(page, 'claude-implementer is changed.')
    assert.equal(api.get('agents', 'claude-implementer').spec.upstream, 'llm')
    await page.getByRole('link', { name: 'Model servers' }).click()
    await row(page, /^llm.*implementer/i).waitFor()
  })

  it('asks for the key again when the address changes, and only then', async () => {
    put('llm')
    const page = await open('servers')
    await button(page, 'Change llm').click()
    await page.getByText('Empty keeps the one that is stored.').waitFor()
    await label(page, 'What it costs').selectOption('free')
    await button(page, 'Save').click()
    await said(page, 'llm is changed.')
    assert.deepEqual(entry('llm').price, { input: 0, output: 0 })
    assert.equal(stored(keyFile('llm', URL_1)), sent[0])

    await button(page, 'Change llm').click()
    await label(page, 'Address').fill(URL_2)
    await page.getByText('A new address needs its key again').waitFor()
    assert.ok(await button(page, 'Save').isDisabled())
    await label(page, 'Key').fill(key())
    await button(page, 'Save').click()
    await said(page, 'llm is changed.')
    await row(page, /llm-2\.example\.com.*Set /).waitFor()
    await forgotten(page)
    assert.deepEqual(held(), [keyFile('llm', URL_2)])
    assert.equal(stored(keyFile('llm', URL_2)), sent[1])
  })

  it('says before a save that a key to http travels in the clear, and what an address is', async () => {
    const page = await open('servers')
    await button(page, 'Add a model server').click()
    const note = (text) => page.getByRole('note').filter({ hasText: text })
    await label(page, 'Address').fill('http://llm.example.com')
    assert.equal(await note('in the clear').count(), 0)
    await label(page, 'Does it ask for a key?').selectOption('bearer')
    await note('the key travels in the clear').waitFor()
    await label(page, 'Address').fill('http://192.168.1.20:11434')
    await note('hasn’t allowed').waitFor()
    await label(page, 'Address').fill('http://localhost:11434')
    await note('where no model server may be').waitFor()
    await label(page, 'Address').fill(LOCAL)
    await label(page, 'Does it ask for a key?').selectOption('none')
    assert.equal(await page.getByRole('note').count(), 0)
    await label(page, 'What it costs').selectOption('unknown')
    await page.getByText('waits for a price').waitFor()
    // The installer's name is taken, and the form stays as it was filled in.
    await label(page, 'Its name here').fill('openai')
    await button(page, 'Add').last().click()
    await page.getByText('Whoever installed thopus has a server with that name').waitFor()
    assert.equal(await label(page, 'Address').inputValue(), LOCAL)
    assert.equal(entry('openai'), null)
  })

  it('removes a server after naming who uses it, and deletes an old key', async () => {
    put('llm')
    const agent = api.get('agents', 'claude-implementer')
    api.modify('agents', { ...agent, spec: { ...agent.spec, upstream: 'llm' } })
    const page = await open('servers')
    await row(page, /^llm.*implementer/i).waitFor()
    await button(page, 'Remove llm').click()
    await page.getByText(/gets no answer from its model any more/).waitFor()
    api.refuseWriteOfSecret(KEYS)
    await button(page, 'Remove it, though 1 agent uses it').click()
    await said(page, 'llm is removed. An old key is still stored')
    assert.equal(entry('llm'), null)
    await button(page, 'Delete the old key of llm').click()
    await button(page, 'Delete it').last().click()
    await said(page, 'The old key of llm is deleted.')
    assert.deepEqual(held(), [])
    // The page reads the list again after it says so.
    await button(page, /old key of/).waitFor({ state: 'detached' })
  })

  it('removes no server that an agent chose while the form was open (#1052)', async () => {
    put('llm')
    const page = await open('servers')
    await button(page, 'Remove llm').click()
    await page.getByText('Nothing: no agent uses it.').waitFor()
    const agent = api.get('agents', 'claude-implementer')
    api.modify('agents', { ...agent, spec: { ...agent.spec, upstream: 'llm' } })
    // The page has read it, and the form still says what the person read.
    await row(page, /^llm.*implementer/i).waitFor()
    await page.getByText('Nothing: no agent uses it.').waitFor()
    await button(page, 'Remove', { exact: true }).last().click()
    await page
      .getByRole('alert')
      .filter({ hasText: 'claude-implementer uses this server by now, so nothing was removed' })
      .waitFor()
    assert.ok(entry('llm'))

    // Opened again it names the agent.
    await button(page, 'Cancel').click()
    await button(page, 'Remove llm').click()
    await button(page, 'Remove it, though 1 agent uses it').click()
    await said(page, 'llm is removed.')
    assert.equal(entry('llm'), null)
  })

  it('says when the key was not stored, and asks for the key again after a refusal', async () => {
    const page = await open('servers')
    const fill = async () => {
      await button(page, 'Add a model server').click()
      await label(page, 'Its name here').fill('llm')
      await label(page, 'Address').fill(URL_1)
      await label(page, 'Does it ask for a key?').selectOption('bearer')
      await label(page, 'What it costs').selectOption('unknown')
      await label(page, 'Key').fill(key())
    }
    await fill()
    api.refuseWrite((w) => w.path.endsWith(LIST), 'no')
    await button(page, 'Add').last().click()
    await page.getByText('You may not change the model servers here. To try again, type the key once more').waitFor()
    assert.equal(await label(page, 'Key').inputValue(), '')
    await button(page, 'Cancel').click()
    await fill()
    api.refuseWriteOfSecret(KEYS)
    await button(page, 'Add').last().click()
    await said(page, 'llm is saved. The key was not stored')
    await row(page, /^llm.*No key yet.*Not known/).waitFor()
    await forgotten(page)
  })

  it('shows none of it to who is not signed in or may not', async () => {
    put('llm')
    const out = await open('servers', { signedIn: false })
    await out.getByText('to see, add or change one.').waitFor()
    api.grantSettings(OWNER, false)
    const page = await open('servers')
    await page.getByRole('alert').filter({ hasText: 'You may not see the model servers here' }).waitFor()
    assert.equal(await button(page, 'Add a model server').count(), 0)
  })

  it('is readable at every size and theme', { timeout: 180_000 }, async () => {
    put('local', { url: LOCAL, auth: 'none', price: { input: 0, output: 0 } })
    put('llm', { price: { input: 1.25, output: 10, cacheRead: 0.125 } })
    put('webshop-openai', { url: 'http://192.168.1.20:8080/v1' })
    const agent = api.get('agents', 'claude-implementer')
    api.modify('agents', { ...agent, spec: { ...agent.spec, upstream: 'llm' } })
    const found = []
    async function look([width, height], theme) {
      const page = await open('servers', {
        viewport: { width, height },
        colorScheme: theme,
        deviceScaleFactor: SHOTS ? 2 : 1,
      })
      const check = async (name) => {
        const { violations } = await new AxeBuilder({ page }).withTags(WCAG).analyze()
        for (const v of violations) found.push(`${name} ${width} ${theme}: ${v.id} ${v.nodes[0].target}`)
        const wide = await page.evaluate(() => globalThis.document.documentElement.scrollWidth)
        if (wide > width) found.push(`${name} ${width} ${theme}: scrolls sideways, ${wide}px`)
        if (!SHOTS) return
        await page.evaluate(() => globalThis.scrollTo(0, 0))
        await page.screenshot({ path: path.join(SHOTS, `servers-${name}-${width}-${theme}.png`), fullPage: true })
      }
      await button(page, 'Change llm').waitFor()
      await check('list')
      await button(page, 'Add a model server').click()
      await label(page, 'Its name here').fill('lab')
      await label(page, 'Address').fill('http://llm.example.com/v1')
      await label(page, 'Does it ask for a key?').selectOption('bearer')
      await label(page, 'What it costs').selectOption('known')
      await check('add')
      await button(page, 'Cancel').click()
      await button(page, 'Change llm').click()
      await label(page, 'Address').fill(URL_2)
      await check('new-address')
      await button(page, 'Cancel').click()
      await button(page, 'Remove llm').click()
      await check('remove')
      await page.goto(`${base}/?area=settings&tab=agents`)
      await button(page, 'Change claude-implementer').click()
      await page
        .getByLabel(/^Model service/)
        .locator('option', { hasText: 'local' })
        .waitFor({ state: 'attached' })
      await check('agent')
      await page.context().close()
    }
    const sizes = [
      [1440, 1000],
      [390, 844],
    ]
    for (const size of sizes) await Promise.all(['light', 'dark'].map((theme) => look(size, theme)))
    assert.deepEqual(found, [])
  })
})
