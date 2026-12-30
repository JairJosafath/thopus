import { describe, expect, it } from 'vitest'
import { sha256 } from './sha256'

const platform = async (text: string) =>
  Array.from(new Uint8Array(await crypto.subtle.digest('SHA-256', new TextEncoder().encode(text))), (b) =>
    b.toString(16).padStart(2, '0'),
  ).join('')

describe('sha256', () => {
  it('gives what the platform gives, at every length around a block', async () => {
    for (const text of ['', 'abc', 'é…😀', ...Array.from({ length: 140 }, (_, n) => 'a'.repeat(n))])
      expect(sha256(text), String(text.length)).toBe(await platform(text))
  })
})
