#!/usr/bin/env node
// Takes the docs' pictures of the built UI: demo mode at a fixed clock, so the
// same UI gives the same pictures. Take them again when a page they show
// changes, from a build that says the release and not "dev":
//
//   THOPUS_UI_VERSION=0.33.2 npm run build
//   node scripts/docs-shots.mjs ../docs/guides/images
//
//   --only <name>     only the pictures whose name starts with this
//   --scale <n>       device scale factor (default 2)
//   --quality <n>     the WebP quality, 1 to 100 (default 85)
//
// Each picture is written twice: <name>.webp and <name>-dark.webp. One whose
// text is too small to read on a phone has two more, of the same page in a
// phone's window: <name>-phone.webp and <name>-phone-dark.webp, about 780 pixels
// wide at scale 2. They must show what the picture's alt text and caption say.
// A whole window is 1440 wide, unless its line says another width, and keeps the
// "Demo data" mark, which says it is no real run. A crop-* is one card, readable
// in a page's text column; it has no mark, so its caption must say it. A new
// picture is a line in SHOTS.
// The pictures named ontology-* show the example of the docs' pages on the
// ontology, docs/examples/webshop, as its own test reads it. They come from
// a fake API and the ontology engine (npm run engine, which needs Go), so they
// have no "Demo data" mark either: their caption says that the data is made up.
// The pictures with install show a new install, as the quickstart leaves it, from a fake
// API too: before anybody signed in, after it, and with a daily budget. "full" is the demo's own data on such an
// install, signed in, so that its forms are there. Their caption says "Demo data".
// explorer is the README's: the ontology engine's example of a fact checker,
// with one thing picked. It goes to another folder, so it is taken only by name:
//
//   node scripts/docs-shots.mjs ../docs/images --only explorer
//
// Needs Chromium once: npx playwright install chromium-headless-shell.

import { randomBytes } from 'node:crypto'
import { mkdir, readFile, writeFile } from 'node:fs/promises'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { parseArgs } from 'node:util'
import { SECRET } from '../account.mjs'
import { createServer, resolveUpstream } from '../server.mjs'
import { explorerApi } from '../test/explorerApi.mjs'
import { fakeApi, listen } from '../test/fakeApi.mjs'
import { fixtureApi } from '../test/fixture.mjs'
import { launchChromiumOrExit } from './browser.mjs'

const root = path.join(path.dirname(fileURLToPath(import.meta.url)), '..')
const { values, positionals } = parseArgs({
  allowPositionals: true,
  options: {
    only: { type: 'string', default: '' },
    scale: { type: 'string', default: '2' },
    quality: { type: 'string', default: '85' },
  },
})
const scale = Number(values.scale)
const quality = Number(values.quality)
if (positionals.length !== 1 || !(scale > 0) || !(quality >= 1 && quality <= 100)) {
  console.error('Usage: node scripts/docs-shots.mjs <out dir> [--only <name>] [--scale 2] [--quality 85]')
  process.exit(2)
}
const out = path.resolve(positionals[0])
/** The clock of every page and of the fixture. */
const NOW = Date.parse('2026-06-01T12:00:00Z')
/** The page's background left around a cropped card, in CSS pixels. */
const MARGIN = 12
/** The width of a phone's window. */
const PHONE = 390

const page = (kind, name, tab) => `ns=webshop&kind=${kind}&name=${name}&full=1${tab ? `&otab=${tab}` : ''}`
/** The app of docs/examples/webshop, with one of its things or links picked. */
const example = (node) => `${page('Problem', 'webshop', 'context')}${node ? `&node=${encodeURIComponent(node)}` : ''}`
/** Steps before the picture. */
const press = (role, name) => (p) => p.getByRole(role, { name }).first().click()
const pick = (text) => (p) => p.getByText(text).first().click()
async function describeAnApp(p) {
  await press('button', 'New idea')(p)
  await p.getByRole('textbox').first().fill('Neighbours lend each other tools, with a calendar for who has what.')
}

