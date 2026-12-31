// What a person reads before they remove an entry of Settings (#983, #994;
// docs/plans/done/everyday-settings-in-the-ui.md, Remove): what stops now, what is lost and what stays. What
// uses an entry, and which ones stay, is ui/settings-uses.mjs, which the server asks too.

import type { RemovableKind, Use } from '../../settings-uses.mjs'
import type {
  Agent,
  AlertSource,
  Chat,
  DeployTarget,
  GitProvider,
  LocalRef,
  Problem,
  ProblemRelease,
  ProblemRequestSource,
  Project,
  Task,
  Unit,
} from '../k8s/types'
import { setByHand, toolName } from './alerts'
import { memberOf } from './deploys'
import { plural, titleOf } from './describe'
import { isFinal } from './factory'
import { gitHostName } from './gitHost'
import { workOf } from './story'
import { whereToStop } from './whereItGoes'

/** What a person reads before a thing goes for good. */
export interface Facts {
  title: string
  /** What stops now, what is lost, what stays: each a name and a text. */
  facts: { label: string; text: string }[]
  sendLabel: string
  sendingLabel: string
  /** Said once it is gone, or on its way. */
  done: string
}

/** An entry of Settings, which goes only while nothing uses it. */
export interface Removal extends Facts {
  kind: RemovableKind | 'outside-agents'
  /** What to do first while something uses it. */
  first: string
}

const STOPS = 'Stops now'
const LOST = 'Is lost'
const STAYS = 'Stays'
const TOKEN = 'Its token'

/** A name a token stored on this page has (config/policy/settings_secret_policy.yaml). */
const STORED_HERE = /^ui-[a-z0-9]{8,40}([.]|$)/

/** What becomes of the entry's token. `end` says where it is ended for good. */
function token(ref: LocalRef | undefined, end: string): Removal['facts'] {
  if (!ref) return []
  const text = STORED_HERE.test(ref.name)
    ? `thopus deletes its copy about a day later. The token itself works until you end it ${end}.`
    : `Whoever installed thopus stored it, and thopus keeps that copy: ask them to delete it. The token itself works until it is ended ${end}. You need one to connect this again.`
  return [{ label: TOKEN, text }]
}

export function removeChat(chat: Chat, project: string): Removal {
  const slack = chat.spec.host === 'slack'
  const host = slack ? 'Slack' : 'Matrix'
  const rooms = slack ? 'channels' : 'rooms'
  const people = (slack ? chat.spec.slack?.people : chat.spec.people)?.length ?? 0
  return {
    kind: 'chats',
    title: `Disconnect the chat of ${project}`,
    facts: [
      {
        label: STOPS,
        text: `thopus posts nothing in these ${rooms} any more, asks nobody there and does nothing that is written there.`,
      },
      {
        label: LOST,
        text: people
          ? `Who is in it: ${people === 1 ? 'one person' : `${people} people`}. In another chat each adds themselves again.`
          : 'Nothing: nobody is listed in it.',
      },
      {
        label: STAYS,
        text: `The ${rooms} and all that was said in them, on ${host}. What waits for a person still waits, here under Decisions.`,
      },
      ...token(
        chat.spec.credentialsSecretRef,
        slack ? 'in Slack, on the page of the app you made for it' : 'on the homeserver, by signing the bot out',
      ),
    ],
    first: '',
    sendLabel: 'Disconnect the chat',
    sendingLabel: 'Disconnecting…',
    done: `The chat of ${project} is disconnected: thopus posts and asks nothing there any more. Connect another one, and what still waits for a person is asked there.`,
  }
}

/** A tool whose alerts the project takes (#994). */
export function removeAlerts(source: AlertSource): Removal {
  const { name } = source.metadata
  const { type, secretRef } = source.spec
  const tool = toolName(type)
  const byHand = setByHand(source)
  const at = type === 'sentry' ? 'Remove the integration in Sentry too' : `Take it out of ${tool} too`
  return {
    kind: 'alerts',
    title: `Disconnect ${name}`,
    facts: [
      { label: STOPS, text: `thopus refuses what ${tool} sends here, so no alert from it becomes an issue any more.` },
      {
        label: LOST,
        text: `What thopus counted, and which alerts have an issue already: connect it again, and one that still fires gets a second issue.${
          byHand.length ? ` And what somebody set by hand, which this page can’t bring back: ${byHand.join('; ')}.` : ''
        }`,
      },
      { label: STAYS, text: 'The issues that came of its alerts, and the work on them.' },
      {
        label: 'Its word',
        text: STORED_HERE.test(secretRef.name)
          ? `It opens nothing any more, and thopus deletes its copy about a day later. ${at}, or it goes on sending.`
          : `It opens nothing here any more. Whoever installed thopus stored it, and thopus keeps that copy: ask them to delete it. ${at}, or it goes on sending.`,
      },
    ],
    first: '',
    sendLabel: 'Disconnect',
    sendingLabel: 'Disconnecting…',
    done: `${name} is disconnected: its alerts are refused now. The issues that came of them stay.`,
  }
}

