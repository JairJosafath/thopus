// Model servers (#994; docs/design.md, Model servers): the servers of one's own that agents can use, each
// with its address, its key and its price, for who may set the model keys. A key is write-only, and is
// only ever sent to the address it was typed for, so a new address asks for it again.

import { useContext, useRef, type ReactNode } from 'react'
import type { KeyTrouble, ModelServer, ModelServerStore } from '../../k8s/modelServers'
import { canSetKeys } from '../../k8s/session'
import type { Agent } from '../../k8s/types'
import { SessionContext } from '../../lib/hooks'
import { absoluteTime } from '../../model/format'
import {
  CLEAR_TEXT,
  inTheClear,
  isTaken,
  KEY_CHOICES,
  needsKey,
  PRICE_CHOICES,
  priceText,
  REACH_TEXT,
  reachOf,
  removeServer,
  settingsOf,
  usersOf,
  valuesOf,
} from '../../model/modelServers'
import { SECTION_GUIDES } from '../../model/settings'
import { SignInButton } from '../Account'
import { settingsHref } from '../objects/links'
import { Badge, Button } from '../ui/kit'
import { FactsList } from './FactsList'
import { HowToChange, SettingsCard } from './layout'
import { projectTitle, Table, type SectionProps } from './Lists'
import { SettingForm, type SettingField, type Values } from './SettingForm'
import type { ModelServersState } from './useModelServers'
import { useOpenForm } from './useOpenForm'

type Open =
  | { act: 'add' }
  | { act: 'change'; server: ModelServer }
  /** `users` are the agents that used it when the form opened: a yes counts for those, not for one that chose it since. */
  | { act: 'remove'; server: ModelServer; users: Agent[] }
  | { act: 'forget'; name: string }

const TROUBLE: Record<KeyTrouble, string> = {
  key: 'The key was not stored, so agents get no answer from this server yet: press Change and type it again.',
  old: 'An old key is still stored: delete it below.',
}

export function ModelServersSection({
  data,
  pageHref,
  servers,
}: Pick<SectionProps, 'data' | 'pageHref'> & { servers: ModelServersState }) {
  const session = useContext(SessionContext)
  const can = canSetKeys(session)
  const { open, done, doneRef, show, close } = useOpenForm<Open>()
  const { list, trouble, store, reload } = servers
  const title = 'Model servers'
  const about = 'Servers of your own that agents can get their models from, beside the services that came with thopus.'

  if (can === 'off')
    return (
      <SettingsCard title={title} about={about}>
        <p className="panel-text">This page can’t add or show any here.</p>
        <HowToChange guide={SECTION_GUIDES.servers}>Whoever installed thopus adds them.</HowToChange>
      </SettingsCard>
    )
  if (can === 'signIn')
    return (
      <SettingsCard title={title} about={about}>
        <div className="settings-form-actions">
          <SignInButton variant="secondary" size="s" />
          <span className="muted">to see, add or change one.</span>
        </div>
      </SettingsCard>
    )
  /** What a write says once it is done, and the list as it is then. */
  const saved = (said: string) => {
    close(said)
    reload()
  }
  const agentsOf = (name: string) => (list && isTaken(name, list) ? [] : usersOf(name, data.agents))
  return (
    <>
      <SettingsCard title={title} about={about}>
        {trouble ? (
          <p className="form-error" role="alert">
            Could not read the model servers: {trouble}
          </p>
        ) : !list ? (
          <p className="muted" role="status">
            Loading the model servers…
          </p>
        ) : null}
        {list && !list.servers.length ? <p className="panel-text">None yet.</p> : null}
        {list?.servers.length ? (
          <Table heads={['Server', 'Key', 'Price of a million tokens', 'Used by']}>
            {list.servers.map((s) => {
              const users = agentsOf(s.name)
              const reach = reachOf(s.url ?? '', list.install?.private)
              const price = priceText(s.price)
              return (
                <tr key={s.name}>
                  <th scope="row">
                    {s.name}
                    {s.url ? <span className="op-agents-project mono settings-detail">{s.url}</span> : null}
                    {s.broken ? (
                      <span className="settings-state-detail">
                        thopus can’t read this one, so it goes on with what it last read, until it restarts. Change it
                        to write it anew.
                      </span>
                    ) : null}
                    {isTaken(s.name, list) ? (
                      <span className="settings-state-detail">
                        Not used: whoever installed thopus has a server with this name, and agents get that one.
                      </span>
                    ) : reach === 'fine' ? null : (
                      <span className="settings-state-detail">{REACH_TEXT[reach]}</span>
                    )}
                    <span className="settings-entry-actions">
                      <Button variant="secondary" size="s" onClick={() => show({ act: 'change', server: s })}>
                        Change<span className="visually-hidden"> {s.name}</span>
                      </Button>
                      <Button variant="ghost" size="s" onClick={() => show({ act: 'remove', server: s, users })}>
                        Remove<span className="visually-hidden"> {s.name}</span>
                      </Button>
                    </span>
                  </th>
                  <td data-label="Key">
                    <KeyState server={s} takesKeys={list.takesKeys} me={session?.user?.name} />
                  </td>
                  <td data-label="Price of a million tokens">
                    {s.broken ? (
                      <span className="muted">–</span>
                    ) : (
                      <>
                        {price.text}
                        {price.detail ? <span className="settings-state-detail">{price.detail}</span> : null}
                      </>
                    )}
                  </td>
                  <td data-label="Used by">
                    {users.length ? (
                      users.map((a) => {
                        const href = pageHref(a.metadata.namespace ?? '', 'Agent', a.metadata.name)
                        const name = a.spec.displayName || a.metadata.name
                        return (
                          <div key={`${a.metadata.namespace}/${a.metadata.name}`}>
                            {href ? <a href={href}>{name}</a> : name}
                            <span className="op-agents-project">{projectTitle(data, a)}</span>
                          </div>
                        )
                      })
                    ) : (
                      <span className="muted">No agent</span>
                    )}
                  </td>
                </tr>
              )
            })}
          </Table>
        ) : null}
        {list?.old.map((name) => (
          <div key={name} className="settings-form-actions">
            <span>A key of {name} is still stored, and nothing uses it.</span>
            <Button variant="secondary" size="s" onClick={() => show({ act: 'forget', name })}>
              Delete the old key<span className="visually-hidden"> of {name}</span>
            </Button>
          </div>
        ))}
        {done ? (
          <p ref={doneRef} className="form-done" role="status" tabIndex={-1}>
            {done}
          </p>
        ) : null}
        {list ? (
          <>
            <div className="settings-form-actions">
              <Button variant="secondary" size="s" onClick={() => show({ act: 'add' })}>
                Add a model server
              </Button>
            </div>
            <p className="settings-how">
              An agent uses one once it is chosen under <a href={settingsHref('agents')}>Agents</a>, Model service.
              {list.install?.names.length
                ? ` Set up by whoever installed thopus, who changes them too: ${list.install.names.join(', ')}.`
                : ' Whoever installed thopus may have set up others, which this page can’t show.'}
            </p>
          </>
        ) : null}
      </SettingsCard>
      {!list || !open ? null : open.act === 'forget' ? (
        <SettingForm
          key={`forget/${open.name}`}
          title={`Delete the old key of ${open.name}`}
          about="No server uses it. The key itself works until you end it where it was made."
          fields={() => []}
          send={() => store.forget(open.name)}
          sendLabel="Delete it"
          sendingLabel="Deleting…"
          sendVariant="danger"
          onDone={() => saved(`The old key of ${open.name} is deleted.`)}
          onCancel={() => close()}
        />
      ) : open.act === 'remove' ? (
        <RemoveServer
          key={`remove/${open.server.name}`}
          server={open.server}
          users={open.users}
          store={store}
          onDone={saved}
          onCancel={() => close()}
        />
      ) : (
        <ServerForm
          key={open.act === 'change' ? `change/${open.server.name}` : 'add'}
          seen={open.act === 'change' ? open.server : undefined}
          used={open.act === 'change' && agentsOf(open.server.name).length > 0}
          state={servers}
          onDone={saved}
          onCancel={() => close()}
        />
      )}
    </>
  )
}

