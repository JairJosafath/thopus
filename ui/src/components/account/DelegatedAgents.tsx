// Agents acting for you (#933, #942): the outside agents whose delegateOf is the person signed in
// (docs/guides/external-agents.md), with the forms that register one, give it work of a crew, make the
// file its machine reads, stop its work and remove it (#983). Its token is its holder's: this page never
// takes or shows one, and says where to end it. An AI of the person's own is connected here too (ConnectAI.tsx, #962).

import { useCallback, useContext, useState } from 'react'
import { signInState } from '../../k8s/session'
import { SettingsError } from '../../k8s/settings'
import { readOf, troublesOf } from '../../k8s/sources'
import { RESOURCES, type Agent, type ExternalRole, type GitProvider } from '../../k8s/types'
import { isInClusterURL, publicURL } from '../../lib/gitLinks'
import { SessionContext, useNow } from '../../lib/hooks'
import { clusterFile, FILE_NAME, folderCommands, hostAddress, hostsOf } from '../../model/agentFile'
import { handOvers, JOBS, underWay, workOf, workText } from '../../model/agentSettings'
import { titleOf } from '../../model/describe'
import { connectState } from '../../model/connect'
import { gitHostName } from '../../model/gitHost'
import { describeAccess } from '../../model/outside'
import { removeAgent } from '../../model/removal'
import { delegatesOf, OUTSIDE_AGENTS_GUIDE, spotsOf } from '../../model/settings'
import { ExternalLinkIcon } from '../icons'
import { PanelState } from '../PanelState'
import { mayIn, projectField, StateOf, WhoChanges } from '../settings/entries'
import { HowToChange, SettingsCard } from '../settings/layout'
import { Table, type SectionProps } from '../settings/Lists'
import { RemoveForm } from '../settings/RemoveForm'
import { checked, SettingForm, type SettingField, type Values } from '../settings/SettingForm'
import { useOpenForm } from '../settings/useOpenForm'
import type { SettingsAccess } from '../settings/useSettings'
import { Button } from '../ui/kit'
import { AgainForm, ConnectForm, Connection, type Connecting } from './ConnectAI'
import { StopAI } from './StopAI'
import { useHeldCode } from './useHeldCode'

type Act = 'change' | 'work' | 'file' | 'stop' | 'remove'
type Open =
  | { act: 'register' }
  | { act: 'connect' }
  | { act: Act | 'again' | 'end'; agent: Agent }
  | { act: 'connection'; at: Connecting }
type FormProps = {
  agent: Agent
  data: SectionProps['data']
  access: SettingsAccess
  onClose: (said?: string) => void
}

/** What the commands name once the file is made. */
type Made = { host: GitProvider; address: URL; account: string }

const HOST_FALLBACK = 'http://localhost:3000'

