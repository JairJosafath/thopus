// End-to-end check of when things come round (#994) with the built page and the server's own writes: what a crew is
// asked for regularly, and when releases go out, on an app and on a crew. Times are those of the person's own zone;
// what somebody wrote by hand stays as it is; Run now says what it starts; and who may not is told why.
//
// Needs a build and Chromium:  npm run test:e2e
// THOPUS_UI_SHOTS=DIR also saves pictures in DIR, at 1440 and 390 px, light and dark.

import { AxeBuilder } from '@axe-core/playwright'
import assert from 'node:assert/strict'
import path from 'node:path'
import { after, afterEach, before, describe, it } from 'node:test'
import { fileURLToPath } from 'node:url'
import { launchChromium } from '../scripts/browser.mjs'
import { createServer, resolveUpstream } from '../server.mjs'
import { listen } from './fakeApi.mjs'
import { fixtureApi } from './fixture.mjs'
import { fakeIssuer } from './issuer.mjs'
import { nextOf } from '../src/model/timing.ts'

const dist = path.join(path.dirname(fileURLToPath(import.meta.url)), '..', 'dist')
const NS = 'webshop'
const WCAG = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa']
const SHOTS = process.env.THOPUS_UI_SHOTS
const APP = `project=${NS}&ns=${NS}&kind=Problem&name=webshop&otab=settings`
const CREW = `project=${NS}&ns=${NS}&kind=Crew&name=orders-api`
const RELEASES = `${CREW}&otab=activity`
const HERE = 'Europe/Amsterdam'
const DAY = 86_400_000

const DEPS = { name: 'dependencies', cron: '0 6 * * 1', timeZone: HERE, goal: 'Update the dependencies.' }
const BY_HAND = { name: 'odd', cron: '*/20 8-10 1,15 * *', timeZone: 'Asia/Tokyo', goal: 'Look at the queue.' }
const ago = (ms) => new Date(Date.now() - ms).toISOString()

/** The crew orders-api with these schedules; `app` is set by the app that made it, and `more` goes on the crew. */
function withCrew({ schedules = [DEPS], status, made = true, more = {}, cadence, off = false, project } = {}) {
  return (data) => {
    if (!data.problems) return
    const app = data.problems.find((p) => p.metadata.name === 'webshop')
    if (cadence) app.spec.releaseCadence = cadence
    Object.assign(app.spec, project)
    for (const crew of data.crews) {
      crew.metadata.labels = { ...crew.metadata.labels }
      if (made) crew.metadata.labels['factory.thopus.io/problem'] = 'webshop'
      else delete crew.metadata.labels['factory.thopus.io/problem']
      if (cadence && made) crew.spec.releaseCadence = cadence
      crew.spec.tagReleases = !off
      if (crew.metadata.name !== 'orders-api') continue
      crew.spec.schedules = schedules
      crew.status.conditions = crew.status.conditions.filter((c) => c.type !== 'Scheduled')
      crew.status.schedules = status ?? schedules.map((s) => ({ name: s.name, since: ago(1000) }))
      Object.assign(crew.spec, more.spec)
      Object.assign(crew.status, more.status)
    }
  }
}

