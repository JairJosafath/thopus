// Environments in Settings (#940): where releases go, whether it works, and the forms that
// add one, change who approves, replace its token, change where it is or remove it (#983). An
// environment nothing goes to yet links to the apps, where that is chosen (#994).

import { whyKept } from '../../../settings-uses.mjs'
import { readOf, troublesOf, type FactoryData } from '../../k8s/sources'
import { RESOURCES, type DeployTarget } from '../../k8s/types'
import { describeApproval, memberOf, shippingTo, tierOf } from '../../model/deploys'
import { removeEnvironment } from '../../model/removal'
import { SECTION_GUIDES } from '../../model/settings'
import { environmentState } from '../../model/settingsState'
import { GITHUB_PACKAGES, placeToken } from '../../model/settingsTokens'
import { listed } from '../../model/whereItGoes'
import { capitalized } from '../../model/words'
import { titleOf } from '../../model/describe'
import { unitsOf } from '../../model/units'
import { pageHref as objectHref } from '../objects/links'
import { PanelState } from '../PanelState'
import { Button } from '../ui/kit'
import { mayIn, NEW_ADDRESS, NEW_TOKEN, projectField, StateOf, TokenNeeds, WhoChanges } from './entries'
import { SettingsCard } from './layout'
import { projectTitle, Table, type SectionProps } from './Lists'
import { RemoveForm } from './RemoveForm'
import { SettingForm, type SettingField, type Values } from './SettingForm'
import { useOpenForm } from './useOpenForm'
import type { SettingsAccess } from './useSettings'

type Place = 'github' | 'gitlab' | 'cloudFormation'
const PLACES: { value: Place; label: string }[] = [
  { value: 'github', label: 'GitHub releases' },
  { value: 'gitlab', label: 'GitLab releases' },
  { value: 'cloudFormation', label: 'AWS' },
]
const TIERS = [
  { value: 'development', label: 'Development' },
  { value: 'production', label: 'Production' },
]
const APPROVALS = [
  { value: 'Default', label: 'As usual: asked for in production, not in development' },
  { value: 'Required', label: 'A person approves each version' },
  { value: 'None', label: 'Every release ships by itself' },
]

type Open =
  | { act: 'connect' }
  | { act: 'change' | 'token' | 'address'; target: DeployTarget }
  | { act: 'remove'; target: DeployTarget }

export function EnvironmentsSection({ data, connection, pageHref, access }: SectionProps & { access: SettingsAccess }) {
  const { open, done, doneRef, show, close } = useOpenForm<Open>()
  const projects = mayIn(access, data.projects)
  return (
    <>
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
              const { name, namespace } = t.metadata
              const href = pageHref(namespace ?? '', 'DeployTarget', name)
              const mine = access.may(namespace) === 'act' && placeOf(t)
              return (
                <tr key={`${namespace}/${name}`}>
                  <th scope="row">
                    {href ? <a href={href}>{name}</a> : name}
                    <span className="op-agents-project">{projectTitle(data, t)}</span>
                    {mine ? (
                      <span className="settings-entry-actions">
                        <Button variant="secondary" size="s" onClick={() => show({ act: 'change', target: t })}>
                          Change<span className="visually-hidden"> {name}</span>
                        </Button>
                        <Button variant="ghost" size="s" onClick={() => show({ act: 'token', target: t })}>
                          Replace the token<span className="visually-hidden"> of {name}</span>
                        </Button>
                        <Button variant="ghost" size="s" onClick={() => show({ act: 'address', target: t })}>
                          Change the place<span className="visually-hidden"> of {name}</span>
                        </Button>
                        {whyKept('environments', t) ? null : (
                          <Button variant="ghost" size="s" onClick={() => show({ act: 'remove', target: t })}>
                            Remove<span className="visually-hidden"> {name}</span>
                          </Button>
                        )}
                      </span>
                    ) : null}
                  </th>
                  <td data-label="Where">
                    {label}
                    <span className="op-agents-project">{where}</span>
                    {t.spec.argoCD ? (
                      <span className="op-agents-project">
                        Whoever runs the cluster sets this one, not this page: thopus deploys there with its own rights.
                      </span>
                    ) : null}
                  </td>
                  <td data-label="For">{capitalized(tierOf(t))}</td>
                  <td data-label="Approval">{describeApproval(t)}</td>
                  <td data-label="State">
                    <StateOf state={environmentState(t)} />
                  </td>
                </tr>
              )
            })}
          </Table>
          <NothingGoesThere data={data} />
        </PanelState>
        {done ? (
          <p ref={doneRef} className="form-done" role="status" tabIndex={-1}>
            {done}
          </p>
        ) : null}
        {projects.length ? (
          <div className="settings-form-actions">
            <Button variant="secondary" size="s" onClick={() => show({ act: 'connect' })}>
              Add an environment
            </Button>
          </div>
        ) : null}
        <WhoChanges
          access={access}
          projects={data.projects}
          guide={SECTION_GUIDES.environments}
          what="add, change or remove an environment"
        >
          Whoever installed thopus adds, changes or removes one.
        </WhoChanges>
      </SettingsCard>
      {open?.act === 'connect' ? (
        <SettingForm
          key="connect"
          title="Add an environment"
          about="A place that releases ship to. Once it is added, choose on an app’s page, Settings, whether the app goes there."
          initial={{
            project: projects[0]?.metadata.namespace ?? '',
            place: 'github',
            tier: 'development',
            approval: 'Default',
          }}
          fields={(v) => [
            ...projectField(projects),
            { key: 'place', label: 'What kind of place', options: PLACES },
            ...addressFields(v.place as Place),
            { key: 'name', label: 'Its name here', hint: 'Small letters, digits and -, such as production.' },
            ...choiceFields(),
            ...tokenFields(v.place as Place, v),
          ]}
          send={(values) => {
            const {
              project = projects[0]?.metadata.namespace ?? '',
              place,
              name,
              tier,
              approval,
              parameters,
              ...rest
            } = values
            const { at, credential } = split(place as Place, rest)
            return access.writer.connect(project, 'environments', {
              name,
              at,
              tier,
              ...(approval === 'Default' ? {} : { approval }),
              ...(parameters ? { parameters: readParameters(parameters) } : {}),
              credential,
            })
          }}
          sendLabel="Add"
          sendingLabel="Adding…"
          onDone={() =>
            close(
              'Added. thopus checks it now, and the list says whether it can ship there. Nothing goes there until you choose it for an app.',
            )
          }
          onCancel={() => close()}
        />
      ) : open?.act === 'remove' ? (
        <RemoveForm
          key={`remove/${open.target.metadata.uid}`}
          removal={removeEnvironment(open.target)}
          entry={open.target}
          data={data}
          access={access}
          onClose={close}
        />
      ) : open ? (
        <TargetForm key={`${open.act}/${open.target.metadata.uid}`} open={open} access={access} onClose={close} />
      ) : null}
    </>
  )
}

