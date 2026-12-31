// End-to-end check of "I have a repository" (#994) with the built page and the server's own writes: from the form in
// New idea, through the one file that the repository's people commit, and the checks a person chooses, to a crew at
// work. The operator's part is done by the test (as internal/controller/problem_adopt.go does it). Then what may go
// wrong: two people at once, a proposal that changed, an app being removed, and who hasn't the right.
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
import { launchChromium } from '../scripts/browser.mjs'
import { createServer, resolveUpstream } from '../server.mjs'
import { listen } from './fakeApi.mjs'
import { fixtureApi } from './fixture.mjs'

const dist = path.join(path.dirname(fileURLToPath(import.meta.url)), '..', 'dist')
const NS = 'webshop'
const HOME = 'thopus-system'
const ME = 'thopus:owner'
const WCAG = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa']
const SHOTS = process.env.THOPUS_UI_SHOTS
const APP = 'invoices'
const PAGE = `project=${NS}&ns=${NS}&kind=Problem&name=${APP}`
const URL_ = 'https://git.example.com/shop/invoices'
const FILE = `project: ${NS}\nproblem: ${APP}\nunit: ${APP}\ntype: service\nscaffoldedFrom: []\n`
const PROPOSED = ['ci / test*', 'ci / lint*']
/** Kind names, fields, reasons and commands, which the page never says. */
const KUBERNETES = /\b(Problems?|Units?|Crews?|kubectl|WaitingForFile|NameTaken|UnitDeleted)\b|\b(spec|status)\.[a-z]/

