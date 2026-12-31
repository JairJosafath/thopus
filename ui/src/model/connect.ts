// Connecting a person's own AI (docs/plans/done/plan-with-your-own-ai.md, step 10; #962): the code, the names, the lines to
// copy, and what the page says of a connection. The code is made here, goes out in one request, and is kept nowhere.

import { ApiError } from '../k8s/watch'
import { SettingsError } from '../k8s/settings'
import { findCondition, type Agent, type Condition, type GitProvider } from '../k8s/types'
import { quoted } from './agentFile'
import { timeAgo } from './describe'
import { compareText } from './order'
import { failureOf, type Failure } from './settingsFailure'
import type { EntryState } from './settingsState'

/** What to tell the AI once it is connected. */
export const START_WORDS = 'Plan what thopus has for me'
/** The address the built-in Git host has on a machine that keeps it open (`--open git`). */
export const LOCAL_GIT = 'http://localhost:3000'
export const OPEN_GIT = 'bash quickstart.sh --open git'

const base64url = (bytes: Uint8Array) =>
  btoa(String.fromCharCode(...bytes))
    .replaceAll('+', '-')
    .replaceAll('/', '_')

/** A one-time code: 192 random bits, as 32 characters. */
export function newCode(): string {
  return base64url(crypto.getRandomValues(new Uint8Array(24)))
}

/** Small letters and digits that nobody mixes up when they type one over. */
const CLEAR = 'abcdefghjkmnpqrstuvwxyz23456789'
const ACCOUNT_MAX = 40

/**
 * A free name for an AI, the same for its account: `webshop-my-ai-7k2pq`. The end is new each time, as an account keeps
 * its name for good: also after a stop, and also for a project that is gone.
 */
export function newName(project: string, agents: Agent[]): string {
  const taken = new Set(agents.flatMap((a) => [a.metadata.name, a.spec.external?.account?.toLowerCase()]))
  for (;;) {
    const end = Array.from(crypto.getRandomValues(new Uint8Array(5)), (b) => CLEAR[b % CLEAR.length]).join('')
    const tail = `my-ai-${end}`
    const head = project.slice(0, ACCOUNT_MAX - tail.length - 1).replace(/-+$/, '')
    const name = `${head}-${tail}`
    if (!taken.has(name)) return name
  }
}

/** Where an AI of a project signs in, and whether thopus makes its account there. */
export interface ConnectHost {
  host: GitProvider
  /** With a code. Otherwise the person brings the account, and its token. */
  makes: boolean
}

/** The oldest host that makes accounts, as the operator picks it; else the oldest there is. */
export function connectHost(hosts: GitProvider[], project: string): ConnectHost | undefined {
  const made = (h: GitProvider) => h.metadata.creationTimestamp ?? ''
  const near = hosts
    .filter((h) => h.metadata.namespace === project)
    .sort((a, b) => compareText(made(a), made(b)) || compareText(a.metadata.name, b.metadata.name))
  const makes = near.find((h) => (h.spec.provider ?? 'gitea') === 'gitea')
  const host = makes ?? near[0]
  return host && { host, makes: Boolean(makes) }
}

const KNOWN_HOSTS: Record<string, string> = { github: 'github.com', gitlab: 'gitlab.com' }

/** The line that connects a machine. It asks for the code, or for a token, and never has one in it. */
export function connectLine(host: GitProvider, address: URL, account: string, coded: boolean): string {
  const { provider = 'gitea' } = host.spec
  const own = KNOWN_HOSTS[provider]
  return [
    'thopus connect',
    quoted(address.href.replace(/\/+$/, '')),
    quoted(account),
    `--operator ${quoted(host.status?.operatorLogin ?? '')}`,
    ...(own && address.hostname !== own ? [`-provider ${provider}`] : []),
    ...(!own && !coded ? ['-token'] : []),
  ].join(' ')
}

export const disconnectLine = (account: string) => `thopus disconnect ${quoted(account)}`

/** The tools a person's AI may be, each with its own line that gives it thopus' tools. */
export const AI_TOOLS = [
  { value: 'claude-code', label: 'Claude Code', line: 'claude mcp add --scope user thopus -- thopus mcp' },
  { value: 'codex', label: 'Codex', line: 'codex mcp add thopus -- thopus mcp' },
  { value: 'gemini-cli', label: 'Gemini CLI', line: 'gemini mcp add -s user thopus thopus mcp' },
  { value: 'other', label: 'Another one', line: 'thopus mcp' },
] as const
export type AITool = (typeof AI_TOOLS)[number]['value']

/** "13:00", or with the day where that isn't today. */
export function clock(at: number, now: number): string {
  const d = new Date(at)
  const time = d.toLocaleTimeString('en-GB', { hour: '2-digit', minute: '2-digit' })
  if (d.toDateString() === new Date(now).toDateString()) return time
  return `${d.toLocaleDateString('en-GB', { day: 'numeric', month: 'long' })}, ${time}`
}

export type ConnectStage =
  /** thopus hasn't said anything of the connection as it is asked for now. */
  | 'asked'
  /** The account is there and the code works. */
  | 'waiting'
  | 'connected'
  /** An account of the person's own, which has done nothing yet. */
  | 'unseen'
  /** Over: it takes a new code, or its holder, to start again. */
  | 'over'
  | 'stopped'
  /** The Git host didn't answer: thopus goes on trying. */
  | 'unreached'

export interface ConnectState extends EntryState {
  stage: ConnectStage
  /** thopus doesn't take this account, so connecting again takes another one. */
  otherAccount?: boolean
}

