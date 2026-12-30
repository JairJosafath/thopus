// A project's Git host in words, and whether it works (#933). A GitProvider
// has no Ready condition: it works once the host has answered the operator
// (status.operatorLogin) and nothing says agents can't get a credential there
// (AgentAccess).

import { findCondition, type GitProvider } from '../k8s/types'
import type { Tone } from './describe'

/** Whether the address is one only the cluster reaches: the Git host that came with thopus. */
function inCluster(url: string): boolean {
  try {
    return /\.svc(\.|$)/.test(new URL(url).hostname)
  } catch {
    return false
  }
}

/** What the host is called: GitHub, GitLab, Gitea, or the built-in Git host. */
export function gitHostName(provider: GitProvider): string {
  if (provider.spec.provider === 'github') return 'GitHub'
  if (provider.spec.provider === 'gitlab') return 'GitLab'
  return inCluster(provider.spec.url) ? 'Built-in Git host' : 'Gitea'
}

/** Whether the host works for agents, and the word for it. */
export function gitHostState(provider: GitProvider): { works: boolean; label: string; tone: Tone } {
  if (!provider.status?.operatorLogin) return { works: false, label: 'Has not answered yet', tone: 'waiting' }
  if (findCondition(provider.status.conditions, 'AgentAccess')?.status === 'False')
    return { works: false, label: 'Agents can’t sign in there', tone: 'error' }
  return { works: true, label: 'Working', tone: 'ok' }
}
