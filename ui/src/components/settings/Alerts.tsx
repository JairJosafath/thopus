// Alerts in Settings (#994; docs/plans/done/everyday-settings-in-the-ui.md, step 11): the tools whose alerts each project
// takes, whether anything has come in from them yet, and the forms that connect one, give it a new word or
// disconnect it. The word is made in this page and shown once, after the server stored it: it is in this
// component's memory alone, and gone with the card that shows it.

import { useContext, useEffect, useRef, useState, type ReactNode } from 'react'
import { whyKept } from '../../../settings-uses.mjs'
import { signInState } from '../../k8s/session'
import { readOf, troublesOf } from '../../k8s/sources'
import { RESOURCES, type AlertSource, type AlertTool, type Project, type Unit } from '../../k8s/types'
import { SessionContext, useNow } from '../../lib/hooks'
import { useAdvanced } from '../../lib/prefs'
import {
  ALERT_TOOLS,
  alertsAddress,
  alertsFailure,
  alertsName,
  alertState,
  makeWord,
  PART_LABEL,
  received,
  setByHand,
  toCopy,
  toolName,
  whatAnAlertDoes,
} from '../../model/alerts'
import { timeAgo } from '../../model/describe'
import { removeAlerts } from '../../model/removal'
import { removingSince } from '../../model/removing'
import { SECTION_GUIDES } from '../../model/settings'
import { PanelState } from '../PanelState'
import { Button } from '../ui/kit'
import { mayIn, projectField, StateOf, WhoChanges } from './entries'
import { HowToChange, SettingsCard } from './layout'
import { projectTitle, type SectionProps } from './Lists'
import { RemoveForm } from './RemoveForm'
import { SettingForm, type SettingField } from './SettingForm'
import { useOpenForm } from './useOpenForm'
import type { SettingsAccess } from './useSettings'

/** A tool to set up: where it sends, and the word, which only the card right after it was made has. */
interface ToSetUp {
  project: string
  name: string
  type: AlertTool
  word?: string
  /** It had another one before, which is refused now. */
  replaced?: boolean
}

type Open =
  | { act: 'connect' }
  | { act: 'word'; source: AlertSource }
  | { act: 'remove'; source: AlertSource }
  | ({ act: 'setUp' } & ToSetUp)

const labelOf = (type: AlertTool) => (type === 'generic' ? 'A tool that posts JSON' : toolName(type))

export function AlertsSection(props: SectionProps & { access: SettingsAccess }) {
  // Another person signed in, or nobody any more: what was shown to the one before goes.
  return <Alerts key={useContext(SessionContext)?.user?.name ?? ''} {...props} />
}

