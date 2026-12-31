import { describe, expect, it } from 'vitest'
import type { ModelServer, ModelServers } from '../k8s/modelServers'
import type { Agent } from '../k8s/types'
import {
  inTheClear,
  needsKey,
  priceText,
  reachOf,
  removeServer,
  serviceOptions,
  settingsOf,
  usersOf,
  valuesOf,
  type Reach,
} from './modelServers'

const URL_1 = 'https://llm.example.com/v1'
const server = (more: Partial<ModelServer> = {}): ModelServer => ({
  name: 'llm',
  version: '1',
  url: URL_1,
  auth: 'bearer',
  ...more,
})

describe('the form of a model server (#994)', () => {
  it('sends back what it was filled with', () => {
    const cases: Partial<ModelServer>[] = [
      { auth: 'none' },
      { auth: 'header:x-api-key', price: { input: 0, output: 0 } },
      { auth: 'header:x-other', price: { input: 1.25, output: 10 } },
      { price: { input: 0, output: 0, cacheRead: 1 } },
      { price: { input: 3, output: 15, cacheRead: 0.3, cacheWrite: 0 } },
    ]
    for (const c of cases) {
      const { url, auth, price = null } = server(c)
      expect(settingsOf(valuesOf(server(c)))).toEqual({ url, auth, price })
    }
  })

  it('tells free from not known, and asks when an entry can’t be read', () => {
    expect(valuesOf(server()).cost).toBe('unknown')
    expect(valuesOf(server({ price: { input: 0, output: 0 } })).cost).toBe('free')
    expect(valuesOf({ name: 'llm', version: '1', broken: true }).cost).toBe('')
    expect(priceText(undefined).text).toBe('Not known')
    expect(priceText({ input: 0, output: 0 }).text).toBe('Free')
    expect(priceText({ input: 1.25, output: 10, cacheRead: 0.125 })).toEqual({
      text: '$1.25 in, $10 out',
      detail: 'Cached: $0.125 read',
    })
  })

  it('takes a price only as a number', () => {
    for (const input of ['1,25', '$1', '-1', '1e3', '.5', 'one'])
      expect(() => settingsOf({ url: URL_1, auth: 'none', cost: 'known', input, output: '1' })).toThrow(/such as 1.25/)
  })

  it('needs the key again for another address, and when none was asked for', () => {
    expect(needsKey(server(), URL_1)).toBe(false)
    expect(needsKey(server(), `${URL_1} `)).toBe(false)
    expect(needsKey(server(), `${URL_1}/`)).toBe(true)
    expect(needsKey(server({ auth: 'none' }), URL_1)).toBe(true)
    expect(needsKey({ name: 'llm', version: '1', broken: true }, URL_1)).toBe(true)
    expect(needsKey(undefined, URL_1)).toBe(true)
  })

  it('says when a key travels in the clear', () => {
    expect(inTheClear('http://llm.example.com', 'bearer')).toBe(true)
    expect(inTheClear('HTTP://llm.example.com', 'header')).toBe(true)
    expect(inTheClear('http://llm.example.com', 'none')).toBe(false)
    expect(inTheClear(URL_1, 'bearer')).toBe(false)
  })
})

it('says of an address what can be known before an agent calls it', () => {
  const cases: [string, string[] | undefined, Reach][] = [
    [URL_1, [], 'fine'],
    ['https://', undefined, 'fine'],
    ['https://8.8.8.8/v1', [], 'fine'],
    ['http://localhost:11434', ['10.0.0.0/8'], 'never'],
    ['http://127.0.0.1:11434', undefined, 'never'],
    ['http://169.254.169.254', ['169.254.0.0/16'], 'never'],
    ['http://[::1]:11434', undefined, 'never'],
    ['https://kubernetes.default.svc', ['*.svc'], 'never'],
    ['http://192.168.1.20:11434', undefined, 'unsure'],
    ['http://192.168.1.20:11434', [], 'refused'],
    ['http://192.168.1.20:11434', ['192.168.1.0/24'], 'fine'],
    ['http://192.168.1.20:11434', ['192.168.1.20'], 'fine'],
    ['http://192.168.2.20:11434', ['192.168.1.0/24'], 'refused'],
    ['http://172.32.0.1', [], 'fine'],
    ['http://ollama.models.svc:11434/v1', ['*.models.svc'], 'fine'],
    ['http://ollama.models.svc:11434/v1', ['ollama.models.svc'], 'fine'],
    ['http://ollama.other.svc:11434/v1', ['*.models.svc'], 'refused'],
    // Its address may be in the range: only the model proxy looks the name up.
    ['http://ollama.models.svc:11434/v1', ['10.0.0.0/8'], 'unsure'],
    ['http://ollama:11434/v1', undefined, 'unsure'],
    ['http://[fd12::20]:8080', [], 'refused'],
  ]
  for (const [url, allowed, want] of cases) expect([url, allowed, reachOf(url, allowed)]).toEqual([url, allowed, want])
})

const agent = (name: string, upstream?: string) => ({ metadata: { name }, spec: { upstream } }) as Agent

it('names the agents that a removal leaves without a model', () => {
  const agents = [agent('coder', 'llm'), agent('reviewer', 'llm-2'), agent('planner')]
  expect(usersOf('llm', agents).map((a) => a.metadata.name)).toEqual(['coder'])
  const used = removeServer(server(), ['coder'])
  expect(used.facts[0].text).toMatch(/^coder gets no answer from its model any more/)
  expect(used.sendLabel).toBe('Remove it, though 1 agent uses it')
  expect(removeServer(server(), ['coder', 'planner']).facts[0].text).toMatch(/^coder, planner get no answer from their/)
  expect(removeServer(server({ auth: 'none' }), []).facts.map((f) => f.text)).toEqual([
    'Nothing: no agent uses it.',
    'Its address and price here.',
    'The server itself.',
  ])
})

it('offers an agent the servers that work, the installer’s, and the one it has', () => {
  const list: ModelServers = {
    servers: [server(), server({ name: 'openai' }), { name: 'bad', version: '1', broken: true }],
    old: [],
    takesKeys: true,
    install: { names: ['openai'], private: [] },
  }
  expect(serviceOptions(list, 'gone')).toEqual([
    { value: '', label: 'The tool’s own' },
    { value: 'llm', label: 'llm' },
    { value: 'openai', label: 'openai, set by the installer' },
    { value: 'gone', label: 'gone, not on the list' },
  ])
  expect(serviceOptions(list, 'llm')).toHaveLength(3)
})
