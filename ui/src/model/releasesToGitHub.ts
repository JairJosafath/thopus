// Where an app's releases go on GitHub (#1046), in words: what a token must be able to do, and whether the releases of a
// part get there. What the server takes is ui/settings-releases.mjs.

import { sourceTagPrefix } from '../k8s/crews'
import { findCondition, type Crew, type Problem, type ProblemRelease, type ProblemRequestsMode } from '../k8s/types'
import type { EntryState } from './settingsState'
import type { TokenHelp } from './settingsTokens'

/** The most parts whose releases an app publishes: the CRD's cap. */
export const MOST_RELEASES = 10

/** The parts of an app whose releases go nowhere yet, to pick from: those it made, and those it plans. */
export function unpublishedParts(problem: Problem): string[] {
  const taken = (problem.spec.releases ?? []).map((r) => r.unit)
  const made = (problem.status?.created ?? []).filter((c) => c.kind === 'Unit').map((c) => c.name)
  const planned = (problem.status?.apps ?? []).map((a) => a.unit)
  return [...new Set([...made, ...planned])].filter((unit) => !taken.includes(unit))
}

/** What a token must be able to do for what is chosen. */
export function releaseToken({ requests, teams }: { requests: boolean; teams: boolean }): TokenHelp {
  return {
    needs: [
      `A fine-grained token for that one repository, with Contents: read and write${
        requests ? ', and Issues: read and write' : ''
      }${teams ? '. For the teams it also needs Members: read, of the organization' : ''}. The repository needs a first commit.`,
    ],
    links: [{ label: 'Make the token on GitHub', href: 'https://github.com/settings/personal-access-tokens/new' }],
  }
}

/** The same for an entry that is there. */
export const tokenOf = ({ requests }: ProblemRelease): TokenHelp =>
  releaseToken({
    requests: (requests?.mode ?? 'Off') !== 'Off',
    teams: (requests?.mode ?? 'Off') !== 'Off' && Boolean(requests?.teams?.length),
  })

/** What happens with each issue of the repository, by mode. */
export const ISSUE_MODES: Record<ProblemRequestsMode, { label: string; means: string }> = {
  Off: { label: 'Read none', means: 'thopus reads no issue there.' },
  Ask: {
    label: 'Ask me first',
    means: 'An open issue of one of them waits for you under Decisions, and goes no further until you accept it.',
  },
  On: {
    label: 'Let each one through',
    means:
      'An open issue of one of them goes straight into the next plan. They then give your agents work, and you pay for it.',
  },
}

/** What is set for an entry beside where it goes, a sentence each. */
export function releaseChoices({ tagPrefix, latest, source, requests }: ProblemRelease): string[] {
  const mode = requests?.mode ?? 'Off'
  const whose = [...(requests?.authors ?? []), ...(requests?.teams ?? []).map((t) => `the team ${t}`)].join(', ')
  return [
    ...(tagPrefix ? [`Its versions are named ${tagPrefix}v1.2.3 there.`] : []),
    ...(latest === false ? ['Its releases never become the repository’s Latest.'] : []),
    ...(source
      ? [
          `Its source goes to ${source.path === '.' ? 'the whole repository' : `the folder ${source.path}`}, as ${sourceTagPrefix(source)}v1.2.3.`,
        ]
      : []),
    mode === 'Off'
      ? 'It takes no requests from the issues there.'
      : `${mode === 'Ask' ? 'It asks you about' : 'It takes'} each issue there by ${whose}.`,
  ]
}

/** What to do for each reason of the operator (internal/model/publish.go). */
function fault(reason: string | undefined): string {
  switch (reason) {
    case 'SecretMissing':
      return 'Its token is gone. Replace the token.'
    case 'SecretUnreadable':
      return 'thopus can’t use its token. Replace the token.'
    case 'Unauthorized':
      return 'GitHub refused the token: it is wrong, expired, or may not write there. Make a new one, then replace the token.'
    case 'RepositoryNotFound':
      return 'GitHub has no such repository that this token may see. Check that the token is for this repository, or stop publishing and set it anew.'
    case 'EmptyRepository':
      return 'The repository is still empty. Give it a first commit, and thopus goes on by itself.'
    case 'NoReleaseFiles':
      return 'The release has no files, so there is nothing to publish.'
    case 'BranchProtected':
      return 'The rules of the repository keep thopus from writing its source to the main branch.'
    case 'RepositoryRenamed':
    case 'RepositoryReplaced':
      return 'The repository is not the one it was: it has another name, or another one took its place. Stop publishing, and set it anew.'
    case 'TagTaken':
    case 'SourceTagTaken':
      return 'The repository has a version of that name already, which thopus didn’t make.'
    default:
      return 'The last release is not on GitHub. The part’s own page says why.'
  }
}

/** Whether the releases of a part get there, as its crew says. */
export function releaseState(entry: ProblemRelease, crew: Crew | undefined): EntryState {
  if (!crew)
    return {
      works: false,
      label: 'Waits for its part',
      tone: 'waiting',
      detail: 'The part has no crew yet. Its first release goes there by itself.',
    }
  const conditions = crew.status?.conditions
  const target = findCondition(conditions, 'ReleaseTarget')
  if (target?.status === 'False')
    return {
      works: false,
      label: 'On hold',
      tone: 'error',
      detail:
        'Somebody sent the releases of this part elsewhere, on its own page. Nothing is published until the two agree.',
      condition: target,
    }
  const published = findCondition(conditions, 'Published')
  // The crew follows its app in a moment: until it does, what it says is of the place before.
  if (crew.spec.publishReleases?.github.repository !== entry.github.repository || !published)
    return {
      works: false,
      label: 'No release yet',
      tone: 'unknown',
      detail: 'The next release goes there by itself, and shows whether the token works.',
      condition: published,
    }
  if (published.status === 'True') return { works: true, label: 'Working', tone: 'ok', condition: published }
  if (published.reason === 'Waiting')
    return { works: false, label: 'On its way', tone: 'progress', condition: published }
  return { works: false, label: 'Not working', tone: 'error', detail: fault(published.reason), condition: published }
}
