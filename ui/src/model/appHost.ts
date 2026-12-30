// The Git host a new app's repositories go to (#982): which of a project's is chosen first, and what each is called.

import type { GitProvider } from '../k8s/types'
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
