// What makes a drawing bad, found in what is about to be drawn.
import { hits, solid } from './route.js';
import { SHOWN, SMALLEST } from './theme.js';

const name = (n) => `"${(n.title || n.id || n.kind).replace(/\s+/g, ' ')}"`;
const inside = (a, b, by = 0) => a.x >= b.x - by && a.y >= b.y - by && a.x + a.w <= b.x + b.w + by && a.y + a.h <= b.y + b.h + by;
const holds = (outer, n) => { for (let p = n; p; p = p.parent) if (p === outer) return true; return false; };

export function check(spec, view, art) {
  const faults = [], fault = (s) => { if (!faults.includes(s)) faults.push(s); };
  const { all, links, width } = spec;
  const shapes = all.filter((n) => !['row', 'column', 'space'].includes(n.kind));
  const open = ['text', 'note', 'logo', 'icon'];
  for (const n of shapes) {
    const room = { x: n.x + 6, y: n.y + 4, w: n.w - 12, h: n.h - 8 };
    for (const p of n.letters) {
      const say = p.lines ? `"${p.lines.join(' ')}"` : `the logo ${p.art?.id ?? ''}`;
      if (!open.includes(n.kind) && !inside(p, room)) fault(`${say} runs out of the box ${name(n)}: use shorter words, or fewer boxes in the row`);
      if (p.x < -1 || p.x + p.w > width + 1) fault(`${say} runs off the drawing: use shorter words`);
      if (n.kind === 'decision' && p.lines && (p.w / n.w + p.h / n.h > 1.02)) fault(`${say} runs out of the decision: use shorter words`);
    }
    for (let i = 0; i < n.letters.length; i++) for (let j = i + 1; j < n.letters.length; j++) {
      const [a, b] = [n.letters[i], n.letters[j]];
      if (a.is !== 'badge' && b.is !== 'badge' && hits(a, b, -1.5)) fault(`words and icons lie on each other in ${name(n)}: use shorter words, or fewer logos`);
    }
    for (const m of shapes) if (m.index > n.index && !holds(n, m) && !holds(m, n) && hits(n, m, -1)) fault(`${name(n)} and ${name(m)} overlap: there is no room for both in one row`);
    for (const c of shapes) if (c !== n && holds(n, c) && !inside(c, n, 1)) fault(`${name(c)} sticks out of ${name(n)}: there are too many in the row`);
    const shown = [...n.icons, ...n.logos].map((a) => a.key);
    for (const a of ['code', 'terminal'].includes(n.kind) ? [] : art.named([n.title, n.text, n.you].join('\n'))) if (!shown.includes(a.key)) fault(`${name(n)} names ${a.name} without its logo: add icon: ${a.id}`);
  }
  const ink = shapes.flatMap((n) => n.letters.filter((p) => p.size).map((p) => ({ size: p.size, say: p.lines.join(' ') })));
  for (const l of links) if (l.block) ink.push({ size: l.block.size, say: l.label });
  const scale = Math.min(1, SHOWN[view] / (width + 28));
  for (const t of ink) if (t.size * scale < SMALLEST) fault(`"${t.say}" is ${(t.size * scale).toFixed(1)} pixels high on ${view === 'phone' ? 'a phone' : 'the page'}, and ${SMALLEST} is the least: make the drawing narrower (width) or the lines of code shorter`);
  for (const l of links) {
    const say = `the link from ${name(l.fromNode)} to ${name(l.toNode)}`;
    if (!l.points) { fault(`${say} finds no way round the boxes: put them nearer to each other`); continue; }
    const rects = solid(spec, l).filter((r) => r !== l.fromNode && r !== l.toNode && !(l.style === 'note' && l.fromNode.letters.includes(r)));
    for (let i = 1; i < l.points.length; i++) {
      const [[a, b], [c, d]] = [l.points[i - 1], l.points[i]];
      const slanted = Math.abs(a - c) > 1 && Math.abs(b - d) > 1;
      for (const r of rects) if (slanted ? cuts(l.points[i - 1], l.points[i], r) : hits({ x: Math.min(a, c), y: Math.min(b, d), w: Math.abs(a - c), h: Math.abs(b - d) }, r)) fault(`${say} runs through ${r.kind ? name(r) : `"${r.lines?.join(' ') ?? 'an icon'}"`}: put them in another order`);
    }
    if (l.label && !l.at) fault(`"${l.label}", on ${say}, finds no free place: shorten it, or give the row a wider gap`);
  }
  return faults;
}

function cuts([a, b], [c, d], r) {
  for (let i = 0; i <= 40; i++) { const x = a + ((c - a) * i) / 40, y = b + ((d - b) * i) / 40; if (x > r.x && x < r.x + r.w && y > r.y && y < r.y + r.h) return true; }
  return false;
}
