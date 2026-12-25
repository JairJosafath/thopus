// A tiny ontology engine: plain data in, plain answers out. No page, no network.
// Reader: get, find, trace, slice, diff, plan, look, holes. Steerer: apply.
(root => {
const PLANES = [['why', 'Why'], ['who', 'Who'], ['happens', 'What happens'], ['exists', 'What exists'], ['build', 'What we build']];
// The grammar. from/to: planes. hit: which way a change travels ('to' = from changes, so to is affected).
const KINDS = {
  'wants':      {from: 'who',     to: 'why',     hit: 'to',   back: 'wanted by',    group: 'purpose'},
  'does':       {from: 'who',     to: 'happens', hit: 'to',   back: 'done by',      group: 'work'},
  'performs':   {from: 'build',   to: 'happens', hit: 'to',   back: 'performed by', group: 'work', skips: true},
  'serves':     {from: 'happens', to: 'why',     hit: 'to',   back: 'served by',    group: 'purpose'},
  'reads':      {from: 'happens', to: 'exists',  hit: 'from', back: 'read by',      group: 'reads'},
  'changes':    {from: 'happens', to: 'exists',  hit: 'to',   back: 'changed by',   group: 'changes'},
  'owns':       {from: 'build',   to: 'exists',  hit: 'from', back: 'kept by',      group: 'structure'},
  'tells':      {from: 'happens', to: 'who',     hit: 'to',   back: 'told by',      group: 'work'},
  'influences': {from: 'why',     to: 'why',     hit: 'to',   back: 'influenced by', group: 'purpose'},
  'leads to':   {from: 'happens', to: 'happens', hit: 'to',   back: 'follows',      group: 'work'},
  'relates':    {from: 'exists',  to: 'exists',  hit: 'from', back: 'related from', group: 'structure'},
  'uses':       {from: 'build',   to: 'build',   hit: 'from', back: 'used by',      group: 'structure'}
};
// Changing the first means the second must be looked at again, though it may not break.
const AGAIN = {serves: ['to', 'from'], performs: ['to', 'from']};
const hash = x => { let h = 5381; for (const c of JSON.stringify(x)) h = (h * 33 ^ c.charCodeAt(0)) >>> 0; return h.toString(36); };
const clone = x => JSON.parse(JSON.stringify(x));
const words = l => l.kind === 'relates' ? l.verb || 'relates to' : l.kind;

function check(o) { // is this a well-formed ontology? returns errors a person or an agent can act on
  const e = [], ids = new Set(), N = {};
  if (!o || !Array.isArray(o.nodes) || !Array.isArray(o.links)) return ['Needs "nodes" and "links", both lists.'];
  const planes = PLANES.map(p => p[0]);
  for (const n of o.nodes) {
    if (!n.id || !n.name) e.push(`A node is missing its id or name: ${JSON.stringify(n).slice(0, 80)}`);
    if (ids.has(n.id)) e.push(`"${n.id}" is used twice. Ids must be unique.`);
    if (!planes.includes(n.plane)) e.push(`"${n.id}" is on plane "${n.plane}". Use one of: ${planes.join(', ')}.`);
    ids.add(n.id); N[n.id] = n;
  }
  for (const l of o.links) {
    const k = KINDS[l.kind];
    if (!l.id || ids.has(l.id)) e.push(`Link "${l.id}" needs an id of its own.`);
    ids.add(l.id);
    if (!k) { e.push(`Link "${l.id}" has kind "${l.kind}". Use one of: ${Object.keys(KINDS).join(', ')}.`); continue; }
    for (const end of ['from', 'to']) {
      if (!N[l[end]]) e.push(`Link "${l.id}" points ${end} "${l[end]}", which doesn't exist.`);
      else if (N[l[end]].plane !== k[end]) e.push(`Link "${l.id}": "${l.kind}" must go ${end} a node on "${k[end]}", but "${l[end]}" is on "${N[l[end]].plane}".`);
    }
  }
  return e;
}

function at(o, rev = 1) { // one immutable version
  o = clone(o); o.pins ||= []; o.facts ||= []; o.scopes ||= [];
  if (!o.scopes.length) { o.scopes = [{id: 'all', name: 'Everything'}]; }
  for (const n of o.nodes) if (!o.scopes.some(s => s.id === n.scope)) n.scope = o.scopes[0].id;
  const N = new Map(o.nodes.map(n => [n.id, n])), L = new Map(o.links.map(l => [l.id, l])), P = new Map(o.pins.map(p => [p.id, p]));
  const touching = new Map(o.nodes.map(n => [n.id, []]));
  for (const l of o.links) { touching.get(l.from).push(l); if (l.to !== l.from) touching.get(l.to).push(l); }
  const g = {
    rev, id: hash([o.nodes, o.links, o.pins]), data: o,
    get: id => N.get(id) || L.get(id) || P.get(id),
    isLink: id => L.has(id), isNode: id => N.has(id),
    links: id => touching.get(id) || [],
    pins: id => o.pins.filter(p => (p.about || []).includes(id)),
    find: (test = () => true) => [...o.nodes, ...o.links].filter(test),
    crosses: l => N.get(l.from).plane !== N.get(l.to).plane,
    // What a link shows in one context at one moment. Presence is computed, never stored.
    look(id, {where = 'live', when = 99} = {}) {
      const seen = o.facts.filter(f => f.about === id && f.where === where && f.at <= when).sort((a, b) => a.at - b.at);
      const f = seen[seen.length - 1];
      return {presence: f ? f.seen : 'planned', value: f?.value || '', because: f?.because || '', since: f?.at, history: seen};
    },
    // breaks: what is affected if this changes. rests: what it depends on.
    // how: 'breaks' (may stop working) or 'again' (must be looked at again). only: conditions on the way, so 'maybe'.
    trace(from, dir = 'breaks', depth = 9) {
      const pin = P.get(from), start = {id: from, via: null, parent: null, how: 'start', only: []}, done = new Set([from]);
      const steps = [[start]];
      if (pin) { const first = []; for (const a of pin.about || []) for (const id of L.has(a) ? [L.get(a).from, L.get(a).to] : [a]) if (N.has(id) && !done.has(id)) { done.add(id); first.push({id, via: null, parent: from, how: 'again', only: []}); } if (dir !== 'breaks') return steps; steps.push(first); }
      for (let d = steps.length - 1; d < depth; d++) {
        const next = [], add = (s, l, id, how) => { if (!done.has(id)) { done.add(id); next.push({id, via: l.id, parent: s.id, how, only: l.when ? [...s.only, l.when] : s.only}); } };
        for (const s of steps[d]) for (const l of touching.get(s.id) || []) {
          const hitTo = (l.depends ? (l.depends === 'from' ? 'to' : 'from') : KINDS[l.kind].hit) === 'to', a = hitTo ? l.from : l.to, b = hitTo ? l.to : l.from;
          if (dir !== 'breaks') { if (b === s.id) add(s, l, a, 'rests'); continue; }
          if (a === s.id) add(s, l, b, 'breaks');
          const k = AGAIN[l.kind]; if (k && l[k[0]] === s.id && s.how !== 'breaks') add(s, l, l[k[1]], 'again');
        }
        if (!next.length) break; steps.push(next);
      }
      return steps;
    },
    path(a, b) {
      const prev = new Map([[a, null]]), q = [a];
      while (q.length) { const x = q.shift(); if (x === b) break;
        for (const l of touching.get(x) || []) { const y = l.from === x ? l.to : l.from; if (!prev.has(y)) { prev.set(y, {x, l: l.id}); q.push(y); } } }
      if (!prev.has(b)) return null;
      const nodes = [b], links = []; for (let c = prev.get(b); c; c = prev.get(c.x)) { nodes.unshift(c.x); links.unshift(c.l); }
      return {nodes, links};
    },
    // What one agent needs for one part, nearest first, within a budget of characters. Says what it left out.
    slice(around, budget = 6000) {
      const own = g.links(around).filter(l => ['performs', 'owns'].includes(l.kind) && l.from === around).map(l => l.to), need = new Set([around, ...own]);
      const beside = g.links(around).map(l => l.from === around ? l.to : l.from);
      const near = [around, ...own, ...beside, ...g.trace(around, 'rests').slice(1).flat().map(s => s.id), ...g.trace(around, 'breaks').slice(1).flat().map(s => s.id)];
      const order = [...new Set(near)], out = {for: around, rev, nodes: [], links: [], pins: [], omitted: []}, inn = new Set(); let size = 80;
      for (const id of order) {
        const n = N.get(id), ls = g.links(id).filter(l => inn.has(l.from === id ? l.to : l.from) || l.from === l.to), ps = g.pins(id).filter(p => !out.pins.includes(p));
        const cost = JSON.stringify([n, ls, ps]).length;
        if (size + cost > budget && !need.has(id)) { out.omitted.push(id); continue; }
        size += cost; inn.add(id); out.nodes.push(n); out.links.push(...ls); out.pins.push(...ps);
      }
      for (const l of out.links) for (const p of g.pins(l.id)) if (!out.pins.includes(p)) { out.pins.push(p); size += JSON.stringify(p).length; }
      out.over = size > budget; // what the part itself does and keeps is never dropped: a bigger budget is needed
      return out;
    },
    holes(ctx) {
      const h = [], add = (about, text, sort) => h.push({id: sort + ':' + about, about, text, sort});
      const ls = (id, kind, end) => g.links(id).filter(l => l.kind === kind && l[end] === id);
      const settled = id => N.get(id)?.origin === 'outside' || g.pins(id).some(p => p.kind === 'question' && p.closes);
      for (const n of o.nodes) {
        if (settled(n.id)) continue;
        if (n.plane === 'why') { if (!ls(n.id, 'serves', 'to').some(l => l.sign !== 'hurts')) add(n.id, 'Nothing we do serves this goal', 'gap'); if (!n.measure) add(n.id, 'No way to tell when this goal is reached', 'gap'); if (!ls(n.id, 'wants', 'to').length) add(n.id, 'Nobody wants this goal', 'gap'); }
        if (n.plane === 'who' && !g.links(n.id).length) add(n.id, 'Connected to nothing', 'gap');
        if (n.plane === 'happens') {
          if (!n.nature && !ls(n.id, 'does', 'to').length && !ls(n.id, 'performs', 'to').length) add(n.id, 'Nobody does this, and no part performs it', 'gap');
          if (!n.trigger && !ls(n.id, 'leads to', 'to').length) add(n.id, 'Nothing starts this', 'gap');
          if (!ls(n.id, 'changes', 'from').length && !ls(n.id, 'tells', 'from').length) add(n.id, 'Changes nothing and tells nobody', 'gap');
          const leads = new Set([n.id]); for (const x of leads) for (const l of ls(x, 'leads to', 'from')) leads.add(l.to);
          if (!n.nature && ![...leads].some(x => ls(x, 'serves', 'from').some(l => l.sign !== 'hurts'))) add(n.id, 'Serves no goal, and leads to nothing that does', 'gap');
        }
        if (n.plane === 'exists') {
          const ch = ls(n.id, 'changes', 'to');
          if (n.origin !== 'given' && !ch.length) add(n.id, 'Nothing ever makes or changes this', 'gap');
          if (n.origin !== 'given' && !ls(n.id, 'owns', 'to').length) add(n.id, 'No part keeps this', 'gap');
          if (ls(n.id, 'owns', 'to').length > 1) add(n.id, 'Kept by more than one part', 'gap');
          const reached = ch.flatMap(l => (l.effect || '').toLowerCase().split('>').slice(-1)[0].split(/,|\/| or | and /).map(x => x.trim()));
          (n.states || []).slice(1).filter(s => !reached.includes(s.toLowerCase())).forEach(s => add(n.id, `Nothing brings it to "${s}"`, 'gap'));
        }
        if (n.plane === 'build') {
          const acts = ls(n.id, 'performs', 'from'); if (!acts.length) add(n.id, 'This part performs nothing', 'gap');
          for (const a of acts) for (const c of ls(a.to, 'changes', 'from')) { const own = ls(c.to, 'owns', 'to')[0]; if (own && own.from !== n.id && !g.links(n.id).some(l => l.kind === 'uses' && (l.to === own.from || l.from === own.from))) add(c.id, `${n.name} changes data kept by ${N.get(own.from).name}, with no link between them`, 'gap'); }
        }
      }
      for (const p of o.pins) { if (p.kind === 'question' && !p.answer) add(p.id, p.text, 'question'); if (p.kind === 'rule' && !(p.ok && p.no)) add(p.id, 'Rule without an example that passes and one that fails', 'gap'); }
      if (ctx) for (const l of o.links) { const s = g.look(l.id, ctx).presence; if (s === 'missing') add(l.id, 'Planned, but not seen running', 'reality'); if (s === 'unexpected') add(l.id, 'Behaves differently from the plan', 'reality'); }
      const seen = new Set(); return h.filter(x => { const k = x.about + x.text; if (seen.has(k)) return false; seen.add(k); return true; });
    },
    diff(older) {
      const out = [], A = new Map([...older.data.nodes, ...older.data.links, ...older.data.pins].map(x => [x.id, x])), B = new Map([...o.nodes, ...o.links, ...o.pins].map(x => [x.id, x]));
      for (const [id, x] of B) if (!A.has(id)) out.push({id, how: 'added'}); else if (JSON.stringify(A.get(id)) !== JSON.stringify(x)) out.push({id, how: 'changed', fields: Object.keys({...x, ...A.get(id)}).filter(k => JSON.stringify(x[k]) !== JSON.stringify(A.get(id)[k]))});
      for (const id of A.keys()) if (!B.has(id)) out.push({id, how: 'removed'});
      return out;
    },
    // A dry run. Anyone may ask "what if"; nothing is written.
    plan(ops) {
      const d = clone(o), wrong = []; const all = () => [...d.nodes, ...d.links, ...d.pins];
      for (const op of ops) {
        if (op.op === 'add node') d.nodes.push(clone(op.node));
        else if (op.op === 'add link') d.links.push(clone(op.link));
        else if (op.op === 'add pin') d.pins.push(clone(op.pin));
        else if (op.op === 'set') { const x = all().find(x => x.id === op.id); if (!x) { wrong.push(`"${op.id}" doesn't exist, so it can't be changed.`); continue; } x[op.field] = op.value; if (['kind', 'from', 'to'].includes(op.field)) d.facts = d.facts.filter(f => f.about !== op.id); }
        else if (op.op !== 'remove') wrong.push(`"${op.op}" isn't something you can do. Use: add node, add link, add pin, set, remove.`);
        else {
          if (!all().some(x => x.id === op.id)) { wrong.push(`"${op.id}" doesn't exist, so it can't be removed.`); continue; }
          const gone = new Set([op.id, ...d.links.filter(l => l.from === op.id || l.to === op.id).map(l => l.id)]);
          d.nodes = d.nodes.filter(n => !gone.has(n.id)); d.links = d.links.filter(l => !gone.has(l.id));
          d.pins = d.pins.filter(p => !gone.has(p.id)).map(p => ({...p, about: (p.about || []).filter(a => !gone.has(a))})).filter(p => p.about.length || !p.about); d.facts = d.facts.filter(f => !gone.has(f.about));
        }
      }
      const errors = [...wrong, ...check(d)]; if (errors.length) return {errors, ops, base: g.id};
      const next = at(d, rev + 1), before = new Set(g.holes().map(x => x.about + x.text)), after = new Set(next.holes().map(x => x.about + x.text)), diff = next.diff(g);
      const touched = new Set(diff.filter(x => x.how !== 'added').flatMap(x => { const y = g.get(x.id); return g.isLink(x.id) ? [y.from, y.to] : [x.id]; }).concat(diff.filter(x => x.how === 'added' && next.isLink(x.id)).flatMap(x => [next.get(x.id).from, next.get(x.id).to])));
      const affected = new Set([...touched].filter(id => next.isNode(id)).flatMap(id => next.trace(id, 'breaks', 2).flat().map(s => s.id)));
      return {errors: [], ops, base: g.id, next, diff, affected: [...affected], newHoles: next.holes().filter(x => !before.has(x.about + x.text)), closed: g.holes().filter(x => !after.has(x.about + x.text))};
    }
  };
  return g;
}
// The only way to write. Refuses a plan made on another version.
function steerer(first) {
  let head = first; const log = [{rev: first.rev, why: 'First version', graph: first}];
  return {head: () => head, log: () => log, apply(plan, why) { if (plan.errors.length) throw Error(plan.errors[0]); if (plan.base !== head.id) throw Error('The ontology moved on. Plan again.'); head = plan.next; log.push({rev: head.rev, why, graph: head}); return head; }};
}
root.Onto = {PLANES, KINDS, check, at, steerer, words};
})(typeof window === 'undefined' ? globalThis : window);
