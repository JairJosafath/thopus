// Git hosts in Settings (#940): where each project keeps its code, whether it works, and the
// forms that connect one, replace its token, change its address or remove it (#983).

import { whyKept } from '../../../settings-uses.mjs'
import { readOf, troublesOf } from '../../k8s/sources'
import { RESOURCES, type GitProvider } from '../../k8s/types'
import { useAdvanced } from '../../lib/prefs'
import { USUAL_HOST } from '../../model/appHost'
import { gitHostName, isBuiltIn } from '../../model/gitHost'
import { removeGitHost } from '../../model/removal'
import { SECTION_GUIDES } from '../../model/settings'
import { gitHostState } from '../../model/settingsState'
import { gitHubApp, gitToken } from '../../model/settingsTokens'
import { PanelState } from '../PanelState'
import { Button } from '../ui/kit'
import { mayIn, NEW_ADDRESS, NEW_TOKEN, projectField, StateOf, TokenNeeds, WhoChanges } from './entries'
import { SettingsCard } from './layout'
import { projectTitle, Table, type SectionProps } from './Lists'
import { RemoveForm } from './RemoveForm'
import { SettingForm, type SettingField, type Values } from './SettingForm'
import { useOpenForm } from './useOpenForm'
import type { SettingsAccess } from './useSettings'

const HOSTS = [
  { value: 'github', label: 'GitHub' },
  { value: 'gitlab', label: 'GitLab' },
  { value: 'gitea', label: 'Gitea' },
]
const PLACES: Record<string, string> = { github: 'Organization', gitlab: 'Group', gitea: 'Organization' }

type Open = { act: 'connect' } | { act: 'token' | 'address'; host: GitProvider } | { act: 'remove'; host: GitProvider }

