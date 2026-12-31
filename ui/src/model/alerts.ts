// The tools whose alerts a project takes (#994; docs/plans/done/everyday-settings-in-the-ui.md, step 11), in words: which
// tools there are, whether anything has come in yet, what somebody set by hand, what an alert sets going and who pays,
// and what a write that stopped halfway left behind. The word is made here, in the browser, and kept nowhere.

import { findCondition, type AlertSource, type AlertTool, type Crew } from '../k8s/types'
import { ApiError } from '../k8s/watch'
import { SettingsError } from '../k8s/settings'
import { plural } from './describe'
import { failureOf, type Failure } from './settingsFailure'
import { checking, stale, type EntryState } from './settingsState'

export const ALERT_TOOLS: { value: AlertTool; label: string }[] = [
  { value: 'alertmanager', label: 'Alertmanager' },
  { value: 'sentry', label: 'Sentry' },
  { value: 'generic', label: 'Anything else that posts JSON' },
]

/** The tool in the middle of a sentence. */
export const toolName = (type: AlertTool): string =>
  type === 'alertmanager' ? 'Alertmanager' : type === 'sentry' ? 'Sentry' : 'your tool'

/** What checks that an alert comes from the tool: a word made here, or for Sentry the one it makes itself. */
export const calledFor = (type: AlertTool): string => (type === 'sentry' ? 'client secret' : 'word')

/** The label on an alert that names its part (the CRD's default). */
export const PART_LABEL = 'thopus_unit'
/** The most new issues a day for one part (the CRD's default). */
export const DAILY_LIMIT = 5

const BASE_NAMES: Record<AlertTool, string> = { alertmanager: 'alertmanager', sentry: 'sentry', generic: 'alerts' }

/** The name a new one gets unless the person gives another: the tool's, with a number when that is taken. */
export function alertsName(type: AlertTool, project: string, sources: AlertSource[]): string {
  const taken = new Set(sources.filter((s) => s.metadata.namespace === project).map((s) => s.metadata.name))
  const base = BASE_NAMES[type]
  if (!taken.has(base)) return base
  for (let n = 2; ; n++) if (!taken.has(`${base}-${n}`)) return `${base}-${n}`
}

/** Where the tool sends its alerts. `base` is the server's own address for them. */
export const alertsAddress = (base: string, project: string, name: string): string =>
  `${base}/alerts/${project}/${name}`

/** A new word: 32 random bytes, in letters, digits, - and _. */
export function makeWord(): string {
  const bytes = crypto.getRandomValues(new Uint8Array(32))
  return btoa(String.fromCharCode(...bytes))
    .replaceAll('+', '-')
    .replaceAll('/', '_')
    .replaceAll('=', '')
}

/** Whether alerts come in. One that is refused at the door shows nowhere in it, so a person reads what to check. */
export function alertState(source: AlertSource): EntryState {
  const { conditions, deliveries = 0 } = source.status ?? {}
  const ready = findCondition(conditions, 'Ready')
  const tool = toolName(source.spec.type)
  if (!ready)
    return {
      works: false,
      label: 'Not checked yet',
      tone: 'unknown',
      detail: 'thopus looks at a new one within about a minute.',
    }
  if (stale(source, ready)) return checking(ready)
  if (ready.status !== 'True')
    return {
      works: false,
      label: 'Takes no alerts',
      tone: 'error',
      detail:
        ready.reason === 'SecretMissing'
          ? source.spec.type === 'sentry'
            ? 'Its client secret is gone, so thopus refuses what Sentry sends. Replace the client secret.'
            : `Its word is gone, so thopus refuses what ${tool} sends. Make a new word, and put it in ${tool}.`
          : ready.reason === 'ReceiverOff'
            ? 'This thopus was installed without the part that takes alerts. Whoever installed it turns that on.'
            : 'thopus takes no alerts from it now. It checks again by itself.',
      condition: ready,
    }
  if (!deliveries)
    return {
      works: true,
      label: 'Nothing has come in yet',
      tone: 'waiting',
      detail: `Send a test from ${tool}. If this doesn’t change after it, look there at what thopus answered: refused means that the ${calledFor(source.spec.type)} is wrong, and no answer that the network doesn’t let it through.`,
      condition: ready,
    }
  return { works: true, label: 'Alerts come in', tone: 'ok', condition: ready }
}

/** What came in so far, a sentence each. `ago` says a time in words. */
export function received({ status = {} }: AlertSource, ago: (iso: string) => string): string[] {
  const { deliveries = 0, lastDeliveryTime, unmatched, unread } = status
  const last = (at: string | undefined) => (at ? `, the last ${ago(at)}` : '')
  return [
    ...(deliveries ? [`Something came in ${times(deliveries)}${last(lastDeliveryTime)}.`] : []),
    ...(unmatched?.count
      ? [
          `${plural(unmatched.count, 'alert')} named no part that thopus knows, so no issue came of ${unmatched.count === 1 ? 'it' : 'them'}${last(unmatched.lastTime)}.`,
        ]
      : []),
    ...(unread?.count
      ? [
          `${plural(unread.count, 'alert')} came with too many others at once and ${unread.count === 1 ? 'was' : 'were'} not read${last(unread.lastTime)}.`,
        ]
      : []),
  ]
}

const times = (n: number) => (n === 1 ? 'once' : n === 2 ? 'twice' : `${n} times`)

