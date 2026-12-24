// Runs in the browser: lays out one view of a drawing, and has Excalidraw
// draw it.
import { exportToSvg } from '@excalidraw/excalidraw';
import { gallery } from './art.js';
import { check } from './check.js';
import { elements } from './elements.js';
import { layout } from './layout.js';
import { pieces } from './pieces.js';
import { play } from './play.js';
import { route } from './route.js';
import { Faults, combine, read } from './spec.js';
import { SHOWN, SMALLEST, THEMES, WIDTH } from './theme.js';

const PAD = 14;
const FAMILIES = { 5: ['Kit Title', 'Excalifont'], 6: ['Kit Body', 'Nunito'], 8: ['Kit Code', 'ComicShanns'] };
const canvas = document.createElement('canvas').getContext('2d');
const widths = new Map();

// At a large size, so that a browser's rounding has no say in the layout.
function measure(text, font, size) {
  const key = `${font}${text}`;
  if (!widths.has(key)) { canvas.font = `1000px "${FAMILIES[font][0]}"`; widths.set(key, canvas.measureText(text).width / 1000); }
  return widths.get(key) * size;
}

export async function prepare(fonts) {
  for (const [font, files] of Object.entries(fonts)) {
    for (const f of files) document.fonts.add(await new FontFace(FAMILIES[font][0], `url(${f.url})`, f.range ? { unicodeRange: f.range } : {}).load());
  }
}

export async function draw(source, base, logos, icons) {
  const art = gallery(logos, icons);
  const faults = [], out = {}, used = new Set();
  let alt, words;
  if (source?.of !== undefined) {
    try { source = combine(source, base); } catch (e) {
      if (!(e instanceof Faults)) throw e;
      return { faults: e.list, out };
    }
  }
  for (const view of ['wide', 'phone']) {
    // A small drawing is read on a phone as it is, and one that can't be
    // narrow scrolls there.
    if (view === 'phone' && source?.phone === 'wide') continue;
    if (view === 'phone' && !source?.phone && (source?.width ?? WIDTH.wide) <= (14.5 * SHOWN.phone) / SMALLEST - 2 * PAD) continue;
    try {
      const spec = read(source, view, art);
      ({ alt, words } = spec);
      spec.person = icons.user;
      const tools = layout(spec, measure);
      pieces(spec, tools, measure);
      route(spec);
      faults.push(...check(spec, view, art).map((f) => (view === 'phone' ? `on a phone: ${f}` : f)));
      const bottom = Math.max(...spec.all.flatMap((n) => n.pieces.map((p) => p.y + p.h)), ...spec.links.flatMap((l) => [...(l.points ?? []).map((p) => p[1] + 3), l.at ? l.at[1] + l.block.h : 0]));
      const top = Math.min(0, ...spec.links.flatMap((l) => [...(l.points ?? []).map((p) => p[1] - 3), l.at ? l.at[1] : 0]));
      if (top < 0) { for (const n of spec.all) { n.y -= top; for (const p of n.pieces) p.y -= top; } for (const l of spec.links) { l.points = l.points?.map(([x, y]) => [x, y - top]); if (l.at) l.at[1] -= top; } }
      for (const n of spec.all) for (const p of n.pieces) if (p.is === 'icon') used.add(p.art);
      for (const l of spec.links) for (const a of l.icons) used.add(a);
      const height = Math.ceil(bottom - top);
      for (const [name, theme] of Object.entries(THEMES)) {
        const scene = elements(spec, theme, height, PAD);
        const appState = { viewBackgroundColor: theme.page, exportBackground: true, exportWithDarkMode: false };
        const svg = await exportToSvg({ elements: scene.elements, files: scene.files, appState, exportPadding: 0 });
        const moves = play(spec, theme, PAD);
        const title = document.createElementNS('http://www.w3.org/2000/svg', 'title');
        title.textContent = alt;
        svg.prepend(title);
        svg.setAttribute('role', 'img');
        if (moves.style) svg.querySelector('.style-fonts').insertAdjacentHTML('afterend', `<style>${moves.style}</style>`);
        const text = new XMLSerializer().serializeToString(svg);
        out[view + (name === 'dark' ? '-dark' : '')] = moves.shapes ? text.replace(/<\/svg>$/, `${moves.shapes}</svg>`) : text;
        if (view === 'wide' && name === 'light') out.scene = { type: 'excalidraw', version: 2, source: 'thopus', elements: scene.elements, appState: { viewBackgroundColor: theme.page }, files: scene.files };
      }
    } catch (e) {
      if (!(e instanceof Faults)) throw e;
      faults.push(...e.list);
    }
  }
  return { faults: [...new Set(faults)], out, alt, words, used: [...used].flatMap((a) => a.files) };
}

window.kit = { prepare, draw };
