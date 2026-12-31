import { describe, expect, it } from 'vitest'
// @ts-expect-error -- the server's own file is plain JavaScript, without types
import { whyNotPlanner } from '../../planner.mjs'
import type { Agent } from '../k8s/types'
import { canPlan, firstPlanner, plannersOf, plannerText, whoseAI } from './planners'

const ME = 'oidc:ada@example.com'
const inside = (name: string): Agent => ({ metadata: { name, namespace: 'shop' }, spec: { displayName: name } })
const outside = (name: string, external: object = {}, reason?: string): Agent => ({
  metadata: { name, namespace: 'shop' },
  spec: {
    harness: 'external',
    external: { account: `shop-${name}`, roles: ['planner'], delegateOf: ME, ...external },
  },
  status: {
    conditions: reason ? [{ type: 'Connected', status: reason === 'Connected' ? 'True' : 'False', reason }] : [],
  },
})

describe('who can plan (#962)', () => {
  it.each<[string, Agent, boolean]>([
    ['one inside', inside('planner'), true],
    ['a connected one outside', outside('a', {}, 'Connected'), true],
    ['one that is being connected', outside('a', {}, 'WaitingForSignIn'), true],
    ['one that may only build', outside('a', { roles: ['implementer'] }), false],
    ['one a person stopped', outside('a', { stopped: true }, 'Connected'), false],
    ['one whose account was refused', outside('a', {}, 'AccountRefused'), false],
    ['one whose code was refused', outside('a', {}, 'CodeRefused'), false],
    ['one whose code ran out', outside('a', {}, 'CodeExpired'), false],
  ])('%s', (_, agent, can) => {
    expect(canPlan(agent)).toBe(can)
    // The server says the same of what it is given.
    expect(whyNotPlanner([agent], agent.metadata.name, 'shop') === undefined).toBe(can)
  })

  it('lists a project’s own, and takes the usual one first, then one that nobody has to start', () => {
    const away = { ...inside('away'), metadata: { name: 'away', namespace: 'other' } }
    const list = plannersOf([outside('mine'), inside('zed'), away], 'shop', ME)
    expect(list.map((a) => a.metadata.name)).toEqual(['mine', 'zed'])
    expect(firstPlanner(list)?.metadata.name).toBe('zed')
    expect(firstPlanner([...list, inside('planner')])?.metadata.name).toBe('planner')
    expect(firstPlanner([outside('mine')])?.metadata.name).toBe('mine')
    expect(firstPlanner([])).toBeUndefined()
  })

  it('calls an AI yours only for who connected it', () => {
    expect(whoseAI(outside('a'), ME)).toBe('Your AI')
    expect(whoseAI(outside('a'), 'oidc:bob@example.com')).toBe('ada’s AI')
    expect(whoseAI(outside('a'), undefined)).toBe('ada’s AI')
    expect(plannerText(outside('a', {}, 'WaitingForSignIn'), ME)).toBe('Your AI · a · not connected yet')
  })
})