function Alerts({ data, connection, access }: SectionProps & { access: SettingsAccess }) {
  const { open, done, doneRef, show, close } = useOpenForm<Open>()
  const session = useContext(SessionContext)
  const base = session?.alertsURL
  const [advanced] = useAdvanced()
  const now = useNow()
  const troubles = troublesOf(connection, RESOURCES.alertSources).filter((t) => t.code !== 404)
  const mine = mayIn(access, data.projects).filter((p) => !removingSince(p))
  const ago = (iso: string) => timeAgo(iso, now)
  // The browser keeps a page it leaves, to come back to it: without the word.
  const setUp = open?.act === 'setUp'
  useEffect(() => {
    if (!setUp) return
    const leave = () => close()
    addEventListener('pagehide', leave)
    return () => removeEventListener('pagehide', leave)
  })
  return (
    <>
      <SettingsCard
        title="Alerts"
        about="Tools that watch your apps, such as Alertmanager or Sentry. What they report becomes an issue for the part it is about."
      >
        <PanelState
          small
          loaded={readOf(connection, RESOURCES.alertSources)}
          troubles={troubles}
          empty={!data.alertSources.length}
          loading="Loading the tools…"
          emptyText="No tool sends its alerts here."
        >
          {data.alertSources.map((s) => {
            const { name, namespace = '' } = s.metadata
            const project = projectTitle(data, s)
            const may = access.may(namespace) === 'act'
            const stays = mine.some((p) => p.metadata.namespace === namespace)
            const byHand = setByHand(s)
            const called = (
              <span className="visually-hidden">
                {' '}
                of {name} in {project}
              </span>
            )
            return (
              <div key={`${namespace}/${name}`} className="settings-entry">
                <h3 className="panel-title small-title">{name}</h3>
                <p className="field-hint">
                  {labelOf(s.spec.type)}, for {project}
                </p>
                <p className="settings-chat-state">
                  <StateOf state={alertState(s)} />
                </p>
                {received(s, ago).map((line) => (
                  <p key={line} className="settings-received">
                    {line}
                  </p>
                ))}
                {advanced && s.status?.unmatched?.message ? (
                  <p className="field-hint mono settings-detail">{s.status.unmatched.message}</p>
                ) : null}
                {byHand.length ? (
                  <p className="field-hint">
                    Somebody set more for it by hand, which has no form here and stays as it is: {byHand.join('; ')}.
                  </p>
                ) : null}
                {may && !stays ? (
                  <p className="field-hint">{project} is being removed, so nothing new is connected there.</p>
                ) : null}
                {may ? (
                  <div className="settings-form-actions">
                    {base && stays ? (
                      <>
                        <Button
                          variant="secondary"
                          size="s"
                          onClick={() => show({ act: 'setUp', project: namespace, name, type: s.spec.type })}
                        >
                          How to set it up{called}
                        </Button>
                        <Button variant="ghost" size="s" onClick={() => show({ act: 'word', source: s })}>
                          {s.spec.type === 'sentry' ? 'Replace the client secret' : 'Make a new word'}
                          {called}
                        </Button>
                      </>
                    ) : null}
                    {whyKept('alerts', s) ? null : (
                      <Button variant="ghost" size="s" onClick={() => show({ act: 'remove', source: s })}>
                        Disconnect
                        <span className="visually-hidden">
                          {' '}
                          {name} from {project}
                        </span>
                      </Button>
                    )}
                  </div>
                ) : null}
              </div>
            )
          })}
        </PanelState>
        {done ? (
          <p ref={doneRef} className="form-done" role="status" tabIndex={-1}>
            {done}
          </p>
        ) : null}
        {signInState(session) === 'in' && session?.settings && !base ? (
          <HowToChange guide={SECTION_GUIDES.alerts}>
            No tool can be connected yet: thopus has no address that alerts can be sent to. Whoever installed thopus
            gives it one.
          </HowToChange>
        ) : mine.length ? (
          <div className="settings-form-actions">
            <Button variant="secondary" size="s" onClick={() => show({ act: 'connect' })}>
              Connect a tool
            </Button>
          </div>
        ) : null}
        <WhoChanges
          access={access}
          projects={data.projects}
          guide={SECTION_GUIDES.alerts}
          what="connect or disconnect a tool that sends alerts"
        >
          Whoever installed thopus connects or disconnects a tool that sends alerts.
        </WhoChanges>
      </SettingsCard>
      {open?.act === 'connect' && base ? (
        <ConnectForm
          data={data}
          projects={mine}
          base={base}
          access={access}
          onDone={(made) => (made.word ? show({ act: 'setUp', ...made }) : close(connected(made)))}
          onCancel={() => close()}
        />
      ) : open?.act === 'word' && base ? (
        <WordForm
          key={open.source.metadata.uid}
          source={open.source}
          access={access}
          onDone={(made) =>
            made.word
              ? show({ act: 'setUp', ...made })
              : close('The client secret is replaced. What Sentry signs with the new one is taken now.')
          }
          onCancel={() => close()}
        />
      ) : open?.act === 'remove' ? (
        <RemoveForm
          key={`remove/${open.source.metadata.uid}`}
          removal={removeAlerts(open.source)}
          entry={open.source}
          data={data}
          access={access}
          onClose={close}
        />
      ) : open?.act === 'setUp' && base ? (
        <SetUpCard
          key={`${open.project}/${open.name}`}
          at={open}
          base={base}
          units={data.units}
          source={data.alertSources.find((s) => s.metadata.namespace === open.project && s.metadata.name === open.name)}
          onClose={() => close()}
        />
      ) : null}
    </>
  )
}

const connected = ({ name }: ToSetUp) =>
  `${name} is connected. Nothing has come in yet: choose the integration as the action of an alert in Sentry, and send a test.`

