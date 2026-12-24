// What the drawing kit refuses, and that the committed pictures are the ones
// their sources give.
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { after, before, test } from 'node:test';
import { stringify } from 'yaml';
import { DRAWINGS, open } from './draw.mjs';

const alt = 'A drawing for the test that nobody will see.';
const links = (list, ...boxes) => ({ draw: [{ row: boxes }], links: list });
const long = 'word '.repeat(20).trim();

let kit, dir;
before(async () => {
  kit = await open();
  dir = fs.mkdtempSync(path.join(os.tmpdir(), 'drawings-'));
});
after(async () => {
  await kit?.close();
  fs.rmSync(dir, { recursive: true, force: true });
});

async function draw(source) {
  const file = path.join(dir, 'test.yaml');
  fs.writeFileSync(file, typeof source === 'string' ? source : stringify({ alt, ...source }));
  return kit.draw(file);
}

const refused = {
  'a text outside its box': [{ draw: [{ row: ['Incomprehensibilities', 'Incomprehensibilities', 'Incomprehensibilities', 'Incomprehensibilities', 'Incomprehensibilities'] }], width: 400 }, /runs out of the box|sticks out|overlap/],
  'letters too small on the page': [{ draw: [{ code: `key: ${'x'.repeat(110)}` }], phone: 'wide', width: 1000 }, /pixels high on the page/],
  'too many words': [{ draw: Array.from({ length: 7 }, (_, i) => ({ box: `Box ${i}`, text: long })) }, /words: a drawing has \d+ at most/],
  'too many words in one box': [{ draw: [{ box: 'Box', text: `${long} ${long}` }] }, /"Box" has 40 words below its title/],
  'no text for a screen reader': [{ alt: '', draw: ['Box'] }, /alt is missing/],
  'an icon that does not exist': [{ draw: [{ box: 'Box', icon: 'unicorn' }] }, /no icon or logo "unicorn"/],
  'a word that is no key': [{ draw: [{ box: 'Box', colour: 'red' }] }, /a box takes no "colour"/],
  'a role that does not exist': [{ draw: [{ box: 'Box', role: 'boss' }] }, /no role "boss"/],
  'a link to nothing': [links(['A -> C'], 'A', 'B'), /names "c", and no shape is called that/],
  'a link to one of two': [links(['A -> B'], 'A', 'A', 'B'), /two shapes are called "a"/],
  'a name written wrongly': [{ draw: [{ box: 'Github' }] }, /write GitHub, not Github/],
  'two graphs in one': [{ draw: [{ graph: [...'ABCDEF'], links: ['A -> D', 'A -> E', 'A -> F', 'B -> D', 'B -> E', 'B -> F', 'C -> D', 'C -> E', 'C -> F'] }] }, /crosses \d others|run on one line|cross \d times/],
  'a map that is a net': [{ draw: [{ map: [...'ABCDEFGH'], links: [...'ABCDEFGH'].flatMap((a, i, all) => all.slice(i + 1).map((b) => `${a} -> ${b}: to`)) }] }, /the map with .* has no room/],
  'a box that leads to no heading': [{ draw: [{ box: 'Box', to: 'install.md' }] }, /to is a heading of the page/],
  'a text cut off at a comma': [`alt: ${alt}\ndraw:\n  - {box: Box, text: One, two.}\n`, /cut off at a comma/],
};
for (const [what, [source, fault]] of Object.entries(refused)) {
  test(`refuses ${what}`, async () => {
    const { faults, files } = await draw(source);
    assert.match(faults.join('\n'), fault);
    assert.equal(files, undefined);
  });
}

test('a product that is named has its logo, in a box, a pill and a link', async () => {
  const { faults, files } = await draw(links(['A -> B: with Slack'], { box: 'A', text: 'On GitLab.' }, { pill: 'Gitea', id: 'b' }));
  assert.deepEqual(faults, []);
  const { art } = JSON.parse(files['test.excalidraw']).thopus;
  assert.deepEqual(art, ['logos/gitea.svg', 'logos/gitlab.svg', 'logos/slack.svg']);
});

test('each source on the authors\' page draws', async () => {
  const page = fs.readFileSync(path.join(DRAWINGS, '../dev/drawings.md'), 'utf8');
  const sources = [...page.matchAll(/^( *)```yaml\n([^]*?)^ *```$/gm)].map((m) => m[2].replace(new RegExp(`^${m[1]}`, 'gm'), '')).filter((s) => /^draw:/m.test(s));
  assert.ok(sources.length > 7, `${sources.length} sources`);
  for (const source of sources) assert.deepEqual((await draw(source)).faults, [], source);
});