/** Linear or Jira as a source of an app's requests (#994); `name` is what the page calls it. */
export function disconnectSource(source: ProblemRequestSource, name: string): Facts {
  const tracker = source.jira ? 'Jira' : 'Linear'
  return {
    title: `Disconnect ${name}`,
    facts: [
      {
        label: STOPS,
        text: 'thopus reads nothing there any more, and what waits for you from there leaves your list. What is already planned goes on, but its item gets no answer.',
      },
      { label: LOST, text: 'Which requests from there you accepted or declined.' },
      { label: STAYS, text: `The items in ${tracker} with all that is written on them, and what was built from them.` },
      ...token(source.credentialsSecretRef, source.jira ? 'at Atlassian' : 'in Linear'),
    ],
    sendLabel: 'Disconnect',
    sendingLabel: 'Disconnecting…',
    done: `${name} is disconnected. End its key ${source.jira ? 'at Atlassian' : 'in Linear'} too, if nothing else uses it.`,
  }
}

/** The releases of a part on GitHub (#1046). */
export function stopReleases({ unit, github, requests }: ProblemRelease): Facts {
  const { repository, tokenSecretRef } = github
  const reads = (requests?.mode ?? 'Off') !== 'Off'
  return {
    title: `Stop publishing ${unit}`,
    facts: [
      {
        label: STOPS,
        text: `No new release of ${unit} goes to ${repository}.${
          reads
            ? ' thopus reads no issue there any more either, and what waits for you from there leaves your list.'
            : ''
        }`,
      },
      {
        label: LOST,
        text: reads
          ? 'What you set for it here, and which requests you accepted or declined.'
          : 'What you set for it here.',
      },
      { label: STAYS, text: `The releases on GitHub already. ${unit} still gets releases here.` },
      ...token(tokenSecretRef, 'on GitHub'),
    ],
    sendLabel: 'Stop publishing',
    sendingLabel: 'Stopping…',
    done: `The releases of ${unit} go to GitHub no more. End the token on GitHub too, if nothing else uses it.`,
  }
}

export function removeEnvironment(target: DeployTarget): Removal {
  const { name } = target.metadata
  const { member, where } = memberOf(target)
  return {
    kind: 'environments',
    title: `Remove ${name}`,
    facts: [
      { label: STOPS, text: 'Nothing: no part goes there. No app can be sent there any more.' },
      { label: LOST, text: 'What you set for it here: its place, what it is for, who approves, and its settings.' },
      {
        label: STAYS,
        text:
          member === 'cloudFormation'
            ? `What runs there keeps running, and costs what it costs. You stop it ${whereToStop(target)}.`
            : `What was released there stays ${whereToStop(target)}.`,
      },
      ...token(target.spec.credentialsSecretRef, member === 'cloudFormation' ? 'in AWS' : `where ${where} is`),
    ],
    first: 'Take it out of where they go first, on the app’s page under Settings, or on the part’s own page.',
    sendLabel: `Remove ${name}`,
    sendingLabel: 'Removing…',
    done: `${name} is removed. What is there stays as it is.`,
  }
}

/** `last` is whether the project has no other Git host. */
export function removeGitHost(host: GitProvider, last: boolean): Removal {
  const { name } = host.metadata
  return {
    kind: 'git-hosts',
    title: `Remove ${name}`,
    facts: [
      {
        label: STOPS,
        text: last
          ? 'No new app can start in this project until it has a Git host again: this is its only one.'
          : 'No new app can keep its code there.',
      },
      { label: LOST, text: 'What you set for it here: its address and its place there.' },
      { label: STAYS, text: `${host.spec.owner} on ${gitHostName(host)}, with every repository in it.` },
      ...token(host.spec.credentialsSecretRef, 'on the Git host'),
    ],
    first: 'Their code is there, and an app can’t move to another Git host. So this one stays as long as they do.',
    sendLabel: `Remove ${name}`,
    sendingLabel: 'Removing…',
    done: `${name} is removed. Its repositories stay as they are.`,
  }
}