function ConnectForm({
  data,
  projects,
  base,
  access,
  onDone,
  onCancel,
}: {
  data: SectionProps['data']
  projects: Project[]
  base: string
  access: SettingsAccess
  onDone: (made: ToSetUp) => void
  onCancel: () => void
}) {
  const made = useRef<ToSetUp>(undefined)
  // What the last press sent, for the words of its refusal.
  const sent = useRef<AlertTool>('alertmanager')
  const first = projects[0]?.metadata.namespace ?? ''
  const chosen = (v: Record<string, string>) => {
    const project = v.project ?? first
    const type = (v.type ?? 'alertmanager') as AlertTool
    return { project, type, name: v.name?.trim() || alertsName(type, project, data.alertSources) }
  }
  return (
    <SettingForm
      title="Connect a tool that sends alerts"
      initial={{ project: first, type: 'alertmanager' }}
      fields={(v) => {
        const { project, type, name } = chosen(v)
        const address = alertsAddress(base, project, name)
        return [
          ...projectField(projects),
          { key: 'type', label: 'Which one', options: ALERT_TOOLS },
          {
            key: 'name',
            label: 'Its name here',
            optional: true,
            placeholder: alertsName(type, project, data.alertSources),
            hint: 'It stands in each issue that comes of its alerts, and at the end of the address they are sent to. It can’t change later.',
            above: (
              <div className="settings-needs">
                {whatAnAlertDoes(project, data.crews).map((line) => (
                  <p key={line}>{line}</p>
                ))}
              </div>
            ),
          },
          ...(type === 'sentry' ? [secretField(<SentrySteps address={address} />)] : []),
        ]
      }}
      send={async ({ secret, ...values }) => {
        const at = chosen(values)
        sent.current = at.type
        const word = at.type === 'sentry' ? undefined : makeWord()
        await access.writer.connectAlerts(at.project, at.name, at.type, word ?? secret)
        made.current = { ...at, word }
      }}
      failed={(err) => alertsFailure(err, sent.current, true)}
      sendLabel="Connect"
      sendingLabel="Connecting…"
      onDone={() => made.current && onDone(made.current)}
      onCancel={onCancel}
    />
  )
}

const secretField = (above?: ReactNode): SettingField => ({
  key: 'secret',
  label: 'The integration’s client secret',
  type: 'secret',
  hint: 'Sentry signs with it what it sends, so thopus knows that it is from Sentry. Nobody can read it here again.',
  above,
})

function WordForm({
  source,
  access,
  onDone,
  onCancel,
}: {
  source: AlertSource
  access: SettingsAccess
  onDone: (made: ToSetUp) => void
  onCancel: () => void
}) {
  const made = useRef<ToSetUp>(undefined)
  const { name, namespace: project = '' } = source.metadata
  const { type } = source.spec
  const tool = toolName(type)
  const sentry = type === 'sentry'
  return (
    <SettingForm
      title={sentry ? `Replace the client secret of ${name}` : `Make a new word for ${name}`}
      about={
        sentry
          ? 'Nobody can read the stored one, so the new one takes its place. What Sentry signs with the old one is refused from then on.'
          : `Nobody can read the stored word, so a new one takes its place. From then on thopus refuses what comes with the old one, until the new one is in ${tool}.${
              type === 'generic'
                ? ' It goes along with each alert: a tool that signed its alerts with the old one has to send the new one instead.'
                : ''
            }`
      }
      fields={() => (sentry ? [secretField()] : [])}
      send={async ({ secret }) => {
        const word = sentry ? undefined : makeWord()
        await access.writer.replaceAlertsWord(source, word ?? secret)
        made.current = { project, name, type, word, replaced: true }
      }}
      failed={(err) => alertsFailure(err, type, false)}
      sendLabel={sentry ? 'Replace the client secret' : 'Make a new word'}
      sendingLabel={sentry ? 'Replacing…' : 'Making it…'}
      onDone={() => made.current && onDone(made.current)}
      onCancel={onCancel}
    />
  )
}

