// The Unit page's "Start a Benchmark" form, as data (docs/plans/done/harness-choice.md,
// step 11, decision 10): what a person picked and typed, and the Benchmark it
// POSTs. The form shapes what it sends and judges nothing: the Benchmark's
// CRD (and ui/server.mjs's allowlist) refuse a bad one, and the page shows
// their message. Agents are only picked, never made or changed here.

import { GROUP, VERSION, type Benchmark, type Unit } from '../k8s/types'

/** One variant as picked: the Agents by name; an empty reviewer or verifier is unset. */
export interface VariantPick {
  implementer: string
  reviewer: string
  verifier: string
}

/** What the form holds: the variants, the goals as typed, and the numbers as typed. */
export interface BenchmarkFormInput {
  variants: VariantPick[]
  goals: string[]
  repetitions: string
  parallel: string
  budgetUSD: string
}

/** The fewest and most variants and goals a Benchmark takes (its CRD's MinItems and MaxItems). */
export const MIN_VARIANTS = 2
export const MAX_VARIANTS = 4
export const MAX_GOALS = 10

/** A new form: two variants with nothing picked, one empty goal, the CRD's defaults and no budget. */
export function emptyBenchmarkForm(): BenchmarkFormInput {
  const none = { implementer: '', reviewer: '', verifier: '' }
  return { variants: [{ ...none }, { ...none }], goals: [''], repetitions: '3', parallel: '1', budgetUSD: '' }
}

/** A Benchmark before the API server names it; its budget is unset when none was given as a whole number. */
export interface NewBenchmark {
  apiVersion: string
  kind: 'Benchmark'
  metadata: { generateName: string; namespace: string }
  spec: Omit<Benchmark['spec'], 'budgetUSD' | 'scorerRefs'> & { budgetUSD?: number }
}

/**
 * The commit a Benchmark from this Unit's page starts from: main's head as
 * the page read it, the commit of the latest CI result on main
 * (status.checks.commit), when it is a full commit. Unset otherwise (a Unit
 * without a Standard reports no checks): a branch is never a base.
 */
export function benchmarkBase(unit: Unit): string | undefined {
  const commit = unit.status?.checks?.commit
  return commit && /^[0-9a-f]{40}$/.test(commit) ? commit : undefined
}

/**
 * A goal as typed: an issue number (`12` or `#12`) is that issue of the
 * Unit's repository, anything else the goal in plain words, trimmed.
 */
export function parseGoal(text: string): { goal: string } | { issue: number } {
  const trimmed = text.trim()
  const issue = /^#?([1-9][0-9]{0,9})$/.exec(trimmed)
  return issue && Number(issue[1]) <= 2147483647 ? { issue: Number(issue[1]) } : { goal: trimmed }
}

/** A whole number as typed, or undefined for anything else (the field is left out, and the CRD or server says why). */
function wholeNumber(text: string): number | undefined {
  const trimmed = text.trim()
  return /^[0-9]{1,9}$/.test(trimmed) ? Number(trimmed) : undefined
}

/**
 * Each variant's name, from its implementer's name: lowercased, any run of
 * other characters a dash, cut to the CRD's 16 characters, and made unique
 * with a number. A variant with no implementer picked is "variant-N".
 */
export function variantNames(variants: VariantPick[]): string[] {
  const taken = new Set<string>()
  return variants.map((v, i) => {
    const stem =
      v.implementer
        .toLowerCase()
        .replace(/[^a-z0-9]+/g, '-')
        .slice(0, 16)
        .replace(/^-+|-+$/g, '') || `variant-${i + 1}`
    let name = stem
    for (let n = 2; taken.has(name); n++) {
      const suffix = `-${n}`
      name = `${stem.slice(0, 16 - suffix.length).replace(/-+$/, '')}${suffix}`
    }
    taken.add(name)
    return name
  })
}

/**
 * The Benchmark to POST: the Unit, the base, the goals given (blank ones
 * dropped), each variant named after its implementer with its reviewer and
 * verifier where picked, and the numbers that are whole numbers. A budget
 * that isn't one is left out, and the server refuses the Benchmark for it.
 * Named by the API server after the Unit.
 */
export function benchmarkManifest(
  namespace: string,
  unit: string,
  base: string,
  input: BenchmarkFormInput,
): NewBenchmark {
  const names = variantNames(input.variants)
  const ref = (name: string) => (name ? { name } : undefined)
  const spec: NewBenchmark['spec'] = {
    unitRef: { name: unit },
    base,
    goals: input.goals.filter((g) => g.trim() !== '').map(parseGoal),
    variants: input.variants.map((v, i) => {
      const variant: NewBenchmark['spec']['variants'][number] = {
        name: names[i],
        implementerRef: { name: v.implementer },
      }
      const reviewer = ref(v.reviewer)
      const verifier = ref(v.verifier)
      if (reviewer) variant.reviewerRef = reviewer
      if (verifier) variant.verifierRef = verifier
      return variant
    }),
  }
  const repetitions = wholeNumber(input.repetitions)
  const parallel = wholeNumber(input.parallel)
  const budget = wholeNumber(input.budgetUSD)
  if (repetitions !== undefined) spec.repetitions = repetitions
  if (parallel !== undefined) spec.parallel = parallel
  if (budget !== undefined) spec.budgetUSD = budget
  return {
    apiVersion: `${GROUP}/${VERSION}`,
    kind: 'Benchmark',
    metadata: { generateName: `${unit}-`, namespace },
    spec,
  }
}
