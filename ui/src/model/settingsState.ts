// Whether a Git host, an environment or a chat works, and how far a new project is (#945), in words (#940): from its conditions, with what
// to do when it doesn't. A condition's own reason and message name Kubernetes
// objects, so only Advanced shows those.

import {
  findCondition,
  type Chat,
  type Condition,
  type DeployTarget,
  type GitProvider,
  type Project,
} from '../k8s/types'
import type { Tone } from './describe'

export interface EntryState {
  works: boolean
  label: string
  tone: Tone
  /** What it means and what to do; none when it works. */
  detail?: string
  /** The condition it was read from, for Advanced. */
  condition?: Condition
}

/** Whether the condition is about the entry as it was before its last change. */
export function stale(o: { metadata: { generation?: number } }, c: Condition | undefined): boolean {
  return Boolean(c?.observedGeneration && o.metadata.generation && c.observedGeneration < o.metadata.generation)
}

export const checking = (condition?: Condition): EntryState => ({
  works: condition?.status === 'True',
  label: 'Being checked',
  tone: 'waiting',
  detail: 'It changed, and thopus has not reported on it since. That takes about a minute.',
  condition,
})

const HOST_FAULTS: Record<string, string> = {
  NeedsGitHubApp: 'The agents need a GitHub App of their own. Replace the token, and give the App too.',
  GitHubAppInvalid:
    'GitHub doesn’t take the agents’ App. Check its ID, its key and where it is installed, then replace the token.',
  NeedsProjectAccessTokens:
    'The agents need project access tokens, which this GitLab doesn’t offer: gitlab.com has them from Premium.',
}

/** Whether the host takes thopus's own token (#981). */
const TOKEN_FAULTS: Record<string, string> = {
  SecretMissing: 'Its token is gone. Replace the token.',
  SecretIncomplete: 'Its token is empty, or has a line break in it. Replace the token.',
  CredentialRefused:
    'The host refused the token: it is wrong, expired or revoked. Make a new one there, then replace the token.',
  GitHubAppRefused:
    'GitHub takes the token, but not the agents’ App. Check the App’s ID and make a new key for it, then replace the token.',
}

/** A Git host has no word of its own that it is ready: it works once it answered and lets agents in. */
export function gitHostState(host: GitProvider): EntryState {
  const { conditions, operatorLogin } = host.status ?? {}
  const token = findCondition(conditions, 'CredentialsValid')
  const agents = findCondition(conditions, 'AgentAccess')
  const events = findCondition(conditions, 'Events')
  if (stale(host, token)) return checking(token)
  if (token?.status === 'False')
    return {
      works: false,
      label: token.reason === 'GitHubAppRefused' ? 'Agents can’t sign in there' : 'thopus can’t sign in there',
      tone: 'error',
      detail: TOKEN_FAULTS[token.reason ?? ''] ?? 'The host doesn’t take the token. Replace the token.',
      condition: token,
    }
  if (!operatorLogin)
    return {
      works: false,
      label: 'Has not answered yet',
      tone: 'waiting',
      detail:
        'thopus could not sign in there so far, and tries again every ten minutes. If this stays, check the address and replace the token.',
      condition: events?.status === 'False' ? events : undefined,
    }
  if (stale(host, agents)) return checking(agents)
  if (agents?.status === 'False')
    return {
      works: false,
      label: 'Agents can’t sign in there',
      tone: 'error',
      detail:
        HOST_FAULTS[agents.reason ?? ''] ??
        'thopus could not make the agents a sign-in of their own there. It tries again.',
      condition: agents,
    }
  // The host takes the token, or never said that it doesn't: a right it lacks shows here.
  if (events?.reason === 'RegisterFailed')
    return {
      works: true,
      label: 'Working, with a fault',
      tone: 'waiting',
      detail:
        'The host refused or didn’t answer the last time thopus asked it to announce changes. If agents stop too, replace the token.',
      condition: events,
    }
  return { works: true, label: 'Working', tone: 'ok', condition: agents }
}

const PLACE_FAULTS: Record<string, string> = {
  SecretMissing: 'Its token is gone. Replace the token.',
  SecretIncomplete: 'Part of its token is missing. Replace the token.',
  CredentialRefused: 'The place refused the token, or the token may not do enough there. Replace the token.',
  Unreachable: 'thopus could not reach it. It tries again; if this stays, check the address.',
}

export function environmentState(target: DeployTarget): EntryState {
  const ready = findCondition(target.status?.conditions, 'Ready')
  if (!ready)
    return {
      works: false,
      label: 'Not checked yet',
      tone: 'unknown',
      detail: 'thopus looks at a new environment within about a minute.',
    }
  if (stale(target, ready)) return checking(ready)
  if (ready.status === 'True') return { works: true, label: 'Ready', tone: 'ok', condition: ready }
  const argo = target.spec.argoCD && ready.reason !== 'Unreachable'
  return {
    works: false,
    label: 'Not ready',
    tone: 'error',
    detail: argo
      ? 'Argo CD doesn’t take thopus’s releases here. Whoever runs the cluster can see why.'
      : (PLACE_FAULTS[ready.reason ?? ''] ?? 'thopus can’t ship there now. It checks again by itself.'),
    condition: ready,
  }
}

