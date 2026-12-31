// Which changes that wait now would merge by other rules (#994). The page knows less than the operator, so it is
// tried against the rules themselves: `answer` below is internal/model ApprovalFor, and both are held to
// testdata/approval/answers.json (internal/model/approval_ui_test.go).

import { describe, expect, it } from 'vitest'
import type { ApprovalRequirement, ApprovalRule, Crew, Task } from '../k8s/types'
import { followsApp, heldKey, heldLabels, holdsAll, outcomeOf, rulesKey } from './approvalOutlook'
import { matchesPath } from './approvalRules'
import { outcomeBy } from './changeRules'
import answers from './testdata/approval/answers.json'

interface Change {
  files?: string[]
  tooManyFiles?: boolean
  lines?: number
  labels?: string[]
  held?: string[]
  noPersonPut?: Record<string, string>
}
interface Answer {
  require: ApprovalRequirement | ''
  rule: number
  why: string
}
const rank = (r: string) => ['None', 'Reviewer', 'Person'].indexOf(r)
const some = (list: string[]) =>
  list.length > 3 ? `${list.slice(0, 3).join(', ')} and ${list.length - 3} more` : list.join(', ')
const described = (r: ApprovalRule) => {
  const parts = [
    ...(r.paths?.length ? [`paths ${some(r.paths)}`] : []),
    ...(r.labels?.length ? [`labels ${some(r.labels)}`] : []),
    ...(r.changedLinesOver ? [`more than ${r.changedLinesOver} changed lines`] : []),
  ]
  return `(${parts.join('; ') || 'every change'})`
}
const asks = { None: 'asks for no review', Reviewer: 'asks for the reviewer', Person: 'asks for a person' }

/** internal/model ApprovalFor. */
function answer(rules: ApprovalRule[], c: Change): Answer {
  const { files = [], lines = 0, labels = [], held = [], noPersonPut = {} } = c
  if (!rules.length) return { require: '', rule: 0, why: '' }
  const isFor = (r: ApprovalRule) =>
    (!r.labels?.length || r.labels.some((l) => labels.includes(l) || held.includes(l))) &&
    (!r.changedLinesOver || lines > r.changedLinesOver)
  const gone = (r: ApprovalRule) => {
    const l = r.labels?.some((x) => labels.includes(x)) ? undefined : r.labels?.find((x) => held.includes(x))
    return l ? `, as the issue had the label ${l} and no person with write access took it off` : ''
  }
  const said = (r: ApprovalRule, i: number) => `approval rule ${i + 1} ${described(r)} ${asks[r.require]}`
  if (c.tooManyFiles || !files.length) {
    const unlisted = c.tooManyFiles
      ? 'the pull request changes more files than the Git host lists'
      : 'the pull request lists no changed file'
    const i = rules.findIndex((r) => isFor(r) && r.require === 'Person')
    if (i >= 0) return { require: 'Person', rule: i + 1, why: `${said(rules[i], i)}${gone(rules[i])}, and ${unlisted}` }
    return { require: 'Reviewer', rule: 0, why: `${unlisted}, so no approval rule spares it the review` }
  }
  const spares = (r: ApprovalRule) => {
    const l = r.labels!.find((x) => x in noPersonPut)
    if (l === undefined) return 'its label is no longer on the issue'
    return noPersonPut[l]
      ? `the label ${l} spares it nothing, as ${noPersonPut[l]} put it on, not a person with write access`
      : `the label ${l} spares it nothing, as the Git host doesn't say who put it on`
  }
  const need = (file: string): Answer => {
    let out: Answer = { require: 'Reviewer', rule: 0, why: `no approval rule matches ${file}` }
    let found = false
    let spared = ''
    for (const [i, r] of rules.entries()) {
      if (!isFor(r) || (r.paths?.length && !r.paths.some((p) => matchesPath(p, file)))) continue
      if (!found || rank(r.require) > rank(out.require))
        out = {
          require: r.require,
          rule: i + 1,
          why: `${said(r, i)}${r.paths?.length ? ` for ${file}` : ''}${gone(r)}${spared}`,
        }
      if (!r.labels?.length || r.labels.some((l) => labels.includes(l) && !(l in noPersonPut))) return out
      if (!found) spared = `; ${spares(r)}`
      found = true
    }
    if (found && out.require === 'None')
      return { require: 'Reviewer', rule: 0, why: `no other approval rule matches ${file}${spared}` }
    return out
  }
  return files.map(need).reduce((a, b) => (rank(b.require) > rank(a.require) ? b : a))
}

const cases = answers as unknown as {
  name: string
  rules: ApprovalRule[]
  change: Change
  key: string
  seen?: string
  want: Answer
}[]

const seenMessage = (labels: string[]) =>
  `The Crew's approval rules ask for a person for these labels, seen on the issue: ${labels.map((l) => JSON.stringify(l)).join(', ')}`

