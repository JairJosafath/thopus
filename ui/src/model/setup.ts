// What a fresh install still lacks before a first real app (#933;
// docs/plans/done/settings-in-the-ui.md, "What a fresh install says"): worked out
// from the resources each time, as decisions.ts is; nothing stores it. Pure:
// Settings' Set up and the line on each home show the same report.
//
// A step offers a button only for what can be done now. One that waits for
// another step, or that only whoever installed thopus can take, says so.

import type { CredentialSecret } from '../k8s/credentials'
import type { SignInState } from '../k8s/session'
import type { FactoryData } from '../k8s/sources'
import { findCondition, type Agent, type GitProvider, type Problem, type Project } from '../k8s/types'
import type { SettingsSection } from './areas'
import { titleOf } from './describe'
import { gitHostName } from './gitHost'
import { whoseAI } from './planners'
import { CLAUDE_KEYS, keyLabel } from './modelKeys'
import { gitHostState, starterState } from './settingsState'

export type SetupKey = 'signIn' | 'project' | 'key' | 'budget' | 'idea'

/** Where a step's button goes: a section of Settings, the sign-in, or the form for a new idea. */
export type SetupGo =
  | { to: 'section'; section: SettingsSection; label: string; /** Opens the form for a new project. */ make?: boolean }
  | { to: 'signIn'; label: string }
  /** Account settings, where the person's own AI is connected (#962). */
  | { to: 'connect'; label: string }
  | { to: 'idea'; label: string }

export interface SetupStep {
  key: SetupKey
  title: string
  /** `none`: no step of this install (nobody signs in to it), or not one any more, so it isn't counted. */
  state: 'done' | 'todo' | 'none'
  /** What is so, or what is missing, in a sentence or two. */
  detail: string
  /** Set only while the person can do something about it here. */
  go?: SetupGo
  /** Another way to do the same. */
  or?: SetupGo
  /** The project the person may say *No limit* for. */
  noLimit?: string
}

/** Something a first app doesn't need. */
export interface SetupExtra {
  key: 'review' | 'git' | 'environments' | 'chat' | 'people'
  title: string
  detail: string
  done: boolean
  section: SettingsSection
  /** What its button says, where it isn't what it takes. */
  label?: string
}

export interface SetupReport {
  steps: SetupStep[]
  /** How many steps are still to do. */
  left: number
  /** The first step that can be done now. */
  next?: SetupStep
  extras: SetupExtra[]
}

export interface SetupInput extends Pick<
  FactoryData,
  'projects' | 'agents' | 'crews' | 'problems' | 'tasks' | 'chats' | 'deployTargets'
> {
  /** Unset when the page may not read them: then nothing is said of the Git host. */
  gitProviders?: GitProvider[]
  signIn: SignInState
  /** The person signed in. */
  me?: string
  /** People sign in with the built-in account: one person, and no provider (#934). */
  builtIn?: boolean
  /** The Secrets the page takes keys for, and the keys each holds; unset when it can't tell. */
  secrets?: CredentialSecret[]
  /** The page has forms for projects and the rest (ui/settings.mjs). */
  settings?: boolean
  /** The projects the person wants no daily budget for, as this browser keeps it. */
  noLimit?: ReadonlySet<string>
  /** The open project: looked at first. */
  namespace?: string
}

const ROLES = ['planner', 'implementer', 'reviewer'] as const
type AgentRole = (typeof ROLES)[number]

const inProject = (ns: string) => (o: { metadata: { namespace?: string } }) => (o.metadata.namespace ?? '') === ns
const isScripted = (agent: Agent) => agent.spec.harness === 'stand-in'

/** A project's agents that think, by role: under the role's own name, or as one of its apps or crews names it. */
function agentsOf(input: SetupInput, ns: string): Partial<Record<AgentRole, Agent>> {
  const agents = input.agents.filter(inProject(ns)).filter((a) => !isScripted(a))
  const crews = input.crews.filter(inProject(ns))
  const apps = input.problems.filter(inProject(ns))
  const out: Partial<Record<AgentRole, Agent>> = {}
  for (const role of ROLES) {
    const names = [
      role,
      ...apps.map((p) => p.spec.agents?.[role]?.name),
      ...(role === 'planner' ? [] : crews.map((c) => c.spec[role]?.name)),
    ]
    out[role] = names.map((n) => agents.find((a) => a.metadata.name === n)).find(Boolean)
  }
  return out
}

interface ProjectState {
  project: Project
  agents: Partial<Record<AgentRole, Agent>>
  provider?: GitProvider
  /** What is missing, and the section that shows it; unset when nothing is. */
  missing?: { text: string; section: SettingsSection; label?: string }
}

