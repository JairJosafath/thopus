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
  const latest = pagesOf('latest');
  for (const folder of folders()) {
    const own = pagesOf(folder);
    const shared = own.find((p) => latest.includes(p));
    const page = await open(t, `${folder}/${shared}`);
    if (folder === 'latest') {
      assert.equal(await page.locator('.version-notice').count(), 0);
      continue;
    }
    await page.click('.version-notice a');
    await page.waitForURL(`${base}latest/${shared}`);
    // A page that has moved since leaves its old address behind, which only
    // leads on: the notice names the new one (#896).
    const moved = own.find((p) => !latest.includes(p) && has('latest', p));
    if (moved === undefined) continue;
    await page.goto(`${base}${folder}/${moved}`);
    const to = await page.locator('.version-notice a').evaluate((a) => a.href);
    assert.ok(latest.includes(to.slice(`${base}latest/`.length)), `${folder}/${moved} leads to ${to}, which is no page of latest`);
    await page.click('.version-notice a');
    await page.waitForURL(to);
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
    install: 'run-it/install/', quickstart: 'get-started/quickstart/', 'api key': 'get-started/set-up/', problem: 'concepts/model/',
    'github app': 'guides/github/', slack: 'guides/matrix/', codex: 'guides/models/', template: 'guides/template-authoring/',
    backup: 'operate/backup/', upgrade: 'install/upgrade/', monitoring: 'operate/monitoring/', imagepullbackoff: 'advanced/troubleshooting/',
    requirements: 'install/requirements/', glossary: 'concepts/glossary/', faq: 'help/support/', 'helm values': 'reference/values/',
    approve: 'guides/approvals/', budget: 'operate/cost/', stuck: 'help/troubleshooting/', token: 'get-started/set-up/',
    login: 'operate/access/', 'getting started': 'get-started/quickstart/', 'release notes': 'help/release-notes/',
    changelog: 'help/release-notes/', roadmap: 'help/roadmap/', 'image runner': 'operate/gitea/', 'runs-on: image': 'operate/gitea/',
    'port 8080 in use': 'help/troubleshooting/', 'port 8080': 'help/troubleshooting/', 'docker not running': 'help/troubleshooting/',
  })) {
    const [first] = await search(page, query);
    if (!first.startsWith(`${new URL(base).pathname}next/${want}`)) wrong.push(`${query}: ${first}`);
  }
  // A name written as a field, a value or a flag is looked up, and a kind is on the list too.
  for (const [query, want] of Object.entries({
    'spec.budgetUSD': 'reference/resources/', 'spec.parallel': 'reference/resources/crew/', judgeRef: 'reference/resources/scorer/',
    'agents.planner.model': 'reference/values/', 'agentSandboxes.perNode': 'reference/values/', '--max-agent-sandboxes': 'reference/operator/',
  })) {
    const [first] = await search(page, query);
    if (!first.startsWith(`${new URL(base).pathname}next/${want}`)) wrong.push(`${query}: ${first}`);
  }
  // The start of a title comes before a word that only begins one of a page's own.
  const [typed] = await search(page, 'in');
  if (typed.endsWith('/operate/access/')) wrong.push(`in: ${typed}`);
  // Two pages answer this one.
  const limit = [...new Set(await search(page, 'limit'))].slice(0, 3);
  for (const want of ['operate/cost/', 'reference/limits/']) {
    if (!limit.some((p) => p.endsWith(`next/${want}`))) wrong.push(`limit: ${want} isn't among ${limit}`);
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

// #741: the first part of such an address was dropped as if it were a version.
test('a lost address without a version finds its page in the latest version', async (t) => {
  const shared = pagesOf('latest').find((p) => p.split('/').length > 2);
  const page = await open(t, shared, { ...desktop, lost: true });
  await page.click('#moved a');
  await page.waitForURL(`${base}latest/${shared}`);
});

// #741: it led to the start of latest only.
test('a lost address under next offers the start of next too', async (t) => {
  const page = await open(t, 'next/there-is-no-such-page/', { ...desktop, lost: true });
  assert.ok(await page.locator(`.not-found a[href="${new URL(base).pathname}latest/"]`).isVisible());
  await page.click('#next a');
  await page.waitForURL(`${base}next/`);
  const old = await open(t, 'v0.1/there-is-no-such-page/', { ...desktop, lost: true });
  assert.ok(await old.locator('#next').isHidden());
});

// #741: a drawing's box is a link to the heading that has its words.
test('a box of a drawing leads to its heading', async (t) => {
  const address = withPicture(/picture-doors/);
  if (address === undefined) return t.skip('no drawing of next has a box that is a link');
  for (const [device, kind] of [[desktop, 'wide'], [phone, 'phone']]) {
    const page = await open(t, `next/${address}`, device);
    const doors = page.locator('.picture-doors .door:visible');
    const count = await doors.count();
    assert.ok(count > 0 && count === await page.locator(`.picture-doors .door-${kind}`).count());
    const picture = await page.locator('.picture-doors img:visible').boundingBox();
    for (let i = 0; i < count; i++) {
      const door = doors.nth(i), box = await door.boundingBox();
      assert.ok(box.height > 24 && box.x >= picture.x && box.y >= picture.y && box.x + box.width <= picture.x + picture.width && box.y + box.height <= picture.y + picture.height, `${await door.getAttribute('aria-label')} lies on the picture`);
      const heading = await page.evaluate((id) => document.getElementById(id)?.closest('h1, h2, h3, h4')?.textContent.trim(), (await door.getAttribute('href')).slice(1));
      assert.ok(heading?.startsWith(await door.getAttribute('aria-label')), `${heading} is not the box's heading`);
    }
    // Its heading is then clear of the bar, also one of two lines on a phone.
    for (let i = 0; i < count; i++) {
      const to = await doors.nth(i).getAttribute('href');
      await doors.nth(i).click();
      await page.waitForURL((url) => url.hash === to);
      const under = () => page.evaluate((id) => document.querySelector('.hextra-nav-container').getBoundingClientRect().bottom - document.getElementById(id).closest('h1, h2, h3, h4').getBoundingClientRect().top, to.slice(1));
      let hidden = await under();
      for (let tries = 0; hidden > 0 && tries < 20; tries++) await page.waitForTimeout(50), hidden = await under();
      assert.ok(hidden <= 0, `${to} is ${hidden} px under the bar on the ${kind} page`);
    }
  }
});

// withPicture is the first page of next whose picture has what a pattern finds.
const withPicture = (what) => pagesOf('next').find((p) => what.test(fs.readFileSync(path.join(site, 'next', p, 'index.html'), 'utf8')));

// decoded waits in the page until an image is loaded, and fails if its file is
// broken. It decodes only then: a browser that picks another <source> meanwhile
// refuses the decode, though both files are fine.
const decoded = async (img) => {
  while (!img.complete || !img.currentSrc) await new Promise((again) => setTimeout(again, 20));
  await img.decode();
};

test('a picture has its caption, and opens at full size', async (t) => {
  const address = withPicture(/<\/a><figcaption>/);
  if (address === undefined) return t.skip('no page of next has a picture with a caption');
  const page = await open(t, `next/${address}`);
  const picture = page.locator('.picture', { has: page.locator('figcaption') }).filter({ hasNot: page.locator('.door') }).first();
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
    await shown.evaluate(decoded);
    const other = await picture.locator('img:not(:visible)').evaluate((img) => img.src);
    assert.ok(!page.requests.includes(other), `${other} is loaded too`);
  }
});

