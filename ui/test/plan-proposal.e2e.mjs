// An app that a person's own AI plans (#962), in a browser at a desktop's and a phone's width: the plan that waits is
// approved, or gets changes, at the commit the page shows; a plan that changes while it is read is shown anew before it
// can be approved; its words, a stranger's, stay text; and another agent can plan. Behind an Ingress with OIDC, whose
// fake issuer signs ada in, on a fake API server.
//
// Needs a build and Chromium:  npm run test:e2e
// THOPUS_UI_SHOTS=DIR also saves pictures in DIR.

import assert from 'node:assert/strict'
import path from 'node:path'
import { after, before, describe, it } from 'node:test'
import { fileURLToPath } from 'node:url'
import { AxeBuilder } from '@axe-core/playwright'
import { launchChromium } from '../scripts/browser.mjs'
import { createServer, resolveUpstream } from '../server.mjs'
import { listen } from './fakeApi.mjs'
import { fixtureApi, loadFixture } from './fixture.mjs'
import { fakeIssuer, signIn } from './issuer.mjs'

const dist = path.join(path.dirname(fileURLToPath(import.meta.url)), '..', 'dist')
const NOW = Date.parse('2026-06-01T12:00:00Z')
const APP = 'wish-lists'
const TASK = 'wish-lists-plan-1'
const PERSON = 'oidc:ada@example.com'
const WCAG = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa']
/** What a stranger's AI could write to get out of its box. */
const HOSTILE =
  '<img src=x onerror="document.title=\'taken\'"> [Approve](javascript:document.title=1) https://evil.example/x'

const SIZES = [
  ['1440', { viewport: { width: 1440, height: 1000 } }],
  ['390', { viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true }],
]