/** Turns the explorer's drawing with a drag, then picks one thing by its name: the camera fits it from that side. */
const turnAndPick = (name, turn) => async (p, phone) => {
  const drawing = await p.locator('.exp-scene').boundingBox()
  const [x, y] = [drawing.x + drawing.width / 2, drawing.y + drawing.height - 30]
  const [dx, dy] = phone ? turn.phone : turn.wide
  await p.mouse.move(x, y)
  await p.mouse.down()
  await p.mouse.move(x + dx, y + dy, { steps: 4 })
  await p.mouse.up()
  await p.locator('.exp-name:visible', { hasText: name }).click()
  await p.locator('.exp-side h2', { hasText: name }).waitFor()
}

/** Tries to take the picked link away, and sends nothing. */
async function tryWithout(p, phone) {
  if (phone) await p.getByRole('button', { name: 'More' }).click()
  await p.getByText('Propose to take it away').click()
  await p.getByLabel('Why this link should go').fill('Nobody asked for a quick reorder.')
  await press('button', 'Try it')(p)
  await p.getByText('Your changes', { exact: true }).waitFor()
}

/** The setup link's code, typed: the server that is asked for it here makes one of its own. */
const typePasswords = async (p) => {
  for (const label of ['Choose a password', 'The same password again'])
    await p.getByLabel(label).fill(randomBytes(9).toString('base64url'))
}

/**
 * role: the UI's role in "What do you come for?"; query: the address, without
 * demo=1; before: a step on the page, told if it is a phone's; advanced: Advanced mode on; card: crop
 * to the card that holds this text; until: only down to above this text of it; width and height: the window's, so that it
 * ends where the page's content does, or between two cards; phone: the height
 * of a phone's window for the phone's picture, or true for the card on it, or
 * the card there, the text it ends above and the window's width and height; none without it;
 * install: on a new install, "new" before the first sign-in, "ours" after it, "spending" with a daily budget, "full" with the demo's data, or "nowhere" with that and no part sent to an environment; its card is the one with that heading;
 * example: on docs/examples/webshop and not on the demo; checker: on the
 * engine's fact checker; drawing: crop to the explorer's drawing, without the
 * panel and the buttons over it.
 */
