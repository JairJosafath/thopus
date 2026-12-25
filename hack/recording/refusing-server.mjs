// A model server that refuses every call with one status, for the failed and
// unavailable scenes of hack/record-harness.sh (#787): what a CLI prints when its
// service can't go on. It prints its port, then serves until it is ended.
//
//   node refusing-server.mjs STATUS MESSAGE
import http from 'node:http'

const [status, message] = [Number(process.argv[2]), process.argv[3]]
// The error of OpenAI's API and of Gemini's in one: each CLI reads its own fields.
const kind = status === 503 ? { type: 'server_error', status: 'UNAVAILABLE' } : { type: 'invalid_request_error', status: 'INVALID_ARGUMENT' }
const body = JSON.stringify({ error: { code: status, message, ...kind } })

const server = http.createServer((request, response) => {
  request.resume()
  request.on('end', () => {
    response.writeHead(status, { 'content-type': 'application/json' })
    response.end(body)
  })
})
server.listen(0, '127.0.0.1', () => console.log(server.address().port))
