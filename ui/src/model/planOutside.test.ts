import { describe, expect, it } from 'vitest'
import { demoStory } from '../demo/fixture'
import { demoPlan, type DemoPlanStage } from '../demo/planOutside'
import type { Agent } from '../k8s/types'
import { decisions } from './decisions'
import {
  buildingWaits,
  lateOffer,
  outsidePlan,
  planMoved,
  proposalSize,
  proposedApp,
  shownProposal,
  strangers,
  type PlanStage,
} from './planOutside'

const NOW = Date.parse('2026-06-01T12:00:00Z')
const plan = (stage?: DemoPlanStage) => demoPlan(NOW, 'webshop', 'https://git.example.com', stage)
const SOURCES = import.meta.glob<string>('../../../internal/controller/problem_{proposal,round}.go', {
  query: '?raw',
  import: 'default',
  eager: true,
})
const go = (file: string) => SOURCES[`../../../internal/controller/${file}`]

describe('how far a plan outside is (#962)', () => {
  it.each<[string, () => ReturnType<typeof plan>, PlanStage | undefined]>([
    ['nobody took the offer', () => plan('offered'), 'offered'],
    ['nobody took it for an hour', () => plan('late'), 'offered'],
    ['the AI took it', () => plan('claimed'), 'claimed'],
    ['it went silent, so it is offered again', () => plan('silent'), 'silent'],
    ['the plan waits', () => plan('review'), 'review'],
    ['the plan is made', () => plan('approved'), 'approved'],
    [
      'the proposal is of another commit than the one that waits',
      () => {
        const it = plan('review')
        it.task.status!.commit = 'c'.repeat(40)
        return it
      },
      'checking',
    ],
    [
      'its branch moved on',
      () => {
        const it = plan('review')
        it.problem.status!.proposal!.waits = 'branch p moved on after the plan at commit 4be19f2, so nothing of that…'
        return it
      },
      'moved',
    ],
    [
      'the account hasn’t accepted its invitation',
      () => {
        const it = plan('offered')
        it.task.status!.conditions![0].reason = 'AccountNotInvited'
        return it
      },
      'invited',
    ],
    [
      'a person stopped the AI',
      () => {
        const it = plan('offered')
        it.agent.spec.external!.stopped = true
        return it
      },
      'nobody',
    ],
    [
      'the round failed',
      () => {
        const it = plan('claimed')
        it.task.status!.phase = 'Failed'
        return it
      },
      undefined,
    ],
    [
      'the app is being removed (#994)',
      () => {
        const it = plan('review')
        it.problem.metadata.deletionTimestamp = '2026-06-01T11:00:00Z'
        return it
      },
      undefined,
    ],
    [
      'an agent inside plans it',
      () => {
        const it = plan('claimed')
        it.agent.spec = {}
        it.task.status = { phase: 'Implementing', history: [] }
        return it
      },
      undefined,
    ],
  ])('%s', (_, make, stage) => {
    const { agent, problem, task } = make()
    expect(outsidePlan(problem, [task], [agent])?.stage).toBe(stage)
  })

  it('gives a proposal only at the commit that waits, and says who approved it', () => {
    const { agent, problem, task } = plan('review')
    expect(outsidePlan(problem, [task], [agent])?.proposal?.commit).toBe(task.status!.commit)
    task.status!.commit = 'c'.repeat(40)
    expect(outsidePlan(problem, [task], [agent])?.proposal).toBeUndefined()
    const done = plan('approved')
    expect(outsidePlan(done.problem, [done.task], [done.agent])?.approvedBy).toBe('ada@example.com')
  })

  it('takes no Task of another app or project for its own', () => {
    const { agent, problem, task } = plan('claimed')
    const other = { ...task, spec: { ...task.spec, problemRef: { name: 'another' } } }
    const away = { ...task, metadata: { ...task.metadata, namespace: 'elsewhere' } }
    expect(outsidePlan(problem, [other, away], [agent])).toBeUndefined()
  })

  it('knows an offer that waits too long by the operator’s word', () => {
    expect(lateOffer(plan('late').task)).toBe(true)
    expect(lateOffer(plan('offered').task)).toBe(false)
  })
})

describe('a stranger’s words (#962)', () => {
  it('marks what would hide in a text or turn it around, and leaves the rest', () => {
    expect(strangers('a\u202eb\u200bc\u0007d\u{e0041}')).toBe('a\ufffdb\ufffdc\ufffdd\ufffd')
    const plain = 'Zoë’s café: 日本語, עברית, 👩‍💻\n\t<b>'
    expect(strangers(plain)).toBe(plain)
  })

  it('goes through every word of a proposal, however deep, and not its commit', () => {
    const p = structuredClone(plan().problem.status!.proposal!)
    const evil = 'x\u202ey'
    p.summary = p.choices![0] = p.effects![0] = p.issues![0].criteria![0] = p.parts![0].description = evil
    p.questions![0].question = p.context![0].gaps![0].text = p.context![1].links![0].to = evil
    p.removes = [{ unit: evil, into: evil }]
    expect(JSON.stringify(shownProposal(p))).not.toContain('\u202e')
    expect(shownProposal(p).commit).toBe(p.commit)
  })
})

