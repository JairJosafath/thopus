// The faults that the layout avoids by itself, given to the check by hand.
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { check } from './check.js';

const art = { wrong: () => [], named: (s) => (s.includes('GitHub') ? [{ key: 'logo github', id: 'github', name: 'GitHub' }] : []) };
let index = 0;
const box = (title, x, y, w = 100, h = 60, letters = []) => ({ kind: 'box', index: index++, title, x, y, w, h, letters, icons: [], logos: [], children: [], parent: null });
const run = (all, links = [], view = 'wide') => check({ all, links, width: 600 }, view, art).join('\n');
const link = (fromNode, toNode, points, more) => ({ fromNode, toNode, points, icons: [], ...more });

test('good shapes have no fault', () => {
  const [a, b] = [box('A', 0, 0), box('B', 200, 0)];
  assert.equal(run([a, b], [link(a, b, [[105, 30], [195, 30]])]), '');
});
test('two boxes that overlap', () => assert.match(run([box('A', 0, 0), box('B', 80, 0)]), /"A" and "B" overlap/));
test('a text outside its box', () => {
  assert.match(run([box('A', 0, 0, 100, 60, [{ lines: ['too long a word'], x: 10, y: 10, w: 120, h: 20, size: 16 }])]), /"too long a word" runs out of the box "A"/);
});
test('an arrow through a box', () => {
  const [a, b, c] = [box('A', 0, 0), box('B', 200, 0), box('C', 400, 0)];
  assert.match(run([a, b, c], [link(a, c, [[105, 30], [395, 30]])]), /from "A" to "C" runs through "B"/);
});
test('a link that finds no way, and a label without a place', () => {
  const [a, b] = [box('A', 0, 0), box('B', 200, 0)];
  assert.match(run([a, b], [link(a, b, null)]), /finds no way/);
  assert.match(run([a, b], [link(a, b, [[105, 30], [195, 30]], { label: 'go' })]), /"go".*finds no free place/);
});
test('letters too small on a phone', () => {
  assert.match(run([box('A', 0, 0, 100, 60, [{ lines: ['tiny'], x: 10, y: 10, w: 20, h: 12, size: 12 }])], [], 'phone'), /"tiny" is \d\.\d pixels high on a phone/);
});
test('a product without its logo', () => assert.match(run([box('On GitHub', 0, 0)]), /names GitHub without its logo/));
test('two links on one line, and two that cross twice', () => {
  const [a, b, c, d] = [box('A', 0, 0), box('B', 400, 0), box('C', 0, 200), box('D', 400, 200)];
  assert.match(run([a, b, c, d], [link(a, b, [[50, 65], [50, 100], [450, 100], [450, 65]]), link(c, d, [[60, 195], [60, 101], [440, 101], [440, 195]])]), /from "A" to "B" and from "C" to "D" run on one line.*use a map/);
  assert.match(run([a, b, c, d], [link(a, b, [[50, 65], [50, 120], [450, 120], [450, 65]]), link(c, d, [[80, 195], [80, 90], [420, 90], [420, 195]])], 'phone'), /cross 2 times.*phone: \{draw/);
});
