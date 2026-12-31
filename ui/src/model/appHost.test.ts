import { describe, expect, it } from 'vitest'
import type { GitProvider } from '../k8s/types'
import { askedRepository, firstHost, hostOption, newFilePage } from './appHost'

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

describe('the repository a person says they have (#994)', () => {
  const at = (provider: string, owner = 'acme', url?: string): GitProvider => {
    const h = host('work', true, provider)
    return { ...h, spec: { ...h.spec, owner, url } }
  }
  const github = at('github')
  it.each<[string, string, GitProvider | undefined, ReturnType<typeof askedRepository>]>([
    ['its name', ' orders ', github, { name: 'orders' }],
    ['its owner and name', 'Acme/orders', github, { name: 'orders' }],
    ['its address', 'https://github.com/acme/orders.git', github, { name: 'orders' }],
    ['the address of a page in it', 'https://github.com/acme/orders/tree/main', github, { name: 'orders' }],
    [
      'an address on a host of one’s own',
      'https://git.example.com/acme/orders/',
      at('gitea', 'acme', 'https://git.example.com'),
      { name: 'orders' },
    ],
    [
      'an address in a group in a group',
      'https://gitlab.com/acme/shop/orders/-/tree/main',
      at('gitlab', 'acme/shop'),
      { name: 'orders' },
    ],
    ['nothing', '  ', github, {}],
    ['a name whose Git host can’t be read', 'orders', undefined, { name: 'orders' }],
  ])('takes %s', (_, typed, h, want) => expect(askedRepository(typed, h)).toEqual(want))

  it.each<[string, string, RegExp]>([
    ['another owner’s', 'other/orders', /only the repositories of acme/],
    ['another owner’s address', 'https://github.com/other/orders', /only the repositories of acme/],
    ['an address on another host', 'https://gitlab.com/acme/orders', /GitHub \(work\)/],
    ['a name thopus can’t take', 'Orders_API', /small letters, digits and hyphens/],
    ['a name that is too long', 'a'.repeat(64), /63/],
    ['the name of a planner’s repository', 'problem-shop', /problem-/],
  ])('says why not to %s', (_, typed, why) => {
    const { name, why: said } = askedRepository(typed, github)
    expect(name).toBeUndefined()
    expect(said).toMatch(why)
  })

  it.each<[string, string, string]>([
    ['github', 'https://github.com/acme/orders', '/new/main?filename=.thopus.yaml'],
    ['gitlab', 'https://gitlab.com/acme/orders', '/-/new/main?file_name=.thopus.yaml'],
    ['gitea', 'https://git.example.com/acme/orders', '/_new/main/?filename=.thopus.yaml'],
  ])('links to the page of %s that adds the file', (provider, url, page) =>
    expect(newFilePage(at(provider), url)).toBe(url + page),
  )

  it.each([
    ['whose address only the cluster knows', 'http://gitea.thopus-system.svc:3000/acme/orders'],
    ['that has none yet', undefined],
    ['that is no web address', 'javascript:alert(1)'],
  ])('links to no page of a repository %s', (_, url) => expect(newFilePage(at('gitea'), url)).toBeUndefined())
})
