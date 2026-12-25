#!/usr/bin/env node
// Serves the built UI to a phone on the same Wi-Fi, with the made-up data of the
// explorer's tests and no cluster behind it: for the manual sitting phone
// (hack/manual/phone.sh, #818), which runs it.
//
//   node scripts/phone.mjs --address   this computer's address on the network
//   node scripts/phone.mjs ADDRESS PORT
//
// It listens on ADDRESS alone, sends /six and /many on to the explorer with six and
// with three hundred boxes, says which browser opened them, and stops when its
// stdin ends, so with whoever started it.

import { createSocket } from 'node:dgram'
import http from 'node:http'
import { createServer, resolveUpstream } from '../server.mjs'

const APPS = { '/six': 'gift-cards', '/many': 'whole-shop' }

/** The address this computer has on the network its default route goes to. Connecting a UDP socket sends nothing. */
function address() {
  return new Promise((resolve, reject) => {
    const socket = createSocket('udp4')
    socket.once('error', reject)
    socket.connect(9, '192.0.2.1', () => {
      resolve(socket.address().address)
      socket.close()
    })
  })
}

const [at, port] = process.argv.slice(2)
if (at === '--address') {
  console.log(await address())
} else {
  const { explorerApi } = await import('../test/explorerApi.mjs')
  const { listen } = await import('../test/fakeApi.mjs')
  const { api, story } = await explorerApi(Date.now())
  const ui = createServer({
    upstream: resolveUpstream({ K8S_API: await listen(api.server) }),
    actions: 'service-account',
    allowedHosts: new Set([at]),
    log: () => {},
  })
  const server = http.createServer((req, res) => {
    const name = APPS[req.url]
    if (!name) return ui.emit('request', req, res)
    console.log(`opened ${req.url} by ${req.headers['user-agent'] ?? 'no name'}`)
    const query = { area: 'problems', ns: story.namespace, kind: 'Problem', name, otab: 'context', full: '1' }
    res.writeHead(302, { location: `/?${new URLSearchParams(query)}`, 'cache-control': 'no-store' }).end()
  })
  server.on('error', (err) => {
    console.error(err.message)
    process.exit(1)
  })
  server.listen(Number(port), at, () => console.log(`serving http://${at}:${server.address().port}`))
  process.stdin.on('end', () => process.exit(0)).resume()
}
