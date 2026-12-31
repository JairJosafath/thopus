// Where an app's requests come from beside GitHub, on its page (#994): the Linear teams and Jira projects it reads,
// whether each works, and the forms that connect one, replace its key, say what happens with its requests, or
// disconnect it. It takes two rights: a key is a setting of the project, and what it brings in is work for the app.

import type { SettingsWriter } from '../../k8s/settings'
import type { Problem, ProblemRequestSource, ProblemRequestsMode, Project } from '../../k8s/types'
import { titleOf } from '../../model/describe'
import { disconnectSource } from '../../model/removal'
import {
  cloudIDHelp,
  modeOf,
  MOST_SOURCES,
  someWait,
  SOURCE_MODES,
  sourceState,
  sourceTitle,
  trackerKey,
  trackerName,
  trackerOf,
  TRACKERS,
  type Tracker,
} from '../../model/requestSources'
import { docs } from '../../model/versions'
import { NEW_TOKEN, StateOf, TokenNeeds } from '../settings/entries'
import { FactsList } from '../settings/FactsList'
import { MayChange } from '../settings/MayChange'
import { SettingForm, type SettingField } from '../settings/SettingForm'
import { useOpenForm } from '../settings/useOpenForm'
import { useSettingsAccess } from '../settings/useSettings'
import { Button } from '../ui/kit'
import { WhoMay } from '../WhoActs'

const GUIDE = docs('guides/requests.md')

type Open = { act: 'connect' } | { act: 'key' | 'mode' | 'stop'; source: ProblemRequestSource }

