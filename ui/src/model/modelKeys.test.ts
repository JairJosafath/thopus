import { describe, expect, it } from 'vitest'
import { keyRows, secretSentence } from './modelKeys'

describe('the model keys (#614)', () => {
  it("shows Claude's two keys always, set or not, then the others", () => {
    const rows = keyRows({
      name: 'claude-credentials',
      exists: true,
      keys: [
        { key: 'OPENAI_API_KEY', setAt: '2026-12-02T00:00:00Z' },
        { key: 'ANTHROPIC_API_KEY', setAt: '2026-12-01T00:00:00Z', setBy: 'oidc:ada@example.com' },
      ],
    })
    expect(rows).toEqual([
      { key: 'CLAUDE_CODE_OAUTH_TOKEN', set: false },
      { key: 'ANTHROPIC_API_KEY', setAt: '2026-12-01T00:00:00Z', setBy: 'oidc:ada@example.com', set: true },
      { key: 'OPENAI_API_KEY', setAt: '2026-12-02T00:00:00Z', set: true },
    ])
  })

  it('says which Claude key the agents use, the OAuth token first, or that none is set', () => {
    const at = '2026-12-01T00:00:00Z'
    expect(secretSentence({ name: 'c', exists: true, keys: [] })).toMatch(/^No Claude key set/)
    expect(secretSentence({ name: 'c', exists: false, keys: [] })).toBe('Not made yet.')
    expect(
      secretSentence({
        name: 'c',
        exists: true,
        keys: [
          { key: 'ANTHROPIC_API_KEY', setAt: at },
          { key: 'CLAUDE_CODE_OAUTH_TOKEN', setAt: at },
        ],
      }),
    ).toBe('The agents use CLAUDE_CODE_OAUTH_TOKEN.')
  })
})
