// Connecting an AI of one's own (#962; docs/plans/done/plan-with-your-own-ai.md, step 10): the form that makes it, the steps
// on the person's machine with the one-time code, how the connection stands, and connecting it again.
//
// The code is in the memory of the page that made it and in one request. It is in no address, no field and nothing the
// browser stores, and the page forgets it when it is left and when the code is of no use any more.

import { useContext, useEffect, useId, useRef, useState, type ReactNode } from 'react'
import type { Agent, GitProvider, Project } from '../../k8s/types'
import { publicURL, isInClusterURL } from '../../lib/gitLinks'
import { SessionContext, useNow } from '../../lib/hooks'
import { hostAddress } from '../../model/agentFile'
import {
  AI_TOOLS,
  clock,
  codeStands,
  connectFailure,
  connectHost,
  connectLine,
  connectState,
  disconnectLine,
  LOCAL_GIT,
  newCode,
  newName,
  OPEN_GIT,
  replaced,
  START_WORDS,
  type AITool,
  type MadeCode,
} from '../../model/connect'
import { gitHostName } from '../../model/gitHost'
import { OUTSIDE_AGENTS_GUIDE } from '../../model/settings'
import { REPO_URL } from '../../model/versions'
import { SettingsError } from '../../k8s/settings'
import { ExternalLinkIcon } from '../icons'
import { CommandLine } from '../ObjectHeader'
import { projectField, StateOf } from '../settings/entries'
import { SettingsCard } from '../settings/layout'
import { SettingForm, type Values } from '../settings/SettingForm'
import type { SettingsAccess } from '../settings/useSettings'
import { Button } from '../ui/kit'
import type { HeldCode } from './useHeldCode'

/** The AI whose connection is on the page: it may not be in the lists yet. */
export interface Connecting {
  namespace: string
  name: string
  account: string
}

const projectOf = (values: Values, projects: Project[]) => values.project ?? projects[0]?.metadata.namespace ?? ''

/** Makes the AI's place in thopus, and on the built-in Git host its account. */
export function ConnectForm({
  projects,
  agents,
  hosts,
  access,
  onMade,
  onCancel,
}: {
  projects: Project[]
  agents: Agent[]
  hosts: GitProvider[]
  access: SettingsAccess
  onMade: (ai: Connecting, code?: MadeCode) => void
  onCancel: () => void
}) {
  // One for each project, so choosing another one shows its own.
  const nameKey = (project: string) => `name-${project}`
  const [initial] = useState<Values>(() => ({
    project: projects[0]?.metadata.namespace ?? '',
    ...Object.fromEntries(
      projects.map(({ metadata: { namespace = '' } }) => [nameKey(namespace), newName(namespace, agents)]),
    ),
  }))
  return (
    <SettingForm
      title="Connect your AI"
      about="The one you already use, such as Claude Code on your subscription. It plans apps in your name, on your machine. thopus holds no key of it, can’t see what it costs, and builds nothing from its plan before you approve it."
      initial={initial}
      fields={(v) => {
        const project = projectOf(v, projects)
        const at = connectHost(hosts, project)
        return [
          ...projectField(projects),
          {
            key: nameKey(project),
            label: 'Its name here',
            hint: at?.makes
              ? 'Also its login on the Git host, where thopus makes the account. Small letters, digits and -.'
              : 'Small letters, digits and -.',
          },
          ...(at && !at.makes
            ? [
                {
                  key: 'account',
                  label: `Its account on ${gitHostName(at.host)}`,
                  placeholder: 'jane-ai',
                  hint: 'The login of an account made for it, which administers nothing. Not your own: what your account says there counts as you.',
                },
              ]
            : []),
        ]
      }}
      send={async (values) => {
        const project = projectOf(values, projects)
        const at = connectHost(hosts, project)
        if (!at)
          throw new SettingsError(422, 'This project has no Git host yet. Add one in Settings, Git hosts', 'form')
        const name = values[nameKey(project)]
        const account = values.account ?? name
        const code = at.makes ? newCode() : undefined
        const secret = await access.writer.connectAI(project, { name, account, roles: ['planner'], code })
        onMade({ namespace: project, name, account }, code ? { value: code, secret } : undefined)
      }}
      failed={connectFailure}
      sendLabel="Connect"
      sendingLabel="Connecting…"
      onDone={() => undefined}
      onCancel={onCancel}
    />
  )
}

