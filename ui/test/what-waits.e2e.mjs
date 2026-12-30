// End-to-end check of what waits for a person on an app (#994) with the built page and the server's own writes:
// the guide's four rules from four clicks, a rule written by hand kept to the byte, the changes that would merge
// counted before they do, and who may not change it, with why: with OIDC, and where nobody signs in.
//
// Needs a build and Chromium:  npm run test:e2e
// THOPUS_UI_SHOTS=DIR also saves pictures in DIR, at 1440 and 390 px, light and dark.

import { AxeBuilder } from '@axe-core/playwright'
import assert from 'node:assert/strict'
import { createHash, randomBytes } from 'node:crypto'
import path from 'node:path'
import { after, afterEach, before, describe, it } from 'node:test'
import { fileURLToPath } from 'node:url'
import { SECRET } from '../account.mjs'
import { launchChromium } from '../scripts/browser.mjs'
import { createServer, resolveUpstream } from '../server.mjs'
import { listen } from './fakeApi.mjs'
import { fixtureApi } from './fixture.mjs'
import { fakeIssuer, signIn } from './issuer.mjs'

const dist = path.join(path.dirname(fileURLToPath(import.meta.url)), '..', 'dist')
const NS = 'webshop'
const HOME = 'thopus-system'
const OWNER = 'thopus:owner'
const ADA = 'oidc:ada@example.com'
const WCAG = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa']
const SHOTS = process.env.THOPUS_UI_SHOTS
const APP = `project=${NS}&ns=${NS}&kind=Problem&name=webshop&otab=settings`

const FILES = ['*pyproject.toml', '*uv.lock']
const deps = { paths: FILES, require: 'Person' }
const risk = { labels: ['risk/high'], require: 'Person' }
const big = { changedLinesOver: 400, require: 'Person' }
const docs = { paths: ['*.md'], require: 'None' }
/** With signs that the API server escapes, and a Reviewer before a Person: nothing the switches would write. */
const byHand = [
  { paths: ['*examples & tests/*'], require: 'Reviewer' },
  { paths: ['*migrations/*', '*<old>*'], labels: ['R&D'], changedLinesOver: 20, require: 'Person' },
]

/** The operator's name for a list of rules (internal/model ApprovalRulesKey). */
const keyOf = (rules) => {
  const list = (items = []) => `[${items.map((i) => JSON.stringify(i)).join(' ')}]`
  const text = rules.map((r) => `${list(r.paths)} ${list(r.labels)} ${r.changedLinesOver ?? 0} "${r.require}"\n`)
  return createHash('sha256').update(text.join('')).digest('hex').slice(0, 16)
}

/** The app with `rules`, its crews following them but the storefront's, and a change waiting by each of `held`. */
function withRules(rules, held = []) {
  return (data) => {
    if (!data.problems) return
    const app = data.problems.find((p) => p.metadata.name === 'webshop')
    if (rules.length) app.spec.crewDefaults = { approval: rules, taskBudgetUSD: 5 }
    for (const crew of data.crews) {
      const own = crew.metadata.name === 'storefront'
      crew.metadata.labels = { ...crew.metadata.labels, 'factory.thopus.io/problem': 'webshop' }
      if (own) crew.spec.approval = [{ require: 'Person' }]
      else if (rules.length) {
        crew.spec.approval = rules
        crew.metadata.annotations = {
          ...crew.metadata.annotations,
          'factory.thopus.io/problem-crew-defaults': JSON.stringify({ approval: keyOf(rules) }),
        }
      }
    }
    const spec = data.tasks.find((t) => t.metadata.name === 'orders-api-21-spec')
    for (const [i, [title, rule, reason]] of held.entries()) {
      const task = structuredClone(spec)
      const issue = 40 + i
      task.metadata = {
        ...task.metadata,
        name: `orders-api-${issue}`,
        uid: `held-${issue}`,
        labels: { 'factory.thopus.io/crew': 'orders-api', 'factory.thopus.io/issue': String(issue) },
      }
      task.spec = { ...task.spec, kind: 'Implement', issue }
      task.status = {
        ...task.status,
        issueTitle: title,
        spec: undefined,
        approval: { require: 'Person', rule, reason, commit: task.status.commit, rules: keyOf(rules) },
      }
      data.tasks.push(task)
    }
  }
}
const four = [deps, risk, big, docs]
const BIG = 'approval rule 2 (more than 400 changed lines) asks for a person'

