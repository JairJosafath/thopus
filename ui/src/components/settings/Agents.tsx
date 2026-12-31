// Agents in Settings (#942): who plans, builds and reviews, with the forms that change one, make one and
// take one back to the release's choice or remove it (#983). An outside agent is listed; who it acts for has
// its forms, in Account settings.

import { useContext } from 'react'
import { whyKept } from '../../../settings-uses.mjs'
import type { ModelServers } from '../../k8s/modelServers'
import { signInState } from '../../k8s/session'
import { readOf, troublesOf } from '../../k8s/sources'
import { RESOURCES, type Agent } from '../../k8s/types'
import { SessionContext } from '../../lib/hooks'
import { useAdvanced } from '../../lib/prefs'
import {
  changedFrom,
  heldByRelease,
  releaseOf,
  TOOL_KEY,
  TOOL_OPTIONS,
  type AgentField,
} from '../../model/agentSettings'
import { serviceOptions } from '../../model/modelServers'
import { removeAgent } from '../../model/removal'
import { limitsOf, SECTION_GUIDES, toolOf } from '../../model/settings'
import { accountHref, settingsHref } from '../objects/links'
import { StopAI } from '../account/StopAI'
import { PanelState } from '../PanelState'
import { Button } from '../ui/kit'
import { mayIn, projectField, WhoChanges } from './entries'
import { SettingsCard } from './layout'
import { projectTitle, Table, type SectionProps } from './Lists'
import { RemoveForm } from './RemoveForm'
import { checked, SettingForm, type SettingField, type Values } from './SettingForm'
import { useOpenForm } from './useOpenForm'
import type { SettingsAccess } from './useSettings'

/** `agent` is the one the form opened on: its version goes along, so a later change is not written over. */
type Open = { act: 'add' } | { act: 'change' | 'release' | 'remove' | 'end'; agent: Agent }

const RUNS_AFTER = 'A run under way keeps what it started with; the next one takes this.'

