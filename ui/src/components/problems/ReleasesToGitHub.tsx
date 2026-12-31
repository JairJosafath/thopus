// Where an app's releases go on GitHub, on its page (#1046): each part's repository and whether its releases get
// there, and the forms that publish one, replace its token, say whose issues are requests, or stop it. A token takes
// the right to change the project's settings beside the one to act on its apps; the requests take the latter alone.

import { useContext } from 'react'
import type { ProblemWriter } from '../../k8s/problems'
import { canWrite } from '../../k8s/session'
import type { ReleaseChoice, SettingsWriter } from '../../k8s/settings'
import type { Crew, Problem, ProblemRelease, ProblemRequests, ProblemRequestsMode, Project } from '../../k8s/types'
import { SessionContext } from '../../lib/hooks'
import { useAdvanced } from '../../lib/prefs'
import { titleOf } from '../../model/describe'
import {
  ISSUE_MODES,
  MOST_RELEASES,
  releaseChoices,
  releaseState,
  releaseToken,
  tokenOf,
  unpublishedParts,
} from '../../model/releasesToGitHub'
import { stopReleases } from '../../model/removal'
import { entryWithRequests, splitNames, withRequests } from '../../model/requests'
import { docs } from '../../model/versions'
import { NEW_TOKEN, StateOf, TokenNeeds } from '../settings/entries'
import { FactsList } from '../settings/FactsList'
import { MayChange } from '../settings/MayChange'
import { checked, SettingForm, type SettingField, type Values } from '../settings/SettingForm'
import { useOpenForm } from '../settings/useOpenForm'
import { useSettingsAccess } from '../settings/useSettings'
import { Button } from '../ui/kit'
import { WhoMay } from '../WhoActs'
import { writeError } from './errors'

const GUIDE = docs('guides/deploys.md')

type Open = { act: 'publish' } | { act: 'token' | 'requests' | 'stop'; release: ProblemRelease }

export function ReleasesToGitHub({
  problem,
  project,
  crews,
  settings,
  writer,
}: {
  problem: Problem
  project: Project | undefined
  /** The project's crews: a part's says whether its releases get there. */
  crews: Crew[]
  settings: SettingsWriter
  writer: ProblemWriter
}) {
  const { namespace } = problem.metadata
  const access = useSettingsAccess(settings, project ? [project] : [])
  const answers = canWrite(useContext(SessionContext), 'setting') === 'act'
  const [advanced] = useAdvanced()
  const { open, done, doneRef, show, close } = useOpenForm<Open>()
  // The operator publishes the releases of the parts that a plan made, and of no other.
  if (!problem.spec.idea) return null
  const title = titleOf(problem)
  const releases = problem.spec.releases ?? []
  const parts = unpublishedParts(problem)
  const can = access.may(namespace)
  const acts = access.acts(namespace)
  const mine = can === 'act' && acts
  return (
    <>
      <section className="panel" aria-label={`Releases of ${title} on GitHub`}>
        <h2 className="panel-title small-title">Releases on GitHub</h2>
        <p className="panel-text">
          Each release of a part can go to a repository on GitHub too, with its files and notes, where people find it.
        </p>
        {releases.length ? null : <p className="field-hint">None go there yet.</p>}
        {releases.map((r) => {
          const crew = crews.find((c) => c.metadata.name === r.unit && c.metadata.namespace === namespace)
          return (
            <div
              key={r.unit}
              className="settings-entry"
              role="group"
              aria-label={`${r.unit}, to ${r.github.repository}`}
            >
              <h3 className="panel-title small-title">
                {r.unit}, to {r.github.repository}
              </h3>
              <p className="settings-chat-state">
                <StateOf state={releaseState(r, crew)} />
              </p>
              <p className="panel-text">{releaseChoices(r).join(' ')}</p>
              {advanced ? (
                <p className="field-hint">
                  Token Secret <span className="mono">{r.github.tokenSecretRef.name}</span>
                </p>
              ) : null}
              {mine || answers ? (
                <div className="settings-form-actions">
                  {answers ? (
                    <Button variant="secondary" size="s" onClick={() => show({ act: 'requests', release: r })}>
                      Change its requests<span className="visually-hidden"> for {r.unit}</span>
                    </Button>
                  ) : null}
                  {mine ? (
                    <>
                      <Button variant="ghost" size="s" onClick={() => show({ act: 'token', release: r })}>
                        Replace the token<span className="visually-hidden"> of {r.unit}</span>
                      </Button>
                      <Button variant="ghost" size="s" onClick={() => show({ act: 'stop', release: r })}>
                        Stop publishing<span className="visually-hidden"> {r.unit}</span>
                      </Button>
                    </>
                  ) : null}
                </div>
              ) : null}
            </div>
          )
        })}
        {done ? (
          <p ref={doneRef} className="form-done" role="status" tabIndex={-1}>
            {done}
          </p>
        ) : null}
        <div className="settings-entry">
          {can === 'act' && !acts ? (
            <p className="field-hint">
              You may change the settings of this project, but not act on its apps, and this takes both. Whoever
              installed thopus gives that right. <WhoMay />
            </p>
          ) : can === 'act' && releases.length >= MOST_RELEASES ? (
            <p className="field-hint">An app publishes the releases of at most {MOST_RELEASES} parts.</p>
          ) : can === 'act' && !parts.length ? (
            <p className="field-hint">
              {releases.length
                ? 'The releases of every part go there.'
                : 'This app has no part yet. Once it has one, you publish its releases here.'}
            </p>
          ) : (
            <MayChange
              can={can}
              project={project}
              to="publish releases on GitHub"
              why="This needs a token of GitHub, which is a setting of the project."
              also={
                acts
                  ? undefined
                  : 'It takes the right to act on the apps too, which you don’t have either: whoever installed thopus gives it.'
              }
              guide={GUIDE}
              onOpen={() => show({ act: 'publish' })}
            >
              {releases.length ? 'Publish another part’s releases' : 'Publish releases on GitHub'}
            </MayChange>
          )}
        </div>
      </section>
      {open?.act === 'publish' ? (
        <SettingForm
          key="publish"
          title="Publish releases on GitHub"
          initial={{ unit: parts[0] ?? '', also: 'latest', mode: 'Ask' }}
          fields={(v) => publishFields(parts, v)}
          send={({ token, ...v }) => settings.publishReleases(problem, choiceOf(v), token)}
          sendLabel="Publish its releases"
          sendingLabel="Saving…"
          onDone={() => close('Saved. The next release goes there by itself, and shows here whether the token works.')}
          onCancel={() => close()}
        />
      ) : open ? (
        <ReleaseForm
          key={`${open.act}/${open.release.unit}`}
          act={open.act}
          release={open.release}
          problem={problem}
          settings={settings}
          writer={writer}
          onClose={close}
        />
      ) : null}
    </>
  )
}

