import { describe, expect, it } from 'vitest'
import { demoStory } from '../demo/fixture'
import { loopStages, type LoopItem, type LoopStage, type StageKey } from './loop'
import { PHASES, stageDetail, stageTone, waitingOnPerson } from './loopRail'

const item = (trouble?: boolean): LoopItem => ({
  key: 'k',
  kind: 'Unit',
  name: 'api',
  namespace: 'shop',
  title: 't',
  detail: 'd',
  page: { ns: 'shop', kind: 'Unit', name: 'api' },
  links: [],
  trouble,
})

const stage = (key: StageKey, person: boolean, items: LoopItem[], healthy?: number): LoopStage => ({
  key,
  number: 1,
  short: key,
  label: key,
  about: '',
  person,
  count: items.length,
  items,
  healthy,
})

describe('the rail', () => {
  it('groups the ten stages in Plan, Build and Ship, each once and in the order of the cycle', () => {
    expect(PHASES.map((p) => p.name)).toEqual(['Plan', 'Build', 'Ship'])
    expect(PHASES.flatMap((p) => p.stages)).toEqual(
      loopStages({ problems: [], tasks: [], units: [], crews: [] }).map((s) => s.key),
    )
  })

  // #488: a tile's state, from the stage alone.
  const cases: [string, LoopStage, 'default' | 'person' | 'alert', string | undefined][] = [
    ['an empty agent stage', stage('spec', false, []), 'default', undefined],
    ['a busy agent stage', stage('implement', false, [item(), item()]), 'default', undefined],
    ['an empty review point', stage('specReview', true, []), 'person', undefined],
    ['a review point that waits', stage('productReview', true, [item()]), 'person', 'waits on you'],
    ['Monitor, all healthy', stage('monitor', false, [], 6), 'default', '6 healthy'],
    ['Monitor, none reporting', stage('monitor', false, []), 'default', '0 healthy'],
    ['Monitor, a deploy failing', stage('monitor', false, [item(true)], 5), 'alert', 'failing · 5 healthy'],
  ]
  it.each(cases)('%s', (_, s, tone, detail) => {
    expect(stageTone(s)).toBe(tone)
    expect(stageDetail(s)).toBe(detail)
  })

  it('counts what waits on a person over the two review points', () => {
    const stages = loopStages(demoStory(Date.parse('2026-06-01T12:00:00Z')))
    const want = stages
      .filter((s) => s.key === 'specReview' || s.key === 'productReview')
      .reduce((n, s) => n + s.count, 0)
    expect(waitingOnPerson(stages)).toBe(want)
    expect(waitingOnPerson(stages)).toBeGreaterThan(0)
  })
})