function projectState(input: SetupInput, project: Project): ProjectState {
  const ns = project.metadata.namespace ?? project.metadata.name
  const title = titleOf(project)
  const agents = agentsOf(input, ns)
  const state: ProjectState = { project, agents }
  const starter = starterState(project)
  if (starter?.running)
    return {
      ...state,
      missing: {
        text: `${title} is being set up. That takes a few minutes.`,
        section: 'projects',
        label: 'How far it is',
      },
    }
  if (starter && !starter.works && starter.condition?.reason !== 'NeedsGitHost')
    return { ...state, missing: { text: `${title} couldn’t be set up.`, section: 'projects', label: 'See why' } }
  if (input.gitProviders) {
    const providers = input.gitProviders.filter(inProject(ns))
    state.provider = providers.find((p) => gitHostState(p).works) ?? providers[0]
    if (!state.provider) return { ...state, missing: { text: `${title} has no Git host.`, section: 'git' } }
    const host = gitHostState(state.provider)
    if (!host.works)
      return {
        ...state,
        missing: {
          text: state.provider.status?.operatorLogin
            ? `The Git host of ${title} has no way in for agents.`
            : `The Git host of ${title} has not answered yet.`,
          section: 'git',
        },
      }
  }
  const absent = ROLES.filter((role) => !agents[role])
  if (absent.length)
    return {
      ...state,
      missing: { text: `${title} has no ${listed(absent)} that uses a model.`, section: 'agents' },
    }
  return state
}

/** "planner", "planner or reviewer", "planner, implementer or reviewer". */
function listed(words: readonly string[]): string {
  return words.length > 1 ? `${words.slice(0, -1).join(', ')} or ${words[words.length - 1]}` : words[0]
}

/** The key each of the chart's upstreams takes (agents.credentials.upstreams), and the upstream of each tool but Claude's. */
const UPSTREAM_KEYS: Record<string, readonly string[] | undefined> = {
  openai: ['OPENAI_API_KEY'],
  gemini: ['GEMINI_API_KEY'],
}
const TOOL_UPSTREAMS: Partial<Record<string, string>> = { codex: 'openai', opencode: 'openai', 'gemini-cli': 'gemini' }

/** The keys an agent can use, any one of them, by what the model proxy sends for its tool; none for a tool or upstream this page doesn't know. */
function keysOf(agent: Agent): readonly string[] | undefined {
  const { harness = 'claude-code', upstream } = agent.spec
  if (upstream) return UPSTREAM_KEYS[upstream]
  return harness === 'claude-code' ? CLAUDE_KEYS : UPSTREAM_KEYS[TOOL_UPSTREAMS[harness] ?? '']
}

/** Whether an app is worked on by agents that think: its planner isn't the scripted one. */
function isReal(problem: Problem, agents: Agent[]): boolean {
  const name = problem.spec.agents?.planner?.name ?? 'planner'
  const planner = agents.filter(inProject(problem.metadata.namespace ?? '')).find((a) => a.metadata.name === name)
  return !planner || !isScripted(planner)
}

/** Whether some agent run used a model: then a key works, though the page can't see one. */
function hasRun(input: SetupInput): boolean {
  const used = (t?: { input?: number; output?: number }) => (t?.input ?? 0) + (t?.output ?? 0) > 0
  return (
    input.tasks.some((t) => used(t.status?.tokens)) ||
    input.problems.some((p) => p.status?.history?.some((r) => used(r.tokens)))
  )
}

/** An AI outside thopus that is connected and may plan the project's apps; the person's own first. */
function connectedAI(input: SetupInput, state: ProjectState | undefined): Agent | undefined {
  const { namespace, name = '' } = state?.project.metadata ?? {}
  const can = input.agents.filter(inProject(namespace ?? name)).filter((a) => {
    const { roles, stopped } = a.spec.external ?? {}
    return roles?.includes('planner') && !stopped && findCondition(a.status?.conditions, 'Connected')?.status === 'True'
  })
  return can.find((a) => a.spec.external?.delegateOf === input.me) ?? can[0]
}

/** An AI to plan with: the person's own, or thopus' agents with a model key. */
function aiStep(input: SetupInput, state: ProjectState | undefined, key: SetupStep): SetupStep {
  if (key.state === 'done') return key
  const ai = connectedAI(input, state)
  if (ai)
    return {
      ...key,
      state: 'done',
      go: undefined,
      detail: `${whoseAI(ai, input.me)} is connected, and can plan your app.`,
    }
  // It is connected as somebody, to a project.
  if (!input.settings || input.signIn === 'none' || !state) return key
  const connect = 'Connect the one you already use, such as Claude Code on your subscription: it can plan your app.'
  const detail = input.secrets
    ? `${connect} Or add a model key: then thopus’ own agents plan, build and review.`
    : `${connect} For a model key, which this page can’t take, ask whoever installed thopus: then its own agents plan, build and review.`
  if (input.signIn === 'out') return { ...key, detail, go: { to: 'signIn', label: 'Sign in' } }
  return { ...key, detail, go: { to: 'connect', label: 'Connect your AI' }, or: key.go }
}