test('small letters in code are one fault for each card', async () => {
  const { faults } = await draw({ draw: [{ code: `one: ${'x'.repeat(110)}\ntwo: 2\nthree: 3`, name: 'a.yaml' }] });
  assert.equal(faults.filter((f) => /pixels high/.test(f)).length, 1, faults.join('\n'));
  assert.match(faults.join('\n'), /shorten its longest line, "one: x/);
});

test('a code card keeps its height beside something taller', async () => {
  const card = async (...more) => JSON.parse((await draw({ draw: [{ row: [{ code: 'a: 1' }, ...more] }] })).files['test.excalidraw']).elements.find((e) => e.type === 'rectangle' && e.strokeColor !== 'transparent');
  assert.equal((await card({ layers: ['A', 'B', 'C', 'D'] })).height, (await card()).height);
});

test('a drawing of another one is faint but for what it lights', async () => {
  const { faults, files } = await draw({ of: 'kit-steps', lit: ['Build', 'Check', 'extra'], below: [{ box: 'Extra' }], links: ['Check -> Extra'] });
  assert.deepEqual(faults, []);
  const { elements } = JSON.parse(files['test.excalidraw']);
  const full = (e) => e.opacity === 100;
  assert.deepEqual(elements.filter((e) => e.type === 'text' && full(e) && !/\d/.test(e.text)).map((e) => e.text).sort(), ['Build', 'Check', 'Extra']);
  assert.equal(elements.filter((e) => e.type === 'arrow' && full(e)).length, 2, 'Build to Check, and Check to Extra');
});
for (const [what, source, fault] of [
  ['another one that does not exist', { of: 'nothing' }, /has no such drawing/],
  ['draw beside of', { of: 'kit-steps', draw: ['A'] }, /with "of" takes no "draw"/],
  ['a light on nothing', { of: 'kit-steps', lit: ['Fly'] }, /lit names "fly"/],
]) test(`refuses ${what}`, async () => assert.match((await draw(source)).faults.join('\n'), fault));

test('nothing looks drawn by hand, and the letters are the site\'s', async () => {
  const { files } = await draw({ draw: [{ row: [{ box: 'Title', icon: 'person', role: 'you', text: 'Some words.' }, { code: 'a: 1' }] }], links: [] });
  const { elements } = JSON.parse(files['test.excalidraw']);
  assert.ok(elements.every((e) => e.roughness === 0));
  assert.deepEqual(new Set(elements.filter((e) => e.type === 'text').map((e) => e.fontFamily)), new Set([6, 3])); // Nunito and Cascadia
  const svg = files['test.svg'];
  assert.deepEqual([...svg.matchAll(/@font-face \{ font-family: ([^;]+);/g)].map((m) => m[1]).sort(), ['Cascadia', 'Inter']);
  assert.match(svg, /<text [^>]*font-family="Inter,[^>]*font-weight="600"[^>]*>Title</);
  assert.doesNotMatch(svg, /<text [^>]*font-weight[^>]*>Some words/);
});

test('only what is lit is filled with its colour', async () => {
  const fills = async (more) => {
    const { files } = await draw({ draw: [{ row: [{ box: 'One', role: 'git' }, { box: 'Two', role: 'git' }] }], ...more });
    return JSON.parse(files['test.excalidraw']).elements.filter((e) => e.type === 'rectangle' && e.strokeColor !== 'transparent').map((e) => e.backgroundColor);
  };
  const [plain] = await fills({});
  assert.deepEqual(await fills({}), [plain, plain]);
  const [one, two] = await fills({ lit: 'Two' });
  assert.equal(one, plain);
  assert.notEqual(two, plain);
});

test('a diff colours the lines that change', async () => {
  const { files } = await draw({ draw: [{ code: '  a: 1\n- b: 2\n+ b: 3', diff: true }] });
  const color = Object.fromEntries(JSON.parse(files['test.excalidraw']).elements.filter((e) => e.type === 'text').map((e) => [e.text, e.strokeColor]));
  assert.equal(new Set(['a:', '- b: 2', '+ b: 3'].map((t) => color[t])).size, 3, JSON.stringify(color));
});

test('a map has the same places each time, and none of them overlap', async () => {
  const source = { draw: [{ map: ['cart', 'order', 'stock', 'customer'], links: ['customer -> cart: fills', 'cart -> order: becomes', 'order -- stock: takes from'] }] };
  const [one, two] = [await draw(source), await draw(source)];
  assert.deepEqual(one.faults, []);
  assert.deepEqual(one.files, two.files);
});

test('the words on a link of a map leave its arrowhead free', async () => {
  const { files } = await kit.draw(path.join(DRAWINGS, 'kit-map.yaml'));
  const { elements } = JSON.parse(files['kit-map.excalidraw']);
  const texts = elements.filter((e) => e.type === 'text');
  const arrows = elements.filter((e) => e.type === 'arrow' && e.endArrowhead);
  assert.ok(arrows.length > 5);
  for (const a of arrows) {
    const [dx, dy] = a.points.at(-1), len = Math.hypot(dx, dy);
    for (let d = 0; d <= 30; d += 2) {
      const [x, y] = [a.x + dx * (1 - d / len), a.y + dy * (1 - d / len)];
      const on = texts.find((t) => x > t.x && x < t.x + t.width && y > t.y && y < t.y + t.height);
      assert.equal(on?.text, undefined, `${d} px before the head`);
    }
  }
});

const drawn = async (source) => {
  const { faults, files } = await draw(source);
  assert.deepEqual(faults, []);
  return { files, elements: JSON.parse(files['test.excalidraw']).elements };
};

test('every arrow has a whole head, round a corner and round a shape too (#741)', async () => {
  for (const source of [
    { width: 760, draw: [{ row: ['One', 'Two', 'Three', 'Four'] }, { row: ['Below', { box: 'Beside', grow: 3 }] }], links: ['Four -> Below'] },
    { width: 340, draw: ['One', 'Two', 'Three'], links: ['One -> Two', 'One -> Three'] },
    { draw: [{ row: ['One', 'Two', 'Three'] }], links: ['One -> Three: past'] },
  ]) {
    const { elements } = await drawn(source);
    const arrows = elements.filter((e) => e.type === 'arrow');
    assert.ok(arrows.some((e) => e.points.length > 2), 'one goes round');
    for (const { points } of arrows) {
      const [a, b] = points.slice(-2), last = Math.hypot(a[0] - b[0], a[1] - b[1]);
      assert.ok(last >= 27, `the last piece is ${last} long: ${JSON.stringify(points)}`);
    }
  }
});

test('a link round what is below its start runs in the picture, not on its edge (#741)', async () => {
  const { elements } = await drawn({ width: 340, draw: [{ column: ['One', 'Two', 'Three'] }, 'Four'], links: ['One -> Four: read by'] });
  const box = elements.find((e) => e.type === 'rectangle' && e.strokeColor === 'transparent'), arrow = elements.find((e) => e.type === 'arrow');
  const xs = arrow.points.map((p) => arrow.x + p[0]);
  assert.ok(Math.min(...xs) >= box.x + 14 && Math.max(...xs) <= box.x + box.width - 14, `${xs} in ${box.x} to ${box.x + box.width}`);
});

test('all icons of a row stand above their titles, or none (#741)', async () => {
  const box = (name, text) => ({ box: name, icon: 'cloud', ...(text ? { text } : {}) });
  const { elements } = await drawn({ width: 760, draw: [{ row: [box('Release'), box('Staging', 'By itself.'), box('You', 'Approve.'), box('Production')], gap: 50 }], links: ['Release -> Staging', 'Staging -> You', 'You -> Production'] });
  const titles = elements.filter((e) => e.type === 'text' && /^(Release|Staging|You|Production)$/.test(e.text));
  assert.equal(titles.length, 4);
  assert.equal(new Set(titles.map((t) => Math.round(t.y))).size, 1, JSON.stringify(titles.map((t) => [t.text, t.y])));
});

test('an arrow into a group stays clear of its title (#741)', async () => {
  const { elements } = await drawn({ width: 340, draw: [{ row: ['Reviewer', 'Other'] }, { group: 'Shipping', row: ['Merge', 'Release'] }], links: ['Reviewer -> Merge'] });
  const title = elements.find((e) => e.text === 'Shipping'), arrow = elements.find((e) => e.type === 'arrow');
  assert.ok(arrow.x - (title.x + title.width) >= 13, `${arrow.x} beside ${title.x + title.width}`);
});

test('a box that leads to a heading says where it stands in the picture (#741)', async () => {
  const { files } = await drawn({ draw: [{ box: 'The install', to: '#the-install' }, 'Other'] });
  for (const name of ['test.svg', 'test-dark.svg', 'test-phone.svg']) {
    const [door, ...more] = JSON.parse(files[name].match(/<metadata class="doors">(.*?)<\/metadata>/)[1]);
    assert.deepEqual([door.to, door.title, more.length], ['#the-install', 'The install', 0]);
    for (const k of ['x', 'y', 'w', 'h']) assert.ok(door[k] > 0 && door[k] < 100, `${k} ${door[k]}`);
  }
});

test('a legend names the roles that are drawn', async () => {
  const { files } = await draw({ legend: true, draw: [{ row: [{ box: 'A', role: 'agent' }, { box: 'B', role: 'fence' }, 'C'] }] });
  const texts = JSON.parse(files['test.excalidraw']).elements.filter((e) => e.type === 'text').map((e) => e.text);
  assert.deepEqual(texts, ['A', 'B', 'C', 'Agents', 'The fence']);
});

test('an animation stands still for a reader who asks for less motion', async () => {
  const { files } = await draw({ ...links(['A -> B'], 'A', 'B'), play: true });
  assert.match(files['test.svg'], /@media\s*\(prefers-reduced-motion:\s*reduce\)/);
});

// Browsers differ in the last digits of a coordinate, and so in the file's hash
// of itself, which "go run . check" compares. All else must be the same: the
// text, the letters' shapes, and each number within a twentieth of a pixel.
function difference(old, now) {
  const parts = (s) => s.replace(/"self":"[0-9a-f]*"/, '').split(/(-?\d+(?:\.\d+)?(?:e-?\d+)?)/);
  const [a, b] = [parts(old), parts(now)];
  for (let i = 0; i < Math.max(a.length, b.length); i++) {
    if (a[i] === b[i] || (i % 2 && Math.abs(a[i] - b[i]) < 0.05)) continue;
    const near = (p) => p.slice(Math.max(0, i - 4), i + 5).join('').slice(0, 160);
    return `was ${near(a)}\nnow ${near(b)}`;
  }
  return '';
}

test('a redrawn picture may differ in the last digits alone', () => {
  assert.equal(difference('<path d="M1.00000001 -2"/>"self":"0a"', '<path d="M1 -2.0000001"/>"self":"0b"'), '');
  assert.match(difference('<path d="M1 2"/>', '<path d="M1.1 2"/>'), /was .*M1 2.*\nnow .*M1\.1 2/);
  assert.notEqual(difference('<text>Merge</text>', '<text>Review</text>'), '');
  assert.notEqual(difference('<g/>', '<g/><g/>'), '');
});

test('a text is as wide after another drawing as before it (#729)', async () => {
  const text = ['$0, no key', '$1, no key', '20, 30 or 0'], fresh = await open();
  const width = async (box, words) => {
    const file = path.join(dir, 'width.yaml');
    fs.writeFileSync(file, stringify({ alt, width: 400, draw: [{ box, text: words }] }));
    const { faults, files } = await fresh.draw(file);
    assert.deepEqual(faults, []);
    return JSON.parse(files['width.excalidraw']).elements.filter((e) => e.type === 'text').map((e) => [e.text, e.width]);
  };
  try {
    // Every letter of the texts in a title, first or after them.
    const all = [...new Set(text.join(''))].join('');
    const titles = await width(all, 'Words.');
    const after = await width('Title', text);
    const other = await open();
    try {
      const file = path.join(dir, 'width.yaml');
      const first = JSON.parse((await other.draw(file)).files['width.excalidraw']).elements.filter((e) => e.type === 'text').map((e) => [e.text, e.width]);
      assert.deepEqual(after, first);
    } finally { await other.close(); }
    for (let i = 0; i < 3; i++) assert.deepEqual([await width('Title', text), await width(all, 'Words.')], [after, titles]);
  } finally { await fresh.close(); }
});

test('a machine that fits letters to pixels draws the same', async () => {
  const hint = (to) => `<match target="${to}"><edit name="hinting" mode="assign"><bool>true</bool></edit><edit name="hintstyle" mode="assign"><const>hintfull</const></edit></match>`;
  const conf = path.join(dir, 'fonts.conf');
  fs.writeFileSync(conf, `<?xml version="1.0"?><fontconfig><include ignore_missing="yes">/etc/fonts/fonts.conf</include>${hint('pattern')}${hint('font')}</fontconfig>`);
  const hinted = await open({ FONTCONFIG_FILE: conf });
  try {
    for (const name of ['kit-boxes', 'change-rounds', 'the-loop']) {
      const file = path.join(DRAWINGS, `${name}.yaml`);
      assert.deepEqual((await hinted.draw(file)).files, (await kit.draw(file)).files, name);
    }
  } finally { await hinted.close(); }
});

for (const name of fs.readdirSync(DRAWINGS).filter((f) => f.endsWith('.yaml'))) {
  test(`docs/drawings/${name} gives its pictures`, async () => {
    const { faults, files } = await kit.draw(path.join(DRAWINGS, name));
    assert.deepEqual(faults, []);
    for (const [file, text] of Object.entries(files)) {
      const where = difference(fs.readFileSync(path.join(DRAWINGS, file), 'utf8'), text);
      assert.equal(where, '', `${file} is not what its source gives: run "go run . draw" in docs/site`);
    }
  });
}
