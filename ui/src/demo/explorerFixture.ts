// Two contexts for the explorer (#818), one of six boxes and one of three
// hundred: what its tests and pictures are made on. The six are the demo's gift
// cards; the three hundred are a shop as it could grow, in six scopes, written by a rule
// so that it is the same every time.

import type { ProblemContextItem } from '../k8s/types'

export interface ExplorerFixture {
  items: ProblemContextItem[]
  units: { name: string; uses: string[] }[]
}

/** The demo's gift cards: a goal, a customer, two things that happen, a card, and the part that keeps it. */
export const GIFT_CARDS: ExplorerFixture = {
  items: [
    {
      kind: 'Goal',
      name: 'give-the-right-gift',
      core: 'goal',
      standing: 'stated',
      gaps: [{ key: 'measure', text: 'No way to tell when this goal is reached' }],
    },
    {
      kind: 'Customer',
      name: 'customer',
      core: 'actor',
      standing: 'stated',
      links: [
        { to: 'give-the-right-gift', as: 'wants' },
        { to: 'buy-a-gift-card', as: 'does' },
        { to: 'pay-with-a-gift-card', as: 'does' },
      ],
    },
    {
      kind: 'Step',
      name: 'buy-a-gift-card',
      core: 'action',
      standing: 'stated',
      links: [
        { to: 'gift-card', as: 'changes', effect: 'makes it' },
        { to: 'give-the-right-gift', as: 'serves' },
        { to: 'gift-cards-api', as: 'performed by' },
        { to: 'pay-with-a-gift-card', as: 'leads to' },
      ],
    },
    {
      kind: 'Step',
      name: 'pay-with-a-gift-card',
      core: 'action',
      standing: 'assumed',
      links: [
        { to: 'gift-card', as: 'changes', effect: 'lowers its balance' },
        { to: 'gift-cards-api', as: 'performed by' },
      ],
      gaps: [{ key: 'failure', text: 'Nobody said what happens when it fails' }],
    },
    {
      kind: 'Record',
      name: 'gift-card',
      core: 'thing',
      standing: 'checked',
      links: [{ to: 'gift-cards-api', as: 'kept by' }],
    },
    {
      kind: 'Rule',
      name: 'never-below-zero',
      core: 'rule',
      standing: 'stated',
      about: ['pay-with-a-gift-card/changes/gift-card'],
    },
    {
      kind: 'Question',
      name: 'how-long-is-a-card-valid',
      core: 'question',
      standing: 'stated',
      about: ['gift-card'],
    },
  ],
  units: [{ name: 'gift-cards-api', uses: [] }],
}

const SCOPES = ['catalog', 'ordering', 'payments', 'shipping', 'returns', 'support']
/** Per scope: 5 goals, 6 actors, 18 actions, 16 things and 5 Units are 50. */
const EACH = { goal: 5, actor: 6, action: 18, thing: 16, unit: 5 }
const VERBS = ['add', 'check', 'send', 'approve', 'cancel', 'print', 'count', 'close', 'merge']
const NOUNS = ['order', 'price', 'label', 'photo', 'receipt', 'address', 'refund', 'stock-level']

function growing(): ExplorerFixture {
  const items: ProblemContextItem[] = []
  const units: ExplorerFixture['units'] = []
  // Told apart by how sure they are, as a real one is: most stated, some assumed, a few checked.
  const standing = (i: number) => (i % 7 === 3 ? 'checked' : i % 4 === 1 ? 'assumed' : 'stated')
  const name = (scope: string, core: keyof typeof EACH, i: number): string => {
    const nth = i % EACH[core]
    const noun = NOUNS[nth % NOUNS.length]
    switch (core) {
      case 'goal':
        return `${scope}-${['is-quick', 'costs-little', 'is-never-wrong', 'can-be-undone', 'explains-itself'][nth]}`
      case 'actor':
        return `${scope}-${['customer', 'manager', 'clerk', 'auditor', 'partner', 'night-shift'][nth]}`
      case 'action':
        return `${VERBS[nth % VERBS.length]}-${nth < VERBS.length ? 'one' : 'every'}-${scope}-${noun}`
      case 'thing':
        return `${scope}-${noun}${nth < NOUNS.length ? '' : '-history'}`
      case 'unit':
        return `${scope}-${['api', 'web', 'jobs', 'store', 'mail'][nth]}`
    }
  }
  SCOPES.forEach((scope, s) => {
    const next = SCOPES[(s + 1) % SCOPES.length]
    for (let i = 0; i < EACH.goal; i++)
      items.push({
        kind: 'Goal',
        name: name(scope, 'goal', i),
        core: 'goal',
        scope,
        standing: standing(i + s),
        ...(i === 1 ? { gaps: [{ key: 'measure', text: 'No way to tell when this goal is reached' }] } : {}),
      })
    for (let i = 0; i < EACH.actor; i++)
      items.push({
        kind: 'Role',
        name: name(scope, 'actor', i),
        core: 'actor',
        scope,
        standing: standing(i + s),
        links: [
          { to: name(scope, 'goal', i), as: 'wants' },
          { to: name(scope, 'action', i * 3), as: 'does' },
        ],
      })
    for (let i = 0; i < EACH.action; i++)
      items.push({
        kind: 'Step',
        name: name(scope, 'action', i),
        core: 'action',
        scope,
        standing: standing(i + s),
        links: [
          { to: name(scope, 'thing', i), as: 'changes', effect: 'updates it' },
          { to: name(scope, 'unit', i), as: 'performed by' },
          ...(i % 3 === 0 ? [{ to: name(scope, 'goal', i), as: 'serves' }] : []),
          // Now and then something of the next scope, as things are.
          ...(i % 6 === 5 ? [{ to: name(next, 'thing', i), as: 'reads' }] : []),
          ...(i % 5 === 4 ? [{ to: name(scope, 'action', i + 1), as: 'leads to' }] : []),
        ],
        ...(i % 9 === 4 ? { gaps: [{ key: 'failure', text: 'Nobody said what happens when it fails' }] } : {}),
      })
    for (let i = 0; i < EACH.thing; i++)
      items.push({
        kind: 'Record',
        name: name(scope, 'thing', i),
        core: 'thing',
        scope,
        standing: standing(i + s),
        links: [{ to: name(scope, 'unit', i), as: 'kept by' }],
      })
    for (let i = 0; i < EACH.unit; i++)
      units.push({ name: name(scope, 'unit', i), uses: i ? [name(scope, 'unit', 0)] : [name(next, 'unit', 0)] })
  })
  return { items, units }
}

export function explorerFixture(boxes: 6 | 300): ExplorerFixture {
  return boxes === 6 ? GIFT_CARDS : growing()
}