test('a phone gets the picture that was made for it', async (t) => {
  const address = withPicture(/<source media=/);
  if (address === undefined) return t.skip('no picture of next has one for a phone beside it');
  for (const [device, phones] of [[phone, true], [desktop, false]]) {
    const page = await open(t, `next/${address}`, device);
    const shown = page.locator('.picture:has(source) img:visible').first();
    await shown.scrollIntoViewIfNeeded();
    await shown.evaluate(decoded);
    assert.equal(/-phone(-dark)?\.\w+$/.test(await shown.evaluate((img) => img.currentSrc)), phones);
  }
});

test('a card about a product has its logo, and one about two has both', async (t) => {
  for (const device of [desktop, phone]) {
    for (const [colorScheme, files] of [['light', ['github.svg', 'gitlab.svg']], ['dark', ['github-dark.svg', 'gitlab.svg']]]) {
      const page = await open(t, 'next/connect-and-ship/', { ...device, colorScheme });
      const card = page.locator('.content li', { has: page.locator('a[href$="/guides/github/"]') });
      const logos = card.locator('img:visible');
      assert.equal(await logos.count(), files.length);
      const box = await card.boundingBox();
      let before = box.x + box.width / 2;
      for (const [i, file] of files.entries()) {
        const logo = logos.nth(i);
        assert.equal(path.basename(await logo.evaluate(async (img) => { await img.decode(); return img.currentSrc; })), file);
        const mark = await logo.boundingBox();
        assert.ok(mark.x >= before && mark.x + mark.width < box.x + box.width && mark.y > box.y, 'the logos are side by side in the corner');
        before = mark.x + mark.width;
      }
      // A screen reader gets the name alone.
      assert.match(await card.ariaSnapshot(), /link "GitHub or GitLab"/);
      const requests = page.locator('.content li', { has: page.locator('a[href$="/guides/requests/"]') });
      assert.equal(await requests.locator('img:visible').count(), 3);
      // The card of a choice among many products has none.
      const choice = page.locator('.content li', { has: page.locator('a[href$="/guides/deploys/"]') });
      assert.equal(await choice.count(), 1);
      assert.equal(await choice.locator('img').count(), 0);
    }
  }
});