/** What somebody set by hand, which has no form here: each in a few words. */
export function setByHand({ spec }: AlertSource): string[] {
  const { unitLabel, namespaceLabel, routes, commentInterval, dailyLimit } = spec
  // As the cluster writes it: 1h0m0s is 1h.
  const every = commentInterval?.replace(/(?<=h)0m/, '').replace(/(?<=[hm])0s$/, '')
  return [
    ...(unitLabel && unitLabel !== PART_LABEL ? [`the label ${unitLabel} names the part`] : []),
    ...(namespaceLabel && namespaceLabel !== 'namespace'
      ? [`the label ${namespaceLabel} says where in the cluster it happened`]
      : []),
    ...(routes?.length
      ? [`${plural(routes.length, 'rule')} that ${routes.length === 1 ? 'says' : 'say'} which part gets which alerts`]
      : []),
    ...(every && every !== '1h' ? [`an alert that keeps coming is said on its issue every ${every}`] : []),
    ...(dailyLimit !== undefined && dailyLimit !== DAILY_LIMIT
      ? [`at most ${plural(dailyLimit, 'new issue')} a day for each part`]
      : []),
  ]
}

const listed = (names: string[]) =>
  names.length > 1 ? `${names.slice(0, -1).join(', ')} and ${names.at(-1)}` : names[0]

/**
 * What an alert sets going, and who pays: read before a tool is connected. A crew with an agent that sorts new issues
 * lets agents start without a person.
 */
export function whatAnAlertDoes(project: string, crews: Crew[]): string[] {
  const sorted = crews
    .filter((c) => c.metadata.namespace === project && c.spec.triager)
    .map((c) => c.metadata.name)
    .sort()
  return [
    'Each new alert becomes an issue for the part it is about.',
    sorted.length
      ? `An agent sorts new issues for ${listed(sorted)}, so there agents can start on a fix without asking you. Any other part’s issue waits until a person accepts it.`
      : 'The issue waits until a person accepts it. Then agents build a fix. Once an agent sorts new issues for a part, they can start there without asking you.',
    `A fix costs what any issue costs: it runs on this project’s model keys, so whoever pays for those pays for it, and it counts in the project’s daily budget if there is one. At most ${DAILY_LIMIT} new issues a day come of alerts for each part.`,
  ]
}

/** A tool's own settings, to copy: Alertmanager's, or the request that anything else sends. Neither holds the word. */
export function toCopy(type: AlertTool, address: string): string | undefined {
  if (type === 'alertmanager')
    return `route:
  routes:
    - receiver: thopus
      matchers:
        - ${PART_LABEL}=~".+"
      continue: true
receivers:
  - name: thopus
    webhook_configs:
      - url: ${address}
        send_resolved: true
        http_config:
          authorization:
            type: Bearer
            credentials_file: /etc/alertmanager/thopus-word`
  if (type === 'generic')
    return `POST ${new URL(address).pathname}
Host: ${new URL(address).host}
Authorization: Bearer <the word>
Content-Type: application/json

{"title": "Checkout fails", "unit": "my-api"}`
  return undefined
}

/** What a write that was refused or cut short left behind. `making` is whether it was a new connection. */
export function alertsFailure(err: unknown, type: AlertTool, making: boolean): Failure {
  const step = err instanceof SettingsError ? err.step : undefined
  const code = err instanceof ApiError ? err.code : undefined
  const called = calledFor(type)
  const pasted = type === 'sentry'
  const own = err instanceof Error ? err.message : String(err)
  // The form has forgotten a pasted one; a word is made anew by itself.
  const again = pasted
    ? 'To try again, paste the client secret once more: this page has forgotten it.'
    : 'Try again, and this page makes another word.'
  const say = (message: string): Failure => ({ message, detail: own, signIn: false })
  if (code !== 401) {
    if (step === 'note')
      return say(`It stopped before the ${called} was stored. Nothing works differently now. ${again}`)
    if (step === 'token')
      return say(`It stopped while the ${called} was being stored. Nothing uses it, and nothing else changed. ${again}`)
    if (step === 'entry' && code === 409)
      return say(
        making
          ? `Somebody connected one with that name at the same time, and theirs stays. Choose another name. ${again}`
          : `Somebody changed it at the same time, and theirs stays. Cancel, and look at it as it is now.`,
      )
    if (step === 'entry' && code !== 502)
      return say(
        `It stopped after the ${called} was stored and before anything used it. All is as it was, and thopus removes the unused ${called} after a day. ${again}`,
      )
    // No answer to the last step, or none at all: it may be there, with a word that nobody has seen.
    if (step === 'entry' || !step)
      return say(
        making
          ? pasted
            ? `There was no answer, so it may be connected or not. Look at the list first. If it isn’t there, connect it again. ${again}`
            : 'There was no answer, so it may be connected, with a word that nobody has seen. Look at the list first. If it is there, make a new word for it. If it isn’t, connect it again.'
          : pasted
            ? `There was no answer, so the new client secret may be in use or not. Cancel, and replace it again to be sure. ${again}`
            : 'There was no answer, so it may have a new word by now, which nobody has seen. Cancel, and make a new word again.',
      )
  }
  const failure = failureOf(err, false)
  return pasted && code !== 401 ? { ...failure, message: `${failure.message} ${again}` } : failure
}
