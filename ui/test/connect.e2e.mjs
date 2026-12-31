// End-to-end check of connecting an AI of one's own (#962) with the built page and the server's own writes: from Set up
// to a connected AI at both widths; the code in one Secret and nowhere else, not in an answer, the address, what the
// browser keeps or the page once it is left; a new code, a stop and a start; two tabs; what a failed step says; an
// account on GitHub; somebody else's AI, which can only be stopped. The test does the operator's part.
//
// Needs a build and Chromium:  npm run test:e2e
// THOPUS_UI_SHOTS=DIR also saves pictures of each state in DIR, at 1440 and 390 px, light and dark. The code is
// covered on the page, and each code is made at run time by the page itself.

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
const NS = 'shop'
const OWNER = 'thopus:owner'
const WCAG = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa']
const SHOTS = process.env.THOPUS_UI_SHOTS
/** Words of the cluster that no page says outside Advanced. */
const CLUSTER =
  /namespace|kubectl|codeSecret|delegateOf|WaitingFor|CodeExpired|AccountRefused|HostNotReached|\bspec\b|\bSecrets?\b|\bAgent\b(?= (my|shop))|GitProvider/
const PAGE = '/?area=account&tab=agents'
const HOUR = 60 * 60_000

describe('connecting an AI of one’s own (#962)', () => {
  let api
  let ui
  let base
  let browser
  let session
  const errors = []
  const logs = []

  before(async () => {
    browser = await launchChromium()
  })
  beforeEach(async () => {
    api = fakeApi(HOME)
    api.grantSettings(OWNER)
    api.addSecret(HOME, SECRET)
    api.addSecret(HOME, KEYS)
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
    const setup = Buffer.from(api.secrets.get(`${HOME}/${SECRET}`).data['setup-code'], 'base64').toString()
    const res = await fetch(`${base}/ui/account/claim`, {
      method: 'POST',
      headers: { 'content-type': 'application/json' },
      body: JSON.stringify({ code: setup, password: randomBytes(18).toString('base64url') }),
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
    logs.length = 0
  })
  after(async () => browser?.close())

  const add = (plural, name, spec = {}, status = {}, namespace = NS) =>
    api.add(plural, {
      metadata: { name, namespace, uid: `${namespace}-${name}`, creationTimestamp: '2026-07-01T10:00:00Z' },
      spec,
      status,
    })
  const credentialsSecretRef = { name: KEYS }

  function seed(host = { provider: 'gitea', url: 'http://gitea.gitea.svc:3000' }) {
    const message = `User ${OWNER} may change this project's settings`
    const conditions = [{ type: 'SettingsGranted', status: 'True', message }]
    add('projects', NS, { displayName: 'The shop', dailyBudgetUSD: 20 }, { conditions })
    const works = [{ type: 'CredentialsValid', status: 'True' }]
    add(
      'gitproviders',
      'git',
      { ...host, owner: NS, credentialsSecretRef },
      { operatorLogin: 'thopus', conditions: works },
    )
    for (const name of ['planner', 'implementer', 'reviewer'])
      add('agents', name, { harness: 'claude-code', credentialsSecretRef })
  }

  const outside = (name, delegateOf, external = {}) =>
    add('agents', name, {
      harness: 'external',
      external: { account: name, roles: ['planner'], delegateOf, leaseMinutes: 60, ...external },
    })
  const agent = (name) => api.get('agents', name, NS)
  /** What the operator says of a connection. */
  function says(name, reason, external = {}) {
    const now = agent(name)
    const { account, codeSecretRef } = now.spec.external
    api.modify('agents', {
      ...now,
      status: {
        external: { account, codeSecret: codeSecretRef?.name, ...external },
        conditions: [
          {
            type: 'Connected',
            status: reason === 'Connected' ? 'True' : 'False',
            reason,
            message: `the operator's words on ${reason}`,
            observedGeneration: now.metadata.generation,
          },
        ],
      },
    })
  }
  const waits = (name) =>
    says(name, 'WaitingForCode', { accountMade: true, codeExpiresAt: new Date(Date.now() + HOUR).toISOString() })
  const connects = (name) => says(name, 'Connected', { accountMade: true, connectedAt: new Date().toISOString() })
  /** Every code the cluster was given, by its Secret's name. */
  const codes = () =>
    [...api.secrets]
      .filter(([key]) => key.startsWith(`${NS}/ui-`))
      .map(([key, s]) => [key.split('/')[1], Buffer.from(s.data.code, 'base64').toString()])
  const made = () =>
    [...new Set(api.writes.filter((w) => w.path.endsWith('/agents')).map((w) => w.body.metadata.name))].at(-1)

  /** What the server answered a page, for the check that no answer holds a code. */
  let answers = []
  async function open(address, { signedIn = true, advanced, context: given, ...options } = {}) {
    const context =
      given ??
      (await browser.newContext({
        viewport: { width: 1440, height: 1000 },
        reducedMotion: 'reduce',
        permissions: ['clipboard-read', 'clipboard-write'],
        ...options,
      }))
    await context.addInitScript(
      ([token, on]) => {
        globalThis.localStorage.setItem('thopus.role', 'owner')
        if (on) globalThis.localStorage.setItem('thopus.advanced', 'on')
        if (token) globalThis.sessionStorage.setItem('thopus.session', token)
      },
      [signedIn && session, advanced],
    )
    const page = await context.newPage()
    page.on('pageerror', (err) => errors.push(err.message))
    page.on('response', (res) => {
      if (res.url().includes('/ui/')) answers.push(res.text().catch(() => ''))
    })
    await page.goto(`${base}${address}`)
    return page
  }
  const button = (page, name) => page.getByRole('button', { name, exact: true })
  const says_ = (page, text) => page.locator('.connect-state').filter({ hasText: text }).waitFor()
  const main = (page) => page.locator('main').innerText()

  /** Everything the page has and the browser keeps, for the check that no code is in it. */
  const kept = (page) =>
    page.evaluate(async () => {
      const databases = (await globalThis.indexedDB.databases?.()) ?? []
      return JSON.stringify([
        globalThis.location.href,
        { ...globalThis.localStorage },
        { ...globalThis.sessionStorage },
        globalThis.document.cookie,
        globalThis.history.state,
        databases,
        await globalThis.caches?.keys?.().catch(() => []),
        globalThis.document.documentElement.outerHTML,
        [...globalThis.document.querySelectorAll('input, textarea')].map((f) => f.value),
      ])
    })
  async function nowhere(page) {
    const all = codes().map(([, value]) => value)
    assert.ok(all.length)
    const texts = [await kept(page), ...(await Promise.all(answers)), ...logs]
    for (const value of all)
      for (const form of [value, Buffer.from(value).toString('base64')])
        for (const text of texts) assert.ok(!text.includes(form), 'a code is on the page, kept or answered')
  }

  /** Fills in the form and waits for the code. */
  async function connect(page) {
    await button(page, 'Connect').click()
    await button(page, 'Copy code').waitFor()
    return made()
  }

  for (const [width, height] of [
    [1440, 1000],
    [390, 844],
  ])
    it(`connects from Set up at ${width} px, and the code is nowhere but in one place`, async () => {
      answers = []
      const page = await open('/?area=settings&tab=setup', { viewport: { width, height } })
      await page.getByRole('heading', { name: 'Give thopus an AI' }).waitFor()
      await page.getByRole('heading', { name: 'Build and review what is planned' }).waitFor()
      await page.getByRole('link', { name: /^Connect your AI/ }).click()
      await page.getByRole('heading', { name: 'Connect your AI' }).waitFor()
      const proposed = await page.getByLabel('Its name here').inputValue()
      assert.match(proposed, /^shop-my-ai-[a-z0-9]{5}$/)
      const name = await connect(page)
      assert.equal(name, proposed)
      assert.ok(!page.url().includes('new=1'))

      const { external } = agent(name).spec
      const [[secret, code]] = codes()
      assert.deepEqual(external, {
        account: name,
        roles: ['planner'],
        delegateOf: OWNER,
        codeSecretRef: { name: secret },
      })
      waits(name)
      await says_(page, 'Nobody has used the code yet.')
      await page.getByText(`thopus connect http://localhost:3000 ${name} --operator thopus`, { exact: true }).waitFor()
      await page.getByText('bash quickstart.sh --open git').waitFor()
      await page.getByText('claude mcp add --scope user thopus -- thopus mcp').waitFor()
      await page.getByText('Plan what thopus has for me').waitFor()
      // Covered, it isn't on the page at all; copied, it is the one the cluster has.
      await nowhere(page)
      await button(page, 'Copy code').click()
      await page.getByText('Copied.').waitFor()
      assert.equal(await page.evaluate(() => globalThis.navigator.clipboard.readText()), code)
      await button(page, 'Show it').click()
      await page.getByText(code, { exact: true }).waitFor()
      // While it is shown it is on the page, so the check does see one.
      await assert.rejects(nowhere(page), /a code is on the page/)
      await button(page, 'Cover it').click()
      await nowhere(page)

      await page.getByLabel('Which one is it?').selectOption('codex')
      await page.getByText('codex mcp add thopus -- thopus mcp').waitFor()
      await page.getByLabel('The Git host’s address from your machine').fill('https://git.example.com')
      await page
        .getByText(`thopus connect https://git.example.com ${name} --operator thopus`, { exact: true })
        .waitFor()
      assert.equal(await page.getByText('bash quickstart.sh --open git').count(), 0)

      connects(name)
      await says_(page, 'Connected')
      assert.equal(await button(page, 'Copy code').count(), 0)
      await nowhere(page)
      assert.doesNotMatch(await main(page), CLUSTER)
      await page.goto(`${base}/?area=settings&tab=setup`)
      await page.getByText('Your AI is connected, and can plan your app.').waitFor()
    })

  it('forgets the code when the page is left, by a link, a reload or the way back', async () => {
    answers = []
    const page = await open(PAGE)
    await button(page, 'Connect your AI').click()
    const name = await connect(page)
    waits(name)
    await says_(page, 'Nobody has used the code yet.')
    await page.goto(`${base}/?area=settings&tab=setup`)
    await page.goBack()
    await button(page, `Connection (${name})`).click()
    await page.getByText('The code is shown once, on the page that made it.').waitFor()
    await nowhere(page)
    // A page the browser keeps whole for the way back has none either.
    await button(page, 'New code').click()
    await button(page, 'Make a new code').click()
    await button(page, 'Copy code').waitFor()
    await page.evaluate(() =>
      globalThis.dispatchEvent(new globalThis.PageTransitionEvent('pagehide', { persisted: true })),
    )
    await page.getByText('The code is shown once, on the page that made it.').waitFor()
    await nowhere(page)
  })

  it('gives a new code, stops, and starts again with another code', async () => {
    answers = []
    outside('shop-my-ai', OWNER, { codeSecretRef: { name: 'ui-0123456789' }, graceMinutes: 9 })
    says('shop-my-ai', 'CodeExpired')
    const page = await open(PAGE)
    await button(page, 'Connection (shop-my-ai)').click()
    await says_(page, 'Not connected')
    await button(page, 'New code').click()
    await button(page, 'Make a new code').click()
    await button(page, 'Copy code').waitFor()
    connects('shop-my-ai')
    await says_(page, 'It gets work when an app is planned by it.')

    await button(page, 'Stop').click()
    await page.getByText('thopus ends its login on the Git host').waitFor()
    await button(page, 'Stop it').click()
    await says_(page, 'It gets no work any more.')
    assert.equal(agent('shop-my-ai').spec.external.stopped, true)
    says('shop-my-ai', 'Stopped', { accountMade: true })
    await says_(page, 'its login on the Git host is ended')
    await page.getByText('thopus disconnect shop-my-ai').waitFor()

    await button(page, 'New code').click()
    await button(page, 'Make a new code').click()
    await button(page, 'Copy code').waitFor()
    const { stopped, graceMinutes, codeSecretRef } = agent('shop-my-ai').spec.external
    assert.deepEqual([stopped, graceMinutes, codeSecretRef.name], [undefined, 9, codes().at(-1)[0]])
    assert.equal(codes().length, 2)
    await nowhere(page)
  })

  it('proposes another name where thopus doesn’t take the account', async () => {
    outside('shop-my-ai', OWNER, { codeSecretRef: { name: 'ui-0123456789' } })
    says('shop-my-ai', 'AccountRefused')
    const page = await open(PAGE, { advanced: true })
    await button(page, 'Connection (shop-my-ai)').click()
    await says_(page, 'Account not taken')
    // Only Advanced has the operator's own words.
    await says_(page, "the operator's words on AccountRefused")
    await button(page, 'New code').click()
    const account = await page.getByLabel('Its new account on the Git host').inputValue()
    assert.match(account, /^shop-my-ai-[a-z0-9]{5}$/)
    await button(page, 'Make a new code').click()
    await page.getByText(`thopus connect http://localhost:3000 ${account} --operator thopus`, { exact: true }).waitFor()
    assert.equal(agent('shop-my-ai').spec.external.account, account)
  })

  it('tells a tab that another one made a newer code, and lets no older page write over it', async () => {
    answers = []
    const one = await open(PAGE)
    await button(one, 'Connect your AI').click()
    const name = await connect(one)
    waits(name)
    await says_(one, 'Nobody has used the code yet.')

    const [two, late] = [await open(PAGE), await open(PAGE)]
    for (const page of [two, late]) {
      await button(page, `Connection (${name})`).click()
      await button(page, 'New code').click()
      await button(page, 'Make a new code').waitFor()
    }
    await button(two, 'Make a new code').click()
    await button(two, 'Copy code').waitFor()
    await says_(one, 'A newer code was made on another page')
    assert.equal(await button(one, 'Copy code').count(), 0)

    const { codeSecretRef } = agent(name).spec.external
    await button(late, 'Make a new code').click()
    await late.getByRole('alert').filter({ hasText: 'Its connection changed since this page showed it' }).waitFor()
    assert.deepEqual([agent(name).spec.external.codeSecretRef, codes().length], [codeSecretRef, 2])
    // The second tab still has the code that works.
    await button(two, 'Copy code').waitFor()
    for (const page of [one, two, late]) await nowhere(page)
  })

  it('says what a step that failed left behind, and a second try is whole', async () => {
    answers = []
    const page = await open(PAGE)
    await button(page, 'Connect your AI').click()
    for (const [when, words] of [
      [(w) => w.path.endsWith('/secrets'), 'It stopped while the code was being stored.'],
      [(w) => w.path.endsWith('/agents') && !w.dryRun, 'The code it stored opens nothing, and thopus removes it.'],
    ]) {
      api.refuseWrite(when, 'the cluster says no')
      await button(page, 'Connect').click()
      await page.getByRole('alert').filter({ hasText: words }).waitFor()
      assert.equal(await button(page, 'Copy code').count(), 0)
    }
    const name = await connect(page)
    const all = codes()
    assert.deepEqual([all.length, new Set(all.map(([, code]) => code)).size], [2, 2])
    assert.equal(agent(name).spec.external.codeSecretRef.name, all.at(-1)[0])
    await nowhere(page)
  })

  it('takes an account of the person’s own on GitHub, without a code', async () => {
    api.remove('gitproviders', 'git', NS)
    seed({ provider: 'github' })
    const page = await open(PAGE)
    await button(page, 'Connect your AI').click()
    await page.getByLabel('Its account on GitHub').fill('jane-ai')
    await button(page, 'Connect').click()
    await page.getByText('thopus connect https://github.com jane-ai --operator thopus', { exact: true }).waitFor()
    await page.getByText('each round of planning starts with an invitation to jane-ai').waitFor()
    const name = made()
    assert.deepEqual(agent(name).spec.external, { account: 'jane-ai', roles: ['planner'], delegateOf: OWNER })
    assert.deepEqual(codes(), [])
    says(name, 'WaitingForSign')
    await says_(page, 'No sign yet')
    await button(page, 'Stop').click()
    await page.getByText('end it on the Git host yourself').waitFor()
    await button(page, 'Stop it').click()
    says(name, 'Stopped')
    await says_(page, 'end its token on the Git host yourself')
    await button(page, 'Start it again').click()
    // The form's own button has the same words.
    await page.locator('.crew-form').getByRole('button', { name: 'Start it again' }).click()
    await page.getByText('It asks for a token of jane-ai').waitFor()
    assert.equal(agent(name).spec.external.stopped, undefined)
  })

  it('lets somebody else’s AI be stopped in Settings, and nothing else', async () => {
    outside('bo-ai', 'oidc:bo@example.com', { codeSecretRef: { name: 'ui-0123456789' } })
    const before = agent('bo-ai').spec.external
    const page = await open(PAGE)
    await page.getByText('None act for you.').waitFor()
    assert.equal(await button(page, 'Connection (bo-ai)').count(), 0)
    await page.goto(`${base}/?area=settings&tab=agents`)
    await button(page, 'Stop bo-ai').click()
    await page.getByText('It is bo’s AI, and only that person can connect it again.').waitFor()
    await button(page, 'Stop it').click()
    await page.getByRole('status').filter({ hasText: 'bo-ai is stopped.' }).waitFor()
    assert.deepEqual(agent('bo-ai').spec.external, { ...before, stopped: true })
    await button(page, 'Stop bo-ai').waitFor({ state: 'detached' })
  })

  it('keeps that it may plan, and what the form has no field for, when the rest is changed', async () => {
    outside('shop-my-ai', OWNER, { codeSecretRef: { name: 'ui-0123456789' }, graceMinutes: 9 })
    const page = await open(PAGE)
    await button(page, 'Change (shop-my-ai)').click()
    assert.ok(await page.getByLabel('Plan apps').isChecked())
    assert.equal(await page.getByLabel('Its account on the Git host').count(), 0)
    await page.getByLabel('Triage').check()
    await button(page, 'Save').click()
    await page.getByRole('status').filter({ hasText: 'shop-my-ai is changed.' }).waitFor()
    const { roles, graceMinutes, account } = agent('shop-my-ai').spec.external
    assert.deepEqual([roles, graceMinutes, account], [['triager', 'planner'], 9, 'shop-my-ai'])
  })

  it('asks who isn’t signed in to sign in', async () => {
    const page = await open(`${PAGE}&new=1`, { signedIn: false })
    await page.getByText('Sign in to see which agents act for you.').waitFor()
    assert.equal(await button(page, 'Connect your AI').count(), 0)
  })

  for (const [width, height] of [
    [1440, 1000],
    [390, 844],
  ])
    for (const theme of ['light', 'dark'])
      it(`has no WCAG 2.1 AA violation and no word of the cluster in any state, at ${width} px, ${theme}`, async () => {
        const found = []
        const options = { viewport: { width, height }, colorScheme: theme, deviceScaleFactor: SHOTS ? 2 : 1 }
        const page = await open('/?area=settings&tab=setup', options)
        const look = async (state) => {
          const { violations } = await new AxeBuilder({ page }).withTags(WCAG).analyze()
          for (const v of violations) found.push(`${state}: ${v.id} ${v.nodes[0].target}`)
          const wide = await page.evaluate(() => globalThis.document.documentElement.scrollWidth)
          if (wide > width) found.push(`${state}: scrolls sideways, ${wide}px`)
          const said = (await main(page)).match(CLUSTER)
          if (said) found.push(`${state}: says ${said[0]}`)
          if (!SHOTS) return
          // The part of the page the state is about, whole.
          const cards = page.locator(
            state.startsWith('setup') || state === 'settings'
              ? '.settings-body'
              : '#account-agents, #account-agents ~ .settings-card',
          )
          // From the top, so the bar that stays in view is not in the way.
          await page.evaluate(() => globalThis.scrollTo(0, 0))
          const boxes = await Promise.all((await cards.all()).map((c) => c.boundingBox()))
          const [x, y] = ['x', 'y'].map((k) => Math.max(0, Math.min(...boxes.map((b) => b[k])) - 12))
          await page.screenshot({
            path: path.join(SHOTS, `connect-${state}-${width}-${theme}.png`),
            fullPage: true,
            clip: {
              ...{ x, y },
              width: Math.min(width, Math.max(...boxes.map((b) => b.x + b.width)) + 12) - x,
              height: Math.max(...boxes.map((b) => b.y + b.height)) + 12 - y,
            },
          })
        }
        await page.getByRole('heading', { name: 'Give thopus an AI' }).waitFor()
        await look('setup')
        await page.goto(`${base}${PAGE}`)
        await page.getByText('None act for you.').waitFor()
        await look('none')
        await button(page, 'Connect your AI').click()
        await look('form')
        api.refuseWrite((w) => w.path.endsWith('/secrets'), 'no')
        await button(page, 'Connect').click()
        await page.getByRole('alert').waitFor()
        await look('failed')
        const name = await connect(page)
        await says_(page, 'Being prepared')
        await look('prepared')
        waits(name)
        await says_(page, 'Nobody has used the code yet.')
        await look('waiting')
        await page.reload()
        await button(page, `Connection (${name})`).click()
        await page.getByText('The code is shown once').waitFor()
        await look('waiting-later')
        for (const [state, words, external] of [
          ['HostNotReached', 'Git host doesn’t answer', {}],
          ['CodeExpired', 'Not connected', {}],
          ['CodeRefused', 'Code not taken', {}],
          ['AccountRefused', 'Account not taken', {}],
          [
            'Connected',
            'Last sign of life',
            { accountMade: true, lastSignAt: new Date(Date.now() - 180_000).toISOString() },
          ],
        ]) {
          says(name, state, external)
          await says_(page, words)
          await look(state.toLowerCase())
        }
        await button(page, 'New code').click()
        await look('new-code')
        await button(page, 'Cancel').click()
        await button(page, 'Stop').click()
        await look('stop')
        await button(page, 'Stop it').click()
        await says_(page, 'Being stopped')
        says(name, 'Stopped', { accountMade: true })
        await says_(page, 'login on the Git host is ended')
        await look('stopped')
        outside('bo-ai', 'oidc:bo@example.com')
        await page.goto(`${base}/?area=settings&tab=agents`)
        await button(page, 'Stop bo-ai').click()
        await look('settings')
        // The same on GitHub, where the account is the person's.
        api.remove('gitproviders', 'git', NS)
        api.remove('agents', name, NS)
        seed({ provider: 'github' })
        await page.goto(`${base}${PAGE}`)
        await button(page, 'Connect your AI').click()
        await page.getByLabel('Its account on GitHub').fill('jane-ai')
        await look('github-form')
        await button(page, 'Connect').click()
        await page.getByText('starts with an invitation').waitFor()
        says(made(), 'WaitingForSign')
        await says_(page, 'No sign yet')
        await look('github')
        assert.deepEqual(found, [])
      })
})
