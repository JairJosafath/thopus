// Linear and Jira as a source of an app's requests (#994), in words: where each one reads, what happens with what
// it finds, whether it works, and what a key must be able to do. What the server takes is ui/settings-requests.mjs.

import { findCondition, type Problem, type ProblemRequestSource, type ProblemRequestsMode } from '../k8s/types'
import type { EntryState } from './settingsState'
import type { TokenHelp } from './settingsTokens'

/** The most places an app takes requests from: the CRD's cap. */
export const MOST_SOURCES = 10

export type Tracker = 'linear' | 'jira'
export const TRACKERS: { value: Tracker; label: string }[] = [
  { value: 'linear', label: 'Linear' },
  { value: 'jira', label: 'Jira' },
]

export const trackerOf = (source: ProblemRequestSource): Tracker => (source.jira ? 'jira' : 'linear')
export const trackerName = (source: ProblemRequestSource) => (source.jira ? 'Jira' : 'Linear')

const hostOf = (site: string) => site.replace(/^https?:\/\//i, '')

/** What the page calls a source: "Linear, team ENG". */
export function sourceTitle(source: ProblemRequestSource): string {
  const { linear, jira } = source
  if (jira) return `Jira, project ${jira.project} at ${hostOf(jira.site)}`
  return linear ? `Linear, team ${linear.team}` : source.name
}

/** Where it reads, as the server compares it: what a file alone sets, such as a workflow's states, isn't in it. */
export function seenOf({ linear, jira }: ProblemRequestSource): object {
  if (jira) {
    const { site, cloudID, project, label } = jira
    return { jira: { site, cloudID, project, label } }
  }
  return { linear: linear && { team: linear.team, label: linear.label } }
}

/** What happens with each request, by mode: its name in a list of choices, and a sentence on it. */
export const SOURCE_MODES: Record<ProblemRequestsMode, { label: string; means: string }> = {
  Ask: {
    label: 'Ask me first',
    means: 'Each request waits for you under Decisions, and goes no further until you accept it.',
  },
  On: {
    label: 'Let each one through',
    means:
      'Each request goes straight into the next plan. Whoever may put the label on an item then gives your agents work, and you pay for it.',
  },
  Off: {
    label: 'Read nothing',
    means: 'thopus reads nothing there. What is already planned goes on, but its item gets no answer.',
  },
}
export const modeOf = (source: ProblemRequestSource): ProblemRequestsMode => source.mode ?? 'Ask'

/** Whether a request from it waits for a person now, as far as the app lists them. */
export const someWait = (problem: Problem, source: ProblemRequestSource) =>
  (problem.status?.requests ?? []).some((r) => r.source === source.name && r.stage === 'Waiting')

/** What to do for each reason of the operator (internal/ports/intake.go, internal/model/publish.go). */
function fault(reason: string | undefined, source: ProblemRequestSource): string {
  const name = trackerName(source)
  switch (reason) {
    case 'SecretMissing':
      return 'Its key is gone, or part of it is missing. Replace the key.'
    case 'Unauthorized':
      return `${name} refused the key: it is wrong, expired or revoked. Make a new one there, then replace the key.`
    case 'TokenLacksIssues':
      return `The key may not do enough in ${name}. Replace it with one that may do what the form lists.`
    case 'TrackerNotFound':
      return source.jira
        ? 'Jira finds no such site or project for this key. Check that its account may see the project. If the site, its cloud ID or the project is wrong, disconnect this one and connect it anew.'
        : 'Linear finds no such team for this key. Check that its account is in the team. If the team is wrong, disconnect this one and connect it anew.'
    case 'CannotClose':
      return 'thopus can’t close an item in this project: its steps have other names than usual. Whoever runs thopus tells it which ones end an item.'
    default:
      return `${name} didn’t answer the last time as it should. thopus tries again by itself.`
  }
}

/** Whether a source works. The operator has one condition for all of an app's, and it names the first that fails. */
export function sourceState(problem: Problem, source: ProblemRequestSource): EntryState {
  if (modeOf(source) === 'Off') return { works: false, label: 'Off', tone: 'unknown' }
  const condition = findCondition(problem.status?.conditions, 'Requests')
  const { generation } = problem.metadata
  const checking =
    !condition || Boolean(condition.observedGeneration && generation && condition.observedGeneration < generation)
  if (checking)
    return {
      works: false,
      label: 'Being checked',
      tone: 'waiting',
      detail: 'thopus has not reported on it since the last change. That takes about a minute.',
      condition,
    }
  if (condition.status === 'True') return { works: true, label: 'Working', tone: 'ok', condition }
  if (condition.message?.startsWith(`request source ${source.name}: `))
    return { works: false, label: 'Not working', tone: 'error', detail: fault(condition.reason, source), condition }
  return {
    works: false,
    label: 'Not known now',
    tone: 'unknown',
    detail:
      'Another place this app takes requests from has a fault. Once that is gone, this says whether this one works.',
    condition,
  }
}

/** The address of a Jira site as typed, when it is one to link to. */
function siteOf(typed: string | undefined): string | undefined {
  const given = typed?.trim()
  if (!given) return undefined
  try {
    const at = new URL(/^[a-z]+:\/\//i.test(given) ? given : `https://${given}`)
    return at.protocol === 'https:' && !at.username && !at.password && at.hostname.includes('.') ? at.origin : undefined
  } catch {
    return undefined
  }
}

/** Where a site says its cloud ID: only its own people can open the page, so thopus doesn't ask for it itself. */
export function cloudIDHelp(site: string | undefined): TokenHelp {
  const at = siteOf(site)
  return {
    needs: [
      at
        ? 'Your site shows its cloud ID on a page of its own, between the quotes after cloudId.'
        : 'Fill in the site above, and the link to the page with its cloud ID stands here.',
    ],
    links: at ? [{ label: `See the cloud ID of ${hostOf(at)}`, href: `${at}/_edge/tenant_info` }] : [],
  }
}

export function trackerKey(tracker: Tracker): TokenHelp {
  if (tracker === 'jira')
    return {
      needs: [
        'An account that may browse, comment and move items in the project, and an API token of it with the scopes read:jira-work, write:jira-work and read:jira-user. The token expires: replace it here in time.',
      ],
      links: [
        { label: 'Make the token at Atlassian', href: 'https://id.atlassian.com/manage-profile/security/api-tokens' },
      ],
    }
  return {
    needs: ['An API key with read and write, best of an account made for thopus: its answers carry that name.'],
    links: [{ label: 'Make the key in Linear', href: 'https://linear.app/settings/account/security' }],
  }
}