for (const [size, device] of SIZES)
  describe(`a plan of one's own AI, ${size} px wide (#962)`, () => {
    let api
    let issuer
    let ui
    let base
    let ns
    let browser
    let cookie
    let demoPlan

    before(async () => {
      browser = await launchChromium()
      demoPlan = (await loadFixture()).demoPlan
    })
    after(() => browser?.close())

    /** Runs `check` on a fresh factory, as ada unless `out`. */
    async function run(check, { change, out, still, settings = true, query = {}, theme = 'light' } = {}) {
      const fixture = await fixtureApi(NOW, (data) => {
        for (const a of data.agents ?? []) if (a.spec.external) a.spec.external.delegateOf = PERSON
        // Its reviewer has no model yet, which is no reason not to plan.
        const app = data.problems?.find((p) => p.metadata.name === APP)
        if (app)
          app.status.proposal.waits =
            'Nothing is built yet: Agent claude-reviewer has no model, as its Secret claude-credentials is empty'
        change?.(data)
      })
      api = fixture.api
      ns = fixture.story.namespace
      if (settings) api.grantSettings(PERSON)
      issuer = await fakeIssuer()
      ui = createServer({
        distDir: dist,
        upstream: resolveUpstream({ K8S_API: await listen(api.server) }),
        log: () => {},
        actions: 'oidc',
        oidc: issuer.oidc,
      })
      base = await listen(ui)
      cookie = out ? undefined : await signIn(base, issuer)
      const context = await browser.newContext({ ...device, reducedMotion: 'reduce', colorScheme: theme })
      const errors = []
      try {
        await context.addInitScript(() => globalThis.localStorage.setItem('thopus.role', 'owner'))
        if (cookie) await context.setExtraHTTPHeaders({ cookie })
        const page = await context.newPage()
        page.setDefaultTimeout(8000)
        await page.clock.setFixedTime(NOW)
        page.on('pageerror', (e) => errors.push(e.message))
        // Nothing that changes reaches the page.
        if (still) await page.route('**/k8s-watch*', () => {})
        await page.goto(
          `${base}/?${new URLSearchParams({ area: 'problems', ns, kind: 'Problem', name: APP, full: '1', ...query })}`,
        )
        await check(page)
        assert.deepEqual(errors, [])
      } finally {
        await context.close()
        for (const server of [ui, issuer.server, api.server]) {
          server.closeAllConnections()
          await new Promise((r) => server.close(r))
        }
      }
    }

    const shot = async (page, name) => {
      if (!process.env.THOPUS_UI_SHOTS) return
      await page.waitForTimeout(300)
      await page.screenshot({ path: path.join(process.env.THOPUS_UI_SHOTS, `${name}-${size}.png`), fullPage: true })
    }
    const wide = (page) =>
      page.evaluate(
        () => globalThis.document.documentElement.scrollWidth - globalThis.document.documentElement.clientWidth,
      )
    const the = (page) => page.getByRole('region', { name: 'The plan', exact: true })
    const button = (page, name) => page.getByRole('button', { name, exact: true })
    const annotations = () => api.get('tasks', TASK).metadata.annotations ?? {}
    const commit = () => api.get('problems', APP).status.proposal.commit

    it('shows all of the plan, and approves the commit on the page as the person signed in', () =>
      run(async (page) => {
        const made = page.getByRole('region', { name: 'What it would make' })
        await made.waitFor()
        const { parts, issues, choices, questions } = api.get('problems', APP).status.proposal
        const told = (await made.textContent()).replace(/\s+/g, ' ')
        for (const s of [
          ...parts.flatMap((p) => [p.name, p.description]),
          ...issues.map((i) => i.title),
          ...choices,
          questions[0].question,
        ])
          assert.ok(told.includes(s), `the page says "${s}"`)
        await the(page).getByText('Your AI made a plan. Nothing is made until you approve it.').waitFor()
        assert.ok((await wide(page)) <= 0, 'nothing goes over the side')
        const { violations } = await new AxeBuilder({ page }).withTags(WCAG).analyze()
        assert.deepEqual(
          violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target).join(', ')}`),
          [],
        )
        await page.getByText('the reviewer runs inside thopus and has no model key').waitFor()
        await shot(page, 'plan-waits')
        const before = api.writes.length
        await button(page, 'Approve plan').click()
        await page.getByText('You approved this plan. thopus makes it in a moment.').waitFor()
        assert.equal(api.writes.length, before + 1)
        assert.equal(annotations()['factory.thopus.io/approve-spec'], commit())
        assert.equal(annotations()['factory.thopus.io/approve-spec-by'], PERSON)
      }))

    it('asks for changes in the person’s words, about the commit on the page', () =>
      run(async (page) => {
        await button(page, 'Ask for changes').click()
        await page.getByLabel('What should change?').fill('Leave the mail out of the first round.')
        await shot(page, 'plan-changes')
        await button(page, 'Send the changes').click()
        await page.getByText('You asked for changes.').waitFor()
        assert.equal(
          annotations()['factory.thopus.io/spec-changes'],
          `${commit()} Leave the mail out of the first round.`,
        )
        assert.equal(annotations()['factory.thopus.io/spec-changes-by'], PERSON)
        assert.equal(annotations()['factory.thopus.io/approve-spec'], undefined)
      }))

    it('shows a plan that changed while the page was open anew, before it can be approved', () =>
      run(async (page) => {
        await button(page, 'Approve plan').waitFor()
        const next = 'a1'.repeat(20)
        const task = structuredClone(api.get('tasks', TASK))
        task.status.commit = next
        task.status.approval.commit = next
        api.modify('tasks', task)
        // The operator writes the Task and the app apart, so for a moment there is no plan to show.
        await page.getByText('Your AI handed in its plan.').waitFor()
        const app = structuredClone(api.get('problems', APP))
        app.status.proposal.commit = next
        app.status.proposal.issues[0].title = 'Keep a wish list for a whole family'
        api.modify('problems', app)
        await page.getByText('The plan changed while this page was open.').waitFor()
        await page.getByText('Keep a wish list for a whole family').first().waitFor()
        assert.equal(await button(page, 'Approve plan').count(), 0)
        await shot(page, 'plan-changed')
        await button(page, 'I read the new plan').click()
        await button(page, 'Approve plan').click()
        await page.getByText('You approved this plan.').waitFor()
        assert.equal(annotations()['factory.thopus.io/approve-spec'], next)
      }))

    it('approves nothing when the plan moved on and the page has not heard of it', () =>
      run(
        async (page) => {
          await button(page, 'Approve plan').waitFor()
          const task = structuredClone(api.get('tasks', TASK))
          task.status.commit = 'b2'.repeat(20)
          api.modify('tasks', task)
          await button(page, 'Approve plan').click()
          await the(page).getByRole('alert').waitFor()
          await shot(page, 'plan-refused')
          assert.equal(annotations()['factory.thopus.io/approve-spec'], undefined)
          assert.equal(await page.getByText('You approved this plan.').count(), 0)
        },
        { still: true },
      ))

    it('draws a stranger’s words as text: no markup, no link, no hidden character', () =>
      run(
        async (page) => {
          const made = page.getByRole('region', { name: 'What it would make' })
          await made.getByText('evil.example').first().waitFor()
          assert.equal(await made.locator('img').count(), 0)
          const links = await page
            .locator('.shell-page a')
            .evaluateAll((all) =>
              all.map((a) => a.getAttribute('href') ?? '').filter((h) => /evil|javascript/i.test(h)),
            )
          assert.deepEqual(links, [])
          assert.doesNotMatch(await page.title(), /taken/)
          assert.doesNotMatch(await made.textContent(), /\u202e/)
          assert.ok((await wide(page)) <= 0, 'nothing goes over the side')
        },
        {
          change: (data) => {
            const app = data.problems?.find((p) => p.metadata.name === APP)
            if (!app) return
            const p = app.status.proposal
            p.summary = `${HOSTILE} \u202eabc ${'w'.repeat(300)}`
            p.parts[0].description = HOSTILE
            p.issues[0].title = HOSTILE
            p.issues[0].criteria = [HOSTILE]
            p.choices = [HOSTILE]
            p.effects = [HOSTILE]
            p.questions[0].question = HOSTILE
            p.questions[0].recommend = HOSTILE
          },
        },
      ))

    it('opens what the app would know in the explorer, which changes nothing', () =>
      run(async (page) => {
        const writes = api.writes.length
        const knows = page.getByRole('region', { name: 'What it would make' })
        await knows.locator('.plan-knows button, .plan-knows summary').first().click()
        await page.locator('.exp-stage, .exp-scene, .explorer').first().waitFor()
        await shot(page, 'plan-explorer')
        assert.equal(api.writes.length, writes)
      }))

    it('lets another agent plan, for who may change the project’s settings', () =>
      run(async (page) => {
        await the(page).getByRole('button', { name: 'Let another agent plan' }).click()
        const pick = page.getByLabel('Who plans it from now on?')
        assert.ok(!(await pick.locator('option').allTextContents()).some((t) => /Your AI/.test(t)))
        await pick.selectOption('claude')
        await shot(page, 'plan-another')
        await button(page, 'Start again with it').click()
        await page.getByText('The round starts again with it.').waitFor()
        assert.deepEqual(api.get('problems', APP).spec.agents, {
          planner: { name: 'claude' },
          implementer: { name: 'claude-implementer' },
          reviewer: { name: 'claude-reviewer' },
        })
      }))

    it('has one entry in Decisions for the plan, which opens the app’s page', () =>
      run(
        async (page) => {
          await page.locator('[role="option"]').first().waitFor()
          await page
            .locator('.chips .chip')
            .filter({ hasText: /^Plans\d+$/ })
            .click()
          assert.equal(await page.locator('[role="option"]').count(), 1)
          await page.locator('[role="option"]').click()
          await shot(page, 'plan-decision')
          await page.getByRole('link', { name: 'Read the plan' }).click()
          await button(page, 'Approve plan').waitFor()
        },
        { query: { area: 'decisions', kind: '', name: '', full: '' } },
      ))

    /** The demo's plan at another stage. */
    const at = (stage, more) => (data) => {
      if (!data.problems) return
      const { agent, problem, task } = demoPlan(NOW, data.namespace, 'http://localhost:3000', stage)
      agent.spec.external.delegateOf = PERSON
      more?.({ agent, problem, task })
      const put = (list, obj) => (list[list.findIndex((o) => o.metadata.name === obj.metadata.name)] = obj)
      put(data.agents, agent)
      put(data.problems, problem)
      put(data.tasks, task)
    }

    for (const [stage, words] of [
      ['late', 'Your AI hasn’t taken this plan yet.'],
      ['silent', 'The plan is offered again.'],
      ['claimed', 'Your AI took it'],
      ['approved', 'ada approved this plan. thopus makes it now.'],
    ])
      it(`says how far it is: ${stage}`, () =>
        run(
          async (page) => {
            await the(page).getByText(words).waitFor()
            assert.equal(await button(page, 'Approve plan').count(), 0)
            if (stage === 'late') {
              await button(page, 'How to start it').click()
              await page.getByText('It asks thopus for the plan and takes it.').waitFor()
            }
            assert.ok((await wide(page)) <= 0, 'nothing goes over the side')
            await shot(page, `plan-${stage}`)
          },
          { change: at(stage) },
        ))

    for (const [name, words, change] of [
      [
        'its AI was stopped',
        'Your AI was stopped, so nobody plans this.',
        ({ agent, problem }) => {
          agent.spec.external.stopped = true
          problem.status.phase = 'NeedsInput'
          const message = 'Agent my-ai is stopped: connect it again, or name another Agent in spec.agents.planner'
          problem.status.conditions = [{ type: 'NeedsInput', status: 'True', reason: 'NeedsInput', message }]
        },
      ],
      [
        'its account is refused',
        'Your AI can’t have this plan.',
        ({ task }) => (task.status.conditions[0].reason = 'AccountInUse'),
      ],
    ])
      it(`says that another agent has to plan: ${name}`, () =>
        run(
          async (page) => {
            await the(page).getByText(words).waitFor()
            await button(page, 'Let another agent plan').waitFor()
            assert.equal(await page.getByText(/setup needs a fix|spec\.agents/).count(), 0)
            assert.ok((await wide(page)) <= 0, 'nothing goes over the side')
            await shot(page, name.includes('stopped') ? 'plan-nobody' : 'plan-account')
          },
          { change: at('offered', change) },
        ))

    it('says who plans a new app, where several agents can, and creates it with the one chosen', () =>
      run(
        async (page) => {
          await page.getByRole('button', { name: 'New idea' }).first().click()
          await page.getByLabel('What is it for, and who uses it?').fill('A shelf for borrowed books.')
          const pick = page.getByLabel('Planned by')
          const names = await pick.locator('option').allTextContents()
          assert.ok(
            names.some((t) => t.startsWith('Your AI')),
            names.join(),
          )
          await pick.selectOption('my-ai')
          await page.getByText('you approve each plan before anything is made').waitFor()
          await shot(page, 'plan-new-idea')
          const name = page.getByLabel('Name', { exact: true })
          if (await name.isVisible().catch(() => false)) await name.fill('book-shelf')
          await button(page, 'Create app').click()
          await page.getByText('Created').first().waitFor()
          const made = api.writes.findLast((w) => w.method === 'POST' && w.path.endsWith('/problems'))
          assert.deepEqual(made.body.spec.agents, { planner: { name: 'my-ai' } })
        },
        { query: { kind: '', name: '', full: '' } },
      ))

    it('says plainly in New idea that nobody can plan', () =>
      run(
        async (page) => {
          await page.getByRole('button', { name: 'New idea' }).first().click()
          await page.getByText('No agent of this project can plan').waitFor()
          await shot(page, 'plan-new-idea-nobody')
        },
        {
          query: { kind: '', name: '', full: '' },
          change: (data) => {
            if (!data.agents) return
            data.agents.splice(0, data.agents.length, ...data.agents.filter((a) => a.spec.external))
            for (const a of data.agents) a.spec.external.roles = ['implementer']
          },
        },
      ))

    it('asks who isn’t signed in to sign in, and offers no approval', () =>
      run(
        async (page) => {
          await the(page).getByRole('link', { name: 'Sign in' }).first().waitFor()
          assert.equal(await button(page, 'Approve plan').count(), 0)
        },
        { out: true },
      ))
  })
