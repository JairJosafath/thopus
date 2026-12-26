#!/usr/bin/env node
// Research for #802, not product code: runs the prototype engine over the five
// domain files, first as it is, then with the decisions of ../five-domains.md.
// The engine is not in this branch. Get it, then run (Node, no packages):
//   git fetch origin claude/practical-mendel-fvfm2i
//   git show 69493c1:docs/ontology-research/prototype/engine.js > /tmp/engine.js
//   node docs/plans/done/ontology/domains/check.js /tmp/engine.js [breaks <file> <id>]
const fs = require('fs'), path = require('path'), vm = require('vm');
const [, , engine, cmd, only, start] = process.argv;
if (!engine) { console.error('usage: check.js <engine.js> [breaks <file> <id>]'); process.exit(2); }
vm.runInThisContext(fs.readFileSync(engine, 'utf8'));
const {check, at, KINDS} = globalThis.Onto, asItIs = Object.keys(KINDS);
const clone = x => JSON.parse(JSON.stringify(x));

// Decisions: the kinds that are added, and `relates` between who and exists.
// An end with two planes gets one entry per pair, as the prototype knows one plane per end.
const ADDED = {
  'agrees to': [['who', 'happens', 'to']],
  'must not see': [['who', 'exists', 'from']],
  'acts for': [['who', 'who', 'to']],
  'computed from': [['exists', 'exists', 'from'], ['exists', 'who', 'from'], ['who', 'exists', 'from'], ['who', 'who', 'from']],
  'relates': [['who', 'who', 'from'], ['who', 'exists', 'from']],
};
const decide = () => { for (const [k, ends] of Object.entries(ADDED)) for (const [from, to, hit] of ends) KINDS[`${k} (${from}, ${to})`] = {from, to, hit, back: k, group: 'added'}; };
function translate(o) { // the file as it is written, in words the prototype can run
  o = clone(o);
  const plane = Object.fromEntries(o.nodes.map(n => [n.id, n.plane]));
  for (const l of o.links) {
    const k = `${l.kind} (${plane[l.from]}, ${plane[l.to]})`;
    if (KINDS[k]) l.kind = k;
    if (l.affects) l.depends = l.affects === 'to' ? 'from' : 'to';
  }
  for (const n of o.nodes) if (n.origin === 'computed') n.origin = 'given'; // nobody makes it, no part keeps it
  return o;
}

function extra(o, g) { // what the decisions let the engine check
  const errors = [], gaps = [], N = Object.fromEntries(o.nodes.map(n => [n.id, n])), ids = new Set([...o.nodes, ...o.links, ...o.pins].map(x => x.id));
  const of = (kind, end, id) => o.links.filter(l => l.kind === kind && l[end] === id);
  for (const n of o.nodes.filter(n => n.origin === 'computed')) {
    if (!n.how) errors.push(`${n.id} is computed but doesn't say how`);
    if (!of('computed from', 'from', n.id).length) errors.push(`${n.id} is computed from nothing`);
    if (of('changes', 'to', n.id).length || of('owns', 'to', n.id).length) errors.push(`${n.id} is computed, so nothing may change or keep it`);
  }
  for (const l of o.links) {
    if (l.kind === 'computed from') {
      if (N[l.from].origin !== 'computed') errors.push(`${l.id}: ${l.from} is not marked computed`);
      if (l.from !== l.to && !g.trace(l.to).flat().some(s => s.id === l.from)) errors.push(`${l.id}: a change of ${l.to} doesn't reach ${l.from}`);
      const seen = new Set(), walk = id => of('computed from', 'from', id).some(x => x.to !== x.from && (x.to === l.from || (!seen.has(x.to) && seen.add(x.to) && walk(x.to))));
      if (walk(l.from)) errors.push(`${l.from} is computed from itself, through other things`);
    }
    if (l.kind === 'relates' && !(l.verb && ['from', 'to'].includes(l.affects))) errors.push(`${l.id}: relates needs a verb and which end it affects`);
    if (l.kind === 'must not see') // can this actor get at the thing through something they do or are told?
      for (const a of of('reads', 'to', l.to).map(x => x.from)) {
        const reached = [...of('does', 'to', a).map(x => x.from), ...of('tells', 'from', a).map(x => x.to)];
        if (reached.includes(l.from) && !o.pins.some(p => p.about.includes(l.id) && p.about.includes(a))) gaps.push(`${N[l.from].name} must not see ${N[l.to].name}, but "${N[a].name}" can show it: no rule or question is about both`);
      }
  }
  for (const p of o.pins) for (const a of p.about) if (!ids.has(a)) errors.push(`${p.id} is about "${a}", which doesn't exist`);
  for (const f of o.facts.filter(f => f.seen === 'unplanned')) if (!f.say || !f.near?.length || f.near.some(id => !ids.has(id))) errors.push(`an unplanned fact needs "say", and "near" with ids that exist`);
  const isNew = id => { const x = o.links.find(l => l.id === id) || N[id]; return x && ((x.kind && (!asItIs.includes(x.kind) || (x.kind === 'relates' && N[x.from].plane === 'who'))) || ['computed', 'world'].includes(x.origin) || x.must || x.time); };
  for (const s of o.sentences) {
    for (const id of s.held) if (!ids.has(id)) errors.push(`${s.id} is held by "${id}", which doesn't exist`);
    if (!s.held.length && !s.left) errors.push(`${s.id} is held by nothing and doesn't say why`);
    if (!!s.needed !== s.held.some(isNew)) errors.push(`${s.id}: "needed" doesn't match what holds it`);
  }
  return {errors, gaps};
}

