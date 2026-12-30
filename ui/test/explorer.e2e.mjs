// The explorer (#818) in a browser, on the ontology engine itself: an app of
// six boxes and one of three hundred, with a finger, the keyboard, a mouse and
// as a screen reader's list; the scene in space, and the drawing in SVG that a
// browser without WebGL gets. Only a person can try a real phone (#361).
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
  page.locator('.exp-stage, .exp-scene').evaluate((stage) => {
    const s = stage.getBoundingClientRect()
    const all = [...stage.querySelectorAll('.exp-box, .exp-word, .exp-tag')]
      .filter((el) => globalThis.getComputedStyle(el).visibility === 'visible')
      .map((el) => ({ name: el.textContent, r: el.getBoundingClientRect() }))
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
  async function open(app, options, check, { node, from = base, demo, webgl = true } = {}) {
    const context = await browser.newContext({ reducedMotion: 'reduce', ...options })
    const page = await context.newPage()
    page.setDefaultTimeout(8000)
    if (!webgl)
      await page.addInitScript(() => {
        const { getContext } = globalThis.HTMLCanvasElement.prototype
        globalThis.HTMLCanvasElement.prototype.getContext = function (kind, ...more) {
          return kind.startsWith('webgl') ? null : getContext.call(this, kind, ...more)
        }
      })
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
  const box = (page, name) => page.locator('.exp-box, .exp-name:visible', { hasText: name }).first()
  const plainly = (app, options, check, more) => open(app, options, check, { ...more, webgl: false })
  const heading = (page) => page.locator('.exp-side h2').textContent()

  for (const [size, options] of [
    ['a phone', PHONE],
    ['a desktop', DESK],
  ])
    for (const [app, n] of [
      [SIX, 6],
      [MANY, 300],
    ])
      it(`without WebGL draws ${n} boxes on ${size}, none over another, and the same in the flat view`, () =>
        plainly(app, options, async (page) => {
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

  it('without WebGL is all there for a finger: a box, a line, what breaks, turning, scrolling and closing', () =>
    plainly(MANY, PHONE, async (page) => {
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

  it('without WebGL picks a line where a finger taps it, and says it as a sentence', () =>
    plainly(SIX, PHONE, async (page) => {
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

  it('without WebGL turns with a drag to the side, and leaves up and down to the page', () =>
    plainly(SIX, DESK, async (page) => {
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

  /** Where a solid is on the screen, or some points of a cable. */
  const where = (page, what, id) =>
    page.locator('.exp-scene').evaluate(
      (el, [what, id]) => {
        const r = el.getBoundingClientRect()
        const at = el[what]().find((c) => c.id === id)
        return (at?.points ?? [at]).map((p) => p && { x: r.left + p.x, y: r.top + p.y })
      },
      [what, id],
    )
  const solids = (page) => page.locator('.exp-scene').evaluate((el) => el.solids())
  const names = (page) => page.locator('.exp-name:visible')

  for (const [size, options] of [
    ['a phone', PHONE],
    ['a desktop', DESK],
  ])
    for (const [app, n, least] of [
      [SIX, 6, 6],
      ['fact-checker', 30, size === 'a phone' ? 9 : 24],
      [MANY, 300, size === 'a phone' ? 3 : 30],
    ])
      it(`draws ${n} things in space on ${size}, no name over another thing, and the same in the flat view`, () =>
        open(app, options, async (page) => {
          await names(page).first().waitFor()
          assert.equal(await page.locator('.exp-name').count(), n)
          const clear = async (what) => {
            assert.deepEqual(await covering(page), [], what)
            const named = await names(page).count()
            assert.ok(named >= least, `${named} names on ${size}, ${what}`)
            const [frame, all] = [await page.locator('.exp-scene').boundingBox(), await solids(page)]
            assert.equal(all.length, n)
            for (const s of all)
              assert.ok(s.x > 0 && s.x < frame.width && s.y > 0 && s.y < frame.height, `${s.id} is in view, ${what}`)
            const under = await page.locator('.exp-scene').evaluate((el) => {
              const o = el.getBoundingClientRect()
              return [...el.querySelectorAll('.exp-name')]
                .filter((b) => globalThis.getComputedStyle(b).visibility === 'visible')
                .flatMap((b) => {
                  const r = b.getBoundingClientRect()
                  const hit = el
                    .solids()
                    .find(
                      (s) =>
                        s.id !== b.dataset.box &&
                        s.x + o.left > r.left &&
                        s.x + o.left < r.right &&
                        s.y + o.top > r.top &&
                        s.y + o.top < r.bottom,
                    )
                  return hit ? [`${b.textContent} is over ${hit.id}`] : []
                })
            })
            assert.deepEqual(under, [], what)
          }
          await clear('the stack')
          // At rest: the search, three buttons, and which scope where there is room for it.
          const controls = await page.locator('.exp-bar :is(button, input, select)').count()
          assert.equal(controls, n > 6 && size === 'a desktop' ? 5 : 4)
          // The drawing is the largest thing on the tab.
          const frame = await page.locator('.exp-frame').boundingBox()
          assert.ok(frame.height > options.viewport.height * 0.75, `${frame.height} high`)
          await page.getByRole('button', { name: 'Flat' }).click()
          await page.getByRole('button', { name: 'Stack' }).waitFor()
          await clear('the flat view')
        }))

  it('is all there for a finger: a thing, a line, what breaks, turning, scrolling and closing', () =>
    open(MANY, PHONE, async (page) => {
      await names(page).first().waitFor()
      const [{ x, y }] = await where(page, 'solids', 'catalog-api')
      await page.touchscreen.tap(x, y)
      assert.equal(await heading(page), 'catalog-api')
      await page.locator('.exp-name-picked:visible').waitFor()
      assert.deepEqual(await covering(page), [])
      // The picked one is on the screen, above the sheet, which leaves the drawing its room.
      const sheet = await page.locator('.exp-side').boundingBox()
      const picked = await page.locator('.exp-name-picked').boundingBox()
      assert.ok(picked.y > 0 && picked.y + picked.height <= sheet.y, `${picked.y} is above ${sheet.y}`)
      assert.ok(sheet.height <= 844 * 0.45, `the sheet is ${sheet.height} high`)
      for (const b of await page.locator('.exp-side button').all())
        assert.ok((await b.boundingBox()).height >= 36, await b.textContent())
      await page.getByRole('button', { name: /What breaks/ }).tap()
      assert.equal(await page.locator('.exp-rows').count(), 0, 'the list comes when asked')
      await page.getByRole('button', { name: 'More' }).tap()
      assert.ok(await page.locator('.exp-rows').count())
      await page.getByRole('button', { name: 'Close' }).tap()
      assert.equal(await page.locator('.exp-side').count(), 0)
      assert.equal(
        await page.locator('.exp-scene').evaluate((el) => globalThis.getComputedStyle(el).touchAction),
        'pan-y',
        'up and down is the page’s',
      )
    }))

  for (const [how, options] of [
    ['a finger', PHONE],
    ['a mouse in a small window', { viewport: PHONE.viewport }],
  ])
    it(`picks a thing by its name with ${how}: the name stays where it is pressed (#892)`, () =>
      open('fact-checker', options, async (page) => {
        for (const name of ['Show flags', 'Fair and correctable', 'Reuse checked claims']) {
          await box(page, name).waitFor()
          const { x, y, width, height } = await box(page, name).boundingBox()
          const at = [x + width / 2, y + height / 2]
          await (options === PHONE ? page.touchscreen.tap(...at) : page.mouse.click(...at))
          await page.locator('.exp-side h2').waitFor()
          assert.equal(await heading(page), name)
          await page.keyboard.press('Escape')
          await page.locator('.exp-side').waitFor({ state: 'detached' })
          await page.mouse.move(0, 0)
        }
      }))

  it('picks a line in space where a finger taps it, and says it as a sentence', () =>
    open(SIX, PHONE, async (page) => {
      await names(page).first().waitFor()
      const ids = await page.locator('.exp-scene').evaluate((el) => el.cables().map((c) => c.id))
      assert.equal(ids.length, 10)
      const said = new Set()
      for (const id of ids) {
        const node = () => new URL(page.url()).searchParams.get('node')
        for (const { x, y } of await where(page, 'cables', id)) {
          await page.touchscreen.tap(x, y)
          // What a tap picks is in the address a frame later.
          await page.evaluate(
            () => new Promise((ok) => globalThis.requestAnimationFrame(() => globalThis.requestAnimationFrame(ok))),
          )
          if (node() === `link:${id}`) break
          if (node()) await page.getByRole('button', { name: 'Close' }).tap()
        }
        assert.equal(node(), `link:${id}`)
        said.add(await heading(page))
        await page.getByRole('button', { name: 'Close' }).tap()
      }
      assert.equal(said.size, 10)
      assert.ok(said.has('Pay with a gift card changes Gift card (lowers its balance)'), [...said].join('\n'))
    }))

  it('turns with a drag and the keyboard, zooms, fits again, and leaves the wheel to the page', () =>
    open(SIX, DESK, async (page) => {
      await names(page).first().waitFor()
      const at = async () => JSON.stringify(await solids(page))
      const first = await at()
      const stage = await page.locator('.exp-scene').boundingBox()
      const drag = async (dx, dy) => {
        await page.mouse.move(stage.x + 60, stage.y + 60)
        await page.mouse.down()
        await page.mouse.move(stage.x + 60 + dx, stage.y + 60 + dy, { steps: 4 })
        await page.mouse.up()
      }
      await drag(-50, 20)
      const dragged = await at()
      assert.notEqual(dragged, first)
      assert.equal(await page.locator('.exp-side').count(), 0, 'a drag picks nothing')
      await box(page, 'Gift card').focus()
      await page.keyboard.press('Shift+ArrowRight')
      const turned = await at()
      assert.notEqual(turned, dragged)
      await page.getByRole('button', { name: 'Nearer' }).click()
      const near = await at()
      assert.notEqual(near, turned)
      await page.getByRole('button', { name: 'Fit' }).click()
      assert.equal(await at(), first, 'all of it, as at first')
      assert.equal(await page.getByRole('button', { name: 'Fit' }).count(), 0)
      const up = await page.evaluate(() => globalThis.scrollY)
      await page.mouse.move(stage.x + 60, stage.y + 60)
      await page.mouse.wheel(0, -150)
      await page.waitForFunction((was) => globalThis.scrollY < was, up)
      assert.equal(await at(), first)
    }))

  it('opens a layer from above by its name, and goes back', () =>
    open(MANY, DESK, async (page) => {
      await names(page).first().waitFor()
      const layer = page.getByRole('button', { name: 'What exists', exact: true })
      await layer.click()
      assert.equal((await solids(page)).length, 96)
      assert.ok((await names(page).count()) > 25)
      assert.deepEqual(await covering(page), [])
      await page.getByRole('button', { name: 'All layers' }).click()
      assert.equal((await solids(page)).length, 300)
    }))

  it('names what a pick touches among three hundred, and one the search finds', () =>
    open(MANY, DESK, async (page) => {
      await names(page).first().waitFor()
      const search = page.getByRole('searchbox', { name: 'Find something by name' })
      await search.fill('ordering price')
      await page.locator('.exp-found').getByRole('button', { name: 'Ordering price What exists', exact: true }).click()
      await page.locator('.exp-name-picked:visible').waitFor()
      const seen = await names(page).allTextContents()
      for (const name of ['Merge every ordering price', 'Merge every catalog price', 'ordering-web'])
        assert.ok(
          seen.some((s) => s.startsWith(name)),
          `${name} among ${seen}`,
        )
      assert.ok(seen.length < 10, `only those: ${seen}`)
      // The lines say what they mean. The scene hides the words for a moment while it places them again after the
      // pick, so wait for them: a count taken then found none (#919).
      await page.locator('.exp-verb:visible').first().waitFor()
    }))

  it('names all that breaks, and no word or name lies over another or under the panel', () =>
    open(
      'fact-checker',
      DESK,
      async (page) => {
        await page.getByRole('button', { name: /^What breaks \d/ }).click()
        await page.waitForFunction(() =>
          [...globalThis.document.querySelectorAll('.exp-name')].some(
            (b) => b.dataset.box === 'speaker' && b.style.visibility === 'visible',
          ),
        )
        // The steps outward and the camera have come to rest.
        await page.waitForTimeout(3500)
        assert.deepEqual(await covering(page), [])
        assert.ok((await names(page).count()) >= 23, `${await names(page).count()} names`)
        const panel = await page.locator('.exp-side').boundingBox()
        for (const tag of await page.locator('.exp-tag:visible').all()) {
          const r = await tag.boundingBox()
          assert.ok(r.x + r.width <= panel.x, `${await tag.textContent()} is beside the panel`)
        }
      },
      { node: 'file:claim' },
    ))

  it('draws nothing while nothing moves', () =>
    open(SIX, DESK, async (page) => {
      await names(page).first().waitFor()
      const frames = await page.evaluate(async () => {
        await new Promise((r) => globalThis.setTimeout(r, 500))
        let n = 0
        const { requestAnimationFrame: ask } = globalThis
        globalThis.requestAnimationFrame = (f) => (n++, ask(f))
        await new Promise((r) => globalThis.setTimeout(r, 500))
        return n
      })
      assert.equal(frames, 0)
    }))

  it('works with the keyboard alone', () =>
    open(SIX, DESK, async (page) => {
      await box(page, 'Gift card').waitFor()
      const has = () => page.evaluate(() => globalThis.document.activeElement.getAttribute('data-box'))
      await page.getByRole('button', { name: 'Flat' }).focus()
      await page.keyboard.press('Tab')
      // The names of the layers come first; then one Tab goes to the things.
      for (let layer = 0; layer < 5; layer++) await page.keyboard.press('Tab')
      assert.equal(await has(), 'give-the-right-gift')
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
      // The page draws the list once the browser says it opened, which is after the click.
      await list.getByRole('heading').first().waitFor()
      assert.deepEqual(await list.getByRole('heading').allTextContents(), [
        'Why',
        'Who',
        'What happens',
        'What exists',
        'What we build',
        'Seen, and in no plan',
        'Rules, facts and questions',
      ])
      const drawn = await page.locator('.exp-name').count()
      const lines = await page.locator('.exp-scene').evaluate((el) => el.cables().length)
      assert.equal(await list.getByRole('button').count(), drawn + lines + 2)
      await list.getByRole('button', { name: 'Gift card is kept by gift-cards-api' }).click()
      assert.equal(await heading(page), 'Gift card is kept by gift-cards-api')
      const name = await page.locator('[data-box="pay-with-a-gift-card"]').getAttribute('aria-label')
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
      const card = page.locator('.exp-name[data-box="gift-card"]')
      assert.deepEqual(await card.locator('.exp-mark').allTextContents(), ['✓'])
    }))

  it('says of a link where, when and on which commit it was seen, and marks one that fails now at rest (#819)', () =>
    open(SIX, DESK, async (page) => {
      const lies = page.locator('.exp-verb:visible', { hasText: '!' })
      await lies.first().waitFor()
      assert.equal(await lies.count(), 1, 'at rest only what fails now has its word')
      const legend = await page.locator('.exp-legend').textContent()
      for (const says of ['● seen working', '○ planned, and not seen working yet', '! worked before, and fails now'])
        assert.ok(legend.includes(says), `${says}: ${legend}`)
      await page.getByRole('button', { name: /^Missing/ }).click()
      const missing = await page.locator('.exp-side').textContent()
      assert.match(missing, /worked before, and fails now/)
      assert.match(missing, /Seen, and in no plan: Send a card by post/)
      const proofOf = async (link) => {
        await page.goto(page.url().replace(/&node=[^&]*/, '') + `&node=${encodeURIComponent(`link:${link}`)}`)
        const proof = page.locator('.exp-side [data-proof]')
        await proof.waitFor()
        const wide = await page.locator('.exp-side').evaluate((el) => el.scrollWidth - el.clientWidth)
        assert.ok(wide <= 0, `the panel is ${wide} px too narrow for ${link}`)
        return proof.textContent()
      }
      const fails = await proofOf('pay-with-a-gift-card/changes/gift-card')
      assert.match(
        fails,
        /! ?Worked before in the checks of gift-cards-api, .*2026.*commit 9c41d7e.*Fails now.*e07b3a1/,
      )
      assert.match(await proofOf('buy-a-gift-card/performed by/gift-cards-api'), /● ?Seen working in the checks/)
      assert.match(await proofOf('gift-card/kept by/gift-cards-api'), /○ ?Planned, and nobody has seen it work yet/)
    }))

  it('tries a change, says what it does, and sends it as a proposal and nothing else', () =>
    open(SIX, DESK, async (page) => {
      await page.getByRole('button', { name: 'Missing 4' }).click()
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
      await page.waitForFunction(() => globalThis.document.querySelectorAll('.exp-name').length < 300)
      const n = await page.locator('.exp-name').count()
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
        await page.locator('.exp-verb-removed:visible').first().waitFor()
        assert.equal(await page.locator('.exp-verb-removed:visible').count(), 1)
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
      for (const [app, node, options, webgl] of [
        [SIX, undefined, DESK],
        [SIX, 'file:gift-card', PHONE],
        [MANY, 'file:ordering-price', DESK],
        [SIX, 'file:gift-card', DESK, false],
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
          { node, webgl },
        )
    })
})
