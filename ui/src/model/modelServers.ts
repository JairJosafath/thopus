// What Settings' Model servers says and sends (#994; docs/design.md, Model servers): a server's form and
// back, what is known of whether its address may be reached, and what goes with it when it is removed. The
// model proxy decides about an address when an agent calls it (internal/modelproxy/reach.go); this only
// says early what can be known.

import { SettingsError } from '../k8s/settings'
import type { ModelServer, ModelServers, ServerPrice, ServerSettings } from '../k8s/modelServers'
import type { Agent } from '../k8s/types'
import { plural } from './describe'
import type { Facts } from './removal'

/** The ways a server takes its key, as the form offers them. */
export const KEY_CHOICES = [
  { value: 'none', label: 'No' },
  { value: 'bearer', label: 'Yes, as most servers do' },
  { value: 'header:x-api-key', label: 'Yes, as Anthropic does' },
  { value: 'header:x-goog-api-key', label: 'Yes, as Google Gemini does' },
  { value: 'header', label: 'Yes, in a header with another name' },
]

export const PRICE_CHOICES = [
  { value: '', label: 'Choose…' },
  { value: 'unknown', label: 'I don’t know' },
  { value: 'free', label: 'It costs nothing' },
  { value: 'known', label: 'I know the price' },
]

type Values = Record<string, string>
const PRICES = ['input', 'output', 'cacheRead', 'cacheWrite'] as const

/** The form's values for a server that is there; an entry that can't be read starts empty. */
export function valuesOf({ url = '', auth = 'none', price }: ModelServer): Values {
  const known = KEY_CHOICES.some((c) => c.value === auth)
  const free = price && PRICES.every((k) => !price[k])
  return {
    url,
    auth: known ? auth : 'header',
    header: known ? '' : auth.slice('header:'.length),
    cost: url ? (price ? (free ? 'free' : 'known') : 'unknown') : '',
    ...Object.fromEntries(PRICES.map((k) => [k, free ? '' : String(price?.[k] ?? '')])),
  }
}

function amount(text: string): number {
  if (!/^\d+([.]\d+)?$/.test(text)) throw new SettingsError(422, 'Write a price as a number, such as 1.25', 'form')
  return Number(text)
}

/** What the form sends; throws a sentence for a price that is no number. */
export function settingsOf(v: Values): ServerSettings {
  const price = (): ServerPrice | null => {
    if (v.cost === 'free') return { input: 0, output: 0 }
    if (v.cost !== 'known') return null
    return Object.fromEntries(PRICES.filter((k) => v[k]).map((k) => [k, amount(v[k])])) as unknown as ServerPrice
  }
  return { url: v.url, auth: v.auth === 'header' ? `header:${v.header}` : v.auth, price: price() }
}

/** Whether a change needs the key typed again: no key is stored that was given for this address. */
export function needsKey(seen: ModelServer | undefined, url: string): boolean {
  return !seen?.url || seen.auth === 'none' || seen.url !== url.trim()
}

const dollars = (n: number) => `$${n.toLocaleString('en-US', { maximumFractionDigits: 6 })}`

/** "$1.25 in, $10 out", and what cached tokens cost when that is said. */
export function priceText(price: ServerPrice | undefined): { text: string; detail?: string } {
  if (!price) return { text: 'Not known', detail: 'Work with a budget waits for it.' }
  if (PRICES.every((k) => !price[k])) return { text: 'Free' }
  const cached = [
    ...(price.cacheRead === undefined ? [] : [`${dollars(price.cacheRead)} read`]),
    ...(price.cacheWrite === undefined ? [] : [`${dollars(price.cacheWrite)} written`]),
  ]
  return {
    text: `${dollars(price.input)} in, ${dollars(price.output)} out`,
    detail: cached.length ? `Cached: ${cached.join(', ')}` : undefined,
  }
}

/* Where an address is. */

/**
 * `never`, no server may be there; `refused`, private and the install doesn't allow it; `unsure`, private or
 * likely so, and what the install allows can't be told; `fine`, nothing speaks against it.
 */
export type Reach = 'fine' | 'refused' | 'unsure' | 'never'

const NEVER_4 = ['0.0.0.0/8', '127.0.0.0/8', '169.254.0.0/16', '224.0.0.0/3', '100.100.100.200/32', '168.63.129.16/32']
const PRIVATE_4 = [
  '10.0.0.0/8',
  '172.16.0.0/12',
  '192.168.0.0/16',
  '100.64.0.0/10',
  '192.0.0.0/24',
  '192.0.2.0/24',
  '198.18.0.0/15',
  '198.51.100.0/24',
  '203.0.113.0/24',
]

const number4 = (ip: string): number | undefined =>
  /^\d{1,3}(\.\d{1,3}){3}$/.test(ip) ? ip.split('.').reduce((n, part) => n * 256 + Number(part), 0) : undefined

/** Whether an IPv4 address is in a range such as 10.0.0.0/8, or is the address given. */
function within(ip: number, range: string): boolean {
  const [base, bits = '32'] = range.split('/')
  const from = number4(base)
  const size = 2 ** (32 - Number(bits))
  return from !== undefined && Math.floor(ip / size) === Math.floor(from / size)
}