export function AgentsSection({
  data,
  connection,
  pageHref,
  access,
  servers,
}: SectionProps & {
  access: SettingsAccess
  /** The model servers to choose from, for who may see them. */
  servers?: ModelServers
}) {
  const { open, done, doneRef, show, close } = useOpenForm<Open>()
  const [advanced] = useAdvanced()
  const session = useContext(SessionContext)
  const signedIn = signInState(session) === 'in'
  const me = session?.user?.name
  const projects = mayIn(access, data.projects)
  return (
    <>
      <SettingsCard
        title="Agents"
        about="Who plans, builds and reviews: the tool each one runs, its model and its limits."
      >
        <PanelState
          small
          loaded={readOf(connection, RESOURCES.agents)}
          troubles={troublesOf(connection, RESOURCES.agents)}
          empty={!data.agents.length}
          loading="Loading the agents…"
          emptyText="No agents yet."
        >
          <Table heads={['Agent', 'Tool', 'Model', 'Limits']}>
            {data.agents.map((a) => {
              const href = pageHref(a.metadata.namespace ?? '', 'Agent', a.metadata.name)
              const name = a.spec.displayName || a.metadata.name
              const mine = access.may(a.metadata.namespace) === 'act' && a.spec.harness !== 'external'
              const changed = changedFrom(a)
              const image = a.status?.image ?? a.spec.image
              return (
                <tr key={`${a.metadata.namespace}/${a.metadata.name}`}>
                  <th scope="row">
                    {href ? <a href={href}>{name}</a> : name}
                    <span className="op-agents-project">{projectTitle(data, a)}</span>
                    {mine ? (
                      <span className="settings-entry-actions">
                        <Button variant="secondary" size="s" onClick={() => show({ act: 'change', agent: a })}>
                          Change<span className="visually-hidden"> {a.metadata.name}</span>
                        </Button>
                        {changed.length ? (
                          <Button variant="ghost" size="s" onClick={() => show({ act: 'release', agent: a })}>
                            Back to the release’s choice<span className="visually-hidden"> of {a.metadata.name}</span>
                          </Button>
                        ) : null}
                        {whyKept('agents', a) ? null : (
                          <Button variant="ghost" size="s" onClick={() => show({ act: 'remove', agent: a })}>
                            Remove<span className="visually-hidden"> {name}</span>
                          </Button>
                        )}
                      </span>
                    ) : null}
                    {a.spec.external && !a.spec.external.stopped && access.may(a.metadata.namespace) === 'act' ? (
                      <span className="settings-entry-actions">
                        <Button variant="ghost" size="s" onClick={() => show({ act: 'end', agent: a })}>
                          Stop<span className="visually-hidden"> {a.metadata.name}</span>
                        </Button>
                      </span>
                    ) : null}
                  </th>
                  <td data-label="Tool">
                    {toolOf(a)}
                    {advanced && image ? <span className="settings-state-detail mono">{image}</span> : null}
                  </td>
                  <td data-label="Model">
                    {a.spec.model ? (
                      <span className="mono">{a.spec.model}</span>
                    ) : (
                      <span className="muted">{a.spec.harness === 'stand-in' ? 'None' : 'The tool’s own choice'}</span>
                    )}
                    {a.spec.upstream ? <span className="op-agents-project">from {a.spec.upstream}</span> : null}
                  </td>
                  <td data-label="Limits">
                    {limitsOf(a)}
                    {changed.length ? (
                      <span className="settings-state-detail">
                        Not the release’s: {changed.map((c) => c.label.toLowerCase()).join(', ')}
                      </span>
                    ) : null}
                  </td>
                </tr>
              )
            })}
          </Table>
          {projects.length ? (
            <p className="settings-how">
              Whoever runs the cluster sets what an agent’s machine has on it and where it runs.
              {data.agents.some((a) => access.may(a.metadata.namespace) === 'act' && whyKept('agents', a))
                ? ' The agents that came with thopus can’t be removed here: the next upgrade would bring them back. Whoever installed thopus can leave them out.'
                : null}
              {data.agents.some((a) => a.spec.harness === 'external') ? (
                <>
                  {' '}
                  An agent outside thopus is connected, changed or removed by the person it acts for, in{' '}
                  <a href={accountHref('agents')}>Account settings</a>.
                </>
              ) : null}
            </p>
          ) : null}
        </PanelState>
        {done ? (
          <p ref={doneRef} className="form-done" role="status" tabIndex={-1}>
            {done}
          </p>
        ) : null}
        {projects.length ? (
          <div className="settings-form-actions">
            <Button variant="secondary" size="s" onClick={() => show({ act: 'add' })}>
              Add an agent
            </Button>
          </div>
        ) : null}
        <WhoChanges
          access={access}
          projects={data.projects}
          guide={SECTION_GUIDES.agents}
          what="change, add or remove an agent"
        >
          Whoever installed thopus changes, adds or removes an agent.
        </WhoChanges>
        {signedIn ? (
          <p className="settings-how">
            Your own Claude Code can plan and take work too: <a href={accountHref('agents')}>agents acting for you</a>.
          </p>
        ) : null}
      </SettingsCard>
      {open?.act === 'add' ? (
        <SettingForm
          key="add"
          title="Add an agent"
          about={
            <>
              It runs in thopus like the others, with the <a href={settingsHref('keys')}>model key</a> of its tool. It
              works once something names it, such as a comparison on a part’s page.
            </>
          }
          initial={{ project: projects[0]?.metadata.namespace ?? '', harness: 'claude-code' }}
          fields={(v) => [
            ...projectField(projects),
            {
              key: 'name',
              label: 'Its name here',
              placeholder: 'fast-builder',
              hint: 'Small letters, digits and -. It can’t change later.',
            },
            { key: 'displayName', label: 'The name to show', optional: true },
            ...toolFields(v, servers),
            ...LIMIT_FIELDS,
          ]}
          send={({ project = projects[0]?.metadata.namespace ?? '', ...values }) =>
            access.writer.connect(project, 'agents', numbered(values))
          }
          sendLabel="Add"
          sendingLabel="Adding…"
          onDone={() => close('Added. You can choose it in a comparison now, on a part’s page.')}
          onCancel={() => close()}
        />
      ) : open?.act === 'change' ? (
        <ChangeForm
          key={`change/${open.agent.metadata.uid}`}
          agent={open.agent}
          access={access}
          servers={servers}
          onClose={close}
        />
      ) : open?.act === 'end' ? (
        <StopAI
          key={`end/${open.agent.metadata.uid}`}
          {...{ data, me, access }}
          agent={open.agent}
          onDone={close}
          onCancel={() => close()}
        />
      ) : open?.act === 'remove' ? (
        <RemoveForm
          key={`remove/${open.agent.metadata.uid}`}
          removal={removeAgent(open.agent)}
          entry={open.agent}
          data={data}
          access={access}
          onClose={close}
        />
      ) : open ? (
        <ReleaseForm key={`release/${open.agent.metadata.uid}`} agent={open.agent} access={access} onClose={close} />
      ) : null}
    </>
  )
}

const LIMIT_FIELDS: SettingField[] = [
  {
    key: 'maxRounds',
    label: 'Rounds',
    type: 'number',
    optional: true,
    placeholder: '3',
    hint: 'How often it may try one piece of work again after a review, 1 to 10.',
  },
  {
    key: 'timeoutMinutes',
    label: 'Minutes a run',
    type: 'number',
    optional: true,
    placeholder: '45',
    hint: '5 to 240.',
  },
  {
    key: 'sessionTokenLimit',
    label: 'Tokens a session',
    type: 'number',
    optional: true,
    placeholder: '130000',
    hint: 'Past this it writes down where it stands and goes on fresh, 20000 to 1000000.',
  },
]
const NUMBERS = LIMIT_FIELDS.map((f) => f.key)