function KeyState({ server, takesKeys, me }: { server: ModelServer; takesKeys: boolean; me?: string }) {
  const { auth, key, broken } = server
  if (broken) return <span className="muted">–</span>
  if (auth === 'none') return <span className="muted">Needs none</span>
  if (!takesKeys) return <span className="muted">This page can’t tell</span>
  if (!key)
    return (
      <>
        <Badge tone="error">No key yet</Badge>
        <span className="settings-state-detail">Agents get no answer. Press Change and type it.</span>
      </>
    )
  return (
    <>
      <Badge tone="ok">{key.setAt ? `Set ${absoluteTime(key.setAt)}` : 'Set'}</Badge>
      {key.setBy ? <span className="settings-state-detail">by {key.setBy === me ? 'you' : key.setBy}</span> : null}
      {inTheClear(server.url, auth) ? <span className="settings-state-detail">Sent in the clear</span> : null}
    </>
  )
}

function RemoveServer({
  server,
  users,
  store,
  onDone,
  onCancel,
}: {
  server: ModelServer
  /** The agents that used it when the form opened. */
  users: Agent[]
  store: ModelServerStore
  onDone: (said: string) => void
  onCancel: () => void
}) {
  const { title, facts, sendLabel, sendingLabel, done } = removeServer(
    server,
    users.map((a) => a.spec.displayName || a.metadata.name),
  )
  const said = useRef(done)
  return (
    <SettingForm
      title={title}
      about={users.length ? 'Agents use it. This can’t be undone.' : 'This can’t be undone.'}
      fields={() => []}
      send={async () => {
        const trouble = await store.remove(
          server,
          users.map((a) => `${a.metadata.namespace}/${a.metadata.name}`),
        )
        if (trouble) said.current = `${done} ${TROUBLE.old}`
      }}
      sendLabel={sendLabel}
      sendingLabel={sendingLabel}
      sendVariant="danger"
      onDone={() => onDone(said.current)}
      onCancel={onCancel}
    >
      <FactsList facts={facts} />
    </SettingForm>
  )
}

