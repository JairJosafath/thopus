import { crosses, ends, touches, words } from './map.js';
import { BARE } from './theme.js';

// Leads the links round the shapes, in straight pieces with few bends, and
// finds their labels a free place beside them.
const CLEAR = 9, STUB = 17, TIP = 5;
export const HEAD = 28; // Excalidraw draws a smaller head on a last piece shorter than this
const SIDES = { right: [1, 0], left: [-1, 0], bottom: [0, 1], top: [0, -1] };

export const hits = (a, b, by = 0) => a.x < b.x + b.w + by && b.x < a.x + a.w + by && a.y < b.y + b.h + by && b.y < a.y + a.h + by;
const box = (p, q) => ({ x: Math.min(p[0], q[0]), y: Math.min(p[1], q[1]), w: Math.abs(p[0] - q[0]), h: Math.abs(p[1] - q[1]) });

// solid lists what a link may not run through: every shape but those around
// its ends, and all letters.
export function solid(spec, link) {
  const around = new Set();
  for (const end of [link.fromNode, link.toNode]) for (let n = end.parent; n; n = n.parent) around.add(n);
  const rects = [];
  for (const n of spec.all) {
    if (BARE.includes(n.kind)) continue;
    if (around.has(n)) rects.push(...n.letters);
    else rects.push(n);
  }
  return rects;
}