/** The environments no part goes to yet, with the way to each app's choice. */
function NothingGoesThere({ data }: { data: FactoryData }) {
  const projects = [...new Set(data.deployTargets.map((t) => t.metadata.namespace ?? ''))]
  return projects.map((ns) => {
    const units = data.units.filter((u) => u.metadata.namespace === ns)
    const idle = data.deployTargets
      .filter((t) => t.metadata.namespace === ns && !shippingTo(t.metadata.name, units).length)
      .map((t) => t.metadata.name)
    if (!idle.length) return null
    const apps = data.problems.filter((p) => p.metadata.namespace === ns && unitsOf(p, units).length)
    return (
      <div key={ns} className="settings-idle">
        <p className="panel-text">
          Nothing goes to {listed(idle)} yet.{' '}
          {apps.length
            ? 'Choose where an app goes:'
            : 'Once there is an app, choose on its page, Settings, where it goes.'}
        </p>
        {apps.length ? (
          <ul>
            {apps.map((p) => (
              <li key={p.metadata.name}>
                <a href={objectHref(ns, 'Problem', p.metadata.name, 'settings')}>{titleOf(p)}</a>
              </li>
            ))}
          </ul>
        ) : null}
      </div>
    )
  })
}

const placeOf = (t: DeployTarget) => PLACES.find((p) => t.spec[p.value])?.value

function addressFields(place: Place): SettingField[] {
  if (place === 'cloudFormation')
    return [
      { key: 'region', label: 'Region', placeholder: 'eu-west-1' },
      {
        key: 'account',
        label: 'Account',
        optional: true,
        hint: 'Its twelve digits. A key of another account is refused.',
      },
    ]
  return [
    place === 'github'
      ? {
          key: 'repository',
          label: 'Repository',
          placeholder: 'owner/name',
          hint: 'It must exist, with a first commit.',
        }
      : {
          key: 'project-path',
          label: 'Project there',
          placeholder: 'group/project',
          hint: 'It must exist, with a first commit.',
        },
    {
      key: 'url',
      label: 'Address',
      optional: true,
      placeholder: place === 'github' ? 'https://github.com' : 'https://gitlab.com',
      hint: `Only for a ${place === 'github' ? 'GitHub Enterprise Server' : 'GitLab'} of your own.`,
    },
  ]
}

function choiceFields(): SettingField[] {
  return [
    { key: 'tier', label: 'What it is for', options: TIERS },
    { key: 'approval', label: 'Approval', options: APPROVALS },
    {
      key: 'parameters',
      label: 'Settings of the place',
      type: 'lines',
      optional: true,
      placeholder: 'DomainName=shop.example.com',
      hint: 'One on each line, name=value, such as a domain or an e-mail address for alerts. Everyone here can read them: no passwords.',
    },
  ]
}

