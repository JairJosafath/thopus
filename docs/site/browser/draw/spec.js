// Reads a drawing's source into a tree of nodes, and says what is wrong with
// it in the author's words. docs/dev/drawings.md is the format's page.
import { BARE, ICONS, LEGEND, MOST_WORDS, MOST_WORDS_IN_BOX, ROLES, WIDTH } from './theme.js';

export class Faults extends Error {
  constructor(list) { super(list.join('\n')); this.list = list; }
}

const INNER = ['row', 'column', 'steps', 'layers', 'graph', 'map'];
const SHAPES = ['box', 'group', 'decision', 'pill', 'note', 'text', 'code', 'terminal', 'logo', 'icon'];
const COMMON = ['id', 'role', 'only', 'grow'];
const TAKES = {
  box: ['icon', 'logos', 'text', 'you', 'number', 'to', ...INNER], group: ['icon', 'logos', 'text', 'number', ...INNER],
  decision: [], pill: ['icon'], note: ['about', 'icon'], text: ['size'], code: ['name', 'diff'], terminal: ['name'],
  logo: ['label'], icon: ['label'],
  row: ['gap'], column: ['gap'], layers: [], steps: ['across', 'from', 'gap'], graph: ['flow', 'links', 'gap'], map: ['links'],
};
const TOP = ['alt', 'width', 'draw', 'links', 'phone', 'play', 'legend', 'lit'];
const OF = ['alt', 'of', 'lit', 'below', 'links', 'phone', 'play', 'legend'];

export const slug = (s) => String(s).toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '');
const words = (s) => String(s ?? '').split(/\s+/).filter((w) => /[\p{L}\p{N}]/u.test(w)).length;
const list = (v) => (v == null ? [] : Array.isArray(v) ? v : [v]);

// combine makes one source of a drawing and the one it is "of": that drawing
// again, with the shapes of below under it and the links of both.
export function combine(source, base) {
  if (!base || base.of) throw new Faults([`of names "${source.of}": ${base ? 'it is "of" another one itself, so name that' : 'docs/drawings has no such drawing'}`]);
  const other = Object.keys(source).filter((k) => !OF.includes(k));
  if (other.length) throw new Faults(other.map((k) => `a drawing with "of" takes no "${k}": it takes ${OF.join(', ')}`));
  const { alt, lit, play, legend, phone } = source, below = list(source.below), links = list(source.links);
  const same = typeof base.phone === 'object' && base.phone?.draw ? { ...base.phone, draw: [...list(base.phone.draw), ...below], links: [...list(base.phone.links ?? base.links), ...links], play, lit: true } : base.phone;
  const all = { ...base, alt, lit, play, legend, draw: [...list(base.draw), ...(below.length > 1 ? [{ row: below }] : below)], links: [...list(base.links), ...links], phone: phone ?? same };
  return Object.fromEntries(Object.entries(all).filter(([, v]) => v !== undefined));
}

