// The explorer (#818) in a browser, on the ontology engine itself: an app of
// six boxes and one of three hundred, with a finger, the keyboard, a mouse and
// as a screen reader's list. What only a real phone shows is in
// docs/dev/manual-checks.md.
//
// Needs a build, the engine (npm run engine) and Chromium:  npm run test:e2e

import assert from 'node:assert/strict'
import path from 'node:path'
import { after, before, describe, it } from 'node:test'
import { fileURLToPath } from 'node:url'
import { AxeBuilder } from '@axe-core/playwright'
import { launchChromium } from '../scripts/browser.mjs'
import { createServer, resolveUpstream } from '../server.mjs'
import { COMMIT, explorerApi } from './explorerApi.mjs'
import { listen } from './fakeApi.mjs'

const dist = path.join(path.dirname(fileURLToPath(import.meta.url)), '..', 'dist')
const NOW = Date.parse('2026-06-01T12:00:00Z')
const WCAG = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa']
const SIX = 'gift-cards'
const MANY = 'whole-shop'

const PHONE = { viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true }
const DESK = { viewport: { width: 1440, height: 900 } }

/** The pairs of drawn names that touch on the screen, and those cut off by the drawing. */
const covering = (page) =>
  page.locator('.exp-stage').evaluate((stage) => {
    const s = stage.getBoundingClientRect()
    const all = [...stage.querySelectorAll('.exp-box, .exp-word')].map((el) => ({
      name: el.textContent,
      r: el.getBoundingClientRect(),
    }))
    const out = all.filter(({ r }) => r.left < s.left || r.right > s.right).map(({ name }) => `${name} is cut off`)
    all.forEach((a, i) =>
      all.slice(i + 1).forEach((b) => {
        const over =
          Math.min(a.r.right, b.r.right) - Math.max(a.r.left, b.r.left) > 0.5 &&
          Math.min(a.r.bottom, b.r.bottom) - Math.max(a.r.top, b.r.top) > 0.5
        if (over) out.push(`${a.name} and ${b.name}`)
      }),
    )
    return out
  })