function chatFault(reason: string | undefined, slack: boolean): string {
  switch (reason) {
    case 'SecretMissing':
      return 'The bot’s token is gone. Replace the token.'
    case 'SecretIncomplete':
      return 'Part of the bot’s token is missing. Replace the token.'
    case 'HomeserverUnset':
      return slack
        ? 'This thopus was installed without Slack. Whoever installed it turns chat on.'
        : 'This thopus was installed without a homeserver. Whoever installed it sets one.'
    case 'CredentialRefused':
      return `${slack ? 'Slack' : 'The homeserver'} refused the bot’s token. Replace the token.`
    case 'ScopeMissing':
      return 'The Slack app lacks a right. Add the ones listed when you replace the token, install the app again, then replace the token.'
    case 'Unreachable':
      return 'thopus could not reach it. It tries again by itself.'
    case 'AliasTaken':
      return 'Someone else has rooms with these names. The names can’t change here: free them on the chat’s side.'
    case 'Duplicate':
      return 'This project has another chat, which is the one in use. This one does nothing.'
    case 'HostNotSupported':
      return 'This version of thopus doesn’t know this chat app.'
    default:
      return 'The chat doesn’t work now. thopus tries again by itself.'
  }
}

export function chatState(chat: Chat): EntryState {
  const ready = findCondition(chat.status?.conditions, 'Ready')
  if (!ready)
    return {
      works: false,
      label: 'Not checked yet',
      tone: 'unknown',
      detail: 'thopus makes the rooms within a few minutes. If this stays, chat may be off in this install.',
    }
  if (stale(chat, ready)) return checking(ready)
  if (ready.status === 'True') return { works: true, label: 'Working', tone: 'ok', condition: ready }
  return {
    works: false,
    label: 'Not working',
    tone: 'error',
    detail: chatFault(ready.reason, chat.spec.host === 'slack'),
    condition: ready,
  }
}

export interface StarterState extends EntryState {
  /** thopus is at it: the state changes by itself. */
  running?: boolean
  /** Another try can help. */
  again?: boolean
}

/** Why the setup of a project failed, by words of the operator's message (internal/model/starter.go), and what to do. */
export const STARTER_CAUSES: { said: string; detail: string; name?: boolean }[] = [
  {
    said: "doesn't take the name",
    detail:
      'The Git host doesn’t take this name: it is reserved there, or it is somebody’s account. Make a new project with another name.',
    name: true,
  },
  {
    said: 'already has an organization',
    detail:
      'The Git host has something else with this name already, perhaps a deleted project’s code. Make a new project with another name, or have whoever runs the Git host rename or delete it, then try again.',
  },
  { said: "Git host didn't answer", detail: 'The Git host didn’t answer. Wait until it runs, then try again.' },
  {
    said: "templates of this release aren't on the Git host yet",
    detail:
      'The Git host doesn’t have what new apps start from yet. After an install or an upgrade that takes a few minutes: then try again.',
  },
  { said: 'deleted or made again', detail: 'The project was deleted or made again meanwhile. Try again.' },
  {
    said: 'took too long',
    detail: 'It took too long. Try again. If it happens twice, whoever installed thopus can see why.',
  },
  {
    said: "can't start it",
    detail:
      'thopus could not start it, and tries again by itself. If this stays, whoever installed thopus can see why.',
  },
]
const STARTER_UNKNOWN = {
  detail: 'Something went wrong. Try again. If it happens twice, whoever installed thopus can see why.',
  name: false,
}

/** How far thopus is with setting up a project that was made here; undefined for one that came with the install. */
export function starterState(project: Project): StarterState | undefined {
  if (!project.spec?.starter) return undefined
  const condition = findCondition(project.status?.conditions, 'Started')
  const { reason, message = '' } = condition ?? {}
  if (!condition || reason === 'Starting')
    return {
      works: false,
      running: true,
      label: 'Being set up',
      tone: 'progress',
      detail:
        'thopus gives it a place on the Git host and its agents. That takes a few minutes, and goes on when you leave this page.',
      condition,
    }
  const cause = STARTER_CAUSES.find((c) => message.includes(c.said)) ?? STARTER_UNKNOWN
  switch (reason) {
    case 'Started':
      return { works: true, label: 'Ready', tone: 'ok', condition }
    case 'NeedsGitHost':
      return {
        works: false,
        label: 'Needs a Git host',
        tone: 'waiting',
        detail: 'It has its agents. Connect a Git host for its code in Git hosts.',
        condition,
      }
    case 'UpdateFailed':
      return {
        works: true,
        again: !cause.name,
        label: 'Working, not up to date',
        tone: 'waiting',
        detail: `The project works, and its last update failed. ${cause.detail}`,
        condition,
      }
    case 'NoUpdates':
      return {
        works: true,
        label: 'Working, no updates',
        tone: 'waiting',
        detail:
          'The project works. This install no longer brings it new versions of its agents: whoever installed thopus can turn that on.',
        condition,
      }
    case 'StartFailed':
      return {
        works: false,
        again: !cause.name,
        label: 'Couldn’t be set up',
        tone: 'error',
        detail: cause.detail,
        condition,
      }
    default:
      return {
        works: false,
        label: 'Not set up',
        tone: 'error',
        detail: 'This thopus can’t set up a project from here. Whoever installed it does that.',
        condition,
      }
  }
}
