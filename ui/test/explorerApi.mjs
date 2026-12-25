// The demo's fake API with a second typed app, "whole-shop", of three hundred
// boxes: what the explorer's tests and pictures run on (#818). The app of six
// is the demo's own gift-cards.

import { explorerFixture } from '../src/demo/explorerFixture.ts'
import { fixtureApi } from './fixture.mjs'

export const COMMIT = '5f0c2a9be1d74c3a8f6e0b7d9a1c4e2f3b5d6a78'

export function explorerApi(now) {
  const { items, units } = explorerFixture(300)
  return fixtureApi(now, (data) => {
    if (!data.units) return
    const like = data.units.find((u) => u.metadata.name === 'gift-cards-api')
    const problem = data.problems.find((p) => p.metadata.name === 'gift-cards')
    data.problems.push({
      ...problem,
      metadata: { ...problem.metadata, name: 'whole-shop', uid: 'whole-shop' },
      spec: { displayName: 'The whole shop', idea: 'Everything the shop does.' },
      status: { ...problem.status, created: [], conditions: [], context: items, contextFiles: items.length },
    })
    for (const u of units)
      data.units.push({
        ...like,
        metadata: { ...like.metadata, name: u.name, uid: u.name },
        spec: {
          ...like.spec,
          displayName: undefined,
          problemRef: { name: 'whole-shop' },
          uses: u.uses.map((unit) => ({ unit })),
        },
      })
  })
}
