// The loose arrangement: small shapes scattered, with straight links that say
// what one is to the other. It tries places at random, keeps what is better,
// and starts from the same seed each time. Only + - * / and roots are used, and
// whole numbers for the sizes, so that every browser finds the same places.
const GAP = 20, EDGE = 5;
const HEAD = 36, TAIL = 13; // of a line, free of its words

export const crosses = (a, b, c, d) => {
  const side = (p, q, r) => (q[0] - p[0]) * (r[1] - p[1]) - (q[1] - p[1]) * (r[0] - p[0]);
  return side(a, b, c) * side(a, b, d) < 0 && side(c, d, a) * side(c, d, b) < 0;
};

// Whether the line from p to q touches the rectangle r, made larger by by.
export function touches(p, q, r, by = 0) {
  let lo = 0, hi = 1;
  for (const [i, from, to] of [[0, r.x - by, r.x + r.w + by], [1, r.y - by, r.y + r.h + by]]) {
    const d = q[i] - p[i];
    if (d === 0) { if (p[i] <= from || p[i] >= to) return false; continue; }
    const s = (from - p[i]) / d, t = (to - p[i]) / d;
    lo = Math.max(lo, Math.min(s, t)); hi = Math.min(hi, Math.max(s, t));
  }
  return lo < hi;
}

// Where the line from the middle of r towards to leaves r.
function leave(r, to) {
  const c = [r.x + r.w / 2, r.y + r.h / 2], d = [to[0] - c[0], to[1] - c[1]];
  const s = Math.min(d[0] ? (r.w / 2 + EDGE) / Math.abs(d[0]) : 1e9, d[1] ? (r.h / 2 + EDGE) / Math.abs(d[1]) : 1e9);
  return [c[0] + d[0] * s, c[1] + d[1] * s];
}

export function ends(a, b) {
  return [leave(a, [b.x + b.w / 2, b.y + b.h / 2]), leave(b, [a.x + a.w / 2, a.y + a.h / 2])];
}

// How a line from p to q shares itself with its words: they stand in the middle,
// or nearer the tail where the arrowhead needs the room. head is a link's.
export function words(p, q, { w, h }, head) {
  const dx = q[0] - p[0], dy = q[1] - p[1], len = Math.sqrt(dx * dx + dy * dy) || 1;
  const covered = Math.min(dx ? (w * len) / Math.abs(dx) : 1e9, dy ? (h * len) / Math.abs(dy) : 1e9), free = len - covered;
  const needs = { '--': 2 * TAIL, '->': TAIL + HEAD, '<->': 2 * HEAD }[head];
  const before = head === '->' ? Math.min(free / 2, free - HEAD) : free / 2;
  const at = (before + covered / 2) / len;
  return { x: p[0] + dx * at - w / 2, y: p[1] + dy * at - h / 2, w, h, free, needs };
}

// boxes: {w, h}; edges: {a, b, head, label: {w, h} or null}, a and b being indexes.
// It gives {places, height, bad}, bad when some still lie on each other.
export function scatter(boxes, edges, width) {
  const area = boxes.reduce((s, b) => s + (b.w + 40) * (b.h + 34), 0) + edges.reduce((s, e) => s + (e.label ? (e.label.w + 22) * (e.label.h + 26) : 900), 0);
  const tall = Math.max(...boxes.map((b) => b.h));
  let best = null;
  for (const more of [1, 1.25, 1.55, 1.95, 2.5]) {
    const height = Math.max(tall + 10, Math.round((area * more) / width));
    for (const seed of [1, 2, 3]) {
      const got = settle(boxes, edges, width, height, seed);
      got.cost += height; // a lower picture is better, a net of lines is worse
      if (!best || got.bad < best.bad || (got.bad === best.bad && got.cost < best.cost)) best = got;
    }
    if (!best.bad && best.crossings === 0) break;
  }
  const top = Math.min(...best.places.map((p) => p.y), ...best.labels.map((l) => l.y));
  const bottom = Math.max(...best.places.map((p) => p.y + p.h), ...best.labels.map((l) => l.y + l.h));
  const left = Math.min(...best.places.map((p) => p.x), ...best.labels.map((l) => l.x)), right = Math.max(...best.places.map((p) => p.x + p.w), ...best.labels.map((l) => l.x + l.w));
  const dx = (width - (right - left)) / 2 - left;
  return { places: best.places.map((p) => ({ x: p.x + dx, y: p.y - top })), height: bottom - top, bad: best.bad };
}

