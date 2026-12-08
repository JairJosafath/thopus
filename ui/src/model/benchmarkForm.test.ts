import { describe, expect, it } from 'vitest'
import type { Unit } from '../k8s/types'
import {
  benchmarkBase,
  benchmarkManifest,
  emptyBenchmarkForm,
  parseGoal,
  variantNames,
  type BenchmarkFormInput,
} from './benchmarkForm'
import fixtureYAML from '../../../test/e2e/testdata/ui-benchmark.yaml?raw'

const commit = '0123456789abcdef0123456789abcdef01234567'
const unit = (checks?: { commit?: string }): Unit => ({
  metadata: { name: 'orders-api', namespace: 'webshop' },
  spec: { problemRef: { name: 'webshop-core' }, type: 'service', gitProviderRef: { name: 'gitea' } },
  status: { checks },
})
const pick = (implementer: string, reviewer = '', verifier = '') => ({ implementer, reviewer, verifier })

// The form as a person fills it in on the demo's Unit: a default and a lean
// Claude Code, a goal in words and an issue. test/e2e/testdata/ui-benchmark.yaml
// holds what it makes, and make validate-yaml holds that against the CRD.
const filled: BenchmarkFormInput = {
  variants: [pick('claude'), pick('claude-lean', 'reviewer-lean', 'verifier')],
  goals: ['  Add pagination to GET /orders  ', '', '#12'],
  repetitions: '3',
  parallel: '2',
  budgetUSD: '20',
}

describe('the Start a Benchmark form’s model (#559)', () => {
  it('starts with two empty variants, one goal, the CRD’s defaults and no budget', () => {
    expect(emptyBenchmarkForm()).toEqual({
      variants: [pick(''), pick('')],
      goals: [''],
      repetitions: '3',
      parallel: '1',
      budgetUSD: '',
    })
  })

  it('takes main’s head as the page read it for the base, and never a branch', () => {
    expect(benchmarkBase(unit({ commit }))).toBe(commit)
    expect(benchmarkBase(unit({ commit: 'main' }))).toBeUndefined()
    expect(benchmarkBase(unit({ commit: commit.slice(0, 12) }))).toBeUndefined()
    expect(benchmarkBase(unit({ commit: commit.toUpperCase() }))).toBeUndefined()
    expect(benchmarkBase(unit())).toBeUndefined()
  })

  it('reads an issue number as the issue, and anything else as a goal in words', () => {
    expect(parseGoal('12')).toEqual({ issue: 12 })
    expect(parseGoal(' #7 ')).toEqual({ issue: 7 })
    expect(parseGoal('#0')).toEqual({ goal: '#0' })
    expect(parseGoal('#12 and #13')).toEqual({ goal: '#12 and #13' })
    expect(parseGoal('99999999999')).toEqual({ goal: '99999999999' })
    expect(parseGoal('  Add paging\n')).toEqual({ goal: 'Add paging' })
  })

  it('names each variant after its implementer, as the CRD allows, once each', () => {
    expect(variantNames([pick('claude'), pick('codex')])).toEqual(['claude', 'codex'])
    expect(variantNames([pick('claude'), pick('claude'), pick('claude')])).toEqual(['claude', 'claude-2', 'claude-3'])
    expect(variantNames([pick(''), pick('Claude.Lean')])).toEqual(['variant-1', 'claude-lean'])
    const long = variantNames([pick('a-very-long-agent-name-indeed'), pick('a-very-long-agent-name-indeed')])
    expect(long).toEqual(['a-very-long-agen', 'a-very-long-ag-2'])
    for (const name of long) expect(name).toMatch(/^[a-z0-9]([a-z0-9-]{0,14}[a-z0-9])?$/)
  })

  it('makes the Benchmark of the Unit, the base, the goals given and the variants picked', () => {
    const bench = benchmarkManifest('webshop', 'orders-api', commit, filled)
    const fixture = JSON.parse(fixtureYAML.replace(/^#.*\n/gm, ''))
    expect({ ...bench, metadata: { name: 'orders-api-b4n7q', namespace: 'webshop' } }).toEqual(fixture)
    expect(bench.metadata).toEqual({ generateName: 'orders-api-', namespace: 'webshop' })
  })

  it('leaves out what isn’t a whole number, so the server or the CRD refuses it, and judges nothing else', () => {
    const bench = benchmarkManifest('webshop', 'orders-api', commit, {
      ...filled,
      goals: ['', ' '],
      repetitions: 'three',
      parallel: '',
      budgetUSD: '2.5',
    })
    expect(bench.spec.goals).toEqual([])
    expect(bench.spec).not.toHaveProperty('repetitions')
    expect(bench.spec).not.toHaveProperty('parallel')
    expect(bench.spec).not.toHaveProperty('budgetUSD')
    // An unpicked implementer goes as it is, for the CRD to refuse.
    const unpicked = benchmarkManifest('webshop', 'orders-api', commit, { ...filled, variants: [pick(''), pick('')] })
    expect(unpicked.spec.variants).toEqual([
      { name: 'variant-1', implementerRef: { name: '' } },
      { name: 'variant-2', implementerRef: { name: '' } },
    ])
  })
})