/** A change that waits, as the operator's status has it. */
function waiting(old: ApprovalRule[], change: Change, raised = false): Task {
  const { require, rule, why } = answer(old, change)
  const held = change.held ?? []
  return {
    metadata: { name: 't', namespace: 'web', labels: { 'factory.thopus.io/crew': 'api' } },
    spec: { kind: 'Implement', issue: 4 },
    status: {
      phase: 'AwaitingApproval',
      approval: raised
        ? {
            require: 'Person',
            reason: 'the reviewer called it',
            rules: rulesKey(old)! + heldKey(held)!,
            raisedByReviewer: true,
          }
        : { require, rule, reason: why, rules: rulesKey(old)! + heldKey(held)! },
      conditions: held.length ? [{ type: 'LabelsAskForPerson', status: 'True', message: seenMessage(held) }] : [],
    },
  } as unknown as Task
}

const deps: ApprovalRule = { paths: ['*package.json'], require: 'Person' }
const risk: ApprovalRule = { labels: ['risk/high'], require: 'Person' }
const big: ApprovalRule = { changedLinesOver: 400, require: 'Person' }
const docs: ApprovalRule = { paths: ['*.md'], require: 'None' }
const all: ApprovalRule = { require: 'Person' }
const four = [deps, risk, big, docs]

describe('the operator’s own answers', () => {
  it.each(cases)('$name', ({ rules, change, key, seen, want }) => {
    expect(rulesKey(rules)! + heldKey(change.held ?? [])!).toBe(key)
    if (seen) expect(heldLabels(waiting(rules, change))).toEqual(change.held)
    if (seen) expect(seenMessage(change.held!)).toBe(seen)
    expect(answer(rules, change)).toEqual(want)
  })
  it('gives no name to rules with a sign that Go writes its own way', () => {
    expect(rulesKey([{ paths: ['a\u00a0b'], require: 'Person' }])).toBeUndefined()
    expect(heldKey(['a\nb'])).toBeUndefined()
  })
})