/** `now` is the model service the agent has, which stays a choice. */
function toolFields(v: Values, servers?: ModelServers, now?: string): SettingField[] {
  const own = v.harness === 'opencode'
  const served = Boolean(v.upstream?.trim())
  return [
    {
      key: 'harness',
      label: 'Tool',
      options: TOOL_OPTIONS,
      hint: served ? undefined : `It uses ${TOOL_KEY[v.harness] ?? 'the key of its model'}.`,
    },
    {
      key: 'model',
      label: 'Model',
      optional: !own,
      hint: own
        ? 'OpenCode has no model of its own, so name one.'
        : served
          ? 'As the server names it. Empty is the tool’s own choice, which the server may not have.'
          : 'As the tool names it. Empty is the tool’s own choice.',
    },
    {
      key: 'upstream',
      label: 'Model service',
      optional: true,
      ...(servers
        ? { options: serviceOptions(servers, now), hint: 'Add a server of your own under Model servers.' }
        : { hint: 'Only for models served somewhere of your own: the short name the server has here, such as local.' }),
    },
  ]
}

/** The limits as numbers; what isn't one goes as it was typed, for the server to say. */
function numbered(values: Values): Record<string, unknown> {
  return Object.fromEntries(
    Object.entries(values).map(([key, v]) => [key, NUMBERS.includes(key) && /^\d+$/.test(v) ? Number(v) : v]),
  )
}

function ChangeForm({
  agent,
  access,
  servers,
  onClose,
}: {
  agent: Agent
  access: SettingsAccess
  servers?: ModelServers
  onClose: (said?: string) => void
}) {
  const { name, namespace = '', resourceVersion = '' } = agent.metadata
  const { spec } = agent
  const scripted = spec.harness === 'stand-in'
  const harness = spec.harness ?? 'claude-code'
  const fields = (v: Values): SettingField[] =>
    [
      { key: 'displayName', label: 'The name to show', optional: true },
      ...(scripted ? [] : toolFields(v, servers, spec.upstream)),
      ...LIMIT_FIELDS,
    ].map((f: SettingField) => {
      const held = heldByRelease(agent, f.key as AgentField, v.harness ?? harness)
      if (held === undefined || f.key === 'harness') return f
      return { ...f, optional: false, hint: `${f.hint} The release’s is ${held}.` }
    })
  return (
    <SettingForm
      title={`Change ${name}`}
      about={scripted ? `It is scripted, so it has no tool or model to choose. ${RUNS_AFTER}` : RUNS_AFTER}
      initial={{
        harness,
        displayName: spec.displayName ?? '',
        model: spec.model ?? '',
        upstream: spec.upstream ?? '',
        ...Object.fromEntries(NUMBERS.map((key) => [key, String(spec[key as 'maxRounds'] ?? '')])),
      }}
      fields={fields}
      send={(values) => {
        const empty = Object.fromEntries(fields(values).map((f) => [f.key, null]))
        return access.writer.change(namespace, 'agents', name, {
          version: resourceVersion,
          ...empty,
          ...numbered(values),
        })
      }}
      sendLabel="Save"
      sendingLabel="Saving…"
      onDone={() =>
        onClose(
          `${name} is changed.${releaseOf(agent) ? ' An upgrade of thopus keeps what you chose.' : ''} ${RUNS_AFTER}`,
        )
      }
      onCancel={() => onClose()}
    />
  )
}

function ReleaseForm({
  agent,
  access,
  onClose,
}: {
  agent: Agent
  access: SettingsAccess
  onClose: (said?: string) => void
}) {
  const { name, namespace = '', resourceVersion = '' } = agent.metadata
  const changed = changedFrom(agent)
  return (
    <SettingForm
      title={`Back to the release’s choice of ${name}`}
      about={`What you tick follows the release again, now and at each upgrade. ${RUNS_AFTER}`}
      initial={{ fields: changed.map((c) => c.field).join(',') }}
      fields={() => [
        {
          key: 'fields',
          label: 'What goes back',
          type: 'checks',
          options: changed.map((c) => ({ value: c.field, label: `${c.label}: from ${c.now} to ${c.release}` })),
        },
      ]}
      send={(values) => access.writer.backToRelease(namespace, name, resourceVersion, checked(values.fields))}
      sendLabel="Take it back"
      sendingLabel="Taking it back…"
      onDone={() => onClose(`${name} follows the release’s choice again. ${RUNS_AFTER}`)}
      onCancel={() => onClose()}
    />
  )
}