/** Whether what thopus last said is about the connection as it was before its last change. */
function stale(agent: Agent, condition: Condition | undefined): boolean {
  const { generation } = agent.metadata
  if (!condition) return true
  return Boolean(condition.observedGeneration && generation && condition.observedGeneration < generation)
}

/** What a person reads of an outside agent's connection, and what to do about it. */
export function connectState(agent: Agent, now: number): ConnectState {
  const condition = findCondition(agent.status?.conditions, 'Connected')
  const { stopped, codeSecretRef } = agent.spec.external ?? {}
  const { accountMade, codeExpiresAt, lastSignAt } = agent.status?.external ?? {}
  const say = (
    stage: ConnectStage,
    tone: EntryState['tone'],
    label: string,
    detail: string,
    more: Partial<ConnectState> = {},
  ): ConnectState => ({ stage, tone, label, detail, works: stage === 'connected', condition, ...more })

  if (stopped) {
    if (stale(agent, condition) || condition?.reason === 'HostNotReached')
      return say(
        'stopped',
        'waiting',
        'Being stopped',
        condition?.reason === 'HostNotReached' && !stale(agent, condition)
          ? 'It gets no work any more. The Git host doesn’t answer, so its login there may still work: thopus tries again until it is ended.'
          : 'It gets no work any more. thopus is ending its access.',
      )
    if (!codeSecretRef)
      return say(
        'stopped',
        'unknown',
        'Stopped',
        'It gets no work. Its account is your own, so end its token on the Git host yourself: thopus never had it.',
      )
    return say(
      'stopped',
      'unknown',
      'Stopped',
      accountMade ? 'It gets no work, and its login on the Git host is ended.' : 'It gets no work.',
    )
  }
  if (stale(agent, condition))
    return say(
      'asked',
      'waiting',
      'Being prepared',
      codeSecretRef ? 'thopus is making its account. That takes a few seconds.' : 'thopus is looking at its account.',
    )
  const until = codeExpiresAt ? Date.parse(codeExpiresAt) : undefined
  const over = () =>
    say('over', 'error', 'Not connected', 'Its code is used up or its hour is over. Ask for a new code to connect it.')
  switch (condition?.reason) {
    case 'Connected':
      return say(
        'connected',
        'ok',
        'Connected',
        lastSignAt
          ? `Last sign of life ${timeAgo(lastSignAt, now)}. thopus can’t see whether it runs now.`
          : 'It gets work when an app is planned by it. It has given no sign of work yet.',
      )
    case 'WaitingForCode':
      if (!accountMade) return say('asked', 'waiting', 'Being prepared', 'thopus is making its account.')
      if (until !== undefined && until <= now) return over()
      return say(
        'waiting',
        'waiting',
        'Waiting for the code',
        `Nobody has used the code yet.${until ? ` After ${clock(until, now)}, ask for a new one.` : ''}`,
      )
    case 'CodeExpired':
      return over()
    case 'CodeRefused':
      return say('over', 'error', 'Code not taken', 'thopus couldn’t use the code. Ask for a new one.')
    case 'AccountRefused':
      return say(
        'over',
        'error',
        'Account not taken',
        'thopus can’t use this account: the name is taken, or somebody changed it on the Git host. Ask for a new code, which comes with a new name.',
        { otherAccount: true },
      )
    case 'WaitingForSign':
      return say(
        'unseen',
        'waiting',
        'No sign yet',
        'Its account is your own, so thopus sees it once it takes its first work.',
      )
    case 'HostNotReached':
      return say(
        'unreached',
        'error',
        'Git host doesn’t answer',
        'thopus tries again by itself. If this stays, look at Settings, Git hosts.',
      )
    default:
      return say('unreached', 'unknown', 'Not known', 'thopus says nothing of it that this page understands.')
  }
}

/** A code on the page that made it: the Secret it is in, and the one the agent named before. */
export interface MadeCode {
  value: string
  secret?: string
  before?: string
}

/** Whether a code this page still holds is of use: not once it is used, over, stopped, or replaced on another page. */
export function codeStands(made: MadeCode, agent: Agent | undefined, state: ConnectState | undefined): boolean {
  if (!agent || !state) return true
  const named = agent.spec.external?.codeSecretRef?.name
  // The page hears of its own write a moment later.
  if (named !== made.secret) return named === made.before
  return state.stage === 'asked' || state.stage === 'waiting' || state.stage === 'unreached'
}

/** Whether another code took the place of the one this page made. */
export function replaced(made: MadeCode, agent: Agent | undefined): boolean {
  const named = agent?.spec.external?.codeSecretRef?.name
  return Boolean(agent) && named !== made.secret && named !== made.before
}

/** The refusal of a connection in words: what is there now, and what a second try does. */
export function connectFailure(err: unknown): Failure {
  const own = err instanceof Error ? err.message : String(err)
  const code = err instanceof ApiError ? err.code : undefined
  const step = err instanceof SettingsError ? err.step : undefined
  const say = (message: string): Failure => ({ message, detail: own, signIn: false })
  if (code !== 401) {
    if (step === 'check' && code === 409)
      return say('There is one with that name already, so nothing was made. Choose another name.')
    if (step === 'note') return say('It stopped before the code was stored, so nothing changed. Try again.')
    if (step === 'token')
      return say('It stopped while the code was being stored. Nothing uses that code. Try again: you get a new one.')
    if (step === 'entry' && code === 502)
      return say(
        'The last step had no answer, so it may have been made, with a code that this page no longer has. Look at the list first: if it is there, open it and ask for a new code.',
      )
    if (step === 'entry')
      return say(
        'It stopped at the last step, so nothing changed. The code it stored opens nothing, and thopus removes it. Try again: you get a new one.',
      )
  }
  return failureOf(err, false)
}