function keyStep(input: SetupInput, state: ProjectState | undefined): SetupStep {
  const step = { key: 'key' as const, title: 'Give thopus an AI' }
  if (!input.secrets) {
    if (hasRun(input))
      return { ...step, state: 'done', detail: 'The agents reach their models: they have worked with one.' }
    return {
      ...step,
      state: 'todo',
      detail: 'Agents think with a model you pay for. This page can’t take the key: whoever installed thopus sets it.',
    }
  }
  const held = new Map(input.secrets.map((s) => [s.name, new Set(s.keys.map((k) => k.key))]))
  const agents = ROLES.map((role) => state?.agents[role]).filter((a): a is Agent => Boolean(a))
  // An agent on a credential of its own, or on a model without a key, needs none here.
  const needs = agents.flatMap((agent) => {
    const keys = held.get(agent.spec.credentialsSecretRef?.name ?? '')
    const anyOf = keysOf(agent)
    return keys && anyOf ? [{ keys, anyOf }] : []
  })
  if (!agents.length) needs.push(...[...held.values()].slice(0, 1).map((keys) => ({ keys, anyOf: CLAUDE_KEYS })))
  const lacking = needs.find((n) => !n.anyOf.some((k) => n.keys.has(k)))
  if (!lacking) {
    const used = [...new Set(needs.map((n) => keyLabel(n.anyOf.find((k) => n.keys.has(k))!)))]
    return {
      ...step,
      state: 'done',
      detail: used.length
        ? `The agents use the ${used.join(' and ')} key. Nobody can read it back.`
        : 'The agents bring a key of their own, or need none.',
    }
  }
  const which = lacking.anyOf.length > 1 ? '' : ` They need the ${keyLabel(lacking.anyOf[0])} key.`
  return {
    ...step,
    state: 'todo',
    detail: `Agents think with a model you pay for.${which} Nobody can read the key back.`,
    go:
      input.signIn === 'in'
        ? { to: 'section', section: 'keys', label: 'Add a key' }
        : { to: 'signIn', label: 'Sign in' },
  }
}

function budgetStep(input: SetupInput, state: ProjectState | undefined, real: boolean): SetupStep {
  const step = { key: 'budget' as const, title: 'Set a daily budget' }
  if (!state) return { ...step, state: 'todo', detail: 'Comes after the project: the budget is for all its apps.' }
  const { project } = state
  const ns = project.metadata.namespace ?? project.metadata.name
  const budget = project.spec?.dailyBudgetUSD
  if (budget)
    return { ...step, state: 'done', detail: `The apps of ${titleOf(project)} may cost $${budget} a day, together.` }
  if (input.noLimit?.has(ns))
    return {
      ...step,
      state: 'done',
      detail: `You said no limit for ${titleOf(project)}. Projects & budgets has one whenever you want it.`,
    }
  const detail =
    'What all apps of the project may cost a day. Once that is spent, no new work starts until the next day.'
  if (input.signIn === 'none') return { ...step, state: 'none', detail }
  const go: SetupGo =
    input.signIn === 'in'
      ? { to: 'section', section: 'projects', label: 'Set one' }
      : { to: 'signIn', label: 'Sign in' }
  // An app under way did without: it can still be set, and isn't missing.
  if (real) return { ...step, state: 'none', detail, go }
  return { ...step, state: 'todo', detail, go, ...(input.signIn === 'in' ? { noLimit: ns } : {}) }
}

