// The releases the Crews tagged: each Crew's last one, as its status has it.

import type { Crew, CrewRelease, Unit } from '../k8s/types'
import { deploysOf, healthTone, type DeployRow } from './deploys'
import type { Tone } from './describe'
import { REPO_URL } from './versions'
import { compareText } from './order'

export interface CrewReleaseRow {
  /** "<namespace>/<crew>". */
  key: string
  namespace: string
  crew: string
  unit: string
  release: CrewRelease
}

/** Each Crew's last release, newest first. */
export function crewReleases(crews: Crew[]): CrewReleaseRow[] {
  return crews
    .filter((c) => c.status?.lastRelease)
    .map((c) => ({
      key: `${c.metadata.namespace ?? ''}/${c.metadata.name}`,
      namespace: c.metadata.namespace ?? '',
      crew: c.metadata.name,
      unit: c.spec.unitRef.name,
      release: c.status!.lastRelease!,
    }))
    .sort((a, b) => compareText(b.release.time, a.release.time) || compareText(a.key, b.key))
}

/**
 * The deploy targets Work's Releases grid has a column for (#490, after Figma's
 * 07 Releases): each target the rows' Units ship to, in the order of their
 * spec.deploy, first seen first.
 */
export function releaseTargets(rows: CrewReleaseRow[], units: Unit[]): string[] {
  const targets: string[] = []
  for (const row of rows)
    for (const d of deploysOf(unitOf(row, units) ?? NO_UNIT)) if (!targets.includes(d.target)) targets.push(d.target)
  return targets
}

const NO_UNIT = { metadata: { name: '' }, spec: {} } as Unit

/** The Unit a release row's Crew works, in its namespace. */
export function unitOf(row: CrewReleaseRow, units: Unit[]): Unit | undefined {
  return units.find((u) => u.metadata.name === row.unit && (u.metadata.namespace ?? '') === row.namespace)
}

/** One cell of the grid: what runs at a target, in a tone and words, or why nothing does. */
export interface DeployCell {
  /** A badge's tone and words; none for a cell that only says why nothing runs there. */
  tone?: Tone
  label: string
  /** What runs there and what comes next, such as "runs v0.1.0 · v0.2.0 next". */
  detail?: string
  /** The version waits for a person to approve it. */
  awaiting?: string
  issue?: { number: number; url?: string }
}

/**
 * What runs at `target` for the row's Unit. Absence is said in words (R-039 of
 * the UX review): "Not a target" for a Unit that doesn't ship there, "Not yet"
 * or "Waits for <target>" for one that hasn't yet.
 */
export function deployCell(row: CrewReleaseRow, units: Unit[], target: string): DeployCell {
  const unit = unitOf(row, units)
  const deploy: DeployRow | undefined = unit ? deploysOf(unit).find((d) => d.target === target) : undefined
  if (!deploy) return { label: 'Not a target' }
  const s = deploy.status
  if (!s) return { label: deploy.after ? `Waits for ${deploy.after}` : 'Not yet' }
  const runs = s.version ? `runs ${s.version}` : 'runs nothing yet'
  const next = s.wantedVersion && s.wantedVersion !== s.version ? ` · ${s.wantedVersion} next` : ''
  const cell: DeployCell = { label: '', detail: runs + next }
  if (s.issue) cell.issue = { number: s.issue.number, url: s.issue.url }
  switch (s.phase) {
    case 'Deployed':
      return { ...cell, tone: healthTone(s.health), label: s.health && s.health !== 'Unknown' ? s.health : 'Deployed' }
    case 'Deploying':
      return { ...cell, tone: 'progress', label: 'Deploying' }
    case 'Failed':
      return { ...cell, tone: 'error', label: 'Failed' }
    default:
      if (deploy.awaiting) return { ...cell, tone: 'waiting', label: 'Waits for approval', awaiting: deploy.awaiting }
      return { ...cell, tone: 'waiting', label: deploy.after ? `Waits for ${deploy.after}` : 'Waiting' }
  }
}

/** How a release's CI runs went, as a badge. */
export const RELEASE_RUN_TONE: Record<NonNullable<CrewRelease['run']>, Tone> = {
  Waiting: 'unknown',
  Running: 'progress',
  Succeeded: 'ok',
  Failed: 'error',
}

/** How publishing a release went, as a badge. */
export const PUBLISH_TONE: Record<NonNullable<CrewRelease['publish']>['state'], Tone> = {
  Pending: 'unknown',
  Publishing: 'progress',
  Published: 'ok',
  Failed: 'error',
}

/** How the CI runs a release's tag started went, in words. */
export const RELEASE_RUN: Record<NonNullable<CrewRelease['run']>, string> = {
  Waiting: 'waiting to start',
  Running: 'running',
  Succeeded: 'succeeded',
  Failed: 'one failed',
}

/** Why publishing a release failed, in words: the reasons of a Crew's Published condition. */
export const PUBLISH_REASON: Record<string, string> = {
  SecretMissing: 'the token’s secret is missing',
  SecretUnreadable: 'the token’s secret can’t be read',
  Unauthorized: 'GitHub refused the token for the target repository',
  RepositoryNotFound: 'GitHub has no such repository the token can see',
  EmptyRepository: 'the repository has no commit yet',
  NoReleaseFiles: 'the release has no files to publish',
  TagTaken: 'the release’s tag is taken by one the factory didn’t make',
  GitHubError: 'GitHub failed',
  SourceTagTaken: 'the source’s tag is taken by a commit with other files',
  FolderOverlaps: 'its source folder overlaps another Crew’s',
  SourceTooLarge: 'a file of the source is too large for GitHub',
  BranchProtected: 'the repository’s default branch is protected',
  RepositoryRenamed: 'the target repository was renamed',
  RepositoryReplaced: 'the target repository is another one than the Crew published to before',
  LicenseMissing: 'the source has no license at its root',
  ReadmeMissing: 'the source has no README at its root',
  SecretFound: 'the source holds a secret',
}

/** Why the Crew's last publish failed, in words; undefined unless it failed for a reason known here. */
export function publishFailure(crew: Crew): string | undefined {
  if (crew.status?.lastRelease?.publish?.state !== 'Failed') return undefined
  const reason = crew.status.conditions?.find((c) => c.type === 'Published' && c.status === 'False')?.reason
  return reason ? PUBLISH_REASON[reason] : undefined
}

/**
 * Where docs/design.md says how a Crew's publishReleases moves to a github
 * DeployTarget (Publishing a release): the field is deprecated by #1070.
 */
export const PUBLISH_MIGRATION_URL = `${REPO_URL}/blob/main/docs/design.md#publishing-a-release`