export function DelegatedAgents({
  id,
  data,
  connection,
  pageHref,
  access,
  make,
  onMake,
}: SectionProps & {
  id: string
  access: SettingsAccess
  /** The address asks for the form that connects an AI. */
  make?: boolean
  /** Takes that out of the address. */
  onMake: () => void
}) {
  const session = useContext(SessionContext)
  const now = useNow()
  const me = session?.user?.name
  const { open: chosen, done, doneRef, show, close: shut } = useOpenForm<Open>()
  const [code, hold] = useHeldCode()
  const forget = useCallback(() => hold(undefined), [hold])
  const [folder, setFolder] = useState<Made>()
  const mine = delegatesOf(data.agents, me)
  const state = signInState(session)
  const projects = mayIn(access, data.projects)
  const open: Open | undefined = chosen ?? (make && state === 'in' && projects.length ? { act: 'connect' } : undefined)
  const start = (next: Open) => {
    setFolder(undefined)
    if (make) onMake()
    show(next)
  }
  const close = (said?: string) => {
    if (make) onMake()
    shut(said)
  }
  const showConnection = (at: Connecting) => start({ act: 'connection', at })
  const connectionOf = ({ metadata: { namespace = '', name }, spec }: Agent) =>
    showConnection({ namespace, name, account: spec.external?.account ?? '' })
  const button = (agent: Agent, act: Act, label: string) => (
    <Button variant="ghost" size="s" onClick={() => start({ act, agent })}>
      {label}
      <span className="visually-hidden"> ({agent.metadata.name})</span>
    </Button>
  )
  return (
    <>
      <SettingsCard
        id={id}
        title="Agents acting for you"
        about="Agents on your own machine that take work from thopus in your name. Their tokens stay with them."
      >
        {state !== 'in' ? (
          <p className="panel-text">
            {state === 'out'
              ? 'Sign in to see which agents act for you.'
              : 'Nobody signs in here, so thopus can’t tell which agents are yours.'}
          </p>
        ) : (
          <PanelState
            small
            loaded={readOf(connection, RESOURCES.agents, RESOURCES.crews)}
            troubles={troublesOf(connection, RESOURCES.agents, RESOURCES.crews)}
            empty={!mine.length}
            loading="Loading the agents…"
            emptyText="None act for you."
          >
            <Table heads={['Agent', 'Account on the Git host', 'May do', 'Its work']}>
              {mine.map((a) => {
                const { name, namespace = '' } = a.metadata
                const href = pageHref(namespace, 'Agent', name)
                const work = workOf(a, data.crews)
                return (
                  <tr key={`${namespace}/${name}`}>
                    <th scope="row">
                      {href ? <a href={href}>{a.spec.displayName || name}</a> : a.spec.displayName || name}
                      {access.may(namespace) === 'act' ? (
                        <span className="settings-entry-actions">
                          <Button variant="secondary" size="s" onClick={() => connectionOf(a)}>
                            Connection<span className="visually-hidden"> ({name})</span>
                          </Button>
                          {JOBS.some((j) => a.spec.external?.roles.includes(j.value))
                            ? button(a, 'work', 'Give it work')
                            : null}
                          {work.length ? button(a, 'file', 'Set up its folder') : null}
                          {button(a, 'change', 'Change')}
                          {work.length ? button(a, 'stop', 'Stop its work') : null}
                          {button(a, 'remove', 'Remove')}
                        </span>
                      ) : null}
                    </th>
                    <td data-label="Account on the Git host">
                      <span className="mono">{a.spec.external?.account}</span>
                      <span className="connect-row">
                        <StateOf state={connectState(a, now)} />
                      </span>
                      <Access agent={a} data={data} />
                    </td>
                    <td data-label="May do">{spotsOf(a)}</td>
                    <td data-label="Its work">
                      {work.length ? (
                        work.map((w) => (
                          <span key={`${w.crew.metadata.name}/${w.job}/${w.label}`} className="settings-state-detail">
                            {workText(w)}, for {titleOf(w.crew)}
                          </span>
                        ))
                      ) : (
                        <span className="muted">
                          {JOBS.some((j) => a.spec.external?.roles.includes(j.value))
                            ? 'None: no crew gives it any'
                            : 'The apps you choose it for, when you enter an idea'}
                        </span>
                      )}
                    </td>
                  </tr>
                )
              })}
            </Table>
          </PanelState>
        )}
        {done ? (
          <p ref={doneRef} className="form-done" role="status" tabIndex={-1}>
            {done}
          </p>
        ) : null}
        {folder ? <Folder {...folder} /> : null}
        {projects.length ? (
          <div className="settings-form-actions">
            <Button variant="primary" size="s" onClick={() => start({ act: 'connect' })}>
              Connect your AI
            </Button>
            <Button variant="ghost" size="s" onClick={() => start({ act: 'register' })}>
              Register an agent of yours
            </Button>
          </div>
        ) : null}
        <WhoChanges
          access={access}
          projects={data.projects}
          guide={OUTSIDE_AGENTS_GUIDE}
          what="register an agent of your own"
        >
          Whoever installed thopus adds one of yours.
        </WhoChanges>
        {projects.length ? (
          <HowToChange guide={OUTSIDE_AGENTS_GUIDE}>
            <em>Connect your AI</em> is for one that plans apps. Register an agent when it is to build, write specs or
            triage: its token works until you end it on the Git host, as thopus never has it.
          </HowToChange>
        ) : null}
      </SettingsCard>
      {open?.act === 'connect' ? (
        <ConnectForm
          key="connect"
          {...{ projects, access }}
          agents={data.agents}
          hosts={data.gitProviders}
          onMade={(ai, made) => {
            hold(made && { ...made, namespace: ai.namespace, name: ai.name })
            showConnection(ai)
          }}
          onCancel={() => close()}
        />
      ) : open?.act === 'connection' ? (
        <Connection
          key={`connection/${open.at.namespace}/${open.at.name}`}
          at={open.at}
          agent={data.agents.find(
            (a) => a.metadata.namespace === open.at.namespace && a.metadata.name === open.at.name,
          )}
          hosts={data.gitProviders}
          code={code?.namespace === open.at.namespace && code.name === open.at.name ? code : undefined}
          may={access.may(open.at.namespace) === 'act'}
          onForget={forget}
          onAgain={(agent) => start({ act: 'again', agent })}
          onStop={(agent) => start({ act: 'end', agent })}
          onClose={() => close()}
        />
      ) : open?.act === 'again' ? (
        <AgainForm
          key={`again/${open.agent.metadata.uid}`}
          {...{ data, access }}
          agent={open.agent}
          onMade={(ai, made) => {
            hold(made && { ...made, namespace: ai.namespace, name: ai.name })
            showConnection(ai)
          }}
          onCancel={() => connectionOf(open.agent)}
        />
      ) : open?.act === 'end' ? (
        <StopAI
          key={`end/${open.agent.metadata.uid}`}
          {...{ data, me, access }}
          agent={open.agent}
          onDone={() => {
            forget()
            connectionOf(open.agent)
          }}
          onCancel={() => connectionOf(open.agent)}
        />
      ) : open?.act === 'register' ? (
        <SettingForm
          key="register"
          title="Register an agent of yours"
          about="It acts for you, the person signed in, and nobody else. Give it an account of its own on the Git host, not yours and not an administrator’s."
          initial={{ project: projects[0]?.metadata.namespace ?? '', roles: 'implementer' }}
          fields={() => [
            ...projectField(projects),
            { key: 'name', label: 'Its name here', placeholder: 'my-laptop', hint: 'Small letters, digits and -.' },
            ...OUTSIDE_FIELDS,
          ]}
          send={({ project = projects[0]?.metadata.namespace ?? '', name, ...values }) =>
            access.writer.connect(project, 'outside-agents', { name, ...outsideValues(values) })
          }
          sendLabel="Register"
          sendingLabel="Registering…"
          onDone={() => close('Registered. Give it work next: only then does thopus let its account in.')}
          onCancel={() => close()}
        />
      ) : open?.act === 'change' ? (
        <ChangeForm
          key={`change/${open.agent.metadata.uid}`}
          {...{ data, access }}
          agent={open.agent}
          onClose={close}
        />
      ) : open?.act === 'work' ? (
        <WorkForm key={`work/${open.agent.metadata.uid}`} {...{ data, access }} agent={open.agent} onClose={close} />
      ) : open?.act === 'file' ? (
        <FileForm
          key={`file/${open.agent.metadata.uid}`}
          {...{ data, access }}
          agent={open.agent}
          onClose={close}
          onMade={setFolder}
        />
      ) : open?.act === 'remove' ? (
        <RemoveForm
          key={`remove/${open.agent.metadata.uid}`}
          removal={removeAgent(open.agent)}
          entry={open.agent}
          {...{ data, access }}
          onClose={close}
        />
      ) : open ? (
        <StopForm key={`stop/${open.agent.metadata.uid}`} {...{ data, access }} agent={open.agent} onClose={close} />
      ) : null}
    </>
  )
}

