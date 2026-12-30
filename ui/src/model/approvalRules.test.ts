import { describe, expect, it } from 'vitest'
import type { ApprovalRule, Unit } from '../k8s/types'
import {
  addRule,
  changeRule,
  coversPaths,
  dependencyFiles,
  forWords,
  hiddenBy,
  missingFiles,
  ownRules,
  putBefore,
  readRule,
  SWITCHES,
  switchesIn,
  textOf,
  turnOff,
  turnOn,
  type SwitchKey,
} from './approvalRules'

const PY = ['*pyproject.toml', '*uv.lock']
const deps: ApprovalRule = { paths: PY, require: 'Person' }
const risk: ApprovalRule = { labels: ['risk/high'], require: 'Person' }
const big: ApprovalRule = { changedLinesOver: 400, require: 'Person' }
const docs: ApprovalRule = { paths: ['*.md'], require: 'None' }
const all: ApprovalRule = { require: 'Person' }
const mine: ApprovalRule = { paths: ['*migrations/*'], require: 'Person' }
const lax: ApprovalRule = { paths: ['*examples/*'], require: 'Reviewer' }
const four = [deps, risk, big, docs]
const unit = (name: string, framework?: string) =>
  ({ metadata: { name }, spec: { frameworkRef: framework && { name: framework } } }) as unknown as Unit
const press = (rules: ApprovalRule[], ...keys: SwitchKey[]) =>
  keys.reduce((list, key) => turnOn(list, key, [], PY), rules)

describe('the switches (#994)', () => {
  it('make the four rules of the guide from four clicks', () => {
    expect(press([], 'dependencies', 'risk', 'lines', 'docs')).toEqual(four)
    expect(Object.keys(switchesIn(four))).toEqual(['dependencies', 'risk', 'lines', 'docs'])
    expect(ownRules(four)).toEqual([])
  })
  it('put documentation last, and what waits before it, in whatever order they are pressed', () => {
    expect(press([], 'docs', 'lines', 'risk', 'dependencies').at(-1)).toEqual(docs)
    expect(press([docs, mine], 'risk')).toEqual([risk, docs, mine])
  })
  it('put everything first, with the others kept under it, and take it alone away again', () => {
    const on = press(four, 'everything')
    expect(on).toEqual([all, ...four])
    expect(Object.keys(switchesIn(on))).toEqual(SWITCHES)
    expect(turnOff(on, 'everything')).toEqual(four)
    expect(press([all], 'dependencies')).toEqual([all, deps])
  })
  it('give a rule back in its old place when it is turned off and on', () => {
    const was = [mine, docs, { ...big, changedLinesOver: 90 }, lax, risk]
    for (const key of ['docs', 'lines', 'risk'] as const) {
      const back = turnOn(turnOff(was, key), key, was, PY)
      expect(back).toEqual(was)
      back.forEach((r, i) => expect(r).toBe(was[i]))
    }
  })
  it('give it back behind what was added for a person meanwhile', () => {
    expect(turnOn(turnOn([], 'risk', [docs], PY), 'docs', [docs], PY)).toEqual([risk, docs])
    expect(turnOn([risk, lax], 'docs', [lax, docs], PY)).toEqual([risk, lax, docs])
    expect(turnOn([docs], 'risk', [risk], PY)).toEqual([risk, docs])
  })
  it.each<[string, ApprovalRule[], SwitchKey[]]>([
    ['every other change, after one that asks for less', [docs, all], ['docs']],
    ['a file more', [{ paths: [...PY, 'x'], require: 'Person' }], []],
    ['a label more', [{ labels: ['risk/high', 'x'], require: 'Person' }], []],
    ['another field', [{ ...big, labels: ['x'] }], []],
    [
      'another answer',
      [
        { ...risk, require: 'Reviewer' },
        { paths: ['*.md'], require: 'Reviewer' },
      ],
      [],
    ],
    ['a second one of a kind', [big, { ...big, changedLinesOver: 900 }], ['lines']],
  ])('leave to one’s own rules: %s', (_, rules, want) => {
    expect(Object.keys(switchesIn(rules))).toEqual(want)
    expect(ownRules(rules)).toHaveLength(rules.length - want.length)
  })
})

describe('the files with dependencies', () => {
  it('are those of the app’s parts, or all there are while it has none', () => {
    expect(dependencyFiles([unit('api', 'python-fastapi'), unit('site', 'hello-html')])).toEqual({
      files: PY,
      unknown: [],
    })
    expect(dependencyFiles([unit('f', 'aws-lambda-py')]).files).toEqual(['*package.json', '*package-lock.json', ...PY])
    expect(dependencyFiles([]).files).toHaveLength(6)
  })
  it('say which part this page doesn’t know', () => {
    expect(dependencyFiles([unit('api', 'go-chi'), unit('old')])).toEqual({ files: [], unknown: ['api', 'old'] })
  })
  it('miss some after a part of another kind', () => {
    expect(missingFiles(four, [...PY, '*go.mod'])).toEqual(['*go.mod'])
    expect(missingFiles([risk], PY)).toEqual([])
  })
})

