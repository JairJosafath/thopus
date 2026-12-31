// The file an outside agent's own machine reads instead of the cluster (#942;
// docs/guides/external-agents.md): what `thopus` needs of the crews that give it work, their parts and
// the Git host. Made in the browser from what the page has read, so it is in no
// request. It holds no token and doesn't name where one is. Read by
// internal/outside's ReadObjects; TestTheUIsFileIsRead942 reads the one agentFile.test.ts holds this to.

import type { Agent, Crew, GitProvider, Unit } from '../k8s/types'
import { workOf } from './agentSettings'

export const FILE_NAME = 'cluster.yaml'
const API_VERSION = 'factory.thopus.io/v1beta1'

export interface FileSource {
  crews: Crew[]
  units: Unit[]
  gitProviders: GitProvider[]
}

/** The Git hosts that the agent's work is on: `thopus` works with one at a time, so each has a file of its own. */
export function hostsOf(agent: Agent, from: FileSource): GitProvider[] {
  const units = unitsOf(agent, from)
  return from.gitProviders.filter(
    (h) => h.metadata.namespace === agent.metadata.namespace && units.some((u) => onHost(u, h)),
  )
}

const onHost = (unit: Unit, host: GitProvider) => unit.spec.gitProviderRef.name === host.metadata.name

function unitsOf(agent: Agent, from: FileSource): Unit[] {
  const names = new Set(workOf(agent, from.crews).map((w) => w.crew.spec.unitRef.name))
  return from.units.filter((u) => u.metadata.namespace === agent.metadata.namespace && names.has(u.metadata.name))
}

/** An address `thopus` takes: whole, http or https, with no user or password in it. */
export function hostAddress(typed: string): URL | undefined {
  try {
    const url = new URL(typed.trim())
    if (!/^https?:$/.test(url.protocol) || url.username || url.password || url.search || url.hash) return undefined
    return url
  } catch {
    return undefined
  }
}

/** The file for the agent's work on `host`, reached at `address` from its machine. */
export function clusterFile(agent: Agent, from: FileSource, host: GitProvider, address: URL): string {
  const namespace = agent.metadata.namespace
  const units = unitsOf(agent, from).filter((u) => onHost(u, host))
  const crews = [...new Set(workOf(agent, from.crews).map((w) => w.crew))].filter((c) =>
    units.some((u) => u.metadata.name === c.spec.unitRef.name),
  )
  const object = (kind: string, name: string, spec: object) => ({
    apiVersion: API_VERSION,
    kind,
    metadata: { name, namespace },
    spec,
  })
  const items = [
    object('GitProvider', host.metadata.name, {
      provider: host.spec.provider ?? 'gitea',
      url: address.href.replace(/\/+$/, ''),
      owner: host.spec.owner,
    }),
    ...units.map((u) =>
      object('Unit', u.metadata.name, {
        gitProviderRef: { name: u.spec.gitProviderRef.name },
        ...(u.spec.place ? { place: u.spec.place } : {}),
      }),
    ),
    ...crews.map((c) => object('Crew', c.metadata.name, { unitRef: { name: c.spec.unitRef.name } })),
  ]
  return `${JSON.stringify({ apiVersion: 'v1', kind: 'List', items }, null, 2)}\n`
}

/** A word for a shell: the Git host says its login, and it is text there, whatever it holds. */
export const quoted = (word: string) => (/^[\w.:/@-]+$/.test(word) ? word : `'${word.replaceAll("'", `'\\''`)}'`)

/** What to run on the agent's machine once the file is there. The token is typed there and never here; git's
 * own settings keep the name of the variable alone. */
export function folderCommands(host: GitProvider, address: URL, account: string): string {
  const git = (key: string) => `git config --global ${quoted(`credential.${address.origin}.${key}`)}`
  return [
    'mkdir -p shop && mv ~/Downloads/cluster.yaml shop/',
    `export THOPUS_OPERATOR=${quoted(host.status?.operatorLogin ?? '')}`,
    `export THOPUS_GIT_HOST=${quoted(address.origin)}`,
    "printf 'Token of the agent account: '; read -rs THOPUS_GIT_TOKEN; echo",
    'export THOPUS_GIT_TOKEN',
    `${git('username')} ${quoted(account)}`,
    `${git('helper')} '!f() { echo "password=$THOPUS_GIT_TOKEN"; }; f'`,
    'thopus next -C shop',
  ].join('\n')
}