/** The host of an address, as a name or an IP without its brackets; undefined while it isn't one yet. */
function hostOf(url: string): string | undefined {
  if (!/^https?:\/\/[^/]/i.test(url) || !URL.canParse(url)) return undefined
  return new URL(url).hostname
    .toLowerCase()
    .replace(/^\[|\]$/g, '')
    .replace(/[.]$/, '')
}

/** What can be said of an address; `allowed` is what the installer allows, undefined when that can't be read. */
export function reachOf(url: string, allowed: string[] | undefined): Reach {
  const host = hostOf(url)
  if (!host) return 'fine'
  const ip = number4(host)
  const six = host.includes(':')
  const never =
    ip !== undefined
      ? NEVER_4.some((r) => within(ip, r))
      : six
        ? /^(::1?$|fe[89ab]|ff)/.test(host)
        : /^(.+[.])?localhost$|^kubernetes([.]default([.]svc.*)?)?$/.test(host)
  if (never) return 'never'
  const inside =
    ip !== undefined
      ? PRIVATE_4.some((r) => within(ip, r))
      : six
        ? /^f[cd]/.test(host)
        : !host.includes('.') || /[.](svc|local|internal|lan|home|corp)$/.test(host)
  if (!inside) return 'fine'
  if (!allowed) return 'unsure'
  if (allowed.some((a) => a === host || (a.startsWith('*.') && host.endsWith(a.slice(1))))) return 'fine'
  if (ip !== undefined) return allowed.some((r) => within(ip, r)) ? 'fine' : 'refused'
  // Which address a name has, and whether a range of them holds it, only the proxy finds out.
  return allowed.some((a) => a.includes('/') || a.includes(':') || number4(a) !== undefined) ? 'unsure' : 'refused'
}

export const REACH_TEXT: Record<Exclude<Reach, 'fine'>, string> = {
  never: 'This is thopus’s own machine or the cluster itself, where no model server may be. Agents get no answer.',
  refused:
    'This is on a private network, which whoever installed thopus hasn’t allowed. Agents get no answer until they do.',
  unsure:
    'This looks like a private network. Agents reach it only if whoever installed thopus allows it; otherwise their first run says so.',
}

/** Whether a key would travel to this address for anyone on the way to read. */
export const inTheClear = (url: string | undefined, auth: string | undefined): boolean =>
  auth !== 'none' && /^http:/i.test(url?.trim() ?? '')

export const CLEAR_TEXT =
  'This address starts with http, so the key travels in the clear: anyone on the way can read it. Use https if the server has it.'

/* Who uses it. */

/** The agents that name this server, in every project. */
export const usersOf = (name: string, agents: Agent[]): Agent[] => agents.filter((a) => a.spec.upstream === name)

/** Whether the installer has a server of that name, which agents get instead of this one. */
export const isTaken = (name: string, list: ModelServers): boolean => Boolean(list.install?.names.includes(name))

/** What a person reads before a server goes. It may go while agents use it: one can need to stop at once. */
export function removeServer(server: ModelServer, users: string[]): Facts {
  const { name, auth, broken } = server
  const n = users.length
  return {
    title: `Remove ${name}`,
    facts: [
      {
        label: 'Stops now',
        text: n
          ? `${users.join(', ')} ${n === 1 ? 'gets' : 'get'} no answer from ${n === 1 ? 'its' : 'their'} model any more, within about a minute. Work under way may fail. To avoid that, choose another model service for ${n === 1 ? 'it' : 'them'} first, in Agents.`
          : 'Nothing: no agent uses it.',
      },
      {
        label: 'Is lost',
        text:
          auth === 'none' ? 'Its address and price here.' : 'Its address and price here, and thopus’s copy of its key.',
      },
      {
        label: 'Stays',
        text: `The server itself.${auth === 'none' ? '' : ` ${broken ? 'A' : 'Its'} key works until you end it where it was made.`}`,
      },
    ],
    sendLabel: n ? `Remove it, though ${plural(n, 'agent')} ${n === 1 ? 'uses' : 'use'} it` : 'Remove',
    sendingLabel: 'Removing…',
    done: `${name} is removed.`,
  }
}

/**
 * What an agent's model can come from: its tool's own service, the servers here, the installer's, and
 * what the agent has now even when it is none of them.
 */
export function serviceOptions(list: ModelServers, now: string | undefined): { value: string; label: string }[] {
  const installed = list.install?.names ?? []
  const here = list.servers.filter((s) => !s.broken && !installed.includes(s.name)).map((s) => s.name)
  const options = [
    { value: '', label: 'The tool’s own' },
    ...here.map((name) => ({ value: name, label: name })),
    ...installed.map((name) => ({ value: name, label: `${name}, set by the installer` })),
  ]
  if (now && !options.some((o) => o.value === now)) options.push({ value: now, label: `${now}, not on the list` })
  return options
}
