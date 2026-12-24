// Gives every shape its place: a width comes in from above, a height goes
// back up, as on a web page. measure(text, font, size) is a line's width.
import { FONT, LINE, SIZE } from './theme.js';

const PAD = 16, ICON = 28, SMALL_ICON = 22;

export function layout(spec, measure) {
  const { root, links, width } = spec;
  const inside = (node, at) => { for (let n = at; n; n = n.parent) if (n === node) return true; return false; };

  function wrap(text, font, size, max) {
    const lines = [];
    for (const para of String(text).split('\n')) {
      let line = '';
      for (const word of para.split(/\s+/)) {
        const next = line ? `${line} ${word}` : word;
        if (line && measure(next, font, size) > max) { lines.push(line); line = word; } else line = next;
      }
      lines.push(line);
    }
    return lines;
  }
  // The same number of lines, as even as they get.
  function balance(text, font, size, max) {
    const n = wrap(text, font, size, max).length;
    let lo = max / 2, hi = max;
    if (n > 1) while (hi - lo > 2) { const mid = (lo + hi) / 2; if (wrap(text, font, size, mid).length > n) lo = mid; else hi = mid; }
    return wrap(text, font, size, hi);
  }
  const block = (lines, font, size) => ({
    lines, font, size, w: Math.max(0, ...lines.map((l) => measure(l, font, size))), h: lines.length * size * LINE,
  });
  const iconWidth = (a, h) => Math.min(h * a.ratio, h * 1.8);

  // Links between two children of a line: how much room the gap needs, and
  // which must go round the outside.
  function between(node) {
    const kids = node.children, gaps = kids.slice(1).map(() => 0), lanes = [];
    const at = (n) => kids.findIndex((k) => inside(k, n));
    const used = new Set();
    for (const l of links) {
      const i = at(l.fromNode), j = at(l.toNode);
      if (i < 0 || j < 0 || i === j) continue;
      const lo = Math.min(i, j);
      if (l.style === 'note') { if (Math.abs(i - j) === 1) gaps[lo] = Math.max(gaps[lo], node.kind === 'row' ? 58 : 40); continue; }
      if (Math.abs(i - j) > 1) { lanes.push({ l, lo, hi: Math.max(i, j) }); continue; }
      l.near = !used.has(lo); // a second one, back, finds its own way across
      used.add(lo);
      const horizontal = node.kind === 'row';
      if (l.label) {
        const b = label(l, horizontal ? 104 : 200);
        gaps[lo] = Math.max(gaps[lo], horizontal ? b.w + 34 : Math.max(46, b.h + 22));
      } else gaps[lo] = Math.max(gaps[lo], horizontal ? 46 : 38);
    }
    return { gaps, lanes };
  }
  function label(l, max) {
    const icons = l.icons.reduce((w, a) => w + iconWidth(a, 18) + 5, 0);
    const b = block(balance(l.label, FONT.body, SIZE.small, max - icons), FONT.body, SIZE.small);
    return (l.block = { ...b, textX: icons, w: b.w + icons, h: Math.max(b.h, icons ? 18 : 0) });
  }

  function natural(node) { // a shape that keeps its own width, or 0
    switch (node.kind) {
      case 'logo': case 'icon': return Math.max(44, ...node.icons.map((a) => iconWidth(a, 40)), block(balance(node.title, FONT.body, SIZE.small, 104), FONT.body, SIZE.small).w);
      case 'pill': return measure(node.title, FONT.body, SIZE.small) + 28 + node.icons.reduce((w, a) => w + iconWidth(a, 18) + 6, 0);
      case 'decision': return Math.max(150, block(balance(node.title, FONT.title, 18, 130), FONT.title, 18).w * 1.75);
      default: return 0;
    }
  }

  function size(node, w) {
    node.w = w;
    if (['row', 'column'].includes(node.kind)) return (node.h = line(node, w));
    if (node.kind === 'space') return (node.h = 0);
    const own = natural(node);
    if (own) node.w = Math.min(own, w);
    const T = (node.parts = {});
    const x0 = PAD;
    switch (node.kind) {
      case 'logo': case 'icon': {
        T.title = node.title ? block(balance(node.title, FONT.body, SIZE.small, 104), FONT.body, SIZE.small) : null;
        return (node.h = 40 + (T.title ? T.title.h + 6 : 0));
      }
      case 'pill': T.title = block([node.title], FONT.body, SIZE.small); return (node.h = 32);
      case 'decision': T.title = block(balance(node.title, FONT.title, 18, 130), FONT.title, 18); return (node.h = Math.max(92, T.title.h * 1.8 + 34));
      case 'text': {
        const big = node.size === 'title', s = big ? SIZE.heading : SIZE.body, f = big ? FONT.title : FONT.body;
        const icons = node.icons.reduce((a, i) => a + iconWidth(i, 20) + 6, 0);
        T.iconsW = icons;
        T.title = block(wrap(node.title, f, s, w - icons), f, s);
        return (node.h = T.title.h);
      }
      case 'note': {
        const icons = node.icons.reduce((a, i) => a + iconWidth(i, 20) + 6, 0);
        T.iconsW = icons;
        T.title = block(balance(node.title, FONT.title, 17, Math.min(w, 260) - icons), FONT.title, 17);
        node.w = Math.min(w, T.title.w + icons);
        return (node.h = T.title.h);
      }
      case 'code': case 'terminal': {
        T.title = node.title || node.kind === 'terminal' ? block([node.title || 'terminal'], FONT.body, SIZE.small) : null;
        T.lines = node.code.split('\n');
        T.size = SIZE.code;
        const wide = () => Math.max(...T.lines.map((l) => measure(l, FONT.code, T.size)));
        while (T.size > 12.5 && wide() > w - 2 * PAD) T.size -= 0.5;
        T.codeW = wide();
        return (node.h = (T.title ? 34 : 0) + 24 + T.lines.length * T.size * 1.45);
      }
    }
    // box and group: a title line, the text, what is inside.
    const own2 = !node.text && !node.you && !node.children.length;
    const innerW = w - (own2 ? 20 : 2 * PAD);
    const icons = node.icons.reduce((a, i) => a + iconWidth(i, ICON) + 10, 0) + (node.number ? 36 : 0);
    const right = node.logos.reduce((a, i) => a + iconWidth(i, SMALL_ICON) + 7, 0);
    const longestAt = (z) => Math.max(...node.title.split(/\s+/).map((t) => measure(t, FONT.title, z)));
    const s = node.kind === 'group' ? 23 : own2 && (node.small || node.title.length > 26 || longestAt(SIZE.title) > innerW) ? 17 : SIZE.title;
    const longest = longestAt(s);
    let beside = right && innerW - icons - right > Math.max(longest, Math.min(measure(node.title, FONT.title, s), innerW * 0.45));
    T.centred = own2; T.shrunk = own2 && s === 17;
    T.icons = icons; T.logosBeside = beside = beside && !node.below; T.logosW = right;
    // A narrow box has its icon above its title.
    T.above = icons > 0 && (node.above || innerW - icons < longest);
    const room = innerW - (T.above ? 0 : icons) - (beside ? right : 0);
    T.title = block(balance(node.title, FONT.title, s, room), FONT.title, s);
    let h = PAD + (T.above ? ICON + 6 + T.title.h : Math.max(T.title.h, icons ? ICON : 0));
    T.headH = h - PAD;
    if (node.text) { h += 6; T.textY = h; T.text = block(wrap(node.text, FONT.body, SIZE.body, innerW), FONT.body, SIZE.body); h += T.text.h; }
    if (node.you) {
      h += 8; T.youY = h;
      T.you = block(wrap(node.you, FONT.title, 17, innerW - 24), FONT.title, 17); h += T.you.h;
    }
    if (right && !beside) { h += 10; T.logosY = h; h += SMALL_ICON; }
    if (node.children.length) { h += 14; T.innerY = h; h += size(node.children[0], innerW); }
    T.contentH = h - PAD;
    T.x0 = x0;
    return (node.h = h + PAD);
  }

  function line(node, w) {
    const kids = node.children, row = node.kind === 'row';
    const { gaps, lanes } = between(node);
    const base = node.gap ?? (row ? 20 : 18);
    node.gaps = gaps.map((g) => Math.max(g, base));
    const sum = node.gaps.reduce((a, b) => a + b, 0);
    // Room for the links that go round: below a row, right of a column.
    // Two that pass the same shape need room side by side.
    for (const lane of lanes) {
      const b = lane.l.label ? label(lane.l, row ? 240 : 84) : null;
      lane.room = row ? 30 + (b ? b.h : 0) : 24 + (b ? b.w + 6 : 0);
    }
    node.lane = Math.max(0, ...kids.map((_, i) => lanes.reduce((a, l) => a + (l.lo <= i && i <= l.hi ? l.room : 0), 0)));
    if (row) {
      const own = kids.map(natural), free = w - sum - own.reduce((a, b) => a + b, 0);
      const parts = kids.reduce((a, k, i) => a + (own[i] ? 0 : k.grow), 0);
      node.slack = parts ? 0 : Math.max(0, free);
      node.widths = kids.map((k, i) => own[i] || Math.max(40, (free * k.grow) / parts));
      let heights = kids.map((k, i) => size(k, node.widths[i]));
      // One hand: where one box has its icon above its title, all have.
      if (alike(kids)) heights = kids.map((k, i) => size(k, node.widths[i]));
      return Math.max(...heights) + node.lane;
    }
    const each = w - node.lane;
    for (const k of kids) size(k, each);
    if (alike(kids, false)) for (const k of kids) size(k, each);
    return kids.reduce((a, k) => a + k.h, 0) + sum;
  }

  function alike(kids, row = true) {
    const above = row && kids.some((k) => k.parts?.above), below = kids.some((k) => k.logos.length && k.parts?.logosBeside === false);
    const small = row && kids.some((k) => k.parts?.shrunk);
    for (const k of kids) { k.above = above; k.below = below; k.small = small; }
    return above || below || small;
  }

  function place(node, x, y, h) {
    node.x = x; node.y = y; node.h = Math.max(node.h, h ?? 0);
    const kids = node.children, bare = ['row', 'column'].includes(node.kind);
    if (!bare) { if (kids.length) place(kids[0], x + PAD, y + node.parts.innerY, node.h - node.parts.innerY - PAD); return; }
    const grows = (k) => ['box', 'group', 'row', 'column', 'code', 'terminal'].includes(k.kind);
    if (node.kind === 'row') {
      const spread = node.slack / (kids.length + 1);
      let at = x + spread;
      const full = node.h - node.lane;
      kids.forEach((k, i) => {
        if (grows(k)) place(k, at, y, full); else place(k, at + (node.widths[i] - k.w) / 2, y + (full - k.h) / 2);
        at += node.widths[i] + (node.gaps[i] ?? 0) + spread;
      });
      return;
    }
    const used = kids.reduce((a, k) => a + k.h, 0) + node.gaps.reduce((a, b) => a + b, 0);
    const extra = Math.max(0, node.h - used), taking = kids.filter((k) => grows(k) && !['code', 'terminal'].includes(k.kind)).length;
    let at = y + (taking ? 0 : extra / 2);
    kids.forEach((k, i) => {
      const more = taking && grows(k) && !['code', 'terminal'].includes(k.kind) ? extra / taking : 0;
      place(k, k.w < node.w - node.lane && !grows(k) && k.kind !== 'text' ? x + (node.w - node.lane - k.w) / 2 : x, at, k.h + more);
      at += k.h + (node.gaps[i] ?? 0);
    });
  }

  size(root, width);
  place(root, 0, 0);
  for (const l of links) if (l.label && !l.block) label(l, 130);
  return { iconWidth, label };
}
