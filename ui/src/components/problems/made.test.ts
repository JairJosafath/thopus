import { describe, expect, it } from 'vitest'
import type { Problem, Unit } from '../../k8s/types'
import { madeBy, madeSummary } from './made'

const problem: Problem = {
  metadata: { name: 'shop', namespace: 'ns' },
  spec: { idea: 'A shop' },
  status: {
    created: [
      { kind: 'Unit', name: 'api' },
      { kind: 'Crew', name: 'api' },
      { kind: 'Unit', name: 'gone' },
    ],
  },
}
const unit = (name: string, problemRef?: string): Unit =>
  ({ metadata: { name, namespace: 'ns' }, spec: { problemRef: problemRef ? { name: problemRef } : undefined } }) as Unit

// #489: the Problem page's What it made.
describe('what a Problem made', () => {
  it('lists its own Units first, then what else its rounds made, each once', () => {
    const made = madeBy(problem, [unit('web', 'shop'), unit('api', 'shop'), unit('other', 'blog')])
    expect(made.map((m) => `${m.kind}/${m.name}`)).toEqual(['Unit/web', 'Unit/api', 'Crew/api', 'Unit/gone'])
    expect(made[0].unit?.metadata.name).toBe('web')
    expect(made[3].unit).toBeUndefined()
  })

  it.each([
    [[], ''],
    [[{ kind: 'Unit', name: 'a' }], '1 Unit'],
    [
      [
        { kind: 'Unit', name: 'a' },
        { kind: 'Crew', name: 'a' },
        { kind: 'Unit', name: 'b' },
      ],
      '2 Units · 1 Crew',
    ],
  ])('sums up %j as %j', (rows, want) => {
    expect(madeSummary(rows)).toBe(want)
  })
})
