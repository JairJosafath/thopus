// What Settings' Model keys says of each Secret's keys (#614, #933): the keys the
// model proxy reads first, set or not, then any other key the Secret holds.
// Never a value: the server sends none.

import type { CredentialKey, CredentialSecret } from '../k8s/credentials'

/** The keys the model proxy reads for Claude, in the order it tries them (internal/modelproxy). */
export const CLAUDE_KEYS = ['CLAUDE_CODE_OAUTH_TOKEN', 'ANTHROPIC_API_KEY'] as const

/** Every key the page names, in the order it lists them: Claude's, then those of the upstreams the chart comes with. */
export const KNOWN_KEYS = [...CLAUDE_KEYS, 'OPENAI_API_KEY', 'GEMINI_API_KEY'] as const

const KEY_TEXT: Record<string, { label: string; hint: string }> = {
  CLAUDE_CODE_OAUTH_TOKEN: {
    label: 'Claude subscription',
    hint: 'Run claude setup-token on your machine and paste what it prints',
  },
  ANTHROPIC_API_KEY: { label: 'Anthropic API', hint: 'An API key from the Claude Console' },
  OPENAI_API_KEY: { label: 'OpenAI', hint: 'An API key from the OpenAI platform' },
  GEMINI_API_KEY: { label: 'Google Gemini', hint: 'An API key from Google AI Studio' },
}

/** What a key is called: whose it is, or its own name for one the page doesn't know. */
export function keyLabel(key: string): string {
  return KEY_TEXT[key]?.label ?? key
}

/** Where a person gets the key. */
export function keyHint(key: string): string {
  return KEY_TEXT[key]?.hint ?? 'Paste the new key'
}

/** One row: a key, and whether, when and by whom it was set. */
export interface KeyRow extends CredentialKey {
  set: boolean
}

/** The key of a server under Model servers, which shows it there (ui/model-servers.mjs). */
const OF_A_SERVER = /^server[.][a-z0-9-]+[.][0-9a-f]{20}$/

/** The rows of one Secret: the keys the page names always, set or not, then the others it holds by name. */
export function keyRows(secret: CredentialSecret): KeyRow[] {
  const held = new Map(secret.keys.map((k) => [k.key, k]))
  const known: KeyRow[] = KNOWN_KEYS.map((key) => {
    const k = held.get(key)
    return k ? { ...k, set: true } : { key, set: false }
  })
  const others = secret.keys
    .filter((k) => !(KNOWN_KEYS as readonly string[]).includes(k.key) && !OF_A_SERVER.test(k.key))
    .map((k) => ({ ...k, set: true }))
  return [...known, ...others]
}

/** One line on a Secret: which of its keys the agents on Claude use, since the proxy takes the first that is set. */
export function secretSentence(secret: CredentialSecret): string {
  if (!secret.exists) return 'No key is set yet.'
  const claude = keyRows(secret).find((r) => r.set && (CLAUDE_KEYS as readonly string[]).includes(r.key))
  return claude
    ? `Agents on Claude use the ${keyLabel(claude.key)} key.`
    : 'No Claude key is set: agents on Claude get no answer from the model.'
}