function ServerForm({
  seen,
  used,
  state,
  onDone,
  onCancel,
}: {
  /** The server it changes, as the page showed it; none for a new one. */
  seen?: ModelServer
  /** Whether an agent uses it. */
  used: boolean
  state: ModelServersState
  onDone: (said: string) => void
  onCancel: () => void
}) {
  const { store, list } = state
  const fields = (v: Values): SettingField[] => {
    const url = v.url ?? ''
    const reach = reachOf(url, list?.install?.private)
    const again = needsKey(seen, url)
    const moved = Boolean(seen?.url) && seen?.auth !== 'none' && again
    return [
      ...(seen
        ? []
        : [
            {
              key: 'name',
              label: 'Its name here',
              placeholder: 'local',
              hint: 'Agents choose it by this name. Small letters, digits and -. It can’t change later.',
            },
          ]),
      {
        key: 'url',
        label: 'Address',
        placeholder: 'https://llm.example.com/v1',
        hint: 'Codex and OpenCode want /v1 at the end; Claude Code and Gemini CLI want the address without it.',
      },
      {
        key: 'auth',
        label: 'Does it ask for a key?',
        options: list?.takesKeys ? KEY_CHOICES : KEY_CHOICES.filter((c) => c.value === 'none' || c.value === v.auth),
        hint: list?.takesKeys ? undefined : 'This page can’t store a key here: whoever installed thopus can.',
        above: reach === 'fine' ? undefined : <Note>{REACH_TEXT[reach]}</Note>,
      },
      ...(v.auth === 'header'
        ? [{ key: 'header', label: 'The header’s name', placeholder: 'x-my-key', hint: 'As the server’s guide says.' }]
        : []),
      ...(v.auth === 'none'
        ? []
        : [
            {
              key: 'key',
              label: 'Key',
              type: 'secret' as const,
              optional: !again,
              hint: again
                ? 'Nobody can read it back, you included.'
                : seen?.key
                  ? 'Empty keeps the one that is stored.'
                  : 'None is stored yet.',
              above:
                inTheClear(url, v.auth) || moved ? (
                  <Note>
                    {moved ? (
                      <p>
                        A new address needs its key again: the stored one is only ever sent to the address it was given
                        for, and is deleted when you save.
                      </p>
                    ) : null}
                    {inTheClear(url, v.auth) ? <p>{CLEAR_TEXT}</p> : null}
                  </Note>
                ) : undefined,
            },
          ]),
      {
        key: 'cost',
        label: 'What it costs',
        options: PRICE_CHOICES,
        hint:
          v.cost === 'unknown'
            ? 'Where a budget is set, work on this server then waits for a price, as thopus can’t count it. Only Claude Code reports its own cost and goes on.'
            : v.cost === 'free'
              ? 'Budgets count its work as $0.'
              : 'Budgets count its work with this.',
      },
      ...(v.cost === 'known' ? PRICE_FIELDS : []),
    ]
  }
  const said = useRef('')
  return (
    <SettingForm
      title={seen ? `Change ${seen.name}` : 'Add a model server'}
      about={
        seen
          ? `The change reaches the agents within about a minute.${used ? ' Agents use this server now.' : ''}`
          : 'It works about a minute after you add it.'
      }
      initial={seen ? valuesOf(seen) : { auth: 'none' }}
      fields={fields}
      send={async ({ name = '', key, ...values }) => {
        const server = settingsOf(values)
        const trouble = await (seen ? store.change(seen, server, key) : store.add(name, server, key))
        said.current = seen
          ? `${seen.name} is changed.`
          : `${name} is added. Choose it for an agent under Agents, Model service.`
        if (trouble) said.current = `${seen?.name ?? name} is saved. ${TROUBLE[trouble]}`
      }}
      sendLabel={seen ? 'Save' : 'Add'}
      sendingLabel={seen ? 'Saving…' : 'Adding…'}
      secretCalled="key"
      onDone={() => onDone(said.current)}
      onCancel={onCancel}
    >
      {seen ? null : (
        <p className="panel-text">
          This is also how a project pays with a key of its own: add the vendor’s address with that key, and choose it
          for the project’s agents. That keeps the bill apart, not the permission: agents of every project can be given
          any server here.
        </p>
      )}
    </SettingForm>
  )
}

const PRICE_FIELDS: SettingField[] = [
  { key: 'input', label: 'Dollars a million tokens in', type: 'decimal', placeholder: '1.25' },
  { key: 'output', label: 'Dollars a million tokens out', type: 'decimal', placeholder: '10' },
  {
    key: 'cacheRead',
    label: 'Dollars a million cached tokens read',
    type: 'decimal',
    optional: true,
    hint: 'Empty counts them as tokens in.',
  },
  {
    key: 'cacheWrite',
    label: 'Dollars a million cached tokens written',
    type: 'decimal',
    optional: true,
    hint: 'Empty counts them as tokens in.',
  },
]

function Note({ children }: { children: ReactNode }) {
  return (
    <div className="settings-needs" role="note">
      {children}
    </div>
  )
}
