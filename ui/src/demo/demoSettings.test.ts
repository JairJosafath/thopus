import { describe, expect, it, vi } from 'vitest'
import { starterState } from '../model/settingsState'
import { DEMO_SETUP_MS, DemoFactorySource, DemoSettings } from './demoSource'

describe('Settings in the demo (#940)', () => {
  it('shows what was changed, and keeps no token', async () => {
    const factory = new DemoFactorySource()
    const settings = new DemoSettings(factory)
    const token = crypto.randomUUID()
    const data = () => factory.getSnapshot().data
    const [project] = (await settings.rights()).projects

    await settings.connect(project, 'git-hosts', {
      name: 'lab',
      provider: 'gitlab',
      owner: 'shop',
      credential: { token },
    })
    expect(data().gitProviders.at(-1)).toMatchObject({ metadata: { name: 'lab' }, spec: { owner: 'shop' } })
    await expect(settings.connect(project, 'git-hosts', { name: 'lab', credential: { token } })).rejects.toThrow(
      'exists',
    )

    await settings.change(project, 'environments', 'prod', { approval: 'None', parameters: {} })
    const prod = data().deployTargets.find((t) => t.metadata.name === 'prod')!
    expect([prod.spec.approval, prod.metadata.generation]).toEqual(['None', 2])
    expect(prod.status?.conditions?.[0].observedGeneration).toBe(1)

    await settings.setMe(project, 'webshop', '@me:thopus.internal')
    const people = () => data().chats.find((c) => c.metadata.name === 'webshop')!.spec.people!
    expect(people().map((p) => p.matrixID)).toEqual(['@ghost:thopus.internal', '@me:thopus.internal'])
    await settings.setMe(project, 'webshop')
    expect(people()).toHaveLength(1)
    expect(JSON.stringify(data())).not.toContain(token)
  })
  it('removes what nothing uses, and connects another chat (#983)', async () => {
    const factory = new DemoFactorySource()
    const settings = new DemoSettings(factory)
    const data = () => factory.getSnapshot().data
    const chat = data().chats.find((c) => c.metadata.name === 'webshop')!
    const project = chat.metadata.namespace!
    await settings.remove('chats', chat)
    expect(data().chats).not.toContainEqual(chat)
    await settings.connect(project, 'chats', { host: 'slack' })
    expect(data().chats.some((c) => c.metadata.namespace === project)).toBe(true)

    const used = data().deployTargets.find((t) =>
      data().units.some((u) => u.spec.deploy?.some((d) => d.target === t.metadata.name)),
    )!
    await expect(settings.remove('environments', used)).rejects.toThrow('still used')
    expect(data().deployTargets).toContainEqual(used)
  })
  it('sets a new project up in a moment, with agents and a Git host (#945)', async () => {
    vi.useFakeTimers()
    try {
      const factory = new DemoFactorySource()
      const settings = new DemoSettings(factory)
      const data = () => factory.getSnapshot().data
      const shop = () => data().projects.find((p) => p.metadata.name === 'shop')!
      await settings.makeProject({ name: 'shop', dailyBudgetUSD: 5 })
      expect(starterState(shop())?.running).toBe(true)
      await expect(settings.makeProject({ name: 'shop' })).rejects.toThrow('already')
      vi.advanceTimersByTime(DEMO_SETUP_MS)
      expect(starterState(shop())?.label).toBe('Ready')
      for (const list of [data().agents, data().gitProviders])
        expect(list.some((o) => o.metadata.namespace === 'shop')).toBe(true)
      await settings.setProjectBudget('shop', null)
      expect(shop().spec?.dailyBudgetUSD).toBeUndefined()
    } finally {
      vi.useRealTimers()
    }
  })
})

describe('agents in the demo (#942)', () => {
  it('registers, gives work, stops, and changes one', async () => {
    const factory = new DemoFactorySource()
    const settings = new DemoSettings(factory)
    const [project] = (await settings.rights()).projects
    const agent = (name: string) => factory.getSnapshot().data.agents.find((a) => a.metadata.name === name)!
    const crew = () => factory.getSnapshot().data.crews.find((c) => c.metadata.name === name)!
    const { name } = factory.getSnapshot().data.crews[0].metadata
    const builder = crew().spec.implementer

    await settings.connect(project, 'outside-agents', { name: 'laptop', account: 'jane', roles: ['implementer'] })
    expect(agent('laptop').spec.external).toMatchObject({ account: 'jane', delegateOf: 'ada@example.com' })
    await settings.giveWork(project, 'laptop', { crew: name, job: 'implementer', label: 'jane' })
    expect(crew().spec.routes).toContainEqual({ label: 'jane', implementer: { name: 'laptop' } })
    await settings.stopWork(project, 'laptop', {})
    expect(JSON.stringify(crew().spec)).not.toContain('laptop')
    expect(crew().spec.implementer).toEqual(builder)

    await settings.change(project, 'agents', 'claude-reviewer', { version: '1', model: null, maxRounds: 5 })
    expect([agent('claude-reviewer').spec.model, agent('claude-reviewer').spec.maxRounds]).toEqual([undefined, 5])
  })
})
