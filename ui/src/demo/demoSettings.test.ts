import { describe, expect, it, vi } from 'vitest'
import type { SettingsWriter } from '../k8s/settings'
import { connectState } from '../model/connect'
import { removingSince } from '../model/removing'
import { starterState } from '../model/settingsState'
import { DEMO_CONNECT_MS, DEMO_SETUP_MS, DemoFactorySource, DemoSettings, DemoStorySource } from './demoSource'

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

  it('connects a tool that sends alerts, gives it another word and takes it away, and keeps no word (#994)', async () => {
    const factory = new DemoFactorySource()
    const settings: SettingsWriter = new DemoSettings(factory)
    const all = () => factory.getSnapshot().data.alertSources
    const [project] = (await settings.rights()).projects
    const word = crypto.randomUUID()
    await settings.connectAlerts(project, 'pager', 'generic', word)
    const made = () => all().find((s) => s.metadata.namespace === project && s.metadata.name === 'pager')!
    expect(made().spec.type).toBe('generic')
    await expect(settings.connectAlerts(project, 'pager', 'sentry', word)).rejects.toThrow('exists')
    await settings.replaceAlertsWord(made(), word)
    expect(made().spec.type).toBe('generic')
    expect(JSON.stringify(factory.getSnapshot().data)).not.toContain(word)
    await settings.remove('alerts', made())
    expect(made()).toBeUndefined()
  })

  it('changes the house rules that were changed, and takes one away (#994)', async () => {
    const factory = new DemoFactorySource()
    const settings = new DemoSettings(factory)
    const project = () => factory.getSnapshot().data.projects[0]
    const was = project().spec!
    await settings.setHouseRules(project(), {
      seen: { license: was.license ?? null, layout: was.layout ?? null },
      next: { license: null, layout: 'multirepo' },
    })
    expect(project().spec).toEqual({ ...was, license: undefined, layout: 'multirepo' })
  })

  it('connects Linear, changes it and takes it away, on the page and in the list (#994)', async () => {
    const factory = new DemoFactorySource()
    const story = new DemoStorySource()
    const settings = new DemoSettings(factory, story)
    const app = () => story.getSnapshot().data.problems[0]
    const listed = () => factory.getSnapshot().data.problems.find((p) => p.metadata.name === app().metadata.name)!
    const was = app().spec.requestSources ?? []
    await settings.connectRequests(app(), 'linear', { team: 'SHOP', label: 'factory' })
    await settings.replaceRequestsKey(app())
    const last = () => app().spec.requestSources!.at(-1)!
    expect(last()).toMatchObject({ name: 'linear-shop', linear: { team: 'SHOP' }, mode: 'Ask' })
    expect(listed().spec.requestSources).toEqual(app().spec.requestSources)
    await expect(settings.connectRequests(app(), 'linear', { team: 'shop', label: 'x' })).rejects.toThrow('already')
    await settings.setRequestsMode(app(), last(), 'On')
    expect(last().mode).toBe('On')
    await settings.stopRequests(app(), last())
    expect(app().spec.requestSources ?? []).toEqual(was)
  })

  it('publishes a part’s releases and stops, on the page and in the list (#1046)', async () => {
    const factory = new DemoFactorySource()
    const story = new DemoStorySource()
    const settings = new DemoSettings(factory, story)
    const app = () => story.getSnapshot().data.problems.find((p) => p.spec.releases?.length)!
    const listed = () => factory.getSnapshot().data.problems.find((p) => p.metadata.name === app().metadata.name)!
    const was = app().spec.releases!
    await expect(settings.publishReleases(app(), { unit: 'web', repository: 'web' })).rejects.toThrow('owner/name')
    await settings.publishReleases(app(), { unit: 'web', repository: 'acme/web', latest: false })
    const last = () => app().spec.releases!.at(-1)!
    expect(last()).toMatchObject({ unit: 'web', github: { repository: 'acme/web' }, latest: false })
    expect(listed().spec.releases).toEqual(app().spec.releases)
    await settings.replaceReleaseToken(app())
    await settings.stopReleases(app(), last())
    expect(app().spec.releases).toEqual(was)
  })

  it('removes an app from its page and the list, and a project in steps (#994)', async () => {
    const factory = new DemoFactorySource()
    const story = new DemoStorySource()
    const settings = new DemoSettings(factory, story)
    const data = () => factory.getSnapshot().data
    const [app] = data().problems
    await settings.removeApp(app)
    expect(data().problems).not.toContain(app)
    expect(story.getSnapshot().data.problems.some((p) => p.metadata.name === app.metadata.name)).toBe(false)

    const [project] = data().projects
    expect((await settings.removeProject(project)).state).toBe('waiting')
    expect(removingSince(data().projects[0])).toBeTruthy()
    expect((await settings.goOnRemoving(project)).state).toBe('gone')
    expect(data().projects).not.toContainEqual(expect.objectContaining({ metadata: project.metadata }))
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
  it('connects an AI of one’s own, with a new code and a stop, and keeps no code (#962)', async () => {
    vi.useFakeTimers()
    try {
      const factory = new DemoFactorySource()
      const settings = new DemoSettings(factory)
      const project = factory.getSnapshot().data.projects[0].metadata.namespace!
      const ai = () => factory.getSnapshot().data.agents.find((a) => a.metadata.name === 'mine')!
      const stage = () => connectState(ai(), Date.now()).stage
      const code = crypto.randomUUID()
      const own = { name: 'mine', account: 'mine', roles: ['planner' as const] }
      const first = await settings.connectAI(project, { ...own, code })
      expect([stage(), ai().spec.external?.codeSecretRef?.name]).toEqual(['asked', first])
      vi.advanceTimersByTime(DEMO_SETUP_MS)
      expect(stage()).toBe('waiting')
      vi.advanceTimersByTime(DEMO_CONNECT_MS)
      expect(stage()).toBe('connected')

      await settings.stopAI(ai())
      expect(stage()).toBe('stopped')
      await settings.connectAgain({ seen: ai(), code })
      vi.advanceTimersByTime(DEMO_SETUP_MS)
      expect(stage()).toBe('waiting')
      // Stopped before the code was used: nobody connects any more.
      await settings.stopAI(ai())
      vi.advanceTimersByTime(DEMO_CONNECT_MS)
      expect(stage()).toBe('stopped')
      expect(JSON.stringify(factory.getSnapshot())).not.toContain(code)
    } finally {
      vi.useRealTimers()
    }
  })
})
