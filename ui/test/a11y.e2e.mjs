// Accessibility of the UI against a fake Kubernetes API
// serving the demo fixture: axe finds no WCAG 2.1 A or AA violation in any
// area or object page, in the light theme or the dark one, and everything
// the keyboard reaches shows that it has the focus.
//
// Needs a build and Chromium:  npm run test:e2e

import assert from 'node:assert/strict'
import path from 'node:path'
import { after, before, describe, it } from 'node:test'
import { fileURLToPath } from 'node:url'
import { AxeBuilder } from '@axe-core/playwright'
import { launchChromium } from '../scripts/browser.mjs'
import { createServer, resolveUpstream } from '../server.mjs'
import { listen } from './fakeApi.mjs'
import { fixtureApi, loadFixture } from './fixture.mjs'

const dist = path.join(path.dirname(fileURLToPath(import.meta.url)), '..', 'dist')
const NOW = Date.parse('2026-06-01T12:00:00Z')
const WCAG = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa']

/** What a violation's nodes are, in a line each, so a failure says where to look. */
function describeViolations(violations) {
  return violations
    .map(
      (v) =>
        `${v.id} (${v.impact}): ${v.help}\n${v.nodes.map((n) => `  ${n.target.join(' ')}: ${n.any[0]?.message ?? n.failureSummary}`).join('\n')}`,
    )
    .join('\n')
}