/** A new code, or an account of the person's own let in again. `agent` is the one on the page when it opened. */
export function AgainForm({
  agent,
  data,
  access,
  onMade,
  onCancel,
}: {
  agent: Agent
  data: { agents: Agent[]; gitProviders: GitProvider[] }
  access: SettingsAccess
  onMade: (ai: Connecting, code?: MadeCode) => void
  onCancel: () => void
}) {
  const now = useNow()
  const { name, namespace = '' } = agent.metadata
  const { account: old = '', codeSecretRef } = agent.spec.external ?? {}
  const makes = connectHost(data.gitProviders, namespace)?.makes
  const coded = Boolean(codeSecretRef && makes)
  const state = connectState(agent, now)
  // An account that thopus made is on a host it left: the new one is the person's.
  const asks = coded ? state.otherAccount : Boolean(codeSecretRef)
  const [proposed] = useState(() => (coded ? newName(namespace, data.agents) : ''))
  return (
    <SettingForm
      title={coded ? `A new code for ${name}` : `Start ${name} again`}
      about={
        !coded
          ? 'thopus gives it work again. Its machine needs a token of its account that still works.'
          : state.stage === 'connected'
            ? 'The AI that is connected now loses its login at once. It works again once you connect it with the new code.'
            : 'The code before it stops working, if it still does.'
      }
      initial={{ account: proposed }}
      fields={() =>
        asks
          ? [
              {
                key: 'account',
                label: 'Its new account on the Git host',
                hint: coded
                  ? `thopus can’t use ${old}, so it makes this one.`
                  : 'The login of an account made for it, which administers nothing. Not your own.',
              },
            ]
          : []
      }
      send={async ({ account }) => {
        const code = coded ? newCode() : undefined
        const secret = await access.writer.connectAgain({ seen: agent, code, ...(account ? { account } : {}) })
        onMade(
          { namespace, name, account: account ?? old },
          code ? { value: code, secret, before: codeSecretRef?.name } : undefined,
        )
      }}
      failed={connectFailure}
      sendLabel={coded ? 'Make a new code' : 'Start it again'}
      sendingLabel={coded ? 'Making it…' : 'Starting it…'}
      onDone={() => undefined}
      onCancel={onCancel}
    />
  )
}