describe('what a plan would make (#962)', () => {
  it('counts what was left out too', () => {
    const p = plan().problem.status!.proposal!
    expect(proposalSize(p)).toBe('3 parts · 5 issues')
    expect(proposalSize({ ...p, parts: p.parts!.slice(0, 1), issues: [], leftOut: { issues: 1 } })).toBe(
      '1 part · 1 issue',
    )
  })

  it('gives the explorer the app as it would be, and leaves the app as it is', () => {
    const { problem } = plan()
    const p = problem.status!.proposal!
    const old = { metadata: { name: 'old', namespace: 'webshop' }, spec: { type: 'service' as const } }
    const next = proposedApp(problem, [old as never], { ...p, removes: [{ unit: 'old', into: 'wish-lists-api' }] })
    expect(next.units.map((u) => u.metadata.name)).toEqual(['wish-lists-web', 'wish-lists-api', 'wish-lists-mail'])
    expect(next.problem.status?.context).toBe(p.context)
    expect(problem.status?.context).toBeUndefined()
  })
})

describe('the operator’s sentences that the page knows (#962)', () => {
  // The page says them in its own words, so it finds them by these pieces.
  it.each([
    ['problem_proposal.go', 'moved on after the plan at commit '],
    ['problem_proposal.go', 'Nothing is built yet: '],
    ['problem_proposal.go', 'Agent %s has no model, as its Secret %s is empty'],
    ['problem_round.go', 'Agent %s is missing: '],
    ['problem_round.go', "Agent %s is on the factory's shared Secret %s"],
    ['problem_round.go', 'Secret %s of Agent %s is missing'],
  ])('%s still says "%s"', (file, words) => expect(go(file)).toContain(words))

  const waits = (sentence?: string, agents: Agent[] = []) => {
    const { problem } = plan()
    return buildingWaits(problem, { ...problem.status!.proposal!, waits: sentence }, agents)
  }
  it.each([
    [
      'Agent claude-reviewer has no model, as its Secret keys is empty',
      'keys',
      'the reviewer runs inside thopus and has no model key. Add one when you want it built.',
    ],
    [
      "Secret keys of Agent claude-implementer is missing: make it in namespace webshop with the Agents' token, so…",
      'keys',
      'the agent that builds runs inside thopus and has no model key. Add one when you want it built.',
    ],
    [
      'Agent claude-reviewer is missing: make it in namespace webshop, or name another…',
      'agents',
      'this project has no agent named claude-reviewer, which is the reviewer.',
    ],
    [
      "Agent claude-reviewer is on the factory's shared Secret keys: label namespace webshop…",
      'setup',
      'the reviewer may not use the shared model key in this project yet.',
    ],
  ])('says "%s" in plain words', (sentence, tab, text) =>
    expect(waits(`Nothing is built yet: ${sentence}`)).toEqual({ text, tab }),
  )

  it('says nothing when building doesn’t wait, or when the plan moved on', () => {
    expect(waits()).toBeUndefined()
    const moved = 'branch p moved on after the plan at commit 4be19f2, so nothing of that plan can be made'
    expect(waits(moved)).toBeUndefined()
    expect(planMoved({ ...plan().problem.status!.proposal!, waits: moved })).toBe(true)
  })
})

describe('Decisions, of a plan (#962)', () => {
  const decided = (change: (it: ReturnType<typeof plan>) => void = () => {}, stage?: DemoPlanStage) => {
    const story = demoStory(NOW)
    const it = plan(stage)
    change(it)
    const put = <T extends { metadata: { name: string } }>(list: T[], obj: T) =>
      list.map((o) => (o.metadata.name === obj.metadata.name ? obj : o))
    story.problems = put(story.problems, it.problem)
    story.tasks = put(story.tasks, it.task)
    return decisions(story).filter((d) => d.app === it.problem.metadata.name)
  }

  it('has one entry for a plan that waits, which opens the app’s page', () => {
    const [entry, ...more] = decided()
    expect(more).toEqual([])
    expect(entry).toMatchObject({ kind: 'planReview', title: 'Approve the plan for wish-lists', verb: 'Read the plan' })
  })

  it('has one for an offer that waits too long, and none while there is nothing to do', () => {
    expect(decided(undefined, 'late').map((d) => d.title)).toEqual(['Nobody has taken the plan for wish-lists'])
    for (const stage of ['offered', 'claimed', 'approved'] as const) expect(decided(undefined, stage)).toEqual([])
  })

  it('has none for an app that is being removed (#994)', () => {
    expect(decided((it) => void (it.problem.metadata.deletionTimestamp = '2026-06-01T11:00:00Z'))).toEqual([])
  })
})