const SHOTS = [
  {
    name: 'explorer',
    checker: true,
    drawing: true,
    role: 'owner',
    query: page('Problem', 'fact-checker', 'context'),
    before: turnAndPick('Show flags', { wide: [0, -28], phone: [40, -22] }),
    width: 1360,
    height: 760,
    phone: 940,
  },
  { name: 'my-apps', role: 'owner', query: 'area=problems', height: 620, phone: 752 },
  { name: 'new-app', role: 'owner', query: 'area=problems', before: describeAnApp, height: 900, phone: 940 },
  { name: 'app-asks', role: 'owner', query: page('Problem', 'loyalty-points'), height: 700, phone: 740 },
  { name: 'ui-app', role: 'owner', query: page('Problem', 'webshop'), height: 1012, phone: 1212 },
  { name: 'ontology-explorer', example: true, role: 'owner', query: example(), height: 900, phone: 844 },
  {
    name: 'ontology-breaks',
    example: true,
    role: 'owner',
    query: example('file:product'),
    before: press('button', /^What breaks/),
    height: 900,
    phone: 844,
  },
  {
    name: 'ontology-change',
    example: true,
    role: 'owner',
    query: example('link:reorder/serves/reorder-fast'),
    before: tryWithout,
    height: 900,
    phone: 844,
  },
  {
    name: 'ontology-seen',
    example: true,
    role: 'owner',
    query: example('link:reorder/reads/product'),
    height: 900,
    phone: 844,
  },
  {
    name: 'ontology-questions',
    example: true,
    role: 'approver',
    query: 'area=needs&app=webshop',
    before: (p, phone) => (phone ? undefined : pick('How many people use the shop')(p)),
    height: 755,
    phone: 760,
  },
  {
    name: 'ui-decisions',
    role: 'approver',
    query: 'area=needs',
    // A phone shows the list or one of it, never both: its picture is the list.
    before: (p, phone) => (phone ? undefined : pick('Review the spec for')(p)),
    height: 791,
    phone: 966,
  },
  { name: 'health', role: 'operator', query: 'area=health', height: 920, phone: 1036 },
  { name: 'work-board', role: 'operator', query: 'area=agents&tab=work', height: 760, phone: 640 },
  { name: 'ui-cost', role: 'operator', query: 'area=cost', height: 702, phone: 850 },
  {
    name: 'benchmark',
    role: 'operator',
    query: page('Benchmark', 'implementer-models'),
    advanced: true,
    height: 668,
    // The approval rates whole, with their ranges; rounds, time and cost scroll out of a phone's window.
    phone: { card: 'What it found', until: 'What its Scorers found, by variant', width: 402 },
  },
  {
    name: 'crop-decision-spec',
    role: 'approver',
    query: 'area=needs',
    before: pick('Review the spec for'),
    card: 'Decide',
  },
  {
    name: 'crop-decision-production',
    role: 'approver',
    query: 'area=needs',
    before: pick('Approve v0.2.0'),
    card: 'Decide',
  },
  {
    name: 'crop-timeline',
    role: 'operator',
    query: page('Task', 'orders-api-14', 'activity'),
    card: 'Timeline',
    phone: true,
  },
  {
    name: 'crop-review',
    role: 'operator',
    query: page('Task', 'orders-api-14'),
    card: 'In the agents’ words',
    width: 1100,
    phone: true,
  },
  {
    name: 'crop-releases',
    role: 'operator',
    query: 'area=agents&tab=releases',
    card: 'Each release, through each target',
    width: 1200,
    phone: true,
  },
  {
    name: 'crop-ask',
    role: 'owner',
    query: page('Problem', 'webshop'),
    card: 'Ask for a change to Webshop',
    width: 900,
    phone: true,
  },
  {
    name: 'crop-claim',
    install: 'new',
    role: 'owner',
    query: '',
    before: typePasswords,
    card: 'Make this thopus yours',
    width: 900,
    phone: true,
  },
  { name: 'set-up', install: 'ours', role: 'owner', query: 'area=settings&tab=setup', height: 940, phone: 1180 },
  {
    name: 'crop-model-keys',
    install: 'ours',
    role: 'owner',
    query: 'area=settings&tab=keys',
    card: 'Model keys',
    width: 1100,
    phone: true,
  },
  {
    name: 'crop-budgets',
    install: 'spending',
    role: 'owner',
    query: 'area=settings&tab=projects',
    card: 'Projects & budgets',
    width: 1100,
    phone: true,
  },
  {
    name: 'crop-git-host-form',
    install: 'full',
    role: 'operator',
    query: 'area=settings&tab=git',
    before: press('button', 'Connect a Git host'),
    card: 'Connect a Git host',
    until: 'The account’s user name',
    width: 1100,
    phone: true,
  },
  {
    name: 'crop-environments',
    install: 'full',
    role: 'operator',
    query: 'area=settings&tab=environments',
    card: 'Environments',
    width: 1100,
    phone: true,
  },
  {
    name: 'crop-agents',
    install: 'ours',
    role: 'operator',
    query: 'area=settings&tab=agents',
    card: 'Agents',
    width: 1100,
    phone: true,
  },
  {
    name: 'crop-app-settings',
    install: 'full',
    role: 'operator',
    query: page('Problem', 'webshop', 'settings'),
    card: 'Settings',
    width: 1100,
    height: 5000,
    until: 'Releases published to GitHub',
    phone: { card: 'Settings', until: 'Releases published to GitHub', height: 8000 },
  },
  {
    name: 'crop-where-it-goes',
    install: 'nowhere',
    role: 'operator',
    query: page('Problem', 'webshop', 'settings'),
    card: 'Where it goes',
    width: 1100,
    height: 3000,
    phone: { card: 'Where it goes', height: 4000 },
  },
  {
    name: 'crop-what-waits',
    install: 'full',
    role: 'operator',
    query: page('Problem', 'webshop', 'settings'),
    before: press('button', 'Change what waits'),
    card: 'What waits for you',
    width: 1100,
    height: 5000,
    phone: { card: 'What waits for you', height: 8000 },
  },
  {
    name: 'crop-schedules',
    install: 'full',
    role: 'operator',
    query: page('Crew', 'orders-api'),
    card: 'Ask for something regularly',
    width: 1100,
    height: 3000,
    phone: { card: 'Ask for something regularly', height: 6000 },
  },
  { name: 'crop-stuck', role: 'operator', query: 'area=health', card: 'What is stuck', width: 1200, phone: true },
]