describe('What waits for a person (#994)', () => {
  let api
  let ui
  let issuer
  let base
  let browser
  let person
  const errors = []

  before(async () => {
    browser = await launchChromium()
  })
  const close = async (server) => {
    server?.closeAllConnections()
    await new Promise((r) => (server ? server.close(r) : r()))
  }
  afterEach(async () => {
    for (const context of browser.contexts()) await context.close()
    for (const server of [ui, issuer?.server, api?.server]) await close(server)
    ui = issuer = api = undefined
    assert.deepEqual(errors.splice(0), [])
  })
  after(async () => browser?.close())

  /** The page's server, by how people sign in; `person` is what a page of theirs carries. */
  async function serve(change, actions = 'account') {
    api = (await fixtureApi(Date.now(), change)).api
    const options = { distDir: dist, upstream: resolveUpstream({ K8S_API: await listen(api.server) }), log: () => {} }
    person = undefined
    if (actions === 'account') {
      api.grantSettings(OWNER)
      api.addSecret(HOME, SECRET)
      ui = createServer({ ...options, actions, account: { namespace: HOME } })
      base = (await listen(ui)).replace('127.0.0.1', 'localhost')
      await fetch(`${base}/ui/session`)
      const code = Buffer.from(api.secrets.get(`${HOME}/${SECRET}`).data['setup-code'], 'base64').toString()
      const res = await fetch(`${base}/ui/account/claim`, {
        method: 'POST',
        headers: { 'content-type': 'application/json' },
        body: JSON.stringify({ code, password: randomBytes(18).toString('base64url') }),
      })
      person = { token: (await res.json()).token }
      assert.ok(person.token)
      return
    }
    if (actions === 'oidc') issuer = await fakeIssuer()
    ui = createServer({ ...options, actions, oidc: issuer?.oidc })
    base = await listen(ui)
    if (issuer) person = { cookie: await signIn(base, issuer) }
  }

  async function open({ role = 'owner', as = person, ...options } = {}) {
    const context = await browser.newContext({
      viewport: { width: 1440, height: 1000 },
      reducedMotion: 'reduce',
      ...options,
    })
    await context.addInitScript(
      ([token, who]) => {
        globalThis.localStorage.setItem('thopus.role', who)
        if (token) globalThis.sessionStorage.setItem('thopus.session', token)
      },
      [as?.token, role],
    )
    if (as?.cookie) await context.setExtraHTTPHeaders({ cookie: as.cookie })
    const page = await context.newPage()
    page.setDefaultTimeout(10000)
    page.on('pageerror', (err) => errors.push(err.message))
    await page.goto(`${base}/?${APP}`)
    await section(page).waitFor()
    return page
  }
  const section = (page) => page.locator('section.what-waits')
  const button = (page, name) => section(page).getByRole('button', { name })
  const tick = (page, name) => section(page).getByRole('checkbox', { name, exact: true })
  const stored = () => api.get('problems', 'webshop').spec.crewDefaults
  const patches = () => api.writes.filter((w) => w.method === 'PATCH')

  it('makes the guide’s four rules from four clicks, as the person signed in', async () => {
    await serve((data) => {
      withRules([])(data)
      if (data.units) for (const u of data.units) if (u.spec.frameworkRef) u.spec.frameworkRef.name = 'python-fastapi'
    })
    const page = await open()
    await section(page).getByText('No change waits for you.').waitFor()
    await button(page, 'Change what waits').click()
    for (const name of ['New or updated dependencies', 'What is called risky', 'Big changes', 'Documentation'])
      await tick(page, name).check()
    await button(page, 'Save').click()
    await section(page).getByRole('status').filter({ hasText: 'Saved.' }).waitFor()
    assert.deepEqual(stored(), { approval: four })
    assert.equal(patches()[0].as, OWNER)
    await section(page).getByText('A change with the label risk/high: waits for you').waitFor()
  })

  it('keeps rules written by hand to the byte, beside a switch turned on and a prompt that comes in between', async () => {
    await serve(withRules(byHand))
    const before = JSON.stringify(stored().approval)
    const page = await open({ role: 'operator' })
    await button(page, 'Change what waits').click()
    await tick(page, 'Documentation').check()
    // Another write of the same app between the server's read and its patch.
    api.changeBeforeNextWrite('problems', 'webshop', (app) => {
      app.spec.prompts = [...(app.spec.prompts ?? []), 'Also in Dutch']
      app.metadata.generation += 1
      return app
    })
    await button(page, 'Save').click()
    await section(page).getByRole('status').waitFor()
    assert.equal(patches().length, 2)
    assert.equal(JSON.stringify(stored().approval.slice(0, 2)), before)
    assert.deepEqual(stored(), { approval: [...byHand, docs], taskBudgetUSD: 5 })
    assert.equal(api.get('problems', 'webshop').spec.prompts.at(-1), 'Also in Dutch')
  })

  it('counts what would merge and asks once more, and nothing of a part with rules of its own', async () => {
    await serve(withRules([risk, big, docs], [['Rename the tables', 2, BIG]]))
    const page = await open()
    await section(page).getByText('its crew has rules of its own').waitFor()
    await button(page, 'Change what waits').click()
    await tick(page, 'Big changes').uncheck()
    await section(page).getByText('1 change that waits for you now will be merged:').waitFor()
    await button(page, 'Save').dblclick()
    assert.equal(patches().length, 0)
    await button(page, 'Save, and merge 1 change').click()
    await section(page).getByRole('status').filter({ hasText: '1 change that waited' }).waitFor()
    assert.deepEqual(stored().approval, [risk, docs])
  })

  it('never undoes the rule that somebody else set meanwhile', async () => {
    await serve(withRules([risk]))
    const page = await open()
    await button(page, 'Change what waits').click()
    await tick(page, 'What is called risky').uncheck()
    api.changeBeforeNextWrite('problems', 'webshop', (app) => {
      app.spec.crewDefaults.approval = [...byHand, risk]
      app.metadata.generation += 1
      return app
    })
    await button(page, 'Save').click()
    if (await button(page, 'Save anyway').count()) await button(page, 'Save anyway').click()
    await button(page, 'Look again').waitFor()
    assert.deepEqual(stored().approval, [...byHand, risk])
    await button(page, 'Look again').click()
    await section(page).locator('.rules-line').first().getByText('*examples & tests/*').waitFor()
  })

  it('shows them read only to who may only act, with who may, with OIDC', async () => {
    await serve(withRules(four), 'oidc')
    const page = await open()
    await section(page).getByText('This decides who guards the app.').waitFor()
    await section(page).getByText('You may still approve a change.').waitFor()
    assert.equal(await section(page).getByRole('button').count(), 0)
    // The server and the cluster say no as well, whatever page asks.
    const res = await fetch(`${base}/k8s/apis/factory.thopus.io/v1beta1/namespaces/${NS}/problems/webshop`, {
      method: 'PATCH',
      headers: { 'content-type': 'application/json-patch+json', cookie: person.cookie },
      body: JSON.stringify([
        { op: 'test', path: '/spec/crewDefaults/approval', value: four },
        { op: 'add', path: '/spec/crewDefaults/approval', value: [] },
      ]),
    })
    assert.equal(res.status, 403)
    assert.match((await res.json()).message, /may change the settings of this project/)
    assert.equal(patches().length, 0)
  })

  it('takes them from who may change the settings, with OIDC, and asks who isn’t signed in to do so', async () => {
    await serve(withRules(four), 'oidc')
    api.grantSettings(ADA)
    const out = await open({ as: null })
    await section(out).getByText('to change what waits for you.').waitFor()
    assert.equal(await button(out, 'Change what waits').count(), 0)
    const page = await open()
    await button(page, 'Change what waits').click()
    await tick(page, 'Everything').check()
    await button(page, 'Save').click()
    await section(page).getByText('Every change waits for you').waitFor()
    assert.deepEqual(stored().approval, [{ require: 'Person' }, ...four])
    assert.equal(patches()[0].as, ADA)
  })

  for (const actions of ['service-account', false])
    it(`shows them and says who changes them where nobody signs in, with actions ${actions || 'off'}`, async () => {
      await serve(withRules(four), actions)
      const page = await open()
      await section(page).getByText('A change of more than 400 lines: waits for you').waitFor()
      await section(page).getByText('Nobody signs in to this page').waitFor()
      assert.equal(await button(page, 'Change what waits').count(), 0)
    })

  for (const theme of ['light', 'dark'])
    for (const [width, height] of [
      [1440, 1000],
      [390, 844],
    ])
      it(`fits and passes axe at ${width} px, ${theme}`, async () => {
        const rules = [risk, big, ...byHand, docs]
        await serve(
          withRules(rules, [
            ['Rename the order tables', 2, BIG],
            ['Let a customer change an address', 4, 'approval rule 4 asks for a person'],
          ]),
        )
        const page = await open({
          viewport: { width, height: SHOTS ? 3400 : height },
          colorScheme: theme,
          deviceScaleFactor: SHOTS ? 2 : 1,
        })
        const look = async (name) => {
          const wide = await page.evaluate(() => globalThis.document.documentElement.scrollWidth)
          assert.ok(wide <= width, `${name} is ${wide} px wide`)
          const { violations } = await new AxeBuilder({ page }).withTags(WCAG).analyze()
          assert.deepEqual(
            violations.map((v) => `${v.id}: ${v.nodes[0].html}`),
            [],
            name,
          )
          if (SHOTS) await section(page).screenshot({ path: path.join(SHOTS, `waits-${name}-${width}-${theme}.png`) })
        }
        await look('rules')
        await button(page, 'Change what waits').click()
        await tick(page, 'New or updated dependencies').check()
        await look('form')
        await button(page, 'Add a rule').click()
        await section(page).getByLabel('Files', { exact: true }).fill('*payments/*')
        await look('own')
        await button(page, 'Add this rule').click()
        await tick(page, 'Big changes').uncheck()
        await button(page, 'Save').click()
        await button(page, /^Save, and merge|^Save anyway/).waitFor()
        await look('merges')
        await tick(page, 'Everything').check()
        await look('everything')
        await button(page, 'Save').click()
        await section(page).getByRole('status').waitFor()
        await look('saved')
      })
})
