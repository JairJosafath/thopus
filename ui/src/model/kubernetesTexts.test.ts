// Kubernetes only in Advanced, in the texts of src/ (#932,
// docs/plans/settings-in-the-ui.md): a text with kubectl, helm or a manifest is
// on one of the two lists below or fails. test/words.e2e.mjs reads the pages
// themselves, with Advanced mode off.
//
// The lists have the texts and no counts, so they merge by themselves: two pull
// requests that each take one out take out their own lines. When git finds a
// conflict here, keep the lines that both sides still have, and run this test.

import ts from 'typescript'
import { describe, expect, it } from 'vitest'

/** The texts that only Advanced shows, by file of src/. "…" is where the code fills something in. */
const ADVANCED: Record<string, string[]> = {
  'components/objects/CrewPage.tsx': [
    'To take one, add it to this Crew’s spec.schedules under its name, with the time zone its cron is read in (kubectl edit crew … -n …).',
  ],
  'components/problems/ProblemSettings.tsx': ['); until then, set them on the Problem with kubectl.'],
  'components/problems/RequestButtons.tsx': ['with kubectl.'],
  'model/decisions.ts': [
    `kubectl -n … patch problem … --type merge -p '{"spec":{"templateAnswer":{"digest":"…","answer":"Yes"}}}'`,
    "kubectl -n … patch problem … --type merge -p '…'",
    'kubectl -n … annotate unit … factory.thopus.io/retry=$(date +%s) --overwrite',
    'kubectl -n … annotate crew … factory.thopus.io/rerun-release=$(date +%s) --overwrite',
  ],
  'model/deploys.ts': ["kubectl -n … patch unit … --type=json -p '…'"],
  'model/lifecycle.ts': [
    'kubectl -n … annotate units.factory.thopus.io … factory.thopus.io/retry=$(date +%s) --overwrite',
    'kubectl -n … annotate unit … factory.thopus.io/standard-take=…',
    'kubectl -n … annotate unit … factory.thopus.io/standard-keep=…',
    'kubectl -n … annotate crews.factory.thopus.io … factory.thopus.io/rerun-release=$(date +%s) --overwrite',
    `kubectl -n … patch crews.factory.thopus.io … --type merge -p '{"spec":{"paused":false}}'`,
  ],
}

/** The texts that everyone still sees. Take them out; never add one. */
const EVERYONE: Record<string, string[]> = {
  // With actions on.
  'components/objects/BenchmarkForm.tsx': ['; make or change an Agent with kubectl.'],
  // On a task whose handoffs only its events have.
  'components/objects/TaskPage.tsx': [
    'kubectl -n … get events --field-selector involvedObject.kind=Task,involvedObject.name=…,reason=SessionHandedOff',
  ],
  // Where it is done, on the decision about a fence that couldn't be checked.
  'model/decisions.ts': ['In your cluster, with kubectl'],
}

const KUBERNETES = /\b(?:kubectl|helm)\b|^\s*(?:- )?apiVersion:/m

const FILES = import.meta.glob<string>(['../**/*.{ts,tsx}', '!../**/*.test.{ts,tsx}'], {
  query: '?raw',
  import: 'default',
  eager: true,
})

/** The path in src/ of a file as import.meta.glob names it from here. */
const inSrc = (path: string) => (path.startsWith('../') ? path.slice(3) : path.replace('./', 'model/'))

/** The texts of a source that say it, in order: strings, templates and JSX, never a comment. */
function textsIn(path: string, source: string): string[] {
  if (!KUBERNETES.test(source) && !source.includes('apiVersion:')) return []
  const found: string[] = []
  const add = (text: string) => {
    if (KUBERNETES.test(text)) found.push(text.replace(/\s+/g, ' ').trim())
  }
  const visit = (node: ts.Node) => {
    if (ts.isTemplateExpression(node))
      add([node.head.text, ...node.templateSpans.map((span) => span.literal.text)].join('…'))
    else if (ts.isStringLiteralLike(node) || ts.isJsxText(node)) add(node.text)
    ts.forEachChild(node, visit)
  }
  visit(ts.createSourceFile(path, source, ts.ScriptTarget.Latest, false))
  return found
}

/** What is wrong between the sources and the lists, each with what to do. */
function problems(sources: Record<string, string>, ...lists: Record<string, string[]>[]): string[] {
  const wrong: string[] = []
  for (const path of new Set([sources, ...lists].flatMap(Object.keys))) {
    const left = lists.flatMap((list) => list[path] ?? [])
    for (const text of textsIn(path, sources[path] ?? '')) {
      const at = left.indexOf(text)
      if (at >= 0) left.splice(at, 1)
      else
        wrong.push(
          `src/${path} says "${text}": give the person a button, a link or "Sign in" instead. ` +
            `If only Advanced shows it, add it to ADVANCED in src/model/kubernetesTexts.test.ts.`,
        )
    }
    for (const text of left)
      wrong.push(
        `src/${path} no longer says "${text}": take it out of the list in src/model/kubernetesTexts.test.ts, ` +
          `or write there what it says now.`,
      )
  }
  return wrong
}

describe('a text with kubectl, helm or a manifest (#932)', () => {
  const line = 'const a = `kubectl -n ${ns} get crews`\n'
  const listed = { 'a.tsx': ['kubectl -n … get crews'] }

  it('is on a list, in all of src/', () => {
    const sources = Object.fromEntries(Object.entries(FILES).map(([path, source]) => [inSrc(path), source]))
    expect(Object.keys(sources)).toContain('model/decisions.ts')
    expect(Object.keys(sources)).toContain('App.tsx')
    expect(problems(sources, ADVANCED, EVERYONE)).toEqual([])
  })

  it.each([
    ['a string', "const a = 'Run helm list'", 'Run helm list'],
    ['a template', line, 'kubectl -n … get crews'],
    ['JSX, on lines of its own', '<p>\n  Change {it} with\n  kubectl.\n</p>', 'with kubectl.'],
    ['an attribute', '<input title="Use kubectl" />', 'Use kubectl'],
    ['a manifest', 'const a = `\napiVersion: v1\nkind: Secret`', 'apiVersion: v1 kind: Secret'],
  ])('fails off the list in %s', (_, source, says) => {
    expect(problems({ 'a.tsx': source })).toEqual([expect.stringContaining(`src/a.tsx says "${says}": give`)])
  })

  it('passes in a comment, in an object of the API and as part of another word', () => {
    const source = "// kubectl\nconst a = { apiVersion: 'v1', b: 'the helmet, and Helm' } /* helm */"
    expect(problems({ 'a.tsx': source })).toEqual([])
  })

  it('passes as listed, and fails with one more in the same file, the same text too', () => {
    expect(problems({ 'a.tsx': line }, listed)).toEqual([])
    expect(problems({ 'a.tsx': `${line}const b = 'kubectl'` }, listed)).toEqual([
      expect.stringContaining('src/a.tsx says "kubectl": give'),
    ])
    expect(problems({ 'a.tsx': line + line }, listed)).toHaveLength(1)
  })

  it('asks to shorten the list when a text or its file is gone', () => {
    const asks = [expect.stringContaining('src/a.tsx no longer says "kubectl -n … get crews": take it out')]
    expect(problems({ 'a.tsx': '' }, listed)).toEqual(asks)
    expect(problems({}, listed)).toEqual(asks)
  })
})