export function GitHostsSection({ data, connection, access }: SectionProps & { access: SettingsAccess }) {
  const { open, done, doneRef, show, close } = useOpenForm<Open>()
  const projects = mayIn(access, data.projects)
  const more = data.gitProviders.filter((p) => p.spec.ci || p.spec.packages)
  return (
    <>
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
              const mine = access.may(p.metadata.namespace) === 'act'
              return (
                <tr key={`${p.metadata.namespace}/${p.metadata.name}`}>
                  <th scope="row">
                    {gitHostName(p)}
                    <span className="op-agents-project">{p.metadata.name}</span>
                    {mine && !isBuiltIn(p) ? (
                      <span className="settings-entry-actions">
                        <Button variant="secondary" size="s" onClick={() => show({ act: 'token', host: p })}>
                          Replace the token<span className="visually-hidden"> of {p.metadata.name}</span>
                        </Button>
                        {p.spec.ci || p.spec.packages ? null : (
                          <Button variant="ghost" size="s" onClick={() => show({ act: 'address', host: p })}>
                            Change the address<span className="visually-hidden"> of {p.metadata.name}</span>
                          </Button>
                        )}
                        {whyKept('git-hosts', p) ? null : (
                          <Button variant="ghost" size="s" onClick={() => show({ act: 'remove', host: p })}>
                            Remove<span className="visually-hidden"> {p.metadata.name}</span>
                          </Button>
                        )}
                      </span>
                    ) : null}
                  </th>
                  <td data-label="Project">{projectTitle(data, p)}</td>
                  <td data-label="Its place there">
                    <span className="mono">{p.spec.owner}</span>
                    {isBuiltIn(p) ? null : (
                      <span className="op-agents-project">{p.spec.url || 'https://github.com'}</span>
                    )}
                  </td>
                  <td data-label="State">
                    <StateOf state={gitHostState(p)} />
                  </td>
                </tr>
              )
            })}
          </Table>
          {data.gitProviders.some((p) => isBuiltIn(p) && access.may(p.metadata.namespace) === 'act') ? (
            <p className="settings-how">
              The built-in Git host came with thopus, which keeps its token itself. It can’t be removed here: the next
              upgrade would bring it back. Whoever installed thopus can leave it out.
            </p>
          ) : null}
        </PanelState>
        {more.map((p) => (
          <CiAndPackages key={`${p.metadata.namespace}/${p.metadata.name}`} host={p} />
        ))}
        {done ? (
          <p ref={doneRef} className="form-done" role="status" tabIndex={-1}>
            {done}
          </p>
        ) : null}
        {projects.length ? (
          <div className="settings-form-actions">
            <Button variant="secondary" size="s" onClick={() => show({ act: 'connect' })}>
              Connect a Git host
            </Button>
          </div>
        ) : null}
        <WhoChanges
          access={access}
          projects={data.projects}
          guide={SECTION_GUIDES.git}
          what="connect or remove a Git host, or replace a token"
        >
          Whoever installed thopus connects or removes GitHub, GitLab or another Gitea, or replaces a token.
        </WhoChanges>
      </SettingsCard>
      {open?.act === 'connect' ? (
        <SettingForm
          key="connect"
          title="Connect a Git host"
          about="thopus makes the repositories of new apps there, and its agents push to them."
          initial={{
            project: projects[0]?.metadata.namespace ?? '',
            provider: 'github',
            name: usualName(data.gitProviders, projects[0]?.metadata.namespace),
          }}
          fields={(v) => [
            ...projectField(projects),
            { key: 'provider', label: 'Which one', options: HOSTS },
            ...addressFields(v.provider, v),
            {
              key: 'name',
              label: 'Its name here',
              hint: `Small letters, digits and -. With several Git hosts a new app asks for one, and the one named ${USUAL_HOST} is chosen first while it works.`,
            },
            ...tokenFields(v.provider, v.url, v.owner),
          ]}
          send={({ project = projects[0]?.metadata.namespace ?? '', name, provider, url, owner, ...credential }) =>
            access.writer.connect(project, 'git-hosts', {
              name,
              provider,
              ...(url ? { url } : {}),
              owner,
              credential,
            })
          }
          sendLabel="Connect"
          sendingLabel="Connecting…"
          onDone={() => close('Connected. thopus signs in there now, and the list says whether it worked.')}
          onCancel={() => close()}
        />
      ) : open?.act === 'remove' ? (
        <RemoveForm
          key={`remove/${open.host.metadata.uid}`}
          removal={removeGitHost(
            open.host,
            data.gitProviders.filter((p) => p.metadata.namespace === open.host.metadata.namespace).length < 2,
          )}
          entry={open.host}
          data={data}
          access={access}
          onClose={close}
        />
      ) : open ? (
        <HostForm key={`${open.act}/${open.host.metadata.uid}`} open={open} access={access} onClose={close} />
      ) : null}
    </>
  )
}

function usualName(hosts: GitProvider[], project: string | undefined): string {
  return hosts.some((h) => h.metadata.namespace === project && h.metadata.name === USUAL_HOST) ? '' : USUAL_HOST
}

function addressFields(provider: string, v: Values): SettingField[] {
  const github = provider === 'github'
  return [
    {
      key: 'url',
      label: 'Address',
      optional: github,
      placeholder: github ? 'https://github.com' : 'https://git.example.com',
      hint: plain(v.url)
        ? 'This address starts with http://, so the token travels there unencrypted.'
        : github
          ? 'Only for a GitHub Enterprise Server of your own. Empty means github.com.'
          : provider === 'gitlab'
            ? 'https://gitlab.com, or your own.'
            : undefined,
    },
    {
      key: 'owner',
      label: PLACES[provider] ?? 'Organization',
      hint: 'It must exist. thopus makes its repositories in it.',
    },
  ]
}

const plain = (url: string | undefined) => /^\s*http:/i.test(url ?? '')