describe('I have a repository (#994)', () => {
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
    const host = {
      apiVersion: 'factory.thopus.io/v1beta1',
      kind: 'GitProvider',
      metadata: { name: 'forge', namespace: NS },
      spec: { provider: 'gitea', url: 'https://git.example.com', owner: 'shop', credentialsSecretRef: { name: 'x' } },
      status: { operatorLogin: 'bot', conditions: [{ type: 'CredentialsValid', status: 'True', reason: 'Valid' }] },
    }
    api = (await fixtureApi(Date.now(), (data) => data.gitProviders?.splice(0, Infinity, host))).api
    api.addSecret(HOME, SECRET)
    ui = createServer({
      distDir: dist,
      upstream: resolveUpstream({ K8S_API: await listen(api.server) }),
      log: () => {},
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
    assert.ok(session)
    api.grantSettings(ME)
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

  async function open(query, options = {}) {
    const context = await browser.newContext({
      viewport: { width: 1440, height: 1000 },
      reducedMotion: 'reduce',
      ...options,
    })
    await context.grantPermissions(['clipboard-read', 'clipboard-write'], { origin: base })
    await context.addInitScript(
      (token) => {
        globalThis.localStorage.setItem('thopus.role', 'owner')
        if (token) globalThis.sessionStorage.setItem('thopus.session', token)
      },
      options.signedOut ? undefined : session,
    )
    const page = await context.newPage()
    page.setDefaultTimeout(10000)
    page.on('pageerror', (err) => errors.push(err.message))
    await page.goto(`${base}/?${query}`)
    return page
  }

  // The operator's part.
  const cond = (type, status, reason) => ({
    type,
    status,
    reason,
    message: 'Unit invoices: name them in spec.checkContexts',
    lastTransitionTime: new Date().toISOString(),
  })
  const says = (conditions, checkContexts) => {
    const problem = structuredClone(api.get('problems', APP))
    const adoption = { repositoryURL: URL_, identity: FILE, ...(checkContexts ? { checkContexts } : {}) }
    problem.status = { phase: 'HandWritten', adoption, conditions }
    api.modify('problems', problem)
  }
  const waitsForFile = (reason = 'WaitingForFile') => says([cond('Adopted', 'False', reason)])
  const adopted = (status, reason, checks) =>
    says([cond('Adopted', 'True', 'Adopted'), cond('ChecksProposed', status, reason)], checks)
  const makes = () => {
    const metadata = { name: APP, namespace: NS, labels: { 'factory.thopus.io/problem': APP } }
    api.add('units', {
      apiVersion: 'factory.thopus.io/v1beta1',
      kind: 'Unit',
      metadata,
      spec: {
        problemRef: { name: APP },
        displayName: APP,
        type: 'service',
        gitProviderRef: { name: 'forge' },
        adopt: true,
      },
      status: { phase: 'Pending', conditions: [cond('Scaffolded', 'False', 'WaitingForFile')] },
    })
    api.add('crews', {
      apiVersion: 'factory.thopus.io/v1beta1',
      kind: 'Crew',
      metadata,
      spec: {
        unitRef: { name: APP },
        implementer: { name: 'claude' },
        reviewer: { name: 'claude' },
        approval: [{ require: 'Person' }],
      },
      status: { phase: 'Waiting', conditions: [] },
    })
  }
  const partIs = (phase, conditions) => {
    const unit = structuredClone(api.get('units', APP))
    unit.status = { phase, repositoryURL: URL_, conditions }
    api.modify('units', unit)
  }
  /** The app as it is before its first word from the operator. */
  const addApp = () =>
    api.add('problems', {
      apiVersion: 'factory.thopus.io/v1beta1',
      kind: 'Problem',
      metadata: { name: APP, namespace: NS },
      spec: { adopt: { repository: APP, checkCommand: 'npm test' }, gitProviderRef: { name: 'forge' } },
    })
  const proposes = (checks = PROPOSED) => {
    addApp()
    makes()
    partIs('Ready', [cond('Scaffolded', 'True', 'Adopted'), cond('Protected', 'False', 'NoMatchingCheck')])
    adopted('True', 'ChecksProposed', checks)
  }

  const panel = (page) => page.getByRole('region', { name: `The repository of ${APP}` })
  const head = (page, text) => page.locator('.app-head').getByText(text).waitFor()
  const button = (at, name) => at.getByRole('button', { name })
  const checks = () => api.get('units', APP).spec.checkContexts
  const plain = async (page) => {
    // It opens beside the page it was opened from, as every object does.
    const said = await page.getByRole('dialog', { name: `App ${APP}` }).innerText()
    assert.match(said, /repository/)
    assert.doesNotMatch(said, KUBERNETES)
  }
  const dialogOf = async (page) => {
    await button(page, 'New idea').first().click()
    const dialog = page.getByRole('dialog')
    await dialog.getByRole('radio', { name: 'I have a repository' }).check()
    await page.getByRole('dialog', { name: 'Use a repository you have' }).waitFor()
    return dialog
  }

  it('goes from the form through the file to a working crew', async () => {
    const page = await open(`project=${NS}`)
    const dialog = await dialogOf(page)
    const add = button(dialog, 'Add the repository')
    assert.ok(await add.isDisabled())
    await dialog.getByLabel('Which repository?').fill('https://github.com/shop/invoices')
    await dialog.getByText('That address is not on Gitea (forge)').waitFor()
    await dialog.getByLabel('Which repository?').fill('other/invoices')
    await dialog.getByText('only the repositories of shop').waitFor()
    assert.ok(await add.isDisabled())
    await dialog.getByLabel('Which repository?').fill(URL_)
    await dialog.getByLabel('Which command checks it?').fill('npm test')
    assert.equal(await dialog.getByLabel('Name', { exact: true }).inputValue(), APP)
    api.writes.length = 0
    await add.click()
    await dialog.getByText('One file to go').waitFor()
    assert.deepEqual(
      api.writes.map(({ method, body, as }) => ({ method, spec: body.spec, as })),
      [
        {
          method: 'POST',
          spec: { adopt: { repository: APP, checkCommand: 'npm test' }, gitProviderRef: { name: 'forge' } },
          as: ME,
        },
      ],
    )

    // The operator writes the file's text, and the dialog shows it without a reload.
    makes()
    waitsForFile()
    const file = dialog.getByLabel('The text of .thopus.yaml')
    await file.waitFor()
    assert.equal(await file.textContent(), FILE)
    await button(dialog, 'Copy the text').click()
    await button(dialog, 'Copied').waitFor()
    assert.equal(await page.evaluate(() => globalThis.navigator.clipboard.readText()), FILE)
    await dialog.getByRole('link', { name: 'Open its page' }).click()

    // Its page says the same, and claims to know no more than the operator says.
    await head(page, `thopus doesn’t see its file on the main branch of ${APP}.`)
    await page.getByRole('dialog', { name: 'Use a repository you have' }).waitFor({ state: 'detached' })
    assert.equal(await panel(page).getByLabel('The text of .thopus.yaml').textContent(), FILE)
    assert.equal(
      await panel(page).getByRole('link', { name: 'Add it on the Git host' }).getAttribute('href'),
      `${URL_}/_new/main/?filename=.thopus.yaml`,
    )
    await panel(page).getByText('thopus never writes to a repository without this file').waitFor()
    await panel(page).getByText('Each change waits for your yes, and then thopus merges it').waitFor()
    assert.equal(await panel(page).getByRole('link', { name: 'Open the repository' }).count(), 0)
    await plain(page)

    // The file is there: thopus adopts it, and finds two checks.
    partIs('Ready', [cond('Scaffolded', 'True', 'Adopted'), cond('Protected', 'False', 'NoMatchingCheck')])
    says([cond('Adopted', 'True', 'Adopted')])
    await head(page, 'looks for its checks')
    adopted('True', 'ChecksProposed', PROPOSED)
    const take = button(panel(page), 'Guard main with these 2 checks')
    await take.waitFor()
    await plain(page)
    assert.equal(checks(), undefined, 'nobody chose yet')
    api.writes.length = 0
    await take.click()
    await head(page, `The checks of ${APP} are chosen.`)
    assert.deepEqual(checks(), PROPOSED)
    assert.deepEqual(
      api.writes.map((w) => [w.method, w.path.split('/').slice(-2).join('/'), w.as]),
      [['PATCH', `units/${APP}`, ME]],
    )

    // thopus guards main, and the crew starts.
    partIs('Ready', [cond('Scaffolded', 'True', 'Adopted'), cond('Protected', 'True', 'Protected')])
    const crew = structuredClone(api.get('crews', APP))
    crew.status = { phase: 'Working', conditions: [cond('Ready', 'True', 'Ready')] }
    api.modify('crews', crew)
    adopted('False', 'ChecksFound')
    await head(page, `thopus works in ${APP}.`)
    await panel(page).getByText('status/ready').waitFor()
    assert.equal(await panel(page).getByRole('link', { name: 'Open the repository' }).getAttribute('href'), URL_)
    await plain(page)
  })

  it('asks for it once in Decisions, which leads to its page', async () => {
    proposes()
    const page = await open(`area=decisions&project=${NS}`)
    const asked = page.getByText(`Choose the checks that guard ${APP}`)
    await asked.first().click()
    assert.equal(await page.getByText('needs its checks named').count(), 0)
    await page.getByRole('link', { name: 'Choose', exact: true }).click()
    await button(panel(page), 'Guard main with these 2 checks').waitFor()
  })

  it('takes fewer checks, but never none', async () => {
    proposes()
    const page = await open(PAGE)
    await panel(page).getByLabel('ci / lint*').uncheck()
    await panel(page).getByLabel('ci / test*').uncheck()
    assert.ok(await button(panel(page), 'Guard main with the chosen checks').isDisabled())
    await panel(page).getByLabel('ci / test*').check()
    await button(panel(page), 'Guard main with this check').click()
    await head(page, 'are chosen')
    assert.deepEqual(checks(), ['ci / test*'])
  })

  it('doesn’t undo what somebody else chose at the same moment', async () => {
    proposes()
    const page = await open(PAGE)
    const take = button(panel(page), 'Guard main with these 2 checks')
    await take.waitFor()
    api.changeBeforeNextWrite('units', APP, (unit) => {
      unit.spec.checkContexts = ['somebody / else']
      unit.metadata.generation += 1
      return unit
    })
    await take.click()
    await panel(page).getByText('nothing was saved').waitFor()
    assert.deepEqual(checks(), ['somebody / else'])
    await button(panel(page), 'Look again').click()
    await take.waitFor()
  })

  it('takes no check that came or went since the page showed them', async () => {
    proposes()
    const page = await open(PAGE)
    await button(panel(page), 'Guard main with these 2 checks').waitFor()
    adopted('True', 'ChecksProposed', ['ci / test*', 'ci / new*'])
    await panel(page).getByText('The checks changed since this page showed them.').waitFor()
    assert.equal(await button(panel(page), /Guard main/).count(), 0)
    assert.equal(await panel(page).getByLabel('ci / new*').count(), 0)
    await button(panel(page), 'Look again').click()
    await panel(page).getByLabel('ci / new*').waitFor()
    assert.equal(checks(), undefined)
  })

  it('has Pause, a budget per day, a limit per attempt and parallel work once it has a part (#1046)', async () => {
    addApp()
    waitsForFile('NameTaken')
    const page = await open(`${PAGE}&otab=settings`)
    await page.getByText('It has no part, so there is nothing to set.').waitFor()
    assert.equal(await button(page, `Pause ${APP}`).count(), 0)

    makes()
    adopted('False', 'ChecksFound')
    const settings = page.getByRole('region', { name: `Settings of ${APP}` })
    const spec = () => api.get('problems', APP).spec
    /** Presses it, and waits for the page to say what is so now. */
    const press = async (at, name, said) => {
      api.writes.length = 0
      await button(at, name).click()
      await said.waitFor()
      assert.deepEqual(
        api.writes.map((w) => [w.method, w.path.split('/').slice(-2).join('/'), w.as]),
        [['PATCH', `problems/${APP}`, ME]],
      )
    }
    await settings.getByLabel(/^Budget per day/).fill('20')
    await press(settings, 'Set budget', settings.getByText(/a higher budget: \$20/))
    await settings.getByLabel(/^Cost per attempt/).fill('5')
    await press(settings, 'Set limit', settings.getByText(/limit is higher: \$5, unless its crew has one of its own/))
    await settings.getByLabel(/^Parallel/).fill('2')
    await press(settings, 'Set parallel', settings.getByText('How many issues its crew works on at once: 2.'))
    assert.deepEqual([spec().dailyBudgetUSD, spec().crewDefaults.taskBudgetUSD, spec().parallel], [20, 5, 2])
    // No planner works there, so there is none to set, and no plan whose releases go out.
    assert.equal(await page.getByRole('group', { name: 'Autopilot' }).count(), 0)
    assert.equal(await page.getByRole('region', { name: `Releases of ${APP} on GitHub` }).count(), 0)
    assert.doesNotMatch(await settings.innerText(), KUBERNETES)

    await press(page, `Pause ${APP}`, button(page, `Resume ${APP}`))
    assert.equal(spec().paused, true)
    await head(page, 'Paused.')
    await head(page, 'work already running finishes')
    await press(page, `Resume ${APP}`, button(page, `Pause ${APP}`))
    assert.ok(!spec().paused)
    await head(page, `thopus works in ${APP}.`)
  })

  it('takes no change of an app that is being removed', async () => {
    proposes()
    const page = await open(PAGE)
    const take = button(panel(page), 'Guard main with these 2 checks')
    await take.waitFor()
    const problem = structuredClone(api.get('problems', APP))
    problem.metadata.deletionTimestamp = new Date().toISOString()
    api.modify('problems', problem)
    await head(page, 'Being removed.')
    assert.equal(await panel(page).count(), 0)
  })

  it('says who chooses to a person who may not, and lets who isn’t signed in sign in', async () => {
    proposes()
    api.grantSettings(ME, false)
    const page = await open(PAGE)
    await panel(page).getByText('This decides what guards main.').waitFor()
    await panel(page).getByText('ci / lint*').waitFor()
    assert.equal(await button(panel(page), /Guard main/).count(), 0)
    const out = await open(PAGE, { signedOut: true })
    await panel(out).getByRole('link', { name: 'Sign in' }).waitFor()
    assert.equal(await button(panel(out), /Guard main/).count(), 0)
  })

  it('says why an app isn’t made, and keeps what was typed', async () => {
    const page = await open(`project=${NS}`)
    const dialog = await dialogOf(page)
    await dialog.getByLabel('Which repository?').fill(APP)
    api.refuseNextWrite('The API server says no.')
    await button(dialog, 'Add the repository').click()
    await dialog.getByText('The API server says no.').waitFor()
    assert.equal(await dialog.getByLabel('Which repository?').inputValue(), APP)
  })

  for (const theme of ['light', 'dark'])
    for (const [width, height] of [
      [1440, 1000],
      [390, 844],
    ])
      it(`fits and passes axe in every state at ${width} px, ${theme}`, async () => {
        const options = { viewport: { width, height }, colorScheme: theme, deviceScaleFactor: SHOTS ? 2 : 1 }
        const look = async (page, name) => {
          const wide = await page.evaluate(() => globalThis.document.documentElement.scrollWidth)
          assert.ok(wide <= width, `${name} is ${wide} px wide`)
          const { violations } = await new AxeBuilder({ page }).withTags(WCAG).analyze()
          assert.deepEqual(
            violations.map((v) => `${v.id}: ${v.nodes[0].html}`),
            [],
            name,
          )
          if (!SHOTS) return
          // The whole of it: the page, or the dialog with what it scrolls.
          await page.setViewportSize({ width, height: name.startsWith('form') ? 1500 : 1700 })
          await page.screenshot({ path: path.join(SHOTS, `repository-${name}-${width}-${theme}.png`) })
          await page.setViewportSize({ width, height })
        }
        const page = await open(`project=${NS}`, options)
        const dialog = await dialogOf(page)
        await dialog.getByLabel('Which repository?').fill('shop/invoices')
        await look(page, 'form')
        await button(dialog, 'Add the repository').click()
        await dialog.getByText('One file to go').waitFor()
        makes()
        waitsForFile()
        await dialog.getByLabel('The text of .thopus.yaml').waitFor()
        await look(page, 'form-file')
        await dialog.getByRole('link', { name: 'Open its page' }).click()
        for (const [name, said, now] of [
          ['starting', () => says([cond('Adopted', 'False', 'Adopting')]), 'gets ready'],
          ['file', () => waitsForFile(), 'doesn’t see its file'],
          ['taken', () => waitsForFile('NameTaken'), 'has a part named'],
          ['removed', () => waitsForFile('UnitDeleted'), 'was removed'],
          ['stuck', () => waitsForFile('GitHostUnavailable'), 'Something keeps thopus'],
          ['looking', () => says([cond('Adopted', 'True', 'Adopted')]), 'looks for its checks'],
          ['no-checks', () => adopted('False', 'NoChecksToPropose'), 'found no check'],
          ['choose', () => adopted('True', 'ChecksProposed', PROPOSED), 'found checks'],
          ['works', () => adopted('False', 'ChecksFound'), 'thopus works in'],
        ]) {
          said()
          await head(page, now)
          if (name === 'choose') await button(panel(page), /Guard main/).waitFor()
          await plain(page)
          await look(page, name)
          if (name !== 'works') continue
          await page.getByRole('tab', { name: 'Settings' }).click()
          await page.getByRole('region', { name: `Settings of ${APP}` }).waitFor()
          await look(page, 'settings')
        }
      })
})