describe('the explorer', () => {
  let api
  let ui
  let readOnly
  let browser
  let base
  let plain
  let ns

  before(async () => {
    const { api: fake, story } = await explorerApi(NOW)
    api = fake
    ns = story.namespace
    const upstream = resolveUpstream({ K8S_API: await listen(api.server) })
    ui = createServer({ distDir: dist, upstream, actions: 'service-account', log: () => {} })
    base = await listen(ui)
    // As it is with actions off, and without the engine's program.
    readOnly = createServer({ distDir: dist, upstream, explorer: '/nowhere/thopus-explorer', log: () => {} })
    plain = await listen(readOnly)
    browser = await launchChromium()
  })

  after(async () => {
    await browser?.close()
    for (const server of [ui, readOnly, api?.server]) {
      server?.closeAllConnections()
      await new Promise((r) => (server ? server.close(r) : r()))
    }
  })

  /** Runs `check` on an app's context, opened as an address opens it. */
  async function open(app, options, check, { node, from = base, demo } = {}) {
    const context = await browser.newContext({ reducedMotion: 'reduce', ...options })
    const page = await context.newPage()
    page.setDefaultTimeout(8000)
    const errors = []
    page.on('pageerror', (e) => errors.push(e.message))
    await page.clock.setFixedTime(NOW)
    const query = new URLSearchParams({ area: 'problems', ns, kind: 'Problem', name: app, otab: 'context', full: '1' })
    if (node) query.set('node', node)
    if (demo) query.set('demo', '1')
    try {
      await page.goto(`${from}/?${query}`)
      await check(page)
      assert.deepEqual(errors, [])
    } finally {
      await context.close()
    }
  }
  const box = (page, name) => page.locator('.exp-box', { hasText: name }).first()
  const heading = (page) => page.locator('.exp-side h2').textContent()

  for (const [size, options] of [
    ['a phone', PHONE],
    ['a desktop', DESK],
  ])
    for (const [app, n] of [
      [SIX, 6],
      [MANY, 300],
    ])
      it(`draws ${n} boxes on ${size}, none over another, and the same in the flat view`, () =>
        open(app, options, async (page) => {
          await box(page, '').waitFor()
          assert.equal(await page.locator('.exp-box').count(), n)
          assert.deepEqual(await covering(page), [])
          // At rest: the search, three buttons, and which scope when there is more than one.
          const controls = await page.locator('.exp-bar :is(button, input, select)').count()
          assert.equal(controls, n === 6 ? 4 : 5)
          const places = () => page.locator('.exp-box').evaluateAll((all) => all.map((b) => b.dataset.box).join(' '))
          const stacked = await places()
          await page.getByRole('button', { name: 'Flat' }).click()
          assert.equal(await places(), stacked, 'the same boxes in the same order of plates, rows and columns')
          assert.deepEqual(await covering(page), [])
        }))

  it('is all there for a finger: a box, a line, what breaks, turning, scrolling and closing', () =>
    open(MANY, PHONE, async (page) => {
      await box(page, 'Catalog is quick').tap()
      assert.equal(await heading(page), 'Catalog is quick')
      assert.ok(await page.locator('.exp-dot').count(), 'the rest folds to dots')
      assert.deepEqual(await covering(page), [])
      // The picked box is on the screen, above the sheet.
      const picked = await page.locator('.exp-box-picked').boundingBox()
      const sheet = await page.locator('.exp-side').boundingBox()
      assert.ok(picked.y > 0 && picked.y + picked.height <= sheet.y, `${picked.y} is above ${sheet.y}`)
      assert.ok(sheet.y + sheet.height <= 845 && sheet.height <= 844 * 0.45, 'the sheet leaves the drawing its room')
      // Everything to tap is big enough: 24 px at least anywhere (WCAG 2.5.8), 44 in the sheet.
      for (const b of await page.locator('.exp-side button').all())
        assert.ok((await b.boundingBox()).height >= 36, await b.textContent())

      await page.getByRole('button', { name: /What breaks/ }).tap()
      assert.ok(await page.locator('.exp-line-breaks').count())
      await page.getByRole('button', { name: 'Close' }).tap()
      assert.equal(await page.locator('.exp-side h2').count(), 0)
      assert.equal(await page.locator('.exp-box').count(), 300)
    }))

  it('picks a line where a finger taps it, and says it as a sentence', () =>
    open(SIX, PHONE, async (page) => {
      await box(page, 'Gift card').waitFor()
      const said = new Set()
      const ids = await page.locator('.exp-line').evaluateAll((all) => all.map((l) => l.dataset.link))
      assert.equal(ids.length, 10)
      for (const id of ids) {
        const line = page.locator(`.exp-line[data-link="${id}"]`)
        // A point of the line that no box is over.
        const at = await line.evaluate((g) => {
          g.ownerSVGElement.scrollIntoView({ block: 'center' })
          const stage = g.closest('.exp-stage')
          const o = stage.getBoundingClientRect()
          for (const p of g.querySelectorAll('path:not(.exp-arrow)'))
            for (const part of [0.5, 0.3, 0.7, 0.1, 0.9]) {
              const q = p.getPointAtLength(p.getTotalLength() * part)
              const el = globalThis.document.elementFromPoint(o.left + q.x, o.top + q.y)
              if (stage.contains(el) && !el.closest('.exp-box')) return { x: o.left + q.x, y: o.top + q.y }
            }
        })
        assert.ok(at, `${id} shows somewhere`)
        // Where lines lie close, another tap picks the next.
        for (let tap = 0; tap < 8; tap++) {
          await page.touchscreen.tap(at.x, at.y)
          if (
            (await page
              .locator('.exp-line-picked')
              .getAttribute('data-link')
              .catch(() => '')) === id
          )
            break
        }
        assert.equal(await page.locator('.exp-line-picked').getAttribute('data-link'), id)
        await page.locator('.exp-means li').first().waitFor()
        said.add(await heading(page))
        await page.getByRole('button', { name: 'Close' }).tap()
      }
      assert.equal(said.size, 10)
      assert.ok(said.has('Pay with a gift card changes Gift card (lowers its balance)'), [...said].join('\n'))
    }))

  it('turns with a drag to the side, and leaves up and down to the page', () =>
    open(SIX, DESK, async (page) => {
      await box(page, 'Gift card').waitFor()
      const plate = () => page.locator('.exp-plate').first().getAttribute('points')
      const before = await plate()
      const stage = await page.locator('.exp-stage').boundingBox()
      await page.mouse.move(stage.x + 30, stage.y + 60)
      await page.mouse.down()
      await page.mouse.move(stage.x - 100, stage.y + 60, { steps: 4 })
      await page.mouse.up()
      assert.notEqual(await plate(), before)
      assert.equal(await page.locator('.exp-side h2').count(), 0, 'a drag picks nothing')
      assert.equal(
        await page.locator('.exp-stage').evaluate((el) => globalThis.getComputedStyle(el).touchAction),
        'pan-y',
      )
      // The same from the keyboard.
      const dragged = await plate()
      await box(page, 'Gift card').focus()
      await page.keyboard.press('Shift+ArrowRight')
      assert.notEqual(await plate(), dragged)
    }))

  it('works with the keyboard alone', () =>
    open(SIX, DESK, async (page) => {
      await box(page, 'Gift card').waitFor()
      const has = () => page.evaluate(() => globalThis.document.activeElement.getAttribute('data-box'))
      await page.getByRole('button', { name: 'Flat' }).focus()
      await page.keyboard.press('Tab')
      assert.equal(await has(), 'give-the-right-gift', 'one Tab goes into the drawing')
      for (const [key, to] of [
        ['ArrowDown', 'customer'],
        ['ArrowDown', 'buy-a-gift-card'],
        ['ArrowRight', 'pay-with-a-gift-card'],
        ['ArrowDown', 'gift-card'],
      ]) {
        await page.keyboard.press(key)
        assert.equal(await has(), to)
      }
      await page.keyboard.press('Enter')
      assert.equal(await heading(page), 'Gift card')
      assert.match(page.url(), /node=file%3Agift-card/)
      assert.equal(await has(), 'gift-card', 'the focus stays on the box')
      await page.keyboard.press('Escape')
      assert.equal(await page.locator('.exp-side h2').count(), 0)
      // From the search the panel takes the focus.
      await page.getByRole('searchbox', { name: 'Find something by name' }).fill('balance')
      await page.getByText('Nothing has that in its name.').waitFor()
      await page.getByRole('searchbox', { name: 'Find something by name' }).fill('right')
      await page.keyboard.press('Enter')
      assert.equal(await page.evaluate(() => globalThis.document.activeElement.textContent), 'Give the right gift')
    }))

  it('has everything as a list, for who doesn’t see the drawing', () =>
    open(SIX, DESK, async (page) => {
      await page.getByText('The same as a list').click()
      const list = page.locator('.exp-list')
      assert.deepEqual(await list.getByRole('heading').allTextContents(), [
        'Why',
        'Who',
        'What happens',
        'What exists',
        'What we build',
        'Rules, facts and questions',
      ])
      const drawn = await page.locator('.exp-box').count()
      const lines = await page.locator('.exp-line').count()
      assert.equal(await list.getByRole('button').count(), drawn + lines + 2)
      await list.getByRole('button', { name: 'Gift card is kept by gift-cards-api' }).click()
      assert.equal(await heading(page), 'Gift card is kept by gift-cards-api')
      const name = await box(page, 'Pay with a gift card').getAttribute('aria-label')
      assert.equal(name, 'Pay with a gift card, What happens, assumed, 1 not said yet')
    }))

  it('tells assumed, checked and missing apart without colour', () =>
    open(SIX, DESK, async (page) => {
      const looks = async (name) => ({
        line: await box(page, name).evaluate((el) => globalThis.getComputedStyle(el).borderTopStyle),
        mark: await box(page, name).locator('.exp-mark').allTextContents(),
      })
      assert.deepEqual(await looks('Buy a gift card'), { line: 'solid', mark: [] })
      assert.deepEqual(await looks('Pay with a gift card'), { line: 'dashed', mark: ['?'] })
      assert.deepEqual(await looks('Give the right gift'), { line: 'solid', mark: ['?'] })
      const card = page.locator('.exp-box[data-box="gift-card"]')
      assert.deepEqual(await card.locator('.exp-mark').allTextContents(), ['✓'])
    }))

  it('tries a change, says what it does, and sends it as a proposal and nothing else', () =>
    open(SIX, DESK, async (page) => {
      await page.getByRole('button', { name: 'Missing 2' }).click()
      await page.getByRole('button', { name: /No way to tell when this goal is reached/ }).click()
      await page.getByText('Propose a change').click()
      await page.getByLabel('What it should say').fill('9 in 10 cards are used')
      await page.getByLabel('Why', { exact: true }).fill('We asked the shop')
      await page.getByRole('button', { name: 'Try it' }).click()
      await page.getByText('No longer missing').waitFor()
      const writes = []
      page.on('request', (r) => r.method() === 'PATCH' && writes.push([new URL(r.url()).pathname, r.postDataJSON()]))
      await page.getByRole('button', { name: 'Send it' }).click()
      await page.getByText(/^Sent\./).waitFor()
      assert.equal(writes.length, 1)
      const [where, [op, ...rest]] = writes[0]
      assert.ok(where.endsWith(`/namespaces/${ns}/problems/${SIX}`), where)
      assert.deepEqual(rest, [])
      assert.equal(op.op, 'add')
      assert.equal(op.path, '/spec/contextChanges/-')
      assert.match(op.value.id, /^[a-z0-9]([-a-z0-9]*[a-z0-9])?$/)
      assert.deepEqual(
        { ...op.value, id: '' },
        {
          id: '',
          read: COMMIT,
          text: '- set: give-the-right-gift\n  key: measure\n  value: 9 in 10 cards are used\n  why: We asked the shop\n',
        },
      )
      // It waits for the operator; the drawing stays as it was read.
      await page.locator('.exp-sent').getByText('waiting', { exact: true }).waitFor()
    }))

  it('says why a change can’t be made, and doesn’t send it', () =>
    open(
      SIX,
      DESK,
      async (page) => {
        await page.getByText('Propose a change').click()
        await page.getByLabel('What should change').selectOption({ label: 'Take it away' })
        await page.getByLabel('Why', { exact: true }).fill('Not needed')
        await page.getByRole('button', { name: 'Try it' }).click()
        await page.getByText('This can’t be made').waitFor()
        assert.equal(await page.getByRole('button', { name: 'Send it' }).isDisabled(), true)
        await page.getByRole('button', { name: /^Drop/ }).click()
        await page.locator('.exp-side').getByText('None yet.', { exact: false }).waitFor()
      },
      { node: 'file:gift-card' },
    ))

  it('shows only a scope when asked', () =>
    open(MANY, DESK, async (page) => {
      await box(page, '').waitFor()
      await page.getByRole('combobox', { name: 'Show' }).selectOption('returns')
      const n = await page.locator('.exp-box').count()
      assert.ok(n >= 50 && n < 90, `${n} boxes`)
      assert.deepEqual(await covering(page), [])
    }))

  it('only tries, and sends nothing, in the demo', () =>
    open(
      SIX,
      DESK,
      async (page) => {
        await page.getByText('Propose to take it away').click()
        await page.getByLabel('Why this link should go').fill('No')
        await page.getByRole('button', { name: 'Try it' }).click()
        await page.getByText('this page only reads', { exact: false }).waitFor()
        assert.equal(await page.getByRole('button', { name: /^Send/ }).count(), 0)
        assert.equal(await page.locator('.exp-line-removed').count(), 1)
      },
      { demo: true, node: 'link:gift-card/kept by/gift-cards-api' },
    ))

  it('keeps the plain graph, and says why, where there is no engine', () =>
    open(
      SIX,
      DESK,
      async (page) => {
        await page.getByText('so this is the plain graph', { exact: false }).waitFor()
        assert.ok(await page.locator('.ctx-node').count())
      },
      { from: plain },
    ))

  for (const colorScheme of ['light', 'dark'])
    it(`has no WCAG 2.2 AA violation in the ${colorScheme} theme, at rest and with something picked`, async () => {
      for (const [app, node, options] of [
        [SIX, undefined, DESK],
        [SIX, 'file:gift-card', PHONE],
        [MANY, 'file:ordering-price', DESK],
      ])
        await open(
          app,
          { ...options, colorScheme },
          async (page) => {
            await box(page, '').waitFor()
            if (node) await page.getByRole('button', { name: /What breaks \d/ }).waitFor()
            const { violations } = await new AxeBuilder({ page }).include('.exp').withTags(WCAG).analyze()
            assert.deepEqual(
              violations.map((v) => `${v.id}: ${v.nodes.map((n) => `${n.target} ${n.any[0]?.message}`).join('\n')}`),
              [],
            )
          },
          { node },
        )
    })
})