function tokenFields(place: Place, v: Values): SettingField[] {
  const above = <TokenNeeds help={placeToken(place, { url: v.url, path: v['project-path'] })} />
  if (place === 'cloudFormation')
    return [
      { key: 'accessKeyId', label: 'Access key ID', type: 'secret', above },
      {
        key: 'secretAccessKey',
        label: 'The key’s secret part',
        type: 'secret',
        hint: 'AWS shows it once, beside the ID.',
      },
      {
        key: 'sessionToken',
        label: 'Session token',
        type: 'secret',
        optional: true,
        hint: 'Only for a temporary key.',
      },
    ]
  if (place === 'gitlab') return [{ key: 'token', label: 'Token', type: 'secret', above }]
  return [
    { key: 'token', label: 'Token', type: 'secret', above },
    {
      key: 'packagesToken',
      label: 'Token for images',
      type: 'secret',
      optional: true,
      above: <TokenNeeds help={GITHUB_PACKAGES} />,
    },
  ]
}

/** The typed values as the place, by the names the server takes, and the token. */
function split(place: Place, values: Values): { at: object; credential: Values } {
  const { region, account, url, repository, 'project-path': project, ...credential } = values
  const at =
    place === 'cloudFormation' ? { region, account } : place === 'github' ? { url, repository } : { url, project }
  return { at: { [place]: Object.fromEntries(Object.entries(at).filter(([, v]) => v)) }, credential }
}

/** The lines name=value; one without = is sent as typed, and the server says what is wrong with it. */
function readParameters(text: string): Record<string, string> {
  return Object.fromEntries(
    text
      .split('\n')
      .map((line) => line.trim())
      .filter(Boolean)
      .map((line) => {
        const at = line.indexOf('=')
        return at < 0 ? [line, ''] : [line.slice(0, at).trim(), line.slice(at + 1).trim()]
      }),
  )
}

/** The place as the server compares it: only what says where it is. */
function seenOf(t: DeployTarget, place: Place): Record<string, Record<string, string>> {
  const spec = (t.spec[place] ?? {}) as Record<string, unknown>
  const names = { github: ['url', 'repository'], gitlab: ['url', 'project'], cloudFormation: ['region', 'account'] }[
    place
  ]
  return { [place]: Object.fromEntries(names.filter((n) => spec[n]).map((n) => [n, String(spec[n])])) }
}

function TargetForm({
  open: { act, target },
  access,
  onClose,
}: {
  open: { act: 'change' | 'token' | 'address'; target: DeployTarget }
  access: SettingsAccess
  onClose: (said?: string) => void
}) {
  const { name, namespace = '' } = target.metadata
  const place = placeOf(target) ?? 'github'
  const seen = seenOf(target, place)
  const { project, ...now } = seen[place]
  const typed: Values = { ...now, ...(project ? { 'project-path': project } : {}) }
  if (act === 'change')
    return (
      <SettingForm
        title={`Change ${name}`}
        about="These need no token. The next release goes by them."
        initial={{
          tier: tierOf(target),
          approval: target.spec.approval ?? 'Default',
          parameters: Object.entries(target.spec.parameters ?? {})
            .map(([k, v]) => `${k}=${v}`)
            .join('\n'),
        }}
        fields={choiceFields}
        send={({ tier, approval, parameters }) =>
          access.writer.change(namespace, 'environments', name, {
            tier,
            approval,
            parameters: readParameters(parameters ?? ''),
          })
        }
        sendLabel="Save"
        sendingLabel="Saving…"
        onDone={() => onClose(`${name} is changed.`)}
        onCancel={() => onClose()}
      />
    )
  const moves = act === 'address'
  return (
    <SettingForm
      title={moves ? `Change the place of ${name}` : `Replace the token of ${name}`}
      about={
        moves ? (
          <>{NEW_ADDRESS} What already shipped stays where it is.</>
        ) : (
          <>
            {NEW_TOKEN} It is for <span className="mono">{memberOf(target).where}</span>.
          </>
        )
      }
      initial={moves ? typed : {}}
      fields={(v) => (moves ? [...addressFields(place), ...tokenFields(place, v)] : tokenFields(place, typed))}
      send={(values) => {
        if (!moves) return access.writer.replaceToken(namespace, 'environments', name, seen, values)
        const { at, credential } = split(place, values)
        return access.writer.changeAddress(namespace, 'environments', name, at, credential)
      }}
      sendLabel={moves ? 'Change the place' : 'Replace the token'}
      sendingLabel={moves ? 'Changing…' : 'Replacing…'}
      onDone={() =>
        onClose(`${moves ? `${name} is changed` : `The token of ${name} is replaced`}. thopus checks it now.`)
      }
      onCancel={() => onClose()}
    />
  )
}
