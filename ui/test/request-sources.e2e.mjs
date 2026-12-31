// End-to-end check of Linear and Jira on an app's page (#994) with the built page and the server's own writes: one
// connected, its key replaced, what happens with its requests changed, and taken away; a second one for the same team
// refused in words, two people at once, who has one of the two rights only, and a key that is on no page after it was
// sent. No tracker is called: the fake API takes the place of the cluster, and nothing reads what is stored.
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
const CLUSTER = /namespace|kubectl|secret|requestSources|\bspec\b|\bProblem\b|\boperator\b|\bUnits?\b/i
/** A stranger's text, which a page shows as it is. */
const MARKUP = '<img src=x onerror="globalThis.hit=1"> & <b>more</b>'
const granted = { type: 'SettingsGranted', status: 'True', message: `User ${OWNER} may change this project's settings` }
const made = () => randomBytes(18).toString('base64url')

const PRODUCT = {
  name: 'product',
  linear: { team: 'OPS', label: 'thopus & co' },
  credentialsSecretRef: { name: 'product-linear' },
  mode: 'Ask',
  accepted: [4],
  declined: [5],
}
const SUPPORT = {
  name: 'support',
  jira: {
    site: 'https://acme.atlassian.net',
    cloudID: '00000000-0000-4000-8000-000000000000',
    project: 'HELP',
    label: 'factory',
  },
  credentialsSecretRef: { name: 'ui-0123456789abcdef0123.https.443.api.atlassian.com' },
  mode: 'On',
}

