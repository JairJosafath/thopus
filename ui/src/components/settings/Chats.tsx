// Chat in Settings (#940): each project's Slack or Matrix, whether it works, its people, and
// the forms that connect one, replace its token, add the person themselves or disconnect it, and then
// connect another (#983).

import { useContext, useState } from 'react'
import { readOf, troublesOf } from '../../k8s/sources'
import { RESOURCES, type Chat } from '../../k8s/types'
import { SessionContext } from '../../lib/hooks'
import { removeChat } from '../../model/removal'
import { SECTION_GUIDES } from '../../model/settings'
import { chatState } from '../../model/settingsState'
import { chatToken } from '../../model/settingsTokens'
import { ChatPanel } from '../ChatPanel'
import { PanelState } from '../PanelState'
import { Button } from '../ui/kit'
import { mayIn, NEW_TOKEN, projectField, StateOf, TokenNeeds, WhoChanges } from './entries'
import { SettingsCard } from './layout'
import { projectTitle, type SectionProps } from './Lists'
import { RemoveForm } from './RemoveForm'
import { SettingForm, type SettingField } from './SettingForm'
import { useOpenForm } from './useOpenForm'
import type { SettingsAccess } from './useSettings'

const HOSTS = [
  { value: 'slack', label: 'Slack' },
  { value: 'matrix', label: 'Matrix' },
]

type Open =
  { act: 'connect'; project?: string } | { act: 'token' | 'digest' | 'me'; chat: Chat } | { act: 'remove'; chat: Chat }

const isSlack = (chat: Chat) => chat.spec.host === 'slack'

/** A chat's people, whichever the app: their ID there, and who thopus takes them for. */
function peopleOf(chat: Chat): { id: string; user: string }[] {
  return isSlack(chat)
    ? (chat.spec.slack?.people ?? []).map((p) => ({ id: p.slackID, user: p.user }))
    : (chat.spec.people ?? []).map((p) => ({ id: p.matrixID, user: p.user }))
}

