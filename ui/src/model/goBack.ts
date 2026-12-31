// Going back to a version (#994, docs/plans/done/everyday-settings-in-the-ui.md):
// which versions a place can go back to, what else waits while it is kept on
// one, and what happens once it follows new versions again. Pure: the CRD
// judges a version's shape, and the operator says when there is no such release.

import type { DeployTarget, UnitDeploy } from '../k8s/types'
import { memberOf, type DeployRow } from './deploys'
import { compareVersions } from './shipped'
import { asks } from './whereItGoes'

/** Whether something runs at the target: a page of releases keeps every version, so there is nothing to go back to. */
export const runsThings = (target: DeployTarget): boolean =>
  ['argoCD', 'cloudFormation'].includes(memberOf(target).member)

/** Whether a person can go back there: something runs, or ran, at a place that is still in the list. */
export function canGoBack(row: DeployRow, targets: DeployTarget[]): boolean {
  const target = targets.find((t) => t.metadata.name === row.target)
  return Boolean(row.entry && target && runsThings(target) && (row.status?.version || row.status?.before?.length))
}

/**
 * The versions to choose from, the last to run first: those that ran there
 * before, and first the one that ran until now when another is on its way or
 * failed. Never the version it should run now.
 */
export function earlierVersions({ status }: DeployRow): string[] {
  if (!status) return []
  const { version, before = [], wantedVersion, phase } = status
  const replaced = version && (phase === 'Failed' || phase === 'Deploying') ? [version] : []
  return [...replaced, ...before.filter((v) => v !== version)].filter((v) => v !== wantedVersion)
}

/** The version to offer first: the last to run that is older than the one that should run now. */
export function firstBack(row: DeployRow): string | undefined {
  // While a newer one only waits, what counts is what runs.
  const { version, wantedVersion, phase } = row.status ?? {}
  const now = (phase === 'Waiting' ? version : wantedVersion) ?? version
  return earlierVersions(row).find((v) => !now || compareVersions(v, now) < 0)
}

/** Why a version typed by hand isn't taken, or undefined. */
export function whyNotBack(version: string, row: DeployRow): string | undefined {
  const { version: running, before = [], phase } = row.status ?? {}
  if (!/^[A-Za-z0-9][A-Za-z0-9._+-]{0,127}$/.test(version))
    return 'Write it as the release is named: letters, numbers and . _ + -'
  if (version === row.pinned) return `It is kept on ${version} already.`
  if (version === running && phase === 'Deployed') return `${version} runs there now.`
  const ran = [...before, ...(running ? [running] : [])]
  // A new version takes its own way there: after the places before it, and a yes.
  if (!ran.includes(version) && ran.every((v) => compareVersions(version, v) > 0))
    return `${version} is newer than what ran there. This only goes back.`
  return undefined
}

/** The places that get no newer version either, as they come after this one. */
export function waitingWith(target: string, rows: DeployRow[]): string[] {
  return rows.filter((r) => r.after === target && !r.pinned).flatMap((r) => [r.target, ...waitingWith(r.target, rows)])
}

/** What follows once a place takes new versions again. */
export type Next =
  /** Nothing newer is there. */
  | { is: 'none' }
  /** The newest sets off at once. */
  | { is: 'now'; version: string; ranBefore: boolean }
  /** It waits for a person. */
  | { is: 'yes'; version: string; ranBefore: boolean }
  /** It waits for the place before. */
  | { is: 'after'; version: string; after: string; ranBefore: boolean }

/** As model.NextDeploy decides once the entry keeps no version: the place before first, then the yes. */
export function nextOf(
  row: DeployRow,
  rows: DeployRow[],
  target: DeployTarget | undefined,
  newest: string | undefined,
): Next {
  if (!newest || newest === row.status?.version) return { is: 'none' }
  const next = { version: newest, ranBefore: Boolean(row.status?.before?.includes(newest)) }
  const previous = row.after ? rows.find((r) => r.target === row.after)?.status : undefined
  const runs =
    previous?.phase === 'Deployed' &&
    previous.version === newest &&
    (!previous.health || previous.health === 'Healthy' || previous.health === 'Unknown')
  if (row.after && !runs) return { is: 'after', after: row.after, ...next }
  // An environment that can't be read may ask: never promise that nobody is asked, nor the other way round.
  if ((!target || asks(target)) && row.approved !== newest) return { is: 'yes', ...next }
  return { is: 'now', ...next }
}

/** A JSON patch operation of the version a place is kept on. */
export type VersionOp =
  | { op: 'test'; path: string; value: UnitDeploy }
  | { op: 'add'; path: string; value: string }
  | { op: 'remove'; path: string }

/**
 * The patch that keeps the entry `index` on `version`, or without one lets it
 * follow new versions again, after a test of the whole entry as read. The
 * version is approved in the same write: else a place that asks for a yes
 * would wait for a second one.
 */
export function versionPatch(index: number, entry: UnitDeploy, version?: string): VersionOp[] {
  const at = `/spec/deploy/${index}`
  const test: VersionOp = { op: 'test', path: at, value: entry }
  return version === undefined
    ? [test, { op: 'remove', path: `${at}/version` }]
    : [
        test,
        { op: 'add', path: `${at}/version`, value: version },
        { op: 'add', path: `${at}/approved`, value: version },
      ]
}