/** Where its account stands on each part's repository it has work in. */
function Access({ agent, data }: { agent: Agent; data: SectionProps['data'] }) {
  const units = data.units.filter((u) => u.metadata.namespace === agent.metadata.namespace)
  return units.flatMap((u) =>
    (u.status?.outsideAccounts ?? [])
      .filter((a) => a.agent === agent.metadata.name)
      .map((a) => (
        <span key={`${u.metadata.name}/${a.account}`} className="settings-state-detail">
          {titleOf(u)}: {describeAccess(a)}
        </span>
      )),
  )
}

const OUTSIDE_FIELDS: SettingField[] = [
  {
    key: 'account',
    label: 'Its account on the Git host',
    placeholder: 'jane-agent',
    hint: 'The login. thopus lets it write while a crew gives it work, so leave it out of every team.',
  },
  {
    key: 'roles',
    label: 'What it may do',
    type: 'checks',
    options: [...JOBS, { value: 'planner', label: 'Plan apps' }],
  },
  {
    key: 'leaseMinutes',
    label: 'Minutes a claim holds',
    type: 'number',
    optional: true,
    placeholder: '60',
    hint: '10 to 1440. If it says nothing for this long, thopus offers the work again.',
  },
]

function outsideValues({ roles, leaseMinutes, ...rest }: Values): Record<string, unknown> {
  return {
    ...rest,
    roles: checked(roles),
    ...(leaseMinutes ? { leaseMinutes: /^\d+$/.test(leaseMinutes) ? Number(leaseMinutes) : leaseMinutes } : {}),
  }
}