const ALSO = [
  { value: 'latest', label: 'Show its newest release as Latest: leave this on for the part that people install' },
  { value: 'prefix', label: 'Put a word before each version, for a repository that several parts share' },
  { value: 'source', label: 'Put its source there too' },
  { value: 'requests', label: 'Take requests from the issues there' },
]

function publishFields(parts: string[], values: Values): SettingField[] {
  const also = checked(values.also)
  const requests = also.includes('requests')
  return [
    { key: 'unit', label: 'Part', options: parts.map((value) => ({ value, label: value })) },
    { key: 'repository', label: 'Repository on GitHub', placeholder: 'owner/name' },
    { key: 'also', label: 'With it', type: 'checks', optional: true, options: ALSO },
    ...(also.includes('prefix')
      ? [{ key: 'tagPrefix', label: 'Before each version', placeholder: 'cli-', hint: 'With cli- it is cli-v1.2.3.' }]
      : []),
    ...(also.includes('source')
      ? [
          {
            key: 'path',
            label: 'Folder for its source',
            placeholder: 'engine',
            hint: 'Each release replaces what is in it. A dot (.) is the whole repository.',
          },
          {
            key: 'sourcePrefix',
            label: 'Before each version of its source',
            optional: true,
            hint: 'Left empty, it is the folder: engine/v1.2.3.',
          },
        ]
      : []),
    ...(requests ? requestFields(values, ['Ask', 'On']) : []),
    {
      key: 'token',
      label: 'Token',
      type: 'secret',
      above: <TokenNeeds help={releaseToken({ requests, teams: requests && Boolean(values.teams?.trim()) })} />,
      hint: 'It is sent to GitHub and nowhere else, and no page shows it again.',
    },
  ]
}