/** docs/examples/webshop as the app webshop, beside the rest of the demo's data. */
async function exampleApi() {
  const { units, context, contextSeen, needsYou } = JSON.parse(
    await readFile(path.join(root, '..', 'docs', 'examples', 'webshop', 'status.json'), 'utf8'),
  )
  return fixtureApi(NOW, (data) => {
    if (!data.units) return
    const app = data.problems.find((p) => p.metadata.name === 'webshop')
    Object.assign(app.status, {
      context,
      contextFiles: context.length,
      contextSeen,
      needsYou: needsYou.map((n) => ({ ...n, since: new Date(NOW - 3600_000).toISOString() })),
      needsYouWaiting: needsYou.length,
      contextSeenTotal: contextSeen.length,
      contextCommit: '5f0c2a9be1d74c3a8f6e0b7d9a1c4e2f3b5d6a78',
    })
    for (const { name, uses } of units)
      data.units.find((u) => u.metadata.name === name).spec.uses = uses.map((unit) => ({ unit }))
  })
}

const HOME = 'thopus-system'
const KEYS = 'claude-credentials'
/** The demo's parts before anybody chose where they go, all with their releases on. */
function sendNowhere(data) {
  for (const u of data.units ?? []) {
    delete u.spec.deploy
    if (u.status) delete u.status.deploys
  }
  for (const c of data.crews ?? []) c.spec.tagReleases = true
}

/** A new install, as the quickstart leaves it: the project webshop, its Git host and its agents, and no key. */
async function serveInstall(name) {
  const demo = name === 'full' || name === 'nowhere'
  const api = demo ? (await fixtureApi(NOW, name === 'nowhere' ? sendNowhere : undefined)).api : fakeApi(HOME)
  api.grantSettings('thopus:owner')
  api.addSecret(HOME, SECRET)
  api.addSecret(HOME, KEYS)
  if (!demo) newProject(name, api)
  await serve(name, api, {
    actions: 'account',
    account: { namespace: HOME },
    credentials: { names: [KEYS], namespace: HOME },
  })
  base[name] = base[name].replace('127.0.0.1', 'localhost')
  await fetch(`${base[name]}/ui/session`)
  const code = Buffer.from(api.secrets.get(`${HOME}/${SECRET}`).data['setup-code'], 'base64').toString()
  if (name === 'new') return { hash: `#setup=${code}` }
  const res = await fetch(`${base[name]}/ui/account/claim`, {
    method: 'POST',
    headers: { 'content-type': 'application/json' },
    body: JSON.stringify({ code, password: randomBytes(18).toString('base64url') }),
  })
  return { session: (await res.json()).token, api }
}

/** The project webshop as an install makes it, with a budget and an app when it is "spending". */
function newProject(name, api) {
  api.addSpace('webshop', { open: true })
  const named = (name) => ({ name, namespace: 'webshop', uid: name })
  const budget = name === 'spending'
  api.add('projects', {
    metadata: named('webshop'),
    spec: { displayName: 'Webshop', ...(budget ? { dailyBudgetUSD: 20 } : {}) },
    ...(budget
      ? { status: { dailySpend: { day: '2026-06-01', resetsAt: '2026-06-02T00:00:00Z', costMilliUSD: 7_400 } } }
      : {}),
  })
  if (budget)
    api.add('problems', {
      metadata: named('webshop'),
      spec: { idea: 'A shop for home goods.', displayName: 'Webshop' },
    })
  for (const role of ['planner', 'implementer', 'reviewer'])
    api.add('agents', {
      metadata: named(role),
      spec: {
        harness: 'claude-code',
        model: role === 'implementer' ? 'claude-sonnet-5-5' : 'claude-opus-5-5',
        credentialsSecretRef: { name: KEYS },
      },
    })
  api.add('gitproviders', {
    metadata: named('gitea'),
    spec: {
      provider: 'gitea',
      url: 'http://gitea.gitea.svc:3000',
      owner: 'webshop',
      credentialsSecretRef: { name: 'gitea' },
    },
    status: { operatorLogin: 'thopus', conditions: [{ type: 'AgentAccess', status: 'True', reason: 'Available' }] },
  })
}