const files = fs.readdirSync(__dirname).filter(f => f.endsWith('.json')).map(f => [f, JSON.parse(fs.readFileSync(path.join(__dirname, f)))]);
const before = files.map(([, o]) => {
  const refused = check(o), bad = new Set(refused.map(e => e.match(/^Link "([^"]+)"/)?.[1]));
  const holes = at({...clone(o), links: o.links.filter(l => !bad.has(l.id))}).holes().filter(h => h.sort === 'gap');
  const false_ = holes.filter(h => ['computed', 'world'].includes(o.nodes.find(n => n.id === h.about)?.origin) && /ever makes|No part keeps/.test(h.text));
  return {refused: bad.size, gaps: holes.length, untrue: false_.length};
});
decide();
if (cmd === 'breaks') {
  const g = at(translate(files.find(([f]) => f.startsWith(only))[1]));
  g.trace(start).slice(1).forEach((s, i) => console.log(`step ${i + 1}: ${s.map(x => g.get(x.id).name + (x.how === 'again' ? ' (look again)' : '') + (x.only.length ? ` (only when ${x.only.join('; ')})` : '')).join(', ')}`));
  process.exit(0);
}
let failed = false;
console.log('| File | Boxes, links | Sentences | Prototype as it is: links refused | gaps, of them untrue | With the decisions: links refused | gaps | Questions | Unplanned |\n| --- | --- | --- | --- | --- | --- | --- | --- | --- |');
const detail = files.map(([f, o], i) => {
  const t = translate(o), refused = check(t), g = refused.length ? null : at(t), x = g ? extra(o, g) : {errors: [], gaps: []};
  const holes = g ? g.holes() : [], world = new Set(o.nodes.filter(n => n.origin === 'world').map(n => n.id));
  const ruled = id => o.pins.some(p => p.kind === 'rule' && p.about.includes(id)); // a rule can hold a goal up too
  const gaps = [...holes.filter(h => h.sort === 'gap' && !(world.has(h.about) && h.text === 'No part keeps this') && !(h.text === 'Nothing we do serves this goal' && ruled(h.about))).map(h => `${g.get(h.about).name || h.about}: ${h.text}`), ...x.gaps];
  const b = before[i], odd = o.facts.filter(f => f.seen === 'unplanned');
  console.log(`| ${f} | ${o.nodes.length}, ${o.links.length} | ${o.sentences.length} | ${b.refused} | ${b.gaps}, ${b.untrue} | ${refused.length} | ${gaps.length} | ${holes.filter(h => h.sort === 'question').length} | ${odd.length} |`);
  if (refused.length || x.errors.length) failed = true;
  return [f, ...refused.map(e => `  refused: ${e}`), ...x.errors.map(e => `  error: ${e}`), ...gaps.map(e => `  gap: ${e}`), ...odd.map(e => `  seen, not planned: ${e.say}`)].join('\n');
});
console.log('\n' + detail.join('\n'));
process.exit(failed ? 1 : 0);