// read gives {alt, width, root, links, play} for view 'wide' or 'phone'.
export function read(source, view, art) {
  const faults = [];
  const fault = (what) => { if (!faults.includes(what)) faults.push(what); };
  const src = source ?? {};
  for (const k of Object.keys(src)) if (!TOP.includes(k)) fault(`"${k}" is no part of a drawing: it has ${TOP.join(', ')}`);
  const alt = String(src.alt ?? '').replace(/\s+/g, ' ').trim();
  if (words(alt) < 6) fault('alt is missing or too short: say what the drawing shows, for a reader who can\'t see it');
  if (words(alt) > 90) fault(`alt has ${words(alt)} words: 90 at most, or the page should say it`);
  if (!src.draw) throw new Faults([...faults, 'draw is missing: the shapes, from top to bottom']);
  if (src.phone !== undefined && src.phone !== 'wide' && (typeof src.phone !== 'object' || !src.phone)) fault('phone is "wide", or has a draw of its own');
  const own = view === 'phone' && typeof src.phone === 'object' ? src.phone ?? {} : {};
  for (const k of Object.keys(own)) if (!['draw', 'links', 'play', 'lit'].includes(k)) fault(`phone: "${k}" is no part of it: it has draw, links, play`);
  const width = view === 'phone' ? WIDTH.phone : src.width ?? WIDTH.wide;
  if (!(width >= 280 && width <= 1000)) fault(`width is ${width}: from 280 to 1000`);

  const ids = new Map();
  const links = [];
  let count = 0;
  const register = (node, name) => {
    const id = slug(node.id ?? name);
    if (!id) return;
    if (ids.has(id)) {
      if (node.explicit) fault(`two shapes are called "${id}": give one another id`);
      else ids.set(id, null); // a link to it must say which
      return;
    }
    ids.set(id, node);
    node.id = id;
  };

  function shape(raw, parent) {
    if (typeof raw === 'string') raw = { box: raw };
    if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return fault(`${JSON.stringify(raw)} is no shape`), null;
    if (raw.only && !['wide', 'phone'].includes(raw.only)) fault(`only is wide or phone, not "${raw.only}"`);
    if (raw.only && raw.only !== view) return null;
    const type = SHAPES.find((s) => s in raw && !(s === 'text' && Object.keys(raw).some((k) => ['box', 'group'].includes(k)))
      && !(s === 'icon' && Object.keys(raw).some((k) => ['box', 'group', 'pill', 'note'].includes(k))));
    const inner = INNER.filter((k) => k in raw);
    if (!type && !inner.length) return fault(`a shape has none of ${[...SHAPES, ...INNER].join(', ')}: ${JSON.stringify(raw)}`), null;
    if (inner.length > 1) fault(`${JSON.stringify(raw[type] ?? inner)} has ${inner.join(' and ')}: put one in the other`);
    const kind = type ?? inner[0];
    for (const k of Object.keys(raw)) {
      if (k !== kind && !COMMON.includes(k) && !TAKES[kind].includes(k) && !(inner[0] && TAKES[inner[0]].includes(k)))
        fault(raw[k] === null && /\s|[.,]$/.test(k) ? `"${k}" was cut off at a comma: put quotes round a text with a comma in {braces}` : `a ${kind} takes no "${k}": it takes ${[...COMMON, ...TAKES[kind]].join(', ')}`);
    }
    if (raw.role && !ROLES.includes(raw.role)) fault(`no role "${raw.role}": it is one of ${ROLES.join(', ')}`);
    const node = {
      kind, index: count++, parent, explicit: raw.id != null, id: raw.id, own: raw.role ?? null,
      role: raw.role ?? parent?.role ?? 'plain', grow: raw.grow ?? 1, children: [], icons: [], logos: [],
    };
    const title = type && !['code', 'terminal'].includes(type) ? String(raw[type] ?? '') : '';
    if (['box', 'group', 'decision', 'pill', 'note', 'text'].includes(type)) node.title = title;
    const icon = (name, into) => {
      const found = art.find(name, ICONS);
      if (!found) fault(`no icon or logo "${name}": static/logos/logos.yaml and static/icons have them`);
      else if (!into.some((a) => a.key === found.key)) into.push(found);
    };
    if (type === 'logo' || type === 'icon') {
      icon(raw[type], node.icons);
      node.title = raw.label === undefined ? (node.icons[0]?.name ?? '') : String(raw.label ?? '');
    } else for (const i of list(raw.icon)) icon(i, node.icons);
    for (const l of list(raw.logos)) {
      // One is an id, or {id: the name beside it}.
      const [id, label] = typeof l === 'object' && l ? Object.entries(l)[0] : [l];
      const n = node.logos.length;
      icon(id, node.logos);
      if (label && node.logos.length > n) node.logos[n] = { ...node.logos[n], label: String(label) };
    }
    if (['code', 'terminal'].includes(type)) { node.code = String(raw[type]).replace(/\s+$/, ''); node.title = raw.name ? String(raw.name) : ''; }
    if (type !== 'text' && raw.text != null) node.text = (Array.isArray(raw.text) ? raw.text.map((t) => `• ${t}`).join('\n') : String(raw.text)).trim();
    if (raw.you) node.you = String(raw.you).trim();
    if (raw.number != null) node.number = String(raw.number);
    if (raw.to != null) {
      node.to = String(raw.to);
      if (!/^#[^\s#]+$/.test(node.to)) fault(`"${title}" leads to "${node.to}": to is a heading of the page that shows the drawing, such as "#the-install"`);
    }
    node.size = raw.size; node.gap = raw.gap; node.diff = raw.diff;
    // A product that is named gets its logo, unless an icon shows it already.
    const letters = [node.title, node.text, node.you, ...node.logos.map((l) => l.label)].filter(Boolean).join('\n');
    if (!['code', 'terminal'].includes(type)) for (const [wrong, right] of art.wrong(letters)) fault(`write ${right}, not ${wrong}`);
    for (const a of art.named(`${node.title ?? ''}\n${node.text ?? ''}\n${node.you ?? ''}`)) {
      if (['code', 'terminal'].includes(type) || [...node.icons, ...node.logos].some((o) => o.key === a.key)) continue;
      const first = !node.icons.length && (art.named(node.title ?? '').some((o) => o.key === a.key) || ['pill', 'note', 'text'].includes(type));
      (first || ['pill', 'note', 'text', 'logo', 'icon'].includes(type) ? node.icons : node.logos).push(a);
    }
    const n = words(node.text) + words(node.you);
    if (n > MOST_WORDS_IN_BOX) fault(`"${node.title}" has ${n} words below its title: ${MOST_WORDS_IN_BOX} at most`);
    if (type) register(node, node.title || raw.name || type);
    else if (raw.id) register(node, raw.id);
    if (type === 'note' && raw.about) links.push({ from: node.id, to: slug(raw.about), style: 'note', role: node.role });
    if (inner[0]) {
      const child = type ? { kind: inner[0], index: count++, parent: node, role: node.role, grow: 1, children: [], icons: [], logos: [] } : node;
      if (type) node.children.push(child);
      child.gap = raw.gap;
      arrange(child, raw);
    }
    return node;
  }

  function arrange(node, raw) {
    const items = raw[node.kind];
    if (!Array.isArray(items) || !items.length) return fault(`${node.kind} is a list of shapes`);
    // In a bare list the colour comes from the box around it.
    node.children = items.map((i) => shape(i, node)).filter(Boolean);
    const kids = node.children;
    if (node.kind === 'steps') {
      kids.forEach((k, i) => { k.number ??= String(i + (raw.from ?? 1)); });
      for (let i = 1; i < kids.length; i++) links.push({ fromNode: kids[i - 1], toNode: kids[i], style: 'solid' });
      const across = view === 'phone' ? 1 : raw.across ?? kids.length;
      wrap(node, kids, across);
    }
    if (node.kind === 'layers') { node.kind = 'column'; node.gap ??= 8; }
    if (node.kind === 'graph') graph(node, raw, kids);
    if (node.kind === 'map') for (const l of list(raw.links)) { const link = parseLink(l); if (link) links.push(link); }
    if (view === 'phone' && node.kind === 'row' && !own.draw && !fitsPhone(kids)) node.kind = 'column';
  }

  // Lines of n, every second one from right to left, as an ox ploughs.
  function wrap(node, kids, n) {
    if (n >= kids.length) { node.kind = n === 1 ? 'column' : 'row'; return; }
    node.kind = 'column';
    if (n === 1) return;
    node.lines = true;
    node.children = [];
    for (let i = 0; i < kids.length; i += n) {
      const line = kids.slice(i, i + n);
      const row = { kind: 'row', gap: node.gap, index: count++, parent: node, role: node.role, grow: 1, icons: [], logos: [], children: line };
      while (line.length < n) line.push({ kind: 'space', index: count++, parent: row, role: node.role, grow: 1, children: [], icons: [], logos: [] });
      if ((i / n) % 2) line.reverse();
      for (const k of line) k.parent = row;
      node.children.push(row);
    }
  }

  // Ranks of the longest way from a start, without the links that lead back.
  function graph(node, raw, kids) {
    const at = new Map(kids.map((k, i) => [k, i]));
    const edges = [];
    for (const l of list(raw.links)) {
      const link = parseLink(l);
      if (!link) continue;
      links.push(link);
      const a = ids.get(link.from), b = ids.get(link.to);
      if (at.has(a) && at.has(b)) edges.push([at.get(a), at.get(b)]);
    }
    const out = kids.map((_, i) => edges.filter(([a]) => a === i).map(([, b]) => b));
    const state = [], back = new Set(), order = [];
    const visit = (i) => {
      state[i] = 1;
      for (const j of out[i]) { if (state[j] === 1) back.add(`${i},${j}`); else if (!state[j]) visit(j); }
      state[i] = 2; order.unshift(i);
    };
    kids.forEach((_, i) => { if (!state[i]) visit(i); });
    const rank = kids.map(() => 0);
    for (const i of order) for (const j of out[i]) if (!back.has(`${i},${j}`)) rank[j] = Math.max(rank[j], rank[i] + 1);
    const ranks = [];
    kids.forEach((k, i) => (ranks[rank[i]] ??= []).push(i));
    const place = [];
    ranks.forEach((r, n) => {
      if (n) { // under the middle of what leads to it
        const mid = (i) => { const f = edges.filter(([a, b]) => b === i && rank[a] < n).map(([a]) => place[a]); return f.length ? f.reduce((x, y) => x + y) / f.length : r.indexOf(i); };
        const m = new Map(r.map((i) => [i, mid(i)]));
        r.sort((a, b) => m.get(a) - m.get(b) || a - b);
      }
      r.forEach((i, p) => { place[i] = r.length === 1 ? 0.5 : p / (r.length - 1); });
    });
    const flow = raw.flow ?? 'right';
    if (!['right', 'down'].includes(flow)) fault(`flow is right or down, not "${flow}"`);
    const down = view === 'phone' || flow === 'down';
    node.kind = down ? 'column' : 'row';
    node.children = ranks.map((r) => {
      if (r.length === 1) return kids[r[0]];
      const kind = down && !(view === 'phone' && !fitsPhone(r.map((i) => kids[i]), 3)) ? 'row' : 'column';
      const line = { kind, gap: node.gap, index: count++, parent: node, role: node.role, grow: 1, icons: [], logos: [], children: r.map((i) => kids[i]) };
      for (const k of line.children) k.parent = line;
      return line;
    });
  }

  function parseLink(raw) {
    const cut = typeof raw === 'string' ? raw.match(/^(.*?(?:->|--).*?)(?::\s+(.*))?$/) : null;
    const o = typeof raw === 'string' ? { [cut?.[1] ?? raw]: cut?.[2] ?? '' } : { ...raw };
    if (o.only && o.only !== view) return null;
    const key = Object.keys(o).find((k) => /(->|--)/.test(k));
    const m = key?.match(/^(.*?)\s*(<->|->|--)\s*(.*)$/);
    if (!m) return fault(`a link is "from -> to: label", not ${JSON.stringify(raw)}`), null;
    for (const k of Object.keys(o)) if (k !== key && !['style', 'role', 'only'].includes(k)) fault(`a link takes no "${k}": it takes style, role, only`);
    if (o.style && !['solid', 'dashed'].includes(o.style)) fault(`a link's style is solid or dashed, not "${o.style}"`);
    if (o.role && !ROLES.includes(o.role)) fault(`no role "${o.role}": it is one of ${ROLES.join(', ')}`);
    return { from: slug(m[1]), to: slug(m[3]), head: m[2], label: String(o[key] ?? '').trim(), style: o.style ?? 'solid', role: o.role };
  }

  // All is faint but the shapes named, by id or title, what is in them and what
  // is around them.
  function dim(names) {
    const lit = new Set(), named = new Set(), found = new Set();
    (function walk(n, inside) {
      const name = names.find((l) => l && (l === n.id || l === slug(n.title ?? '')));
      if (name) { found.add(name); named.add(n); for (let p = n.parent; p; p = p.parent) lit.add(p); }
      if (name || inside) lit.add(n);
      n.children.forEach((k) => walk(k, name || inside));
    })(root, false);
    // What only a wide screen shows is missed on a phone by no one.
    for (const l of names) if (!found.has(l) && (view === 'wide' || !found.size)) fault(`lit names "${l}", and no shape is called that`);
    (function walk(n) { n.faint = !lit.has(n); n.lit = named.has(n); n.children.forEach(walk); })(root);
    for (const l of links) l.faint = !lit.has(l.fromNode) || !lit.has(l.toNode);
  }

  // One pill for each role that is drawn, in the order of ROLES.
  function legend() {
    const used = new Set();
    (function walk(n) { if (!BARE.includes(n.kind) && !['logo', 'icon', 'text', 'code', 'terminal'].includes(n.kind)) used.add(n.role); if (n.you) used.add('you'); n.children.forEach(walk); })(root);
    const roles = ROLES.filter((r) => LEGEND[r] && used.has(r)), most = view === 'phone' ? 2 : 6;
    for (let i = 0; i < roles.length; i += most) {
      const row = { kind: 'row', gap: 10, tight: true, index: count++, parent: root, role: 'plain', grow: 1, children: [], icons: [], logos: [] };
      row.children = roles.slice(i, i + most).map((r) => ({ kind: 'pill', title: LEGEND[r], index: count++, parent: row, own: r, role: r, grow: 1, children: [], icons: [], logos: [] }));
      root.children.push(row);
    }
  }

  const root = { kind: 'column', index: count++, parent: null, role: 'plain', grow: 1, children: [], icons: [], logos: [] };
  root.children = list(own.draw ?? src.draw).map((r) => shape(r, root)).filter(Boolean);
  for (const l of list(own.links ?? src.links)) { const link = parseLink(l); if (link) links.push(link); }
  for (const l of links) {
    for (const end of ['from', 'to']) {
      if (l[`${end}Node`]) continue;
      const node = ids.get(l[end]);
      if (node === null) fault(`two shapes are called "${l[end]}", so a link must name one: give it an id`);
      else if (!node) fault(`a link names "${l[end]}", and no shape is called that: there are ${[...ids.keys()].join(', ')}`);
      l[`${end}Node`] = node;
    }
    l.icons = l.label ? art.named(l.label).slice(0, 2) : [];
    for (const [wrong, right] of art.wrong(l.label ?? '')) fault(`write ${right}, not ${wrong}`);
    // Two in one map: a straight line, and not a way round.
    l.loose = l.fromNode?.parent?.kind === 'map' && l.fromNode.parent === l.toNode?.parent;
  }
  // An arrangement of its own for a phone has only what its author put there.
  if (src.lit && (!own.draw || own.lit)) dim(list(src.lit).map(slug));
  if (src.legend) legend();
  let total = 0;
  const all = [];
  (function walk(n) {
    all.push(n); total += words(n.title) + n.logos.reduce((a, l) => a + words(l.label), 0) + words(n.text) + words(n.you) + (n.code ? Math.ceil(words(n.code) / 3) : 0);
    n.children.forEach(walk);
  })(root);
  for (const l of links) total += words(l.label);
  if (total > MOST_WORDS) fault(`${total} words: a drawing has ${MOST_WORDS} at most. Say less, or make two`);
  let play = own.play ?? src.play;
  if (play === true) play = links.filter((l) => l.style === 'solid').map((l) => l);
  else if (Array.isArray(play)) {
    play = play.slice(1).map((to, i) => {
      const l = links.find((k) => k.fromNode === ids.get(slug(play[i])) && k.toNode === ids.get(slug(to)));
      if (!l) fault(`play goes from "${play[i]}" to "${to}", and no link does`);
      return l;
    }).filter(Boolean);
  } else play = [];
  if (faults.length) throw new Faults(faults);
  return { alt, width, root, all, links, play, words: total };
}

// Only small things stand side by side on a phone, but in a draw of its own.
function fitsPhone(kids, most = 4) {
  const small = (k) => ['logo', 'icon', 'pill'].includes(k.kind) || (k.kind === 'box' && !k.text && !k.you && !k.children.length && (k.title ?? '').length <= 13 && k.icons.length < 2);
  return kids.length <= most && kids.every(small) && (kids.length < 3 || kids.every((k) => ['logo', 'icon'].includes(k.kind) || (k.title ?? '').length <= 7));
}