/** The box of the smallest card around an element: a border, round corners and some size. */
function cardAround(el) {
  for (let e = el; e && e.tagName !== 'MAIN'; e = e.parentElement) {
    const style = globalThis.getComputedStyle(e)
    const { x, y, width, height } = e.getBoundingClientRect()
    const framed = parseFloat(style.borderTopWidth) > 0 && parseFloat(style.borderTopLeftRadius) > 4
    if (framed && width > 300 && height > 120) return { x, y, width, height }
  }
  return undefined
}

/** A PNG as WebP, written by the browser: no other tool here does. */
async function toWebP(tab, png) {
  const url = await tab.evaluate(
    async ([data, q]) => {
      const { document, Image } = globalThis
      const image = new Image()
      image.src = data
      await image.decode()
      const canvas = document.createElement('canvas')
      canvas.width = image.naturalWidth
      canvas.height = image.naturalHeight
      canvas.getContext('2d').drawImage(image, 0, 0)
      return canvas.toDataURL('image/webp', q)
    },
    [`data:image/png;base64,${png.toString('base64')}`, quality / 100],
  )
  const [head, body] = url.split(',')
  if (head !== 'data:image/webp;base64') throw new Error(`the browser wrote ${head}, not WebP`)
  return Buffer.from(body, 'base64')
}

async function shoot(browser, base, shot, dark, phone) {
  const cut = phone && typeof shot.phone === 'object' ? shot.phone : { card: shot.card, until: shot.until }
  const context = await browser.newContext({
    // A crop names no height: its window is tall, so its card is on it whole.
    viewport: phone
      ? { width: cut.width ?? PHONE, height: cut.card ? (cut.height ?? 1600) : shot.phone }
      : { width: shot.width ?? 1440, height: shot.height ?? 1600 },
    deviceScaleFactor: scale,
    colorScheme: dark ? 'dark' : 'light',
    reducedMotion: 'reduce',
    locale: 'en-US',
    timezoneId: 'UTC',
  })
  const own = shot.example || shot.checker || shot.install
  try {
    await context.addInitScript(
      ([role, advanced, session]) => {
        globalThis.localStorage.setItem('thopus.role', role)
        if (session) globalThis.sessionStorage.setItem('thopus.session', session)
        if (advanced) globalThis.localStorage.setItem('thopus.advanced', 'on')
      },
      [shot.role, shot.advanced, installs[shot.install]?.session],
    )
    const tab = await context.newPage()
    tab.setDefaultTimeout(5000)
    const errors = []
    tab.on('pageerror', (err) => errors.push(err.message))
    await tab.clock.setFixedTime(NOW)
    const from = shot.install ?? (shot.checker ? 'checker' : shot.example ? 'example' : 'demo')
    const hash = installs[shot.install]?.hash ?? ''
    await tab.goto(`${base[from]}/?${own ? '' : 'demo=1&'}${shot.query}${hash}`, { waitUntil: 'load' })
    if (shot.install === 'full' || shot.install === 'nowhere') await tab.locator('main h1').first().waitFor()
    else if (shot.install)
      await tab
        .getByRole('heading', { name: shot.card ?? /steps to your first real app/ })
        .first()
        .waitFor()
    else if (own) await tab.locator('.exp-name:visible, .needs-list, main h1').first().waitFor()
    else await tab.locator('.status', { hasText: 'Demo data' }).waitFor()
    if (await tab.getByText('UI dev', { exact: true }).count())
      throw new Error('the build says "UI dev": build it with THOPUS_UI_VERSION set to the release')
    await shot.before?.(tab, phone)
    // Off what the step pressed, so nothing shows its hover or tooltip.
    await tab.mouse.move(0, 0)
    await tab.evaluate(() => globalThis.document.fonts.ready)
    await tab.waitForTimeout(400)
    let clip
    if (cut.card) {
      const title = shot.install
        ? tab.getByRole('heading', { name: cut.card, exact: true })
        : tab.getByText(cut.card, { exact: true })
      const card = await title.first().evaluate(cardAround)
      if (!card) throw new Error(`no card around "${cut.card}"`)
      clip = {
        x: card.x - MARGIN,
        y: card.y - MARGIN,
        width: card.width + 2 * MARGIN,
        height: card.height + 2 * MARGIN,
      }
      if (cut.until) {
        const end = await tab.getByText(cut.until, { exact: true }).first().boundingBox()
        clip.height = end.y - clip.y
      }
    }
    if (shot.drawing) {
      const [all, panel, buttons] = await Promise.all(
        ['.exp-scene', '.exp-side', '.exp-lens'].map((part) => tab.locator(part).boundingBox()),
      )
      // Inside of the frame's line and its round corners.
      const [x, y, right] = [all.x + 5, all.y + 5, phone ? all.x + all.width - 5 : panel.x - MARGIN]
      clip = { x, y, width: right - x, height: buttons.y - y }
    }
    const png = await tab.screenshot({ clip })
    if (errors.length) throw new Error(`the page threw: ${errors.join('; ')}`)
    return await toWebP(tab, png)
  } finally {
    await context.close()
  }
}

