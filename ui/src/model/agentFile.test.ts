// The file for an outside agent's machine (#942), held to cmd/thopus/testdata/cluster.yaml, which
// TestTheUIsFileIsRead942 (cmd/thopus) gives to the real client.

import { describe, expect, it } from 'vitest'
import type { Agent, Crew, GitProvider, Unit } from '../k8s/types'
import { clusterFile, folderCommands, hostAddress, hostsOf } from './agentFile'
import kept from '../../../cmd/thopus/testdata/cluster.yaml?raw'

const ns = 'webshop'
const token = crypto.randomUUID()
const at = (name: string, namespace = ns) => ({
  name,
  namespace,
  resourceVersion: '7',
  annotations: { note: token },
})
const laptop: Agent = {
  metadata: at('jane-laptop'),
  spec: { harness: 'external', external: { account: 'outside-dev', roles: ['implementer'], delegateOf: 'jane' } },
}
const host = (name: string, namespace = ns): GitProvider => ({
  metadata: at(name, namespace),
  spec: {
    provider: 'gitea',
    url: 'http://gitea-http.gitea.svc.cluster.local:3000',
    owner: 'webshop',
    credentialsSecretRef: { name: `secret-${token}` },
    ci: { runner: token },
  },
  status: { operatorLogin: 'thopus-operator' },
})
const unit = (name: string, gitProvider = 'forge', place?: Unit['spec']['place']): Unit => ({
  metadata: at(name),
  spec: { problemRef: { name: ns }, type: 'service', gitProviderRef: { name: gitProvider }, place, description: token },
})
const crew = (name: string, spec: Partial<Crew['spec']> = {}): Crew => ({
  metadata: at(name),
  spec: { unitRef: { name }, implementer: { name: 'builder' }, reviewer: { name: 'reviewer' }, ...spec },
})
const route = { routes: [{ label: 'jane', implementer: { name: 'jane-laptop' } }] }
const from = {
  crews: [
    crew('orders-api', route),
    crew('web', { triager: { name: 'jane-laptop' } }),
    crew('other'),
    crew('far', route),
  ],
  units: [
    unit('orders-api'),
    unit('web', 'forge', { repository: 'shop-web', path: 'app' }),
    unit('other'),
    unit('far', 'github'),
  ],
  gitProviders: [host('forge'), host('github'), host('unused'), host('forge', 'elsewhere')],
}
const address = hostAddress('http://localhost:3000/')!

describe('the file for an outside agent’s machine (#942)', () => {
  const file = clusterFile(laptop, from, from.gitProviders[0], address)

  it('is the one the client’s own test reads', () => expect(file).toBe(kept))

  it('names the agent’s crews on that host alone, and nothing it doesn’t need', () => {
    const { items } = JSON.parse(file) as { items: { kind: string; metadata: { name: string } }[] }
    expect(items.map((i) => `${i.kind} ${i.metadata.name}`)).toEqual([
      'GitProvider forge',
      'Unit orders-api',
      'Unit web',
      'Crew orders-api',
      'Crew web',
    ])
    // No token, nor where one is kept, nor whatever else an object says.
    expect(file).not.toContain(token)
    expect(file).not.toMatch(/secret|annotations|svc\.cluster/i)
  })

  it('has one file a Git host, since the client works with one', () => {
    expect(hostsOf(laptop, from).map((h) => h.metadata.name)).toEqual(['forge', 'github'])
    expect(hostsOf(laptop, { ...from, crews: [] })).toEqual([])
  })

  it.each(['git.example.com', 'ftp://git.example.com', `https://jane:${token}@git.example.com`, 'https://a.b?x=1', ''])(
    'takes no address %#',
    (typed) => expect(hostAddress(typed)).toBeUndefined(),
  )

  it('gives commands that ask for the token there, and quotes what the Git host says', () => {
    const text = folderCommands(from.gitProviders[0], address, 'outside-dev')
    expect(text).toContain('export THOPUS_OPERATOR=thopus-operator\nexport THOPUS_GIT_HOST=http://localhost:3000\n')
    expect(text).toContain('git config --global credential.http://localhost:3000.username outside-dev\n')
    const odd = { ...from.gitProviders[0], status: { operatorLogin: "a'; rm -rf ~ #" } }
    expect(folderCommands(odd, address, 'outside-dev')).toContain(`THOPUS_OPERATOR='a'\\''; rm -rf ~ #'\n`)
  })
})