describe('Linear and Jira on an app’s page (#994)', () => {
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
    add('problems', 'tools', { displayName: 'Tool library', idea: 'Neighbours lend each other tools.' }, planned())
    add(
      'problems',
      'club',
      { displayName: 'Club site', idea: 'A site for a club.', requestSources: [PRODUCT, SUPPORT] },
      {
        ...planned({
          reason: 'Unauthorized',
          message: 'request source product: Linear answered 401 to Secret product-linear',
        }),
        requests: [
          {
            source: 'product',
            key: 'OPS-7',
            number: 7,
            title: MARKUP,
            author: MARKUP,
            url: 'https://linear.example/acme/issue/OPS-7',
            stage: 'Waiting',
            since: '2026-12-29T10:00:00Z',
          },
        ],
        requestsWaiting: 1,
      },
    )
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

  const add = (plural, name, spec, status) =>
    api.add(plural, {
      metadata: { name, namespace: 'shop', uid: `uid-${name}`, creationTimestamp: '2026-07-01T10:00:00Z' },
      spec,
      status,
    })
  const planned = (requests) => ({
    phase: 'Planned',
    round: 2,
    conditions: requests ? [{ type: 'Requests', status: 'False', observedGeneration: 1, ...requests }] : [],
  })

  async function open(name, { signedIn = true, advanced, role = 'owner', tab = 'settings', ...options } = {}) {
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
  const panel = (page, title = 'Tool library') =>
    page.getByRole('region', { name: `Requests from Linear and Jira for ${title}` })
  const button = (page, name) => page.getByRole('button', { name })
  const field = (page, name) => page.getByLabel(name, { exact: true })
  const sources = (name = 'tools') => api.get('problems', name, 'shop').spec.requestSources
  const alert = (page, text) => page.getByRole('alert').filter({ hasText: text }).waitFor()
  /** Nothing the server said, stored in the app or logged, and nothing on the page, holds the key. */
  async function nowhere(page, value) {
    const fields = await page.locator('input, textarea').evaluateAll((all) => all.map((f) => f.value).join('\n'))
    for (const text of [
      await page.content(),
      fields,
      JSON.stringify(api.writes.filter((w) => w.path.endsWith('/tools'))),
      ...logs,
    ])
      for (const form of [value, Buffer.from(value).toString('base64')]) assert.ok(!text.includes(form))
  }
  async function linear(page, team, token = made()) {
    await button(page, /^Connect (Linear or Jira|another one)$/).click()
    await field(page, 'Team').fill(team)
    await field(page, 'Label').fill('factory')
    await field(page, 'API key').fill(token)
    await button(page, 'Connect', { exact: true }).last().click()
    return token
  }

  it('connects Linear, replaces its key, changes what happens and takes it away', async () => {
    const page = await open('tools')
    await panel(page).getByText('It reads neither of them.').waitFor()
    const token = await linear(page, 'ENG')
    await page.getByRole('status').filter({ hasText: 'Connected.' }).waitFor()
    const one = panel(page).getByRole('group', { name: 'Linear, team ENG' })
    await one.getByText('Being checked').waitFor()
    await one.getByText('Each request waits for you under Decisions').waitFor()
    const [{ credentialsSecretRef: first, ...rest }] = sources()
    assert.deepEqual(rest, { name: 'linear-eng', linear: { team: 'ENG', label: 'factory' }, mode: 'Ask' })
    assert.match(first.name, /^ui-[a-f0-9]{20}\.https\.443\.api\.linear\.app$/)
    assert.equal(Buffer.from(api.secrets.get(`shop/${first.name}`).data.token, 'base64').toString(), token)
    await nowhere(page, token)
    assert.ok(api.writes.every((w) => w.as === OWNER))

    await button(page, 'Replace the key of Linear, team ENG').click()
    const next = made()
    await field(page, 'API key').fill(next)
    await button(page, 'Replace the key', { exact: true }).last().click()
    await page.getByRole('status').filter({ hasText: 'The key is replaced.' }).waitFor()
    assert.notEqual(sources()[0].credentialsSecretRef.name, first.name)
    await nowhere(page, next)

    await button(page, 'Change what happens with requests from Linear, team ENG').click()
    assert.equal(await field(page, 'Each request').inputValue(), 'Ask')
    await field(page, 'Each request').selectOption({ label: 'Let each one through' })
    await page.getByText('gives your agents work, and you pay for it.').waitFor()
    await button(page, 'Save').click()
    await page.getByRole('status').filter({ hasText: 'Saved.' }).waitFor()
    assert.equal(sources()[0].mode, 'On')

    await button(page, 'Disconnect Linear, team ENG').click()
    await page.getByText('What is already planned goes on').last().waitFor()
    assert.equal(sources().length, 1)
    await button(page, 'Disconnect', { exact: true }).last().click()
    await page.getByRole('status').filter({ hasText: 'Linear, team ENG is disconnected.' }).waitFor()
    await panel(page).getByText('It reads neither of them.').waitFor()
    assert.equal(sources(), undefined)
    assert.doesNotMatch(await panel(page).innerText(), CLUSTER)
  })

  it('connects Jira, and links to the cloud ID of the site typed', async () => {
    const page = await open('tools')
    await button(page, 'Connect Linear or Jira').click()
    await field(page, 'Which one').selectOption('jira')
    await page.getByText('Fill in the site above').waitFor()
    await field(page, 'Site').fill('acme.atlassian.net')
    const help = page.getByRole('link', { name: 'See the cloud ID of acme.atlassian.net' })
    assert.equal(await help.getAttribute('href'), 'https://acme.atlassian.net/_edge/tenant_info')
    await field(page, 'Cloud ID of the site').fill(SUPPORT.jira.cloudID)
    await field(page, 'Project').fill('SHOP')
    await field(page, 'Label').fill('factory')
    await field(page, 'E-mail address of the account').fill('bot@example.com')
    const token = made()
    await field(page, 'API token').fill(token)
    await button(page, 'Connect', { exact: true }).last().click()
    await panel(page).getByRole('group', { name: 'Jira, project SHOP at acme.atlassian.net' }).waitFor()
    assert.deepEqual(sources()[0].jira, { ...SUPPORT.jira, project: 'SHOP' })
    assert.match(sources()[0].credentialsSecretRef.name, /\.https\.443\.api\.atlassian\.com$/)
    await nowhere(page, token)
  })

  it('refuses a second one for the same team in words, and stores no key for it', async () => {
    const page = await open('club')
    const was = structuredClone(sources('club'))
    const before = api.secrets.size
    const token = await linear(page, 'ops')
    await alert(page, 'This app takes requests from the Linear team OPS already, and from each only once.')
    assert.deepEqual([sources('club'), api.secrets.size, api.writes.length], [was, before, 0])
    await nowhere(page, token)
    // What isn't secret is still there for a second try.
    assert.equal(await field(page, 'Team').inputValue(), 'ops')
    assert.equal(await field(page, 'API key').inputValue(), '')
  })

  it('says how each one is, and shows a stranger’s text as text', async () => {
    const page = await open('club')
    const [first, second] = ['Linear, team OPS', 'Jira, project HELP at acme.atlassian.net'].map((name) =>
      panel(page, 'Club site').getByRole('group', { name }),
    )
    await first.getByText('Linear refused the key: it is wrong, expired or revoked.').waitFor()
    await first.getByText('thopus & co').waitFor()
    await second.getByText('Not known now').waitFor()
    await second.getByText('Each request goes straight into the next plan.').waitFor()
    assert.doesNotMatch(await panel(page, 'Club site').innerText(), CLUSTER)

    const story = await open('club', { advanced: true, role: 'operator', tab: 'overview' })
    await story.getByText(MARKUP).first().waitFor()
    assert.equal(await story.evaluate(() => globalThis.hit), undefined)
    assert.equal(await story.locator('img[src="x"]').count(), 0)
  })

  it('lets two people at once undo nothing unseen, and keeps the answers', async () => {
    const [one, two] = await Promise.all([open('club'), open('club')])
    const mode = 'Change what happens with requests from Linear, team OPS'
    await Promise.all([one, two].map((page) => button(page, mode).click()))
    // One that waits now goes through with it.
    await field(one, 'Each request').selectOption('On')
    await one.getByText('What waits for you from there now goes through too.').waitFor()
    await field(one, 'Each request').selectOption('Off')
    await button(one, 'Save').click()
    await one.getByRole('status').filter({ hasText: 'Saved.' }).waitFor()
    // Its page has read the change (#1052): the form still holds to what it was opened with.
    const theirs = panel(two, 'Club site').getByRole('group', { name: 'Linear, team OPS' }).getByText('Off')
    await theirs.waitFor()
    await field(two, 'Each request').selectOption('On')
    await button(two, 'Save').click()
    await alert(two, 'Somebody changed what happens with its requests while this was open')
    assert.deepEqual(sources('club'), [{ ...PRODUCT, mode: 'Off' }, SUPPORT])
    await button(two, 'Cancel').click()
    await theirs.waitFor()
  })

  it('says which right is missing and who has it, or to sign in', async () => {
    const none = async (page) => {
      await panel(page, 'Club site').getByRole('group', { name: 'Linear, team OPS' }).waitFor()
      assert.equal(await panel(page, 'Club site').getByRole('button').count(), 0)
    }
    api.grantSettings(OWNER, false)
    const looks = await open('club')
    await panel(looks, 'Club site').getByText('Only thopus:owner may. You may still accept and decline').waitFor()
    await none(looks)
    api.keepApps(OWNER)
    const neither = await open('club')
    await panel(neither, 'Club site').getByText('It takes the right to act on the apps too').waitFor()
    await none(neither)
    api.grantSettings(OWNER)
    const settles = await open('club')
    await panel(settles, 'Club site').getByText('but not act on its apps, and this takes both.').waitFor()
    await panel(settles, 'Club site').getByRole('link', { name: 'See who may change things' }).waitFor()
    await none(settles)
    const out = await open('club', { signedIn: false })
    await panel(out, 'Club site').getByRole('link', { name: 'Sign in' }).waitFor()
    await none(out)
  })

  it('has the same panel on the full page of the app, and none on one written by hand', async () => {
    add('problems', 'hand', { displayName: 'By hand' }, {})
    const page = await open('club', { advanced: true, role: 'operator', tab: 'configuration' })
    await panel(page, 'Club site').waitFor()
    const hand = await open('hand')
    await hand.getByText('It is written by hand, so it has no planner to set.').waitFor()
    assert.equal(await panel(hand, 'By hand').count(), 0)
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
        // The header sticks to where the page is scrolled to: out of the picture at the top.
        await page.evaluate(() => globalThis.scrollTo(0, 0))
        const top = await panel(page, name.startsWith('empty') ? 'Tool library' : 'Club site').evaluate(
          (el) => el.getBoundingClientRect().top + globalThis.scrollY,
        )
        const all = await page.evaluate(() => globalThis.document.documentElement.scrollHeight)
        await page.screenshot({
          path: path.join(SHOTS, `request-sources-${name}-${width}-${colorScheme}.png`),
          fullPage: true,
          clip: { x: 0, y: Math.max(0, top - 24), width, height: Math.min(all - top, width > 600 ? 1000 : 1500) },
        })
      }
      const page = await open('club', options)
      await button(page, 'Connect another one').waitFor()
      await check(page, 'list')
      await button(page, 'Connect another one').click()
      await check(page, 'linear')
      await field(page, 'Which one').selectOption('jira')
      await field(page, 'Site').fill('https://acme.atlassian.net')
      await check(page, 'jira')
      await button(page, 'Cancel').click()
      await button(page, 'Change what happens with requests from Linear, team OPS').click()
      await field(page, 'Each request').selectOption('On')
      await check(page, 'mode')
      await button(page, 'Cancel').click()
      await button(page, /^Disconnect Jira/).click()
      await check(page, 'disconnect')
    }
    const sizes = [
      [1440, 1000],
      [390, 844],
    ]
    for (const size of sizes) await Promise.all(['light', 'dark'].map((theme) => look(size, theme)))
    assert.deepEqual(found, [])
  })
})
