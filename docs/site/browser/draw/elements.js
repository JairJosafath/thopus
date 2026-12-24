import { fillOf } from './pieces.js';
import { FONT, LINE, ROUND, WEIGHT } from './theme.js';

const FAINT = 28; // in percent, of what a drawing doesn't light

// Turns the pieces into Excalidraw's elements, in the colours of a theme.
export function elements(spec, theme, height, pad) {
  const out = [], files = {};
  let n = 0, faint = false;
  // accent.git, code.key, or a plain one such as ink.
  const colour = (c) => { const [a, b] = c.split('.'); return a === 'accent' ? theme[b][2] : b ? theme[a][b] : theme[a]; };
  const seed = () => ((n + 1) * 7919) % 2147483647;
  const base = (o) => {
    const e = {
      id: `k${n}`, angle: 0, strokeColor: theme.ink, backgroundColor: 'transparent', fillStyle: 'solid', strokeWidth: 1.25,
      strokeStyle: 'solid', roughness: 0, opacity: faint ? FAINT : 100, groupIds: [], frameId: null, index: null, roundness: null, seed: seed(),
      version: 1, versionNonce: seed(), isDeleted: false, boundElements: [], updated: 1, link: null, locked: false, ...o,
    };
    n++;
    for (const k of ['x', 'y', 'width', 'height']) e[k] = Math.round(e[k] * 100) / 100;
    out.push(e);
    return e;
  };
  const text = (p, groupIds) => {
    const t = p.lines.join('\n');
    base({
      type: 'text', x: p.x, y: p.y, width: p.w, height: p.h, strokeColor: colour(p.color), text: t, originalText: t, fontSize: p.size, groupIds,
      fontFamily: p.font === FONT.title ? FONT.body : p.font, textAlign: p.align, verticalAlign: 'top', containerId: null, autoResize: true, lineHeight: p.line, ...(WEIGHT[p.font] ? { customData: { weight: WEIGHT[p.font] } } : {}),
    });
  };
  const image = (p, groupIds) => {
    const a = p.art, dark = theme.tile !== null, tint = theme[p.role][2];
    if (dark && a.tile) base({ type: 'rectangle', x: p.x - 3, y: p.y - 3, width: p.w + 6, height: p.h + 6, strokeColor: 'transparent', backgroundColor: theme.tile, roundness: { type: 3 }, groupIds });
    const svg = a.icon ? a.svg.replaceAll('currentColor', tint) : dark && a.darkSvg ? a.darkSvg : a.svg;
    const id = `${a.key}${a.icon ? tint : ''}`.replace(/[^\w]/g, '-');
    files[id] ??= { id, mimeType: 'image/svg+xml', dataURL: `data:image/svg+xml;base64,${btoa(String.fromCharCode(...new TextEncoder().encode(svg)))}`, created: 1, lastRetrieved: 1 };
    base({ type: 'image', x: p.x, y: p.y, width: p.w, height: p.h, strokeColor: 'transparent', status: 'saved', fileId: id, scale: [1, 1], crop: null, groupIds });
  };
  const behind = (node) => { for (let n = node.parent; n; n = n.parent) if (['box', 'group'].includes(n.kind)) return theme[fillOf(n)] ?? theme[n.role][1]; return theme.page; };
  // The drawing's own size: Excalidraw cuts a picture to what is in it.
  base({ type: 'rectangle', x: -pad, y: -pad, width: spec.width + 2 * pad, height: height + 2 * pad, strokeColor: 'transparent', locked: true });
  const drawn = new Map();
  for (const node of spec.all) {
    faint = !!node.faint;
    const groupIds = node.pieces.length > 1 ? [`g${node.index}`] : [];
    for (const p of node.pieces) {
      if (p.is === 'text') text(p, groupIds);
      else if (p.is === 'icon') image(p, groupIds);
      else if (p.is === 'badge') base({ type: 'ellipse', x: p.x, y: p.y, width: p.w, height: p.h, strokeColor: 'transparent', backgroundColor: theme[p.role][2], groupIds });
      else if (p.is === 'band') base({ type: 'rectangle', x: p.x, y: p.y, width: p.w, height: p.h, strokeColor: 'transparent', backgroundColor: theme[p.role][1], groupIds });
      else if (p.is === 'rule') base({ type: 'line', x: p.x, y: p.y, width: p.w, height: 0, points: [[0, 0], [p.w, 0]], strokeColor: theme.code.line, strokeWidth: 1, lastCommittedPoint: null, startBinding: null, endBinding: null, startArrowhead: null, endArrowhead: null, groupIds });
      else {
        const stroke = theme[p.edge ?? p.role][0], tint = theme[p.role][1];
        const e = base({
          type: p.form, x: p.x, y: p.y, width: p.w, height: p.h,           strokeColor: p.code ? theme.code.line : stroke, groupIds, roundness: p.form === 'diamond' ? { type: 2 } : { type: 3, value: ROUND },
          backgroundColor: p.code ? theme.code.page : p.fill === 'tint' ? tint : theme[p.fill],
        });
        drawn.set(node, e);
      }
    }
  }
  for (const l of spec.links) {
    if (!l.points) continue;
    faint = !!l.faint;
    const [x, y] = l.points[0], note = l.style === 'note';
    const points = l.points.map((p) => [Math.round((p[0] - x) * 100) / 100, Math.round((p[1] - y) * 100) / 100]);
    const wide = (i) => Math.max(...points.map((p) => p[i])) - Math.min(...points.map((p) => p[i]));
    const elbowed = points.length > 2;
    const e = base({
      type: 'arrow', x, y, width: wide(0), height: wide(1), points, elbowed, strokeColor: l.role ? theme[l.role][2] : theme.arrow,
      strokeWidth: note ? 1 : 1.5, strokeStyle: l.style === 'dashed' ? 'dashed' : 'solid', lastCommittedPoint: null, startBinding: null, endBinding: null,
      startArrowhead: l.head === '<->' ? 'triangle' : null, endArrowhead: l.head === '--' ? null : 'triangle',
      ...(elbowed ? { fixedSegments: null, startIsSpecial: null, endIsSpecial: null } : {}),
    });
    // In the editor a link then follows its shapes.
    for (const [key, node, p] of [['startBinding', l.fromNode, l.points[0]], ['endBinding', l.toNode, l.points.at(-1)]]) {
      const s = drawn.get(node);
      if (!s || note) continue;
      s.boundElements.push({ id: e.id, type: 'arrow' });
      const fixedPoint = [(p[0] - node.x) / node.w, (p[1] - node.y) / node.h].map((v) => Math.round(v * 1e4) / 1e4);
      e[key] = elbowed ? { elementId: s.id, focus: 0, gap: 5, fixedPoint } : { elementId: s.id, focus: 0, gap: 5 };
    }
    if (l.at) {
      // In a map the words stand on the line, on a piece of what is behind it.
      if (l.loose) base({ type: 'rectangle', x: l.at[0] - 3, y: l.at[1], width: l.block.w + 6, height: l.block.h, strokeColor: 'transparent', backgroundColor: behind(l.fromNode) });
      let tx = l.at[0];
      const groupIds = l.icons.length ? [`l${e.id}`] : [];
      for (const a of l.icons) { const w = Math.min(18 * a.ratio, 32); image({ x: tx, y: l.at[1] + 1 + (18 - w / a.ratio) / 2, w, h: w / a.ratio, art: a, role: l.role ?? 'plain' }, groupIds); tx += w + 5; }
      text({ x: tx, y: l.at[1], w: l.block.w - l.block.textX, h: l.block.lines.length * l.block.size * LINE, lines: l.block.lines, size: l.block.size, font: l.block.font, line: LINE, align: 'left', color: l.role ? `accent.${l.role}` : 'quiet' }, groupIds);
    }
  }
  return { elements: out, files };
}
