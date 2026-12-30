import { describe, expect, it } from 'vitest'
import type { GitProvider } from '../k8s/types'
import { firstHost, hostOption } from './appHost'

const host = (name: string, works = true, provider = 'gitea'): GitProvider => ({
  metadata: { name, namespace: 'shop' },
  spec: { provider, url: 'https://git.example.com', owner: 'shop', credentialsSecretRef: { name: 'c' } },
  status: {
    operatorLogin: 'bot',
    conditions: works ? [] : [{ type: 'CredentialsValid', status: 'False', reason: 'CredentialRefused' }],
  },
})

describe('the Git host a new app goes to (#982)', () => {
  it.each<[string, GitProvider[], string | undefined]>([
    ['the only one, whatever its name', [host('forge')], 'forge'],
    ['the only one, though it doesn’t work', [host('forge', false)], 'forge'],
    ['the usual one before others', [host('forge'), host('gitea')], 'gitea'],
    ['one that works before the usual one', [host('gitea', false), host('forge')], 'forge'],
    ['the first that works', [host('a', false), host('b'), host('c')], 'b'],
    ['the usual one when none works', [host('a', false), host('gitea', false)], 'gitea'],
    ['none', [], undefined],
  ])('is %s', (_, hosts, name) => expect(firstHost(hosts)?.metadata.name).toBe(name))

  it('says of one that doesn’t work that it doesn’t', () => {
    expect(hostOption(host('work', true, 'github'))).toBe('GitHub (work)')
    expect(hostOption(host('work', false, 'github'))).toBe('GitHub (work): thopus can’t sign in there')
  })
})
