// What makes a drawing bad, found in what is about to be drawn.
import { crosses, touches } from './map.js';
import { hits, solid } from './route.js';
import { BARE, SHOWN, SMALLEST } from './theme.js';

const name = (n) => `"${(n.title || n.id || n.kind).replace(/\s+/g, ' ')}"`;
const inside = (a, b, by = 0) => a.x >= b.x - by && a.y >= b.y - by && a.x + a.w <= b.x + b.w + by && a.y + a.h <= b.y + b.h + by;
const holds = (outer, n) => { for (let p = n; p; p = p.parent) if (p === outer) return true; return false; };

export function check(spec, view, art) {
  const faults = [], fault = (s) => { if (!faults.includes(s)) faults.push(s); };
  const { all, links, width } = spec;
  const shapes = all.filter((n) => !BARE.includes(n.kind));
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
  const ink = shapes.flatMap((n) => ['code', 'terminal'].includes(n.kind)
    ? [{ size: n.parts?.size ?? 99, say: n.title || n.kind, code: n.code?.split('\n').reduce((a, b) => (b.length > a.length ? b : a), '') }] : n.letters.filter((p) => p.size).map((p) => ({ size: p.size, say: p.lines.join(' ') })));
  for (const l of links) if (l.block) ink.push({ size: l.block.size, say: l.label });
  const scale = Math.min(1, SHOWN[view] / (width + 28));
  for (const t of ink) if (t.size * scale < SMALLEST) fault(`"${t.say}" is ${(t.size * scale).toFixed(1)} pixels high on ${view === 'phone' ? 'a phone' : 'the page'}, and ${SMALLEST} is the least: ${t.code ? `shorten its longest line, "${t.code.trim().slice(0, 50)}"` : `set a smaller width, such as ${Math.floor((SHOWN[view] * t.size) / SMALLEST / 10) * 10 - 30}`}`);
  for (const l of links) {
    const say = `the link from ${name(l.fromNode)} to ${name(l.toNode)}`;
    if (!l.points) { fault(`${say} finds no way round the boxes: put them nearer to each other`); continue; }
    const rects = solid(spec, l).filter((r) => r !== l.fromNode && r !== l.toNode && !(l.style === 'note' && l.fromNode.letters.includes(r)));
    for (let i = 1; i < l.points.length; i++) {
      const [[a, b], [c, d]] = [l.points[i - 1], l.points[i]];
      const slanted = Math.abs(a - c) > 1 && Math.abs(b - d) > 1;
      for (const r of rects) if (slanted ? touches(l.points[i - 1], l.points[i], r, -1) : hits({ x: Math.min(a, c), y: Math.min(b, d), w: Math.abs(a - c), h: Math.abs(b - d) }, r)) fault(`${say} runs through ${r.kind ? name(r) : `"${r.lines?.join(' ') ?? 'an icon'}"`}: put them in another order`);
    }
    if (l.label && !l.at) fault(`"${l.label}", on ${say}, finds no free place: shorten it, ${view === 'phone' ? 'leave the link out on a phone with "only: wide"' : 'give the row more room with "gap: 60"'}, or put the two next to each other`);
  }
  for (const n of all) if (n.crowded) fault(`the map with ${name(n.children[0])} has no room for all its shapes and labels: use fewer or shorter ones, or give it more of the row with "grow"`);
  tangles(links, view, fault);
  return faults;
}

// Links that a reader can't tell apart: two on one line, or a net of them.
function tangles(links, view, fault) {
  const help = view === 'phone' ? 'give the phone its own shapes with "phone: {draw: [...]}", or leave a link out there with "only: wide"' : 'put the shapes in another order, or use a map';
  const say = (l) => `${name(l.fromNode)} to ${name(l.toNode)}`;
  const drawn = links.filter((l) => l.points), parts = (l) => l.points.slice(1).map((p, i) => [l.points[i], p]), net = new Map();
  for (let i = 0; i < drawn.length; i++) for (let j = i + 1; j < drawn.length; j++) {
    let cross = 0, shared = 0;
    for (const [a, b] of parts(drawn[i])) for (const [c, d] of parts(drawn[j])) {
      if (crosses(a, b, c, d)) cross++;
      for (const k of [0, 1]) {
        const o = 1 - k;
        if (Math.abs(a[k] - b[k]) > 1 || Math.abs(c[k] - d[k]) > 1 || Math.abs(a[k] - c[k]) > 4) continue;
        shared = Math.max(shared, Math.min(Math.max(a[o], b[o]), Math.max(c[o], d[o])) - Math.max(Math.min(a[o], b[o]), Math.min(c[o], d[o])));
      }
    }
    if (cross > 1) fault(`the links from ${say(drawn[i])} and from ${say(drawn[j])} cross ${cross} times: ${help}`);
    if (shared > 26) fault(`the links from ${say(drawn[i])} and from ${say(drawn[j])} run on one line: ${help}`);
    if (cross) for (const [l, m] of [[drawn[i], drawn[j]], [drawn[j], drawn[i]]]) net.set(l, [...(net.get(l) ?? []), m]);
  }
  for (const [l, others] of net) if (others.length > 2) fault(`the link from ${say(l)} crosses ${others.length} others, such as the one from ${say(others[0])}: ${help}`);
}
