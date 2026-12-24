// What stands in a shape, each piece with its place: letters, icons and the
// shape itself. The checks look at these, and elements.js draws them.
import { LOGO } from './layout.js';
import { BARE, FONT, LINE, SIZE } from './theme.js';

const isBox = (n) => ['box', 'group'].includes(n.kind);
export const boxed = (n) => { for (let p = n.parent; p; p = p.parent) if (p.kind === 'box') return p; return null; };

export function pieces(spec, { iconWidth }, measure) {
  for (const n of spec.all) {
    n.pieces = [];
    if (BARE.includes(n.kind)) { n.letters = []; continue; }
    const T = n.parts, add = (p) => n.pieces.push(p);
    const text = (b, x, y, look = {}) => add({ is: 'text', x, y, w: b.w, h: b.h, lines: b.lines, font: b.font, size: b.size, line: LINE, color: 'text', align: 'left', ...look });
    const icon = (a, x, y, h) => { const w = iconWidth(a, h), real = w / a.ratio; add({ is: 'icon', x, y: y + (h - real) / 2, w, h: real, art: a, role: n.role }); return x + w; };
    const shape = (look) => add({ is: 'shape', x: n.x, y: n.y, w: n.w, h: n.h, form: 'rectangle', role: n.role, fill: 'role', width: 2, dash: false, ...look });
    switch (n.kind) {
      case 'logo': case 'icon': {
        const w = iconWidth(n.icons[0], 40);
        icon(n.icons[0], n.x + (n.w - w) / 2, n.y, 40);
        if (T.title) text(T.title, n.x + (n.w - T.title.w) / 2, n.y + 46, { align: 'center' });
        break;
      }
      case 'pill': {
        shape({ round: 'pill', width: 1.5 });
        const w = n.icons.reduce((a, i) => a + iconWidth(i, 18) + 6, 0) + T.title.w;
        let x = n.x + (n.w - w) / 2;
        for (const a of n.icons) x = icon(a, x, n.y + 7, 18) + 6;
        text(T.title, x, n.y + (n.h - T.title.h) / 2);
        break;
      }
      case 'decision':
        shape({ form: 'diamond' });
        text(T.title, n.x + (n.w - T.title.w) / 2, n.y + (n.h - T.title.h) / 2, { align: 'center', color: 'ink' });
        break;
      case 'text': case 'note': {
        let x = n.x;
        for (const a of n.icons) x = icon(a, x, n.y + 1, 20) + 6;
        text(T.title, x, n.y, n.kind === 'note' ? { color: `letters.${n.role}` } : { color: n.size === 'title' ? 'ink' : 'text' });
        break;
      }
      case 'code': case 'terminal': {
        shape({ code: true, width: 1.5 });
        let y = n.y + 12;
        if (T.title) { text(T.title, n.x + 16, n.y + 9, { color: 'quiet' }); add({ is: 'rule', x: n.x + 1, y: n.y + 34, w: n.w - 2, h: 0 }); y += 34; }
        T.lines.forEach((l, i) => {
          const role = n.diff && { '-': 'fence', '+': 'git' }[l[0]];
          if (role) {
            add({ is: 'band', x: n.x + 8, y: y + i * T.size * 1.45, w: n.w - 16, h: T.size * 1.45, role });
            add({ is: 'text', x: n.x + 16, y: y + i * T.size * 1.45, w: measure(l, FONT.code, T.size), h: T.size * 1.45, lines: [l], font: FONT.code, size: T.size, line: 1.45, color: `letters.${role}`, align: 'left' });
            return;
          }
          for (const [from, part, color] of tokens(l, n.kind)) {
            if (!part.trim()) continue;
            add({ is: 'text', x: n.x + 16 + measure(l.slice(0, from), FONT.code, T.size), y: y + i * T.size * 1.45, w: measure(part, FONT.code, T.size), h: T.size * 1.45, lines: [part], font: FONT.code, size: T.size, line: 1.45, color: `code.${color}`, align: 'left' });
          }
        });
        break;
      }
      default: {
        const inner = isBox(n) && !n.own && boxed(n);
        shape({ dash: n.kind === 'group', fill: n.kind === 'group' ? 'none' : inner ? 'inner' : 'role', width: inner ? 1.25 : 2 });
        const iconH = T.iconH, gap = iconH === 28 ? 10 : 8;
        let y = n.y + T.pad;
        if (T.centred) y = n.y + (n.h - T.headH - (T.logosY ? 10 + LOGO : 0)) / 2;
        const rowH = T.above ? iconH : T.headH;
        let x = n.x + 16;
        if (T.centred) {
          const w = T.above ? T.icons - gap : T.icons + T.title.w + (T.logosBeside ? T.logosW + 3 : 0);
          x = n.x + (n.w - w) / 2;
        }
        if (n.number) {
          const cy = y + (Math.min(rowH, T.above ? iconH : Math.max(iconH, T.title.size * LINE)) - 26) / 2;
          add({ is: 'badge', x, y: cy, w: 26, h: 26, role: n.role });
          const w = measure(n.number, FONT.title, 17);
          add({ is: 'text', x: x + 13 - w / 2, y: cy + 13 - 11, w, h: 22, lines: [n.number], font: FONT.title, size: 17, line: LINE, color: 'page', align: 'center', inBadge: true });
          x += 36;
        }
        for (const a of n.icons) x = icon(a, x, y + (rowH > iconH && !T.above && !T.centred ? Math.max(0, (T.title.size * LINE - iconH) / 2) : (rowH - iconH) / 2), iconH) + gap;
        const tx = T.above ? (T.centred ? n.x + (n.w - T.title.w) / 2 : n.x + 16) : x;
        text(T.title, tx, T.above ? y + iconH + 6 : y + (T.headH > T.title.h ? (T.headH - T.title.h) / 2 : 0), { color: 'ink', align: T.centred ? 'center' : 'left' });
        if (n.logos.length) {
          let lx = T.logosBeside ? (T.centred ? tx + T.title.w + 12 : n.x + n.w - 16 - T.logosW + 9) : T.centred ? n.x + (n.w - T.logosW + 9) / 2 : n.x + 16;
          const ly = T.logosBeside ? y + (rowH - LOGO) / 2 : T.centred ? y + T.headH + 10 : n.y + T.logosY;
          for (const a of n.logos) {
            lx = icon(a, lx, ly, LOGO);
            if (a.label) { const w = measure(a.label, FONT.body, SIZE.small), h = SIZE.small * LINE; text({ lines: [a.label], font: FONT.body, size: SIZE.small, w, h }, lx + 6, ly + (LOGO - h) / 2); lx += w + 6; }
            lx += 9;
          }
        }
        if (T.text) text(T.text, n.x + 16, n.y + T.textY, { color: n.children.length ? 'quiet' : 'text' });
        if (T.you) {
          add({ is: 'icon', x: n.x + 15, y: n.y + T.youY + 2, w: 18, h: 18, art: spec.person, role: 'you' });
          text(T.you, n.x + 40, n.y + T.youY, { color: 'letters.you' });
        }
      }
    }
    // What a link may not run through when it passes in this shape.
    n.letters = n.pieces.filter((p) => ['text', 'icon', 'badge'].includes(p.is));
  }
}

function tokens(line, kind) {
  if (kind === 'terminal') {
    if (line.startsWith('$ ')) return [[0, '$', 'prompt'], [2, line.slice(2), 'text']];
    return [[line.length - line.trimStart().length, line.trimStart(), 'comment']];
  }
  const m = line.match(/^(\s*(?:- )?)([\w./"-]+:)?(\s*)(.*?)(\s+#.*|#.*)?$/);
  const out = [];
  let at = 0;
  [[m[1], 'text'], [m[2], 'key'], [m[3], 'text'], [m[4], 'text'], [m[5], 'comment']].forEach(([t = '', c]) => {
    const lead = t.length - t.trimStart().length;
    if (t.trim()) out.push([at + lead, t.trim(), c]);
    at += t.length;
  });
  return out;
}
