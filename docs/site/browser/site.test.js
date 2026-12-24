// What only a browser can tell about the site: the version menu, the notice,
// search, copying a page, phones and accessibility. These rest on the theme's
// scripts and class names, so an update of the theme runs this first.
//
//   npm test             builds the site, then tests it
//   SITE=DIR npm test    tests the site in DIR
//
// CHROMIUM names a browser to use in place of the one Playwright installs.
'use strict';

const assert = require('node:assert/strict');
const { execFileSync } = require('node:child_process');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const { after, before, describe, test } = require('node:test');
const { chromium } = require('playwright');

const axe = fs.readFileSync(require.resolve('axe-core/axe.min.js'), 'utf8');
const types = {
  '.css': 'text/css', '.html': 'text/html', '.js': 'text/javascript', '.json': 'application/json', '.md': 'text/markdown',
  '.png': 'image/png', '.svg': 'image/svg+xml', '.txt': 'text/plain', '.webp': 'image/webp', '.woff2': 'font/woff2',
};
const desktop = { viewport: { width: 1280, height: 900 } };
const phone = { viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true };

let site, base, versions, browser, built;

before(async () => {
  site = process.env.SITE;
  if (!site) {
    site = built = fs.mkdtempSync(path.join(os.tmpdir(), 'docs-browser-'));
    execFileSync('go', ['run', '.', 'build', '-out', site, '-base-url', 'https://docs.example.com/thopus/'], { cwd: path.join(__dirname, '..'), stdio: 'inherit' });
  }
  versions = JSON.parse(fs.readFileSync(path.join(site, 'versions.json'), 'utf8'));
  const latest = versions.find((v) => v.latest);
  assert.ok(latest, 'the site has no released version; fetch the tags (git fetch --tags)');
  base = latest.url.replace(/latest\/$/, '');
  browser = await chromium.launch({ executablePath: process.env.CHROMIUM });
});
after(async () => {
  await browser?.close();
  if (built) fs.rmSync(built, { recursive: true });
});

