// End-to-end check of what a person chooses for the crews of an app (#994) with the built page and the server's own
// writes: a crew's own approval rules and the app's again, who helps, who takes which label, and what an attempt may
// cost, on one crew's page and for all of the app's at once; and who may not, with why.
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
const CREW = `project=${NS}&ns=${NS}&kind=Crew&name=orders-api`

const risk = { labels: ['risk/high'], require: 'Person' }
const big = { changedLinesOver: 400, require: 'Person' }
/** The operator's name for a list of rules (internal/model ApprovalRulesKey). */
const keyOf = (rules) => {
  const list = (items = []) => `[${items.map((i) => JSON.stringify(i)).join(' ')}]`
  const text = rules.map((r) => `${list(r.paths)} ${list(r.labels)} ${r.changedLinesOver ?? 0} "${r.require}"\n`)
  return createHash('sha256').update(text.join('')).digest('hex').slice(0, 16)
}

/** The app and its crews: orders-api with a helper or two, storefront with none, and the rules and the limit of both. */
function withCrews({ rules = [], usd, held = [], plan = false } = {}) {
  return (data) => {
    if (!data.problems) return
    const app = data.problems.find((p) => p.metadata.name === 'webshop')
    if (rules.length || usd) app.spec.crewDefaults = { ...(rules.length && { approval: rules }), taskBudgetUSD: usd }
    for (const crew of data.crews) {
      crew.metadata.labels = { ...crew.metadata.labels, 'factory.thopus.io/problem': 'webshop' }
      if (rules.length) crew.spec.approval = rules
      if (usd) crew.spec.taskBudgetUSD = usd
      const record = { ...(rules.length && { approval: keyOf(rules) }), ...(usd && { taskBudgetUSD: usd }) }
      crew.metadata.annotations = {
        ...crew.metadata.annotations,
        'factory.thopus.io/problem-crew-defaults': JSON.stringify(record),
      }
    }
    const spec = data.tasks.find((t) => t.metadata.name === 'orders-api-21-spec')
    if (!plan) data.tasks = data.tasks.filter((t) => t !== spec)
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
const BIG = 'approval rule 2 (more than 400 changed lines) asks for a person'

describe('What a person chooses for the crews (#994)', () => {
  let api
  let ui
  let issuer
  let base
  let browser
  let person
  /** The app's crews. */
  let names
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
    const made = await fixtureApi(Date.now(), change)
    api = made.api
    names = made.story.crews.map((c) => c.metadata.name)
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

  async function open(where, { role = 'owner', as = person, ...options } = {}) {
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
    await page.goto(`${base}/?${where}`)
    await page.getByRole('heading', { name: 'What waits for you' }).waitFor()
    return page
  }
  /** A panel by its title. */
  const panel = (page, title) =>
    page.locator('section.panel').filter({ has: page.getByRole('heading', { name: title, exact: true }) })
  const click = (at, name) => at.getByRole('button', { name, exact: true }).click()
  /** Once no form is open there and it says so: the other form of a panel may have said it before. */
  const saved = async (at) => {
    await at.locator('form').waitFor({ state: 'detached' })
    await at.getByRole('status').filter({ hasText: 'Saved.' }).last().waitFor()
  }
  const crew = (name = 'orders-api') => api.get('crews', name).spec
  const patches = () => api.writes.filter((w) => w.method === 'PATCH' && !w.path.includes('dryRun'))

  it('gives one crew rules of its own, and the app’s again, after saying what that lets go', async () => {
    await serve(withCrews({ rules: [risk, big], held: [['Rename the tables', 2, BIG]] }))
    const page = await open(CREW)
    const waits = panel(page, 'What waits for you')
    await waits.getByText('As in the whole app').waitFor()
    await click(waits, 'Choose something else here')
    await waits.getByRole('checkbox', { name: 'Everything', exact: true }).check()
    await click(waits, 'Save')
    await saved(waits)
    assert.deepEqual(crew().approval, [{ require: 'Person' }, risk, big])
    assert.equal(patches()[0].as, OWNER)
    await waits.getByText('These are this crew’s own.').waitFor()
    // The app has fewer now, so its own hold more than the app's would.
    await click(waits, 'Use the app’s again')
    await waits.getByText('Then this counts here').waitFor()
    await waits.getByRole('button', { name: /^Use the app’s(,|$)/ }).click()
    await saved(waits)
    assert.equal(crew().approval, undefined)
    await waits.getByText('As in the whole app').waitFor()
    // The operator has yet to write the app's on it: the page shows them all the same.
    await waits.getByText('A change of more than 400 lines: waits for you').waitFor()
  })

  it('takes away the rules that came with another part’s code, after saying what that lets go', async () => {
    const shop = { crew: 'shop', approval: [{ paths: ['*pay/*'], require: 'Person' }] }
    const mall = { crew: 'mall', approval: [{ require: 'Reviewer' }] }
    const why =
      'approval rule 1 (paths *pay/*) asks for a person for pay/a.py, by the rules of Crew shop, which came here with its code'
    await serve((data) => {
      withCrews({ rules: [big], held: [['Pay by card', undefined, why]] })(data)
      if (!data.problems) return
      data.crews.find((c) => c.metadata.name === 'orders-api').spec.inheritedApproval = [shop, mall]
      const task = data.tasks.find((t) => t.metadata.name === 'orders-api-40')
      const lists = [shop, mall].map((l) => `"${l.crew}" "${keyOf(l.approval)}"\n`).join('')
      task.status.approval.rules = createHash('sha256')
        .update(`"${keyOf([big])}"\n${lists}`)
        .digest('hex')
        .slice(0, 16)
    })
    const page = await open(CREW)
    const waits = panel(page, 'What waits for you')
    await click(waits, 'Take away the rules from shop')
    await waits.getByText('1 change that waits for you now will be merged:').waitFor()
    await waits.getByText('Pay by card').waitFor()
    assert.equal(patches().length, 0)
    await click(waits, 'Take away, and merge 1 change')
    await saved(waits)
    assert.deepEqual(crew().inheritedApproval, [mall])
    assert.equal(patches()[0].as, OWNER)
    await click(waits, 'Take away the rules from mall')
    await click(waits, 'Take away')
    await saved(waits)
    assert.equal(crew().inheritedApproval, undefined)
  })

  it('writes “the reviewer is enough” when a crew’s own list is empty under an app with rules', async () => {
    await serve(withCrews({ rules: [risk] }))
    const page = await open(CREW)
    const waits = panel(page, 'What waits for you')
    await click(waits, 'Choose something else here')
    await waits.getByRole('checkbox', { name: 'What is called risky', exact: true }).uncheck()
    await click(waits, 'Save')
    await saved(waits)
    assert.deepEqual(crew().approval, [{ require: 'Reviewer' }])
    assert.deepEqual(crew('storefront').approval, [risk])
  })

  it('sets, changes and takes away who helps one crew', async () => {
    await serve(withCrews({ plan: true }))
    const page = await open(CREW)
    const who = panel(page, 'Who helps')
    await click(who, 'Change who helps')
    await who.getByLabel('Sorts new issues').selectOption('-')
    await who.getByLabel('Tries the result').selectOption('claude')
    await who.getByLabel('Who approves its plan').selectOption('Reviewer')
    await who.getByText('1 plan that waits for you now will go ahead without you:').waitFor()
    await who.getByRole('button', { name: 'Save', exact: true }).dblclick()
    assert.equal(patches().length, 0)
    await click(who, 'Save anyway')
    await saved(who)
    assert.equal(crew().triager, undefined)
    assert.deepEqual([crew().verifier, crew().specApproval], [{ name: 'claude' }, 'Reviewer'])
    await click(who, 'Change who helps')
    await who.getByLabel('Writes a plan first').selectOption('-')
    assert.equal(await who.getByLabel('Who approves its plan').count(), 0)
    await who.getByLabel('Tries the result').selectOption('-')
    await click(who, 'Save')
    await saved(who)
    for (const key of ['triager', 'specWriter', 'specApproval', 'verifier']) assert.equal(crew()[key], undefined, key)
  })

  it('says which work started by hand merges once nobody tries the result', async () => {
    const fixture = withCrews({ held: [['Export the orders', 0, 'a person started it, and claude doesn’t verify it']] })
    await serve((data) => {
      fixture(data)
      if (!data.crews) return
      const { spec } = data.crews.find((c) => c.metadata.name === 'orders-api')
      spec.verifier = { name: 'claude' }
      const task = data.tasks.find((t) => t.metadata.name === 'orders-api-40')
      delete task.metadata.labels['factory.thopus.io/crew']
      task.spec.reviewerRef = spec.reviewer
      delete task.spec.verifierRef
    })
    const page = await open(CREW)
    const who = panel(page, 'Who helps')
    await click(who, 'Change who helps')
    await who.getByLabel('Tries the result').selectOption('-')
    await who.getByText('1 change that waits for you now will be merged:').waitFor()
    await who.getByRole('link', { name: '#40 Export the orders' }).waitFor()
    await click(who, 'Save')
    assert.equal(patches().length, 0)
    await click(who, 'Save anyway')
    await saved(who)
    assert.equal(crew().verifier, undefined)
  })

  it('sets, orders and takes away the labels of one crew, and never over what somebody else chose', async () => {
    await serve(withCrews())
    const page = await open(CREW)
    const labels = panel(page, 'Who takes which label')
    await click(labels, 'Change the labels')
    const before = crew().routes
    await click(labels, 'Add a label')
    await click(labels, 'Save')
    await labels.getByText('Say which label.').waitFor()
    const row = labels.getByRole('group').last()
    await row.getByLabel('Label', { exact: true }).fill('R&D')
    await row.getByLabel('Builds it').selectOption('claude')
    await click(labels, 'Move up: R&D')
    await click(labels, 'Save')
    await saved(labels)
    assert.deepEqual(crew().routes, [{ label: 'R&D', implementer: { name: 'claude' } }, ...before])
    await click(labels, 'Change the labels')
    for (const { label } of crew().routes) await click(labels, `Take out: ${label}`)
    api.changeBeforeNextWrite('crews', 'orders-api', (c) => {
      c.spec.routes = before
      c.metadata.generation += 1
      return c
    })
    await click(labels, 'Save')
    await click(labels, 'Look again')
    assert.deepEqual(crew().routes, before)
    for (const { label } of before) await click(labels, `Take out: ${label}`)
    await click(labels, 'Save')
    await saved(labels)
    assert.equal(crew().routes, undefined)
    await labels.getByText('No label makes a difference.').waitFor()
  })

  it('sets what an attempt may cost for the app, for one crew, and the app’s again', async () => {
    await serve(withCrews({ usd: 5 }))
    const page = await open(CREW)
    const cost = () => page.getByRole('textbox', { name: /^Cost per attempt/ })
    const form = page.locator('form').filter({ has: cost() })
    await form.getByText('$5, as in the whole app').waitFor()
    assert.equal(await form.getByRole('button', { name: 'Use the app’s again' }).count(), 0)
    await cost().fill('20')
    await click(form, 'Set limit')
    await form.getByText('$20, this crew’s own. The app has $5').waitFor()
    assert.equal(crew().taskBudgetUSD, 20)
    await click(form, 'Use the app’s again')
    await form.getByText('$5, as in the whole app').waitFor()
    assert.equal(crew().taskBudgetUSD, undefined)
    await page.goto(`${base}/?${APP}`)
    await cost().fill('0')
    await click(form, 'Set limit')
    await form.getByRole('alert').waitFor()
    await cost().fill('8')
    await click(form, 'Set limit')
    await form.getByText('$8').waitFor()
    assert.equal(api.get('problems', 'webshop').spec.crewDefaults.taskBudgetUSD, 8)
    await click(form, 'Remove limit')
    await form.getByText('no limit yet').waitFor()
    assert.equal(api.get('problems', 'webshop').spec.crewDefaults.taskBudgetUSD, undefined)
  })

  it('chooses for all crews of the app at once, and leaves alone what wasn’t chosen', async () => {
    await serve(withCrews())
    const own = crew().specWriter
    const page = await open(APP)
    const all = panel(page, 'The app’s crews')
    await click(all, 'Change who helps in all')
    await all.getByLabel('Tries the result').selectOption('claude')
    assert.equal(await all.getByLabel('Writes a plan first').inputValue(), '=')
    await all.getByRole('button', { name: /^Save for/ }).click()
    await saved(all)
    for (const name of names) assert.deepEqual(crew(name).verifier, { name: 'claude' }, name)
    assert.deepEqual([crew().specWriter, crew('storefront').specWriter], [own, undefined])
    await click(all, 'Change the labels for all')
    await click(all, 'Add a label')
    await all.getByLabel('Label', { exact: true }).fill('hard')
    await all.getByLabel('Builds it').selectOption('claude')
    await all.getByText('has lines that aren’t here. This table takes their place.').waitFor()
    await all.getByRole('button', { name: /^Save for/ }).click()
    await saved(all)
    for (const name of names) assert.deepEqual(crew(name).routes, [{ label: 'hard', implementer: { name: 'claude' } }])
    await click(all, 'Change who helps in all')
    for (const job of ['Tries the result', 'Writes a plan first', 'Sorts new issues'])
      await all.getByLabel(job).selectOption('-')
    await all.getByRole('button', { name: /^Save for/ }).click()
    await saved(all)
    for (const name of names)
      for (const key of ['triager', 'specWriter', 'specApproval', 'verifier']) assert.equal(crew(name)[key], undefined)
  })

  it('changes none of the crews when one would be refused, and names the one that failed after that', async () => {
    await serve(withCrews())
    const page = await open(APP)
    const all = panel(page, 'The app’s crews')
    await click(all, 'Change who helps in all')
    await all.getByLabel('Tries the result').selectOption('claude')
    const of = (dryRun) => (w) => w.path.endsWith('/storefront') && Boolean(w.dryRun) === dryRun
    api.refuseWrite(of(true), 'not this one')
    await click(all, 'Save for 3 crews')
    await all.getByText('Nothing was changed.').waitFor()
    for (const name of names) assert.equal(crew(name).verifier, undefined, name)
    api.refuseWrite(of(false), 'not this one')
    await click(all, 'Save for 3 crews')
    await all.getByRole('button', { name: 'Save for 1 crew', exact: true }).waitFor()
    await all.getByText('Storefront crew: ').waitFor()
    assert.deepEqual(crew().verifier, { name: 'claude' })
    await click(all, 'Save for 1 crew')
    await saved(all)
    assert.deepEqual(crew('storefront').verifier, { name: 'claude' })
  })

  it('gives the crews that lack one an agent that sorts new issues, from what is called risky', async () => {
    await serve(withCrews())
    const page = await open(APP)
    const waits = panel(page, 'What waits for you')
    await click(waits, 'Change what waits')
    await click(waits, 'Let it sort new issues')
    await waits.getByText('Saved. That agent sorts new issues').waitFor()
    assert.ok(crew('storefront').triager)
  })

  it('shows them read only to who may only act, with who may, and takes only what an attempt costs', async () => {
    await serve(withCrews({ rules: [risk] }), 'oidc')
    const page = await open(CREW)
    await panel(page, 'What waits for you').getByText('This decides who guards the app.').waitFor()
    await panel(page, 'Who helps').getByText('one of the project’s settings').waitFor()
    for (const title of ['What waits for you', 'Who helps', 'Who takes which label'])
      assert.equal(await panel(page, title).getByRole('button').count(), 0, title)
    // The server says no as well, whatever page asks.
    for (const [key, was, value] of [
      ['approval', [risk], []],
      ['verifier', null, { name: 'claude' }],
    ]) {
      const path = `/spec/${key}`
      const res = await fetch(`${base}/k8s/apis/factory.thopus.io/v1beta1/namespaces/${NS}/crews/orders-api`, {
        method: 'PATCH',
        headers: { 'content-type': 'application/json-patch+json', cookie: person.cookie },
        body: JSON.stringify([
          { op: 'test', path, value: was },
          { op: 'add', path, value },
        ]),
      })
      assert.equal(res.status, 403, key)
    }
    assert.equal(patches().length, 0)
    await page.getByRole('textbox', { name: /^Cost per attempt/ }).fill('4')
    await page.getByRole('button', { name: 'Set limit' }).click()
    await page.getByText('$4, this crew’s own').waitFor()
    assert.equal(patches()[0].as, ADA)
  })

  for (const actions of ['service-account', false])
    it(`says who changes them where nobody signs in, with actions ${actions || 'off'}`, async () => {
      await serve(withCrews({ rules: [risk] }), actions)
      for (const [where, title] of [
        [CREW, 'Who helps'],
        [APP, 'The app’s crews'],
      ]) {
        const page = await open(where)
        await panel(page, title).getByText('Nobody signs in to this page').waitFor()
        assert.equal(await panel(page, title).getByRole('button').count(), 0)
      }
    })

  for (const theme of ['light', 'dark'])
    for (const [width, height] of [
      [1440, 1000],
      [390, 844],
    ])
      it(`fits and passes axe at ${width} px, ${theme}`, async () => {
        await serve((data) => {
          withCrews({ rules: [risk, big], usd: 20, plan: true, held: [['Rename the order tables', 2, BIG]] })(data)
          const has = data.crews?.find((c) => c.metadata.name === 'orders-api')
          if (has)
            has.spec.inheritedApproval = [{ crew: 'payments', approval: [{ paths: ['*pay/*'], require: 'Person' }] }]
        })
        const options = {
          viewport: { width, height: SHOTS ? 4200 : height },
          colorScheme: theme,
          deviceScaleFactor: SHOTS ? 2 : 1,
        }
        const look = async (page, at, name) => {
          const wide = await page.evaluate(() => globalThis.document.documentElement.scrollWidth)
          assert.ok(wide <= width, `${name} is ${wide} px wide`)
          // Nothing runs out of its panel either, where the page would only cut it off.
          const out = await at.evaluate((el) => {
            const edge = el.getBoundingClientRect().right + 1
            return [...el.querySelectorAll('p, select, input, button')]
              .filter((e) => e.getBoundingClientRect().right > edge)
              .map((e) => e.outerHTML.slice(0, 120))
          })
          assert.deepEqual(out, [], name)
          const { violations } = await new AxeBuilder({ page }).withTags(WCAG).analyze()
          assert.deepEqual(
            violations.map((v) => `${v.id}: ${v.nodes[0].html}`),
            [],
            name,
          )
          if (SHOTS) await at.screenshot({ path: path.join(SHOTS, `crew-${name}-${width}-${theme}.png`) })
        }
        const page = await open(CREW, options)
        await look(page, page.locator('.object-page'), 'page')
        const waits = panel(page, 'What waits for you')
        await click(waits, 'Choose something else here')
        await waits.getByRole('checkbox', { name: 'Everything', exact: true }).check()
        await click(waits, 'Save')
        await saved(waits)
        await click(waits, 'Use the app’s again')
        await look(page, waits, 'apps-again')
        await click(waits, 'Cancel')
        await click(waits, 'Take away the rules from payments')
        await look(page, waits, 'inherited')
        const who = panel(page, 'Who helps')
        await click(who, 'Change who helps')
        await who.getByLabel('Who approves its plan').selectOption('Reviewer')
        await look(page, who, 'helpers')
        const labels = panel(page, 'Who takes which label')
        await click(labels, 'Change the labels')
        await click(labels, 'Add a label')
        await click(labels, 'Save')
        await look(page, labels, 'labels')
        const app = await open(APP, options)
        const all = panel(app, 'The app’s crews')
        await look(app, all, 'all')
        await click(all, 'Change who helps in all')
        await look(app, all, 'all-helpers')
        await click(all, 'Cancel')
        await click(all, 'Change the labels for all')
        await all.getByText('has lines that aren’t here').waitFor()
        await look(app, all, 'all-labels')
        const rules = panel(app, 'What waits for you')
        await click(rules, 'Change what waits')
        await look(app, rules, 'triager')
        await look(app, app.locator('form').filter({ hasText: 'Cost per attempt' }), 'cost')
      })
})
