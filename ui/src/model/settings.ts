// What Settings' read-only sections list (#933): worked out from the
// resources, in the product's words. A section with no form yet says who
// changes it today and links the guide that says how.

import type { SignInState } from '../k8s/session'
import type { FactoryData } from '../k8s/sources'
import type { Agent, Problem, Project } from '../k8s/types'
import type { SettingsSection } from './areas'
import { budgetCells } from './dailyBudget'
import { titleOf } from './describe'
import { gitHostName } from './gitHost'
import { formatCost } from './problem'
import { docs as guide } from './versions'

/** The guide for a section's changes; none for Set up, whose rows go to the others. */
export const SECTION_GUIDES: Record<Exclude<SettingsSection, 'setup'>, string> = {
  keys: guide('guides/models.md'),
  servers: guide('guides/models.md#a-model-you-host'),
  projects: guide('getting-started/operations.md'),
  agents: guide('guides/models.md'),
  git: guide('guides/git-hosts.md'),
  environments: guide('guides/deploys.md'),
  chat: guide('guides/matrix.md'),
  alerts: guide('guides/alerts.md'),
  access: guide('operate/access.md'),
}
export const OUTSIDE_AGENTS_GUIDE = guide('guides/external-agents.md')

export interface ProjectRow {
  key: string
  title: string
  /** "3 agents, Built-in Git host". */
  about: string
  apps: number
  /** What its apps' runs cost today, as far as it is counted. */
  spent: string
  /** What its apps may spend in a day, together: the project's own budget, else what the apps' add up to. */
  limit: string
  /** Said when the budget is spent. */
  note?: string
}

const count = (n: number, one: string) => `${n} ${one}${n === 1 ? '' : 's'}`

/** A project's apps and what they may spend. Spending is counted only where there is a daily budget. */
export function projectRow(
  project: Project,
  data: Pick<FactoryData, 'problems' | 'agents' | 'gitProviders'>,
): ProjectRow {
  const ns = project.metadata.namespace ?? project.metadata.name
  const mine = <T extends { metadata: { namespace?: string } }>(list: T[]) =>
    list.filter((o) => o.metadata.namespace === ns)
  const apps = mine(data.problems)
  const hosts = [...new Set(mine(data.gitProviders).map(gitHostName))]
  return {
    key: ns,
    title: titleOf(project),
    about: [count(mine(data.agents).length, 'agent'), ...hosts].join(', '),
    apps: apps.length,
    ...(project.spec?.dailyBudgetUSD ? budgetCells(project) : budgetOf(apps)),
  }
}

function budgetOf(apps: Problem[]): { spent: string; limit: string } {
  const limited = apps.filter((p) => p.spec.dailyBudgetUSD)
  if (!limited.length) return { spent: 'Not counted', limit: 'No limit' }
  const spent = formatCost(limited.reduce((n, p) => n + (p.status?.dailySpend?.costMilliUSD ?? 0), 0))
  const limit = formatCost(limited.reduce((n, p) => n + p.spec.dailyBudgetUSD! * 1000, 0))
  const open = apps.length - limited.length
  if (!open) return { spent, limit }
  return {
    spent: `${spent} by ${count(limited.length, 'app')}`,
    limit: `${limit} for ${count(limited.length, 'app')}; no limit for ${open === 1 ? 'the other' : `the other ${open}`}`,
  }
}

const TOOLS: Record<string, string> = {
  'claude-code': 'Claude Code',
  codex: 'Codex',
  opencode: 'OpenCode',
  'gemini-cli': 'Gemini CLI',
  'stand-in': 'Scripted, no model',
  external: 'Outside thopus',
}

/** The program an agent runs. */
export function toolOf(agent: Agent): string {
  const harness = agent.spec.harness ?? 'claude-code'
  return TOOLS[harness] ?? harness
}

/** "3 rounds, 90 minutes a run"; none for an agent thopus doesn't run. */
export function limitsOf(agent: Agent): string {
  if (agent.spec.harness === 'external') return 'Its own'
  const parts = [
    agent.spec.maxRounds ? count(agent.spec.maxRounds, 'round') : '',
    agent.spec.timeoutMinutes ? `${count(agent.spec.timeoutMinutes, 'minute')} a run` : '',
  ].filter(Boolean)
  return parts.join(', ') || 'The usual'
}

const SPOTS: Record<string, string> = {
  implementer: 'Build changes',
  specWriter: 'Write specs',
  triager: 'Triage',
  planner: 'Plan apps',
}

/** What an outside agent may do: "Build changes, Triage". */
export function spotsOf(agent: Agent): string {
  return (agent.spec.external?.roles ?? []).map((r) => SPOTS[r] ?? r).join(', ')
}

/** The outside agents that work in this person's name. */
export function delegatesOf(agents: Agent[], person: string | undefined): Agent[] {
  return person ? agents.filter((a) => a.spec.external?.delegateOf === person) : []
}

/** Who may do what here, as far as the UI server says. */
export function accessRows(session: {
  signIn: SignInState
  /** People sign in with the built-in account, not with a provider (#934). */
  builtIn?: boolean
  actions: boolean
  keys: boolean
}): { key: string; label: string; text: string }[] {
  const { signIn, builtIn, actions, keys } = session
  const people = signIn !== 'none'
  return [
    {
      key: 'signIn',
      label: 'Signing in',
      text: builtIn
        ? 'One person, with a password. Whoever can open this address can read everything here; changing something takes the sign-in.'
        : people
          ? 'People sign in with your sign-in provider, and what they do is recorded under their name.'
          : 'Nobody signs in. Whoever can open this address sees everything here.',
    },
    {
      key: 'ideas',
      label: 'Entering an idea',
      text: builtIn
        ? 'Whoever is signed in.'
        : people
          ? 'Whoever is signed in and allowed to.'
          : 'Whoever can open this address.',
    },
    {
      key: 'actions',
      label: 'Changing apps and crews',
      text: !actions
        ? 'Turned off here.'
        : builtIn
          ? 'Whoever is signed in.'
          : people
            ? 'Whoever is signed in and in a group that may.'
            : 'Whoever can open this address: thopus makes each change under its own name.',
    },
    {
      key: 'keys',
      label: 'Model keys and servers',
      text: keys
        ? builtIn
          ? 'Whoever is signed in. Nobody can read a key back.'
          : 'Whoever is signed in and in a group that may.'
        : 'Whoever installed thopus, not from this page.',
    },
  ]
}