/** What to do in the tool: where it sends, the word when it was just made, and the tool's own settings. */
function SetUpCard({
  at: { project, name, type, word, replaced },
  base,
  units,
  source,
  onClose,
}: {
  at: ToSetUp
  base: string
  units: Unit[]
  /** The entry as it is now, which says when something has come in. */
  source: AlertSource | undefined
  onClose: () => void
}) {
  const card = useRef<HTMLDivElement>(null)
  useEffect(() => card.current?.focus(), [])
  const address = alertsAddress(base, project, name)
  const tool = toolName(type)
  const copy = toCopy(type, address)
  const label = source?.spec.unitLabel ?? PART_LABEL
  const parts = units.filter((u) => u.metadata.namespace === project).map((u) => u.metadata.name)
  return (
    <SettingsCard
      small
      title={word ? `Put the word in ${tool}` : `How to set up ${tool}`}
      about={
        word
          ? replaced
            ? `${name} has a new word, and the old one is refused from now on.`
            : `${name} is connected. Now ${tool} has to know where to send its alerts, and the word that says they are its own.`
          : `Where ${tool} sends its alerts for ${name}.`
      }
    >
      <div ref={card} tabIndex={-1} className="settings-set-up">
        {word ? (
          <>
            <Copied label="The word" value={word} />
            <p className="field-hint">
              This is the only time it is shown: copy it now. Whoever has it can send alerts, so give it to {tool}{' '}
              alone. If it gets lost, make a new one.
            </p>
          </>
        ) : null}
        <Copied label="The address" value={address} />
        {address.startsWith('http:') ? (
          <p className="field-hint">This address starts with http://, so what is sent there travels unencrypted.</p>
        ) : null}
        {type === 'sentry' ? (
          <SentrySteps />
        ) : (
          <>
            <p className="panel-text">
              {type === 'alertmanager'
                ? 'Put the word in a file that Alertmanager can read, and add this to its settings:'
                : 'Send each alert like this. Only the title is needed:'}
            </p>
            <pre className="settings-commands" tabIndex={0}>
              {copy}
            </pre>
          </>
        )}
        <p className="panel-text">
          {type === 'generic' ? (
            <>
              <span className="mono">unit</span> is the part the alert is about.
            </>
          ) : (
            <>
              Give each alert the {type === 'sentry' ? 'tag' : 'label'} <span className="mono">{label}</span> with the
              name of the part it is about.
              {type === 'sentry' ? ' Without it, the part with the same name as the Sentry project gets it.' : ''}
            </>
          )}
          {parts.length ? ` The parts of this project: ${parts.sort().join(', ')}.` : ' This project has no parts yet.'}
        </p>
        {word ? (
          <p className="settings-chat-state" role="status">
            {source?.status?.deliveries ? (
              <StateOf state={alertState(source)} />
            ) : (
              `Nothing has come in yet. Send a test from ${tool}: the list above says when it arrives.`
            )}
          </p>
        ) : null}
        <div className="settings-form-actions">
          <Button variant="secondary" size="s" onClick={onClose}>
            {word ? 'I have copied the word' : 'Close'}
          </Button>
        </div>
      </div>
    </SettingsCard>
  )
}

/** What to do in Sentry: before it is connected, up to its client secret, with the address to give it. */
function SentrySteps({ address }: { address?: string }) {
  return (
    <div className="settings-needs">
      <p>
        In Sentry, open Settings, Integrations, Custom Integrations, and make an internal integration. It needs this:
      </p>
      <ul>
        <li>Webhook URL: {address ? 'the address below' : 'the address above'}</li>
        <li>Alert Rule Action: on</li>
        <li>Permissions: Issue &amp; Event, Read</li>
        <li>Webhooks: issue</li>
      </ul>
      {address ? <Copied label="The address" value={address} /> : null}
      <p>
        {address
          ? 'Save it there, and Sentry shows its client secret. After you connect it here, choose the integration as the action of your alerts in Sentry.'
          : 'Then choose the integration as the action of your alerts in Sentry.'}
      </p>
    </div>
  )
}

/** A line to copy. Where the browser lets no page write the clipboard, the button selects it instead. */
function Copied({ label, value }: { label: string; value: string }) {
  const [said, setSaid] = useState('Copy')
  const line = useRef<HTMLElement>(null)
  const select = () => {
    if (line.current) getSelection()?.selectAllChildren(line.current)
    setSaid('Selected')
  }
  return (
    <div className="settings-copied">
      <span className="field-label">{label}</span>
      <div className="command-line">
        {/* Focusable, so a keyboard can scroll a line wider than the box. */}
        <code ref={line} tabIndex={0} translate="no">
          {value}
        </code>
        <Button
          variant="secondary"
          size="s"
          onClick={() => {
            if (!navigator.clipboard) return select()
            navigator.clipboard.writeText(value).then(() => setSaid('Copied'), select)
          }}
        >
          {said}
          <span className="visually-hidden"> {label.toLowerCase()}</span>
        </Button>
      </div>
    </div>
  )
}
