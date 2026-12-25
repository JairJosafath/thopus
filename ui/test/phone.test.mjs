// What the manual sitting phone serves (scripts/phone.mjs, #818).

import assert from 'node:assert/strict'
import { spawn } from 'node:child_process'
import { once } from 'node:events'
import { fileURLToPath } from 'node:url'
import { describe, it } from 'node:test'

const script = fileURLToPath(new URL('../scripts/phone.mjs', import.meta.url))

describe('the explorer for a phone', () => {
  it('sends /six and /many to their apps, says who opened them, and stops with its stdin', async (t) => {
    const child = spawn(process.execPath, [script, '127.0.0.1', '0'], { stdio: ['pipe', 'pipe', 'inherit'] })
    t.after(() => child.kill())
    let said = ''
    child.stdout.on('data', (data) => (said += data))
    while (!said.includes('\n')) await once(child.stdout, 'data')
    const base = said.match(/^serving (http:\/\/127\.0\.0\.1:\d+)\n/)[1]
    for (const [path, name] of [
      ['/six', 'gift-cards'],
      ['/many', 'whole-shop'],
    ]) {
      const res = await fetch(base + path, { redirect: 'manual', headers: { 'user-agent': 'A phone' } })
      assert.equal(res.status, 302)
      const to = new URL(res.headers.get('location'), base)
      assert.equal(to.searchParams.get('name'), name)
      const ns = to.searchParams.get('ns')
      const list = await fetch(`${base}/k8s/apis/factory.thopus.io/v1beta1/namespaces/${ns}/problems`)
      const { items } = await list.json()
      assert.ok(items.some((p) => p.metadata.name === name && p.status.context.length))
    }
    assert.match(said, /opened \/many by A phone\n/)
    child.stdin.end()
    assert.deepEqual(await once(child, 'exit'), [0, null])
  })
})