/** The pictures of a shot, each as [phone, dark]. */
const variantsOf = (shot) =>
  [false, ...(shot.phone ? [true] : [])].flatMap((phone) => [false, true].map((d) => [phone, d]))

const shots = SHOTS.filter((s) => (values.only ? s.name.startsWith(values.only) : !s.checker))
if (!shots.length) {
  console.error(`No picture starts with "${values.only}": ${SHOTS.map((s) => s.name).join(', ')}`)
  process.exit(2)
}
const base = {}
const servers = []
async function serve(name, api, options) {
  const upstream = resolveUpstream({ K8S_API: await listen(api.server) })
  const ui = createServer({ distDir: path.join(root, 'dist'), upstream, log: () => {}, ...options })
  base[name] = await listen(ui)
  servers.push(ui, api.server)
}
await serve('demo', fakeApi('webshop'))
if (shots.some((s) => s.example)) await serve('example', (await exampleApi()).api, { actions: 'service-account' })
if (shots.some((s) => s.checker)) await serve('checker', (await explorerApi(NOW)).api, { actions: 'service-account' })
/** The new installs: how each is opened. */
const installs = {}
for (const { install } of shots) if (install) installs[install] ??= await serveInstall(install)
const browser = await launchChromiumOrExit()
let saved = 0
let failed = 0
let bytes = 0
try {
  await mkdir(out, { recursive: true })
  for (const shot of shots) {
    for (const [phone, dark] of variantsOf(shot)) {
      const file = `${shot.name}${phone ? '-phone' : ''}${dark ? '-dark' : ''}.webp`
      try {
        const webp = await shoot(browser, base, shot, dark, phone)
        await writeFile(path.join(out, file), webp)
        bytes += webp.length
        saved++
        console.log(`${file}  ${Math.round(webp.length / 1024)} KB`)
      } catch (err) {
        failed++
        console.error(`${file}: ${err.message.split('\n')[0]}`)
      }
    }
  }
} finally {
  await browser.close()
  for (const server of servers) {
    server.closeAllConnections()
    server.close()
  }
}
console.log(`Saved ${saved} pictures in ${out}, ${(bytes / 2 ** 20).toFixed(1)} MB`)
if (failed) process.exitCode = 1
