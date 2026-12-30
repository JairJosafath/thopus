// The build's main chunk holds no demo data: demo mode loads the fixture as a
// chunk of its own (a dynamic import), so a page on a cluster never downloads
// it. Needs a build: npm run test:e2e.

import assert from 'node:assert/strict'
import { readdir, readFile } from 'node:fs/promises'
import path from 'node:path'
import { describe, it } from 'node:test'
import { fileURLToPath } from 'node:url'
import { gzipSync } from 'node:zlib'
import { loadFixture } from './fixture.mjs'

const dist = path.join(path.dirname(fileURLToPath(import.meta.url)), '..', 'dist')

/** Every name and display name in the demo's story and factory. */
async function fixtureNames() {
  const { demoStory, demoFactory } = await loadFixture()
  const names = new Set()
  const visit = (v) => {
    if (Array.isArray(v)) return v.forEach(visit)
    if (!v || typeof v !== 'object') return
    if (v.metadata?.name) names.add(v.metadata.name)
    if (v.spec?.displayName) names.add(v.spec.displayName)
    Object.values(v).forEach(visit)
  }
  visit(demoStory(0))
  visit(demoFactory(0))
  // The built-in Git host is named after what it is, a word that Settings' form offers too (#940).
  names.delete('gitea')
  // The built-in Deployment that an Argo CD environment needs of a part, which the page checks by its name (#994).
  names.delete('k8s-manifests')
  // The built-in stack whose dependency files What waits for you names (#994).
  names.delete('python-fastapi')
  return [...names]
}

describe('the build', () => {
  it('keeps the demo fixture out of the main chunk, and loads it as a chunk of its own', async () => {
    const html = await readFile(path.join(dist, 'index.html'), 'utf8')
    const main = html.match(/<script[^>]+src="\.\/(assets\/[^"]+\.js)"/)?.[1]
    assert.ok(main, 'index.html loads a main chunk')
    const code = await readFile(path.join(dist, main), 'utf8')
    const names = await fixtureNames()
    assert.ok(names.length > 20, `the fixture has names: ${names.length}`)
    const found = names.filter((n) => code.includes(`"${n}"`) || code.includes(`'${n}'`) || code.includes(`\`${n}\``))
    assert.deepEqual(found, [], `the main chunk holds the fixture's names`)

    const chunks = (await readdir(path.join(dist, 'assets'))).filter((f) => f.endsWith('.js') && `assets/${f}` !== main)
    const demo = []
    for (const f of chunks)
      if ((await readFile(path.join(dist, 'assets', f), 'utf8')).includes('gift-cards')) demo.push(f)
    assert.equal(demo.length, 1, `one other chunk holds the fixture: ${demo.join(', ')}`)
    assert.ok(code.includes(demo[0]), 'the main chunk loads it')
  })

  it('keeps the explorer out of the main chunk, and loads it as a chunk of its own (#818)', async () => {
    const html = await readFile(path.join(dist, 'index.html'), 'utf8')
    const main = html.match(/<script[^>]+src="\.\/(assets\/[^"]+\.js)"/)?.[1]
    const code = await readFile(path.join(dist, main), 'utf8')
    const own = (await readdir(path.join(dist, 'assets'))).filter((f) => /^Explorer-.*\.js$/.test(f))
    assert.equal(own.length, 1)
    assert.ok(code.includes(own[0]), 'the main chunk loads it')
    // A class of the drawing: in its chunk, and not in the main one.
    assert.ok((await readFile(path.join(dist, 'assets', own[0]), 'utf8')).includes('exp-stage'))
    assert.ok(!code.includes('exp-stage'))
    assert.ok(!html.includes(own[0]), 'nor does the page preload it')

    // Three.js comes with it and with nothing else, and only the part that the drawing uses.
    const three = 'WebGLRenderer'
    const holds = []
    for (const f of (await readdir(path.join(dist, 'assets'))).filter((f) => f.endsWith('.js')))
      if ((await readFile(path.join(dist, 'assets', f), 'utf8')).includes(three)) holds.push(f)
    assert.deepEqual(holds, own)
    const bytes = await readFile(path.join(dist, 'assets', own[0]))
    const [size, sent] = [bytes.length / 1000, gzipSync(bytes).length / 1000]
    assert.ok(size < 680 && sent < 180, `the explorer's chunk is ${size} kB, ${sent} kB compressed`)
  })
})