function ChangeForm({ agent, access, onClose }: FormProps) {
  const { name, namespace = '', resourceVersion = '' } = agent.metadata
  const { account = '', roles = [], leaseMinutes = 60, codeSecretRef } = agent.spec.external ?? {}
  // An account that thopus made for a code changes with a new code alone.
  const fields = OUTSIDE_FIELDS.filter((f) => f.key !== 'account' || !codeSecretRef)
  return (
    <SettingForm
      title={`Change ${name}`}
      about={
        codeSecretRef
          ? undefined
          : 'With another account, thopus lets the new one in and takes the old one’s access away.'
      }
      initial={{ account, roles: roles.join(','), leaseMinutes: String(leaseMinutes) }}
      fields={() => fields.map((f) => ({ ...f, optional: false }))}
      send={(values) =>
        access.writer.change(namespace, 'outside-agents', name, { version: resourceVersion, ...outsideValues(values) })
      }
      sendLabel="Save"
      sendingLabel="Saving…"
      onDone={() => onClose(`${name} is changed.`)}
      onCancel={() => onClose()}
    />
  )
}

function WorkForm({ agent, data, access, onClose }: FormProps) {
  const { name, namespace = '' } = agent.metadata
  const crews = data.crews.filter((c) => c.metadata.namespace === namespace)
  const jobs = JOBS.filter((j) => agent.spec.external?.roles.includes(j.value))
  const has = (v: Values) => crews.find((c) => c.metadata.name === v.crew)?.spec[v.job as ExternalRole]?.name
  return (
    <SettingForm
      title={`Give ${name} work`}
      about="thopus gives its account write access to that crew’s repository, for as long as it has work there. On GitHub the account has to accept an invitation."
      initial={{ crew: crews[0]?.metadata.name ?? '', job: jobs[0]?.value ?? '' }}
      fields={(v) => {
        const now = has(v)
        return [
          {
            key: 'crew',
            label: 'Crew',
            options: crews.map((c) => ({ value: c.metadata.name, label: titleOf(c) })),
            hint: crews.length ? undefined : 'This project has no crew yet. It gets one with its first app.',
          },
          {
            key: 'job',
            label: 'Job',
            options: jobs,
            hint:
              v.job === 'implementer' || now === name
                ? undefined
                : now
                  ? `It takes this over from ${now}.`
                  : 'Nobody has this job there now.',
          },
          ...(v.job === 'implementer'
            ? [
                {
                  key: 'label',
                  label: 'Issues with the label',
                  placeholder: 'jane',
                  hint: 'It builds these, and the crew’s own agent the rest. Make the label in the repository first.',
                },
              ]
            : []),
        ]
      }}
      send={({ crew, job, label }) => {
        const now = has({ crew, job })
        return access.writer.giveWork(namespace, name, {
          crew,
          job: job as ExternalRole,
          ...(job === 'implementer' ? { label } : now ? { replaces: now } : {}),
        })
      }}
      sendLabel="Give it the work"
      sendingLabel="Giving it…"
      onDone={() => onClose(`${name} has work. Set up its folder next, so that it hears of it.`)}
      onCancel={() => onClose()}
    />
  )
}

function FileForm({ agent, data, onClose, onMade }: FormProps & { onMade: (made: Made) => void }) {
  const links = useContext(SessionContext)?.gitLinks
  const hosts = hostsOf(agent, data)
  const hostIn = (v: Values) => hosts.find((h) => h.metadata.name === v.host) ?? hosts[0]
  const usual = (h: GitProvider | undefined) => {
    const url = publicURL(h?.spec.url || 'https://github.com', links)
    return isInClusterURL(url) ? HOST_FALLBACK : url
  }
  return (
    <SettingForm
      title={`Set up the folder of ${agent.metadata.name}`}
      about="The agent reads one file instead of thopus itself: its crews, their parts and the Git host’s address. It holds no token and opens nothing by itself. It is a copy of now, so download it again when its work or the address changes."
      initial={{ host: hosts[0]?.metadata.name ?? '', url: usual(hosts[0]) }}
      fields={(v) => [
        ...(hosts.length > 1
          ? [
              {
                key: 'host',
                label: 'Git host',
                options: hosts.map((h) => ({
                  value: h.metadata.name,
                  label: `${gitHostName(h)}, ${h.metadata.name}`,
                })),
                hint: 'Each has a file and a folder of its own.',
              },
            ]
          : []),
        {
          key: 'url',
          label: 'The Git host’s address from the agent’s machine',
          hint:
            /^\s*http:/i.test(v.url ?? '') && !/^\s*http:\/\/(localhost|127\.)/i.test(v.url ?? '')
              ? 'This address starts with http://, so the agent’s token travels there unencrypted.'
              : 'The one that opens it in a browser there.',
        },
      ]}
      send={(values) => {
        const host = hostIn(values)
        const address = hostAddress(values.url)
        if (!host) return Promise.reject(new SettingsError(422, 'Its work has no Git host yet', 'form'))
        if (!address)
          return Promise.reject(
            new SettingsError(422, 'The address must be a whole one, such as https://git.example.com', 'form'),
          )
        save(clusterFile(agent, data, host, address))
        onMade({ host, address, account: agent.spec.external?.account ?? '' })
        return Promise.resolve()
      }}
      sendLabel="Download its file"
      sendingLabel="Downloading…"
      onDone={() => onClose(`${FILE_NAME} is downloaded.`)}
      onCancel={() => onClose()}
    />
  )
}

