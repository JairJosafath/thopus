// The sections of Settings that have no form yet (#933): each shows what
// exists, read only, and says who changes it today.

import { useContext, type ReactNode } from 'react'
import { canSetKeys, signInState } from '../../k8s/session'
import { readOf, troublesOf, type Connection, type FactoryData } from '../../k8s/sources'
import { RESOURCES, type K8sObject } from '../../k8s/types'
import { hrefFor, SessionContext } from '../../lib/hooks'
import { describeApproval, memberOf, readinessOf, tierOf } from '../../model/deploys'
import { titleOf } from '../../model/describe'
import { gitHostName, gitHostState } from '../../model/gitHost'
import { accessRows, limitsOf, projectRow, SECTION_GUIDES, toolOf } from '../../model/settings'
import { capitalized } from '../../model/words'
import { ChatPanel } from '../ChatPanel'
import type { ObjectHref } from '../Factory'
import { PanelState } from '../PanelState'
import { Badge } from '../ui/kit'
import { HowToChange, SettingRow, SettingsCard } from './layout'

/** What every section is given: the work of every project, and how its reads went. */
export interface SectionProps {
  data: FactoryData
  connection: Connection
  pageHref: ObjectHref
}

/** The project an object is in, by its title. */
function projectTitle(data: FactoryData, o: K8sObject): string {
  const project = data.projects.find((p) => p.metadata.namespace === o.metadata.namespace)
  return project ? titleOf(project) : (o.metadata.namespace ?? '')
}

function Table({ heads, children }: { heads: string[]; children: ReactNode }) {
  return (
    <table className="op-agents">
      <thead>
        <tr>
          {heads.map((h) => (
            <th key={h} scope="col">
              {h}
            </th>
          ))}
        </tr>
      </thead>
      <tbody>{children}</tbody>
    </table>
  )
}

export function ProjectsSection({ data, connection }: SectionProps) {
  const rows = data.projects.map((p) => projectRow(p, data))
  return (
    <SettingsCard
      title="Projects & budgets"
      about="A project holds apps, its agents and its Git host. What an app may spend a day is set per app."
    >
      <PanelState
        small
        loaded={readOf(connection, RESOURCES.projects, RESOURCES.problems)}
        troubles={troublesOf(connection, RESOURCES.projects, RESOURCES.problems)}
        empty={!rows.length}
        loading="Loading the projects…"
        emptyText="No projects yet."
      >
        <Table heads={['Project', 'Apps', 'Spent today', 'At most a day']}>
          {rows.map((r) => (
            <tr key={r.key}>
              <th scope="row">
                <a href={hrefFor({ area: 'problems', tab: undefined, project: r.key })}>{r.title}</a>
                <span className="op-agents-project">{r.about}</span>
              </th>
              <td data-label="Apps">{r.apps}</td>
              <td data-label="Spent today">{r.spent}</td>
              <td data-label="At most a day">{r.limit}</td>
            </tr>
          ))}
        </Table>
      </PanelState>
      <HowToChange guide={SECTION_GUIDES.projects}>
        Set an app’s daily budget on the app’s own page. Whoever installed thopus adds or removes a project.
      </HowToChange>
    </SettingsCard>
  )
}

export function AgentsSection({ data, connection, pageHref }: SectionProps) {
  return (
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
            return (
              <tr key={`${a.metadata.namespace}/${a.metadata.name}`}>
                <th scope="row">
                  {href ? <a href={href}>{name}</a> : name}
                  <span className="op-agents-project">{projectTitle(data, a)}</span>
                </th>
                <td data-label="Tool">{toolOf(a)}</td>
                <td data-label="Model">
                  {a.spec.model ? (
                    <span className="mono">{a.spec.model}</span>
                  ) : (
                    <span className="muted">{a.spec.harness === 'stand-in' ? 'None' : 'The tool’s own choice'}</span>
                  )}
                </td>
                <td data-label="Limits">{limitsOf(a)}</td>
              </tr>
            )
          })}
        </Table>
      </PanelState>
      <HowToChange guide={SECTION_GUIDES.agents}>Whoever installed thopus changes an agent or adds one.</HowToChange>
    </SettingsCard>
  )
}