// open gives a page whose requests are answered from the built files, at the
// site's own address. It fails on a script error, a missing file, and any
// request to another host: the site must need none.
async function open(t, address, options = desktop) {
  const context = await browser.newContext(options);
  const page = await context.newPage();
  const faults = [];
  page.requests = [];
  page.on('pageerror', (e) => faults.push(`script: ${e.message}`));
  await context.route('**/*', (route) => {
    const url = route.request().url().split(/[?#]/)[0];
    page.requests.push(url);
    if (!url.startsWith(base)) {
      faults.push(`request to ${url}`);
      return route.abort();
    }
    let file = path.join(site, decodeURIComponent(url.slice(base.length)));
    if (url.endsWith('/')) file = path.join(file, 'index.html');
    if (!fs.existsSync(file)) {
      if (!page.lost) faults.push(`missing: ${url}`);
      return route.fulfill({ status: 404, contentType: 'text/html', body: fs.readFileSync(path.join(site, '404.html')) });
    }
    return route.fulfill({ contentType: types[path.extname(file)], body: fs.readFileSync(file) });
  });
  t.after(async () => {
    await context.close();
    assert.deepEqual(faults, []);
  });
  page.lost = options.lost;
  await page.goto(base + address);
  return page;
}

// pagesOf lists a version's pages by their address in it, from its llms.txt.
function pagesOf(version) {
  const list = fs.readFileSync(path.join(site, version, 'llms.txt'), 'utf8');
  return [...list.matchAll(/\]\((\S+)index\.md\)/g)].map((m) => m[1].slice(`${base}${version}/`.length));
}
const has = (version, page) => fs.existsSync(path.join(site, version, page, 'index.html'));
const folders = () => versions.filter((v) => v.url.startsWith(base)).map((v) => v.url.slice(base.length, -1));
const inMenu = (page) => page.locator('.version-menu ul a');

// The site commits these files so that a build needs no npm. Dependabot
// updates the packages, and this then asks for the files.
test('the vendored files are those of the packages', () => {
  const files = {
    'assets/js/mermaid.min.js': 'mermaid/dist/mermaid.min.js',
    'assets/js/flexsearch.bundle.min.js': 'flexsearch/dist/flexsearch.bundle.min.js',
    'static/fonts/inter-latin-wght-normal.woff2': '@fontsource-variable/inter/files/inter-latin-wght-normal.woff2',
  };
  for (const [file, source] of Object.entries(files)) {
    const same = fs.readFileSync(path.join(__dirname, '..', file)).equals(fs.readFileSync(path.join(__dirname, 'node_modules', source)));
    assert.ok(same, `${file} is not ${source}: copy it from node_modules`);
  }
});

describe('the version menu', () => {
  test('leads to the same page of each version', async (t) => {
    const shared = pagesOf('next').find((p) => has('latest', p));
    const page = await open(t, `next/${shared}`);
    await page.click('.version-menu button');
    assert.equal(await inMenu(page).count(), versions.length);
    assert.equal(await page.locator('.version-menu [aria-current]').innerText(), 'next');
    for (const link of await inMenu(page).all()) assert.ok(await link.isVisible());
    await inMenu(page).filter({ hasText: '(latest)' }).click();
    await page.waitForURL(`${base}latest/${shared}`);
  });

  test("leads to a version's start when it lacks the page", async (t) => {
    const added = pagesOf('next').find((p) => !has('latest', p));
    if (!added) return t.skip('the latest release has every page of next');
    const page = await open(t, `next/${added}`);
    await page.click('.version-menu button');
    await inMenu(page).filter({ hasText: '(latest)' }).click();
    await page.waitForURL(`${base}latest/`);
  });

  test('works from the keyboard', async (t) => {
    const page = await open(t, 'latest/');
    await page.focus('.version-menu button');
    await page.keyboard.press('ArrowDown');
    const focused = () => page.evaluate(() => document.activeElement.textContent.trim());
    assert.equal(await focused(), versions[0].name);
    await page.keyboard.press('ArrowDown');
    assert.equal(await focused(), versions[1].name);
    await page.keyboard.press('Escape');
    assert.ok(!(await inMenu(page).first().isVisible()));
  });
});

test('every version but the latest says so, and leads there', async (t) => {
  for (const folder of folders()) {
    const shared = pagesOf(folder).find((p) => has('latest', p));
    const page = await open(t, `${folder}/${shared}`);
    if (folder === 'latest') {
      assert.equal(await page.locator('.version-notice').count(), 0);
      continue;
    }
    await page.click('.version-notice a');
    await page.waitForURL(`${base}latest/${shared}`);
  }
});

async function search(page, query) {
  await page.keyboard.press('Control+k');
  const input = page.locator('#hextra-search-dialog input');
  await input.fill(query);
  const results = page.locator('#hextra-search-dialog a');
  await results.first().waitFor();
  await page.waitForTimeout(400); // the dialog waits for a pause in the typing
  const found = await results.evaluateAll((all) => all.map((a) => a.pathname));
  await page.keyboard.press('Escape');
  return found;
}

test('search finds pages of its own version, guides first', async (t) => {
  for (const folder of folders()) {
    const page = await open(t, `${folder}/`);
    const own = `${new URL(base).pathname}${folder}/`;
    for (const query of ['framework', 'standard', 'token']) {
      const found = await search(page, query);
      assert.deepEqual(found.filter((p) => !p.startsWith(own)), [], `${folder}: ${query}`);
      // A reference has every word of a subject; the guide is what people look for.
      const last = (part) => found.findLastIndex((p) => p.startsWith(own + part));
      const reference = found.findIndex((p) => p.startsWith(`${own}reference/`));
      assert.ok(last('guides/') >= 0, `${folder}: ${query} finds no guide`);
      assert.ok(reference < 0 || reference > last('guides/'), `${folder}: ${query} finds a reference before a guide: ${found}`);
    }
    assert.ok((await search(page, 'Troubleshooting'))[0].includes('troubleshooting'));
    const indexes = page.requests.filter((r) => r.includes('search-data'));
    assert.equal(indexes.length, 1);
    assert.ok(indexes[0].startsWith(`${base}${folder}/`));
  }
});

// What a reader looks for, on today's guides.
test('search puts the page a reader wants first', async (t) => {
  const page = await open(t, 'next/');
  const wrong = [];
  for (const [query, want] of Object.entries({
    install: 'install/', quickstart: 'get-started/quickstart/', 'api key': 'install/credentials/', problem: 'concepts/model/',
    'github app': 'guides/github/', slack: 'guides/chat-slack/', codex: 'guides/models/', template: 'guides/template-authoring/',
    backup: 'operate/backup/', upgrade: 'install/upgrade/', monitoring: 'operate/monitoring/', imagepullbackoff: 'help/troubleshooting/',
    requirements: 'install/requirements/', glossary: 'concepts/glossary/', faq: 'help/faq/', 'helm values': 'reference/values/',
  })) {
    const [first] = await search(page, query);
    if (!first.startsWith(`${new URL(base).pathname}next/${want}`)) wrong.push(`${query}: ${first}`);
  }
  // A name written as a field, a value or a flag is looked up, and a kind is on the list too.
  for (const [query, want] of Object.entries({
    'spec.budgetUSD': 'reference/resources/', judgeRef: 'reference/resources/scorer/',
    'agents.planner.model': 'reference/values/', 'agentSandboxes.perNode': 'reference/values/', '--max-agent-sandboxes': 'reference/operator/',
  })) {
    const [first] = await search(page, query);
    if (!first.startsWith(`${new URL(base).pathname}next/${want}`)) wrong.push(`${query}: ${first}`);
  }
  for (const kind of ['crew', 'unit', 'problem', 'task']) {
    const found = await search(page, kind);
    if (!found.some((p) => p.endsWith(`next/reference/resources/${kind}/`))) wrong.push(`${kind}: its page isn't found`);
  }
  for (const query of ['crew', 'fence', 'approve merge', 'delete']) {
    const [first] = await search(page, query);
    if (first.includes('/contribute/')) wrong.push(`${query}: ${first}`);
  }
  assert.deepEqual(wrong, []);
});

test('a page can be copied as Markdown', async (t) => {
  const shared = pagesOf('latest')[0];
  const page = await open(t, `latest/${shared}`, { ...desktop, permissions: ['clipboard-read', 'clipboard-write'] });
  await page.click('.hextra-page-context-menu-copy');
  await page.locator('.hextra-page-context-menu-copy.copied').waitFor();
  const copied = await page.evaluate(() => navigator.clipboard.readText());
  assert.equal(copied, fs.readFileSync(path.join(site, 'latest', shared, 'index.md'), 'utf8'));
});

test('a lost address finds its page in the latest version', async (t) => {
  const shared = pagesOf('latest')[0];
  const page = await open(t, `v0.1/${shared}`, { ...desktop, lost: true });
  await page.click('#moved a');
  await page.waitForURL(`${base}latest/${shared}`);
});

test('diagrams are drawn, in light and dark', async (t) => {
  const drawn = pagesOf('next').find((p) => /class="?mermaid/.test(fs.readFileSync(path.join(site, 'next', p, 'index.html'), 'utf8')));
  for (const colorScheme of ['light', 'dark']) {
    const page = await open(t, `next/${drawn}`, { ...desktop, colorScheme });
    await page.locator('.mermaid svg').first().waitFor();
  }
});

// withPicture is the first page of next whose picture has what a pattern finds.
const withPicture = (what) => pagesOf('next').find((p) => what.test(fs.readFileSync(path.join(site, 'next', p, 'index.html'), 'utf8')));

test('a picture has its caption, and opens at full size', async (t) => {
  const address = withPicture(/<figcaption>/);
  if (address === undefined) return t.skip('no page of next has a picture with a caption');
  const page = await open(t, `next/${address}`);
  const picture = page.locator('.picture', { has: page.locator('figcaption') }).first();
  assert.ok(await picture.locator('figcaption').isVisible());
  const src = await picture.locator('img:visible').evaluate((img) => img.src);
  await picture.locator('a:visible').click();
  await page.waitForURL(src);
});

test('the dark theme shows the dark picture, and loads no other', async (t) => {
  const address = withPicture(/class=only-dark/);
  if (address === undefined) return t.skip('no picture of next has one for the dark theme beside it');
  for (const colorScheme of ['light', 'dark']) {
    const page = await open(t, `next/${address}`, { ...desktop, colorScheme });
    const picture = page.locator('.picture', { has: page.locator('.only-dark') }).first();
    await picture.scrollIntoViewIfNeeded();
    const shown = picture.locator('img:visible');
    assert.equal(await shown.count(), 1);
    assert.equal(await shown.getAttribute('class'), `only-${colorScheme}`);
    await shown.evaluate((img) => img.decode());
    const other = await picture.locator('img:not(:visible)').evaluate((img) => img.src);
    assert.ok(!page.requests.includes(other), `${other} is loaded too`);
  }
});

test('no page is wider than a phone', async (t) => {
  const page = await open(t, 'next/', phone);
  const wide = [];
  for (const address of ['', ...pagesOf('next')]) {
    await page.goto(`${base}next/${address}`);
    const extra = await page.evaluate(() => document.documentElement.scrollWidth - innerWidth);
    if (extra > 0) wide.push(`${address}: ${extra}px`);
  }
  assert.deepEqual(wide, []);
});

test('the keyboard reaches only what can be seen in the menu', async (t) => {
  const page = await open(t, `next/${pagesOf('next').at(-1)}`);
  const hidden = await page.evaluate(() => [...document.querySelectorAll('aside a')].map((link) => {
    link.focus();
    if (document.activeElement !== link) return null;
    link.scrollIntoView({ block: 'center' });
    const box = link.getBoundingClientRect();
    const seen = document.elementFromPoint(box.x + box.width / 2, box.y + box.height / 2);
    return link.contains(seen) ? null : link.textContent.trim();
  }).filter(Boolean));
  assert.deepEqual(hidden, []);
});

test('a touch screen shows the button that copies a command', async (t) => {
  const page = await open(t, 'next/', phone);
  const button = page.locator('.hextra-code-copy-btn-container').first();
  assert.equal(await button.evaluate((e) => getComputedStyle(e).opacity), '1');
});

test('the tabs fit beside the search, and lead to every section', async (t) => {
  const page = await open(t, 'latest/');
  for (const width of [768, 800, 1000, 1200, 1440]) {
    await page.setViewportSize({ width, height: 800 });
    const [bar, last] = await page.evaluate(() => [document.querySelector('.site-title'), document.querySelector('.hextra-nav-container nav > :last-child').previousElementSibling].map((e) => e.getBoundingClientRect().toJSON()));
    assert.ok(bar.left >= 0 && last.right <= width, `${width}px: the bar runs from ${bar.left} to ${last.right}`);
    const cut = await page.locator('.site-tabs').evaluate((e) => e.scrollWidth - e.clientWidth);
    assert.ok(cut <= 0, `${width}px: ${cut}px of the tabs are cut off`);
  }
  await page.click('.site-tabs a:has-text("Guides")');
  await page.waitForURL(`${base}latest/guides/`);
  assert.equal(await page.locator('.site-tabs [aria-current]').innerText(), 'Guides');
});

test('a phone has the headings of a page', async (t) => {
  const page = await open(t, 'next/install/helm/', phone);
  await page.click('.page-contents summary');
  const link = page.locator('.page-contents a').last();
  const id = new URL(await link.evaluate((a) => a.href)).hash;
  await link.click();
  await page.waitForURL(`**${id}`);
});

test("a phone's menu leads to every section", async (t) => {
  const page = await open(t, 'next/', phone);
  await page.click('.hextra-hamburger-menu');
  const section = page.locator('aside a:visible', { hasText: 'Guides' }).first();
  await section.waitFor();
  await section.click();
  await page.waitForURL(`${base}next/guides/`);
});

test('axe finds nothing serious, in light and dark', async (t) => {
  // Each kind of page once: the first page, a section, the longest guides.
  const size = (p) => fs.statSync(path.join(site, 'next', p, 'index.html')).size;
  const guides = pagesOf('next').sort((a, b) => size(b) - size(a)).slice(0, 5);
  const addresses = ['next/', 'latest/', 'next/guides/', '404.html', ...guides.map((p) => `next/${p}`)];
  const found = [];
  for (const colorScheme of ['light', 'dark']) {
    for (const [name, device] of Object.entries({ desktop, phone })) {
      const page = await open(t, addresses[0], { ...device, colorScheme, reducedMotion: 'reduce' });
      for (const address of addresses) {
        await page.goto(base + address);
        await page.evaluate(axe);
        const { violations } = await page.evaluate(() => axe.run(document, { resultTypes: ['violations'] }));
        for (const v of violations.filter((v) => ['serious', 'critical'].includes(v.impact))) {
          found.push(`${address} (${name}, ${colorScheme}): ${v.id}: ${v.nodes.map((n) => n.target.join(' ')).join(' | ')}`.slice(0, 400));
        }
      }
    }
  }
  assert.deepEqual(found, []);
});