/** One AI's connection: what to do on the person's machine, how it stands, and what can be done about it. */
export function Connection({
  at,
  agent,
  hosts,
  code,
  may,
  onForget,
  onAgain,
  onStop,
  onClose,
}: {
  at: Connecting
  /** Unset for the moment until the page hears of it. */
  agent?: Agent
  hosts: GitProvider[]
  /** The code, on the page that made it. */
  code?: HeldCode
  /** Whether the person may change it here. */
  may: boolean
  onForget: () => void
  onAgain: (agent: Agent) => void
  onStop: (agent: Agent) => void
  onClose: () => void
}) {
  const now = useNow()
  const links = useContext(SessionContext)?.gitLinks
  const head = useRef<HTMLDivElement>(null)
  useEffect(() => head.current?.focus(), [])
  const place = connectHost(hosts, at.namespace)
  const host = place?.host
  const state = agent && connectState(agent, now)
  const stands = code && codeStands(code, agent, state)
  const [elsewhere, setElsewhere] = useState(false)
  const [met, setMet] = useState(false)
  if (agent && !met) setMet(true)
  const removed = met && !agent
  const gone = code && (!stands || removed)
  if (code && replaced(code, agent) && !elsewhere) setElsewhere(true)
  useEffect(() => {
    if (gone) onForget()
  }, [gone, onForget])

  const [typed, setTyped] = useState<string>()
  const usual = usualAddress(host, links)
  const address = hostAddress(typed ?? usual)
  const account = agent?.spec.external?.account ?? at.account
  // Before the page hears of it, the code says that thopus makes the account.
  const coded = Boolean(place?.makes && (agent ? agent.spec.external?.codeSecretRef : code))
  const stage = state?.stage ?? 'asked'
  const over = stage === 'over' || stage === 'stopped'
  const until = agent?.status?.external?.codeExpiresAt
  const works = stage === 'waiting' && until ? `, until ${clock(Date.parse(until), now)}` : ''
  const login = host?.status?.operatorLogin
  // An address everybody has needs no field.
  const asksAddress = Boolean(host && (!host.spec.provider || host.spec.provider === 'gitea' || host.spec.url))
  const local = address && isLocal(address)

  return (
    <SettingsCard small title={`The connection of ${at.name}`}>
      <div ref={head} tabIndex={-1} className="connect">
        {over || removed || !host ? null : (
          <ol className="connect-steps">
            {stage === 'connected' ? null : (
              <Step title="Get thopus on your machine">
                <p>
                  One program, for the machine your AI runs on. Download the file for it, and put it where your shell
                  finds it, under the name <span className="mono">thopus</span>.
                </p>
                <p className="connect-links">
                  <Out href={`${REPO_URL}/releases/latest`}>Download</Out>
                  <Out href={OUTSIDE_AGENTS_GUIDE}>How to install it</Out>
                </p>
              </Step>
            )}
            {asksAddress ? (
              <Step title="Open the Git host">
                {local && place.makes ? (
                  <>
                    <p>It answers only on the machine thopus runs on. Keep this running while your AI works.</p>
                    <CommandLine command={OPEN_GIT} />
                  </>
                ) : (
                  <p>Your AI and thopus meet there. It has to answer from the machine your AI runs on.</p>
                )}
                {stage === 'connected' ? null : (
                  <AddressField value={typed ?? usual} address={address} onChange={setTyped} />
                )}
              </Step>
            ) : null}
            {stage === 'connected' ? null : (
              <Step title="Connect">
                {!login ? (
                  <p>
                    The Git host has not answered thopus yet, so its login there isn’t known. The line stands here once
                    Settings, Git hosts shows it working.
                  </p>
                ) : address ? (
                  <>
                    <p>
                      {coded
                        ? `It asks for the code, which works once${works}.`
                        : `It asks for a token of ${account}, which stays on your machine.`}
                    </p>
                    <CommandLine command={connectLine(host, address, account, coded)} />
                    {coded ? (
                      <Code code={stands ? code.value : undefined} />
                    ) : (
                      <p className="connect-links">
                        <Out href={OUTSIDE_AGENTS_GUIDE}>What the token must be allowed to do</Out>
                      </p>
                    )}
                    {host.spec.provider === 'github' ? (
                      <p>
                        On GitHub each round of planning starts with an invitation to {account}. Accept it there every
                        time, or your AI finds nothing to plan.
                      </p>
                    ) : null}
                  </>
                ) : (
                  <p>Give the Git host’s address above first.</p>
                )}
              </Step>
            )}
            <TellIt />
          </ol>
        )}
        <div className="connect-state" role="status">
          {state ? (
            <StateOf state={state} />
          ) : (
            <span className="muted">
              {removed ? 'It was removed, here or on another page.' : 'thopus is taking it in…'}
            </span>
          )}
          {elsewhere ? (
            <span className="settings-state-detail">
              A newer code was made on another page, so the one from this page no longer works.
            </span>
          ) : null}
          {stage === 'stopped' && account ? (
            <>
              <span className="settings-state-detail">Take it off your machine too:</span>
              <CommandLine command={disconnectLine(account)} />
            </>
          ) : null}
        </div>
      </div>
      <div className="settings-form-actions">
        {agent && may && (coded || stage === 'stopped' || stage === 'over') ? (
          <Button variant={over ? 'primary' : 'secondary'} size="s" onClick={() => onAgain(agent)}>
            {coded ? 'New code' : 'Start it again'}
          </Button>
        ) : null}
        {agent && may && stage !== 'stopped' ? (
          <Button variant="ghost" size="s" onClick={() => onStop(agent)}>
            Stop
          </Button>
        ) : null}
        <Button variant="ghost" size="s" onClick={onClose}>
          Close
        </Button>
      </div>
    </SettingsCard>
  )
}

const isLocal = (url: URL) => /^(localhost|127\.|\[::1\])/i.test(url.hostname)