export function removeAgent(agent: Agent): Removal {
  // What the list calls it.
  const name = agent.spec.displayName || agent.metadata.name
  const outside = agent.spec.harness === 'external'
  return {
    kind: outside ? 'outside-agents' : 'agents',
    title: `Remove ${name}`,
    facts: [
      { label: STOPS, text: 'Nothing: it has no work. It can’t be given any more.' },
      {
        label: LOST,
        text: outside
          ? 'What you set for it here: its account, what it may do and how long a claim holds.'
          : 'What you set for it here: its tool, its model and its limits.',
      },
      {
        label: STAYS,
        text: outside
          ? 'Its past work, its account on the Git host, and the program on your machine. Its token works until you end it on the Git host.'
          : 'Its past work, and the model key, which the other agents use too.',
      },
    ],
    first: outside
      ? 'Stop its work first, and wait until what it has under way is over.'
      : 'Each of them has to name another agent first, and work under way has to end.',
    sendLabel: `Remove ${name}`,
    sendingLabel: 'Removing…',
    done: `${name} is removed. Its past work stays.`,
  }
}

/** What is worked on now in these apps, which their agents drop. */
function stops(apps: Problem[], units: Unit[], tasks: Task[]): string {
  const work = new Set(apps.flatMap((app) => workOf(app, units, tasks)).filter((t) => !isFinal(t.status?.phase))).size
  if (!work) return 'Its agents. They work on nothing now.'
  return `Its agents, in the middle of what they do: ${plural(work, 'issue is', 'issues are')} being worked on now.`
}

const KEPT =
  'Every repository, with its issues, its changes and all that is in it. What was released keeps running, and costs what it costs.'

/** An app with its parts (#994). */
export function removeApp(app: Problem, units: Unit[], tasks: Task[]): Facts {
  const title = titleOf(app)
  return {
    title: `Remove ${title}`,
    facts: [
      { label: STOPS, text: stops([app], units, tasks) },
      {
        label: LOST,
        text: 'All that thopus keeps of it: your idea and what you asked for, its plans, its crews, what they did, and what it cost.',
      },
      { label: STAYS, text: KEPT },
      {
        label: 'Its names',
        text: 'A new app can take its name. A new part can’t take the name of an old one as long as that one’s repository is there.',
      },
    ],
    sendLabel: `Remove ${title}`,
    sendingLabel: 'Removing…',
    done: `${title} is being removed. This page says what is left.`,
  }
}

/** A whole project (#994). `apps` are those in it now. */
export function removeProject(project: Project, apps: Problem[], units: Unit[], tasks: Task[]): Facts {
  const title = titleOf(project)
  return {
    title: `Remove the project ${title}`,
    facts: [
      ...(apps.length
        ? [
            {
              label: 'Go first',
              text: `Its ${apps.length === 1 ? 'app' : `${apps.length} apps`}, with all parts: ${apps.map(titleOf).join(', ')}.`,
            },
          ]
        : []),
      { label: STOPS, text: stops(apps, units, tasks) },
      {
        label: LOST,
        text: 'All that thopus keeps of the project: its agents, Git hosts, environments and chat as they are set here, its daily budget, and what its apps did and cost.',
      },
      { label: STAYS, text: KEPT },
      {
        label: 'Its tokens',
        text: 'thopus deletes its copies. The tokens themselves work until you end them where you made them.',
      },
      {
        label: 'Its name',
        text: `On the Git host that came with thopus, ${project.metadata.name} stays taken as long as its repositories are there. So choose another name for a new project.`,
      },
    ],
    sendLabel: `Remove ${title}`,
    sendingLabel: 'Beginning…',
    done: '',
  }
}

/** "The crew Orders API reviews and has the issues labelled ui", split around its title. */
export function usedAs({ kind, what, as }: Use): { before: string; after: string } {
  const said = as.length < 2 ? as[0] : `${as.slice(0, -1).join(', ')} and ${as.at(-1)}`
  // No page sets a Scorer, so the reader can't take the agent out of it.
  if (kind === 'Scorer')
    return { before: `The ${what} `, after: `: it ${said}. Whoever runs the cluster names another judge` }
  return { before: `The ${what} `, after: said ? `: it ${said} there` : '' }
}