export function RequestSources({
  problem,
  project,
  settings,
}: {
  problem: Problem
  project: Project | undefined
  settings: SettingsWriter
}) {
  const { namespace } = problem.metadata
  const access = useSettingsAccess(settings, project ? [project] : [])
  const { open, done, doneRef, show, close } = useOpenForm<Open>()
  // Nobody plans one written by hand, so nothing would become of a request.
  if (!problem.spec.idea) return null
  const title = titleOf(problem)
  const sources = problem.spec.requestSources ?? []
  const can = access.may(namespace)
  const acts = access.acts(namespace)
  const mine = can === 'act' && acts
  return (
    <>
      <section className="panel" aria-label={`Requests from Linear and Jira for ${title}`}>
        <h2 className="panel-title small-title">Requests from Linear and Jira</h2>
        <p className="panel-text">
          People ask for something where they work already: an open item with a label you choose is a request to this
          app. Once it ships, the item says so.
        </p>
        {sources.length ? null : <p className="field-hint">It reads neither of them.</p>}
        {sources.map((s) => {
          const mode = modeOf(s)
          const name = sourceTitle(s)
          return (
            <div key={s.name} className="settings-entry" role="group" aria-label={name}>
              <h3 className="panel-title small-title">{name}</h3>
              <p className="settings-chat-state">
                <StateOf state={sourceState(problem, s)} />
              </p>
              <p className="panel-text">
                Items with the label <strong>{(s.jira ?? s.linear)?.label}</strong>. {SOURCE_MODES[mode].means}
              </p>
              {mine ? (
                <div className="settings-form-actions">
                  <Button variant="secondary" size="s" onClick={() => show({ act: 'mode', source: s })}>
                    Change what happens<span className="visually-hidden"> with requests from {name}</span>
                  </Button>
                  <Button variant="ghost" size="s" onClick={() => show({ act: 'key', source: s })}>
                    Replace the key<span className="visually-hidden"> of {name}</span>
                  </Button>
                  <Button variant="ghost" size="s" onClick={() => show({ act: 'stop', source: s })}>
                    Disconnect<span className="visually-hidden"> {name}</span>
                  </Button>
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
          ) : can === 'act' && sources.length >= MOST_SOURCES ? (
            <p className="field-hint">An app reads at most {MOST_SOURCES} places. Disconnect one to connect another.</p>
          ) : (
            <MayChange
              can={can}
              project={project}
              to="connect Linear or Jira"
              why="This needs a key of your tracker, which is a setting of the project."
              also={
                acts
                  ? 'You may still accept and decline requests.'
                  : 'It takes the right to act on the apps too, which you don’t have either: whoever installed thopus gives it.'
              }
              guide={GUIDE}
              onOpen={() => show({ act: 'connect' })}
            >
              {sources.length ? 'Connect another one' : 'Connect Linear or Jira'}
            </MayChange>
          )}
        </div>
      </section>
      {open?.act === 'connect' ? (
        <SettingForm
          key="connect"
          title="Connect Linear or Jira"
          about="At first each request waits for you. You can change that once it is connected."
          initial={{ tracker: 'linear' }}
          fields={(v) => connectFields(v.tracker as Tracker, v.site)}
          send={({ tracker, email, token, ...at }) =>
            settings.connectRequests(problem, tracker as Tracker, at, { ...(email ? { email } : {}), token })
          }
          sendLabel="Connect"
          sendingLabel="Connecting…"
          onDone={() => close('Connected. Within about a minute it says here whether the key works.')}
          onCancel={() => close()}
        />
      ) : open ? (
        <SourceForm
          key={`${open.act}/${open.source.name}`}
          act={open.act}
          source={open.source}
          problem={problem}
          settings={settings}
          onClose={close}
        />
      ) : null}
    </>
  )
}

function connectFields(tracker: Tracker, site: string | undefined): SettingField[] {
  const which: SettingField = { key: 'tracker', label: 'Which one', options: TRACKERS }
  const label: SettingField = {
    key: 'label',
    label: 'Label',
    placeholder: 'factory',
    hint: `An open item with it is a request. Whoever may put it on an item${tracker === 'jira' ? ', which is whoever may edit it,' : ''} may ask.`,
  }
  if (tracker === 'jira')
    return [
      which,
      { key: 'site', label: 'Site', placeholder: 'https://your-site.atlassian.net' },
      { key: 'cloudID', label: 'Cloud ID of the site', above: <TokenNeeds help={cloudIDHelp(site)} /> },
      { key: 'project', label: 'Project', placeholder: 'SHOP', hint: 'Its short name, as in SHOP-7.' },
      label,
      ...keyFields('jira'),
    ]
  return [
    which,
    { key: 'team', label: 'Team', placeholder: 'ENG', hint: 'Its short name, as in ENG-412.' },
    label,
    ...keyFields('linear'),
  ]
}

function keyFields(tracker: Tracker): SettingField[] {
  const above = <TokenNeeds help={trackerKey(tracker)} />
  if (tracker === 'jira')
    return [
      {
        key: 'email',
        label: 'E-mail address of the account',
        above,
        hint: 'It is stored with the token, and no page shows it.',
      },
      { key: 'token', label: 'API token', type: 'secret' },
    ]
  return [{ key: 'token', label: 'API key', type: 'secret', above }]
}

function SourceForm({
  act,
  source,
  problem,
  settings,
  onClose,
}: {
  act: 'key' | 'mode' | 'stop'
  source: ProblemRequestSource
  problem: Problem
  settings: SettingsWriter
  onClose: (said?: string) => void
}) {
  const cancel = () => onClose()
  const name = sourceTitle(source)
  if (act === 'key')
    return (
      <SettingForm
        title={`Replace the key of ${name}`}
        about={`${NEW_TOKEN} It is sent to ${trackerName(source)} and nowhere else.`}
        fields={() => keyFields(trackerOf(source))}
        send={(credential) => settings.replaceRequestsKey(problem, source, credential)}
        sendLabel="Replace the key"
        sendingLabel="Replacing…"
        onDone={() => onClose('The key is replaced. Within about a minute it says here whether it works.')}
        onCancel={cancel}
      />
    )
  if (act === 'mode')
    return (
      <SettingForm
        title={`What happens with requests from ${name}`}
        initial={{ mode: modeOf(source) }}
        fields={({ mode }) => [
          {
            key: 'mode',
            label: 'Each request',
            options: (['Ask', 'On', 'Off'] as const).map((value) => ({ value, label: SOURCE_MODES[value].label })),
            hint: `${SOURCE_MODES[mode as ProblemRequestsMode].means}${
              mode === 'On' && someWait(problem, source) ? ' What waits for you from there now goes through too.' : ''
            }`,
          },
        ]}
        send={async ({ mode }) => {
          if (mode !== modeOf(source)) await settings.setRequestsMode(problem, source, mode as ProblemRequestsMode)
        }}
        sendLabel="Save"
        sendingLabel="Saving…"
        onDone={() => onClose('Saved.')}
        onCancel={cancel}
      />
    )
  const { title, facts, sendLabel, sendingLabel, done } = disconnectSource(source, name)
  return (
    <SettingForm
      title={title}
      fields={() => []}
      send={() => settings.stopRequests(problem, source)}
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