export function ChatSection({ data, connection, access }: SectionProps & { access: SettingsAccess }) {
  const { open, done, doneRef, show, close } = useOpenForm<Open>()
  const me = useContext(SessionContext)?.user?.name
  // The project whose chat was just disconnected: the next one is most likely for it.
  const [left, setLeft] = useState<string>()
  const troubles = troublesOf(connection, RESOURCES.chats).filter((t) => t.code !== 404)
  // A project has one chat.
  const without = mayIn(access, data.projects).filter(
    (p) => !data.chats.some((c) => c.metadata.namespace === p.metadata.namespace),
  )
  const another = without.some((p) => p.metadata.namespace === left) ? left : undefined
  const project = (open?.act === 'connect' && open.project) || (without[0]?.metadata.namespace ?? '')
  return (
    <>
      <SettingsCard title="Chat" about="Slack or Matrix, where people get questions and approvals and answer them.">
        <PanelState
          small
          loaded={readOf(connection, RESOURCES.chats)}
          troubles={troubles}
          empty={!data.chats.length}
          loading="Loading the chats…"
          emptyText="No project is connected to a chat."
        >
          {data.chats.map((c) => {
            const mine = access.may(c.metadata.namespace) === 'act'
            const title = projectTitle(data, c)
            const people = peopleOf(c)
            const listed = people.some((p) => p.user === me)
            return (
              <div key={`${c.metadata.namespace}/${c.metadata.name}`} className="settings-entry">
                <h3 className="panel-title small-title">{title}</h3>
                <p className="settings-chat-state">
                  <StateOf state={chatState(c)} />
                </p>
                <ChatPanel chat={c} inSettings />
                <p className="chat-list-title">People</p>
                <ul className="chat-people" aria-label={`People of ${title}`}>
                  {people.map((p) => (
                    <li key={p.id}>
                      <span>{p.id}</span> <span className="muted small">{p.user === me ? 'you' : p.user}</span>
                    </li>
                  ))}
                  {people.length ? null : <li className="muted small">Nobody yet, so nobody may talk to thopus.</li>}
                </ul>
                <p className="field-hint">Each person adds themselves: what they write there is done as them.</p>
                {mine ? (
                  <div className="settings-form-actions">
                    <Button variant="secondary" size="s" onClick={() => show({ act: 'me', chat: c })}>
                      {listed ? 'Change my entry' : 'Add me'}
                      <span className="visually-hidden"> in {title}</span>
                    </Button>
                    <Button variant="ghost" size="s" onClick={() => show({ act: 'digest', chat: c })}>
                      How often news comes<span className="visually-hidden"> in {title}</span>
                    </Button>
                    <Button variant="ghost" size="s" onClick={() => show({ act: 'token', chat: c })}>
                      Replace the token<span className="visually-hidden"> of {title}</span>
                    </Button>
                    <Button variant="ghost" size="s" onClick={() => show({ act: 'remove', chat: c })}>
                      Disconnect<span className="visually-hidden"> the chat of {title}</span>
                    </Button>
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
        {without.length ? (
          <div className="settings-form-actions">
            <Button variant="secondary" size="s" onClick={() => show({ act: 'connect', project: another })}>
              {another ? 'Connect another chat' : 'Connect a chat'}
            </Button>
          </div>
        ) : null}
        <WhoChanges
          access={access}
          projects={data.projects}
          guide={SECTION_GUIDES.chat}
          what="connect or disconnect a chat, or add yourself to one"
        >
          Whoever installed thopus connects or disconnects a chat and says who is who in it.
        </WhoChanges>
      </SettingsCard>
      {open?.act === 'connect' ? (
        <SettingForm
          key="connect"
          title="Connect a chat"
          about="A project has one chat. Which app and server it is on, and how its rooms are named, can’t change later."
          initial={{ project, host: 'slack' }}
          fields={(v) => [
            ...projectField(without),
            { key: 'host', label: 'Which one', options: HOSTS },
            ...(v.host === 'matrix' ? [homeserverField(v.homeserver)] : []),
            {
              key: 'aliasPrefix',
              label: v.host === 'slack' ? 'Start of the channels’ names' : 'Start of the rooms’ names',
              optional: true,
              placeholder: `thopus-${v.project}`,
              hint: 'thopus makes six, such as shop-reviews and shop-alerts for shop. Choose names nobody has there yet.',
            },
            ...tokenFields(v.host),
            { ...idField(v.host === 'slack'), optional: true },
          ]}
          send={({ project: chosen = project, host, homeserver, aliasPrefix, me: id, ...credential }) =>
            access.writer.connect(chosen, 'chats', {
              host,
              ...(homeserver ? { homeserver } : {}),
              ...(aliasPrefix ? { aliasPrefix } : {}),
              ...(id ? { me: id } : {}),
              credential,
            })
          }
          sendLabel="Connect"
          sendingLabel="Connecting…"
          onDone={() => close('Connected. thopus makes the rooms now, and invites the people listed.')}
          onCancel={() => close()}
        />
      ) : open?.act === 'remove' ? (
        <RemoveForm
          key={`remove/${open.chat.metadata.uid}`}
          removal={removeChat(open.chat, projectTitle(data, open.chat))}
          entry={open.chat}
          data={data}
          access={access}
          onClose={(said) => {
            if (said) setLeft(open.chat.metadata.namespace)
            close(said)
          }}
        />
      ) : open ? (
        <ChatForm key={`${open.act}/${open.chat.metadata.uid}`} open={open} access={access} me={me} onClose={close} />
      ) : null}
    </>
  )
}

const homeserverField = (typed: string | undefined): SettingField => ({
  key: 'homeserver',
  label: 'Homeserver',
  optional: true,
  placeholder: 'https://matrix.example.com',
  hint: /^\s*http:/i.test(typed ?? '')
    ? 'This address starts with http://, so the token travels there unencrypted.'
    : 'Its address. Empty means the one thopus was installed with.',
})

function tokenFields(host: string): SettingField[] {
  const above = <TokenNeeds help={chatToken(host)} />
  if (host === 'slack')
    return [
      { key: 'botToken', label: 'Bot token', type: 'secret', above },
      { key: 'appToken', label: 'App token', type: 'secret' },
    ]
  return [{ key: 'accessToken', label: 'The bot’s access token', type: 'secret', above }]
}

const idField = (slack: boolean): SettingField =>
  slack
    ? {
        key: 'me',
        label: 'Your member ID',
        placeholder: 'U012AB3CD',
        hint: 'In Slack: your profile, ⋮, Copy member ID. With it you may talk to thopus there, as yourself.',
      }
    : {
        key: 'me',
        label: 'Your Matrix ID',
        placeholder: '@ada:example.com',
        hint: 'Your whole ID. With it you may talk to thopus there, as yourself.',
      }

function ChatForm({
  open: { act, chat },
  access,
  me,
  onClose,
}: {
  open: { act: 'token' | 'digest' | 'me'; chat: Chat }
  access: SettingsAccess
  me: string | undefined
  onClose: (said?: string) => void
}) {
  const { name, namespace = '' } = chat.metadata
  const slack = isSlack(chat)
  const host = slack ? 'slack' : 'matrix'
  const { homeserver } = chat.spec
  const mine = peopleOf(chat).find((p) => p.user === me)
  const cancel = () => onClose()
  if (act === 'me')
    return (
      <SettingForm
        title={mine ? 'Change your entry' : 'Add yourself'}
        about={`What you write in the rooms is done as ${me}, with your groups as they are today. Add yourself again when your groups change.${mine ? ' Empty the field to leave.' : ''}`}
        initial={{ me: mine?.id ?? '' }}
        fields={() => [{ ...idField(slack), optional: Boolean(mine) }]}
        send={({ me: id }) => access.writer.setMe(namespace, name, id)}
        sendLabel={mine ? 'Save' : 'Add me'}
        sendingLabel="Saving…"
        onDone={() => onClose('Saved. thopus invites who is new within a few minutes.')}
        onCancel={cancel}
      />
    )
  if (act === 'digest')
    return (
      <SettingForm
        title="How often news comes"
        about="Merges, releases and deploys wait this long, and come as one message. Questions and approvals come at once."
        initial={{ minutes: String(chat.spec.digestMinutes ?? 10) }}
        fields={() => [
          { key: 'minutes', label: 'Minutes', type: 'number', hint: '0 to 1440. With 0 each comes by itself.' },
        ]}
        send={({ minutes }) => access.writer.change(namespace, 'chats', name, { digestMinutes: Number(minutes) })}
        sendLabel="Save"
        sendingLabel="Saving…"
        onDone={() => onClose('Saved.')}
        onCancel={cancel}
      />
    )
  return (
    <SettingForm
      title="Replace the token"
      about={
        <>
          {NEW_TOKEN}{' '}
          {slack ? (
            'Both of Slack’s tokens go together.'
          ) : (
            <>
              It is sent to{' '}
              {homeserver ? <span className="mono">{homeserver}</span> : 'the homeserver thopus was installed with'} and
              nowhere else.
            </>
          )}{' '}
          A chat can’t move to another server, as the people in it trust who runs this one: disconnect it, and connect
          another.
        </>
      }
      fields={() => tokenFields(host)}
      send={(credential) =>
        access.writer.replaceToken(
          namespace,
          'chats',
          name,
          { host, ...(homeserver ? { homeserver } : {}) },
          credential,
        )
      }
      sendLabel="Replace the token"
      sendingLabel="Replacing…"
      onDone={() => onClose('The token is replaced.')}
      onCancel={cancel}
    />
  )
}
