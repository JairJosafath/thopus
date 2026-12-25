#!/usr/bin/env node
// Ask the ontology a question. Text in, text out; no picture needed.
const fs=require('fs'),path=require('path');globalThis.window=globalThis;require('vm').runInThisContext(fs.readFileSync(path.join(__dirname,'engine.js'),'utf8'));
const [,,file,cmd,...a]=process.argv,o=JSON.parse(fs.readFileSync(file)),g=Onto.at(o),nm=i=>{const x=g.get(i);return x?.name||(x?.from?`${nm(x.from)} ${Onto.words(x)} ${nm(x.to)}`:x?.text||i)};
const L=l=>`${nm(l.from)} -[${Onto.words(l)}${l.effect?`: ${l.effect}`:''}${l.when?`, only when ${l.when}`:''}]-> ${nm(l.to)}  (${l.id}, ${l.standing})`;
const node=n=>`${n.id} ${n.name} [${n.plane}, ${n.scope}, ${n.standing}]`+['measure','trigger','origin','keep','tech','why','source'].filter(k=>n[k]).map(k=>`; ${k}: ${n[k]}`).join('')+(n.props?`; holds: ${n.props.join(', ')}`:'')+(n.states?`; states: ${n.states.join(' > ')}`:'');
const pin=p=>`${p.id} ${p.kind}${p.answer?' ANSWERED':''}: ${p.text}${p.answer?' => '+p.answer:p.assume?' => assumed for now: '+p.assume:''}${p.source?' ('+p.source+')':''}${p.ok?` | right: ${p.ok} | wrong: ${p.no}`:''}`;
const id=x=>g.get(x)?x:(o.nodes.find(n=>n.name.toLowerCase()===String(x).toLowerCase())||o.nodes.find(n=>n.name.toLowerCase().includes(String(x).toLowerCase()))||{}).id;
const need=x=>{const i=id(x);if(!i){console.error(`Nothing called "${x}". Try: find <word>`);process.exit(1)}return i};
const C={about:()=>`${o.title}\n${o.idea}\nscopes: ${o.scopes.map(s=>s.id+' '+s.name).join('; ')}\n${o.nodes.length} boxes, ${o.links.length} links, ${o.pins.length} rules and questions`,
list:()=>o.nodes.filter(n=>!a[0]||n.plane===a[0]||n.scope===a[0]).map(node).join('\n'),
find:()=>[...o.nodes.filter(n=>JSON.stringify(n).toLowerCase().includes(a.join(' ').toLowerCase())).map(node),...o.pins.filter(p=>p.text.toLowerCase().includes(a.join(' ').toLowerCase())).map(pin)].join('\n')||'nothing',
get:()=>{const i=need(a.join(' ')),x=g.get(i);if(!g.isNode(i)&&!g.isLink(i))return pin(x)+'; about: '+x.about.map(nm).join(', ');if(g.isLink(i))return[L(x),...g.pins(i).map(pin)].join('\n');return[node(x),...g.links(i).map(L),...g.pins(i).map(pin)].join('\n')},
breaks:()=>g.trace(need(a.join(' ')),'breaks').slice(1).map((s,i)=>`step ${i+1}: ${s.map(x=>nm(x.id)).join(', ')}`).join('\n'),
rests:()=>g.trace(need(a.join(' ')),'rests').slice(1).map((s,i)=>`step ${i+1}: ${s.map(x=>nm(x.id)).join(', ')}`).join('\n'),
slice:()=>{const n=+a[a.length-1],b=n?a.slice(0,-1):a,s=g.slice(need(b.join(' ')),n||6000);return[...s.nodes.map(node),...s.links.map(L),...s.pins.map(pin),`left out: ${s.omitted.length}`].join('\n')},
rules:()=>o.pins.map(pin).join('\n'),gaps:()=>g.holes().map(h=>`${h.sort}: ${h.about} ${nm(h.about)}${h.sort==='gap'?' | '+h.text:''}`).join('\n')||'none',
view:()=>{process.env.ONTO=path.resolve(file);const V=require('./diagrams.js')[0].V;const v=V[a[0]];if(!v)return'views: '+Object.keys(V).join(', ');return(a[0]==='law'?v.rows.map(r=>Object.entries(r).map(([k,x])=>`${k}: ${x||'?'}`).join(' | ')).join('\n'):v('LR').split('\nclassDef')[0])+`\ncan't draw: ${v.need.join('; ')||'nothing missing'}\ndecide while building: ${v.later.join('; ')||'nothing'}`}};
const out=C[cmd]?C[cmd]():'commands: about | list [plane or scope] | find <word> | get <name> | breaks <name> | rests <name> | slice <name> [characters] | rules | gaps | view c4|erd|process|states|law|k8s';console.log(out);if(process.env.ASK_LOG)fs.appendFileSync(process.env.ASK_LOG,`${process.env.WHO||'?'}\t${[cmd,...a].join(' ')}\t${out.length}\n`);