/** The list, and how much of it is left. */
export function setupReport(input: SetupInput): SetupReport {
  const real = input.problems.some((p) => isReal(p, input.agents))
  const ordered = [...input.projects].sort(
    (a, b) => Number(inProject(input.namespace ?? '')(b)) - Number(inProject(input.namespace ?? '')(a)),
  )
  const states = ordered.map((p) => projectState(input, p))
  const chosen = states.find((s) => !s.missing) ?? states[0]

  const signIn: SetupStep = { key: 'signIn', title: 'Sign in', state: 'todo', detail: '' }
  if (input.signIn === 'none') {
    signIn.state = 'none'
    signIn.detail = 'This thopus signs nobody in. Whoever installed it can turn that on.'
  } else if (input.signIn === 'in') {
    signIn.state = 'done'
    signIn.detail = 'You are signed in. What you change here is made as you.'
  } else if (real) {
    signIn.state = 'done'
    signIn.detail = 'An app is under way. Sign in yourself to change anything.'
  } else {
    signIn.detail = 'Everyone can read this page. Changing something takes a person.'
    signIn.go = { to: 'signIn', label: 'Sign in' }
  }

  const project: SetupStep = { key: 'project', title: 'Project, Git host and agents', state: 'todo', detail: '' }
  if (!chosen && input.settings && input.signIn !== 'none') {
    project.detail = 'There is no project yet. One holds your apps, and thopus brings its Git host and agents.'
    project.go =
      input.signIn === 'in'
        ? { to: 'section', section: 'projects', label: 'New project', make: true }
        : { to: 'signIn', label: 'Sign in' }
  } else if (!chosen) {
    project.detail = 'There is no project yet. Whoever installed thopus adds one.'
    project.go = { to: 'section', section: 'projects', label: 'What it takes' }
  } else if (chosen.missing) {
    project.detail = chosen.missing.text
    project.go = { to: 'section', section: chosen.missing.section, label: chosen.missing.label ?? 'What it takes' }
  } else {
    project.state = 'done'
    project.detail = `${titleOf(chosen.project)} is ready, with a planner, an implementer and a reviewer.`
  }

  const key = keyStep(input, chosen)
  const ai = aiStep(input, chosen, key)

  const idea: SetupStep = { key: 'idea', title: 'Enter your first idea', state: 'todo', detail: '' }
  if (real) {
    idea.state = 'done'
    idea.detail = 'An app is under way with agents that use a model.'
  } else if (project.state !== 'done') {
    idea.detail = 'Comes after the project: an idea belongs to one.'
  } else if (ai.state !== 'done' && input.secrets) {
    idea.detail = 'Comes after the AI: without one nobody can plan it.'
  } else {
    idea.detail = 'Three sentences are enough. thopus asks what it can’t know.'
    idea.go = input.signIn === 'out' ? { to: 'signIn', label: 'Sign in' } : { to: 'idea', label: 'New idea' }
  }

  const steps = [signIn, project, ai, budgetStep(input, chosen, real), idea]
  const todo = steps.filter((s) => s.state === 'todo')
  return { steps, left: todo.length, next: todo.find((s) => s.go), extras: extras(input, key) }
}

function extras(input: SetupInput, key: SetupStep): SetupExtra[] {
  const outside = (input.gitProviders ?? []).find((p) => ['github', 'gitlab'].includes(p.spec.provider ?? ''))
  const places = input.deployTargets.length
  const chat = input.chats.length > 0
  const reviews = key.state === 'done'
  return [
    {
      key: 'review',
      title: 'Build and review what is planned',
      detail: reviews
        ? 'thopus’ own agents have a model for it.'
        : 'A reviewer decides what is merged, so it runs inside thopus. It needs a model key, or a model server of yours. Your own AI can’t review.',
      done: reviews,
      section: 'keys',
      ...(key.go?.to === 'section' ? { label: 'Add a key' } : {}),
    },
    {
      key: 'git',
      title: 'Use GitHub or GitLab',
      detail: outside
        ? `A project keeps its code on ${gitHostName(outside)}.`
        : input.gitProviders?.some((p) => gitHostName(p) === 'Built-in Git host')
          ? 'Now your code is on the built-in Git host.'
          : 'No project keeps its code there yet.',
      done: Boolean(outside),
      section: 'git',
    },
    {
      key: 'environments',
      title: 'Say where apps go',
      detail: places
        ? `Releases can go to ${places === 1 ? '1 place' : `${places} places`}.`
        : 'A place that a release is put, such as AWS or GitHub.',
      done: places > 0,
      section: 'environments',
    },
    {
      key: 'chat',
      title: 'Answer from chat',
      detail: chat ? 'A project is connected to a chat.' : 'Questions and approvals in Slack or Matrix.',
      done: chat,
      section: 'chat',
    },
    {
      key: 'people',
      title: 'Let more people in',
      detail:
        input.signIn === 'none' || input.builtIn
          ? 'Needs your sign-in provider and an address. Whoever runs the install does it.'
          : 'People sign in with your sign-in provider.',
      done: input.signIn !== 'none' && !input.builtIn,
      section: 'access',
    },
  ]
}

/** "3 steps to your first real app". */
export function setupTitle(left: number): string {
  if (!left) return 'Ready for real apps'
  return `${left === 1 ? '1 step' : `${left} steps`} to your first real app`
}
