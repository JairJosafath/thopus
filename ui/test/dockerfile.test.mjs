// The UI's image runs server.mjs from the files its Dockerfile names, with no node_modules (#962): a file that the
// server imports and the image lacks is a UI that doesn't start, which nothing else sees before a release.

import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import path from 'node:path'
import { describe, it } from 'node:test'
import { fileURLToPath } from 'node:url'

const UI = fileURLToPath(new URL('..', import.meta.url))
const IMPORT = /^(?:import|export)\s(?:[\w\s{},*$]*?\sfrom\s+)?['"]([^'"]+)['"]|\bimport\(\s*['"]([^'"]+)['"]/gm

/** Every file that `entry` imports, itself and theirs included, and what they import that is no file. */
function importsOf(entry) {
  const files = new Set([entry])
  const packages = new Set()
  for (const file of files) {
    for (const [, still, late] of readFileSync(path.join(UI, file), 'utf8').matchAll(IMPORT)) {
      const from = still ?? late
      if (from.startsWith('.')) files.add(path.join(path.dirname(file), from))
      else packages.add(from)
    }
  }
  return { files: [...files], packages: [...packages] }
}

describe('the image of the UI (#962)', () => {
  const { files, packages } = importsOf('server.mjs')

  it('has every file that the server imports', () => {
    const copied = /^COPY (ui\/server\.mjs .*) \.\/$/m.exec(readFileSync(path.join(UI, 'Dockerfile'), 'utf8'))
    assert.ok(copied, 'the Dockerfile copies server.mjs and its files in one line')
    const there = copied[1].split(' ').map((f) => f.replace(/^ui\//, ''))
    assert.ok(files.includes('settings-uses.mjs'), 'files that an imported file imports are followed')
    assert.deepEqual(
      files.filter((f) => !there.includes(f)),
      [],
      'imported, and not in the COPY line of ui/Dockerfile',
    )
  })

  it('needs no package, as the image has no node_modules', () => {
    assert.deepEqual(
      packages.filter((p) => !p.startsWith('node:')),
      [],
    )
  })
})