export function GitHostsSection({ data, connection }: SectionProps) {
  return (
    <SettingsCard title="Git hosts" about="Where each project keeps its code, and whether the host answers thopus.">
      <PanelState
        small
        loaded={readOf(connection, RESOURCES.gitProviders)}
        troubles={troublesOf(connection, RESOURCES.gitProviders)}
        empty={!data.gitProviders.length}
        loading="Loading the Git hosts…"
        emptyText="No Git host yet."
      >
        <Table heads={['Git host', 'Project', 'Its place there', 'State']}>
          {data.gitProviders.map((p) => {
            const state = gitHostState(p)
            return (
              <tr key={`${p.metadata.namespace}/${p.metadata.name}`}>
                <th scope="row">{gitHostName(p)}</th>
                <td data-label="Project">{projectTitle(data, p)}</td>
                <td data-label="Its place there">
                  <span className="mono">{p.spec.owner}</span>
                </td>
                <td data-label="State">
                  <Badge tone={state.tone}>{state.label}</Badge>
                </td>
              </tr>
            )
          })}
        </Table>
      </PanelState>
      <HowToChange guide={SECTION_GUIDES.git}>
        Whoever installed thopus connects GitHub, GitLab or another Gitea, or replaces a token.
      </HowToChange>
    </SettingsCard>
  )
}

export function EnvironmentsSection({ data, connection, pageHref }: SectionProps) {
  return (
    <SettingsCard title="Environments" about="Where releases go, and whether a person approves each one first.">
      <PanelState
        small
        loaded={readOf(connection, RESOURCES.deployTargets)}
        troubles={troublesOf(connection, RESOURCES.deployTargets)}
        empty={!data.deployTargets.length}
        loading="Loading the environments…"
        emptyText="None yet: a release stays on the Git host."
      >
        <Table heads={['Environment', 'Where', 'For', 'Approval', 'State']}>
          {data.deployTargets.map((t) => {
            const { label, where } = memberOf(t)
            const { tone } = readinessOf(t)
            const href = pageHref(t.metadata.namespace ?? '', 'DeployTarget', t.metadata.name)
            return (
              <tr key={`${t.metadata.namespace}/${t.metadata.name}`}>
                <th scope="row">
                  {href ? <a href={href}>{t.metadata.name}</a> : t.metadata.name}
                  <span className="op-agents-project">{projectTitle(data, t)}</span>
                </th>
                <td data-label="Where">
                  {label}
                  <span className="op-agents-project">{where}</span>
                </td>
                <td data-label="For">{capitalized(tierOf(t))}</td>
                <td data-label="Approval">{describeApproval(t)}</td>
                <td data-label="State">
                  <Badge tone={tone}>
                    {tone === 'ok' ? 'Ready' : tone === 'unknown' ? 'Not checked yet' : 'Not ready'}
                  </Badge>
                </td>
              </tr>
            )
          })}
        </Table>
      </PanelState>
      <HowToChange guide={SECTION_GUIDES.environments}>Whoever installed thopus adds or changes one.</HowToChange>
    </SettingsCard>
  )
}

export function ChatSection({ data, connection }: SectionProps) {
  const troubles = troublesOf(connection, RESOURCES.chats).filter((t) => t.code !== 404)
  return (
    <SettingsCard title="Chat" about="Slack or Matrix, where people get questions and approvals and answer them.">
      <PanelState
        small
        loaded={readOf(connection, RESOURCES.chats)}
        troubles={troubles}
        empty={!data.chats.length}
        loading="Loading the chats…"
        emptyText="No project is connected to a chat."
      >
        {data.chats.map((c) => (
          <div key={`${c.metadata.namespace}/${c.metadata.name}`} className="settings-entry">
            <h3 className="panel-title small-title">{projectTitle(data, c)}</h3>
            <ChatPanel chat={c} />
          </div>
        ))}
      </PanelState>
      <HowToChange guide={SECTION_GUIDES.chat}>
        Whoever installed thopus connects a chat and says who is who in it.
      </HowToChange>
    </SettingsCard>
  )
}

export function AccessSection() {
  const session = useContext(SessionContext)
  const rows = accessRows({
    signIn: signInState(session),
    builtIn: session?.mode === 'account',
    actions: Boolean(session?.actions),
    keys: canSetKeys(session) !== 'off',
  })
  return (
    <SettingsCard title="Access" about="How people sign in, and who may do what.">
      <ul className="setting-rows">
        {rows.map((r) => (
          <SettingRow key={r.key} label={r.label}>
            {r.text}
          </SettingRow>
        ))}
      </ul>
      <HowToChange guide={SECTION_GUIDES.access}>
        Letting more people in takes your sign-in provider and an address with a certificate. Whoever runs the install
        does it.
      </HowToChange>
    </SettingsCard>
  )
}
