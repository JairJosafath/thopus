// The demo's fake API with two more typed apps: what the explorer's tests and
// pictures run on (#818). "whole-shop" has three hundred boxes; "fact-checker"
// is the ontology engine's own example of thirty, the one that the prototype's
// pictures show. The app of six is the demo's own gift-cards.

import { readFileSync } from 'node:fs'
import { explorerFixture } from '../src/demo/explorerFixture.ts'
import { fixtureApi } from './fixture.mjs'

export const COMMIT = '5f0c2a9be1d74c3a8f6e0b7d9a1c4e2f3b5d6a78'

const EXAMPLES = new URL('../../internal/ontology/testdata/', import.meta.url)

/** The engine's example as the Problem's status and its Units have it. */
export function factChecker() {
  const read = (dir) => JSON.parse(readFileSync(new URL(`${dir}/fact-checker.json`, EXAMPLES), 'utf8'))
  const { nodes, links, pins, scopes } = read('examples')
  const slug = (text) =>
    text
      .toLowerCase()
      .replace(/[^a-z0-9]+/g, '-')
      .replace(/^-|-$/g, '')
  const said = read('gaps').filter((g) => g.sort !== 'reality')
  const gapsOf = (id) =>
    said.filter((g) => g.about === id).map((g) => ({ key: g.sort === 'question' ? 'answer' : 'said', text: g.text }))
  const CORE = { why: 'goal', who: 'actor', happens: 'action', exists: 'thing' }
  const KIND = { goal: 'Goal', actor: 'Role', action: 'Step', thing: 'Record' }
  const byId = new Map(nodes.map((n) => [n.id, n]))
  const name = (id) => slug(byId.get(id).name)
  const scope = new Map(scopes.map((s) => [s.id, slug(s.name)]))
  // What a part does and keeps is said by what it does and keeps.
  const TURNED = { performs: 'performed by', owns: 'kept by' }
  const all = links.map((l) =>
    TURNED[l.kind] ? { ...l, from: l.to, to: l.from, as: TURNED[l.kind] } : { ...l, as: l.kind },
  )
  const items = nodes
    .filter((n) => CORE[n.plane])
    .map((n) => {
      const gaps = gapsOf(n.id)
      return {
        kind: KIND[CORE[n.plane]],
        name: name(n.id),
        core: CORE[n.plane],
        scope: scope.get(n.scope),
        standing: n.standing,
        links: all
          .filter((l) => l.from === n.id)
          .map((l) => ({
            to: name(l.to),
            as: l.as,
            when: l.when,
            effect: l.effect,
            standing: l.standing,
            ...(l.as === 'relates' ? { verb: l.verb, affects: 'from' } : {}),
          })),
        ...(gaps.length ? { gaps } : {}),
      }
    })
  for (const p of pins) {
    const gaps = gapsOf(p.id)
    items.push({
      kind: p.kind === 'rule' ? 'Rule' : 'Question',
      name: `${p.kind}-${p.id.slice(2)}`,
      core: p.kind,
      standing: 'stated',
      about: p.about.filter((id) => byId.has(id)).map(name),
      ...(gaps.length ? { gaps } : {}),
    })
  }
  const units = nodes
    .filter((n) => n.plane === 'build')
    .map((n) => ({
      name: name(n.id),
      uses: all.filter((l) => l.from === n.id && l.as === 'uses').map((l) => name(l.to)),
    }))
  return { items, units }
}

export function explorerApi(now) {
  const apps = [
    { name: 'whole-shop', displayName: 'The whole shop', idea: 'Everything the shop does.', ...explorerFixture(300) },
    {
      name: 'fact-checker',
      displayName: 'Real-time fact checker',
      idea: 'Checks what is said in a video while someone watches it.',
      ...factChecker(),
    },
  ]
  return fixtureApi(now, (data) => {
    if (!data.units) return
    const like = data.units.find((u) => u.metadata.name === 'gift-cards-api')
    const problem = data.problems.find((p) => p.metadata.name === 'gift-cards')
    for (const { name, displayName, idea, items, units } of apps) {
      data.problems.push({
        ...problem,
        metadata: { ...problem.metadata, name, uid: name },
        spec: { displayName, idea },
        status: {
          ...problem.status,
          created: [],
          conditions: [],
          context: items,
          contextFiles: items.length,
          contextSeen: [],
        },
      })
      for (const u of units)
        data.units.push({
          ...like,
          metadata: { ...like.metadata, name: u.name, uid: u.name },
          spec: {
            ...like.spec,
            displayName: undefined,
            problemRef: { name },
            uses: u.uses.map((unit) => ({ unit })),
          },
        })
    }
  })
}