// #879: the bar has the mark in the colours of the theme, and a link to a file of the logo saves it.
test('the logo is in the bar, and can be downloaded', async (t) => {
  for (const colorScheme of ['light', 'dark']) {
    const page = await open(t, 'next/help/logo/', { ...desktop, colorScheme });
    const [mark, want] = await page.locator('.site-logo path').first().evaluate((path) => {
      const probe = document.createElement('i');
      probe.style.color = getComputedStyle(path).getPropertyValue(document.documentElement.classList.contains('dark') ? '--on-dark' : '--on-light');
      document.body.append(probe);
      return [getComputedStyle(path).fill, getComputedStyle(probe).color];
    });
    assert.equal(mark, want);
    const links = await page.locator('.content table a[download]').evaluateAll((all) => all.map((a) => a.href));
    assert.ok(links.length > 30, `${links.length} downloads`);
    for (const link of links) assert.ok(fs.existsSync(path.join(site, link.slice(base.length))), link);
  }
});

test('no logo stands anywhere else than on a card', async () => {
  let cards = 0;
  for (const file of fs.readdirSync(path.join(site, 'next'), { recursive: true })) {
    if (!/\.(html|md|json|txt)$/.test(file)) continue;
    const text = fs.readFileSync(path.join(site, 'next', file), 'utf8');
    const logos = text.match(/<img[^>]*\/logos\/[^>]*>/g) ?? [];
    for (const logo of logos) assert.match(logo, /card-logo/, file);
    if (file.endsWith('guides/index.html') || !file.endsWith('.html')) assert.equal(logos.length, 0, file);
    cards += logos.length;
  }
  assert.ok(cards > 0, 'there are cards with a logo');
});

test('a drawing shows its own version in each theme and on a phone', async (t) => {
  for (const [device, end] of [[desktop, ''], [phone, '-phone']]) {
    for (const [colorScheme, dark] of [['light', ''], ['dark', '-dark']]) {
      const page = await open(t, 'next/concepts/change/', { ...device, colorScheme });
      const shown = page.locator('.picture img[src*="change-rounds"]:visible');
      assert.equal(await shown.count(), 1);
      await shown.scrollIntoViewIfNeeded();
      const [name, scale] = await shown.evaluate(async (img) => { await img.decode(); return [img.currentSrc, img.clientWidth / img.naturalWidth]; });
      assert.equal(path.basename(name), `change-rounds${end}${dark}.svg`);
      assert.ok(scale > 0.7 && scale < 1.05, `shown at ${scale} of its size`);
    }
  }
});

