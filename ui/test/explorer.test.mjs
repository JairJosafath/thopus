// Tests for explorer.mjs: what /ui/explorer takes, and what the page is told
// when the ontology engine's program is missing, refuses or hangs on to output.
// The real program answers in explorer.e2e.mjs; here small scripts stand in.

import assert from 'node:assert/strict'
import { chmod, mkdtemp, rm, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import path from 'node:path'
import { after, before, describe, it } from 'node:test'
import { createServer } from '../server.mjs'

let dir
const servers = []

/** A server whose engine is the given script (undefined: none there). */
async function start(name, script) {
  const program = path.join(dir, name)
  if (script) {
    await writeFile(program, `#!${process.execPath}\n${script}`)
    await chmod(program, 0o755)
  }
  const server = createServer({ distDir: dir, log: () => {}, explorer: program })
  servers.push(server)
  return new Promise((resolve) => {
    server.listen(0, '127.0.0.1', () => resolve(`http://127.0.0.1:${server.address().port}/ui/explorer`))
  })
}

const ask = (url, body = '{}', headers = {}) =>
  fetch(url, { method: 'POST', headers: { 'content-type': 'application/json', ...headers }, body })

describe('/ui/explorer', () => {
  before(async () => (dir = await mkdtemp(path.join(tmpdir(), 'explorer-'))))
  after(async () => {
    for (const server of servers) server.close()
    await rm(dir, { recursive: true, force: true })
  })

  const ECHO = `
    let text = ''
    process.stdin.on('data', (c) => (text += c))
    process.stdin.on('end', () => console.log(JSON.stringify({ got: text, env: Object.keys(process.env) })))`

  it('gives the program the question and the page its answer, and no environment', async () => {
    const res = await ask(await start('echo', ECHO), '{"items":[]}')
    assert.equal(res.status, 200)
    assert.equal(res.headers.get('content-type'), 'application/json')
    assert.equal(res.headers.get('cache-control'), 'no-store')
    const { got, env } = await res.json()
    assert.equal(got, '{"items":[]}')
    assert.deepEqual(
      env.filter((k) => k !== '__CF_USER_TEXT_ENCODING'),
      [],
    )
  })

  it('answers many questions at once, a few at a time', async () => {
    const url = await start('echo-many', ECHO)
    const all = await Promise.all(Array.from({ length: 12 }, (_, i) => ask(url, `${i}`).then((r) => r.json())))
    assert.deepEqual(
      all.map((a) => a.got),
      Array.from({ length: 12 }, (_, i) => `${i}`),
    )
  })

  it('says what the engine refused', async () => {
    const res = await ask(await start('refuses', `console.error('no such box'); process.exit(1)`))
    assert.equal(res.status, 422)
    assert.equal((await res.json()).message, 'no such box')
  })

  it('says so when no engine is there', async () => {
    const res = await ask(await start('missing'))
    assert.equal(res.status, 503)
    assert.match((await res.json()).message, /no ontology engine/)
  })

  it('takes only a POST of JSON from the UI itself, of at most 1 MiB', async () => {
    const url = await start('echo-strict', ECHO)
    assert.equal((await fetch(url)).status, 405)
    assert.equal((await ask(url, '{}', { 'content-type': 'text/plain' })).status, 415)
    assert.equal((await ask(url, '{}', { origin: 'http://elsewhere.example' })).status, 403)
    assert.equal((await ask(url, 'x'.repeat(1024 * 1024 + 1))).status, 413)
  })
})
