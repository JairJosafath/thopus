// Who plans an app (docs/plans/done/plan-with-your-own-ai.md, #962): the agents of a project that can, in the words New
// idea and the app's page name them with. An agent outside can when it is let, isn't stopped and its connection wasn't
// refused. The CRD takes any name, so the server asks once more what it is given (planner.mjs).

import { findCondition, type Agent, type Problem } from '../k8s/types'
import { shortName } from '../k8s/session'
import { agentText } from './crewHelpers'
import { compareText } from './order'
import { outsideOf } from './outside'

/** The planner of an app that names none: the CRD's default. */
export const USUAL_PLANNER = 'planner'

/** The reasons of an outside agent's connection that end it until somebody connects it anew. */
const NOT_CONNECTABLE = ['AccountRefused', 'CodeRefused', 'CodeExpired', 'Stopped']

/** Whether an agent can be given a round to plan. */
export function canPlan(agent: Agent): boolean {
  const outside = outsideOf(agent)
  if (!outside) return true
  const connected = findCondition(agent.status?.conditions, 'Connected')
  const lost = connected?.status !== 'True' && NOT_CONNECTABLE.includes(connected?.reason ?? '')
  return outside.roles.includes('planner') && !agent.spec.external?.stopped && !lost
}

/** The agents of a project that can plan, by the name a person reads; `me` is the person signed in. */
export function plannersOf(agents: Agent[], namespace: string, me?: string): Agent[] {
  return agents
    .filter((a) => (a.metadata.namespace ?? namespace) === namespace && canPlan(a))
    .sort((a, b) => compareText(plannerText(a, me), plannerText(b, me)))
}

/** The one an app gets when nobody chooses: the usual one, else one that needs nobody to start it. */
export function firstPlanner(planners: Agent[]): Agent | undefined {
  return planners.find((a) => a.metadata.name === USUAL_PLANNER) ?? planners.find((a) => !outsideOf(a)) ?? planners[0]
}

/** The name of the agent that plans an app. */
export function plannerOf(problem: Problem): string {
  return problem.spec.agents?.planner?.name ?? USUAL_PLANNER
}

/**
 * Whose AI an outside agent is, as the start of a sentence: "Your AI" for who connected it alone, as nobody else can
 * start it.
 */
export function whoseAI(agent: Agent | undefined, me?: string): string {
  const by = agent?.spec.external?.delegateOf
  if (!by) return 'An AI outside thopus'
  return by === me ? 'Your AI' : `${shortName(by)}’s AI`
}

/** An agent in a list of planners: "Your AI · ada-ai", or its title and model. */
export function plannerText(agent: Agent, me?: string): string {
  const outside = outsideOf(agent)
  if (!outside) return agentText(agent)
  const connected = findCondition(agent.status?.conditions, 'Connected')
  return `${whoseAI(agent, me)} · ${agent.metadata.name}${connected?.status === 'False' ? ' · not connected yet' : ''}`
}