function requestFields(values: Values, modes: ProblemRequestsMode[]): SettingField[] {
  const mode = values.mode as ProblemRequestsMode
  const which: SettingField = {
    key: 'mode',
    label: 'Each request',
    options: modes.map((value) => ({ value, label: ISSUE_MODES[value].label })),
    hint: ISSUE_MODES[mode].means,
  }
  if (mode === 'Off') return [which]
  return [
    which,
    {
      key: 'authors',
      label: 'People who may ask',
      optional: Boolean(values.teams?.trim()),
      placeholder: 'ada, grace',
      hint: 'Their names on GitHub, with commas between them.',
    },
    {
      key: 'teams',
      label: 'Teams that may ask',
      optional: true,
      placeholder: 'acme/makers',
      hint: 'Organization and team on GitHub, with commas between them.',
    },
  ]
}

/** Reading none keeps who may ask, for the day it is on again. */
const requestsOf = (previous: ProblemRequests | undefined, { mode, authors = '', teams = '' }: Values) =>
  mode === 'Off'
    ? withRequests(previous, mode, previous?.authors ?? [], previous?.teams ?? [])
    : withRequests(previous, mode as ProblemRequestsMode, splitNames(authors), splitNames(teams))

function choiceOf({ unit, repository, also, tagPrefix, path, sourcePrefix, mode, ...whose }: Values): ReleaseChoice {
  return {
    unit,
    repository,
    ...(tagPrefix ? { tagPrefix } : {}),
    ...(checked(also).includes('latest') ? {} : { latest: false }),
    ...(path ? { source: { path, ...(sourcePrefix ? { tagPrefix: sourcePrefix } : {}) } } : {}),
    ...(mode ? { requests: requestsOf(undefined, { mode, ...whose }) } : {}),
  }
}

const CHANGED =
  'Somebody changed this entry while the form was open, so nothing was saved. Cancel, and look at it as it is now.'

function ReleaseForm({
  act,
  release,
  problem,
  settings,
  writer,
  onClose,
}: {
  act: 'token' | 'requests' | 'stop'
  /** As it was when the form opened. */
  release: ProblemRelease
  /** As it is now. */
  problem: Problem
  settings: SettingsWriter
  writer: ProblemWriter
  onClose: (said?: string) => void
}) {
  const cancel = () => onClose()
  const { unit, github, requests } = release
  if (act === 'token')
    return (
      <SettingForm
        title={`Replace the token of ${unit}`}
        about={`${NEW_TOKEN} It is sent to GitHub and nowhere else.`}
        fields={() => [{ key: 'token', label: 'Token', type: 'secret', above: <TokenNeeds help={tokenOf(release)} /> }]}
        send={({ token }) => settings.replaceReleaseToken(problem, release, token)}
        sendLabel="Replace the token"
        sendingLabel="Replacing…"
        onDone={() => onClose('The token is replaced. The next release goes out with it.')}
        onCancel={cancel}
      />
    )
  if (act === 'requests')
    return (
      <SettingForm
        title={`Requests from the issues of ${github.repository}`}
        about="Its token must be able to read and write issues there. If it can’t, replace the token too."
        initial={{
          mode: requests?.mode ?? 'Off',
          authors: (requests?.authors ?? []).join(', '),
          teams: (requests?.teams ?? []).join(', '),
        }}
        fields={(v) => requestFields(v, ['Ask', 'On', 'Off'])}
        send={async (v) => {
          // The whole list is sent, from the app as it is now: only this entry must be as it was.
          const now = problem.spec.releases ?? []
          const same = now.find((r) => r.unit === unit)
          if (JSON.stringify(same) !== JSON.stringify(release)) throw new Error(CHANGED)
          const next = entryWithRequests(release, requestsOf(requests, v))
          await writer.setSettings(problem.metadata.namespace ?? '', problem.metadata.name, {
            releases: now.map((r) => (r === same ? next : r)),
            resourceVersion: problem.metadata.resourceVersion,
          })
        }}
        failed={writeError}
        sendLabel="Save"
        sendingLabel="Saving…"
        onDone={() => onClose('Saved.')}
        onCancel={cancel}
      />
    )
  const { title, facts, sendLabel, sendingLabel, done } = stopReleases(release)
  return (
    <SettingForm
      title={title}
      fields={() => []}
      send={() => settings.stopReleases(problem, release)}
      sendLabel={sendLabel}
      sendingLabel={sendingLabel}
      sendVariant="danger"
      onDone={() => onClose(done)}
      onCancel={cancel}
    >
      <FactsList facts={facts} />
    </SettingForm>
  )
}