/** Hands the text to the browser as a file: it goes to no server. */
function save(text: string) {
  const href = URL.createObjectURL(new Blob([text], { type: 'application/yaml' }))
  const link = Object.assign(document.createElement('a'), { href, download: FILE_NAME })
  document.body.append(link)
  link.click()
  link.remove()
  // Not in the same moment: a browser may read it after the click.
  setTimeout(() => URL.revokeObjectURL(href), 10_000)
}

function Folder({ host, address, account }: Made) {
  return (
    <div className="settings-entry">
      <h3 className="panel-title small-title">On the agent’s machine</h3>
      {host.status?.operatorLogin ? (
        <>
          <p className="panel-text">
            Install <span className="mono">thopus</span> there, then run this. It asks for the token of the agent’s own
            account, which only that machine keeps. Every clone from this address there uses that account from then on;
            the guide says how to undo it.
          </p>
          <pre className="settings-commands" tabIndex={0} aria-label="Commands for the agent’s machine">
            {folderCommands(host, address, account)}
          </pre>
        </>
      ) : (
        <p className="panel-text">
          The Git host has not answered thopus yet, so its login there isn’t known. Come back once Settings, Git hosts
          shows it working.
        </p>
      )}
      <p className="settings-how">
        <a href={OUTSIDE_AGENTS_GUIDE} target="_blank" rel="noreferrer">
          Install it, and let Claude Code do the rest <ExternalLinkIcon size={12} />
        </a>
      </p>
    </div>
  )
}

const HAND_OVER: Record<ExternalRole, string> = {
  implementer: 'Who builds changes instead',
  specWriter: 'Who writes specs instead',
  triager: 'Who triages instead',
}

function StopForm({ agent, data, access, onClose }: FormProps) {
  const { name, namespace = '' } = agent.metadata
  const work = workOf(agent, data.crews)
  const busy = underWay(agent, data.tasks)
  const inside = data.agents.filter((a) => a.metadata.namespace === namespace && a.spec.harness !== 'external')
  const crews = [...new Set(work.map((w) => titleOf(w.crew)))]
  return (
    <SettingForm
      title={`Stop the work of ${name}`}
      about={
        <>
          This takes it off {crews.join(' and ')}. It is offered nothing new from that moment, and thopus takes its
          account’s write access away right after, or as soon as the Git host answers. thopus can’t stop a program on
          your machine, and the agent’s token stays good for whatever else its account can open: end the token on the
          Git host.
          {busy.length ? (
            <strong className="settings-state-detail">
              It has {busy.length === 1 ? 'work' : `${busy.length} pieces of work`} under way:{' '}
              {busy.map((t) => t.metadata.name).join(', ')}. What it handed in goes on. The rest waits a few minutes, in
              case you give the work back; then the agent your crew names now goes on from what was pushed. To let this
              agent finish, stop it afterwards.
            </strong>
          ) : null}
        </>
      }
      initial={{}}
      fields={() =>
        handOvers(work).map(({ job, needed }) => ({
          key: job,
          label: HAND_OVER[job],
          optional: !needed,
          options: [
            { value: '', label: needed ? 'Choose an agent' : 'Nobody: people do it' },
            ...inside.map((a) => ({ value: a.metadata.name, label: a.spec.displayName || a.metadata.name })),
          ],
        }))
      }
      send={(instead) => access.writer.stopWork(namespace, name, instead)}
      sendLabel="Stop its work"
      sendingLabel="Stopping…"
      onDone={() =>
        onClose(
          `${name} is off every crew of the project, and is offered nothing new. End its token on the Git host if you are done with it.`,
        )
      }
      onCancel={() => onClose()}
    />
  )
}