/** The Git host's address from the person's machine, as far as the page can tell. */
function usualAddress(host: GitProvider | undefined, links: Parameters<typeof publicURL>[1]): string {
  const url = host?.spec.url || (host?.spec.provider === 'gitlab' ? 'https://gitlab.com' : 'https://github.com')
  const open = publicURL(url, links)
  return isInClusterURL(open) ? LOCAL_GIT : open
}

function Step({ title, children }: { title: string; children: ReactNode }) {
  return (
    <li className="connect-step">
      <h3 className="setup-step-title">{title}</h3>
      {children}
    </li>
  )
}

function Out({ href, children }: { href: string; children: ReactNode }) {
  return (
    <a href={href} target="_blank" rel="noreferrer">
      {children} <ExternalLinkIcon size={12} />
    </a>
  )
}

function AddressField({
  value,
  address,
  onChange,
}: {
  value: string
  /** What it reads as; unset when it is none. */
  address: URL | undefined
  onChange: (value: string) => void
}) {
  const id = useId()
  const hint = !address
    ? 'Give a whole address, such as https://git.example.com'
    : address.protocol === 'http:' && !isLocal(address)
      ? 'This address starts with http://, so the code and all that follows travel there unencrypted.'
      : 'The one that opens it in a browser there.'
  return (
    <div className="settings-field">
      <label className="field" htmlFor={id}>
        <span className="field-label">The Git host’s address from your machine</span>
      </label>
      <input
        id={id}
        className="input mono"
        value={value}
        spellCheck={false}
        autoComplete="off"
        autoCapitalize="none"
        aria-describedby={`${id}-hint`}
        aria-invalid={!address}
        onChange={(e) => onChange(e.target.value)}
      />
      <p className="field-hint" id={`${id}-hint`}>
        {hint}
      </p>
    </div>
  )
}

/** The code, covered until the person asks: it can be copied without being on the screen. */
function Code({ code }: { code?: string }) {
  const [shown, setShown] = useState(false)
  const [said, setSaid] = useState('')
  if (!code)
    return (
      <p>
        The code is shown once, on the page that made it. If you haven’t used it yet and don’t have it any more, ask for
        a new one below.
      </p>
    )
  // Without https the browser may refuse to copy: then the person does it by hand.
  const byHand = () => {
    setShown(true)
    setSaid('The browser didn’t copy it. Select it and copy it yourself.')
  }
  const copy = () => {
    if (!navigator.clipboard) return byHand()
    navigator.clipboard.writeText(code).then(() => setSaid('Copied.'), byHand)
  }
  return (
    <>
      <div className="command-line connect-code">
        <code tabIndex={0} aria-label={shown ? undefined : 'The code, covered'} role={shown ? undefined : 'img'}>
          {shown ? code : '•'.repeat(24)}
        </code>
        <Button variant="primary" size="s" onClick={copy}>
          Copy code
        </Button>
        <Button variant="ghost" size="s" onClick={() => setShown(!shown)}>
          {shown ? 'Cover it' : 'Show it'}
        </Button>
      </div>
      <p className="field-hint" role="status">
        {said ||
          'Only this page has it, until you leave the page. Paste it where thopus asks for it, and nowhere else.'}
      </p>
    </>
  )
}

function TellIt() {
  const id = useId()
  const [tool, setTool] = useState<AITool>('claude-code')
  const { line } = AI_TOOLS.find((t) => t.value === tool)!
  return (
    <Step title="Tell your AI">
      <div className="settings-field">
        <label className="field" htmlFor={id}>
          <span className="field-label">Which one is it?</span>
        </label>
        <select id={id} className="input" value={tool} onChange={(e) => setTool(e.target.value as AITool)}>
          {AI_TOOLS.map((t) => (
            <option key={t.value} value={t.value}>
              {t.label}
            </option>
          ))}
        </select>
      </div>
      <p>
        {tool === 'other'
          ? 'Any AI that takes tools over MCP can do it. Add a tool server that it starts on your machine, with this command:'
          : 'Run this once. It gives your AI the tools of thopus:'}
      </p>
      <CommandLine command={line} />
      <p>Then say to it:</p>
      <CommandLine command={START_WORDS} />
      <p>
        Don’t let it use a browser in which you are signed in here: what it presses there counts as you, an approval
        too.
      </p>
    </Step>
  )
}
