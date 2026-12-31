import { describe, expect, it } from 'vitest'
import { keyRows, secretSentence } from './modelKeys'

describe('the model keys (#614)', () => {
  it('shows the keys it names always, set or not, then the others', () => {
    const rows = keyRows({
      name: 'claude-credentials',
      exists: true,
      keys: [
        { key: 'LOCAL_KEY' },
        // A model server's, which Model servers shows (#994).
        { key: `server.llm.${'0a'.repeat(10)}` },
        { key: 'OPENAI_API_KEY', setAt: '2026-12-02T00:00:00Z' },
        { key: 'ANTHROPIC_API_KEY', setAt: '2026-12-01T00:00:00Z', setBy: 'oidc:ada@example.com' },
      ],
    })
    expect(rows).toEqual([
      { key: 'CLAUDE_CODE_OAUTH_TOKEN', set: false },
      { key: 'ANTHROPIC_API_KEY', setAt: '2026-12-01T00:00:00Z', setBy: 'oidc:ada@example.com', set: true },
      { key: 'OPENAI_API_KEY', setAt: '2026-12-02T00:00:00Z', set: true },
      { key: 'GEMINI_API_KEY', set: false },
      { key: 'LOCAL_KEY', set: true },
    ])
  })

  it('says which Claude key the agents use, the OAuth token first, or that none is set', () => {
    const at = '2026-12-01T00:00:00Z'
    expect(secretSentence({ name: 'c', exists: true, keys: [] })).toMatch(/^No Claude key is set/)
    expect(secretSentence({ name: 'c', exists: false, keys: [] })).toBe('No key is set yet.')
    expect(
      secretSentence({
        name: 'c',
        exists: true,
        keys: [
          { key: 'ANTHROPIC_API_KEY', setAt: at },
          { key: 'CLAUDE_CODE_OAUTH_TOKEN', setAt: at },
        ],
      }),
    ).toBe('Agents on Claude use the Claude subscription key.')
  })
})
