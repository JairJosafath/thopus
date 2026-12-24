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
