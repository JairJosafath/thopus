// Runs in the browser: lays out one view of a drawing, and has Excalidraw
// draw it.
import { exportToSvg } from '@excalidraw/excalidraw';
import { gallery } from './art.js';
import { check } from './check.js';
import { elements } from './elements.js';
import { layout } from './layout.js';
import { pieces } from './pieces.js';
import { play } from './play.js';
import { HEAD, route } from './route.js';
import { Faults, combine, read } from './spec.js';
import { FONT, SHOWN, SMALLEST, THEMES, WEIGHT, WIDTH } from './theme.js';

const PAD = 14;
const FAMILIES = { [FONT.title]: 'Kit Body', [FONT.body]: 'Kit Body', [FONT.code]: 'Kit Code' };
const canvas = document.createElement('canvas').getContext('2d');
const widths = new Map();
const EM = 2048; // units of an em, in both fonts

// Letter by letter, with the kerning of each pair, in whole units of the font: at
// this size a pixel is one unit. A machine that hints its letters rounds each to
// whole pixels, and a drawing must come out the same there.
function units(font, letters) {
  const key = `${font} ${letters}`; // 6 and "0," is not 60 and ","
  if (!widths.has(key)) { canvas.font = `${WEIGHT[font] ?? 400} ${EM}px "${FAMILIES[font]}"`; widths.set(key, canvas.measureText(letters).width); }
  return widths.get(key);
}

function measure(text, font, size) {
  let sum = 0, last = '';
  for (const c of text) {
    sum += Math.round(units(font, c));
    if (last) sum += Math.round(units(font, last + c) - units(font, last) - units(font, c));
    last = c;
  }
  return (sum / EM) * size;
}

// The site's font under its own name, and the titles heavier: Excalidraw knows
// neither, and has put the letters it needs of Inter into its Nunito.
function inter(svg, elements) {
  const style = svg.querySelector('.style-fonts');
  style.textContent = style.textContent.replace(/font-family: Nunito;/g, 'font-family: Inter; font-weight: 100 900;');
  const lines = [...svg.querySelectorAll('text')];
  for (const e of elements) {
    if (e.type !== 'text') continue;
    for (const line of lines.splice(0, e.text.split('\n').length)) {
      if (e.fontFamily !== FONT.body) continue;
      line.setAttribute('font-family', 'Inter, sans-serif');
      if (e.customData?.weight) line.setAttribute('font-weight', e.customData.weight);
    }
  }
}

const squeezed = (l) => {
  if (!l.points || l.points.length < 3 || l.head === '--' || l.style === 'note') return false;
  const [a, b] = l.points.slice(-2);
  return Math.hypot(a[0] - b[0], a[1] - b[1]) < HEAD - 1;
};

// The boxes that lead to a heading, each with its place in percent of the
// picture. The site lays a link on each: a picture on a page has none itself.
function doors(spec, height) {
  const part = (v, all) => Math.round((v / all) * 1e4) / 100;
  const w = spec.width + 2 * PAD, h = height + 2 * PAD;
  return spec.all.filter((n) => n.to).map((n) => ({ to: n.to, title: n.title, x: part(n.x + PAD, w), y: part(n.y + PAD, h), w: part(n.w, w), h: part(n.h, h) }));
}

export async function prepare(fonts) {
  for (const [font, files] of Object.entries(fonts)) {
    for (const f of files) document.fonts.add(await new FontFace(FAMILIES[font], `url(${f.url})`, f.weight ? { weight: f.weight } : {}).load());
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
      const bent = new Set();
      let spec;
      // Again with more room, where a link turns too near to its arrowhead.
      for (let more = true, tries = 0; more && tries < 3; tries++) {
        spec = read(source, view, art);
        spec.person = icons.user;
        spec.links.forEach((l, i) => { l.bent = bent.has(i); });
        const tools = layout(spec, measure);
        pieces(spec, tools, measure);
        route(spec, tools.label);
        more = false;
        spec.links.forEach((l, i) => { if (!bent.has(i) && squeezed(l)) { bent.add(i); more = true; } });
      }
      ({ alt, words } = spec);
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
        inter(svg, scene.elements);
        const moves = play(spec, theme, PAD);
        const title = document.createElementNS('http://www.w3.org/2000/svg', 'title');
        title.textContent = alt;
        svg.prepend(title);
        svg.setAttribute('role', 'img');
        const to = doors(spec, height);
        if (to.length) title.insertAdjacentHTML('afterend', '<metadata class="doors"></metadata>'), title.nextSibling.textContent = JSON.stringify(to);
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
