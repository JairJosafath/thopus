// A project's Git host in words (#933). Whether it works is settingsState.ts's.

import type { GitProvider } from '../k8s/types'

/** Whether the address is one only the cluster reaches: the Git host that came with thopus. */
function inCluster(url = ''): boolean {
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

/** Whether it is the Git host that came with thopus, whose token the install keeps. */
export function isBuiltIn(provider: GitProvider): boolean {
  return gitHostName(provider) === 'Built-in Git host'
}
