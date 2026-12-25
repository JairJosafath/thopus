// What the page's explorer asks of the ontology engine (#818).
//
//   POST /ui/explorer   a request of internal/explorer as JSON; its answer
//
// The engine is Go (internal/ontology), so the server runs cmd/thopus-explorer
// for each question, with the request on its standard input. The program opens no
// file and no connection, and works only on what the page sends: a Problem's
// status.context as the page already has it. So this gives nobody anything to
// read or write that they didn't have.

import { spawn } from 'node:child_process'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

/** The program in the image, and where `npm run engine` builds it. */
export const EXPLORER = path.join(path.dirname(fileURLToPath(import.meta.url)), 'bin', 'thopus-explorer')

/** Most bytes of a question: a full status.context is 256 KiB. The program stops there too. */
const MAX_QUESTION_BYTES = 1024 * 1024
/** Most bytes of an answer. */
const MAX_ANSWER_BYTES = 8 * 1024 * 1024
/** How long a question may take, and how many are worked on at once. */
const TIMEOUT_MS = 10_000
const MAX_RUNNING = 4
/** How many wait for their turn; past that the page is told to ask again. */
const MAX_WAITING = 32

/** Runs the program once: resolves to what it writes, or rejects with what is wrong. */
function run(program, input) {
  return new Promise((resolve, reject) => {
    // No environment: it needs none, and the server's may name an API or an issuer.
    const child = spawn(program, [], { env: {}, stdio: ['pipe', 'pipe', 'pipe'] })
    const late = setTimeout(() => child.kill(), TIMEOUT_MS)
    const out = []
    let size = 0
    let said = ''
    child.stdout.on('data', (chunk) => {
      size += chunk.length
      if (size > MAX_ANSWER_BYTES) child.kill()
      else out.push(chunk)
    })
    child.stderr.on('data', (chunk) => {
      if (said.length < 1000) said += chunk
    })
    child.on('error', (err) => {
      clearTimeout(late)
      reject(err)
    })
    child.on('close', (code) => {
      clearTimeout(late)
      if (code === 0) resolve(Buffer.concat(out))
      else reject(new Error(said.trim() || `it stopped with ${code ?? 'a signal'}`))
    })
    // A program that stops early closes its input; its exit says why.
    child.stdin.on('error', () => {})
    child.stdin.end(input)
  })
}

/** The handler of /ui/explorer: returns true when the request is its own. */
export function createExplorer({ program = EXPLORER, log, send, sendStatus, isCrossSite, mediaType, readBody }) {
  let running = 0
  const waiting = []
  const turn = () => {
    if (running < MAX_RUNNING) {
      running++
      return Promise.resolve()
    }
    return new Promise((resolve) => waiting.push(resolve))
  }
  const done = () => {
    const next = waiting.shift()
    if (next) next()
    else running--
  }
  const answer = async (req, res) => {
    if (waiting.length >= MAX_WAITING) return sendStatus(res, 429, 'TooManyRequests', 'Busy: ask again in a moment')
    const text = await readBody(req, MAX_QUESTION_BYTES)
    if (text === undefined) {
      return sendStatus(res, 413, 'RequestEntityTooLarge', `At most ${MAX_QUESTION_BYTES} bytes`)
    }
    await turn()
    try {
      const body = await run(program, text)
      return send(res, 200, body, { 'content-type': 'application/json', 'cache-control': 'no-store' })
    } catch (err) {
      if (err.code === 'ENOENT') {
        log(`No explorer at ${program}: npm run engine builds it`)
        return sendStatus(res, 503, 'ServiceUnavailable', 'This server has no ontology engine beside it')
      }
      log(`The explorer failed: ${err.message}`)
      return sendStatus(res, 422, 'Invalid', err.message)
    } finally {
      done()
    }
  }
  return (req, res, url) => {
    if (url.pathname !== '/ui/explorer') return false
    if (req.method !== 'POST') {
      sendStatus(res, 405, 'MethodNotAllowed', 'Only POST is allowed here', { allow: 'POST' })
    } else if (isCrossSite(req)) {
      sendStatus(res, 403, 'Forbidden', 'Questions come only from the UI itself')
    } else if (mediaType(req) !== 'application/json') {
      sendStatus(res, 415, 'UnsupportedMediaType', 'Expected Content-Type application/json')
    } else {
      answer(req, res).catch((err) => {
        log(`The explorer failed: ${err.message}`)
        if (!res.headersSent) sendStatus(res, 500, 'InternalError', 'The explorer failed')
        else res.destroy()
      })
    }
    return true
  }
}
