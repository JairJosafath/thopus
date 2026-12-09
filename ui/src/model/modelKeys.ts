// What the Model keys tab says of each Secret's keys (#614): the keys the
// model proxy reads first, set or not, then any other key the Secret holds.
// Never a value: the server sends none.

import type { CredentialKey, CredentialSecret } from '../k8s/credentials'

/** The keys the model proxy reads for Claude, in the order it tries them (internal/modelproxy). */
export const CLAUDE_KEYS = ['CLAUDE_CODE_OAUTH_TOKEN', 'ANTHROPIC_API_KEY'] as const

/** One row: a key, and whether, when and by whom it was set. */
export interface KeyRow extends CredentialKey {
  set: boolean
}

/** The rows of one Secret: Claude's two keys always, set or not, then the others it holds by name. */
export function keyRows(secret: CredentialSecret): KeyRow[] {
  const held = new Map(secret.keys.map((k) => [k.key, k]))
  const claude: KeyRow[] = CLAUDE_KEYS.map((key) => {
    const k = held.get(key)
    return k ? { ...k, set: true } : { key, set: false }
  })
  const others = secret.keys
    .filter((k) => !(CLAUDE_KEYS as readonly string[]).includes(k.key))
    .map((k) => ({ ...k, set: true }))
  return [...claude, ...others]
}

/** One line on a Secret: whether the agents have a Claude key in it. */
export function secretSentence(secret: CredentialSecret): string {
  if (!secret.exists) return 'Not made yet.'
  const claude = keyRows(secret).find((r) => r.set && (CLAUDE_KEYS as readonly string[]).includes(r.key))
  return claude ? `The agents use ${claude.key}.` : 'No Claude key set: the agents get no answer from the model.'
}