test('a card of the UI is no larger than in the UI', async (t) => {
  const address = withPicture(/crop-decision-/);
  if (address === undefined) return t.skip('no page of next has a small picture');
  const page = await open(t, `next/${address}`);
  const picture = page.locator('.picture img[src*="crop-decision-"]:visible').first();
  const [width, pixels] = await picture.evaluate((img) => [img.clientWidth, img.getAttribute('width')]);
  assert.ok(width <= pixels / 2, `${width}px for ${pixels} pixels`);
});

test('a phone scrolls a wide picture, and can read it', async (t) => {
  const address = withPicture(/picture-wide/);
  if (address === undefined) return t.skip('no page of next has a wide picture');
  const page = await open(t, `next/${address}`, phone);
  const [box, inside] = await page.locator('.picture-wide:visible').first().evaluate((a) => [a.clientWidth, a.scrollWidth]);
  assert.ok(box < 390 && inside > 700, `${inside}px in a box of ${box}px`);
});

test('output and messages show their whole lines', async (t) => {
  const page = await open(t, 'next/');
  const cut = [];
  for (const address of pagesOf('next')) {
    if (!fs.readFileSync(path.join(site, 'next', address, 'index.html'), 'utf8').includes('code-wraps')) continue;
    await page.goto(`${base}next/${address}`);
    for (const width of [1280, 390]) {
      await page.setViewportSize({ width, height: 900 });
      const extra = await page.locator('.code-wraps pre').evaluateAll((all) => Math.max(...all.map((pre) => pre.scrollWidth - pre.clientWidth)));
      if (extra > 0) cut.push(`${address} at ${width}px: ${extra}px`);
    }
  }
  assert.deepEqual(cut, []);
});

test('what a reference folds opens for a link to it', async (t) => {
  const page = await open(t, 'next/reference/resources/unit/');
  const box = page.locator('details.fold');
  assert.equal(await box.count(), 1);
  assert.equal(await box.getAttribute('open'), null);
  for (const [address, id] of [['reference/resources/unit/', 'status-conditions'], ['reference/values/', 'manager-resources']]) {
    await page.goto(`${base}next/${address}#${id}`);
    const heading = page.locator(`[data-hextra-search-id="${id}"]`);
    await heading.waitFor();
    await page.waitForTimeout(300);
    const [inside, top] = await heading.evaluate((h) => [h.closest('details.fold')?.open, h.getBoundingClientRect().top]);
    assert.ok(inside, `#${id} is in no open box`);
    assert.ok(top >= 0 && top < 900, `#${id} is at ${top}px`);
  }
  // A link of the table above a box, on the page itself.
  await page.goto(`${base}next/reference/values/`);
  const closed = () => page.locator('details.fold:not([open])').count();
  const before = await closed();
  await page.locator('.content > table a[href="#manager-resources"]').click();
  await page.locator('[data-hextra-search-id="manager-resources"]').waitFor();
  assert.equal(await closed(), before - 1);
});

test('a phone shows what a field is beside its name', async (t) => {
  for (const address of ['reference/resources/crew/', 'reference/limits/']) {
    const page = await open(t, `next/${address}`, phone);
    const cut = await page.locator('.table-fields').evaluateAll((all) => all.map((table) => table.scrollWidth - table.clientWidth).filter((extra) => extra > 20));
    assert.deepEqual(cut, [], address);
    const name = page.locator('.table-fields td[data-more]').first();
    assert.notEqual(await name.evaluate((td) => getComputedStyle(td, '::after').content), 'none');
  }
});