describe('what a waiting change does by other rules (#994)', () => {
  const file = (f: string, lines = 3) => ({ files: [f], lines })
  const held = { ...file('a.go'), labels: ['risk/high'], held: ['risk/high'] }
  it.each<[string, ApprovalRule[], Change, ApprovalRule[], string]>([
    ['merges once there are no rules', four, held, [], 'merges'],
    ['waits by everything', four, held, [all, ...four], 'waits'],
    ['waits while its rule stays', four, held, [risk], 'waits'],
    ['merges without the label’s rule, as no other can be for it', [risk, docs], held, [docs], 'merges'],
    ['isn’t known where its other files may be dependencies', four, held, [deps, big, docs], 'maybe'],
    ['isn’t known without everything', [all, ...four], file('a.go'), four, 'maybe'],
    ['merges when a big one is left to the reviewer', [risk, big, docs], file('a.go', 500), [risk, docs], 'merges'],
    ['waits by a lower number', [big], file('a.go', 500), [{ ...big, changedLinesOver: 100 }], 'waits'],
    ['isn’t known by a higher number', [big], file('a.go', 500), [{ ...big, changedLinesOver: 800 }], 'maybe'],
    ['waits by a wider rule', [deps], file('api/package.json'), [{ paths: ['*.json'], require: 'Person' }], 'waits'],
    [
      'waits by a rule for that very file',
      [deps],
      file('api/package.json'),
      [{ paths: ['api/'], require: 'Person' }],
      'waits',
    ],
    [
      'isn’t known behind a rule for its files that asks for nobody',
      [deps],
      file('api/package.json'),
      [{ paths: ['api/'], require: 'None' }, deps],
      'maybe',
    ],
    [
      'waits while any rule is for it, with more files than are listed',
      four,
      { tooManyFiles: true, lines: 5 },
      [docs, { paths: ['x'], require: 'Person' }],
      'waits',
    ],
  ])('%s', (_, old, change, next, want) => {
    expect(outcomeOf(waiting(old, change), old, next)).toBe(want)
  })

  it('goes on waiting for what the reviewer said while the rules leave it to the reviewer', () => {
    const task = waiting([risk, docs], file('a.go'), true)
    expect(outcomeOf(task, [risk, docs], [docs])).toBe('waits')
    expect(outcomeOf(task, [risk, docs], [{ require: 'Reviewer' }])).toBe('waits')
    expect(outcomeOf(task, [risk, docs], [{ require: 'None' }])).toBe('maybe')
    expect(outcomeOf(task, [risk, docs], [])).toBe('merges')
  })

  it('says nothing by an answer of other rules', () => {
    const task = waiting([risk], held)
    expect(outcomeOf(task, four, [docs])).toBe('maybe')
    task.status!.approval!.rules = undefined
    expect(outcomeOf(task, [risk], [risk])).toBe('maybe')
  })

  it('is never wrong', () => {
    let seed = 994
    const random = (n: number) => {
      seed = (Math.imul(seed, 1103515245) + 12345) >>> 0
      return (seed >>> 8) % n
    }
    const pick = <T>(list: T[], most: number) => [
      ...new Set(Array.from({ length: random(most + 1) }, () => list[random(list.length)])),
    ]
    const PATHS = ['*.md', 'docs/', 'docs/*', '*package.json', 'api/', '*', 'api/package.json', '*/auth/*']
    const FILES = [
      'README.md',
      'docs/a.md',
      'api/package.json',
      'api/auth/x.go',
      'main.go',
      'web/package.json',
      'docs/x',
    ]
    const LABELS = ['risk/high', 'trivial', 'status/ready']
    const rule = (): ApprovalRule => ({
      ...(random(2) ? { paths: pick(PATHS, 2) } : {}),
      ...(random(3) ? {} : { labels: pick(LABELS, 2) }),
      ...(random(4) ? {} : { changedLinesOver: [10, 100, 400][random(3)] }),
      require: (['Person', 'Person', 'Reviewer', 'None'] as const)[random(4)],
    })
    const counts = { merges: 0, waits: 0, maybe: 0 }
    for (let n = 0; n < 60_000; n++) {
      const old = Array.from({ length: 1 + random(4) }, rule)
      const next = old.filter(() => random(4))
      for (let i = random(3); i > 0; i--) next.splice(random(next.length + 1), 0, rule())
      const on = LABELS.filter(() => !random(3))
      const had = LABELS.filter(() => !random(4))
      // What the operator holds of an issue: the labels its rules ask a person for, on it or taken off by an agent.
      const heldBy = (rules: ApprovalRule[]) =>
        LABELS.filter(
          (l) =>
            !l.startsWith('status/') &&
            (on.includes(l) || had.includes(l)) &&
            rules.some((r) => r.require === 'Person' && r.labels?.includes(l)),
        )
      const change: Change = {
        files: random(8) ? pick(FILES, 3) : [],
        tooManyFiles: !random(10),
        lines: [1, 10, 11, 101, 401][random(5)],
        labels: on,
        noPersonPut: Object.fromEntries(on.filter(() => random(2)).map((l) => [l, 'c4-planner'])),
      }
      const before = answer(old, { ...change, held: heldBy(old) })
      const raised = before.require === 'Reviewer'
      if (before.require === 'None') continue
      const outcome = outcomeOf(waiting(old, { ...change, held: heldBy(old) }, raised), old, next)
      const after = answer(next, { ...change, held: heldBy(next) }).require
      const waits = after === 'Person' || (raised && after === 'Reviewer')
      counts[outcome]++
      if (outcome !== 'maybe' && (outcome === 'waits') !== waits)
        expect.fail(`says ${outcome}: ${JSON.stringify({ old, next, change, before, after })}`)
      // Work that a person started, with other judges than the crew's before the save, after it or both.
      const byHand = [
        [true, false],
        [false, true],
        [true, true],
      ]
      for (const [was, is] of n % 8 ? [] : byHand) {
        const task = waiting(old, { ...change, held: heldBy(old) }, raised)
        const by = task.status!.approval!
        if (was) by.rules = by.rules!.replace(/^([^+]*)/, '$1!0123456789abcdef')
        // The reviewer's word raises nothing where a person is asked for anyway.
        if (was && raised) Object.assign(by, { raisedByReviewer: undefined, reason: 'a person started it' })
        const person = after === 'Person' || (is && after !== 'None') || (!was && raised && after === 'Reviewer')
        const says = outcomeBy(task, { rules: old, person: was }, { rules: next, person: is })
        if (says !== 'maybe' && (says === 'waits') !== person)
          expect.fail(`says ${says}, person ${was} then ${is}: ${JSON.stringify({ old, next, change, before, after })}`)
      }
      if (!raised && holdsAll(old, next) && !waits) expect.fail(`holdsAll: ${JSON.stringify({ old, next, change })}`)
    }
    // It settles most of them: "not known" for all would never be wrong either.
    expect(counts.waits).toBeGreaterThan(counts.maybe)
    expect(counts.merges).toBeGreaterThan(4_000)
    // 60 000 cases take 6 s on a slow machine, over Vitest's 5 s.
  }, 30_000)
})

describe('whose rules a crew has', () => {
  const crew = (approval?: ApprovalRule[], record?: string) =>
    ({
      metadata: { name: 'api', annotations: record && { 'factory.thopus.io/problem-crew-defaults': record } },
      spec: { approval },
    }) as unknown as Crew
  it.each<[string, Crew, string]>([
    ['none', crew(), 'follows'],
    ['the app’s, as recorded', crew(four, JSON.stringify({ approval: rulesKey(four) })), 'follows'],
    ['changed since', crew([docs], JSON.stringify({ approval: rulesKey(four) })), 'own'],
    ['set by hand', crew(four), 'own'],
    ['a record that can’t be read', crew(four, '{'), 'own'],
    ['signs this page can’t name', crew([{ paths: ['a\u00a0'], require: 'None' }], '{"approval":"x"}'), 'unknown'],
  ])('%s', (_, c, want) => expect(followsApp(c)).toBe(want))
})
