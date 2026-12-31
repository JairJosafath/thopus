// The Git host an app's repositories go to (#982): which of a project's is chosen first, and what each is called. And the
// repository that a person has there already (#994).

import type { GitProvider } from '../k8s/types'
import { isInClusterURL } from '../lib/gitLinks'
import { gitHostName } from './gitHost'
import { gitHostState } from './settingsState'

/** The Git host an app gets when it names none: the CRD's default (docs/guides/github.md). */
export const USUAL_HOST = 'gitea'

/** The host chosen first: the usual one while it works, else the first that works, else the usual one or the first. */
export function firstHost(hosts: GitProvider[]): GitProvider | undefined {
  const usual = hosts.find((h) => h.metadata.name === USUAL_HOST)
  const order = usual ? [usual, ...hosts.filter((h) => h !== usual)] : hosts
  return order.find((h) => gitHostState(h).works) ?? order[0]
}

/** What a host is called where one is chosen: "GitHub (work)", as two can be of one kind. */
export function hostTitle(host: GitProvider): string {
  return `${gitHostName(host)} (${host.metadata.name})`
}

/** The host as a choice in a list; one that doesn't work says so. */
export function hostOption(host: GitProvider): string {
  const state = gitHostState(host)
  return state.works ? hostTitle(host) : `${hostTitle(host)}: ${state.label}`
}

/** The file with which a repository's people say that a project may work there (docs/design.md, "Adopting from the Problem"). */
export const YES_FILE = '.thopus.yaml'

/** Where a Git host that names no address is. */
const PUBLIC: Record<string, string> = { github: 'https://github.com', gitlab: 'https://gitlab.com' }

/**
 * The repository a person says they have (#994), from its name, `owner/name` or any address in it, as the bare name
 * the operator takes: always one of the host's owner. A name of another owner or host would silently mean another
 * repository, so it says `why` not; so does a name that no part can have. Neither for nothing typed.
 */
export function askedRepository(typed: string, host: GitProvider | undefined): { name?: string; why?: string } {
  let path = typed.trim().replace(/^(?:ssh:\/\/)?git@([^:/]+)[:/]/, 'https://$1/')
  if (!path) return {}
  const base = host ? parse(host.spec.url || PUBLIC[host.spec.provider ?? '']) : undefined
  if (/^https?:\/\//i.test(path)) {
    const url = parse(path)
    if (!url) return { why: 'That is no address of a repository.' }
    // The browser's address of a Git host inside the cluster isn't known here: its owner is checked alone.
    if (host && base && !isInClusterURL(base.href) && url.hostname !== base.hostname)
      return { why: `That address is not on ${hostTitle(host)}, the Git host chosen here.` }
    const under = base?.pathname.replace(/\/$/, '') ?? ''
    path = url.pathname.startsWith(`${under}/`) ? url.pathname.slice(under.length) : url.pathname
  }
  const parts = path.split('/').filter(Boolean)
  let name = parts[0] ?? ''
  if (parts.length > 1) {
    const owner = host?.spec.owner.split('/') ?? parts.slice(0, 1)
    const itsOwn = owner.every((o, i) => parts[i]?.toLowerCase() === o.toLowerCase())
    if (!itsOwn || !parts[owner.length])
      return { why: `On this Git host thopus works in only the repositories of ${owner.join('/')}.` }
    name = parts[owner.length]
  }
  name = name.replace(/\.git$/, '')
  if (!/^[a-z0-9]([-a-z0-9]*[a-z0-9])?$/.test(name))
    return { why: 'thopus takes a repository whose name has only small letters, digits and hyphens.' }
  if (name.length > 63) return { why: 'thopus takes a repository whose name has at most 63 characters.' }
  if (name.startsWith('problem-'))
    return { why: 'A name that starts with problem- is kept for the plans that thopus writes.' }
  return { name }
}

/** The page of a repository's Git host that adds YES_FILE to main; none where a browser can't open the repository. */
export function newFilePage(host: GitProvider | undefined, repository: string | undefined): string | undefined {
  const url = parse(repository)
  if (!host || !repository || !url || isInClusterURL(url.href)) return undefined
  const at = repository.replace(/\/$/, '')
  switch (host.spec.provider) {
    case 'github':
      return `${at}/new/main?filename=${YES_FILE}`
    case 'gitlab':
      return `${at}/-/new/main?file_name=${YES_FILE}`
    default:
      return `${at}/_new/main/?filename=${YES_FILE}`
  }
}

/** A web address, or undefined for anything else. */
function parse(url: string | undefined): URL | undefined {
  try {
    const parsed = new URL(url ?? '')
    return /^https?:$/.test(parsed.protocol) ? parsed : undefined
  } catch {
    return undefined
  }
}