test('the end of a page leads back to its top', async (t) => {
  for (const device of [desktop, phone]) {
    const page = await open(t, 'next/reference/resources/crew/', device);
    const link = page.locator('.page-end a[href="#top"]');
    await link.scrollIntoViewIfNeeded();
    assert.ok(await page.evaluate(() => scrollY) > 0);
    await link.click();
    await page.waitForFunction(() => scrollY === 0);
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

test('the menu beside a page shows where the reader is', async (t) => {
  // The guides at the end of the longest menu, at the top of their page.
  for (const address of pagesOf('next').filter((p) => p.startsWith('guides/')).slice(-3)) {
    const page = await open(t, `next/${address}`);
    const [item, menu] = await page.evaluate(() => ['.site-menu [aria-current=page]', '.site-menu'].map((s) => document.querySelector(s).getBoundingClientRect().toJSON()));
    assert.ok(item.top >= menu.top && item.bottom <= 900, `${address}: its entry is at ${item.top} to ${item.bottom}px`);
    assert.ok(menu.bottom <= 900, `${address}: the menu ends at ${menu.bottom}px`);
  }
});

test('the menu covers no page, at any width', async (t) => {
  const page = await open(t, 'next/run-it/');
  for (const width of [390, 767, 768, 769, 1024, 1280]) {
    await page.setViewportSize({ width, height: 900 });
    await page.waitForTimeout(500); // the menu moves out of sight
    const covered = await page.evaluate(() => {
      const box = document.querySelector('h1').getBoundingClientRect();
      const top = document.elementFromPoint(box.x + 5, box.y + box.height / 2);
      return top.closest('main') ? null : top.outerHTML.slice(0, 100);
    });
    assert.equal(covered, null, `${width}px: ${covered}`);
    // Either the menu is beside the page or its button is there.
    const [menu, button] = [page.locator('.site-menu'), page.locator('.hextra-hamburger-menu')];
    assert.notEqual(await menu.isVisible(), await button.isVisible(), `${width}px`);
  }
});

test('"On this page" marks what is read, also on the way up', async (t) => {
  const longest = pagesOf('next').filter((p) => p.startsWith('guides/')).sort((a, b) => fs.statSync(path.join(site, 'next', b, 'index.html')).size - fs.statSync(path.join(site, 'next', a, 'index.html')).size)[0];
  const page = await open(t, `next/${longest}`, { viewport: { width: 1440, height: 900 } });
  const height = await page.evaluate(() => document.documentElement.scrollHeight - innerHeight);
  for (const part of [0.2, 0.5, 0.7, 0.5, 0.3]) {
    await page.mouse.move(700, 500);
    await page.mouse.wheel(0, part * height - await page.evaluate(() => scrollY));
    await page.waitForTimeout(300);
    const [marked, read] = await page.evaluate(() => [
      document.querySelector('.hextra-toc [aria-current]')?.textContent.trim(),
      [...document.querySelectorAll('.hextra-toc a')].filter((a) => document.getElementById(decodeURIComponent(a.hash.slice(1))).parentElement.getBoundingClientRect().top <= innerHeight * 0.3).at(-1)?.textContent.trim(),
    ]);
    assert.equal(marked, read, `at ${part} of ${longest}`);
  }
  // A link's own heading is marked, near the end of the page too.
  const link = page.locator('.hextra-toc a').nth(-2);
  await link.click();
  await page.waitForTimeout(300);
  assert.equal(await link.getAttribute('aria-current'), 'location');
});

test('a touch screen shows the button that copies a command', async (t) => {
  const page = await open(t, 'next/', phone);
  const button = page.locator('.hextra-code-copy-btn-container').first();
  assert.equal(await button.evaluate((e) => getComputedStyle(e).opacity), '1');
});

test('the tabs fit beside the search, and lead to every section', async (t) => {
  let page;
  // next too: a new tab shows there before the release that brings it is the
  // latest. v0.35.0's eighth tab was cut off first when it was tagged.
  // The widths are the first of each range of custom.css, where the room is
  // least (#896), and some between.
  for (const version of ['next', 'latest']) for (const width of [768, 800, 864, 928, 960, 1000, 1056, 1200, 1248, 1344, 1440]) {
    if (width === 768) page = await open(t, `${version}/`);
    await page.setViewportSize({ width, height: 800 });
    const [bar, last] = await page.evaluate(() => [document.querySelector('.site-title'), document.querySelector('.hextra-nav-container nav > :last-child').previousElementSibling].map((e) => e.getBoundingClientRect().toJSON()));
    assert.ok(bar.left >= 0 && last.right <= width, `${version}, ${width}px: the bar runs from ${bar.left} to ${last.right}`);
    const cut = await page.locator('.site-tabs').evaluate((e) => e.scrollWidth - e.clientWidth);
    assert.ok(cut <= 0, `${version}, ${width}px: ${cut}px of the tabs are cut off`);
  }
  // The bar cuts off what is outside a tab, so its focus ring is inside.
  await page.focus('.site-title');
  await page.keyboard.press('Tab');
  const ring = await page.evaluate(() => { const s = getComputedStyle(document.activeElement); return [s.outlineStyle, parseFloat(s.outlineOffset)]; });
  assert.ok(ring[0] === 'solid' && ring[1] < 0, `the ring of a tab: ${ring}`);
  await page.click('.site-tabs a:has-text("Configure")');
  await page.waitForURL(`${base}latest/configure/`);
  assert.equal(await page.locator('.site-tabs [aria-current]').innerText(), 'Configure');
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
  const section = page.locator('aside a:visible', { hasText: 'Configure' }).first();
  await section.waitFor();
  await section.click();
  await page.waitForURL(`${base}next/configure/`);
});

// The site's root is a redirect as those of old addresses are.
test('a redirect takes the heading of a bookmark along', async (t) => {
  const page = await open(t, '');
  for (const hash of ['', '#a-heading']) {
    await page.goto('about:blank');
    await page.goto(base + hash);
    await page.waitForURL((url) => url.href === `${base}latest/${hash}`);
  }
});

// The pages come and go, so this puts the parts on one: the styles are the
// site's, and what the build makes of the Markdown is TestBadgeAndLitLines.
test('a badge and lit lines can be read', async (t) => {
  const address = pagesOf('next').find((p) => /<h2[^]*class="line"[^]*language-yaml|language-yaml[^]*<h2/.test(fs.readFileSync(path.join(site, 'next', p, 'index.html'), 'utf8')));
  for (const [name, device] of Object.entries({ desktop, phone })) {
    for (const colorScheme of ['light', 'dark']) {
      const page = await open(t, `next/${address}`, { ...device, colorScheme });
      const lit = await page.evaluate(() => {
        const main = document.querySelector('main .content');
        main.querySelector('h2').insertAdjacentHTML('beforeend', ' <a class="status-badge" href="#top">tested against a stand-in</a>');
        const lines = [...main.querySelectorAll('.hextra-code-block:not(.code-wraps) .line')];
        for (const line of lines) line.classList.add('hl');
        return lines.length;
      });
      const at = `${name}, ${colorScheme}`;
      assert.ok(lit > 0, `${address} has code`);
      const [pill, heading] = [await page.locator('h2 > .status-badge[href="#top"]').boundingBox(), await page.locator('h2:has(> .status-badge[href="#top"])').boundingBox()];
      assert.ok(pill.y >= heading.y && pill.y + pill.height <= heading.y + heading.height, `${at}: the badge is beside the heading`);
      // From edge to edge of what scrolls, also below a longer line.
      const short = await page.locator('.line.hl').evaluateAll((lines) => lines.filter((line) => line.offsetWidth < line.closest('pre').scrollWidth - 1).length);
      assert.equal(short, 0, `${at}: lit lines stop short`);
      await page.evaluate(axe);
      const { violations } = await page.evaluate(() => axe.run('main', { runOnly: ['color-contrast'] }));
      assert.deepEqual(violations.flatMap((v) => v.nodes.map((n) => n.html)), [], at);
    }
  }
});

test('axe finds nothing serious, in light and dark', async (t) => {
  // Each kind of page once: the first page, a section, the longest guides.
  const size = (p) => fs.statSync(path.join(site, 'next', p, 'index.html')).size;
  const guides = pagesOf('next').sort((a, b) => size(b) - size(a)).slice(0, 5);
  const addresses = ['next/', 'latest/', 'next/run-it/', '404.html', ...guides.map((p) => `next/${p}`)];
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