function tokenFields(provider: string, url?: string, owner?: string): SettingField[] {
  return [
    {
      key: 'username',
      label: 'The account’s user name',
      hint: 'The login of the account whose token this is. By it thopus tells its own reviews from a person’s.',
      above: <TokenNeeds help={gitToken(provider, url)} />,
    },
    { key: 'token', label: 'Token', type: 'secret' },
    ...(provider === 'github'
      ? ([
          {
            key: 'appId',
            label: 'The agents’ App ID',
            optional: true,
            type: 'number',
            above: <TokenNeeds help={gitHubApp(owner, url)} />,
          },
          {
            key: 'privateKey',
            label: 'The App’s private key',
            optional: true,
            type: 'file',
            hint: 'The .pem file GitHub gave you. Delete the file afterwards.',
          },
        ] satisfies SettingField[])
      : []),
  ]
}

function HostForm({
  open: { act, host },
  access,
  onClose,
}: {
  open: { act: 'token' | 'address'; host: GitProvider }
  access: SettingsAccess
  onClose: (said?: string) => void
}) {
  const { name, namespace = '' } = host.metadata
  const provider = host.spec.provider ?? 'gitea'
  const { url } = host.spec
  const moves = act === 'address'
  return (
    <SettingForm
      title={moves ? `Change the address of ${name}` : `Replace the token of ${name}`}
      about={
        moves ? (
          <>
            {NEW_ADDRESS} thopus then looks for the repositories of your apps at the new address, and moves none of
            them.
          </>
        ) : (
          <>
            {NEW_TOKEN} It is sent to <span className="mono">{url || 'https://github.com'}</span> and nowhere else.
            {provider === 'github' ? ' Give the App again too, or the agents can’t sign in.' : ''}
          </>
        )
      }
      initial={moves ? { url: url ?? '', owner: host.spec.owner } : {}}
      fields={(v) =>
        moves
          ? [...addressFields(provider, v), ...tokenFields(provider, v.url, v.owner)]
          : tokenFields(provider, url, host.spec.owner)
      }
      send={(values) => {
        if (!moves)
          return access.writer.replaceToken(
            namespace,
            'git-hosts',
            name,
            { provider, ...(url ? { url } : {}), owner: host.spec.owner },
            values,
          )
        const { url: to, owner, ...credential } = values
        return access.writer.changeAddress(
          namespace,
          'git-hosts',
          name,
          { ...(to ? { url: to } : {}), owner },
          credential,
        )
      }}
      sendLabel={moves ? 'Change the address' : 'Replace the token'}
      sendingLabel={moves ? 'Changing…' : 'Replacing…'}
      onDone={() =>
        onClose(
          moves
            ? `The address of ${name} is changed. The list says whether thopus can sign in there.`
            : `The token of ${name} is replaced, and thopus uses the new one from now on.`,
        )
      }
      onCancel={() => onClose()}
    />
  )
}

/** The settings of a host that the page can't change, as they are. */
function CiAndPackages({ host }: { host: GitProvider }) {
  const [advanced] = useAdvanced()
  const rows = [...flat('ci', host.spec.ci), ...flat('packages', host.spec.packages)].filter(
    ([key]) => advanced || !/SecretRef/.test(key),
  )
  return (
    <div className="settings-entry">
      <h3 className="panel-title small-title">CI and packages of {host.metadata.name}</h3>
      <p className="panel-text">
        Whoever runs the cluster sets these and this host’s address, and removes the host, not this page: they say which
        machines run your code, and where tokens go.
      </p>
      <dl className="settings-facts">
        {rows.map(([key, value]) => (
          <div key={key}>
            <dt className="mono">{key}</dt>
            <dd className="mono">{value}</dd>
          </div>
        ))}
      </dl>
    </div>
  )
}

/** Each value of `value` with the way to it: "packages.npm.scope", "@shop". */
function flat(at: string, value: unknown): [string, string][] {
  if (value === undefined || value === null) return []
  if (typeof value !== 'object') return [[at, JSON.stringify(value).replace(/^"|"$/g, '')]]
  return Object.entries(value).flatMap(([key, v]) => flat(`${at}.${key}`, v))
}