describe('a rule of one’s own', () => {
  it('goes before what asks for less', () => {
    expect(addRule(four, mine)).toEqual([deps, risk, big, mine, docs])
    expect(addRule(four, lax)).toEqual([deps, risk, big, lax, docs])
    expect(addRule([lax], docs)).toEqual([lax, docs])
  })
  it('stays where it is when it is changed, unless it asks something else', () => {
    const rules = [lax, mine, docs]
    expect(changeRule(rules, 1, { ...mine })).toBe(rules)
    expect(changeRule(rules, 1, { ...mine, changedLinesOver: 5 })[1].changedLinesOver).toBe(5)
    expect(changeRule(rules, 0, { ...lax, require: 'Person' })).toEqual([mine, { ...lax, require: 'Person' }, docs])
    expect(changeRule(rules, 1, { ...mine, require: 'None' }).at(-1)).toEqual({ ...mine, require: 'None' })
  })
  it('keeps what its form didn’t touch, to the byte', () => {
    const odd: ApprovalRule = { paths: [' a ', 'b, c'], labels: ['x '], changedLinesOver: 7, require: 'Person' }
    const read = readRule({ ...textOf(odd), lines: '8' }, odd)
    expect(JSON.stringify(read)).toBe(JSON.stringify({ rule: { ...odd, changedLinesOver: 8 } }))
  })
  it('is read a line at a time', () => {
    expect(readRule({ paths: ' src/ \n\nsrc/\n*.sql', labels: '', lines: '', require: 'Person' })).toEqual({
      rule: { paths: ['src/', '*.sql'], require: 'Person' },
    })
    expect(readRule({ paths: '', labels: '', lines: '', require: 'None' }, mine)).toEqual({ rule: { require: 'None' } })
  })
  it.each([
    ['paths', '/src'],
    ['paths', 'x'.repeat(257)],
    ['paths', Array.from({ length: 17 }, (_, i) => `f${i}`).join('\n')],
    ['labels', 'x'.repeat(101)],
    ['lines', '0'],
    ['lines', '4.5'],
    ['lines', '-3'],
    ['lines', '1e3'],
    ['lines', '99999999999'],
  ])('is refused for its %s: %.20s', (field, value) => {
    const read = readRule({ paths: '', labels: '', lines: '', require: 'Person', [field]: value })
    expect(Object.keys('faults' in read ? read.faults : {})).toEqual([field])
  })
  it('reads in words', () => {
    expect([deps, risk, big, all, { ...mine, labels: ['a', 'b'], changedLinesOver: 9 }].map(forWords)).toEqual([
      '*pyproject.toml or *uv.lock',
      'A change with the label risk/high',
      'A change of more than 400 lines',
      'Every change',
      '*migrations/*, in a change of more than 9 lines with the label a or b',
    ])
  })
})

describe('a rule that an earlier one hides', () => {
  const at = (...rules: ApprovalRule[]) => hiddenBy(rules, rules.length - 1)
  it.each<[string, ApprovalRule[], ReturnType<typeof hiddenBy>]>([
    ['nothing in the guide’s order', four, undefined],
    ['the same files', [docs, { paths: ['docs/a.md'], require: 'Person' }], { by: 0, whole: true }],
    ['every file', [{ require: 'Reviewer' }, risk], { by: 0, whole: true }],
    ['some of its files', [docs, risk], { by: 0, whole: false }],
    ['a folder with such files in it', [docs, { paths: ['docs/'], require: 'Person' }], { by: 0, whole: false }],
    ['no file of both', [docs, { paths: ['*.sql'], require: 'Person' }], undefined],
    ['only big changes', [{ ...lax, paths: undefined, changedLinesOver: 9 }, mine], { by: 0, whole: false }],
    ['a label that an agent may have put on', [{ labels: ['x'], require: 'None' }, mine], { by: 0, whole: false }],
    ['a rule that asks no less', [risk, lax], undefined],
  ])('%s', (_, rules, want) => expect(at(...rules)).toEqual(want))
  it('counts once it is put before it', () => {
    expect(putBefore([docs, lax, risk], 2, 0)).toEqual([risk, docs, lax])
  })
  it('never says that a pattern takes all of another when it doesn’t', () => {
    expect(coversPaths(['docs/'], ['docs/*'])).toBe(true)
    expect(coversPaths(['docs/*.md'], ['docs/'])).toBe(false)
    expect(coversPaths(['*a*'], ['*b*'])).toBe(false)
    expect(coversPaths(['x'], [])).toBe(false)
  })
})