describe('accessibility of the UI', () => {
  let api
  let ui
  let browser
  let base
  let pages

  before(async () => {
    const { api: fake, story } = await fixtureApi(NOW)
    api = fake
    const ns = story.namespace
    const obj = (kind, name) => [`${kind} ${name}`, `ns=${ns}&kind=${kind}&name=${name}`, 'region']
    pages = [
      ['Decisions', 'area=decisions', 'heading'],
      ['Apps', 'area=problems', 'heading'],
      // The operator's homes (#571): Health with its charts folded, then Agents & models' tabs and Cost & performance.
      ['Agent slots', 'area=health', 'heading'],
      ['Agents and their models', 'area=agents', 'heading'],
      ['Work in progress', 'area=agents&tab=work', 'heading'],
      ['Where the time goes', 'area=cost', 'heading'],
      ['About this factory', 'area=about', 'heading'],
      obj('Problem', story.problems[0].metadata.name),
      // The Problem page that replaced the Story (#505): its units by repository, and its context as a graph.
      ['Problem webshop', `ns=${ns}&kind=Problem&name=webshop&otab=units`, 'region'],
      ['Problem webshop', `ns=${ns}&kind=Problem&name=webshop&otab=context&node=file:cart`, 'region'],
      obj('Unit', 'storefront'),
      obj('Crew', story.crews[0].metadata.name),
      obj('Task', story.tasks[0].metadata.name),
      obj('Project', ns),
      obj('Standard', 'python-standard'),
      obj('TestEnvironment', 'browser'),
      // A remote one's credential, budget and CI, and Device Farm's test runs (test-environments, steps 7 to 10).
      obj('TestEnvironment', 'gpu'),
      obj('TestEnvironment', 'devices'),
    ]
    ui = createServer({
      distDir: dist,
      upstream: resolveUpstream({ K8S_API: await listen(api.server) }),
      log: () => {},
    })
    base = await listen(ui)
    browser = await launchChromium()
  })

  after(async () => {
    await browser?.close()
    ui?.closeAllConnections()
    api?.server.closeAllConnections()
    await new Promise((r) => ui.close(r))
    await new Promise((r) => api.server.close(r))
  })

  for (const theme of ['light', 'dark']) {
    it(`has no WCAG 2.1 AA violation in the ${theme} theme`, async () => {
      const context = await browser.newContext({
        viewport: { width: 1440, height: 900 },
        reducedMotion: 'reduce',
        colorScheme: theme,
      })
      // Every page at its fullest: Advanced mode's kinds, conditions and kubectl lines (#572);
      // test/words.e2e.mjs checks what it hides.
      await context.addInitScript(() => globalThis.localStorage.setItem('thopus.advanced', 'on'))
      const page = await context.newPage()
      await page.clock.setFixedTime(NOW)
      const found = []
      try {
        for (const [name, query, role] of pages) {
          await page.goto(`${base}/?${query}`)
          await page.getByRole(role, { name, exact: true }).first().waitFor({ timeout: 10000 })
          const { violations } = await new AxeBuilder({ page }).withTags(WCAG).analyze()
          if (violations.length) found.push(`${query}:\n${describeViolations(violations)}`)
        }
      } finally {
        await context.close()
      }
      assert.equal(found.length, 0, `axe found violations in the ${theme} theme:\n${found.join('\n\n')}`)
    })
  }

  it("has no WCAG 2.1 AA violation in each role's sidebar and in Advanced ▸ Kubernetes, in either theme (#567)", async () => {
    const found = []
    for (const theme of ['light', 'dark'])
      for (const [role, query, name] of [
        ['owner', 'area=problems', 'My apps'],
        ['approver', 'area=decisions', 'Decisions'],
        ['operator', 'area=kubernetes', 'Advanced'],
      ]) {
        const context = await browser.newContext({
          viewport: { width: 1440, height: 900 },
          reducedMotion: 'reduce',
          colorScheme: theme,
        })
        await context.addInitScript(
          ([r]) => {
            globalThis.localStorage.setItem('thopus.role', r)
            globalThis.localStorage.setItem('thopus.advanced', 'on')
          },
          [role],
        )
        const page = await context.newPage()
        await page.clock.setFixedTime(NOW)
        try {
          await page.goto(`${base}/?${query}`)
          await page.getByText(name, { exact: true }).first().waitFor({ timeout: 10000 })
          const { violations } = await new AxeBuilder({ page }).withTags(WCAG).analyze()
          if (violations.length) found.push(`${theme} ${role} ${query}:\n${describeViolations(violations)}`)
        } finally {
          await context.close()
        }
      }
    assert.equal(found.length, 0, `axe found violations:\n${found.join('\n\n')}`)
  })

  // #576: the homes that replaced Overview, Loop and Work, with Advanced off as each role first sees them,
  // in both themes, both densities and on a phone.
  it('has no WCAG 2.1 AA violation on each role’s home, in both themes, both densities and on a phone (#576)', async () => {
    const found = []
    for (const theme of ['light', 'dark'])
      for (const density of ['comfortable', 'compact'])
        for (const viewport of [
          { width: 1440, height: 900 },
          { width: 390, height: 844 },
        ])
          for (const [role, area, name] of [
            ['owner', 'problems', 'My apps'],
            ['approver', 'decisions', 'Decisions'],
            ['operator', 'health', 'Health'],
          ]) {
            const context = await browser.newContext({ viewport, reducedMotion: 'reduce', colorScheme: theme })
            await context.addInitScript(
              ([r, d]) => {
                globalThis.localStorage.setItem('thopus.role', r)
                globalThis.localStorage.setItem('thopus.density', d)
              },
              [role, density],
            )
            const page = await context.newPage()
            await page.clock.setFixedTime(NOW)
            try {
              // The retired Overview's address lands on the role's home.
              await page.goto(`${base}/?area=overview`)
              await page.getByRole('heading', { name, exact: true }).first().waitFor({ timeout: 10000 })
              // The page asks who is signed in before it picks the area (#933).
              await page.waitForURL((url) => url.searchParams.get('area') === area, { timeout: 10000 })
              const { violations } = await new AxeBuilder({ page }).withTags(WCAG).analyze()
              if (violations.length)
                found.push(`${theme} ${density} ${viewport.width}px ${role}:\n${describeViolations(violations)}`)
            } finally {
              await context.close()
            }
          }
    assert.equal(found.length, 0, `axe found violations:\n${found.join('\n\n')}`)
  })

  it('has no WCAG 2.1 AA violation in any section of Settings and Account settings, in either theme, on a phone too (#933)', async () => {
    const { SETTINGS_SECTIONS } = await loadFixture()
    const found = []
    for (const theme of ['light', 'dark'])
      for (const width of [1440, 390]) {
        const context = await browser.newContext({
          viewport: { width, height: 900 },
          reducedMotion: 'reduce',
          colorScheme: theme,
        })
        const page = await context.newPage()
        await page.clock.setFixedTime(NOW)
        try {
          for (const [area, tab, title] of [
            ...SETTINGS_SECTIONS.map((s) => ['settings', s.key, 'Settings']),
            ['account', 'profile', 'Account settings'],
          ]) {
            // The demo, where somebody is signed in, so the buttons and forms show.
            await page.goto(`${base}/?demo=1&area=${area}&tab=${tab}`)
            await page.getByRole('heading', { name: title, exact: true, level: 1 }).waitFor({ timeout: 10000 })
            await page.locator('.settings-body [role="status"]').first().waitFor({ state: 'detached', timeout: 10000 })
            if (tab === 'keys') await page.getByRole('button', { name: 'Replace the Claude subscription key' }).click()
            if (area === 'account') await page.getByRole('button', { name: 'Change Appearance' }).click()
            const { violations } = await new AxeBuilder({ page }).withTags(WCAG).analyze()
            if (violations.length) found.push(`${theme} ${width}px ${area} ${tab}:\n${describeViolations(violations)}`)
          }
        } finally {
          await context.close()
        }
      }
    assert.equal(found.length, 0, `axe found violations:\n${found.join('\n\n')}`)
  })

  it("has no WCAG 2.1 AA violation in the idea owner's My apps, Shipped and app page, in either theme (#570, #573)", async () => {
    const found = []
    const app = 'ns=webshop&kind=Problem&full=1&name='
    for (const theme of ['light', 'dark']) {
      const context = await browser.newContext({
        viewport: { width: 1440, height: 900 },
        reducedMotion: 'reduce',
        colorScheme: theme,
      })
      await context.addInitScript(() => globalThis.localStorage.setItem('thopus.role', 'owner'))
      const page = await context.newPage()
      await page.clock.setFixedTime(NOW)
      try {
        for (const [query, name] of [
          ['area=problems', 'My apps'],
          // What is live and what changed (#573).
          ['area=problems&tab=shipped', 'Shipped'],
          [`${app}loyalty-points`, 'App loyalty-points'],
          [`${app}webshop`, 'App Webshop'],
          [`${app}product-feedback`, 'App product-feedback'],
          [`${app}gift-cards&otab=settings`, 'App gift-cards'],
          [`${app}webshop&otab=units`, 'App Webshop'],
          [`${app}webshop&otab=context`, 'App Webshop'],
        ]) {
          await page.goto(`${base}/?${query}`)
          await page.getByRole('region', { name, exact: true }).first().waitFor({ timeout: 10000 })
          const { violations } = await new AxeBuilder({ page }).withTags(WCAG).analyze()
          if (violations.length) found.push(`${theme} ${query}:\n${describeViolations(violations)}`)
        }
      } finally {
        await context.close()
      }
    }
    assert.equal(found.length, 0, `axe found violations:\n${found.join('\n\n')}`)
  })

  it('has no WCAG 2.1 AA violation in the open Search or jump, in either theme (#494)', async () => {
    const found = []
    for (const theme of ['light', 'dark']) {
      const context = await browser.newContext({
        viewport: { width: 1440, height: 900 },
        reducedMotion: 'reduce',
        colorScheme: theme,
      })
      const page = await context.newPage()
      await page.clock.setFixedTime(NOW)
      try {
        await page.goto(`${base}/?area=problems`)
        await page.getByRole('heading', { name: 'Apps', exact: true }).first().waitFor({ timeout: 10000 })
        await page.keyboard.press('Control+k')
        await page.getByRole('dialog', { name: 'Search or jump' }).waitFor({ timeout: 5000 })
        await page.keyboard.type('a')
        const { violations } = await new AxeBuilder({ page }).include('.palette').withTags(WCAG).analyze()
        if (violations.length) found.push(`${theme}:\n${describeViolations(violations)}`)
      } finally {
        await context.close()
      }
    }
    assert.equal(found.length, 0, `axe found violations in Search or jump:\n${found.join('\n\n')}`)
  })

  it('shows where the focus is on everything the keyboard reaches', async () => {
    const context = await browser.newContext({ viewport: { width: 1440, height: 900 }, reducedMotion: 'reduce' })
    await context.addInitScript(() => globalThis.localStorage.setItem('thopus.advanced', 'on'))
    const page = await context.newPage()
    await page.clock.setFixedTime(NOW)
    const unmarked = []
    let reached = 0
    try {
      for (const [name, query, role] of pages) {
        await page.goto(`${base}/?${query}`)
        await page.getByRole(role, { name, exact: true }).first().waitFor({ timeout: 10000 })
        const seen = new Set()
        for (let i = 0; i < 80; i++) {
          await page.keyboard.press('Tab')
          const focus = await page.evaluate(() => {
            const el = globalThis.document.activeElement
            if (!el || el === globalThis.document.body) return undefined
            const css = globalThis.getComputedStyle(el)
            const ring = css.outlineStyle !== 'none' && parseFloat(css.outlineWidth) >= 2
            // A control may draw its ring as a box-shadow.
            const drawn = css.boxShadow !== 'none'
            const id = `${el.tagName.toLowerCase()}${el.className ? `.${String(el.className).split(' ').join('.')}` : ''} "${(el.textContent ?? '').trim().slice(0, 40)}"`
            return { id, marked: ring || drawn }
          })
          if (!focus || seen.has(focus.id)) break
          seen.add(focus.id)
          reached++
          if (!focus.marked) unmarked.push(`${query}: ${focus.id}`)
        }
      }
    } finally {
      await context.close()
    }
    assert.ok(reached > pages.length * 5, `Tab reached only ${reached} elements`)
    assert.deepEqual(unmarked, [], 'focused elements without a visible focus ring')
  })
})
