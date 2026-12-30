// How the writes of Settings read a request and an answer of the API (settings.mjs,
// settings-agents.mjs, settings-projects.mjs): only the fields listed, each checked, and a refusal in a sentence.

/** An object's name, as every kind here takes it: a DNS label. */
export const NAME = /^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$/

/** A request refused before the API: a status, and a sentence for the person. */
export class Refused extends Error {
  constructor(code, message) {
    super(message)
    this.code = code
  }
}

export const REASONS = { 400: 'BadRequest', 403: 'Forbidden', 404: 'NotFound', 409: 'Conflict', 422: 'Invalid' }
export const invalid = (message) => new Refused(422, message)
export const isObject = (value) => typeof value === 'object' && value !== null && !Array.isArray(value)

/** `value` with only the fields of `checks`, each checked; any other field, or a missing one of `required`, is refused. */
export function read(value, what, checks, required = []) {
  if (!isObject(value)) throw new Refused(400, `Send ${what} as an object`)
  if (Object.keys(value).some((key) => !Object.hasOwn(checks, key)))
    throw new Refused(400, `${what} takes ${Object.keys(checks).join(', ')} and nothing else`)
  const missing = required.find((key) => value[key] === undefined || value[key] === '')
  if (missing) throw invalid(`${what} needs ${missing}`)
  const out = {}
  for (const [key, check] of Object.entries(checks)) {
    if (value[key] !== undefined && value[key] !== '') out[key] = check(value[key], key)
  }
  return out
}

export const matching = (pattern, max, message) => (value) => {
  const text = typeof value === 'string' ? value.trim() : ''
  if (!text || text.length > max || !pattern.test(text)) throw invalid(message)
  return text
}
export const oneOf =
  (...values) =>
  (value, key) => {
    if (!values.includes(value)) throw invalid(`${key} is one of ${values.join(', ')}`)
    return value
  }

/** A Kubernetes Status's code, reason and message; a message that holds a value of the credential is replaced. */
export function statusOf(answer, values = []) {
  const body = isObject(answer.body) ? answer.body : {}
  let message = typeof body.message === 'string' ? body.message : `The cluster answered ${answer.status}`
  const held = values.flatMap((v) => [v, JSON.stringify(v).slice(1, -1), Buffer.from(v, 'utf8').toString('base64')])
  if (values.length && [...held, '"data"', '\\"data\\"'].some((text) => message.includes(text)))
    message = 'The cluster’s message held what was sent, so it is left out'
  return {
    code: answer.status >= 400 ? answer.status : 502,
    reason: typeof body.reason === 'string' ? body.reason : 'Failure',
    message,
  }
}