describe('When things come round (#994)', () => {
  let api
  let ui
  let base
  let browser
  let issuer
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

  async function serve(change, actions = 'service-account') {
    api = (await fixtureApi(Date.now(), change)).api
    if (actions === 'oidc') issuer = await fakeIssuer()
    const upstream = resolveUpstream({ K8S_API: await listen(api.server) })
    ui = createServer({ distDir: dist, upstream, log: () => {}, actions, oidc: issuer?.oidc })
    base = await listen(ui)
  }

  async function open(where, { advanced = false, ...options } = {}) {
    const context = await browser.newContext({
      viewport: { width: 1440, height: 1000 },
      reducedMotion: 'reduce',
      timezoneId: HERE,
      locale: 'en-GB',
      ...options,
    })
    await context.addInitScript((on) => {
      globalThis.localStorage.setItem('thopus.role', 'owner')
      if (on) globalThis.localStorage.setItem('thopus.advanced', 'on')
    }, advanced)
    const page = await context.newPage()
    page.setDefaultTimeout(10000)
    page.on('pageerror', (err) => errors.push(err.message))
    await page.goto(`${base}/?${where}`)
    return page
  }
  const regular = (page) => page.getByRole('region', { name: 'Ask for something regularly' })
  const appReleases = (page) => page.getByRole('region', { name: 'When releases go out' })
  const crewReleases = (page) => page.getByRole('group', { name: 'When releases go out' })
  const item = (page, goal) => regular(page).getByRole('listitem').filter({ hasText: goal })
  const click = (at, name) => at.getByRole('button', { name, exact: true }).click()
  const saved = async (at, said = 'Saved') => {
    await at.locator('form').waitFor({ state: 'detached' })
    await at.getByRole('status').filter({ hasText: said }).waitFor()
  }
  const crew = () => api.get('crews', 'orders-api')
  const patches = () => api.writes.filter((w) => w.method === 'PATCH')

  it('asks for something new, from an example, in this person’s own time', async () => {
    await serve(withCrew({ schedules: [] }))
    const page = await open(CREW)
    const panel = regular(page)
    await panel.getByText('Nothing yet.').waitFor()
    await click(panel, 'Ask for something')
    await click(panel, 'Look for slow pages')
    await panel.getByLabel('How often').selectOption({ label: 'Every month' })
    await panel.getByLabel('Day of the month').selectOption('3')
    await panel.getByLabel('Time', { exact: true }).fill('07:30')
    await panel.getByText('Times are in your time zone, Europe/Amsterdam, also when its clocks change.').waitFor()
    await panel.getByText(/^The first time is .* 3 .* 07:30\.$/).waitFor()
    await click(panel, 'Save')
    await saved(panel, /^Saved\. The next time is .* 3 /)
    const [made, ...others] = crew().spec.schedules
    assert.deepEqual(others, [])
    assert.deepEqual({ ...made, goal: '' }, { name: 'slow-pages', cron: '30 7 3 * *', timeZone: HERE, goal: '' })
    await item(page, made.goal).getByText('Every month on the 3rd at 07:30').waitFor()
    assert.equal(await page.getByText('30 7 3 * *').count(), 0)
  })

  it('changes the words of one written by hand, and leaves its times as they are written', async () => {
    await serve(withCrew({ schedules: [DEPS, BY_HAND] }))
    const page = await open(CREW)
    const panel = regular(page)
    const row = item(page, BY_HAND.goal)
    await row.getByText('At times somebody wrote by hand').waitFor()
    await click(row, 'Change')
    assert.equal(await row.getByLabel('How often').inputValue(), 'as-is')
    await row.getByLabel('What to ask for').fill('Look at the queue and the logs.')
    await click(row, 'Save')
    await saved(panel)
    assert.deepEqual(crew().spec.schedules, [DEPS, { ...BY_HAND, goal: 'Look at the queue and the logs.' }])
    assert.equal(await page.getByText(BY_HAND.cron).count(), 0)
  })

  it('shows the line it is written as under Advanced alone', async () => {
    await serve(withCrew({ schedules: [DEPS, BY_HAND] }))
    const page = await open(CREW, { advanced: true })
    await regular(page).getByText('*/20 8-10 1,15 * * (Asia/Tokyo)').waitFor()
    await regular(page).getByText('0 6 * * 1 (Europe/Amsterdam)').waitFor()
  })

  it('shows a time of another zone in this person’s own, and can keep it at that all year', async () => {
    await serve(withCrew({ schedules: [{ ...DEPS, timeZone: 'Asia/Tokyo' }] }))
    const page = await open(CREW)
    const panel = regular(page)
    const row = item(page, DEPS.goal)
    // Six in the morning in Tokyo is the evening before here, an hour later in summer.
    await row.getByText(/^Every Sunday at 2[23]:00$/).waitFor()
    await row.getByText('It is set to every Monday at 06:00 in Asia/Tokyo.').waitFor()
    await click(row, 'Change')
    const time = await row.getByLabel('Time', { exact: true }).inputValue()
    assert.match(time, /^2[23]:00$/)
    await row.getByText('That is how it is now.').waitFor()
    await row.getByRole('checkbox', { name: 'Keep it at this time on my clock' }).check()
    await click(row, 'Save')
    await saved(panel)
    assert.deepEqual(crew().spec.schedules, [{ ...DEPS, cron: `0 ${time.slice(0, 2)} * * 0`, timeZone: HERE }])
  })

  it('says when the clocks skip a time, and that a time that has passed starts work at once', async () => {
    const status = [{ name: DEPS.name, since: ago(3 * DAY), lastFiled: ago(3 * DAY), lastIssue: 12 }]
    await serve(withCrew({ status }))
    const page = await open(CREW)
    const row = item(page, DEPS.goal)
    await click(row, 'Change')
    await row.getByLabel('How often').selectOption({ label: 'Every day' })
    await row.getByLabel('Time', { exact: true }).fill('02:30')
    // The end of summer time may come first: then it comes twice.
    await row.getByText(/the clocks change and 02:30 (is skipped|comes twice)/).waitFor()
    await row.getByText('so one issue starts right after you save').waitFor()
    await click(row, 'Save and start one now')
    await saved(regular(page))
    assert.equal(crew().spec.schedules[0].cron, '30 2 * * *')
  })

  it('removes one after a second look, and leaves the others', async () => {
    await serve(withCrew({ schedules: [DEPS, BY_HAND] }))
    const page = await open(CREW)
    const row = item(page, DEPS.goal)
    await click(row, 'Remove')
    await row.getByText('What it asked for before goes on.').waitFor()
    await click(row, 'Cancel')
    assert.equal(patches().length, 0)
    await click(row, 'Remove')
    await click(row, 'Remove it')
    await saved(regular(page), 'Removed.')
    assert.deepEqual(crew().spec.schedules, [BY_HAND])
  })

  it('changes nothing that somebody else changed meanwhile, and offers a fresh look', async () => {
    await serve(withCrew())
    const page = await open(CREW)
    const row = regular(page).getByRole('listitem')
    await click(row, 'Change')
    await row.getByLabel('What to ask for').fill('Mine.')
    const other = structuredClone(crew())
    other.spec.schedules[0].goal = 'Somebody else’s.'
    api.modify('crews', other)
    await row.getByText('Somebody changed this while you had it open.').waitFor()
    await click(row, 'Look again')
    assert.equal(await row.getByLabel('What to ask for').inputValue(), 'Somebody else’s.')
    assert.equal(patches().length, 0)
  })

  it('says what Run now starts and what that may cost, before it does', async () => {
    const project = { dailyBudgetUSD: 50 }
    const status = [{ name: DEPS.name, since: ago(DAY), lastFiled: ago(DAY), lastIssue: 12 }]
    await serve(withCrew({ more: { spec: { taskBudgetUSD: 20 } }, status, project }))
    const page = await open(CREW)
    const row = item(page, DEPS.goal)
    await row.getByRole('button', { name: 'Run now', exact: true }).dblclick()
    await row.getByText('This starts one issue now').waitFor()
    const said = await row.innerText()
    for (const words of [
      'an attempt that has cost $20 waits for you',
      'stops for the day at $50',
      'If #12 is still open',
    ])
      assert.ok(said.includes(words), `${words} in ${said}`)
    assert.equal(patches().length, 0)
    await click(row, 'Start one now')
    await row.getByRole('button', { name: 'Asked to run now', exact: true }).waitFor()
    assert.deepEqual(patches()[0].body, {
      metadata: { annotations: { 'factory.thopus.io/run-schedule': DEPS.name } },
    })
  })

  it('sets when an app’s releases go out, and shows it on its crew with the way back', async () => {
    const cadence = { every: 'Day', at: '18:00', timeZone: HERE }
    await serve(withCrew({ cadence, more: { status: { lastCut: ago(8 * DAY) } } }))
    const page = await open(APP)
    const panel = appReleases(page)
    await panel.getByText('Every day at 18:00').waitFor()
    await click(panel, 'Change when')
    await panel.getByText('That is how it is now.').waitFor()
    await panel.getByLabel('How often').selectOption({ label: 'Every week' })
    await panel.getByLabel('Day', { exact: true }).selectOption({ label: 'Thursday' })
    await panel.getByLabel('Time', { exact: true }).fill('09:15')
    await panel.getByText('what is finished now goes out right after you save').waitFor()
    await click(panel, 'Save')
    await saved(panel)
    const weekly = { every: 'Week', at: '09:15', timeZone: HERE, weekday: 'Thursday' }
    assert.deepEqual(api.get('problems', 'webshop').spec.releaseCadence, weekly)
    await panel.getByText('Every Thursday at 09:15').waitFor()

    const on = await open(RELEASES)
    const own = crewReleases(on)
    await own.getByText('It is set for the whole app.').waitFor()
    assert.equal(await own.getByRole('button').count(), 0)
    await own.getByRole('link', { name: 'Change it in the app’s settings' }).click()
    await appReleases(on).getByText('Every Thursday at 09:15').waitFor()
  })

  it('says that an app without a choice releases every day at 18:00 UTC, by this person’s clock', async () => {
    await serve(withCrew({ off: true }))
    const page = await open(APP)
    const panel = appReleases(page)
    await panel.getByText(/^Every day at (19|20):00/).waitFor()
    await panel.getByText('It is set to every day at 18:00 in UTC.').waitFor()
    await panel.getByText(/^Releases are turned off for /).waitFor()
    await click(panel, 'Change when')
    await panel.getByLabel('How often').selectOption({ label: 'Each when it is done' })
    await click(panel, 'Save')
    await saved(panel)
    assert.deepEqual(api.get('problems', 'webshop').spec.releaseCadence, { every: 'Release' })
  })

  it('sets it on a crew that no app made', async () => {
    await serve(withCrew({ made: false }))
    const page = await open(RELEASES)
    const own = crewReleases(page)
    await own.getByText('Each when it is done.').waitFor()
    await click(own, 'Change when')
    await own.getByLabel('How often').selectOption({ label: 'Every day' })
    await click(own, 'Save')
    await saved(own)
    assert.deepEqual(crew().spec.releaseCadence, { every: 'Day', at: '18:00', timeZone: HERE })
  })

  for (const [actions, words] of [
    [false, 'changes are turned off here'],
    ['oidc', 'to ask for something regularly'],
  ])
    it(`says why there is no button ${actions ? 'before a person signs in' : 'with changes off'}`, async () => {
      await serve(withCrew(), actions)
      const page = await open(CREW)
      await regular(page).getByText(words).waitFor()
      for (const name of ['Run now', 'Change', 'Remove', 'Ask for something'])
        assert.equal(await regular(page).getByRole('button', { name, exact: true }).count(), 0, name)
      const app = await open(APP)
      await appReleases(app)
        .getByText(/^Every day at/)
        .waitFor()
      assert.equal(await appReleases(app).getByRole('button', { name: 'Change when' }).count(), 0)
    })

  for (const [width, height] of [
    [1440, 1000],
    [390, 844],
  ])
    for (const theme of ['light', 'dark'])
      it(`fits and passes axe at ${width} px, ${theme}`, async () => {
        const next = (timing, zone) => new Date(nextOf(timing, zone, Date.now())).toISOString()
        const status = [
          {
            name: DEPS.name,
            since: ago(DAY),
            lastFiled: ago(DAY),
            lastIssue: 12,
            next: next({ every: 'week', day: 1, time: '06:00' }, 'America/New_York'),
          },
          { name: BY_HAND.name, since: ago(DAY), next: next({ every: 'month', day: 1, time: '08:00' }, 'Asia/Tokyo') },
        ]
        const far = { ...DEPS, timeZone: 'America/New_York', goal: 'Update the dependencies in one pull request.' }
        const spec = { taskBudgetUSD: 20 }
        await serve(
          withCrew({
            schedules: [far, BY_HAND],
            status,
            cadence: { every: 'Day', at: '18:00', timeZone: 'UTC' },
            more: {
              spec,
              status: { nextCut: { time: next({ every: 'day', time: '18:00' }, 'UTC'), release: 'v0.3.0', merged: 2 } },
            },
          }),
        )
        const options = {
          viewport: { width, height: SHOTS ? 3200 : height },
          colorScheme: theme,
          deviceScaleFactor: SHOTS ? 2 : 1,
        }
        const look = async (page, at, name) => {
          const wide = await page.evaluate(() => globalThis.document.documentElement.scrollWidth)
          assert.ok(wide <= width, `${name} is ${wide} px wide`)
          const out = await at.evaluate((el) => {
            const edge = el.getBoundingClientRect().right + 1
            return [...el.querySelectorAll('p, select, input, textarea, button')]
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
          if (SHOTS) await at.screenshot({ path: path.join(SHOTS, `${name}-${width}-${theme}.png`) })
        }
        const page = await open(CREW, options)
        const panel = regular(page)
        await item(page, far.goal).waitFor()
        await look(page, panel, 'regularly')
        await click(item(page, far.goal), 'Run now')
        await look(page, panel, 'run-now')
        await click(item(page, far.goal), 'Cancel')
        await click(item(page, far.goal), 'Change')
        await look(page, panel, 'change')
        await click(panel, 'Cancel')
        await click(panel, 'Ask for something')
        await click(panel, 'Tidy the docs')
        await look(page, panel, 'ask')
        const app = await open(APP, options)
        await look(app, appReleases(app), 'app-releases')
        await click(appReleases(app), 'Change when')
        await appReleases(app).getByLabel('How often').selectOption({ label: 'Every week' })
        await look(app, appReleases(app), 'app-releases-form')
        const on = await open(RELEASES, options)
        await crewReleases(on).getByText('It is set for the whole app.').waitFor()
        await look(on, crewReleases(on), 'crew-releases')
      })
})