export function route(spec, relabel) {
  const { links, all, width, root } = spec;
  const done = []; // segments of the links before
  const ports = new Map();
  const frames = all.filter((n) => ['box', 'group'].includes(n.kind) && n.children.length);
  // No link runs along a frame, and no label lies on one.
  const edges = frames.flatMap(({ x, y, w, h }) => [{ x, y, w, h: 0 }, { x, y: y + h, w, h: 0 }, { x, y, w: 0, h }, { x: x + w, y, w: 0, h }]);
  // Near ones first: they have the straight ways. Then the shorter ones, so
  // that a long way round goes outside a short one.
  const far = (l) => Math.hypot(l.fromNode.x - l.toNode.x, l.fromNode.y - l.toNode.y);
  for (const l of links.filter((o) => o.loose)) {
    l.points = ends(l.fromNode, l.toNode);
    done.push({ a: l.points[0], b: l.points[1], l, slanted: true });
    if (l.label) { const { x, y } = words(...l.points, { w: l.block.w + 6, h: l.block.h }, l.head); l.at = [x + 3, y]; }
  }
  const order = links.filter((o) => !o.loose).sort((a, b) => (b.near ? 1 : 0) - (a.near ? 1 : 0) || far(a) - far(b));
  for (const l of order) {
    const rects = solid(spec, l).concat(links.filter((o) => o.at).map((o) => ({ x: o.at[0], y: o.at[1], w: o.block.w, h: o.block.h })));
    l.points = l.style === 'note' ? direct(l) : straight(l, rects) ?? search(l, rects);
    if (!l.points) continue;
    for (let i = 1; i < l.points.length; i++) done.push({ a: l.points[i - 1], b: l.points[i], l });
    // At once: the links after it then leave its label free.
    if (!l.label) continue;
    let place = placeLabel(l);
    // Where one line is too long for the room, two may stand better.
    if ((!place || place.cost > TIGHT / 2) && l.label.includes(' ')) {
      const whole = l.block;
      relabel(l, whole.w * 0.7);
      const narrow = placeLabel(l);
      if (narrow && (!place || narrow.cost < place.cost)) place = narrow; else l.block = whole;
    }
    l.at = place?.at ?? null;
  }

  function direct(l) {
    const a = l.fromNode.letters[0] ?? l.fromNode, b = l.toNode;
    const c = [a.x + a.w / 2, a.y + a.h / 2], d = [b.x + b.w / 2, b.y + b.h / 2];
    if (Math.abs(c[1] - d[1]) > Math.abs(c[0] - d[0]) || hits({ ...a, y: b.y, h: 1 }, b)) {
      const down = d[1] > c[1], x = Math.min(Math.max(c[0], b.x + 20), b.x + b.w - 20);
      return [[Math.min(c[0], a.x + 60), down ? a.y + a.h + 4 : a.y - 4], [x, down ? b.y - TIP : b.y + b.h + TIP]];
    }
    const right = d[0] > c[0];
    return [[right ? a.x + a.w + 6 : a.x - 6, c[1]], [right ? b.x - TIP : b.x + b.w + TIP, Math.min(Math.max(c[1], b.y + 16), b.y + b.h - 16)]];
  }

  function take(node, side, at, out) {
    const k = `${node.index}${side}`;
    (ports.get(k) ?? ports.set(k, []).get(k)).push({ at, out });
  }
  function busy(node, side, at, out) {
    let cost = 0;
    for (const p of ports.get(`${node.index}${side}`) ?? []) if (Math.abs(p.at - at) < 14) cost += p.out === out ? 24 : 400;
    return cost;
  }

  function straight(l, rects) {
    const a = l.fromNode, b = l.toNode;
    for (const [side, other, i, j, w, h] of [['right', 'left', 0, 1, 'w', 'h'], ['bottom', 'top', 1, 0, 'h', 'w']]) {
      const A = [a.x, a.y], B = [b.x, b.y];
      const forward = A[i] + a[w] <= B[i], back = B[i] + b[w] <= A[i];
      if (!forward && !back) continue;
      const lo = Math.max(A[j], B[j]), hi = Math.min(A[j] + a[h], B[j] + b[h]);
      if (hi - lo < 24) continue;
      const mids = [A[j] + a[h] / 2, B[j] + b[h] / 2, (lo + hi) / 2, lo + (hi - lo) * 0.28, lo + (hi - lo) * 0.72].filter((m) => m >= lo + 10 && m <= hi - 10);
      const sa = forward ? side : other, sb = forward ? other : side;
      // Well clear of a panel's title, where that can be.
      for (const [m, clear] of [24, 14, 4].flatMap((c) => mids.map((v) => [v, c]))) {
        if (busy(a, sa, m, true) > 300 || busy(b, sb, m, false) > 300) continue;
        const p = [], q = [];
        p[j] = q[j] = m;
        p[i] = forward ? A[i] + a[w] + TIP : A[i] - TIP;
        q[i] = forward ? B[i] - TIP : B[i] + b[w] + TIP;
        const seg = box(p, q);
        if (rects.some((r) => r !== a && r !== b && hits(seg, r, r.kind ? 4 : clear)) || done.some((d) => (d.slanted ? crosses(p, q, d.a, d.b) : hits(box(d.a, d.b), seg, 5)))) continue;
        take(a, sa, m, true); take(b, sb, m, false);
        return [p, q];
      }
    }
    return null;
  }

  function search(l, rects) {
    const a = l.fromNode, b = l.toNode;
    const starts = gates(a, true, l.lane);
    // The last turn leaves room for a whole head, or costs as much as a way round.
    const ends = gates(b, false, l.lane).flatMap((g) => [{ ...g, out: [g.tip[0] + g.d[0] * HEAD, g.tip[1] + g.d[1] * HEAD] }, { ...g, cost: g.cost + 150 }]);
    const fat = rects.map((r) => ({ x: r.x - CLEAR + 1, y: r.y - CLEAR + 1, w: r.w + 2 * CLEAR - 2, h: r.h + 2 * CLEAR - 2 }));
    const common = frames.filter((f) => within(f, a) && within(f, b) && f !== a && f !== b);
    const xs = new Set([-7, width + 7]), ys = new Set([-7, root.h + 14]);
    for (const r of rects) {
      for (const d of [STUB, CLEAR + 1]) { xs.add(r.x - d); xs.add(r.x + r.w + d); ys.add(r.y - d); ys.add(r.y + r.h + d); }
    }
    for (const f of frames) { xs.add(f.x + 10); xs.add(f.x + f.w - 10); ys.add(f.y + f.h - 10); }
    const lanes = all.filter((n) => n.lane);
    for (const n of lanes) if (n.kind === 'row') for (let y = STUB; y < n.lane; y += 17) ys.add(n.y + n.h - n.lane + y); else for (let x = STUB; x < n.lane; x += 17) xs.add(n.x + n.w - n.lane + x);
    for (const g of [...starts, ...ends]) { xs.add(g.out[0]); ys.add(g.out[1]); }
    const X = [...xs].sort((p, q) => p - q), Y = [...ys].sort((p, q) => p - q);
    const nx = X.length, ny = Y.length;
    const blocked = (p, q) => { const s = box(p, q); return fat.some((r) => hits(s, r)); };
    const cost = (p, q) => {
      const s = box(p, q), len = s.w + s.h;
      let c = len;
      for (const f of common) if (s.x < f.x + 9 || s.y < f.y + 9 || s.x + s.w > f.x + f.w - 9 || s.y + s.h > f.y + f.h - 9) c += 600 + len;
      if (s.x < 0 || s.x + s.w > width) c += 200 + len;
      if (s.y < 0) c += 40 + len;
      for (const t of edges) if ((s.w > s.h) === (t.w > t.h) && hits(s, t, 8)) c += 150 + 2 * len;
      for (const d of done) {
        if (d.slanted) { if (crosses(p, q, d.a, d.b)) c += 90; continue; }
        const t = box(d.a, d.b), along = (s.w > s.h) === (t.w > t.h);
        if (along ? hits(s, t, 9) : hits(s, t)) c += along ? 500 : 90;
      }
      return c;
    };
    const key = (i, j, d) => (i * ny + j) * 4 + d;
    const dirs = [[1, 0], [-1, 0], [0, 1], [0, -1]];
    const best = new Map(), from = new Map(), heap = [];
    const push = (k, c) => { heap.push([c, k]); for (let i = heap.length - 1; i;) { const p = (i - 1) >> 1; if (heap[p][0] <= heap[i][0]) break; [heap[p], heap[i]] = [heap[i], heap[p]]; i = p; } };
    const pop = () => {
      const top = heap[0], last = heap.pop();
      if (heap.length) { heap[0] = last; for (let i = 0; ;) { let m = i; for (const c of [2 * i + 1, 2 * i + 2]) if (c < heap.length && heap[c][0] < heap[m][0]) m = c; if (m === i) break; [heap[m], heap[i]] = [heap[i], heap[m]]; i = m; } }
      return top;
    };
    for (const g of starts) {
      if (blocked(g.out, g.out)) continue;
      const k = key(X.indexOf(g.out[0]), Y.indexOf(g.out[1]), dirs.findIndex((d) => d[0] === g.d[0] && d[1] === g.d[1]));
      if (g.cost < (best.get(k) ?? 1e9)) { best.set(k, g.cost); from.set(k, { gate: g }); push(k, g.cost); }
    }
    const goal = new Map();
    for (const g of ends) if (!blocked(g.out, [g.tip[0] + g.d[0] * (STUB - TIP), g.tip[1] + g.d[1] * (STUB - TIP)])) goal.set(key(X.indexOf(g.out[0]), Y.indexOf(g.out[1]), dirs.findIndex((d) => d[0] === -g.d[0] && d[1] === -g.d[1])), g);
    let found = null, foundCost = 1e9;
    while (heap.length) {
      const [c, k] = pop();
      if (c > best.get(k) || c >= foundCost) continue;
      if (goal.has(k) && c + goal.get(k).cost < foundCost) { found = k; foundCost = c + goal.get(k).cost; }
      const d = k % 4, j = Math.floor(k / 4) % ny, i = Math.floor(k / 4 / ny);
      for (let e = 0; e < 4; e++) {
        if (dirs[e][0] === -dirs[d][0] && dirs[e][1] === -dirs[d][1]) continue;
        if (e !== d) { const t = key(i, j, e), n = c + 55; if (n < (best.get(t) ?? 1e9)) { best.set(t, n); from.set(t, { k }); push(t, n); } continue; }
        const u = i + dirs[e][0], v = j + dirs[e][1];
        if (u < 0 || v < 0 || u >= nx || v >= ny) continue;
        const p = [X[i], Y[j]], q = [X[u], Y[v]];
        if (blocked(p, q)) continue;
        const t = key(u, v, e), n = c + cost(p, q);
        if (n < (best.get(t) ?? 1e9)) { best.set(t, n); from.set(t, { k }); push(t, n); }
      }
    }
    if (found === null) return null;
    const last = goal.get(found), pts = [last.tip];
    let k = found, gate;
    for (;;) {
      pts.push([X[Math.floor(k / 4 / ny)], Y[Math.floor(k / 4) % ny]]);
      const f = from.get(k);
      if (f.gate) { gate = f.gate; break; }
      k = f.k;
    }
    pts.push(gate.tip);
    take(a, gate.side, gate.at, true); take(b, last.side, last.at, false);
    return tidy(pts.reverse());
  }

  function gates(n, out, kind) {
    // Where the layout has kept room for it.
    const list = [], lane = { row: 'bottom', column: 'right' }[kind];
    for (const [side, d] of Object.entries(SIDES)) {
      const flat = d[0] === 0, len = flat ? n.w : n.h;
      for (const f of n.kind === 'decision' || len < 70 ? [0.5] : [0.5, 0.25, 0.75]) {
        const at = (flat ? n.x : n.y) + len * f;
        const edge = side === 'right' ? n.x + n.w : side === 'left' ? n.x : side === 'bottom' ? n.y + n.h : n.y;
        const p = (by) => (flat ? [at, edge + d[1] * by] : [edge + d[0] * by, at]);
        list.push({ side, d, at, tip: p(TIP), out: p(STUB), cost: (f === 0.5 ? 0 : 26) + busy(n, side, at, out) + (lane && lane !== side ? 150 : 0) });
      }
    }
    return list;
  }

  function placeLabel(l) {
    const { w, h } = l.block, rects = solid(spec, l).concat(l.fromNode, l.toNode);
    const others = done.map((d) => ({ ...box(d.a, d.b), ...d }));
    const labels = links.filter((o) => o.at).map((o) => ({ x: o.at[0], y: o.at[1], w: o.block.w, h: o.block.h }));
    const inner = frames.filter((f) => within(f, l.fromNode) && within(f, l.toNode));
    let best = null, least = 1e9;
    for (let i = 1; i < l.points.length; i++) {
      const [p, q] = [l.points[i - 1], l.points[i]], s = box(p, q), flat = s.w > s.h, len = s.w + s.h;
      if (len < 14) continue;
      for (const f of [0.5, 0.35, 0.65, 0.2, 0.8]) for (const side of [0, 1]) {
        const c = [s.x + s.w * f, s.y + s.h * f];
        const at = flat ? [c[0] - w / 2, side ? c[1] + 8 : c[1] - h - 8] : [side ? c[0] - w - 11 : c[0] + 11, c[1] - h / 2];
        const r = { x: at[0], y: at[1], w, h };
        if (r.x < -12 || r.x + w > width + 12) continue;
        if (rects.some((o) => hits(r, o, 2)) || edges.some((o) => hits(r, o, 3)) || others.some((o) => (o.slanted ? touches(o.a, o.b, r, 2) : hits(r, o, 2))) || labels.some((o) => hits(r, o, 4))) continue;
        let c2 = Math.abs(f - 0.5) * 40 + side * 6 - Math.min(len, 160) * 0.3;
        if (flat && w > len) c2 += (w - len) * 0.3;
        if (!flat && h > len) c2 += (h - len) * 0.5;
        for (const g of inner) if (r.x < g.x + 4 || r.x + w > g.x + g.w - 4 || r.y + h > g.y + g.h - 4) c2 += 200;
        // An arrowhead is wider than its line.
        if (others.some((o) => o.l !== l && !o.slanted && hits(r, o, 9))) c2 += TIGHT;
        if (c2 < least) { least = c2; best = at; }
      }
    }
    return best && { at: best, cost: least };
  }
}

const TIGHT = 60; // what a label costs that nearly touches another link

const within = (outer, n) => { for (let p = n; p; p = p.parent) if (p === outer) return true; return false; };

// tidy joins the pieces that go on in one direction.
function tidy(pts) {
  const out = [];
  for (const p of pts) {
    const [a, b] = out.slice(-2);
    if (b && Math.abs(b[0] - p[0]) < 0.01 && Math.abs(b[1] - p[1]) < 0.01) continue;
    if (a && b && ((Math.abs(a[0] - b[0]) < 0.01 && Math.abs(b[0] - p[0]) < 0.01) || (Math.abs(a[1] - b[1]) < 0.01 && Math.abs(b[1] - p[1]) < 0.01))) out[out.length - 1] = p;
    else out.push(p);
  }
  return out;
}