function settle(boxes, edges, width, height, seed) {
  let state = seed * 48271;
  const random = () => (state = (state * 48271) % 2147483647) / 2147483647;
  const P = boxes.map((b) => ({ ...b, x: 0, y: 0 }));
  const put = (p, x, y) => { p.x = Math.round(Math.min(Math.max(0, x), Math.max(0, width - p.w))); p.y = Math.round(Math.min(Math.max(0, y), Math.max(0, height - p.h))); };
  for (const p of P) put(p, random() * (width - p.w), random() * (height - p.h));
  const labelOf = (e, [p, q]) => words(p, q, e.label, e.head);
  const depth = (a, b, by) => Math.min(Math.min(a.x + a.w, b.x + b.w) - Math.max(a.x, b.x) + by, Math.min(a.y + a.h, b.y + b.h) - Math.max(a.y, b.y) + by);
  let bad = 0, crossings = 0;
  const cost = () => {
    let c = 0; bad = 0; crossings = 0;
    const fault = (by, n) => { bad += n; c += by; };
    for (let i = 0; i < P.length; i++) for (let j = i + 1; j < P.length; j++) {
      const d = depth(P[i], P[j], GAP);
      if (d > 0) fault(300 + d * 14, 1);
    }
    const lines = edges.map((e) => ends(P[e.a], P[e.b])), labels = edges.map((e, i) => e.label && labelOf(e, lines[i]));
    for (let i = 0; i < edges.length; i++) {
      const e = edges[i], [p, q] = lines[i], dx = q[0] - p[0], dy = q[1] - p[1], len = Math.sqrt(dx * dx + dy * dy);
      const back = dx * (P[e.b].x + P[e.b].w / 2 - P[e.a].x - P[e.a].w / 2) + dy * (P[e.b].y + P[e.b].h / 2 - P[e.a].y - P[e.a].h / 2) <= 0;
      const free = back ? 0 : labels[i] ? labels[i].free : len, needs = labels[i] ? labels[i].needs : HEAD;
      if (free < needs) fault(200 + (needs - free) * 9, 1); else c += (free - needs) * 0.7;
      for (let j = 0; j < P.length; j++) if (j !== e.a && j !== e.b && touches(p, q, P[j], 9)) fault(420, 1);
      const l = labels[i];
      if (l) {
        if (l.x < 0 || l.x + l.w > width) fault(300, 1);
        for (const b of P) if (depth(l, b, 7) > 0) fault(320, 1);
      }
      for (let j = 0; j < edges.length; j++) {
        if (j === i) continue;
        if (l && touches(...lines[j], l, 5)) fault(300, 1);
        if (j < i) continue;
        if (l && labels[j] && depth(l, labels[j], 6) > 0) fault(300, 1);
        if (crosses(p, q, ...lines[j])) { c += 900; crossings++; }
        // Two that meet at a shape keep apart there.
        for (const s of lines[i]) for (const t of lines[j]) if (Math.abs(s[0] - t[0]) + Math.abs(s[1] - t[1]) < 16) c += 90;
      }
    }
    // The middle draws a little, so that nothing stands far off.
    for (const p of P) c += (Math.abs(p.x + p.w / 2 - width / 2) * height / width + Math.abs(p.y + p.h / 2 - height / 2)) * 0.12;
    return c;
  };
  let now = cost(), nowBad = bad;
  let best = { cost: now, bad: nowBad, crossings, places: P.map((p) => ({ ...p })) };
  const STEPS = 9000;
  for (let step = 0; step < STEPS; step++) {
    const left = 1 - step / STEPS, i = Math.floor(random() * P.length), p = P[i], was = [p.x, p.y];
    let q = null, wasQ;
    if (random() < 0.12 && P.length > 1) {
      q = P[(i + 1 + Math.floor(random() * (P.length - 1))) % P.length]; wasQ = [q.x, q.y];
      put(p, wasQ[0] + (q.w - p.w) / 2, wasQ[1] + (q.h - p.h) / 2); put(q, was[0] + (p.w - q.w) / 2, was[1] + (p.h - q.h) / 2);
    } else if (random() < 0.15) put(p, random() * (width - p.w), random() * (height - p.h));
    else put(p, p.x + (random() - 0.5) * width * left * 0.8, p.y + (random() - 0.5) * height * left * 0.8);
    const next = cost();
    if (next < now + 160 * left * left * random()) {
      now = next; nowBad = bad;
      if (nowBad < best.bad || (nowBad === best.bad && now < best.cost)) best = { cost: now, bad: nowBad, crossings, places: P.map((o) => ({ ...o })) };
    } else { [p.x, p.y] = was; if (q) [q.x, q.y] = wasQ; }
  }
  best.labels = edges.filter((e) => e.label).map((e) => labelOf(e, ends(best.places[e.a], best.places[e.b])));
  return best;
}
