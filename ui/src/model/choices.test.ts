import { describe, expect, it } from 'vitest'
import type { Bundle, CatalogEntry, Unit } from '../k8s/types'
import { bundleEntries, bundleTypes, choicesOf } from './choices'

function unit(spec: Partial<Unit['spec']>, status?: Unit['status']): Unit {
  return {
    apiVersion: 'factory.thopus.io/v1beta1',
    kind: 'Unit',
    metadata: { name: 'c', namespace: 'ns' },
    spec: { problemRef: { name: 's' }, type: 'service', gitProviderRef: { name: 'g' }, ...spec },
    status,
  }
}

function entry(name: string, supportedTypes: CatalogEntry['spec']['supportedTypes']): CatalogEntry {
  return {
    apiVersion: 'factory.thopus.io/v1beta1',
    kind: 'Compute',
    metadata: { name, namespace: 'ns' },
    spec: { supportedTypes, template: { url: 'https://example.com/t.git', ref: 'v1' } },
  }
}

function bundle(spec: Bundle['spec']): Bundle {
  return { apiVersion: 'factory.thopus.io/v1beta1', kind: 'Bundle', metadata: { name: 'b', namespace: 'ns' }, spec }
}

describe('choicesOf', () => {
  it('reads the spec refs of a Unit that named its sides', () => {
    const c = unit({
      frameworkRef: { name: 'fw' },
      standardRef: { name: 'std' },
      computeRef: { name: 'small' },
      deploymentRef: { name: 'k8s' },
    })
    expect(choicesOf(c)).toEqual({ framework: 'fw', standard: 'std', compute: 'small', deployment: 'k8s' })
  })

  it('reads status.bundle of a bundled Unit, and only the bundle before its expansion', () => {
    expect(choicesOf(unit({ bundleRef: { name: 'b' } }))).toEqual({ bundle: 'b' })
    const c = unit(
      { bundleRef: { name: 'b' } },
      { bundle: { name: 'b', framework: 'fw', standard: 'std', compute: 'small' } },
    )
    expect(choicesOf(c)).toEqual({ bundle: 'b', framework: 'fw', standard: 'std', compute: 'small' })
  })
})

describe('bundleTypes', () => {
  const catalog = {
    frameworks: [entry('fw', ['service', 'worker', 'job'])],
    standards: [entry('std', ['worker', 'service'])],
    computes: [entry('small', ['service', 'worker', 'static-site'])],
    deployments: [entry('k8s', ['service'])],
  }

  it('is the first entry’s types that every other entry lists, in the first entry’s order', () => {
    const b = bundle({
      frameworkRef: { name: 'fw' },
      standardRef: { name: 'std' },
      computeRef: { name: 'small' },
    })
    expect(bundleTypes(b, catalog)).toEqual(['service', 'worker'])
    expect(bundleTypes(bundle({ ...b.spec, deploymentRef: { name: 'k8s' } }), catalog)).toEqual(['service'])
  })

  it('is none when the entries share no type, or one is not in the catalog', () => {
    expect(bundleTypes(bundle({ frameworkRef: { name: 'fw' }, computeRef: { name: 'static' } }), catalog)).toEqual([])
    expect(bundleTypes(bundle({ frameworkRef: { name: 'missing' } }), catalog)).toEqual([])
    const only = { ...catalog, standards: [entry('std', ['static-site'])] }
    expect(bundleTypes(bundle({ frameworkRef: { name: 'fw' }, standardRef: { name: 'std' } }), only)).toEqual([])
  })

  it('names each entry with its catalog entry, or without one when the catalog lacks it', () => {
    const b = bundle({ frameworkRef: { name: 'fw' }, standardRef: { name: 'gone' } })
    expect(bundleEntries(b, catalog).map((e) => [e.side, e.name, e.entry?.metadata.name])).toEqual([
      ['framework', 'fw', 'fw'],
      ['standard', 'gone', undefined],
    ])
  })
})
